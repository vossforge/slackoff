// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package web carries the browser client inside the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:static
var files embed.FS

// Static returns the client's files.
func Static() fs.FS {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
