// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Command pack turns every folder inside the given directory into a
// .tar.gz archive of the same name and writes checksums.txt next to them.
//
// It exists so that release archives look the same whoever builds them: the
// usual tar programs write the builder's user name into every archive.
// Here every entry belongs to nobody, carries one fixed time, and a program
// that still contains the builder's home folder is refused.
//
// Usage: go run ./tools/pack dist
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: pack <directory>")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "pack:", err)
		os.Exit(1)
	}
}

func run(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	when := buildTime()
	home, _ := os.UserHomeDir()
	var sums bytes.Buffer
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name() + ".tar.gz"
		sum, err := pack(dir, e.Name(), name, when, home)
		if err != nil {
			return fmt.Errorf("%s: %w", e.Name(), err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sum, name)
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
		fmt.Println("packed", name)
	}
	if sums.Len() == 0 {
		return errors.New("nothing to pack")
	}
	return os.WriteFile(filepath.Join(dir, "checksums.txt"), sums.Bytes(), 0o644)
}

// buildTime is the time written into every archive entry: the one named by
// SOURCE_DATE_EPOCH (the usual way to ask for a repeatable build), else the
// start of 2026.
func buildTime() time.Time {
	if s, err := strconv.ParseInt(os.Getenv("SOURCE_DATE_EPOCH"), 10, 64); err == nil && s > 0 {
		return time.Unix(s, 0).UTC()
	}
	return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
}

func pack(dir, folder, archive string, when time.Time, home string) ([]byte, error) {
	files, err := os.ReadDir(filepath.Join(dir, folder))
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name() < files[j].Name() })

	var out bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	tw := tar.NewWriter(zw)
	for _, f := range files {
		if !f.Type().IsRegular() {
			return nil, fmt.Errorf("%s is not a plain file", f.Name())
		}
		body, err := os.ReadFile(filepath.Join(dir, folder, f.Name()))
		if err != nil {
			return nil, err
		}
		info, err := f.Info()
		if err != nil {
			return nil, err
		}
		mode := int64(0o644)
		if info.Mode()&0o111 != 0 {
			mode = 0o755
			if home != "" && bytes.Contains(body, []byte(home)) {
				return nil, fmt.Errorf("%s contains the builder's home folder; build it with -trimpath", f.Name())
			}
		}
		head := &tar.Header{Name: folder + "/" + f.Name(), Mode: mode, Size: int64(len(body)), ModTime: when, Format: tar.FormatUSTAR}
		if err := tw.WriteHeader(head); err != nil {
			return nil, err
		}
		if _, err := tw.Write(body); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	sum := sha256.Sum256(out.Bytes())
	file, err := os.OpenFile(filepath.Join(dir, archive), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(file, &out); err != nil {
		file.Close()
		return nil, err
	}
	return sum[:], file.Close()
}
