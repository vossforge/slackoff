// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func library(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestEveryLibraryIsNamedOnceWithItsLicences(t *testing.T) {
	one := library(t, map[string]string{"LICENSE": "Licence of one.\n\n", "LICENSE-parts.md": "Parts of one.", "main.go": "package one"})
	two := library(t, map[string]string{"COPYING": "Licence of two."})
	list := "example.org/two\tv2.0.0\t" + two + "\n\nexample.org/one\tv1.0.0\t" + one + "\nexample.org/two\tv2.0.0\t" + two + "\n"

	var out bytes.Buffer
	if err := write(&out, parse([]byte(list))); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"example.org/one v1.0.0 (LICENSE)", "Licence of one.\n", "example.org/one v1.0.0 (LICENSE-parts.md)", "Parts of one.", "example.org/two v2.0.0 (COPYING)", "Licence of two."} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing in:\n%s", want, text)
		}
	}
	if strings.Count(text, "example.org/two") != 1 || strings.Contains(text, "package one") {
		t.Errorf("a library twice, or a file that is no licence:\n%s", text)
	}
	if strings.Index(text, "example.org/one") > strings.Index(text, "example.org/two") {
		t.Error("the libraries are not in order")
	}
}

func TestALibraryWithoutALicenceStopsTheBuild(t *testing.T) {
	bare := library(t, map[string]string{"main.go": "package bare"})
	err := write(&bytes.Buffer{}, []module{{"example.org/bare", "v0.1.0", bare}})
	if err == nil || !strings.Contains(err.Error(), "example.org/bare") {
		t.Fatalf("want an error that names the library, got %v", err)
	}
}
