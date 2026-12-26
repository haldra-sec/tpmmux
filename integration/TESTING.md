# Testing tpmmux

Both modules use the Go version in [go.mod](../go.mod). Run
`go test ./...` at the root of the repo to test the mux. Add `-race`
to check concurrent use.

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

You'll need a C compiler and the OpenSSL headers
(`libssl-dev` on Debian or `openssl` with Homebrew).

```sh
cd integration
go test -race -shuffle=on -tags=integration ./...
```

## With a Linux TPM

On a Linux machine where you can open `/dev/tpmrm0`, run this from
the root of the repo.

```sh
CGO_ENABLED=0 go test -C integration -tags=tpmdevice -count=1 -timeout=30s -v .
```

The two tests read the clock, manufacturer and SHA-256 PCR 0 through
the packet and stream transports. They leave the TPM state alone.
CI runs the same tests under QEMU with a fresh virtual TPM and the
Linux resource manager.

## Benchmarks

The root benchmarks use an in-memory echo to measure the cost of the
mux. The integration benchmarks send the same `ReadClock` command to
the simulator directly and through the mux. Run both from the repo root.

```sh
go test -run='^$' -bench=. -benchmem -count=10 -cpu=1,4 .
go test -C integration -tags=integration -run='^$' -bench=. -benchmem -count=10 .
```

Use the same machine and Go version for both sides of a comparison.
Leave off `-race` when measuring time and allocations.

[simulator]: https://pkg.go.dev/github.com/google/go-tpm-tools/simulator
