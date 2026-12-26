package tpmmux

import (
	"context"
	"errors"
	"io"
)

var (
	// ErrUnread means the client must finish reading its previous reply.
	ErrUnread = errors.New("tpmmux: previous response has unread bytes")
	// ErrNoResponse means the client has no reply to read.
	ErrNoResponse = errors.New("tpmmux: no response pending")
)

// Conn is an [io.ReadWriteCloser] for one client. Call Read and Write
// sequentially. Close may run concurrently with either.
type Conn struct {
	mux     *Mux
	ctx     context.Context
	cancel  context.CancelFunc
	command []byte
	reply   []byte
}

// Conn gives a stream client its own connection to the mux. An unfinished
// command or an unread reply on one connection leaves the others free to run.
func (m *Mux) Conn() *Conn {
	ctx, cancel := context.WithCancel(context.Background())
	return &Conn{mux: m, ctx: ctx, cancel: cancel}
}

// Write accepts part or all of one TPM command. The last write sends the
// command and collects its reply. A bad length discards the command before
// it reaches the transport. Writing before reading the whole reply returns
// [ErrUnread].
func (c *Conn) Write(p []byte) (int, error) {
	if c.ctx.Err() != nil {
		return 0, io.ErrClosedPipe
	}
	select {
	case <-c.mux.stop:
		return 0, ErrClosed
	case <-c.mux.done:
		return 0, ErrClosed
	default:
	}
	if len(c.reply) > 0 {
		return 0, ErrUnread
	}
	if len(p) > MaxPacketSize-len(c.command) {
		c.command = nil
		return 0, ErrPacket
	}
	c.command = append(c.command, p...)
	if len(c.command) < headerSize {
		return len(p), nil
	}
	n, err := packetSize(c.command)
	if err != nil || len(c.command) > n {
		c.command = nil
		return 0, ErrPacket
	}
	if len(c.command) < n {
		return len(p), nil
	}
	cmd := c.command
	c.command = nil
	reply, err := c.mux.SendContext(c.ctx, cmd)
	if err != nil {
		if err == context.Canceled && c.ctx.Err() != nil {
			return 0, io.ErrClosedPipe
		}
		return 0, err
	}
	c.reply = reply
	return len(p), nil
}

// Read returns bytes from this client's reply. The last read with data
// returns a nil error. Further reads return [ErrNoResponse] until the
// client sends another command.
func (c *Conn) Read(p []byte) (int, error) {
	if c.ctx.Err() != nil {
		return 0, io.ErrClosedPipe
	}
	if len(p) == 0 {
		return 0, nil
	}
	if len(c.reply) == 0 {
		return 0, ErrNoResponse
	}
	n := copy(p, c.reply)
	c.reply = c.reply[n:]
	if len(c.reply) == 0 {
		c.reply = nil
	}
	return n, nil
}

// Close disconnects this client. A command already sent to the TPM still finishes.
func (c *Conn) Close() error {
	c.cancel()
	return nil
}
