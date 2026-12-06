// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

// plugs stands in for the agent's list of connectors and counts the asks.
type plugs struct {
	mu     sync.Mutex
	names  []string
	states map[string]string // a state other than connected
	err    error
	asked  int
}

func (p *plugs) list(context.Context, string, string) ([]agents.Connector, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked++
	var out []agents.Connector
	for _, n := range p.names {
		state, ok := p.states[n]
		if !ok {
			state = agents.PlugReady
		}
		out = append(out, agents.Connector{Name: n, State: state})
	}
	return out, p.err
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
	// the owner works on the projects the answers here come from; picksTest says what is read of the others
	if patch.Tracker != nil {
		pickProjects(t, f, *patch.Tracker, testProjects[*patch.Tracker]...)
	}
}

// testProjects are the projects the tests' answers come from, in each tracker.
var testProjects = map[string][]string{
	"linear": {"ENG"}, "jira": {"PAY"}, "youtrack": {"APP"}, "github": {"vossforge/shop"},
	"gitlab": {"acme/web/shop", "acme/shop"}, "asana": {"Launch"}, "trello": {"Sprint board"}, "clickup": {"Sprint"}, "other": {"Web shop"},
}

// pickProjects marks projects of a tracker as worked on, without reading the tracker.
func pickProjects(t *testing.T, f *fixture, kind string, ids ...string) {
	t.Helper()
	p := f.picks()
	for _, id := range ids {
		if err := p.pick(pickProject, kind, id, model.PickWorking); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := json.Marshal(p)
	if err := f.store.SetMeta(metaPicks, string(data)); err != nil {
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

const linearAnswer = "Here it is:\n```json\n" + `{"connected": true, "site": "acme",
 "issues": [
  {"key": "ENG-7", "title": "Round the tax per line", "state": "In Review", "category": "review", "parent": "ENG-1", "parentTitle": "Checkout"},
  {"key": "ENG-8", "title": "Gift cards", "state": "In Progress", "category": "started", "link": "https://evil.example/ENG-8"},
  {"key": "ENG-9", "title": "Shipped last week", "state": "Done", "category": "done", "resolved": "2026-02-26T10:00:00Z"},
  {"key": "ENG-3", "title": "Shipped long ago", "state": "Done", "category": "done", "resolved": "2026-01-02T10:00:00Z"},
  {"key": "ENG-11", "title": "Waiting for the owner", "state": "Waiting for QA", "category": "started"},
  {"key": "https://evil.example", "title": "Not a key", "category": "todo"},
  {"key": "ENG-7", "title": "Twice", "category": "todo"}
 ]}` + "\n```"

func TestTasksAreReadFromTheTrackerThroughTheAgent(t *testing.T) {
	f, agent, _ := withConnectors(t, "Notion", "Linear")
	agent.answers = []answer{says(runner.Result{Answer: linearAnswer, Tokens: 300}, nil)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})

	facts := settledFeed(t, f, feedTracker)
	asked := readsOf(agent, "Linear")
	if len(asked) != 1 {
		t.Fatalf("the agent was asked %d times", len(asked))
	}
	r := asked[0]
	if r.Access != runner.ReadOnly || len(r.Connectors) != 1 || r.Connectors[0] != "Linear" || len(r.Commands) != 0 || !strings.Contains(r.Rules, "Never write a link") || !strings.Contains(r.Prompt, "Linear") {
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
	if c := capability(facts, "tracker"); c.State != model.CapReady || c.Text != "" || !strings.Contains(c.Detail, "Linear, through Claude Code's connector are read every 15 minutes") {
		t.Errorf("tracker capability: %+v", c)
	}
	if facts.Usage.Today == 0 {
		t.Error("the read's tokens were not counted")
	}
	// the task page of a tracker's task reads its extras: no ticket, but not missing
	if x, ok := f.TaskExtras("ENG-7"); !ok || x.Ticket != nil || x.Conversation == nil {
		t.Errorf("the extras of a tracker's task: %+v, %v", x, ok)
	}
	if _, ok := f.TaskExtras("ENG-404"); ok {
		t.Error("a task nobody listed has extras")
	}
}

func TestTheOwnersRulesTurnStatesIntoStages(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said(linearAnswer)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)
	if w := task(facts, "ENG-11"); w == nil || w.Stage != 1 {
		t.Fatalf("a state no rule names goes by its category: %+v", w)
	}

	// The owner's rules replace the usual ones, at once and without a new read.
	choose(t, f, action.SettingsPatch{TrackerStages: &action.StagesPatch{Kind: "linear", Rules: []model.StageRule{{State: "waiting for qa", Stage: 5}, {State: "In Review", Stage: 4}}}})
	facts = f.Facts()
	if w := task(facts, "ENG-11"); w == nil || w.Stage != 5 {
		t.Errorf("ENG-11 = %+v", w)
	}
	if r := task(facts, "ENG-7"); r == nil || r.Stage != 4 {
		t.Errorf("ENG-7 = %+v", r)
	}
	if len(agent.requests()) != 1 {
		t.Error("changing the rules read the tracker again")
	}
	if got := facts.Settings.TrackerStages["linear"]; len(got) != 2 {
		t.Errorf("rules kept = %+v", facts.Settings.TrackerStages)
	}

	// No rules sent: back to the usual ones.
	choose(t, f, action.SettingsPatch{TrackerStages: &action.StagesPatch{Kind: "linear"}})
	facts = f.Facts()
	if _, ok := facts.Settings.TrackerStages["linear"]; ok {
		t.Error("the owner's rules were not dropped")
	}
	if r := task(facts, "ENG-7"); r == nil || r.Stage != 3 {
		t.Errorf("ENG-7 = %+v", r)
	}
	var linear model.TrackerKind
	for _, k := range facts.Setup.Trackers {
		if k.ID == "linear" {
			linear = k
		}
	}
	if len(linear.Stages) == 0 || len(linear.Help) < 2 || linear.Help[0].Link != ClaudeConnectors || !strings.Contains(linear.Help[1].Command, "claude mcp add --transport http --scope user linear https://mcp.linear.app/mcp") {
		t.Errorf("the page is not told Linear's usual rules or how to connect it: %+v", linear)
	}
}

func TestTheTrackerIsReadAsOftenAsTheOwnerChose(t *testing.T) {
	f, agent, p := withConnectors(t, "Linear")
	agent.answers = []answer{said(linearAnswer), said(linearAnswer), said(linearAnswer), said(linearAnswer)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	settledFeed(t, f, feedTracker)

	f.clock = f.clock.Add(14 * time.Minute)
	settledFeed(t, f, feedTracker)
	if n := len(agent.requests()); n != 1 {
		t.Fatalf("read %d times within a quarter hour", n)
	}
	f.clock = f.clock.Add(time.Minute)
	settledFeed(t, f, feedTracker)
	if n := len(agent.requests()); n != 2 {
		t.Fatalf("read %d times after a quarter hour", n)
	}
	if p.count() != 1 {
		t.Errorf("the connectors were listed %d times; the list is reused", p.count())
	}

	// A refresh a moment after a good read keeps it: pressed twice, read once.
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the refresh's looks end", func() bool { return !f.busy() })
	if n := len(agent.requests()); n != 2 {
		t.Fatalf("a read a moment old was read again: %d reads", n)
	}

	// Later, the owner's refresh reads at once, with a fresh list of connectors.
	f.clock = f.clock.Add(FreshFor)
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the refresh's read ends", func() bool { return !f.feeding(feedTracker) && len(agent.requests()) == 3 })
	if p.count() < 2 {
		t.Errorf("a refresh did not list the connectors again")
	}

	// Only on refresh: hours go by without a read.
	choose(t, f, action.SettingsPatch{TrackerEvery: ptr(-1)})
	f.clock = f.clock.Add(5 * time.Hour)
	facts := settledFeed(t, f, feedTracker)
	if n := len(agent.requests()); n != 3 {
		t.Fatalf("read %d times though only the refresh reads", n)
	}
	if c := capability(facts, "tracker"); !strings.Contains(c.Detail, "read when you press refresh") {
		t.Errorf("tracker capability: %+v", c)
	}
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the refresh's read ends", func() bool { return !f.feeding(feedTracker) && len(agent.requests()) == 4 })
}

func TestABadAnswerKeepsTheLastRead(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said(linearAnswer), said("I could not find the tracker, sorry."), said(`{"connected": true, "site": "acme"}`),
		says(runner.Result{}, errors.New("timed out"))}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	settledFeed(t, f, feedTracker)

	for i, want := range []string{"did not answer in the agreed shape", "is not in the agreed shape", "timed out"} {
		f.clock = f.clock.Add(TrackerDefault)
		facts := settledFeed(t, f, feedTracker)
		if task(facts, "ENG-7") == nil {
			t.Fatalf("the last read was lost after %q", want)
		}
		if s := f.fed(feedTracker); !s.Failed || !strings.Contains(s.Problem, want) {
			t.Errorf("the read = %+v, want %q", s, want)
		}
		if i < warnAfter-1 { // one failure that passes is not the owner's business yet
			if c := capability(facts, "tracker"); c.State != model.CapReady || trackerNote(facts).Text != "" {
				t.Errorf("failure %d was told: %+v", i+1, c)
			}
			continue
		}
		if c := capability(facts, "tracker"); c.State != model.CapNeeds || c.Text != "Linear: not read" || !strings.Contains(c.Detail, want) {
			t.Errorf("tracker capability = %+v, want %q", c, want)
		}
		// A read that failed is something set up that is broken.
		if n := trackerNote(facts); !n.Broken || !strings.Contains(n.Detail, want) {
			t.Errorf("the note = %+v", n)
		}
	}
}

// trackerNote is what Settings says beside the tracker, or nothing.
func trackerNote(facts model.Facts) model.Note {
	if facts.Setup == nil || facts.Setup.TrackerNote == nil {
		return model.Note{}
	}
	return *facts.Setup.TrackerNote
}

// short holds a note to one line of plain words: no address, no command.
func short(t *testing.T, n model.Note) {
	t.Helper()
	for _, raw := range []string{"http", "claude mcp", "codex mcp", "/mcp", "gcloud auth", "Then check again", "\n"} {
		if strings.Contains(n.Text, raw) {
			t.Errorf("the note %q holds %q", n.Text, raw)
		}
	}
	// a note is the state in a few words; why is its detail, shown on a click
	if len(n.Text) > 50 || strings.Contains(n.Text, ".") && !strings.Contains(n.Text, "claude.ai") {
		t.Errorf("the note is not a short state: %q", n.Text)
	}
	if n.Detail == "" || len(n.Detail) > 140 {
		t.Errorf("the note's detail is %d letters long: %q", len(n.Detail), n.Detail)
	}
}

func TestWithoutATrackerConnectorTheOwnerIsToldHowToAddOne(t *testing.T) {
	f, agent, _ := withConnectors(t, "Notion")
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)
	if len(agent.requests()) != 0 {
		t.Error("the agent was started without a tracker connector")
	}
	want := model.Note{Text: "Linear: not connected", Detail: "Linear isn't connected in Claude Code yet.", Link: ClaudeConnectors, Label: "Connect"}
	if n := trackerNote(facts); n != want {
		t.Errorf("the note = %+v", n)
	}
	// The tracker is its own part, apart from the repositories: each is
	// fixed in its own place, and neither says the other's words.
	if c := capability(facts, "tracker"); c.State != model.CapNeeds || c.Name != "Tasks from Linear" || c.Text != want.Text {
		t.Errorf("the tracker's part = %+v", c)
	}
	if c := capability(facts, "tasks"); strings.Contains(c.Text, "Linear") || strings.Contains(c.Text, "connect") {
		t.Errorf("the tasks part speaks of the tracker: %q", c.Text)
	}
	// The commands are only in the folded steps.
	var linear model.TrackerKind
	for _, k := range facts.Setup.Trackers {
		if k.ID == "linear" {
			linear = k
		}
	}
	if len(linear.Help) < 2 || !strings.Contains(linear.Help[1].Command, "claude mcp add --transport http --scope user linear https://mcp.linear.app/mcp") {
		t.Errorf("the steps = %+v", linear.Help)
	}

	// A tracker with no address of its own: the same line; its guide is in the steps.
	choose(t, f, action.SettingsPatch{Tracker: ptr("clickup")})
	facts = settledFeed(t, f, feedTracker)
	if n := trackerNote(facts); n.Text != "ClickUp: not connected" || n.Detail != "ClickUp isn't connected in Claude Code yet." || n.Link != ClaudeConnectors || n.Broken {
		t.Errorf("the note = %+v", n)
	}

	// Codex has no claude.ai: no link, and its own commands in the steps.
	f.found[1].Installed = true
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "codex"}); err != nil {
		t.Fatal(err)
	}
	choose(t, f, action.SettingsPatch{Tracker: ptr("jira")})
	facts = settledFeed(t, f, feedTracker)
	if n := trackerNote(facts); n.Detail != "Jira isn't connected in Codex yet." || n.Link != "" || n.Broken {
		t.Errorf("the note = %+v", n)
	}
	short(t, trackerNote(facts))

	// A connector that fits by name but answers that it is not connected.
	f2, agent2, _ := withConnectors(t, "jira")
	agent2.answers = []answer{said(`{"connected": false}`)}
	choose(t, f2, action.SettingsPatch{Tracker: ptr("jira")})
	facts = settledFeed(t, f2, feedTracker)
	if n := trackerNote(facts); n.Detail != "Jira isn't connected in Claude Code yet." {
		t.Errorf("the note = %+v", n)
	}

	// No tracker chosen: nothing is read.
	f3, agent3, _ := withConnectors(t, "Linear")
	settledFeed(t, f3, feedChat) // the chat's look runs too, and lists the connectors
	if f3.feeding(feedTracker) || f3.fed(feedTracker).Tried != nil || len(agent3.requests()) != 0 {
		t.Error("a tracker was read though none was chosen")
	}
}

