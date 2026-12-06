// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package model

import (
	"testing"
	"time"
)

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

func TestDocumentsAreGatheredInOneListNewestFirst(t *testing.T) {
	day := func(n int) *time.Time { d := time.Date(2026, 3, n, 9, 0, 0, 0, time.UTC); return &d }
	f := Facts{
		Projects: []Project{{ID: "shop", Notes: []KnowledgeNote{
			{ID: "tax", Title: "Tax rules", Updated: *day(5), Task: "ENG-7"},
			{ID: "new", Title: "Being written", Updated: *day(9), Writing: true},
		}, Documents: []Document{{Kind: DocDrive, Name: "Pricing sheet", Link: "https://docs.google.com/spreadsheets/d/x", Date: day(2)}},
			Brief: &Brief{Documents: []Artefact{{Label: "Spec", Link: "https://docs.google.com/document/d/s", Date: day(4)}}}}},
		Tasks: []Task{
			{Key: "ENG-7", Project: "shop", Documents: []Document{
				{Kind: DocAttachment, Name: "screenshot.png", Link: "https://tracker.example/a/1", Date: day(3)},
				{Kind: DocFile, Name: "tax.go", Link: "https://code.example.test/shop/tax.go"},
			}, Artefacts: []Artefact{{Kind: "document", Label: "Spec", Link: "https://docs.google.com/document/d/s", Date: day(4)}}},
			{Key: "ENG-8", Project: "shop", Closed: true, Documents: []Document{{Kind: DocFile, Name: "old.go", Link: "https://code.example.test/shop/old.go"}}},
		},
	}
	GatherDocuments(&f)
	names := func(ds []Document) (s []string) {
		for _, d := range ds {
			s = append(s, d.Kind+":"+d.Name+":"+d.Task)
		}
		return s
	}
	task := names(f.Tasks[0].Documents)
	if want := []string{"note:Tax rules:", "drive:Spec:", "attachment:screenshot.png:", "file:tax.go:"}; !same(task, want) {
		t.Errorf("task documents: %v, want %v", task, want)
	}
	project := names(f.Projects[0].Documents)
	if want := []string{"note:Tax rules:ENG-7", "drive:Spec:", "attachment:screenshot.png:ENG-7", "drive:Pricing sheet:", "file:tax.go:ENG-7"}; !same(project, want) {
		t.Errorf("project documents: %v, want %v", project, want)
	}
	if f.Projects[0].Documents[0].Link != "#/note/shop/tax" {
		t.Errorf("a note opens in the app: %+v", f.Projects[0].Documents[0])
	}
}

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
