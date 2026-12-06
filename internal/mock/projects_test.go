// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"slices"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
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
	tasks := len(f.Tasks)
	h.mustDo(action.Action{Type: "pick.set", Scope: "shown", ID: "receipts", Mode: model.PickHidden})
	f = h.Facts()
	if shownProject(f, "receipts") != nil || len(f.Tasks) != tasks-2 || !slices.ContainsFunc(f.HiddenProjects, func(p model.HiddenProject) bool { return p.ID == "receipts" }) {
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
	if p.BriefWriting || p.Brief == nil || len(p.Brief.Areas) != 1 || len(p.Brief.Areas[0].Parts) != 2 {
		t.Fatalf("the overview = %+v", p.Brief)
	}
	h.refused(action.Action{Type: "project.overview", Scope: "nope"}, "")
}