func TestTheConnectorTheOwnerNamedIsTheOneUsed(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear", "work-tracker")
	agent.answers = []answer{said(linearAnswer)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear"), TrackerConnector: ptr("Work-Tracker")})
	settledFeed(t, f, feedTracker)
	if len(readsOf(agent, "work-tracker")) != 1 || len(readsOf(agent, "Linear")) != 0 {
		t.Errorf("asked %+v", agent.requests())
	}

	// A name the agent does not list: something the owner set up is
	// wrong, so the note says so as broken.
	choose(t, f, action.SettingsPatch{TrackerConnector: ptr("tickets")})
	facts := settledFeed(t, f, feedTracker)
	if n := trackerNote(facts); n != (model.Note{Text: "tickets: no such connector", Detail: "Claude Code has no connector named tickets.", Broken: true}) {
		t.Errorf("the note = %+v", n)
	}

	// Another tracker, in the owner's words: the connector those words name.
	g, agent2, _ := withConnectors(t, "Linear", "Shortcut")
	agent2.answers = []answer{said(`{"connected": true, "issues": [{"key": "sc-42", "title": "Fix the cart", "state": "Ready for Review", "category": "review", "project": "Web shop"}]}`)}
	choose(t, g, action.SettingsPatch{Tracker: ptr("other"), TrackerAbout: ptr("Our stories are in Shortcut.")})
	facts = settledFeed(t, g, feedTracker)
	asked := readsOf(agent2, "Shortcut")
	if len(asked) != 1 || !strings.Contains(asked[0].Prompt, "Our stories are in Shortcut.") || !strings.Contains(asked[0].Prompt, `"project"`) {
		t.Fatalf("asked %+v", agent2.requests())
	}
	if s := task(facts, "sc-42"); s == nil || s.Project != "web-shop" || s.Stage != 3 || s.Link != "" {
		t.Errorf("sc-42 = %+v", s)
	}
}

func TestIssueLinksAreBuiltFromTheirKeys(t *testing.T) {
	cases := []struct {
		kind, answer, key, link, project string
	}{
		{"github", `{"site": "evil.example", "issues": [{"key": "vossforge/shop#12", "title": "Fix", "category": "todo"}]}`, "vossforge/shop#12", "https://github.com/vossforge/shop/issues/12", "shop"},
		{"jira", `{"site": "example.atlassian.net", "issues": [{"key": "PAY-4", "title": "Fix", "category": "started"}]}`, "PAY-4", "https://example.atlassian.net/browse/PAY-4", "PAY"},
		{"jira", `{"site": "evil.example/steal?x=", "issues": [{"key": "PAY-4", "title": "Fix", "category": "started"}]}`, "PAY-4", "", "PAY"},
		{"linear", `{"site": "Acme Inc", "issues": [{"key": "ENG-1", "title": "Fix", "category": "todo"}]}`, "ENG-1", "", "ENG"},
		{"gitlab", `{"site": "", "issues": [{"key": "acme/web/shop#7", "title": "Fix", "category": "todo"}]}`, "acme/web/shop#7", "https://gitlab.com/acme/web/shop/-/issues/7", "shop"},
		{"gitlab", `{"site": "git.example.com", "issues": [{"key": "acme/shop#7", "title": "Fix", "category": "todo"}]}`, "acme/shop#7", "https://git.example.com/acme/shop/-/issues/7", "shop"},
		{"youtrack", `{"site": "example.youtrack.cloud", "issues": [{"key": "App-3", "title": "Fix", "category": "todo"}]}`, "App-3", "https://example.youtrack.cloud/issue/App-3", "App"},
		{"asana", `{"issues": [{"key": "1204567890123456", "title": "Fix", "category": "todo", "project": "Launch"}]}`, "1204567890123456", "https://app.asana.com/0/0/1204567890123456", "launch"},
		{"clickup", `{"issues": [{"key": "86a1b2c3d", "title": "Fix", "category": "todo"}]}`, "86a1b2c3d", "https://app.clickup.com/t/86a1b2c3d", "clickup"},
		{"trello", `{"issues": [{"key": "Ab3dE6gH", "title": "Fix", "category": "todo", "project": "Sprint board"}]}`, "Ab3dE6gH", "https://trello.com/c/Ab3dE6gH", "sprint-board"},
		{"other", `{"issues": [{"key": "T-9", "title": "Fix", "category": "todo"}]}`, "T-9", "", "another-tracker"},
	}
	for _, c := range cases {
		data, err := keepTracked(c.kind, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))([]byte(c.answer), nil)
		if err != nil {
			t.Fatal(err)
		}
		f := newLive(t)
		choose(t, f, action.SettingsPatch{Tracker: ptr(c.kind)})
		f.saveFed(feedTracker, fed{At: ptr(f.clock), Tried: ptr(f.clock), Data: data}) // after choosing, which forgets the read before
		got := task(f.Facts(), c.key)
		if got == nil || got.Link != c.link || got.Project != c.project {
			t.Errorf("%s %s: %+v, want link %q in %q", c.kind, c.key, got, c.link, c.project)
		}
	}
	// Keys that are not the tracker's own are not shown.
	for kind, key := range map[string]string{"asana": "abc", "trello": "https://trello.com/c/x", "clickup": "Has Space", "gitlab": "shop#1", "other": "https://evil.example"} {
		data, _ := keepTracked(kind, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))([]byte(`{"issues": [{"key": "`+key+`", "title": "Fix", "category": "todo"}]}`), nil)
		if strings.Contains(string(data), "Fix") {
			t.Errorf("%s kept the key %q", kind, key)
		}
	}
}

