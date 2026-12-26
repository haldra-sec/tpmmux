// Copyright Haldra B.V. 2026
// SPDX-License-Identifier: Apache-2.0

package tpmmux

import (
	"bytes"
	"io"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubStream struct {
	io.Reader
	io.Writer
}

type readFunc func([]byte) (int, error)

func (f readFunc) Read(p []byte) (int, error) { return f(p) }

type writeFunc func([]byte) (int, error)

func (f writeFunc) Write(p []byte) (int, error) { return f(p) }

func newStream(t *testing.T, r io.Reader, w io.Writer) *Mux {
	t.Helper()
	m := NewFromReadWriter(stubStream{r, w})
	t.Cleanup(func() { assert.NoError(t, m.Close()) })
	return m
}

func TestStreamWritesOneWholeCommand(t *testing.T) {
	var writes [][]byte
	w := writeFunc(func(p []byte) (int, error) {
		writes = append(writes, bytes.Clone(p))
		return len(p), nil
	})
	m := newStream(t, bytes.NewReader(packet(2)), w)
	_, err := m.Send(packet(1))
	require.NoError(t, err)
	assert.Equal(t, [][]byte{packet(1)}, writes)
}

func TestStreamReturnsCompleteReply(t *testing.T) {
	m := newStream(t, bytes.NewReader(packet(2)), io.Discard)
	got, err := m.Send(packet(1))
	require.NoError(t, err)
	assert.Equal(t, packet(2), got)
}

func TestStreamAssemblesSingleByteReads(t *testing.T) {
	r := iotest.OneByteReader(bytes.NewReader(packet(2)))
	got, err := newStream(t, r, io.Discard).Send(packet(1))
	require.NoError(t, err)
	assert.Equal(t, packet(2), got)
}

func TestStreamAcceptsEOFWithFinalByte(t *testing.T) {
	r := iotest.DataErrReader(bytes.NewReader(packet(2)))
	got, err := newStream(t, r, io.Discard).Send(packet(1))
	require.NoError(t, err)
	assert.Equal(t, packet(2), got)
}

func TestStreamNeverRetriesShortWrite(t *testing.T) {
	writes := 0
	w := writeFunc(func(p []byte) (int, error) {
		writes++
		return len(p) - 1, nil
	})
	_, err := newStream(t, nil, w).Send(packet(1))
	require.ErrorIs(t, err, io.ErrShortWrite)
	assert.Equal(t, 1, writes)
}

func TestStreamStopsOnWriteError(t *testing.T) {
	w := writeFunc(func([]byte) (int, error) { return 0, io.ErrClosedPipe })
	m := newStream(t, nil, w)
	_, err := m.Send(packet(1))
	require.ErrorIs(t, err, io.ErrClosedPipe)
	_, err = m.Send(packet(2))
	assert.ErrorIs(t, err, ErrClosed)
}

func TestStreamStopsOnErrorAfterFullWrite(t *testing.T) {
	w := writeFunc(func(p []byte) (int, error) { return len(p), io.ErrClosedPipe })
	_, err := newStream(t, nil, w).Send(packet(1))
	assert.ErrorIs(t, err, io.ErrClosedPipe)
}

func TestStreamStopsWhenReaderMakesNoProgress(t *testing.T) {
	var reads int
	r := readFunc(func([]byte) (int, error) {
		reads++
		return 0, nil
	})
	m := newStream(t, r, io.Discard)
	_, err := m.Send(packet(1))
	require.ErrorIs(t, err, io.ErrNoProgress)
	assert.Equal(t, maxEmptyReads, reads)
	_, err = m.Send(packet(2))
	assert.ErrorIs(t, err, ErrClosed)
}

func TestStreamRejectsEOFInsideHeader(t *testing.T) {
	r := bytes.NewReader(packet(2)[:9])
	_, err := newStream(t, r, io.Discard).Send(packet(1))
	assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

func TestStreamRejectsEOFInsidePayload(t *testing.T) {
	r := bytes.NewReader(packet(2)[:11])
	_, err := newStream(t, r, io.Discard).Send(packet(1))
	assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

func TestStreamRejectsExtraBytes(t *testing.T) {
	r := bytes.NewReader(append(packet(2), 1))
	_, err := newStream(t, r, io.Discard).Send(packet(1))
	assert.ErrorIs(t, err, ErrPacket)
}

func TestStreamRejectsOversizedReplyHeader(t *testing.T) {
	r := bytes.NewReader(withSize(packet(2), MaxPacketSize+1))
	_, err := newStream(t, r, io.Discard).Send(packet(1))
	assert.ErrorIs(t, err, ErrPacket)
}

func TestStreamReturnsReadError(t *testing.T) {
	r := iotest.ErrReader(io.ErrClosedPipe)
	_, err := newStream(t, r, io.Discard).Send(packet(1))
	assert.ErrorIs(t, err, io.ErrClosedPipe)
}

func TestStreamFailureDoesNotReplayCommand(t *testing.T) {
	var writes bytes.Buffer
	r := io.MultiReader(bytes.NewReader(packet(2)[:10]), iotest.ErrReader(io.ErrClosedPipe))
	m := newStream(t, r, &writes)
	_, err := m.Send(packet(1))
	require.ErrorIs(t, err, io.ErrClosedPipe)
	_, err = m.Send(packet(3))
	require.ErrorIs(t, err, ErrClosed)
	assert.Equal(t, packet(1), writes.Bytes())
}

func TestStreamStopsAtEndOfReply(t *testing.T) {
	first, second := packet(3), packet(4)
	r := io.MultiReader(bytes.NewReader(first[:10]), bytes.NewReader(append(first[10:], second...)))
	m := newStream(t, r, io.Discard)
	_, err := m.Send(packet(1))
	require.NoError(t, err)
	got, err := m.Send(packet(2))
	require.NoError(t, err)
	assert.Equal(t, second, got)
}

func TestStreamDoesNotReusePreviousPayload(t *testing.T) {
	r := io.MultiReader(bytes.NewReader(packet(1)), bytes.NewReader(packet(2)[:11]))
	m := newStream(t, r, io.Discard)
	_, err := m.Send(packet(3))
	require.NoError(t, err)
	got, err := m.Send(packet(4))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Nil(t, got)
}

func TestStreamAcceptsMaximumReply(t *testing.T) {
	reply := withSize(make([]byte, MaxPacketSize), MaxPacketSize)
	reply[len(reply)-1] = 123
	m := newStream(t, bytes.NewReader(reply), io.Discard)
	got, err := m.Send(packet(1))
	require.NoError(t, err)
	assert.Equal(t, reply, got)
}

func TestStreamKeepsPartialReplyAcrossEmptyRead(t *testing.T) {
	reply := packet(2)
	reads := 0
	r := readFunc(func(p []byte) (int, error) {
		reads++
		switch reads {
		case 1:
			return copy(p, reply[:10]), nil
		case 2:
			return 0, nil
		default:
			return copy(p, reply[10:]), nil
		}
	})
	var sent bytes.Buffer
	got, err := newStream(t, r, &sent).Send(packet(1))
	require.NoError(t, err)
	assert.Equal(t, reply, got)
	assert.Equal(t, packet(1), sent.Bytes())
}

func TestStreamProgressResetsEmptyReadCount(t *testing.T) {
	body := iotest.OneByteReader(bytes.NewReader(packet(2)))
	reads := 0
	r := readFunc(func(p []byte) (int, error) {
		reads++
		if reads%maxEmptyReads != 0 {
			return 0, nil
		}
		return body.Read(p)
	})
	got, err := newStream(t, r, io.Discard).Send(packet(1))
	require.NoError(t, err)
	assert.Equal(t, packet(2), got)
}

func TestStreamClearsStagingBufferBetweenReplies(t *testing.T) {
	var previous []byte
	r := readFunc(func(dst []byte) (int, error) {
		previous = bytes.Clone(dst[:12])
		return copy(dst, packet(2)), nil
	})
	m := newStream(t, r, io.Discard)
	_, err := m.Send(packet(1))
	require.NoError(t, err)
	_, err = m.Send(packet(3))
	require.NoError(t, err)
	assert.Equal(t, make([]byte, 12), previous)
}

func TestStreamLeavesReturnedBytesIntact(t *testing.T) {
	m := newStream(t, bytes.NewReader(packet(2)), io.Discard)
	reply, err := m.Send(packet(1))
	require.NoError(t, err)
	require.NoError(t, m.Close())
	assert.Equal(t, packet(2), reply)
}

func TestStreamClearsIncompleteReply(t *testing.T) {
	r := bytes.NewReader(packet(2)[:8])
	s := &stream{rw: stubStream{r, io.Discard}}
	_, err := s.exchange(packet(1))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Equal(t, make([]byte, 8), s.buf[:8])
}

func TestStreamRejectsInvalidReadCount(t *testing.T) {
	r := readFunc(func(dst []byte) (int, error) { return len(dst) + 1, nil })
	m := newStream(t, r, io.Discard)
	_, err := m.Send(packet(1))
	require.ErrorIs(t, err, ErrPacket)
	_, err = m.Send(packet(2))
	assert.ErrorIs(t, err, ErrClosed)
}
