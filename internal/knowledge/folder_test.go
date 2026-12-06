// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package knowledge

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// notes makes a made-up notes folder, the way a notes app keeps one.
func notes(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "My notes")
	files := map[string]string{
		"projects/shop.md":         "# The shop\n\nSells tea online.",
		"people/rosa.md":           "# Rosa Lin",
		".obsidian/workspace.json": `{"open": []}`,
		"diary/.hidden.md":         "not a note",
		"pictures/cat.png":         "\x89PNG\x00\x00\x01binary",
		"code-changes/7.patch":     "diff --git a/z b/z",
	}
	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	os.WriteFile(outside, []byte("not in the notes"), 0o600)
	if err := os.Symlink(outside, filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	return dir
}

// snapshot is every name, mode, time and content under dir.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		info, _ := os.Lstat(path)
		line := path + " " + info.Mode().String() + " " + info.ModTime().String()
		if info.Mode().IsRegular() {
			data, _ := os.ReadFile(path)
			sum := sha256.Sum256(data)
			line += " " + hex.EncodeToString(sum[:])
		}
		lines = append(lines, line)
		return nil
	})
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func TestAFolderOfNotesIsCopiedAndNeverChanged(t *testing.T) {
	s := shelf(t, DefaultLimits)
	dir := notes(t)
	// The folder can only be read: anything written to it would fail.
	os.Chmod(dir, 0o500)
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	before := snapshot(t, dir)

	a, err := s.Link(dir, day)
	if err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(dir)
	if a.ID != "my-notes" || a.Folder != real || !a.Read.Equal(day) || a.Sum == "" || a.Files != 3 {
		t.Errorf("the folder: %+v", a)
	}
	got := strings.Join(tree(t, filepath.Join(s.Dir(), a.ID)), " ")
	if got != "code-changes/7.patch people/rosa.md projects/shop.md" {
		t.Errorf("copied: %s", got)
	}
	said := leftSaid(a)
	if !strings.Contains(said, "link.md") || !strings.Contains(said, "cat.png") || strings.Contains(said, "obsidian") || strings.Contains(said, "hidden") {
		t.Errorf("what was left out: %s", said)
	}
	if index := indexOf(t, s); !strings.Contains(index, "a copy of a folder on this machine, read 2026-03-01 12:00 UTC") {
		t.Errorf("the index:\n%s", index)
	}
	if path, _, ok := s.Note("shop"); !ok || path != "my-notes/projects/shop.md" {
		t.Errorf("the shop's note in the folder: %q", path)
	}

	// Reading again without a change keeps the copy.
	later := day.Add(time.Hour)
	b, changed, err := s.Sync(later)
	if err != nil || changed || !b.Read.Equal(later) || b.Sum != a.Sum {
		t.Errorf("read again, nothing changed: %+v %v %v", b, changed, err)
	}
	if snapshot(t, dir) != before {
		t.Fatal("the owner's folder was changed")
	}

	// A change in the folder is seen.
	os.Chmod(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "projects", "shop.md"), []byte("# The shop\n\nSells tea and cups."), 0o600)
	os.Remove(filepath.Join(dir, "people", "rosa.md"))
	before = snapshot(t, dir)
	c, changed, err := s.Sync(later.Add(time.Hour))
	if err != nil || !changed || c.Sum == b.Sum || c.Files != 2 {
		t.Errorf("read again after a change: %+v %v %v", c, changed, err)
	}
	if _, text, _ := s.Note("shop"); !strings.Contains(text, "cups") {
		t.Errorf("the copy is old: %q", text)
	}
	if got := strings.Join(tree(t, s.Dir()), " "); strings.Contains(got, "rosa") || strings.Contains(got, replacing) || strings.Contains(got, unpacking) {
		t.Errorf("the shelf after the change: %s", got)
	}
	if snapshot(t, dir) != before {
		t.Fatal("the owner's folder was changed")
	}

	// Letting go of the folder removes the copy, never the folder.
	if err := s.Remove(a.ID); err != nil {
		t.Fatal(err)
	}
	if snapshot(t, dir) != before {
		t.Fatal("removing the copy touched the folder")
	}
	if _, _, err := s.Sync(day); err == nil {
		t.Error("a folder is read after it was let go of")
	}
}

func TestOnlyAFolderGivenInFullCanBeConnected(t *testing.T) {
	s := shelf(t, DefaultLimits)
	file := filepath.Join(t.TempDir(), "note.md")
	os.WriteFile(file, []byte("x"), 0o600)
	for _, path := range []string{"", "notes", "./notes", file, filepath.Join(t.TempDir(), "missing"), s.Dir(), filepath.Dir(s.Dir()), filepath.Join(s.Dir(), "x")} {
		if _, err := s.Link(path, day); err == nil {
			t.Errorf("%q is taken", path)
		}
	}
	if len(s.List()) != 0 {
		t.Errorf("something was added: %+v", s.List())
	}
}

func TestConnectingAnotherFolderLetsGoOfTheFirst(t *testing.T) {
	s := shelf(t, DefaultLimits)
	if _, err := s.Add("old.zip", archive(t, entry{name: "a.md", data: "kept"}), day); err != nil {
		t.Fatal(err)
	}
	first := notes(t)
	a, err := s.Link(first, day)
	if err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(t.TempDir(), "work")
	os.MkdirAll(second, 0o700)
	os.WriteFile(filepath.Join(second, "plan.md"), []byte("# Plan"), 0o600)
	b, err := s.Link(second, day)
	if err != nil {
		t.Fatal(err)
	}
	list := s.List()
	if len(list) != 2 || list[0].ID != "old" || list[1].ID != b.ID || b.Files != 1 {
		t.Errorf("the shelf: %+v", list)
	}
	if _, err := os.Stat(filepath.Join(s.Dir(), a.ID)); !os.IsNotExist(err) {
		t.Error("the first folder's copy is kept")
	}
	if _, err := os.Stat(filepath.Join(first, "projects", "shop.md")); err != nil {
		t.Error("the first folder itself was touched")
	}
}