func TestSettingsOfAnOlderVersionAreRead(t *testing.T) {
	s := readsSettings(model.Settings{Tracker: "agent", ErrorsFrom: " #alerts ", TrackerEvery: 7})
	if s.Tracker != "other" || s.ErrorsFrom != "" || s.TrackerEvery != 0 || len(s.AlertSources) != 1 || s.AlertSources[0].Kind != "chat" || s.AlertSources[0].Place != "#alerts" || s.AlertSources[0].ID == "" {
		t.Errorf("settings = %+v", s)
	}
	s = readsSettings(model.Settings{AlertSources: []model.AlertSource{{Kind: "sentry", Place: "acme"}, {Kind: "sentry", Place: "acme", ID: "x"}, {Kind: "sentry", Place: "acme/web"}}})
	if s.Tracker != "none" || len(s.AlertSources) != 2 || s.AlertSources[0].ID == s.AlertSources[1].ID {
		t.Errorf("sources = %+v", s.AlertSources)
	}
	if s = readsSettings(model.Settings{}); s.AlertSources == nil {
		t.Error("no sources is not an empty list")
	}
}

func TestAConnectorWaitingForASignInIsNotUsedAndTheOwnerIsToldWhy(t *testing.T) {
	f, agent, p := withConnectors(t, "claude.ai Linear")
	p.states = map[string]string{"claude.ai Linear": agents.PlugSignIn}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)
	if len(agent.requests()) != 0 {
		t.Error("the agent was started through a connector that waits for a sign-in")
	}
	want := model.Note{Text: "claude.ai Linear: needs a sign-in", Detail: "claude.ai Linear is in Claude Code, but it waits for a sign-in.", Link: ClaudeConnectors, Label: "Sign in", Broken: true}
	if n := trackerNote(facts); n != want {
		t.Errorf("the note = %+v", n)
	}
	short(t, want)

	// One the owner added by hand signs in inside Claude Code: no link.
	p.names, p.states = []string{"linear"}, map[string]string{"linear": agents.PlugSignIn}
	if err := f.do(t, action.Action{Type: "integration.check"}); err != nil {
		t.Fatal(err)
	}
	facts = settledFeed(t, f, feedTracker)
	if n := trackerNote(facts); n.Link != "" || !n.Broken || !strings.HasPrefix(n.Detail, "linear is in Claude Code") {
		t.Errorf("the note = %+v", n)
	}
}

