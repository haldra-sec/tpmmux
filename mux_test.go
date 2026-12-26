package tpmmux

import (
	"encoding/binary"
	"io"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fake func([]byte) ([]byte, error)

func (f fake) Send(b []byte) ([]byte, error) { return f(b) }

func newMux(t *testing.T, send fake) *Mux {
	t.Helper()
	m := New(send)
	t.Cleanup(func() { assert.NoError(t, m.Close()) })
	return m
}

func packet(id byte) []byte {
	return []byte{0x80, 1, 0, 0, 0, 12, 0, 0, 0, 0, 0, id}
}

func withSize(b []byte, size uint32) []byte {
	binary.BigEndian.PutUint32(b[2:], size)
	return b
}

func noSend(t *testing.T) *Mux {
	t.Helper()
	return newMux(t, func([]byte) ([]byte, error) {
		assert.Fail(t, "unexpected call to the transport")
		return nil, io.ErrClosedPipe
	})
}

func expectErr(t *testing.T, err, want error) {
	t.Helper()
	require.ErrorIs(t, err, want)
}

func closeForTest(t *testing.T, c io.Closer) {
	t.Helper()
	assert.NoError(t, c.Close())
}

func TestSendRejectsMissingHeader(t *testing.T) {
	_, err := noSend(t).Send(nil)
	assert.ErrorIs(t, err, ErrPacket)
}

func TestSendRejectsZeroLength(t *testing.T) {
	_, err := noSend(t).Send(withSize(packet(1), 0))
	assert.ErrorIs(t, err, ErrPacket)
}

func TestSendRejectsLengthBelowHeader(t *testing.T) {
	_, err := noSend(t).Send(withSize(packet(1), 9))
	assert.ErrorIs(t, err, ErrPacket)
}

func TestSendRejectsTrailingBytes(t *testing.T) {
	_, err := noSend(t).Send(withSize(packet(1), 10))
	assert.ErrorIs(t, err, ErrPacket)
}

func TestSendRejectsTruncatedCommand(t *testing.T) {
	_, err := noSend(t).Send(packet(1)[:11])
	assert.ErrorIs(t, err, ErrPacket)
}

func TestSendRejectsOversizedCommand(t *testing.T) {
	cmd := withSize(make([]byte, MaxPacketSize+1), MaxPacketSize+1)
	_, err := noSend(t).Send(cmd)
	assert.ErrorIs(t, err, ErrPacket)
}

func TestSendRejectsMaximumUint32Length(t *testing.T) {
	_, err := noSend(t).Send(withSize(packet(1), 0xffffffff))
	assert.ErrorIs(t, err, ErrPacket)
}

func TestSendAcceptsHeaderOnly(t *testing.T) {
	cmd := withSize(packet(1)[:10], 10)
	got, err := newMux(t, echo).Send(cmd)
	require.NoError(t, err)
	assert.Equal(t, cmd, got)
}

func TestSendAcceptsMaximumPacket(t *testing.T) {
	cmd := withSize(make([]byte, MaxPacketSize), MaxPacketSize)
	cmd[len(cmd)-1] = 42
	got, err := newMux(t, echo).Send(cmd)
	require.NoError(t, err)
	assert.Equal(t, cmd, got)
}

func TestInvalidCommandLeavesMuxUsable(t *testing.T) {
	m := newMux(t, echo)
	_, err := m.Send(nil)
	require.ErrorIs(t, err, ErrPacket)

	got, err := m.Send(packet(1))
	require.NoError(t, err)
	assert.Equal(t, packet(1), got)
}

func TestCallerOwnsReply(t *testing.T) {
	var scratch [12]byte
	m := newMux(t, func(b []byte) ([]byte, error) {
		copy(scratch[:], b)
		return scratch[:], nil
	})
	first, err := m.Send(packet(1))
	require.NoError(t, err)
	_, err = m.Send(packet(2))
	require.NoError(t, err)
	assert.Equal(t, packet(1), first)
}

func TestSendDoesNotReturnTransportStorage(t *testing.T) {
	storage := packet(1)
	m := newMux(t, func([]byte) ([]byte, error) { return storage, nil })
	got, err := m.Send(packet(1))
	require.NoError(t, err)
	clear(got)
	assert.Equal(t, packet(1), storage)
}

func TestInvalidReplyStopsMux(t *testing.T) {
	m := newMux(t, func([]byte) ([]byte, error) { return packet(1)[:11], nil })
	got, err := m.Send(packet(1))
	require.ErrorIs(t, err, ErrPacket)
	assert.Nil(t, got)

	_, err = m.Send(packet(2))
	assert.ErrorIs(t, err, ErrClosed)
}

func TestTransportFailureDiscardsReply(t *testing.T) {
	m := newMux(t, func([]byte) ([]byte, error) { return packet(1), io.ErrUnexpectedEOF })
	got, err := m.Send(packet(1))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Nil(t, got)
}

func TestTransportFailureStopsWithoutReplay(t *testing.T) {
	var calls atomic.Int32
	m := newMux(t, func([]byte) ([]byte, error) {
		calls.Add(1)
		return nil, io.ErrUnexpectedEOF
	})
	_, err := m.Send(packet(1))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	_, err = m.Send(packet(2))
	require.ErrorIs(t, err, ErrClosed)
	assert.Equal(t, int32(1), calls.Load())
}

func TestTPMRetryCodeIsReturnedOnce(t *testing.T) {
	retry := []byte{0x80, 1, 0, 0, 0, 10, 0, 0, 9, 0x22}
	var calls atomic.Int32
	m := newMux(t, func(b []byte) ([]byte, error) {
		if calls.Add(1) == 1 {
			return retry, nil
		}
		return b, nil
	})
	got, err := m.Send(packet(1))
	require.NoError(t, err)
	assert.Equal(t, retry, got)
	assert.Equal(t, int32(1), calls.Load())
}

func TestTPMErrorLeavesMuxUsable(t *testing.T) {
	m := newMux(t, func(cmd []byte) ([]byte, error) {
		if cmd[11] == 1 {
			return []byte{0x80, 1, 0, 0, 0, 10, 0, 0, 1, 0}, nil
		}
		return cmd, nil
	})
	_, err := m.Send(packet(1))
	require.NoError(t, err)
	got, err := m.Send(packet(2))
	require.NoError(t, err)
	assert.Equal(t, packet(2), got)
}
