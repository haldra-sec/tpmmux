// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package tpmmux

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Timeouts catch a stalled exchange. Channels establish the order of events.
func await[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timed out waiting for the mux")
		var zero T
		return zero
	}
}

// Hold the first command inside Send until the test releases it.
func heldMux(t *testing.T, send fake) (*Mux, <-chan struct{}, func()) {
	t.Helper()
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	m := newMux(t, func(cmd []byte) ([]byte, error) {
		once.Do(func() {
			close(started)
			<-release
		})
		return send(cmd)
	})
	resume := sync.OnceFunc(func() { close(release) })
	t.Cleanup(resume)
	return m, started, resume
}

type outcome struct {
	reply []byte
	err   error
}

func sendAsync(ctx context.Context, m *Mux, id byte) <-chan outcome {
	done := make(chan outcome, 1)
	go func() {
		reply, err := m.SendContext(ctx, packet(id))
		done <- outcome{reply, err}
	}()
	return done
}

func TestSendSerialisesCalls(t *testing.T) {
	var busy atomic.Bool
	m := newMux(t, func(cmd []byte) ([]byte, error) {
		assert.False(t, busy.Swap(true), "overlapping sends")
		defer busy.Store(false)
		return cmd, nil
	})
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := m.Send(packet(1))
			assert.NoError(t, err)
		}()
	}
	close(start)
	wg.Wait()
}

func TestConcurrentCallersGetTheirOwnReplies(t *testing.T) {
	m := newMux(t, echo)
	var replies [32]<-chan outcome
	for i := range replies {
		replies[i] = sendAsync(context.Background(), m, byte(i))
	}
	for i, reply := range replies {
		got := await(t, reply)
		require.NoError(t, got.err)
		assert.Equal(t, packet(byte(i)), got.reply)
	}
}

func TestCancelledCommandDoesNotReachDevice(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := noSend(t).SendContext(ctx, packet(1))
	assert.ErrorIs(t, err, context.Canceled)
}

func TestExpiredDeadlineDoesNotReachDevice(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer cancel()
	_, err := noSend(t).SendContext(ctx, packet(1))
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestCancelWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, started, release := heldMux(t, echo)
		first := sendAsync(context.Background(), m, 1)
		await(t, started)
		ctx, cancel := context.WithCancel(context.Background())
		second := sendAsync(ctx, m, 2)
		synctest.Wait()
		require.Empty(t, second)
		cancel()
		require.ErrorIs(t, await(t, second).err, context.Canceled)
		release()
		require.NoError(t, await(t, first).err)
	})
}

func TestCancelAfterDispatchReturnsReply(t *testing.T) {
	m, started, release := heldMux(t, echo)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := sendAsync(ctx, m, 1)
	await(t, started)
	cancel()
	release()
	got := await(t, done)
	require.NoError(t, got.err)
	assert.Equal(t, packet(1), got.reply)
}

func TestCloseWaitsForCurrentCommand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, started, release := heldMux(t, echo)
		first := sendAsync(context.Background(), m, 1)
		await(t, started)
		second := sendAsync(context.Background(), m, 2)
		synctest.Wait()
		require.Empty(t, second)
		closed := make(chan error, 1)
		go func() { closed <- m.Close() }()
		require.ErrorIs(t, await(t, second).err, ErrClosed)
		synctest.Wait()
		assert.Empty(t, closed)
		release()
		require.NoError(t, await(t, first).err)
		require.NoError(t, await(t, closed))
	})
}

func TestCloseIsIdempotent(t *testing.T) {
	m := noSend(t)
	require.NoError(t, m.Close())
	assert.NoError(t, m.Close())
}

func TestClosedMuxRejectsCommand(t *testing.T) {
	m := noSend(t)
	require.NoError(t, m.Close())
	_, err := m.Send(packet(1))
	assert.ErrorIs(t, err, ErrClosed)
}

func TestClosedMuxReportsClosedBeforeCheckingLength(t *testing.T) {
	m := noSend(t)
	require.NoError(t, m.Close())
	_, err := m.Send(nil)
	assert.ErrorIs(t, err, ErrClosed)
}

func TestTransportFailureWakesWaitingClients(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, started, release := heldMux(t, func([]byte) ([]byte, error) {
			return nil, io.ErrUnexpectedEOF
		})
		first := sendAsync(context.Background(), m, 1)
		await(t, started)
		var waiting [16]<-chan outcome
		for i := range waiting {
			waiting[i] = sendAsync(context.Background(), m, byte(i+2))
		}
		synctest.Wait()
		release()
		require.ErrorIs(t, await(t, first).err, io.ErrUnexpectedEOF)
		for _, result := range waiting {
			require.ErrorIs(t, await(t, result).err, ErrClosed)
		}
	})
}

func TestTransportFailurePreservesCompletedReplies(t *testing.T) {
	m := newMux(t, func(cmd []byte) ([]byte, error) {
		if cmd[11] == 1 {
			return cmd, nil
		}
		return nil, io.ErrUnexpectedEOF
	})
	c := newConn(t, m)
	writePart(t, c, packet(1))
	_, err := m.Send(packet(2))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Equal(t, packet(1), readPart(t, c, 12))
}

func TestTransportPanicStopsMux(t *testing.T) {
	m := newMux(t, func([]byte) ([]byte, error) { panic("interrupted") })
	require.PanicsWithValue(t, "interrupted", func() { _, _ = m.Send(packet(1)) })

	_, err := m.Send(packet(2))
	assert.ErrorIs(t, err, ErrClosed)
}

func TestConcurrentClose(t *testing.T) {
	m := noSend(t)
	const clients = 16
	done := make(chan error, clients)
	for range clients {
		go func() { done <- m.Close() }()
	}
	for range clients {
		require.NoError(t, await(t, done))
	}
}

func TestReplacementMuxUsesFreshTransport(t *testing.T) {
	old := newMux(t, func([]byte) ([]byte, error) { return nil, io.ErrUnexpectedEOF })
	_, err := old.Send(packet(1))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.NoError(t, old.Close())

	next := newMux(t, echo)
	got, err := next.Send(packet(2))
	require.NoError(t, err)
	assert.Equal(t, packet(2), got)
}