func TestATrackerNoteSaysWhenClaudeCodeIsNotSignedInWithItsAccount(t *testing.T) {
	for _, c := range []struct{ signed, text, detail string }{
		{agents.SignedNone, "Claude Code: not signed in", "Claude Code isn't signed in, so it has no connectors yet."},
		{agents.SignedOther, "Claude Code: signed in with an API key", "Claude Code is signed in with an API key, not your Claude account, so your claude.ai connectors don't come along."},
	} {
		f, agent, _ := withConnectors(t)
		f.o.SignedIn = func(context.Context, string, string) string { return c.signed }
		choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
		facts := settledFeed(t, f, feedTracker)
		want := model.Note{Text: c.text, Detail: c.detail, Link: signInPage, Label: "Sign in"}
		if n := trackerNote(facts); n != want || len(agent.requests()) != 0 {
			t.Errorf("%s: the note = %+v", c.signed, n)
		}
		short(t, want)
	}
}

func TestATrackerThatIsReadHasNoNote(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said(linearAnswer)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)
	if facts.Setup.TrackerNote != nil || capability(facts, "tracker").State != model.CapReady {
		t.Errorf("a tracker that is read has a note: %+v", facts.Setup.TrackerNote)
	}
}

func TestTheSetupShowsTheAgentsConnectorsAndHowItIsSignedIn(t *testing.T) {
	f, _, p := withConnectors(t, "claude.ai Linear", "claude.ai Slack")
	p.states = map[string]string{"claude.ai Slack": agents.PlugSignIn}
	var signed atomic.Value // the looks run in the background
	signed.Store(agents.SignedClaudeAI)
	f.o.SignedIn = func(context.Context, string, string) string { return signed.Load().(string) }
	if err := f.do(t, action.Action{Type: "setup.connectors"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the look ends", func() bool { return !f.feeding(plugFeed) })
	plugs := f.Facts().Setup.Plugs
	if plugs == nil || plugs.Signed != agents.SignedClaudeAI || len(plugs.List) != 2 || !plugs.List[0].ClaudeAI || plugs.List[0].State != agents.PlugReady || plugs.List[1].State != agents.PlugSignIn {
		t.Fatalf("plugs = %+v", plugs)
	}
	if !strings.Contains(plugs.Note, "need a sign-in") {
		t.Errorf("note = %q", plugs.Note)
	}

	// Not signed in: nothing comes from claude.ai, and the owner is told why.
	p.names = nil
	signed.Store(agents.SignedNone)
	if err := f.do(t, action.Action{Type: "setup.connectors"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the second look ends", func() bool {
		pl := f.Facts().Setup.Plugs
		return !f.feeding(plugFeed) && pl != nil && pl.Signed == agents.SignedNone
	})
	if plugs = f.Facts().Setup.Plugs; len(plugs.List) != 0 || !strings.Contains(plugs.Note, "Sign in with your Claude account") {
		t.Errorf("not signed in: %+v", plugs)
	}
	signed.Store(agents.SignedOther)
	if err := f.do(t, action.Action{Type: "setup.connectors"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the third look ends", func() bool {
		pl := f.Facts().Setup.Plugs
		return !f.feeding(plugFeed) && pl != nil && pl.Signed == agents.SignedOther
	})
	if plugs = f.Facts().Setup.Plugs; !strings.Contains(plugs.Note, "API key") {
		t.Errorf("signed in with a key: %+v", plugs)
	}
}

func TestTheAgentStepSaysWhenClaudeCodeIsInstalledButNotSignedIn(t *testing.T) {
	f := newLive(t)
	f.o.Look = func(command string) (string, bool) { return "/programs/" + command, true }
	var signed atomic.Value
	signed.Store(agents.SignedNone)
	f.o.SignedIn = func(_ context.Context, engine, _ string) string {
		if engine != "claude-code" {
			return agents.SignedUnknown
		}
		return signed.Load().(string)
	}
	claude := func() (model.EngineInfo, model.Access) {
		facts := f.Facts()
		var e model.EngineInfo
		var a model.Access
		for _, x := range facts.Setup.Engines {
			if x.ID == "claude-code" {
				e = x
			}
		}
		for _, x := range facts.Accesses {
			if x.ID == "claude-code" {
				a = x
			}
		}
		return e, a
	}
	// Before any agent is chosen, the step looks at the sign-in by itself.
	until(t, "the sign-in is known", func() bool { e, _ := claude(); return e.Signed == agents.SignedNone && !f.feeding(signFeed) })
	e, a := claude()
	if !e.Installed || e.Checking {
		t.Errorf("engine = %+v", e)
	}
	// No agent is the main one yet, so none is a problem.
	if a.Status != model.AccessOff || a.Note != "Not signed in." {
		t.Errorf("access = %+v", a)
	}

	// It may still be chosen: the owner can sign in later. As the main
	// agent, its missing sign-in is a problem now.
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "claude-code"}); err != nil {
		t.Fatalf("an agent that is not signed in could not be chosen: %v", err)
	}
	if _, a := claude(); a.Status != model.AccessExpired || !strings.Contains(a.Note, "not signed in") {
		t.Errorf("as the main agent, access = %+v", a)
	}

	// Signed in now: checking again says so.
	signed.Store(agents.SignedClaudeAI)
	if err := f.do(t, action.Action{Type: "integration.check"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the new sign-in is seen", func() bool {
		e, _ := claude()
		return e.Signed == agents.SignedClaudeAI && !f.feeding(signFeed) && !f.feeding(plugFeed)
	})
	if _, a = claude(); a.Status != model.AccessOk {
		t.Errorf("access once signed in = %+v", a)
	}
}

