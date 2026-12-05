// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package model

import "testing"

func TestTheOverviewDoesNotListANoteTwice(t *testing.T) {
	p := Project{ID: "search", Notes: []KnowledgeNote{{ID: "relevance", Title: "How we know search is not lying"}, {ID: "plan", Title: "Rollout plan"}},
		Brief: &Brief{Documents: []Artefact{
			{Label: "how we know  search is NOT lying", Link: "https://docs.example.test/d/search-relevance"}, // the same title
			{Label: "The plan", Link: "#/note/search/plan"},                                                   // a link to the note
			{Label: "Design review", Link: "https://docs.example.test/d/review"},
		}}}
	p.DropNotedDocuments()
	if len(p.Brief.Documents) != 1 || p.Brief.Documents[0].Label != "Design review" {
		t.Errorf("documents: %+v", p.Brief.Documents)
	}
	if len(p.Notes) != 2 {
		t.Errorf("a note was dropped: %+v", p.Notes)
	}
	(&Project{}).DropNotedDocuments() // no overview: nothing to do
}
