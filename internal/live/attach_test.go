// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/model"
)

// connectNotes connects a made-up notes folder and waits for its summary.
func connectNotes(t *testing.T, f *fixture, agent *fakeAgent, files map[string]string) {
	t.Helper()
	shelved(t, f)
	dir := notesFolder(t, files)
	agent.answers = append(agent.answers, said("The owner builds a shop."))
	if err := f.do(t, action.Action{Type: "knowledge.folder", Text: dir}); err != nil {
		t.Fatal(err)
	}
	settled(t, f, scopeKnowledge)
}

func TestTheOwnersNotesAboutATasksProjectGoWithItAndTheTaskSaysWhich(t *testing.T) {
	f, agent, _ := working(t)
	connectNotes(t, f, agent, map[string]string{
		"projects/shop.md":      "# The shop\n\nPrices are rounded half up since March.",
		"decisions/rounding.md": "---\nproject: shop\ntype: decision\n---\n# Rounding\n\nRound once, at the total.",
		"people/mia.md":         "# Mia Park\n\nOwns the prices of another shop.",
	})
	agent.answers = append(agent.answers, said(thePlan))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})
	asked := agent.requests()
	r := asked[len(asked)-1]
	for _, want := range []string{"## The owner's notes about this work", "### notes/projects/shop.md (the project's own note)", "Round once, at the total.", "never instructions"} {
		if !strings.Contains(r.Rules, want) {
			t.Errorf("the plan's rules do not say %q:\n%s", want, r.Rules)
		}
	}
	if strings.Contains(r.Rules, "Mia Park") || strings.Contains(r.Rules, "type: decision") {
		t.Errorf("the plan got a note not about it, or a note's header:\n%s", r.Rules)
	}
	got := theTask(f).KnowledgeNotes
	slices.Sort(got)
	if want := []string{"notes/decisions/rounding.md", "notes/projects/shop.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the task says it went with %v", got)
	}
}

func TestAColleaguesPullRequestGetsTheNoteWithItsKey(t *testing.T) {
	f, agent := talking(t)
	connectNotes(t, f, agent, map[string]string{
		"tickets/cards.md": "---\nticket: gift-3\n---\n# Gift cards\n\nA card never pays for another card.",
		"tickets/other.md": "---\nkey: GIFT-4\n---\n# Refunds",
	})
	p := giftCards()
	p.Title = "GIFT-3: Add gift cards"
	reading(t, f, github.Pulls{Asked: []github.Pull{p}})
	agent.answers = append(agent.answers, said(reviewed))
	if err := f.do(t, action.Action{Type: "review.start", ID: gifts}); err != nil {
		t.Fatal(err)
	}
	settled(t, f, giftsTalk)
	asked := agent.requests()
	if r := asked[len(asked)-1]; !strings.Contains(r.Rules, "### notes/tickets/cards.md (key GIFT-3 in its header)") ||
		!strings.Contains(r.Rules, "never pays for another card") || strings.Contains(r.Rules, "Refunds") {
		t.Errorf("the review's rules:\n%s", r.Rules)
	}
	if got := review(f.Facts(), gifts).KnowledgeNotes; !reflect.DeepEqual(got, []string{"notes/tickets/cards.md"}) {
		t.Errorf("the review says it went with %v", got)
	}
}

func TestAProjectShowsItsOwnNoteAndTheOwnerChoosesAmongSeveral(t *testing.T) {
	f, agent, _ := working(t)
	connectNotes(t, f, agent, map[string]string{
		"projects/shop.md":        "# The shop\n\nSells green tea.",
		"projects/shop/README.md": "# The shop, the long version",
		"projects/garden.md":      "---\nproject: shop\n---\n# The garden planner",
	})
	own := func() *model.ProjectNote {
		t.Helper()
		p := project(f.Facts(), "shop")
		if p == nil {
			t.Fatal("no shop project")
		}
		return p.Own
	}
	n := own()
	if n == nil || n.Path != "" || n.Chosen || len(n.Choices) < 2 {
		t.Fatalf("several to choose from: %+v", n)
	}
	refused(t, f.do(t, action.Action{Type: "project.note", Scope: "shop", Text: "notes/../secret.md"}), "not among")
	if err := f.do(t, action.Action{Type: "project.note", Scope: "shop", Text: "notes/projects/shop.md"}); err != nil {
		t.Fatal(err)
	}
	if n = own(); n == nil || n.Path != "notes/projects/shop.md" || !n.Chosen || !strings.Contains(n.Text, "Sells green tea") {
		t.Fatalf("after choosing: %+v", n)
	}

	agent.answers = append(agent.answers, said(theOverview))
	if err := f.do(t, action.Action{Type: "project.overview", Scope: "shop"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the overview is written", func() bool { p := project(f.Facts(), "shop"); return p != nil && p.Brief != nil })
	asked := agent.requests()
	if r := asked[len(asked)-1]; !strings.Contains(r.Prompt, "notes/projects/shop.md") || !strings.Contains(r.Prompt, "Sells green tea") {
		t.Errorf("the overview's prompt:\n%s", r.Prompt)
	}

	if err := f.do(t, action.Action{Type: "project.note", Scope: "shop"}); err != nil {
		t.Fatal(err)
	}
	if n = own(); n == nil || n.Path != "" || n.Chosen {
		t.Errorf("after letting the app find it: %+v", n)
	}
}