// What "claude mcp list" prints for an account with claude.ai connectors.
const claudeMCPList = `Checking MCP server health...

claude.ai Linear: https://mcp.linear.app/mcp - ✔ Connected
claude.ai Slack: https://mcp.slack.com/mcp - ! Needs authentication
`

func TestAClaudeAIConnectorIsFoundByItsPlainName(t *testing.T) {
	list := agents.ConnectorList("claude-code", claudeMCPList)
	if len(list) != 2 || list[0].Name != "claude.ai Linear" || !list[0].Usable() {
		t.Fatalf("the list = %+v", list)
	}
	for _, named := range []string{"", "Linear", "linear", "claude.ai Linear", "claude_ai_Linear"} {
		f, agent, p := withConnectors(t, list[0].Name, list[1].Name)
		p.states = map[string]string{list[1].Name: list[1].State}
		f.o.SignedIn = func(context.Context, string, string) string { return agents.SignedClaudeAI }
		_ = f.o.Store.SetMeta(toolsKey("claude-code"), "mcp__claude_ai_Linear__list_issues\nmcp__claude_ai_Linear__create_issue\nmcp__claude_ai_Slack__read_channel")
		agent.answers = []answer{said(linearAnswer)}
		choose(t, f, action.SettingsPatch{Tracker: ptr("linear"), TrackerConnector: ptr(named)})
		facts := settledFeed(t, f, feedTracker)
		reads := readsOf(agent, "claude.ai Linear")
		if len(reads) != 1 || !slices.Equal(reads[0].Tools, []string{"mcp__claude_ai_Linear__list_issues", "mcp__claude_ai_Linear__create_issue"}) {
			t.Errorf("named %q: the reads = %+v", named, reads)
			continue
		}
		if facts.Setup.TrackerNote != nil || capability(facts, "tracker").State != model.CapReady {
			t.Errorf("named %q: a connected Linear has a note: %+v", named, facts.Setup.TrackerNote)
		}
	}
}

