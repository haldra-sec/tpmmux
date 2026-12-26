// Copyright Haldra B.V. 2026
// SPDX-License-Identifier: Apache-2.0

//go:build integration && cgo

package integration_test

import (
	"encoding/binary"
	"testing"

	canonical "github.com/canonical/go-tpm2"
	legacy "github.com/google/go-tpm/legacy/tpm2"
	"github.com/google/go-tpm/tpm2"
	"github.com/haldra-sec/tpmmux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClockDoesNotGoBackwards(t *testing.T) {
	m := packetMux(t, openSimulator(t))
	before, err := (tpm2.ReadClock{}).Execute(m)
	require.NoError(t, err)
	after, err := (tpm2.ReadClock{}).Execute(m)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, after.CurrentTime.ClockInfo.Clock, before.CurrentTime.ClockInfo.Clock)
}

func TestCanonicalClientReadsDeviceManufacturer(t *testing.T) {
	sim := openSimulator(t)
	want, err := legacy.GetManufacturer(sim)
	require.NoError(t, err)
	ctx := canonicalClient(t, packetMux(t, sim))
	got, err := ctx.GetManufacturer()
	require.NoError(t, err)
	assert.Equal(t, canonical.TPMManufacturer(binary.BigEndian.Uint32(want)), got)
}

func TestStreamClientReadsDevicePCR(t *testing.T) {
	sim := openSimulator(t)
	want, err := legacy.ReadPCR(sim, 0, legacy.AlgSHA256)
	require.NoError(t, err)
	m := tpmmux.NewFromReadWriter(sim)
	closeAfter(t, m)
	c := m.Conn()
	closeAfter(t, c)
	got, err := legacy.ReadPCR(c, 0, legacy.AlgSHA256)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestConcurrentClientsOnPacketTransport(t *testing.T) {
	checkReplies(t, packetMux(t, openSimulator(t)))
}

func TestConcurrentClientsOnRawStream(t *testing.T) {
	m := tpmmux.NewFromReadWriter(openSimulator(t))
	closeAfter(t, m)
	checkReplies(t, m)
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

func TestClosingMuxReturnsDeviceToOwner(t *testing.T) {
	sim := openSimulator(t)
	m := packetMux(t, sim)
	require.NoError(t, m.Close())
	_, _, err := legacy.ReadClock(sim)
	assert.NoError(t, err)
}

func TestNewMuxAfterSimulatorReset(t *testing.T) {
	sim := openSimulator(t)
	m := packetMux(t, sim)
	before, err := (tpm2.ReadClock{}).Execute(m)
	require.NoError(t, err)
	require.NoError(t, m.Close())

	require.NoError(t, sim.Reset())
	after, err := (tpm2.ReadClock{}).Execute(packetMux(t, sim))
	require.NoError(t, err)
	assert.Greater(t, after.CurrentTime.ClockInfo.ResetCount, before.CurrentTime.ClockInfo.ResetCount)
}
