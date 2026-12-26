package tpmmux

import (
	"errors"
	"io"
)

// NewFromReadWriter borrows a stream of raw TPM packets. The device must
// accept a complete command in one Write. Replies may arrive in pieces.
// If the device uses extra framing, pass an adapter to [New] instead.
func NewFromReadWriter(rw io.ReadWriter) *Mux {
	return New(&stream{rw: rw})
}

type stream struct {
	rw  io.ReadWriter
	buf []byte
}

// Match bufio's limit for a reader that repeatedly returns (0, nil).
const maxEmptyReads = 100

func (s *stream) Send(cmd []byte) ([]byte, error) {
	n, err := s.rw.Write(cmd)
	if err != nil {
		return nil, err
	}
	if n != len(cmd) {
		return nil, io.ErrShortWrite
	}

	// Some devices need room for the entire reply on the first read.
	// The mux copies the reply before we reuse this buffer.
	if s.buf == nil {
		s.buf = make([]byte, MaxPacketSize)
	}
	end := len(s.buf)
	pos := 0
	empty := 0
	for {
		readingHeader := pos < headerSize
		n, err = s.rw.Read(s.buf[pos:end])
		if n == 0 && err == nil {
			empty++
			if empty >= maxEmptyReads {
				return nil, io.ErrNoProgress
			}
			continue
		}
		empty = 0
		pos += n
		if readingHeader && pos >= headerSize {
			size, sizeErr := packetSize(s.buf[:pos])
			if sizeErr != nil || pos > size {
				return nil, ErrPacket
			}
			end = size
		}
		if pos == end && (err == nil || errors.Is(err, io.EOF)) {
			return s.buf[:end], nil
		}
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}
	}
}
