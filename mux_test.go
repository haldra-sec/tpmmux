package tpmmux

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
)

type fake func([]byte) ([]byte, error)

func (f fake) Send(b []byte) ([]byte, error) { return f(b) }

func packet(id byte) []byte {
	return []byte{0x80, 1, 0, 0, 0, 12, 0, 0, 0, 0, 0, id}
}

func expectErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func closeForTest(t *testing.T, c io.Closer) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
}

func TestCallerOwnsReply(t *testing.T) {
	var scratch [12]byte
	m := New(fake(func(b []byte) ([]byte, error) {
		copy(scratch[:], b)
		return scratch[:], nil
	}))
	defer closeForTest(t, m)

	first, err := m.Send(packet(1))
	expectErr(t, err, nil)
	_, err = m.Send(packet(2))
	expectErr(t, err, nil)
	if !bytes.Equal(first, packet(1)) {
		t.Fatalf("second command overwrote first reply: %x", first)
	}
}

func TestConcurrentCallers(t *testing.T) {
	var busy atomic.Bool
	m := New(fake(func(b []byte) ([]byte, error) {
		if busy.Swap(true) {
			t.Error("overlapping sends")
		}
		defer busy.Store(false)
		return b, nil
	}))
	defer closeForTest(t, m)
	var wg sync.WaitGroup
	for id := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				req := packet(byte(id))
				got, err := m.Send(req)
				if err != nil || !bytes.Equal(got, req) {
					t.Errorf("caller %d got %x, %v", id, got, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestInvalidCommand(t *testing.T) {
	m := New(fake(func(b []byte) ([]byte, error) {
		t.Errorf("sent invalid command: %x", b)
		return b, nil
	}))
	defer closeForTest(t, m)

	_, err := m.Send(nil)
	expectErr(t, err, ErrPacket)
	for _, tc := range []struct {
		name string
		size uint32
	}{
		{"empty", 0},
		{"shorter than header", 9},
		{"extra bytes", 10},
		{"missing bytes", 13},
		{"too large", MaxPacketSize + 1},
		{"maximum uint32", 0xffffffff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := packet(1)
			binary.BigEndian.PutUint32(req[2:], tc.size)
			_, err := m.Send(req)
			expectErr(t, err, ErrPacket)
		})
	}
}

func TestDeviceFailureIsTerminal(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reply     []byte
		err, want error
	}{
		{"short response", packet(1)[:11], nil, ErrPacket},
		{"transport error", nil, io.ErrUnexpectedEOF, io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			m := New(fake(func([]byte) ([]byte, error) {
				calls.Add(1)
				return tc.reply, tc.err
			}))
			defer closeForTest(t, m)
			_, err := m.Send(packet(2))
			expectErr(t, err, tc.want)
			_, err = m.Send(packet(3))
			expectErr(t, err, ErrClosed)
			if calls.Load() != 1 {
				t.Fatal("retried a transport error")
			}
		})
	}
}

func TestTPMResponseCodeIsOrdinaryData(t *testing.T) {
	response := []byte{0x80, 1, 0, 0, 0, 10, 0, 0, 9, 0x22}
	m := New(fake(func([]byte) ([]byte, error) { return response, nil }))
	defer closeForTest(t, m)
	for range 2 {
		got, err := m.Send(packet(1))
		if err != nil || !bytes.Equal(got, response) {
			t.Fatal(got, err)
		}
	}
}

func TestCancellationAndShutdown(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	m := New(fake(func(b []byte) ([]byte, error) {
		close(started)
		<-release
		return b, nil
	}))
	unblock := sync.OnceFunc(func() { close(release) })
	defer closeForTest(t, m)
	defer unblock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		got, err := m.SendContext(ctx, packet(1))
		if !bytes.Equal(got, packet(1)) {
			err = errors.New("lost in-flight reply")
		}
		result <- err
	}()
	<-started
	cancel()
	_, err := m.SendContext(ctx, packet(2))
	expectErr(t, err, context.Canceled)
	closed := make(chan error, 1)
	go func() { closed <- m.Close() }()
	_, err = m.Send(packet(3))
	expectErr(t, err, ErrClosed)
	select {
	case <-closed:
		t.Fatal("Close returned before in-flight response")
	default:
	}
	unblock()
	expectErr(t, <-result, nil)
	expectErr(t, <-closed, nil)
	expectErr(t, m.Close(), nil)
}
