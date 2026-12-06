// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package model

import (
	"sort"
	"strings"
)

// DropNotedDocuments leaves out of the overview's documents those that are
// also the project's own notes, so the project's page lists each document
// once: as the note, with when it was last changed. A document is a note
// when it links to the note, or, failing that, has the note's title.
func (p *Project) DropNotedDocuments() {
	if p.Brief == nil || len(p.Brief.Documents) == 0 || len(p.Notes) == 0 {
		return
	}
	links, titles := map[string]bool{}, map[string]bool{}
	for _, n := range p.Notes {
		links["#/note/"+p.ID+"/"+n.ID] = true
		if t := sameTitle(n.Title); t != "" {
			titles[t] = true
		}
	}
	kept := make([]Artefact, 0, len(p.Brief.Documents))
	for _, d := range p.Brief.Documents {
		if links[strings.TrimSpace(d.Link)] || titles[sameTitle(d.Label)] {
			continue
		}
		kept = append(kept, d)
	}
	p.Brief.Documents = kept
}

// sameTitle is a title as compared: without case or extra spaces.
func sameTitle(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// GatherDocuments puts what there is to read in one list per task and per
// project, whatever the source: the files a source names, the documents of
// the overview and the notes written in the app. Each document is listed
// once, newest first; a project's list has its open tasks' documents too.
func GatherDocuments(f *Facts) {
	for i := range f.Tasks {
		t := &f.Tasks[i]
		docs := append([]Document{}, t.Documents...)
		for _, a := range t.Artefacts {
			if a.Kind == "document" {
				docs = append(docs, Document{Kind: linkKind(a.Link), Name: a.Label, Link: a.Link, Date: a.Date})
			}
		}
		t.Documents = newestFirst(docs)
	}
	for i := range f.Projects {
		p := &f.Projects[i]
		p.DropNotedDocuments()
		docs := append([]Document{}, p.Documents...)
		if p.Brief != nil {
			for _, a := range p.Brief.Documents {
				docs = append(docs, Document{Kind: linkKind(a.Link), Name: a.Label, Link: a.Link, Date: a.Date})
			}
		}
		for _, n := range p.Notes {
			if n.Writing {
				continue // the page says it is being written
			}
			at := n.Updated
			d := Document{Kind: DocNote, Name: n.Title, Link: "#/note/" + p.ID + "/" + n.ID, Date: &at, Task: n.Task}
			docs = append(docs, d)
			for j := range f.Tasks {
				if t := &f.Tasks[j]; n.Task != "" && t.Key == n.Task {
					d.Task = ""
					t.Documents = newestFirst(append(t.Documents, d))
				}
			}
		}
		for _, t := range f.Tasks {
			if t.Project != p.ID || t.Closed {
				continue
			}
			for _, d := range t.Documents {
				if d.Task == "" {
					d.Task = t.Key
				}
				docs = append(docs, d)
			}
		}
		p.Documents = newestFirst(docs)
	}
}

// linkKind is the kind of a document known only by its link.
func linkKind(link string) string {
	switch {
	case strings.HasPrefix(link, "https://docs.google.com/"), strings.HasPrefix(link, "https://drive.google.com/"):
		return DocDrive
	case strings.HasPrefix(link, "#/note/"):
		return DocNote
	}
	return DocLink
}

// newestFirst leaves out a second document with the same link, and puts
// the newest first; those with no date go last, in the order given.
func newestFirst(docs []Document) []Document {
	seen := map[string]bool{}
	out := make([]Document, 0, len(docs))
	for _, d := range docs {
		key := strings.TrimSpace(d.Link)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Date, out[j].Date
		return a != nil && (b == nil || a.After(*b))
	})
	return out
}
