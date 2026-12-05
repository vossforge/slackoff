// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestFromSourceReadsTheDiskFirst(t *testing.T) {
	src := t.TempDir()
	static := filepath.Join(src, "web", "static")
	if err := os.MkdirAll(static, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(static, "index.html"), "from disk")
	files := FromSource(src)
	if got := read(t, files, "index.html"); got != "from disk" {
		t.Fatalf("index.html = %q, want the copy on disk", got)
	}
	// A change on disk shows at once.
	write(t, filepath.Join(static, "index.html"), "changed")
	if got := read(t, files, "index.html"); got != "changed" {
		t.Fatalf("after a change: %q", got)
	}
	// What is not on disk comes from the built-in copy.
	embedded, _ := fs.ReadFile(Static(), "app.css")
	if got := read(t, files, "app.css"); got != string(embedded) {
		t.Fatal("app.css did not come from the built-in copy")
	}
}

func TestFromSourceWithoutTheFolderIsTheBuiltInCopy(t *testing.T) {
	files := FromSource(t.TempDir())
	embedded, _ := fs.ReadFile(Static(), "index.html")
	if got := read(t, files, "index.html"); got != string(embedded) {
		t.Fatal("index.html did not come from the built-in copy")
	}
}

func TestFromSourceServesNothingOutsideItsFolder(t *testing.T) {
	src := t.TempDir()
	static := filepath.Join(src, "web", "static")
	if err := os.MkdirAll(static, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(src, "go.mod"), "secret")
	if err := os.Symlink(filepath.Join(src, "go.mod"), filepath.Join(static, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, filepath.Join(static, "up")); err != nil {
		t.Fatal(err)
	}
	files := FromSource(src)
	for _, name := range []string{"../go.mod", "../../go.mod", "/go.mod", "link.txt", "up/go.mod", "./go.mod", ""} {
		if f, err := files.Open(name); err == nil {
			b := make([]byte, 16)
			n, _ := f.Read(b)
			f.Close()
			if string(b[:n]) == "secret" {
				t.Errorf("%q was served from outside web/static", name)
			}
		}
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, files fs.FS, name string) string {
	t.Helper()
	b, err := fs.ReadFile(files, name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return string(b)
}
