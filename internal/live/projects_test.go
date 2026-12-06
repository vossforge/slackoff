// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

func project(f model.Facts, id string) *model.Project {
	for i := range f.Projects {
		if f.Projects[i].ID == id {
			return &f.Projects[i]
		}
	}
	return nil
}

const groupedAnswer = "```json\n" + `{"connected": true, "site": "acme",
 "issues": [
  {"key": "ENG-7", "title": "Round the tax per line", "state": "In Progress", "category": "started", "group": "Checkout revamp"},
  {"key": "ENG-12", "title": "Coupons later", "state": "Backlog", "category": "todo", "group": "Checkout revamp", "backlog": true},
  {"key": "ENG-20", "title": "Some day", "state": "Backlog", "category": "todo", "group": "Ideas", "backlog": true},
  {"key": "ENG-21", "title": "In this cycle", "state": "Todo", "category": "todo", "group": "Cycle 14"},
  {"key": "ENG-22", "title": "No group", "state": "Todo", "category": "todo"},
  {"key": "ENG-23", "title": "Planned by kind", "state": "Todo", "category": "todo", "group": "Winter push", "groupKind": "sprint"},
  {"key": "ENG-24", "title": "A real project", "state": "Todo", "category": "todo", "group": "Billing cycle rework", "groupKind": "project"}
 ]}` + "\n```"

func TestTrackerTasksAreGroupedByTheirProjectNeverACycleAndTheBacklogIsLeftOut(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said(groupedAnswer)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)

	asked := readsOf(agent, "Linear")
	if len(asked) != 1 || !strings.Contains(asked[0].Prompt, `"group"`) || !strings.Contains(asked[0].Prompt, `"backlog"`) {
		t.Fatalf("the read does not ask for the group and the backlog")
	}
	p := project(facts, "checkout-revamp")
	if p == nil || p.Name != "Checkout revamp" {
		t.Fatalf("the Linear project is not shown by its name: %+v", facts.Projects)
	}
	if g := task(facts, "ENG-7"); g == nil || g.Project != "checkout-revamp" {
		t.Errorf("ENG-7 = %+v", g)
	}
	if g := task(facts, "ENG-12"); g == nil || g.Project != "checkout-revamp" {
		t.Errorf("a backlog task of a planned project is left out: %+v", g)
	}
	if task(facts, "ENG-20") != nil || project(facts, "ideas") != nil {
		t.Error("a project with only the backlog is shown")
	}
	if !strings.Contains(asked[0].Prompt, "Never its cycle") || !strings.Contains(asked[0].Prompt, `"groupKind"`) {
		t.Error("the read is not told that a cycle is not a project")
	}
	for _, id := range []string{"cycle-14", "winter-push"} {
		if project(facts, id) != nil {
			t.Errorf("a cycle or a sprint is shown as a project: %s", id)
		}
	}
	for _, key := range []string{"ENG-21", "ENG-23"} {
		if g := task(facts, key); g == nil || g.Project != "ENG" {
			t.Errorf("a task in a cycle is not with the tasks in no project: %+v", g)
		}
	}
	if g := task(facts, "ENG-24"); g == nil || g.Project != "billing-cycle-rework" {
		t.Errorf("a project with the word cycle in its name is lost: %+v", g)
	}
	if g := task(facts, "ENG-22"); g == nil || g.Project != "ENG" {
		t.Errorf("a task in no group = %+v", g)
	}
}

