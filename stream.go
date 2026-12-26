// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package tpmmux

import (
	"bytes"
	"errors"
	"io"
)

// NewFromReadWriter borrows a stream of raw TPM packets. The device must
// accept a complete command in one Write. Replies may arrive in pieces.
// On Linux, pass the open TPM *os.File directly so the mux can wait for
// the device to signal that a reply is ready.
// If the device uses extra framing, pass an adapter to [New] instead.
func NewFromReadWriter(rw io.ReadWriter) *Mux {
	s := &stream{rw: deviceStream(rw)}
	return startMux(s.exchange)
}

type stream struct {
	rw  io.ReadWriter
	buf []byte
}

// Match bufio's limit for a reader that repeatedly returns (0, nil).
const maxEmptyReads = 100

func (s *stream) exchange(cmd []byte) ([]byte, error) {
	n, err := s.rw.Write(cmd)
	if err != nil {
		return nil, err
	}
	if n != len(cmd) {
		return nil, io.ErrShortWrite
	}

	// Some devices need room for the entire reply on the first read.
	if s.buf == nil {
		s.buf = make([]byte, MaxPacketSize)
	}
	end := len(s.buf)
	pos := 0
	// Discard the bytes we read, including any incomplete reply.
	defer func() { clear(s.buf[:pos]) }()
	empty := 0
	for {
		readingHeader := pos < headerSize
		n, err = s.rw.Read(s.buf[pos:end])
		if n < 0 || n > end-pos {
			return nil, ErrPacket
		}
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
			return bytes.Clone(s.buf[:end]), nil
		}
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}
	}
}
