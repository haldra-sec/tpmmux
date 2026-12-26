// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package tpmmux

import (
	"context"
	"io"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func echo(b []byte) ([]byte, error) { return b, nil }

func newConn(t testing.TB, m *Mux) *Conn {
	t.Helper()
	c := m.Conn()
	t.Cleanup(func() { assert.NoError(t, c.Close()) })
	return c
}

func writePart(t *testing.T, c *Conn, p []byte) {
	t.Helper()
	n, err := c.Write(p)
	require.NoError(t, err)
	require.Equal(t, len(p), n)
}

func readPart(t *testing.T, c *Conn, size int) []byte {
	t.Helper()
	b := make([]byte, size)
	n, err := c.Read(b)
	require.NoError(t, err)
	require.Equal(t, size, n)
	return b
}

func TestConnWaitsForCompleteCommand(t *testing.T) {
	c := newConn(t, noSend(t))
	writePart(t, c, packet(1)[:11])
}

func TestConnAssemblesSplitHeader(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	cmd := packet(1)
	writePart(t, c, cmd[:3])
	writePart(t, c, cmd[3:])
	assert.Equal(t, cmd, readPart(t, c, len(cmd)))
}

// Splitting a complete packet at different offsets on write and read
// must leave every byte intact.
func FuzzConnRoundTrip(f *testing.F) {
	f.Add([]byte{}, uint16(0), uint16(8))
	f.Add([]byte("tpmmux"), uint16(9), uint16(2))
	f.Fuzz(func(t *testing.T, body []byte, writeAt, readAt uint16) {
		if len(body) > 4096 {
			t.Skip()
		}
		cmd := append(packet(0)[:headerSize], body...)
		withSize(cmd, uint32(len(cmd)))
		c := newConn(t, newMux(t, echo))

		w := 1 + int(writeAt)%(len(cmd)-1)
		writePart(t, c, cmd[:w])
		writePart(t, c, cmd[w:])

		r := 1 + int(readAt)%(len(cmd)-1)
		first := readPart(t, c, r)
		last := readPart(t, c, len(cmd)-r)
		assert.Equal(t, cmd, append(first, last...))
	})
}

func TestConnCopiesEachFragment(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	cmd := packet(1)
	writePart(t, c, cmd[:11])
	clear(cmd[:11])
	writePart(t, c, cmd[11:])
	assert.Equal(t, packet(1), readPart(t, c, len(cmd)))
}

func TestConnPartialCommandLeavesOtherClientsFree(t *testing.T) {
	m := newMux(t, echo)
	a, b := newConn(t, m), newConn(t, m)
	writePart(t, a, packet(1)[:5])
	writePart(t, b, packet(2))
	assert.Equal(t, packet(2), readPart(t, b, 12))
}

func TestConnBufferedReplySurvivesAnotherCommand(t *testing.T) {
	m := newMux(t, echo)
	a, b := newConn(t, m), newConn(t, m)
	writePart(t, a, packet(1))
	writePart(t, b, packet(2))
	assert.Equal(t, packet(1), readPart(t, a, 12))
}

func TestConnReadsOnlyItsOwnReply(t *testing.T) {
	m := newMux(t, echo)
	a, b := newConn(t, m), newConn(t, m)
	writePart(t, a, packet(1))
	n, err := b.Read(make([]byte, 12))
	require.ErrorIs(t, err, ErrNoResponse)
	assert.Zero(t, n)
}

func TestConnEmptyReadPreservesReply(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	writePart(t, c, packet(1))
	n, err := c.Read(nil)
	require.NoError(t, err)
	assert.Zero(t, n)
	assert.Equal(t, packet(1), readPart(t, c, 12))
}

func TestConnShortReadPreservesRemainder(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	writePart(t, c, packet(1))
	first := readPart(t, c, 10)
	last := readPart(t, c, 2)
	assert.Equal(t, packet(1), append(first, last...))
}

func TestConnDrainedReplyCannotBeReadAgain(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	writePart(t, c, packet(1))
	readPart(t, c, 12)
	_, err := c.Read(make([]byte, 1))
	assert.ErrorIs(t, err, ErrNoResponse)
}

func TestConnSecondWritePreservesUnreadBytes(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	writePart(t, c, packet(1))
	readPart(t, c, 11)
	n, err := c.Write(packet(2))
	require.ErrorIs(t, err, ErrUnread)
	assert.Zero(t, n)
	assert.Equal(t, []byte{1}, readPart(t, c, 1))
}

func TestConnRecoversAfterInvalidHeader(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	cmd := withSize(packet(1), 9)
	writePart(t, c, cmd[:5])
	_, err := c.Write(cmd[5:])
	require.ErrorIs(t, err, ErrPacket)
	writePart(t, c, packet(2))
	assert.Equal(t, packet(2), readPart(t, c, 12))
}

func TestConnRejectsTrailingBytes(t *testing.T) {
	c := newConn(t, noSend(t))
	n, err := c.Write(append(packet(1), 2))
	require.ErrorIs(t, err, ErrPacket)
	assert.Zero(t, n)
}

func TestConnRejectsTwoCommandsInOneWrite(t *testing.T) {
	c := newConn(t, noSend(t))
	_, err := c.Write(append(packet(1), packet(2)...))
	assert.ErrorIs(t, err, ErrPacket)
}

func TestConnRejectsOversizedWrite(t *testing.T) {
	c := newConn(t, noSend(t))
	_, err := c.Write(make([]byte, MaxPacketSize+1))
	assert.ErrorIs(t, err, ErrPacket)
}

func TestConnLimitsCombinedFragments(t *testing.T) {
	c := newConn(t, noSend(t))
	writePart(t, c, withSize(packet(1), MaxPacketSize))
	_, err := c.Write(make([]byte, MaxPacketSize-11))
	assert.ErrorIs(t, err, ErrPacket)
}

func TestConnWriteReturnsTransportError(t *testing.T) {
	m := newMux(t, func([]byte) ([]byte, error) { return nil, io.ErrUnexpectedEOF })
	n, err := newConn(t, m).Write(packet(1))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Zero(t, n)
}

func TestConnCloseStopsWaitingWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, started, release := heldMux(t, echo)
		first := sendAsync(context.Background(), m, 1)
		await(t, started)
		c := newConn(t, m)
		queued := make(chan error, 1)
		go func() {
			_, err := c.Write(packet(2))
			queued <- err
		}()
		synctest.Wait()
		require.Empty(t, queued)
		require.NoError(t, c.Close())
		require.ErrorIs(t, await(t, queued), io.ErrClosedPipe)
		release()
		require.NoError(t, await(t, first).err)
	})
}

