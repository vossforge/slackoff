// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

func shopDocuments(f *fixture) []model.KnowledgeNote {
	for _, p := range f.Facts().Projects {
		if p.ID == "shop" {
			return p.Notes
		}
	}
	return nil
}

// A document asked for with one's own data: the assistant reads the
// repository, changes nothing, and what it writes lands in the project's
// notes; one about a task is also on the task.
func TestADocumentIsWrittenIntoTheProjectsNotes(t *testing.T) {
	f, agent, shop := working(t)
	key := f.Facts().Tasks[0].Key
	release := make(chan struct{})
	agent.answers = []answer{func(ctx context.Context, _ runner.Request, _ func(string)) (runner.Result, error) {
		<-release
		return runner.Result{Answer: "# Summary: shop\n\nThe shop sells things."}, nil
	}}
	before := len(agent.requests())
	if err := f.do(t, action.Action{Type: "document.write", Scope: "shop", Mode: "summary", Text: "For the new colleague, one page"}); err != nil {
		t.Fatal(err)
	}
	if n := shopDocuments(f); len(n) != 1 || !n[0].Writing || n[0].Title != "Summary: shop" {
		t.Fatalf("while it is written: %+v", n)
	}
	close(release)
	until(t, "the document is written", func() bool { n := shopDocuments(f); return len(n) == 1 && !n[0].Writing })
	asked := agent.requests()[before:]
	if len(asked) != 1 || asked[0].Dir != shop || asked[0].Access != runner.ReadOnly {
		t.Fatalf("how it was written: %+v", asked)
	}
	if p := asked[0].Prompt; !strings.Contains(p, "summary about the project shop") || !strings.Contains(p, "For the new colleague, one page") {
		t.Errorf("the request:\n%s", p)
	}
	n := shopDocuments(f)[0]
	got, ok := f.Note("shop", n.ID)
	if !ok || got.Markdown != "# Summary: shop\n\nThe shop sells things." {
		t.Errorf("the note = %+v, %v", got, ok)
	}

	agent.answers = []answer{said("# Handover\n\nRound half up.")}
	if err := f.do(t, action.Action{Type: "document.write", Scope: "shop", Task: key, Mode: "handover"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the task's document is written", func() bool { n := shopDocuments(f); return len(n) == 2 && !n[0].Writing && !n[1].Writing })
	if p := agent.requests()[len(agent.requests())-1].Prompt; !strings.Contains(p, "handover about the task "+key) || !strings.Contains(p, "Round the tax.") {
		t.Errorf("the request about the task:\n%s", p)
	}
	var on []model.Artefact
	for _, tk := range f.Facts().Tasks {
		if tk.Key == key {
			on = tk.Artefacts
		}
	}
	if len(on) != 1 || on[0].Kind != "document" || !strings.HasPrefix(on[0].Link, "#/note/shop/") {
		t.Errorf("the task's documents: %+v", on)
	}

	refused(t, f.do(t, action.Action{Type: "document.write", Scope: "elsewhere", Mode: "summary"}), "no longer exists")
	refused(t, f.do(t, action.Action{Type: "document.write", Scope: "shop", Task: "NOPE-1", Mode: "summary"}), "no longer exists")
}

// A document the agent could not write says why, in its place.
func TestADocumentThatCouldNotBeWrittenSaysWhy(t *testing.T) {
	f, agent, _ := working(t)
	agent.answers = []answer{says(runner.Result{}, runner.ErrSignIn)}
	if err := f.do(t, action.Action{Type: "document.write", Scope: "shop", Mode: "design"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the try is over", func() bool { n := shopDocuments(f); return len(n) == 1 && !n[0].Writing })
	got, _ := f.Note("shop", shopDocuments(f)[0].ID)
	if !strings.Contains(got.Markdown, "not signed in") {
		t.Errorf("the note says: %q", got.Markdown)
	}
}
