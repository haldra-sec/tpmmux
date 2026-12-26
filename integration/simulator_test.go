// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

//go:build cgo

package integration_test

import (
	"io"
	"testing"

	"github.com/google/go-tpm-tools/simulator"
	"github.com/google/go-tpm/tpm2/transport"
	"github.com/haldra-sec/tpmmux"
	"github.com/stretchr/testify/require"
)

func openSimulator(t testing.TB) *simulator.Simulator {
	t.Helper()
	sim, err := simulator.Get()
	require.NoError(t, err)
	closeAfter(t, sim)
	return sim
}

func packetMux(t testing.TB, sim io.ReadWriter) *tpmmux.Mux {
	t.Helper()
	m := tpmmux.New(transport.FromReadWriter(sim))
	closeAfter(t, m)
	return m
}
