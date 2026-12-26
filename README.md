# tpmmux

`tpmmux` is a Go library for multiplexing a single TPM 2.0 connection.

On Linux, the file permissions on `/dev/tpmrm0` give you no way to
limit a process to a particular set of TPM commands.

We prefer to put one small daemon in the [`tss` group][udev] and decide
there which programs can do what. We can let a monitoring agent read
the PCRs and a web server sign with a particular key without giving
either of them direct access to the TPM.

We wrote `tpmmux` so the goroutines handling those requests can share
the daemon's open connection, even if they use different TPM libraries.

## Use it

```sh
go get github.com/haldra-sec/tpmmux
```

Wrap an open [go-tpm transport]. For a raw TPM stream, use
`tpmmux.NewFromReadWriter(device)`.

```go
mux := tpmmux.New(device)
defer mux.Close()
```

In the signing handler, `key` is the ECDSA key we chose for the web
server. The server supplies a SHA-256 digest.

```go
sign := func(digest [32]byte) (*tpm2.SignResponse, error) {
	return (tpm2.Sign{
		KeyHandle:  key,
		Digest:     tpm2.TPM2BDigest{Buffer: digest[:]},
		Validation: tpm2.TPMTTKHashCheck{Tag: tpm2.TPMSTHashCheck},
	}).Execute(mux)
}
```

The mux sends one command at a time and leaves the device open on
close. Give each client that expects an `io.ReadWriter` its own
`mux.Conn()`. Anyone with a connection can send arbitrary TPM commands.

## Try it locally

The [example] uses Canonical's and Google's Go clients on the same
simulator. It needs Go 1.24 or later and a C compiler.

```sh
go test -race ./...
(cd integration && go test -race -tags=integration ./...)
```

[udev]: https://github.com/tpm2-software/tpm2-tss/blob/master/dist/tpm-udev.rules
[go-tpm transport]: https://pkg.go.dev/github.com/google/go-tpm/tpm2/transport#TPM
[example]: integration/example_test.go
