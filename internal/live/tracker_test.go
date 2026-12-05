// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

// plugs stands in for the agent's list of connectors and counts the asks.
type plugs struct {
	mu    sync.Mutex
	names []string
	err   error
	asked int
}

func (p *plugs) list(context.Context, string, string) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked++
	return p.names, p.err
}

func (p *plugs) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.asked
}

// withConnectors is a source whose agent has these connectors.
func withConnectors(t *testing.T, names ...string) (*fixture, *fakeAgent, *plugs) {
	t.Helper()
	f, agent := talking(t)
	p := &plugs{names: names}
	f.o.Connectors = p.list
	return f, agent, p
}

func choose(t *testing.T, f *fixture, patch action.SettingsPatch) {
	t.Helper()
	if err := f.do(t, action.Action{Type: "settings.update", Settings: &patch}); err != nil {
		t.Fatal(err)
	}
}

// fed waits for the read of a feed that the facts started, and returns the facts after it.
func settledFeed(t *testing.T, f *fixture, id string) model.Facts {
	t.Helper()
	f.Facts()
	until(t, "the read of "+id+" ends", func() bool { return !f.feeding(id) })
	return f.Facts()
}

// readsOf are the requests that read through one connector.
func readsOf(a *fakeAgent, connector string) []runner.Request {
	var out []runner.Request
	for _, r := range a.requests() {
		if len(r.Connectors) == 1 && r.Connectors[0] == connector {
			out = append(out, r)
		}
	}
	return out
}

func task(f model.Facts, key string) *model.Task {
	for i := range f.Tasks {
		if f.Tasks[i].Key == key {
			return &f.Tasks[i]
		}
	}
	return nil
}

const linearAnswer = "Here it is:\n```json\n" + `{"connected": true, "system": "linear", "site": "acme",
 "issues": [
  {"key": "ENG-7", "title": "Round the tax per line", "state": "In Review", "category": "review", "parent": "ENG-1", "parentTitle": "Checkout"},
  {"key": "ENG-8", "title": "Gift cards", "state": "In Progress", "category": "started", "link": "https://evil.example/ENG-8"},
  {"key": "ENG-9", "title": "Shipped last week", "state": "Done", "category": "done", "resolved": "2026-02-26T10:00:00Z"},
  {"key": "ENG-3", "title": "Shipped long ago", "state": "Done", "category": "done", "resolved": "2026-01-02T10:00:00Z"},
  {"key": "https://evil.example", "title": "Not a key", "category": "todo"},
  {"key": "ENG-7", "title": "Twice", "category": "todo"}
 ]}` + "\n```"

func TestTasksAreReadFromTheTrackerThroughTheAgent(t *testing.T) {
	f, agent, _ := withConnectors(t, "Notion", "Linear")
	agent.answers = []answer{says(runner.Result{Answer: linearAnswer, Tokens: 300}, nil)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("agent")})

	facts := settledFeed(t, f, feedTracker)
	asked := readsOf(agent, "Linear")
	if len(asked) != 1 {
		t.Fatalf("the agent was asked %d times", len(asked))
	}
	r := asked[0]
	if r.Access != runner.ReadOnly || len(r.Connectors) != 1 || r.Connectors[0] != "Linear" || !strings.Contains(r.Rules, "Never write a link") || !strings.Contains(r.Prompt, "Linear") {
		t.Errorf("the read was asked as %+v", r)
	}

	review := task(facts, "ENG-7")
	if review == nil || review.Link != "https://linear.app/acme/issue/ENG-7" || review.Stage != 3 || review.TrackerState != "In Review" || review.Parent != "ENG-1" || review.Project != "ENG" {
		t.Fatalf("ENG-7 = %+v", review)
	}
	if g := task(facts, "ENG-8"); g == nil || g.Link != "https://linear.app/acme/issue/ENG-8" || g.Stage != 1 {
		t.Errorf("a link the model wrote was taken: %+v", g)
	}
	if d := task(facts, "ENG-9"); d == nil || !d.Closed || d.Stage != 5 {
		t.Errorf("a task resolved last week = %+v", d)
	}
	if task(facts, "ENG-3") != nil || task(facts, "https://evil.example") != nil {
		t.Error("a task resolved long ago, or one with no key, is shown")
	}
	n := 0
	for _, mt := range facts.Tasks {
		if mt.Key == "ENG-7" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("ENG-7 is shown %d times", n)
	}
	found := false
	for _, p := range facts.Projects {
		found = found || p.ID == "ENG"
	}
	if !found {
		t.Error("the tracker's project is not shown")
	}
	if c := capability(facts, "tasks"); !strings.Contains(c.Text, "read every two minutes") {
		t.Errorf("tasks capability: %q", c.Text)
	}
	if facts.Usage.Today == 0 {
		t.Error("the read's tokens were not counted")
	}
}