// The tracker was read before Claude Code was signed in, so it had no
// connector then. Signing in brings the claude.ai ones: the tracker is read
// again at once, and the note that it isn't connected goes, so the page
// never says so beside a list that shows it connected.
func TestATrackerMissingItsConnectorIsReadAgainWhenTheConnectorComes(t *testing.T) {
	f, agent, p := withConnectors(t)
	var signed atomic.Value // the looks run in the background
	signed.Store(agents.SignedNone)
	f.o.SignedIn = func(context.Context, string, string) string { return signed.Load().(string) }
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)
	if n := trackerNote(facts); n.Text != "Claude Code: not signed in" {
		t.Fatalf("before the sign-in, the note = %+v", n)
	}

	p.mu.Lock()
	p.names = []string{"claude.ai Linear", "claude.ai Gmail"}
	p.mu.Unlock()
	signed.Store(agents.SignedClaudeAI)
	agent.answers = []answer{said(linearAnswer)}
	f.lookPlugs(true) // what the end of a sign-in does
	until(t, "the tracker is read through the new connector", func() bool {
		return len(readsOf(agent, "claude.ai Linear")) == 1 && !f.feeding(plugFeed) && !f.feeding(feedTracker)
	})
	facts = f.Facts()
	if n := trackerNote(facts); n.Text != "" {
		t.Errorf("the tracker still has a note beside a connected Linear: %+v", n)
	}
	if task(facts, "ENG-7") == nil {
		t.Error("the tracker's tasks were not read")
	}
}