func TestATrackerGroupNamedAsARepositoryIsOneProjectWithIt(t *testing.T) {
	f, agent, _ := working(t)
	f.o.Connectors = (&plugs{names: []string{"Linear"}}).list
	agent.answers = []answer{said("```json\n" + `{"connected": true, "site": "acme", "issues": [
  {"key": "ENG-30", "title": "Shop work", "state": "In Progress", "category": "started", "group": "Shop"}]}` + "\n```")}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)
	if g := task(facts, "ENG-30"); g == nil || g.Project != "shop" {
		t.Fatalf("the group named as the repository is not merged into it: %+v", g)
	}
	if project(facts, "Shop") != nil {
		t.Error("the group is shown apart from the repository")
	}
	if p := project(facts, "shop"); p == nil || p.Name != "Shop" {
		t.Errorf("the project is not the tracker's, by its name: %+v", facts.Projects)
	}
	if own := ownTask(t, facts); own.Project != "shop" {
		t.Errorf("the task begun in the repository is not in the group named as it is: %q", own.Project)
	}
}

func TestAHiddenProjectLeavesThePagesAndIsNotProposedAgain(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{says(runner.Result{Answer: linearAnswer, Tokens: 300}, nil)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)
	if project(facts, "ENG") == nil || task(facts, "ENG-7") == nil {
		t.Fatal("the tracker's project is not shown")
	}

	if err := f.do(t, action.Action{Type: "pick.set", Scope: "shown", ID: "ENG", Mode: model.PickWorking}); err == nil {
		t.Error("a project of the pages was marked worked on")
	}
	refused(t, f.do(t, action.Action{Type: "pick.set", Scope: "shown", ID: "NOPE", Mode: model.PickHidden}), "no longer exists")

	if err := f.do(t, action.Action{Type: "pick.set", Scope: "shown", ID: "ENG", Mode: model.PickHidden}); err != nil {
		t.Fatal(err)
	}
	facts = f.Facts()
	if project(facts, "ENG") != nil || task(facts, "ENG-7") != nil {
		t.Error("a hidden project, or its tasks, is still shown")
	}
	if !slices.ContainsFunc(facts.HiddenProjects, func(h model.HiddenProject) bool { return h.ID == "ENG" }) {
		t.Errorf("the hidden project is not listed to be shown again: %+v", facts.HiddenProjects)
	}
	if s := f.picks().Projects["linear"]["ENG"]; s != model.PickHidden {
		t.Errorf("the tracker's project behind it is %q, so it would be proposed again", s)
	}
	if got := projectProposals([]listedProject{{ID: "ENG", Name: "Engineering"}}, f.picks().Projects["linear"], map[string]int{"ENG": 3}); len(got) != 0 {
		t.Errorf("a hidden project is proposed: %+v", got)
	}

	if err := f.do(t, action.Action{Type: "pick.set", Scope: "shown", ID: "ENG", Mode: model.PickOther}); err != nil {
		t.Fatal(err)
	}
	if s := f.picks().Projects["linear"]["ENG"]; s != model.PickWorking {
		t.Errorf("shown again, the tracker's project is %q", s)
	}
	if len(f.Facts().HiddenProjects) != 0 {
		t.Error("a project shown again is still listed as hidden")
	}
}

const theOverview = `{"about": "A web shop.", "ownerPart": "Keeps the checkout.", "deadline": null,
 "needs": [{"text": "Review the tax change", "who": "a colleague", "context": "it waits"}],
 "blockers": [], "areas": [{"name": "Checkout", "parts": [{"name": "Tax", "what": "rounds", "state": "in_progress"}, {"name": "Cart", "state": "weird"}]}],
 "decisions": [{"text": "Round half up"}]}`

