// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"slices"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

func shownProject(f model.Facts, id string) *model.Project {
	for i := range f.Projects {
		if f.Projects[i].ID == id {
			return &f.Projects[i]
		}
	}
	return nil
}

func TestTheDemoHidesAProjectAndShowsItAgain(t *testing.T) {
	h := newHarness(t, "")
	f := h.Facts()
	if len(f.HiddenProjects) != 1 || shownProject(f, "receipts") == nil || shownProject(f, "docs") == nil {
		t.Fatalf("the demo has no plain project, no quiet project or no hidden one: %+v", f.HiddenProjects)
	}
	tasks, receipts := len(f.Tasks), 0
	for _, t := range rules.Settle(&f) { // begun work stays where it is; a pull request begins it
		if t.Project == "receipts" && !t.Started {
			receipts++
		}
	}
	h.mustDo(action.Action{Type: "pick.set", Scope: "shown", ID: "receipts", Mode: model.PickHidden})
	f = h.Facts()
	if shownProject(f, "receipts") != nil || len(f.Tasks) != tasks-receipts || !slices.ContainsFunc(f.HiddenProjects, func(p model.HiddenProject) bool { return p.ID == "receipts" }) {
		t.Fatal("the hidden project or its tasks are still shown")
	}
	h.mustDo(action.Action{Type: "pick.set", Scope: "shown", ID: "receipts", Mode: model.PickOther})
	h.mustDo(action.Action{Type: "pick.set", Scope: "shown", ID: "design-tokens", Mode: model.PickOther})
	f = h.Facts()
	if shownProject(f, "receipts") == nil || shownProject(f, "design-tokens") == nil || len(f.Tasks) != tasks || len(f.HiddenProjects) != 0 {
		t.Fatal("shown again, the projects are not as they were")
	}
	h.refused(action.Action{Type: "pick.set", Scope: "shown", ID: "nope", Mode: model.PickHidden}, "")
}

func TestTheDemoWritesAnOverview(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "project.overview", Scope: "receipts"})
	if p := shownProject(h.Facts(), "receipts"); !p.BriefWriting || p.Brief != nil {
		t.Fatal("the overview is not said to be written")
	}
	h.elapse()
	p := shownProject(h.Facts(), "receipts")
	if p.BriefWriting || p.Brief == nil || len(p.Brief.Areas) != 1 || len(p.Brief.Areas[0].Parts) != 6 {
		t.Fatalf("the overview = %+v", p.Brief)
	}
	// a ticket whose pull request is open or merged is begun, whatever the tracker calls its state
	for _, part := range p.Brief.Areas[0].Parts {
		want := map[string]string{"LAN-250": "not_started", "LAN-251": "not_started"}[part.Tasks[0]]
		if want == "" {
			want = "in_progress"
		}
		if part.State != want {
			t.Errorf("%s in the overview: %s, want %s", part.Tasks[0], part.State, want)
		}
	}
	h.refused(action.Action{Type: "project.overview", Scope: "nope"}, "")
}
