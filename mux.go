// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

// Package tpmmux lets Go clients share an open TPM 2.0 connection.
//
// A [Mux] sends one command at a time and reads the whole reply before
// sending the next command. Clients that work with packets can call
// [Mux.Send] directly. Give each stream client its own [Mux.Conn].
//
// Clients share the same TPM state and privileges. They must agree on who
// owns each handle and session, and coordinate any sequence of commands
// that must run together.
package tpmmux

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
)

// Transport exchanges one complete TPM command for one complete response.
// A TPM error code belongs in a valid response packet. A Go error means the
// transport itself failed and must be treated as unusable.
// Send must finish using command before it returns.
type Transport interface {
	Send(command []byte) ([]byte, error)
}

// MaxPacketSize is the largest command or reply, in bytes, including its header.
const MaxPacketSize = 1 << 20

const headerSize = 10

var (
	// ErrClosed means the mux has closed or its transport has failed.
	ErrClosed = errors.New("tpmmux: closed")
	// ErrPacket means a packet is too short, too large or has the wrong length.
	ErrPacket = errors.New("tpmmux: invalid packet size")
)

// packetSize requires a complete TPM header. It checks lengths, leaving the
// contents, including TPM response codes, to the SDK.
func packetSize(b []byte) (int, error) {
	if len(b) < headerSize {
		return 0, ErrPacket
	}
	n := binary.BigEndian.Uint32(b[2:6])
	if n < headerSize || n > MaxPacketSize {
		return 0, ErrPacket
	}
	return int(n), nil
}

func complete(b []byte) bool {
	n, err := packetSize(b)
	return err == nil && n == len(b)
}

// Mux shares a [Transport] between concurrent callers. Create one with [New].
type Mux struct {
	exchange func([]byte) ([]byte, error)
	busy     chan struct{}
	stop     chan struct{}
	once     sync.Once
}

// New borrows t. Route all commands through the mux until [Mux.Close] returns.
// The caller remains responsible for closing t.
func New(t Transport) *Mux {
	return startMux(func(cmd []byte) ([]byte, error) {
		reply, err := t.Send(cmd)
		if err != nil {
			return nil, err
		}
		if !complete(reply) {
			return nil, fmt.Errorf("response: %w", ErrPacket)
		}
		// The transport may reuse its reply storage on the next send.
		return bytes.Clone(reply), nil
	})
}

// Each adapter returns one complete reply owned by the caller.
func startMux(exchange func([]byte) ([]byte, error)) *Mux {
	return &Mux{
		exchange: exchange,
		busy:     make(chan struct{}, 1),
		stop:     make(chan struct{}),
	}
}

// Send exchanges one complete command for its reply. The caller owns the
// returned bytes. A TPM error code is part of the reply. A transport error
// or an invalid reply stops the mux and later calls return [ErrClosed].
func (m *Mux) Send(command []byte) ([]byte, error) {
	return m.SendContext(context.Background(), command)
}

// SendContext is like [Mux.Send], but ctx can cancel the wait for a turn.
// Once the command has been sent, it waits for the reply even if ctx expires.
// The mux never retries a command.
func (m *Mux) SendContext(ctx context.Context, command []byte) ([]byte, error) {
	if m.stopped() {
		return nil, ErrClosed
	}
	if !complete(command) {
		return nil, ErrPacket
	}
	// The caller holds the transport for one complete exchange. Waiting
	// on a channel lets queued callers cancel without a worker goroutine.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-m.stop:
		return nil, ErrClosed
	case m.busy <- struct{}{}:
	}
	defer func() { <-m.busy }()

	// Close or cancellation can race with the previous caller finishing.
	if m.stopped() {
		return nil, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// A failed or interrupted exchange can leave reply bytes on the
	// transport. Stop the mux before releasing it, even on a panic.
	success := false
	defer func() {
		if !success {
			m.stopAccepting()
		}
	}()
	reply, err := m.exchange(command)
	success = err == nil
	return reply, err
}

func (m *Mux) stopped() bool {
	select {
	case <-m.stop:
		return true
	default:
		return false
	}
}

func (m *Mux) stopAccepting() {
	m.once.Do(func() { close(m.stop) })
}

// Close rejects new commands and waits for the current exchange to finish.
// The underlying transport stays open. Set any I/O deadlines on that transport.
func (m *Mux) Close() error {
	m.stopAccepting()
	// Take a turn to wait for the last exchange, then let other closers in.
	m.busy <- struct{}{}
	<-m.busy
	return nil
}
