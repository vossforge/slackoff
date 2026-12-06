// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package model

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"unicode"
)

// MergeKnown adds the projects the owner's documents describe to the
// projects shown. One the tracker has already, by its name, by its key or
// by the tickets the documents link to it, is the same project: it is told
// it was found in a document too, and keeps the tracker's name. Any other
// is a project of its own, found in a document. Nothing is shown twice.
func MergeKnown(f *Facts, known []KnownProject) {
	for _, k := range known {
		k.Name = strings.TrimSpace(k.Name)
		id := slug(k.Name)
		if id == "" {
			continue
		}
		k.Tickets, k.People = nonNil(k.Tickets), nonNil(k.People)
		if i := sameProject(f, k, id); i >= 0 {
			p := &f.Projects[i]
			if p.Known == nil { // the first document that names it tells of it
				p.Known = &k
				if p.Focus == "" {
					p.Focus = k.Goal
				}
			}
			if !slices.Contains(p.From, FromDocument) {
				p.From = append(p.From, FromDocument)
			}
			continue
		}
		id = addressID(k.Name)
		for taken(f, id) {
			id = "doc-" + id
		}
		f.Projects = append(f.Projects, Project{ID: id, Name: k.Name, Focus: k.Goal, From: []string{FromDocument}, Known: &k,
			DecisionsThisWeek: []Decision{}, Notes: []KnowledgeNote{}})
	}
}

// sameProject is the index of the shown project a known one is, or -1:
// the one of the same name or key, else the one most of its tickets are in.
func sameProject(f *Facts, k KnownProject, id string) int {
	for i, p := range f.Projects {
		if slug(p.Name) == id || slug(p.ID) == id {
			return i
		}
	}
	in := map[string]int{}
	for _, t := range f.Tasks {
		if t.Project != "" && slices.ContainsFunc(k.Tickets, func(key string) bool { return strings.EqualFold(strings.TrimSpace(key), t.Key) }) {
			in[t.Project]++
		}
	}
	best, most := -1, 0
	for i, p := range f.Projects {
		if n := in[p.ID]; n > most {
			best, most = i, n
		}
	}
	return best
}

func taken(f *Facts, id string) bool {
	return slices.ContainsFunc(f.Projects, func(p Project) bool { return p.ID == id })
}

// slug is a name as it is compared and stands in an address: lower case,
// letters and digits, one dash between words.
func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	return b.String()
}

// addressID is the id of a project of its own: its name in plain letters
// and digits, or, for a name in other letters, one made of it.
func addressID(name string) string {
	var b strings.Builder
	for _, r := range slug(name) {
		if r < 128 {
			b.WriteRune(r)
		}
	}
	if id := strings.Trim(b.String(), "-"); id != "" && !strings.Contains(id, "--") {
		return id
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(slug(name)))
	return fmt.Sprintf("doc-%08x", h.Sum32())
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
