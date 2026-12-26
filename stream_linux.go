// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

package tpmmux

import (
	"io"
	"os"
	"syscall"
)

func deviceStream(rw io.ReadWriter) io.ReadWriter {
	f, ok := rw.(*os.File)
	if !ok {
		return rw
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return rw
	}
	return &linuxTPM{f}
}

type linuxTPM struct{ *os.File }

// A nonblocking write to a Linux TPM queues the command. Until the reply
// arrives, read can return zero instead of EAGAIN. Let the Go poller wait
// in both cases. Calling File.Fd would disable the caller's deadlines.
func (d *linuxTPM) Read(p []byte) (int, error) {
	raw, err := d.SyscallConn()
	if err != nil {
		return 0, err
	}
	var n int
	var readErr error
	err = raw.Read(func(fd uintptr) bool {
		for {
			n, readErr = syscall.Read(int(fd), p)
			if readErr != syscall.EINTR {
				break
			}
		}
		return readErr != syscall.EAGAIN && (n != 0 || readErr != nil)
	})
	if err != nil {
		return 0, err
	}
	if readErr != nil {
		return 0, os.NewSyscallError("read", readErr)
	}
	return n, nil
}
