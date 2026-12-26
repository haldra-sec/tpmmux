# Testing tpmmux

Run `go test ./...` at the root of the repo to test the mux with Go 1.23
or later. Add `-race` to check concurrent use.

The integration tests use [Google's TPM simulator][simulator]. They run
in a separate Go module so the mux itself has no dependency on cgo or
OpenSSL. You don't need a TPM.

## With Docker

From the root of the repo, build the test binary and run it.

```sh
docker build -f integration/Dockerfile -t tpmmux-test .
docker run --rm --network=none tpmmux-test
```

Rebuild after changing the code. The image includes the tests and the
simulator.

## With Go

You'll need Go 1.24 or later, a C compiler and the OpenSSL headers
(`libssl-dev` on Debian or `openssl` with Homebrew).

```sh
cd integration
go test -race -shuffle=on -tags=integration ./...
```

[simulator]: https://pkg.go.dev/github.com/google/go-tpm-tools/simulator
