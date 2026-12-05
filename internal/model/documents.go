// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package model

import "strings"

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
