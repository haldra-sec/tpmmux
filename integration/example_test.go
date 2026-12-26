// Copyright Haldra B.V. 2026
// SPDX-License-Identifier: Apache-2.0

//go:build cgo

package integration_test

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"math/big"
	"testing"

	canonical "github.com/canonical/go-tpm2"
	"github.com/canonical/go-tpm2/objectutil"
	"github.com/google/go-tpm/tpm2"
	"github.com/haldra-sec/tpmmux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSigningExample uses one key for two concurrent requests. Canonical's
// client creates the key and Google's client signs both messages.
func TestSigningExample(t *testing.T) {
	mux := packetMux(t, openSimulator(t))
	key, public := signingKey(t, canonicalClient(t, mux))

	first := sha256.Sum256([]byte("first"))
	second := sha256.Sum256([]byte("second"))
	a := start(t, func() (*tpm2.SignResponse, error) { return sign(mux, key, first) })
	b := start(t, func() (*tpm2.SignResponse, error) { return sign(mux, key, second) })

	checkSignature(t, public, first, a())
	checkSignature(t, public, second, b())
}

func signingKey(t *testing.T, ctx *canonical.TPMContext) (tpm2.NamedHandle, *ecdsa.PublicKey) {
	t.Helper()
	template := objectutil.NewECCKeyTemplate(objectutil.UsageSign,
		objectutil.WithECCScheme(canonical.ECCSchemeECDSA, canonical.HashAlgorithmSHA256))
	k, public, _, _, _, err := ctx.CreatePrimary(ctx.OwnerHandleContext(), nil, template, nil, nil, nil)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, ctx.FlushContext(k)) })
	key := tpm2.NamedHandle{
		Handle: tpm2.TPMHandle(k.Handle()),
		Name:   tpm2.TPM2BName{Buffer: k.Name()},
	}
	pub, ok := public.Public().(*ecdsa.PublicKey)
	require.True(t, ok)
	return key, pub
}

func sign(mux *tpmmux.Mux, key tpm2.NamedHandle, digest [32]byte) (*tpm2.SignResponse, error) {
	return (tpm2.Sign{
		KeyHandle:  key,
		Digest:     tpm2.TPM2BDigest{Buffer: digest[:]},
		Validation: tpm2.TPMTTKHashCheck{Tag: tpm2.TPMSTHashCheck},
	}).Execute(mux)
}

func checkSignature(t *testing.T, pub *ecdsa.PublicKey, digest [32]byte, reply *tpm2.SignResponse) {
	t.Helper()
	sig, err := reply.Signature.Signature.ECDSA()
	require.NoError(t, err)
	r := new(big.Int).SetBytes(sig.SignatureR.Buffer)
	s := new(big.Int).SetBytes(sig.SignatureS.Buffer)
	assert.True(t, ecdsa.Verify(pub, digest[:], r, s))
}
