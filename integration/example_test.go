//go:build cgo

package integration_test

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"fmt"
	"io"
	"math/big"
	"sync"

	canonical "github.com/canonical/go-tpm2"
	"github.com/canonical/go-tpm2/objectutil"
	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport/simulator"
	"github.com/haldra-sec/tpmmux"
)

// Canonical opens a transport for each TPM context.
type device struct{ mux *tpmmux.Mux }

func (d device) Open() (canonical.Transport, error) { return d.mux.Conn(), nil }
func (d device) String() string                     { return "tpmmux" }

func Example() {
	sim, err := simulator.OpenSimulator()
	check(err)
	defer mustClose(sim)

	mux := tpmmux.New(sim)
	defer mustClose(mux)

	// The service loads its key once, using Canonical's client.
	ctx, err := canonical.OpenTPMDevice(device{mux})
	check(err)
	defer mustClose(ctx)
	template := objectutil.NewECCKeyTemplate(objectutil.UsageSign,
		objectutil.WithECCScheme(canonical.ECCSchemeECDSA, canonical.HashAlgorithmSHA256))
	k, public, _, _, _, err := ctx.CreatePrimary(ctx.OwnerHandleContext(), nil, template, nil, nil, nil)
	check(err)
	defer func() { check(ctx.FlushContext(k)) }()

	key := tpm2.NamedHandle{
		Handle: tpm2.TPMHandle(k.Handle()),
		Name:   tpm2.TPM2BName{Buffer: k.Name()},
	}

	// After authorising a request, the service signs with Google's client.
	// The request supplies the digest. The service chooses the key.
	sign := func(digest [32]byte) (*tpm2.SignResponse, error) {
		return (tpm2.Sign{
			KeyHandle:  key,
			Digest:     tpm2.TPM2BDigest{Buffer: digest[:]},
			Validation: tpm2.TPMTTKHashCheck{Tag: tpm2.TPMSTHashCheck},
		}).Execute(mux)
	}

	// Check that each caller gets a signature over its own message.
	pub := public.Public().(*ecdsa.PublicKey)
	var wg sync.WaitGroup
	for _, message := range []string{"first", "second"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			digest := sha256.Sum256([]byte(message))
			reply, err := sign(digest)
			check(err)
			sig, err := reply.Signature.Signature.ECDSA()
			check(err)
			r := new(big.Int).SetBytes(sig.SignatureR.Buffer)
			s := new(big.Int).SetBytes(sig.SignatureS.Buffer)
			if !ecdsa.Verify(pub, digest[:], r, s) {
				panic("invalid signature")
			}
		}()
	}
	wg.Wait()
	fmt.Println("Both signatures verified.")
	// Output: Both signatures verified.
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func mustClose(c io.Closer) { check(c.Close()) }
