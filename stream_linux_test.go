// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package tpmmux

import (
	"io"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStreamKeepsEOFOnRegularFiles(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "packets")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, f.Close()) })
	m := NewFromReadWriter(f)
	t.Cleanup(func() { assert.NoError(t, m.Close()) })

	_, err = m.Send(packet(1))
	assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

func TestLinuxTPMReadHonoursDeadline(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, r.Close()) })
	t.Cleanup(func() { assert.NoError(t, w.Close()) })
	require.NoError(t, r.SetReadDeadline(time.Now().Add(20*time.Millisecond)))

	dev := &linuxTPM{r}
	_, err = dev.Read(make([]byte, headerSize))
	assert.ErrorIs(t, err, os.ErrDeadlineExceeded)
}
