package tpmmux

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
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
func heldMux(t *testing.T) (*Mux, <-chan struct{}, func()) {
	t.Helper()
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	m := newMux(t, func(cmd []byte) ([]byte, error) {
		once.Do(func() {
			close(started)
			<-release
		})
		return cmd, nil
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
	m, started, release := heldMux(t)
	first := sendAsync(context.Background(), m, 1)
	await(t, started)
	ctx, cancel := context.WithCancel(context.Background())
	second := sendAsync(ctx, m, 2)
	cancel()
	require.ErrorIs(t, await(t, second).err, context.Canceled)
	release()
	require.NoError(t, await(t, first).err)
}

func TestCancelAfterDispatchReturnsReply(t *testing.T) {
	m, started, release := heldMux(t)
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
	m, started, release := heldMux(t)
	first := sendAsync(context.Background(), m, 1)
	await(t, started)
	closed := make(chan error, 1)
	go func() { closed <- m.Close() }()
	second := sendAsync(context.Background(), m, 2)
	require.ErrorIs(t, await(t, second).err, ErrClosed)
	assert.Empty(t, closed)
	release()
	require.NoError(t, await(t, first).err)
	require.NoError(t, await(t, closed))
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
