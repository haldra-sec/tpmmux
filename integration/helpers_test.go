// Copyright Haldra B.V. 2026
// SPDX-License-Identifier: Apache-2.0

//go:build cgo

package integration_test

import (
	"io"
	"testing"

	canonical "github.com/canonical/go-tpm2"
	"github.com/google/go-tpm-tools/simulator"
	"github.com/google/go-tpm/tpm2/transport"
	"github.com/haldra-sec/tpmmux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Canonical opens a transport for each TPM context.
type device struct{ mux *tpmmux.Mux }

func (d device) Open() (canonical.Transport, error) { return d.mux.Conn(), nil }
func (d device) String() string                     { return "tpmmux" }

func closeAfter(t *testing.T, c io.Closer) {
	t.Helper()
	t.Cleanup(func() { assert.NoError(t, c.Close()) })
}

func openSimulator(t *testing.T) *simulator.Simulator {
	t.Helper()
	sim, err := simulator.Get()
	require.NoError(t, err)
	closeAfter(t, sim)
	return sim
}

func packetMux(t *testing.T, sim io.ReadWriter) *tpmmux.Mux {
	t.Helper()
	m := tpmmux.New(transport.FromReadWriter(sim))
	closeAfter(t, m)
	return m
}

func canonicalClient(t *testing.T, m *tpmmux.Mux) *canonical.TPMContext {
	t.Helper()
	ctx, err := canonical.OpenTPMDevice(device{m})
	require.NoError(t, err)
	closeAfter(t, ctx)
	return ctx
}

// Start an independent client call. Check its result on the test goroutine.
func start[T any](t *testing.T, call func() (T, error)) func() T {
	t.Helper()
	var value T
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		value, err = call()
	}()
	t.Cleanup(func() { <-done })
	return func() T {
		t.Helper()
		<-done
		require.NoError(t, err)
		return value
	}
}