func TestConnCloseLeavesOtherClientsUsable(t *testing.T) {
	m := newMux(t, echo)
	a, b := newConn(t, m), newConn(t, m)
	writePart(t, a, packet(1))
	require.NoError(t, a.Close())
	writePart(t, b, packet(2))
	assert.Equal(t, packet(2), readPart(t, b, 12))
}

func TestClosedConnRejectsReads(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	writePart(t, c, packet(1))
	require.NoError(t, c.Close())
	_, err := c.Read(make([]byte, 1))
	assert.ErrorIs(t, err, io.ErrClosedPipe)
}

func TestClosedConnRejectsWrites(t *testing.T) {
	c := newConn(t, noSend(t))
	require.NoError(t, c.Close())
	_, err := c.Write(packet(1))
	assert.ErrorIs(t, err, io.ErrClosedPipe)
}

func TestConnCanDrainAfterMuxClose(t *testing.T) {
	m := newMux(t, echo)
	c := newConn(t, m)
	writePart(t, c, packet(1))
	require.NoError(t, m.Close())
	assert.Equal(t, packet(1), readPart(t, c, 12))
}

func TestConnRejectsPartialWriteAfterMuxClose(t *testing.T) {
	m := noSend(t)
	c := newConn(t, m)
	require.NoError(t, m.Close())
	_, err := c.Write(packet(1)[:2])
	assert.ErrorIs(t, err, ErrClosed)
}

// Keep a reference to the original bytes so these tests can distinguish
// clearing a buffer from dropping the connection's reference to it.
func TestCloseClearsPartialCommand(t *testing.T) {
	c := newConn(t, noSend(t))
	writePart(t, c, packet(1)[:11])
	data := c.command
	require.NoError(t, c.Close())
	assert.Nil(t, c.command)
	assert.Equal(t, make([]byte, 11), data)
}

func TestCloseClearsUnreadReply(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	writePart(t, c, packet(1))
	data := c.reply
	readPart(t, c, 5)
	require.NoError(t, c.Close())
	assert.Nil(t, c.reply)
	assert.Equal(t, make([]byte, 12), data)
}

func TestCloseDuringSendDiscardsLateReply(t *testing.T) {
	m, started, release := heldMux(t, echo)
	defer release()
	c := newConn(t, m)
	sent := make(chan error, 1)
	go func() {
		_, err := c.Write(packet(1))
		sent <- err
	}()
	await(t, started)
	closed := make(chan error, 1)
	go func() { closed <- c.Close() }()
	require.NoError(t, await(t, closed))
	release()
	require.NoError(t, await(t, sent))
	assert.Nil(t, c.reply)
}

func TestConnLeavesCallerBufferIntact(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	b := packet(1)
	writePart(t, c, b)
	require.NoError(t, c.Close())
	assert.Equal(t, packet(1), b)
}

func TestConnClearsCommandOnTransportPanic(t *testing.T) {
	var sent []byte
	m := newMux(t, func(cmd []byte) ([]byte, error) {
		sent = cmd
		panic("interrupted")
	})
	c := newConn(t, m)
	require.PanicsWithValue(t, "interrupted", func() { _, _ = c.Write(packet(1)) })
	assert.Equal(t, make([]byte, 12), sent)
}

func TestConnReadRacingClose(t *testing.T) {
	c := newConn(t, newMux(t, echo))
	writePart(t, c, packet(1))
	closing := make(chan error, 1)
	go func() { closing <- c.Close() }()
	buf := make([]byte, 12)
	n, err := c.Read(buf)
	require.NoError(t, await(t, closing))
	if err != nil {
		require.ErrorIs(t, err, io.ErrClosedPipe)
		assert.Zero(t, n)
		return
	}
	assert.Equal(t, packet(1), buf[:n])
}

func TestConnRejectsPartialWriteAfterDeviceFailure(t *testing.T) {
	m := newMux(t, func([]byte) ([]byte, error) { return nil, io.ErrUnexpectedEOF })
	c := newConn(t, m)
	_, err := m.Send(packet(1))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	_, err = c.Write(packet(2)[:2])
	assert.ErrorIs(t, err, ErrClosed)
}
