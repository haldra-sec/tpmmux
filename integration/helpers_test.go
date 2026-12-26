// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package integration_test

import (
	"io"
	"testing"

	canonical "github.com/canonical/go-tpm2"
	legacy "github.com/google/go-tpm/legacy/tpm2"
	"github.com/google/go-tpm/tpm2"
	"github.com/haldra-sec/tpmmux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Canonical opens a transport for each TPM context.
type device struct{ mux *tpmmux.Mux }

func (d device) Open() (canonical.Transport, error) { return d.mux.Conn(), nil }
func (d device) String() string                     { return "tpmmux" }

func closeAfter(t testing.TB, c io.Closer) {
	t.Helper()
	t.Cleanup(func() { assert.NoError(t, c.Close()) })
}

func canonicalClient(t *testing.T, m *tpmmux.Mux) *canonical.TPMContext {
	t.Helper()
	ctx, err := canonical.OpenTPMDevice(device{m})
	require.NoError(t, err)
	closeAfter(t, ctx)
	return ctx
}

// Use three commands with different reply formats so a mix-up is observable.
func checkReplies(t *testing.T, m *tpmmux.Mux) {
	t.Helper()
	ctx := canonicalClient(t, m)
	c := m.Conn()
	closeAfter(t, c)
	id := start(t, func() (canonical.TPMManufacturer, error) { return ctx.GetManufacturer() })
	pcr := start(t, func() ([]byte, error) { return legacy.ReadPCR(c, 0, legacy.AlgSHA256) })
	clock, err := (tpm2.ReadClock{}).Execute(m)
	require.NoError(t, err)
	assert.NotNil(t, clock)
	assert.NotZero(t, id())
	assert.Len(t, pcr(), 32)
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
