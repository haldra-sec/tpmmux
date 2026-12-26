# tpmmux

[![OpenSSF Scorecard][scorecard-badge]][scorecard] [![OpenSSF Baseline][baseline-badge]][baseline]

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

We open `/dev/tpmrm0` once and pass the mux to each [go-tpm] command.
Here's a complete program that reads the TPM's clock in milliseconds.

```go
package main

import (
	"fmt"

	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport/linuxtpm"
	"github.com/haldra-sec/tpmmux"
)

func main() {
	device, err := linuxtpm.Open("/dev/tpmrm0")
	if err != nil {
		panic(err)
	}
	defer device.Close()

	mux := tpmmux.New(device)
	defer mux.Close()

	reply, err := (tpm2.ReadClock{}).Execute(mux)
	if err != nil {
		panic(err)
	}
	fmt.Println(reply.CurrentTime.ClockInfo.Clock, "ms")
}
```

`mux.Close()` waits for the last command to finish and leaves the device
open. If you have a raw TPM stream, use `tpmmux.NewFromReadWriter(device)`.

If a library expects an `io.ReadWriter`, give each handler a connection
of its own.

```go
monitor := mux.Conn()
defer monitor.Close()

signer := mux.Conn()
defer signer.Close()
```

The handlers can run concurrently. Each reads its own replies and can
close its connection without affecting the other. The daemon still has
to check permissions. Both connections can send any TPM command.

[scorecard-badge]: https://api.scorecard.dev/projects/github.com/haldra-sec/tpmmux/badge
[scorecard]: https://scorecard.dev/viewer/?uri=github.com/haldra-sec/tpmmux
[baseline-badge]: https://www.bestpractices.dev/projects/18804/baseline
[baseline]: https://www.bestpractices.dev/projects/18804/baseline-1
[udev]: https://github.com/tpm2-software/tpm2-tss/blob/master/dist/tpm-udev.rules
[go-tpm]: https://pkg.go.dev/github.com/google/go-tpm/tpm2
