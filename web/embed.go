// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package web carries the browser client inside the binary.
package web

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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

// FromSource returns the client's files as they are now in a copy of the
// app's own code: the folder web/static in source, read from disk on every
// request, so a change there shows on the next reload. A file that is not
// there comes from the built-in copy. Nothing outside web/static is served,
// also not through a symbolic link that points out of it.
func FromSource(source string) fs.FS {
	return overlay{dir: filepath.Join(source, "web", "static"), base: Static()}
}

type overlay struct {
	dir  string
	base fs.FS
}

func (o overlay) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	root, err := os.OpenRoot(o.dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return o.base.Open(name)
		}
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return o.base.Open(name)
	}
	if err != nil {
		return nil, err
	}
	return f, nil
}
