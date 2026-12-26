// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

//go:build integration && cgo

package integration_test

import (
	"testing"

	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport"
	"github.com/stretchr/testify/require"
)

func BenchmarkReadClockDirect(b *testing.B) {
	benchmarkReadClock(b, transport.FromReadWriter(openSimulator(b)))
}

func BenchmarkReadClockMux(b *testing.B) {
	benchmarkReadClock(b, packetMux(b, openSimulator(b)))
}

func benchmarkReadClock(b *testing.B, device transport.TPM) {
	b.Helper()
	cmd := tpm2.ReadClock{}
	_, err := cmd.Execute(device)
	require.NoError(b, err)

	b.ReportAllocs()
	for b.Loop() {
		if _, err := cmd.Execute(device); err != nil {
			b.Fatal(err)
		}
	}
}