// When the agent itself said the tracker is not connected, a new list of
// the same connectors does not start another read by itself; Check again on
// the connectors does.
func TestCheckAgainReadsAgainWhatWasNotConnected(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said(`{"connected": false}`)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)
	if n := trackerNote(facts); n.Text != "Linear: not connected" {
		t.Fatalf("the note = %+v", n)
	}
	f.lookPlugs(true)
	until(t, "the look ends", func() bool { return !f.feeding(plugFeed) })
	if got := len(readsOf(agent, "Linear")); got != 1 {
		t.Fatalf("a look at the same connectors read the tracker again: %d reads", got)
	}

	agent.answers = []answer{said(linearAnswer)}
	if err := f.do(t, action.Action{Type: "setup.connectors"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the tracker is read again", func() bool {
		return len(readsOf(agent, "Linear")) == 2 && !f.feeding(plugFeed) && !f.feeding(feedTracker)
	})
	if n := trackerNote(f.Facts()); n.Text != "" {
		t.Errorf("after Check again, the note = %+v", n)
	}
}

// A read whose agent answers "not connected" for a connector the list shows
// connected never says "isn't connected": the run says what kept the agent
// from it, and Check again reads it again.
func TestAConnectedConnectorTheAgentCouldNotReachIsNotCalledMissing(t *testing.T) {
	linear := func(status string) []runner.Server {
		return []runner.Server{{Name: "claude.ai Slack", Status: "connected"}, {Name: "claude.ai Linear", Status: status}}
	}
	for _, c := range []struct {
		name string
		res  runner.Result
		want string
	}{
		{"still starting", runner.Result{Listed: true, Servers: linear("pending")}, "Linear was still starting in Claude Code"},
		{"failed", runner.Result{Listed: true, Servers: linear("failed")}, "Linear did not start in Claude Code when it was asked (failed)"},
		{"wants a sign-in", runner.Result{Listed: true, Servers: linear("needs-auth")}, "Linear asked Claude Code for a sign-in"},
		{"not loaded", runner.Result{Listed: true, Servers: []runner.Server{{Name: "claude.ai Slack", Status: "connected"}}}, "not among the connectors Claude Code had started"},
		{"none started", runner.Result{Listed: true}, "not among the connectors Claude Code had started"},
		{"refused", runner.Result{Listed: true, Servers: linear("connected"), Blocked: []string{"mcp__claude_ai_Linear__issues_overview"}}, "kept it from Linear's issues_overview"},
		{"there, but said not", runner.Result{Listed: true, Servers: linear("connected")}, "Linear was connected, but Claude Code answered that it could not reach it"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, agent, _ := withConnectors(t, "claude.ai Linear")
			c.res.Answer = `{"connected": false}`
			agent.answers = []answer{says(c.res, nil)}
			choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
			n := trackerNote(settledFeed(t, f, feedTracker))
			if strings.Contains(n.Text+n.Detail, "isn't connected") || n.Text != "Linear: not read" || !strings.Contains(n.Detail, c.want) || !n.Broken {
				t.Fatalf("the note = %+v, want %q", n, c.want)
			}

			agent.answers = []answer{said(linearAnswer)}
			if err := f.do(t, action.Action{Type: "setup.connectors"}); err != nil {
				t.Fatal(err)
			}
			until(t, "the tracker is read again", func() bool {
				return len(readsOf(agent, "claude.ai Linear")) == 2 && !f.feeding(plugFeed) && !f.feeding(feedTracker)
			})
			if n := trackerNote(f.Facts()); n.Text != "" {
				t.Errorf("after Check again, the note = %+v", n)
			}
		})
	}
}

