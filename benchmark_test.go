// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package tpmmux

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Use the same in-memory echo for each transport so device latency stays
// out of the timings. The first exchange allocates any reusable buffers.
func benchmarkSend(b *testing.B, device Transport, cmd []byte) {
	b.Helper()
	reply, err := device.Send(cmd)
	require.NoError(b, err)
	require.Equal(b, cmd, reply)

	b.ReportAllocs()
	for b.Loop() {
		if _, err := device.Send(cmd); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDirectSend(b *testing.B) {
	benchmarkSend(b, fake(echo), packet(1))
}

func BenchmarkMuxSend(b *testing.B) {
	benchmarkSend(b, newMux(b, echo), packet(1))
}

func BenchmarkMuxSend4KiB(b *testing.B) {
	const size = 4 << 10
	cmd := make([]byte, size)
	copy(cmd, packet(1))
	benchmarkSend(b, newMux(b, echo), withSize(cmd, size))
}

func BenchmarkRawStreamSend(b *testing.B) {
	m := NewFromReadWriter(new(bytes.Buffer))
	b.Cleanup(func() { assert.NoError(b, m.Close()) })
	benchmarkSend(b, m, packet(1))
}

func BenchmarkMuxSendParallel(b *testing.B) {
	m := newMux(b, echo)
	cmd := packet(1)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := m.Send(cmd); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func BenchmarkConnRoundTrip(b *testing.B) {
	c := newConn(b, newMux(b, echo))
	cmd := packet(1)
	reply := make([]byte, len(cmd))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := c.Write(cmd); err != nil {
			b.Fatal(err)
		}
		if _, err := io.ReadFull(c, reply); err != nil {
			b.Fatal(err)
		}
	}
	assert.Equal(b, cmd, reply)
}
