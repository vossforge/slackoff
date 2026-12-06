// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package knowledge

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// noteInfo is what the shelf knows of one file without reading it again.
type noteInfo struct {
	rel    string // its path on the shelf
	rank   int
	note   bool // named like a note: Markdown or plain text
	stem   string
	fields map[string]string // its frontmatter
}

// catalog lists every file on the shelf with what its frontmatter says.
// It is read again only when the shelf changed. The caller holds s.mu.
func (s *Shelf) catalog() []noteInfo {
	list := s.list()
	var of strings.Builder
	for _, a := range list {
		of.WriteString(a.ID + "@" + a.Added.String() + "#" + a.Sum + "/" + a.Read.String() + ";")
	}
	if s.known != nil && s.knownOf == of.String() {
		return s.known
	}
	out := []noteInfo{}
	for _, a := range list {
		for _, f := range s.files(a.ID) {
			rel := filepath.ToSlash(filepath.Join(a.ID, f))
			e := noteInfo{rel: rel, rank: rank(rel, nil), note: textName(rel)}
			base := filepath.Base(rel)
			e.stem = strings.TrimSuffix(base, filepath.Ext(base))
			if e.note && e.rank != rankCode {
				e.fields, _ = Front(head(s.path(rel), 4096))
			}
			out = append(out, e)
		}
	}
	s.known, s.knownOf = out, of.String()
	return out
}

// Query is what a piece of work is about, to find the owner's notes on it.
type Query struct {
	Keys     []string // tickets' keys: SHOP-12
	Projects []string // the project's name or short key
	Repo     string   // the repository's name
	Branch   string
}

// Found is one note that matches a piece of work.
type Found struct {
	Path  string // on the shelf
	Why   string // what matched: "key SHOP-12 in its header"
	Text  string // what it says, its frontmatter left out
	score int
}

// MaxRead is how much of one note Match reads.
const MaxRead = 64 << 10

// Match finds the owner's notes about a piece of work, the surest first:
// a ticket's key in a note's frontmatter or name, then the project, the
// repository or the branch named there, then a key or the branch named in
// its text. A note only mentioning the repository is not enough. At most
// max notes; changes to code are never among them.
func (s *Shelf) Match(q Query, max int) []Found {
	keys := map[string]bool{}
	for _, k := range append(append([]string{}, q.Keys...), TicketKeys(q.Branch)...) {
		keys[strings.ToUpper(k)] = true
	}
	projects := map[string]bool{}
	for _, p := range q.Projects {
		if p := plain(p); len(p) >= 2 {
			projects[p] = true
		}
	}
	repo := plain(filepath.Base(q.Repo))
	branch := strings.TrimSpace(q.Branch)
	if len(keys) == 0 && len(projects) == 0 && repo == "" && branch == "" {
		return nil
	}
	var mention *regexp.Regexp
	if len(keys) > 0 {
		var alt []string
		for k := range keys {
			alt = append(alt, regexp.QuoteMeta(k))
		}
		sort.Strings(alt)
		mention = regexp.MustCompile(`(?i)\b(` + strings.Join(alt, "|") + `)\b`)
	}
	s.mu.Lock()
	entries := s.catalog()
	s.mu.Unlock()
	var found []Found
	for _, e := range entries {
		if !e.note || e.rank == rankCode {
			continue
		}
		score, why := 0, ""
		add := func(n int, reason string) {
			if n > score {
				why = reason
			}
			score += n
		}
		if k := fieldKey(e.fields); k != "" && keys[k] {
			add(100, "key "+k+" in its header")
		} else if keys[strings.ToUpper(e.stem)] {
			add(90, "named "+strings.ToUpper(e.stem))
		}
		for _, f := range []string{"project", "projects"} {
			for _, v := range strings.Split(e.fields[f], ",") {
				if projects[plain(v)] {
					add(40, "project "+strings.TrimSpace(v)+" in its header")
				}
			}
		}
		if e.rank == rankProjects && namedLike(e.rel, projects) {
			add(40, "the project's own note")
		}
		if v := plain(filepath.Base(e.fields["repo"])); repo != "" && v == repo {
			add(40, "repository "+q.Repo+" in its header")
		}
		if v := strings.TrimSpace(e.fields["branch"]); branch != "" && v == branch {
			add(40, "branch "+branch+" in its header")
		}
		var text string
		if mention != nil || branch != "" || score > 0 {
			text = readHead(s.path(e.rel))
		}
		if mention != nil && score < 90 {
			if m := mention.FindString(text); m != "" {
				add(50, "mentions "+strings.ToUpper(m))
			}
		}
		if len(branch) >= 4 && strings.Contains(text, branch) {
			add(30, "mentions the branch "+branch)
		}
		if score > 0 && repo != "" && strings.Contains(plain(text), repo) {
			add(5, "mentions "+q.Repo)
		}
		if score < 30 {
			continue
		}
		_, body := Front(text)
		found = append(found, Found{Path: e.rel, Why: why, Text: strings.TrimSpace(body), score: score})
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].score != found[j].score {
			return found[i].score > found[j].score
		}
		return found[i].Path < found[j].Path
	})
	if len(found) > max {
		found = found[:max]
	}
	return found
}

// readHead reads a note, at most MaxRead of it.
func readHead(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	text := head(path, MaxRead)
	if !isText([]byte(text)) {
		return ""
	}
	return text
}
