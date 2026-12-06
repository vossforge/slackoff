// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package knowledge

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// vault is a made-up notes export: projects, decisions, people, a diary
// and changes to code.
func vault(t *testing.T, s *Shelf) {
	t.Helper()
	_, err := s.Add("vault.zip", archive(t,
		entry{name: "code-changes/1001.patch", data: "diff --git a/x b/x"},
		entry{name: "code-changes/1002.patch", data: "diff --git a/y b/y"},
		entry{name: "diary/monday.md", data: "# Monday\n\nRain."},
		entry{name: "people/rosa.md", data: "# Rosa Lin\n\nDecides about launches."},
		entry{name: "Decisions/2026-01 prices.md", data: "# Prices go up in spring"},
		entry{name: "projects/shop.md", data: "# The shop\n\nSells tea online."},
		entry{name: "projects/garden/README.md", data: "# The garden planner"},
		entry{name: "projects/shop/patches/9.diff", data: "diff --git"},
	), day)
	if err != nil {
		t.Fatal(err)
	}
}

func indexOf(t *testing.T, s *Shelf) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.Dir(), IndexName))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// inOrder says whether every word is in text, each after the one before.
func inOrder(text string, words ...string) bool {
	at := 0
	for _, w := range words {
		i := strings.Index(text[at:], w)
		if i < 0 {
			return false
		}
		at += i + len(w)
	}
	return true
}

func TestTheIndexPutsProjectsDecisionsAndPeopleFirstAndCodeChangesLast(t *testing.T) {
	s := shelf(t, DefaultLimits)
	vault(t, s)
	index := indexOf(t, s)
	if !inOrder(index, "### Projects", "`vault/projects/shop.md`: The shop", "### Decisions", "Prices go up", "### People", "Rosa Lin", "### Everything else", "diary/monday.md", "### Changes to code", "`vault/code-changes/`: 2", "`vault/projects/shop/patches/`: 1") {
		t.Errorf("the order of the index:\n%s", index)
	}
	if strings.Contains(index, "1001.patch") {
		t.Errorf("a change to code is named one by one:\n%s", index)
	}
}

func TestTheOwnerMarksFoldersAsMain(t *testing.T) {
	s := shelf(t, DefaultLimits)
	vault(t, s)
	if err := s.SetMain([]string{" diary/ ", "diary", ""}); err != nil {
		t.Fatal(err)
	}
	if got := s.Main(); !reflect.DeepEqual(got, []string{"diary"}) {
		t.Errorf("the main folders: %q", got)
	}
	index := indexOf(t, s)
	if !inOrder(index, "marked these folders as main: `diary`", "### Main folders", "diary/monday.md", "### Projects") {
		t.Errorf("a main folder is not first:\n%s", index)
	}
	if got := s.Priority(); !reflect.DeepEqual(got, []string{"vault/Decisions", "vault/diary", "vault/projects"}) {
		t.Errorf("what is read in full: %q", got)
	}
	for _, bad := range []string{"../outside", "a/../../b"} {
		if err := s.SetMain([]string{bad}); err == nil {
			t.Errorf("%q is taken", bad)
		}
	}
	many := make([]string, MaxMain+1)
	for i := range many {
		many[i] = "f" + strings.Repeat("x", i+1)
	}
	if err := s.SetMain(many); err == nil {
		t.Error("too many main folders are taken")
	}
	if err := s.SetMain(nil); err != nil || len(s.Main()) != 0 || strings.Contains(indexOf(t, s), "### Main folders") {
		t.Errorf("the main folders are not cleared: %v %q", err, s.Main())
	}
}

func TestTheShelfCountsItsProjectsAndListsItsFolders(t *testing.T) {
	s := shelf(t, DefaultLimits)
	vault(t, s)
	if n := s.Projects(); n != 3 { // shop.md, garden/, shop/
		t.Errorf("projects: %d", n)
	}
	got := strings.Join(s.Folders(), " ")
	for _, want := range []string{"vault/projects", "vault/projects/garden", "vault/people", "vault/code-changes"} {
		if !strings.Contains(got, want) {
			t.Errorf("%s is not among %s", want, got)
		}
	}
}

func TestAProjectsOwnNoteIsFoundByNameOrKey(t *testing.T) {
	s := shelf(t, DefaultLimits)
	vault(t, s)
	if _, err := s.Add("old.zip", archive(t, entry{name: "misc/shop.md", data: "an older word about the shop"}), day); err != nil {
		t.Fatal(err)
	}
	path, text, ok := s.Note("The Shop", "SHOP")
	if !ok || path != "vault/projects/shop.md" || !strings.Contains(text, "Sells tea") {
		t.Errorf("the shop's note: %q %q %v", path, text, ok)
	}
	if path, _, ok := s.Note("Garden planner", "garden"); !ok || path != "vault/projects/garden/README.md" {
		t.Errorf("the garden's note: %q %v", path, ok)
	}
	for _, names := range [][]string{{"bakery"}, {"x"}, {}, {"1001"}} {
		if path, _, ok := s.Note(names...); ok {
			t.Errorf("%q found %s", names, path)
		}
	}
}
