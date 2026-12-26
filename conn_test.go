package tpmmux

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"sync"
	"testing"
)

func echo(b []byte) ([]byte, error) { return b, nil }

func TestConnSplitPackets(t *testing.T) {
	m := New(fake(echo))
	defer closeForTest(t, m)
	req := packet(1)
	for split := 1; split < len(req); split++ {
		t.Run(fmt.Sprintf("after byte %d", split), func(t *testing.T) {
			a, b := m.Conn(), m.Conn()
			defer closeForTest(t, a)
			defer closeForTest(t, b)

			// A partial command on a leaves b free to send its own.
			n, err := a.Write(req[:split])
			if err != nil || n != split {
				t.Fatal(n, err)
			}
			_, err = b.Write(packet(2))
			expectErr(t, err, nil)

			// The reply on b can wait until a has finished writing.
			_, err = a.Write(req[split:])
			expectErr(t, err, nil)
			got := make([]byte, len(req))
			n, err = b.Read(got)
			if n != len(got) || err != nil || !bytes.Equal(got, packet(2)) {
				t.Fatalf("b read %d bytes: %x, %v", n, got, err)
			}

			n, err = a.Read(got[:split])
			if n != split || err != nil {
				t.Fatal(n, err)
			}
			_, err = a.Write(packet(3))
			expectErr(t, err, ErrUnread)
			n, err = a.Read(got[split:])
			if n != len(got)-split || err != nil || !bytes.Equal(got, req) {
				t.Fatalf("a read %d more bytes: %x, %v", n, got, err)
			}
			_, err = a.Read(got)
			expectErr(t, err, ErrNoResponse)
		})
	}
}

func TestConnDiscardsInvalidCommand(t *testing.T) {
	want := packet(3)
	m := New(fake(func(b []byte) ([]byte, error) {
		if !bytes.Equal(b, want) {
			t.Errorf("sent invalid command of %d bytes", len(b))
		}
		return b, nil
	}))
	defer closeForTest(t, m)
	c := m.Conn()
	defer closeForTest(t, c)

	req := packet(1)
	binary.BigEndian.PutUint32(req[2:], 9)
	_, err := c.Write(req[:5])
	expectErr(t, err, nil)
	_, err = c.Write(req[5:])
	expectErr(t, err, ErrPacket)

	_, err = c.Write(append(packet(2), 1))
	expectErr(t, err, ErrPacket)
	_, err = c.Write(make([]byte, MaxPacketSize+1))
	expectErr(t, err, ErrPacket)
	_, err = c.Write(want)
	expectErr(t, err, nil)
	got := make([]byte, len(want))
	_, err = io.ReadFull(c, got)
	expectErr(t, err, nil)
	if !bytes.Equal(got, want) {
		t.Fatalf("wrong reply after invalid command: %x", got)
	}
}

func TestConnCloseWhileWaiting(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	m := New(fake(func(b []byte) ([]byte, error) {
		close(started)
		<-release
		return b, nil
	}))
	unblock := sync.OnceFunc(func() { close(release) })
	defer closeForTest(t, m)
	defer unblock()

	first := m.Conn()
	defer closeForTest(t, first)
	sent := make(chan error, 1)
	go func() {
		_, err := first.Write(packet(1))
		sent <- err
	}()
	<-started

	second := m.Conn()
	queued := make(chan error, 1)
	go func() {
		_, err := second.Write(packet(2))
		queued <- err
	}()
	closeForTest(t, second)
	expectErr(t, <-queued, io.ErrClosedPipe)
	_, err := second.Read(make([]byte, 1))
	expectErr(t, err, io.ErrClosedPipe)

	unblock()
	expectErr(t, <-sent, nil)
}

func TestConnCanDrainAfterMuxClose(t *testing.T) {
	m := New(fake(echo))
	c := m.Conn()
	defer closeForTest(t, c)
	defer closeForTest(t, m)
	_, err := c.Write(packet(1))
	expectErr(t, err, nil)
	closeForTest(t, m)

	got := make([]byte, 12)
	_, err = io.ReadFull(c, got)
	expectErr(t, err, nil)
	if !bytes.Equal(got, packet(1)) {
		t.Fatalf("wrong reply: %x", got)
	}
	_, err = c.Write(packet(2))
	expectErr(t, err, ErrClosed)
}
