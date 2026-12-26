// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

//go:build tpmdevice

package integration_test

import (
	"os"
	"testing"

	"github.com/google/go-tpm/tpm2/transport/linuxtpm"
	"github.com/haldra-sec/tpmmux"
	"github.com/stretchr/testify/require"
)

func TestDevicePacketTransport(t *testing.T) {
	dev, err := linuxtpm.Open("/dev/tpmrm0")
	require.NoError(t, err)
	closeAfter(t, dev)
	m := tpmmux.New(dev)
	closeAfter(t, m)
	checkReplies(t, m)
}

func TestDeviceRawStream(t *testing.T) {
	dev, err := os.OpenFile("/dev/tpmrm0", os.O_RDWR, 0)
	require.NoError(t, err)
	closeAfter(t, dev)
	m := tpmmux.NewFromReadWriter(dev)
	closeAfter(t, m)
	checkReplies(t, m)
}