func TestTheTrackerIsReadAgainAfterTwoMinutes(t *testing.T) {
	f, agent, p := withConnectors(t, "Linear")
	agent.answers = []answer{said(linearAnswer), said(linearAnswer)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("agent")})
	settledFeed(t, f, feedTracker)

	f.clock = f.clock.Add(time.Minute)
	settledFeed(t, f, feedTracker)
	if n := len(agent.requests()); n != 1 {
		t.Fatalf("read %d times within two minutes", n)
	}
	f.clock = f.clock.Add(TrackerEvery)
	settledFeed(t, f, feedTracker)
	if n := len(agent.requests()); n != 2 {
		t.Fatalf("read %d times after two minutes", n)
	}
	if p.count() != 1 {
		t.Errorf("the connectors were listed %d times; the list is reused", p.count())
	}

	// The owner's refresh reads at once, with a fresh list of connectors.
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the refresh's read ends", func() bool { return !f.feeding(feedTracker) && len(agent.requests()) == 3 })
	if p.count() < 2 {
		t.Errorf("a refresh did not list the connectors again")
	}
}

func TestABadAnswerKeepsTheLastRead(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said(linearAnswer), said("I could not find the tracker, sorry."), said(`{"connected": true, "system": "notion", "issues": []}`),
		says(runner.Result{}, errors.New("timed out"))}
	choose(t, f, action.SettingsPatch{Tracker: ptr("agent")})
	settledFeed(t, f, feedTracker)

	for _, want := range []string{"did not answer in the agreed shape", "did not say which tracker", "timed out"} {
		f.clock = f.clock.Add(TrackerEvery)
		facts := settledFeed(t, f, feedTracker)
		if task(facts, "ENG-7") == nil {
			t.Fatalf("the last read was lost after %q", want)
		}
		if c := capability(facts, "tasks"); !strings.Contains(c.Text, "are not read") || !strings.Contains(c.Text, want) {
			t.Errorf("tasks capability = %q, want %q", c.Text, want)
		}
	}
}

func TestWithoutATrackerConnectorTheAgentIsNotAsked(t *testing.T) {
	f, agent, _ := withConnectors(t, "Notion")
	choose(t, f, action.SettingsPatch{Tracker: ptr("agent")})
	facts := settledFeed(t, f, feedTracker)
	if len(agent.requests()) != 0 {
		t.Error("the agent was started without a tracker connector")
	}
	if c := capability(facts, "tasks"); !strings.Contains(c.Text, "Claude Code has no tracker connected") {
		t.Errorf("tasks capability = %q", c.Text)
	}

	// A connector that fits by name but answers that it is not connected.
	f2, agent2, _ := withConnectors(t, "jira")
	agent2.answers = []answer{said(`{"connected": false}`)}
	choose(t, f2, action.SettingsPatch{Tracker: ptr("agent")})
	facts = settledFeed(t, f2, feedTracker)
	if c := capability(facts, "tasks"); !strings.Contains(c.Text, "has no tracker connected") {
		t.Errorf("tasks capability = %q", c.Text)
	}

	// No tracker chosen: nothing is read.
	f3, agent3, _ := withConnectors(t, "Linear")
	settledFeed(t, f3, feedChat) // the chat's look runs too, and lists the connectors
	if f3.feeding(feedTracker) || f3.fed(feedTracker).Tried != nil || len(agent3.requests()) != 0 {
		t.Error("a tracker was read though none was chosen")
	}
}

func TestIssueLinksAreBuiltFromTheirKeys(t *testing.T) {
	cases := []struct {
		answer, key, link string
	}{
		{`{"system": "github", "site": "evil.example", "issues": [{"key": "vossforge/shop#12", "title": "Fix", "category": "todo"}]}`, "vossforge/shop#12", "https://github.com/vossforge/shop/issues/12"},
		{`{"system": "jira", "site": "example.atlassian.net", "issues": [{"key": "PAY-4", "title": "Fix", "category": "started"}]}`, "PAY-4", "https://example.atlassian.net/browse/PAY-4"},
		{`{"system": "jira", "site": "evil.example/steal?x=", "issues": [{"key": "PAY-4", "title": "Fix", "category": "started"}]}`, "PAY-4", ""},
		{`{"system": "linear", "site": "Acme Inc", "issues": [{"key": "ENG-1", "title": "Fix", "category": "todo"}]}`, "ENG-1", ""},
	}
	for _, c := range cases {
		data, err := keepTracked(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))([]byte(c.answer), nil)
		if err != nil {
			t.Fatal(err)
		}
		f := newLive(t)
		choose(t, f, action.SettingsPatch{Tracker: ptr("agent")})
		f.saveFed(feedTracker, fed{At: ptr(f.clock), Tried: ptr(f.clock), Data: data}) // after choosing, which forgets the read before
		got := task(f.Facts(), c.key)
		if got == nil || got.Link != c.link {
			t.Errorf("%s: %+v, want link %q", c.key, got, c.link)
		}
	}
}
