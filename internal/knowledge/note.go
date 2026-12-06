// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package knowledge

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// noteNames are the files that stand for the folder they are in.
var noteNames = []string{"readme", "index", "overview", "about"}

// MaxChoices is how many notes the owner is offered to choose a project's from.
const MaxChoices = 50

// Note finds the owner's own note about one project, by the project's name
// or its short key: a file named so, the readme of a folder named so, or a
// project note whose frontmatter names the project. A note in a folder of
// projects wins over one elsewhere. It returns the note's path on the shelf
// and what it says; when several notes could be the one, it gives none.
func (s *Shelf) Note(names ...string) (string, string, bool) {
	found := s.ProjectNotes(names...)
	if len(found) != 1 {
		return "", "", false
	}
	text, ok := s.Read(found[0])
	return found[0], text, ok
}

// ProjectNotes lists the notes that could be the owner's own note about the
// project, the likeliest only: one when the project's note is plain, more
// when the owner should choose.
func (s *Shelf) ProjectNotes(names ...string) []string {
	want := map[string]bool{}
	for _, n := range names {
		if p := plain(n); len([]rune(p)) >= 2 {
			want[p] = true
		}
	}
	if len(want) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var best []string
	bestRank := rankCode
	for _, e := range s.catalog() {
		if e.rank > bestRank || !e.note {
			continue
		}
		if !namedLike(e.rel, want) && !((e.rank == rankProjects || strings.EqualFold(e.fields["type"], "project")) && fieldsName(e.fields, want)) {
			continue
		}
		if e.rank < bestRank {
			best, bestRank = nil, e.rank
		}
		best = append(best, e.rel)
	}
	return best
}

// ProjectChoices are the notes the owner may pick a project's note from:
// those in the folders of projects.
func (s *Shelf) ProjectChoices() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, e := range s.catalog() {
		if e.rank == rankProjects && e.note && len(out) < MaxChoices {
			out = append(out, e.rel)
		}
	}
	sort.Strings(out)
	return out
}

// Read is what one note on the shelf says, by its path on the shelf.
func (s *Shelf) Read(rel string) (string, bool) {
	clean, ok := safePath(rel)
	if !ok || filepath.ToSlash(clean) != rel {
		return "", false
	}
	s.mu.Lock()
	known := false
	for _, a := range s.list() {
		known = known || strings.HasPrefix(rel, a.ID+"/")
	}
	s.mu.Unlock()
	if !known {
		return "", false
	}
	info, err := os.Lstat(s.path(rel))
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	data, err := os.ReadFile(s.path(rel))
	if err != nil || !isText(data) {
		return "", false
	}
	return string(data), true
}

func (s *Shelf) path(rel string) string { return filepath.Join(s.dir, filepath.FromSlash(rel)) }

// textName says whether a file is named like a note: Markdown or plain text.
func textName(rel string) bool {
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".md", ".markdown", ".txt", ".org", "":
		return true
	}
	return false
}

// fieldsName says whether a note's frontmatter names one of the projects.
func fieldsName(fields map[string]string, want map[string]bool) bool {
	for _, f := range []string{"project", "key", "title", "name"} {
		for _, v := range strings.Split(fields[f], ",") {
			if want[plain(v)] {
				return true
			}
		}
	}
	return false
}

// namedLike says whether the file at rel is named like the project: by its own
// name, or as the readme of a folder named so.
func namedLike(rel string, want map[string]bool) bool {
	base := filepath.Base(rel)
	stem := plain(strings.TrimSuffix(base, filepath.Ext(base)))
	if want[stem] {
		return true
	}
	for _, n := range noteNames {
		if stem == n {
			return want[plain(filepath.Base(filepath.Dir(rel)))]
		}
	}
	return false
}
