package tpmmux

import (
	"bytes"
	"io"
	"testing"
	"testing/iotest"
)

type stubStream struct {
	io.Reader
	io.Writer
}

type noProgress struct{}

func (noProgress) Read([]byte) (int, error) { return 0, nil }

type writeFunc func([]byte) (int, error)

func (f writeFunc) Write(p []byte) (int, error) { return f(p) }

func TestRawStream(t *testing.T) {
	short := writeFunc(func(p []byte) (int, error) { return len(p) - 1, nil })
	failed := writeFunc(func([]byte) (int, error) { return 0, io.ErrClosedPipe })
	for _, tc := range []struct {
		name   string
		reader io.Reader
		writer io.Writer
		want   error
	}{
		{"whole", bytes.NewReader(packet(9)), io.Discard, nil},
		{"fragmented", iotest.OneByteReader(bytes.NewReader(packet(9))), io.Discard, nil},
		{"last read with data and EOF", iotest.DataErrReader(bytes.NewReader(packet(9))), io.Discard, nil},
		{"short write", nil, short, io.ErrShortWrite},
		{"write error", nil, failed, io.ErrClosedPipe},
		{"no progress", noProgress{}, io.Discard, io.ErrNoProgress},
		{"truncated", bytes.NewReader(packet(9)[:11]), io.Discard, io.ErrUnexpectedEOF},
		{"extra bytes", bytes.NewReader(append(packet(9), 1)), io.Discard, ErrPacket},
		{"read error", iotest.ErrReader(io.ErrClosedPipe), io.Discard, io.ErrClosedPipe},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewFromReadWriter(stubStream{tc.reader, tc.writer})
			defer closeForTest(t, m)
			got, err := m.Send(packet(8))
			expectErr(t, err, tc.want)
			if err == nil && !bytes.Equal(got, packet(9)) {
				t.Fatalf("unexpected reply %x", got)
			}
		})
	}
}

func TestRawStreamPacketBoundaries(t *testing.T) {
	// The first read ends at the header. The next contains the rest of the
	// reply and, if the reader asks for too much, part of the next one.
	first, second := packet(3), packet(4)
	r := io.MultiReader(bytes.NewReader(first[:10]), bytes.NewReader(append(first[10:], second...)))
	calls := 0
	w := writeFunc(func(p []byte) (int, error) {
		calls++
		if !bytes.Equal(p, packet(byte(calls))) {
			t.Errorf("write %d: unexpected command %x", calls, p)
		}
		return len(p), nil
	})
	m := NewFromReadWriter(stubStream{r, w})
	defer closeForTest(t, m)
	a, err := m.Send(packet(1))
	expectErr(t, err, nil)
	b, err := m.Send(packet(2))
	expectErr(t, err, nil)
	if calls != 2 || !bytes.Equal(a, first) || !bytes.Equal(b, second) {
		t.Fatalf("%d writes, replies %x and %x", calls, a, b)
	}
}