func TestASprintACycleOrAnIterationIsNoProject(t *testing.T) {
	for _, c := range []struct{ name, kind, want string }{
		{"Checkout revamp", "", "Checkout revamp"},
		{"Checkout revamp", "project", "Checkout revamp"},
		{"Payments", "epic", "Payments"},
		{"Release 2.4", "milestone", "Release 2.4"},
		{"Winter push", "sprint", ""},
		{"Winter push", "Cycle", ""},
		{"Q3", "iteration", ""},
		{"Cycle 14", "", ""},
		{"Sprint 12", "", ""},
		{"Q3 Sprint 2", "", ""},
		{"Iteration #3", "", ""},
		{"Current sprint", "", ""},
		{"Спринт 5", "", ""},
		{"Cycle 14", "project", ""}, // the name says it, whatever the kind
		{"Billing cycle rework", "", "Billing cycle rework"},
		{"Lifecycle 2", "", "Lifecycle 2"},
		{"  ", "", ""},
	} {
		if got := projectGroup(c.name, c.kind); got != c.want {
			t.Errorf("projectGroup(%q, %q) = %q, want %q", c.name, c.kind, got, c.want)
		}
	}
}

func TestAReadKeptFromBeforeDoesNotMakeACycleAProject(t *testing.T) {
	tr := tracked{System: "linear"}
	if id, _ := issueProject(tr, trackedIssue{Key: "ENG-3", Group: "Cycle 14"}, "Linear", nil); id != "ENG" {
		t.Errorf("a cycle kept from an older read is the project %q", id)
	}
	other := tracked{System: "clickup"}
	if id, label := issueProject(other, trackedIssue{Key: "86a1b2c3d", Project: "Sprint 3"}, "ClickUp", nil); id != "clickup" || label != "ClickUp" {
		t.Errorf("a sprint list is the project %q %q", id, label)
	}
}