func TestTheOverviewOfAProjectIsWrittenByAnAgentThatOnlyReads(t *testing.T) {
	f, agent, _ := working(t)
	refused(t, f.do(t, action.Action{Type: "project.overview", Scope: "nope"}), "no longer exists")

	gate := make(chan struct{})
	agent.answers = []answer{func(ctx context.Context, _ runner.Request, _ func(string)) (runner.Result, error) {
		<-gate
		return runner.Result{Answer: "Here:\n" + theOverview, Tokens: 100}, nil
	}}
	if err := f.do(t, action.Action{Type: "project.overview", Scope: "shop"}); err != nil {
		t.Fatal(err)
	}
	if p := project(f.Facts(), "shop"); p == nil || !p.BriefWriting {
		t.Error("the overview is not said to be written")
	}
	close(gate)
	until(t, "the overview is written", func() bool { p := project(f.Facts(), "shop"); return p != nil && p.Brief != nil })
	p := project(f.Facts(), "shop")
	if p.BriefWriting || p.BriefError != "" || p.Brief.About != "A web shop." || len(p.Brief.Needs) != 1 || len(p.Brief.Areas) != 1 || p.Brief.Areas[0].Parts[1].State != "not_started" {
		t.Errorf("the overview = %+v", p.Brief)
	}
	asked := agent.requests()
	r := asked[len(asked)-1]
	if r.Access != runner.ReadOnly || !strings.Contains(r.Prompt, "Only read") || !strings.Contains(r.Prompt, "Round the tax") {
		t.Errorf("the overview was asked as %+v", r)
	}

	// asked again and failing, the last overview stays and why is said
	agent.answers = []answer{says(runner.Result{}, errors.New("it broke"))}
	if err := f.do(t, action.Action{Type: "project.overview", Scope: "shop"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the second try ends", func() bool { p := project(f.Facts(), "shop"); return p != nil && p.BriefError != "" })
	if p := project(f.Facts(), "shop"); p.Brief == nil || p.Brief.About != "A web shop." || p.BriefWriting {
		t.Errorf("after a failure the overview is %+v", p)
	}
}

// A team names its states as it likes: whether a ticket is begun is the kind
// of its state, and the name only picks the stage where a rule knows it.
const statusAnswer = "```json\n" + `{"connected": true, "site": "acme",
 "issues": [
  {"key": "ENG-40", "title": "Ready but not begun", "state": "Ready for dev", "category": "todo", "group": "Billing"},
  {"key": "ENG-41", "title": "Being built", "state": "Building", "category": "started", "group": "Billing"},
  {"key": "ENG-42", "title": "Waits for a reviewer", "state": "Peer check", "category": "review", "group": "Billing"},
  {"key": "ENG-43", "title": "Begun by the usual name", "state": "In Progress", "category": "todo", "group": "Billing"},
  {"key": "ENG-44", "title": "With the testers", "state": "QA", "category": "testing", "group": "Billing"},
  {"key": "ENG-45", "title": "Waits for the deploy", "state": "Waiting for deploy", "category": "testing", "group": "Billing"},
  {"key": "ENG-46", "title": "Dropped", "state": "Canceled", "category": "done", "resolved": "2030-05-14T09:00:00Z", "group": "Billing"},
  {"key": "ENG-47", "title": "Odd kind", "state": "Parked", "category": "somewhere", "group": "Billing"}
 ]}` + "\n```"

func TestATicketsStateIsReadByItsKindWhateverItIsCalled(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said(statusAnswer)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)
	if p := readsOf(agent, "Linear")[0].Prompt; !strings.Contains(p, "never guessed from the name alone") || !strings.Contains(p, "cancelled is done") {
		t.Error("the read is not told to answer the kind of the state")
	}
	for key, want := range map[string]struct {
		started, closed bool
		stage           int
	}{
		"ENG-40": {false, false, 0}, "ENG-41": {true, false, 1}, "ENG-42": {true, false, 3}, "ENG-43": {true, false, 1},
		"ENG-44": {true, false, 5}, "ENG-45": {true, false, 5}, "ENG-47": {false, false, 0},
	} {
		g := task(facts, key)
		if g == nil || g.Started != want.started || g.Closed != want.closed || g.Stage != want.stage {
			t.Errorf("%s = %+v, want started %v at %d", key, g, want.started, want.stage)
		}
	}
	if g := task(facts, "ENG-46"); g != nil && (!g.Closed || g.Started) {
		t.Errorf("a cancelled ticket is open: %+v", g)
	}
}
