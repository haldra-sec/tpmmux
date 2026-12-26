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

Pass `mux` to a [go-tpm command][clock] just as you would `device`.
Here we read the TPM's clock in milliseconds.

```go
reply, err := (tpm2.ReadClock{}).Execute(mux)
if err != nil {
	return err
}
fmt.Println(reply.CurrentTime.ClockInfo.Clock)
```

If a library expects an `io.ReadWriter`, give it a connection of its own.

```go
monitor := mux.Conn()
defer monitor.Close()

signer := mux.Conn()
defer signer.Close()
```

The handlers can run concurrently. Each reads its own replies and can
close its connection without affecting the other. The daemon still has
to check permissions. Both connections can send any TPM command.

## Try it locally

The [signing example][example] uses Canonical's and Google's Go clients
on the same simulator. It needs Go 1.24 or later and a C compiler.

```sh
go test -race ./...
(cd integration && go test -race -tags=integration ./...)
```

[udev]: https://github.com/tpm2-software/tpm2-tss/blob/master/dist/tpm-udev.rules
[go-tpm transport]: https://pkg.go.dev/github.com/google/go-tpm/tpm2/transport#TPM
[clock]: https://pkg.go.dev/github.com/google/go-tpm/tpm2#ReadClock
[example]: integration/example_test.go
