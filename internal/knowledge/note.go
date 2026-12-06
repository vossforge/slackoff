// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package knowledge

import (
	"os"
	"path/filepath"
	"strings"
)

// noteNames are the files that stand for the folder they are in.
var noteNames = []string{"readme", "index", "overview", "about"}

// Note finds the owner's own note about one project: a file named like the
// project, or the readme of a folder named like it, by the project's name
// or its short key. A note in a folder of projects wins over one elsewhere.
// It returns the note's path on the shelf and what it says.
func (s *Shelf) Note(names ...string) (string, string, bool) {
	want := map[string]bool{}
	for _, n := range names {
		if p := plain(n); len([]rune(p)) >= 2 {
			want[p] = true
		}
	}
	if len(want) == 0 {
		return "", "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	best, bestRank := "", rankCode
	for _, a := range s.list() {
		for _, f := range s.files(a.ID) {
			rel := filepath.ToSlash(filepath.Join(a.ID, f))
			r := rank(rel, nil)
			if r == rankCode || r >= bestRank && best != "" {
				continue
			}
			if !namedLike(rel, want) {
				continue
			}
			best, bestRank = rel, r
		}
	}
	if best == "" {
		return "", "", false
	}
	data, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(best)))
	if err != nil || !isText(data) {
		return "", "", false
	}
	return best, string(data), true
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
