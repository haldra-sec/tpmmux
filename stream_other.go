// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package tpmmux

import "io"

func deviceStream(rw io.ReadWriter) io.ReadWriter { return rw }
