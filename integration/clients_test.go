//go:build integration

package integration_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"sync"
	"testing"

	canonical "github.com/canonical/go-tpm2"
	"github.com/google/go-tpm-tools/simulator"
	legacy "github.com/google/go-tpm/legacy/tpm2"
	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport"
	"github.com/haldra-sec/tpmmux"
)

// Canonical opens a transport for each TPM context.
type device struct{ mux *tpmmux.Mux }

func (d device) Open() (canonical.Transport, error) { return d.mux.Conn(), nil }
func (d device) String() string                     { return "tpmmux" }

func closeForTest(t *testing.T, c io.Closer) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
}

func TestMixedClients(t *testing.T) {
	t.Run("packets", func(t *testing.T) {
		checkClients(t, func(rw io.ReadWriter) *tpmmux.Mux {
			return tpmmux.New(transport.FromReadWriter(rw))
		})
	})
	t.Run("stream", func(t *testing.T) {
		checkClients(t, tpmmux.NewFromReadWriter)
	})
}

func checkClients(t *testing.T, newMux func(io.ReadWriter) *tpmmux.Mux) {
	sim, err := simulator.Get()
	if err != nil {
		t.Fatal(err)
	}
	defer closeForTest(t, sim)

	// Read the expected values directly before handing the simulator to the mux.
	pcr, err := legacy.ReadPCR(sim, 0, legacy.AlgSHA256)
	if err != nil {
		t.Fatal(err)
	}
	id, err := legacy.GetManufacturer(sim)
	if err != nil {
		t.Fatal(err)
	}
	manufacturer := canonical.TPMManufacturer(binary.BigEndian.Uint32(id))
	mux := newMux(sim)
	defer closeForTest(t, mux)

	const rounds = 100
	start := make(chan struct{})
	var wg sync.WaitGroup
	run := func(client func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			client()
		}()
	}

	for range 4 {
		run(func() {
			ctx, err := canonical.OpenTPMDevice(device{mux})
			if err != nil {
				t.Error(err)
				return
			}
			defer closeForTest(t, ctx)
			for range rounds {
				got, err := ctx.GetManufacturer()
				if err != nil || got != manufacturer {
					t.Errorf("GetManufacturer: got %v, %v, want %v", got, err, manufacturer)
					return
				}
			}
		})
		run(func() {
			conn := mux.Conn()
			defer closeForTest(t, conn)
			for range rounds {
				got, err := legacy.ReadPCR(conn, 0, legacy.AlgSHA256)
				if err != nil || !bytes.Equal(got, pcr) {
					t.Errorf("ReadPCR: got %x, %v, want %x", got, err, pcr)
					return
				}
			}
		})
		run(func() {
			var last uint64
			for range rounds {
				rsp, err := (tpm2.ReadClock{}).Execute(mux)
				if err != nil {
					t.Error(err)
					return
				}
				if rsp.CurrentTime.Time < last {
					t.Errorf("ReadClock went backwards from %d to %d", last, rsp.CurrentTime.Time)
					return
				}
				last = rsp.CurrentTime.Time
			}
		})
	}
	close(start)
	wg.Wait()

	closeForTest(t, mux)
	if _, _, err := legacy.ReadClock(sim); err != nil {
		t.Fatalf("reading the device after closing the mux: %v", err)
	}
}
