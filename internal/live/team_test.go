// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/team"
	"github.com/vossforge/slackoff/internal/youtrack"
)

// teamGitHub is the stand-in GitHub that can also read everyone's pull
// requests, and counts how often it was asked.
type teamGitHub struct {
	*fakeGitHub
	asked [][]string
	pulls []team.Pull
}

func (g *teamGitHub) TeamPulls(_ context.Context, _ string, repos []string, _ time.Time) ([]team.Pull, bool, error) {
	g.asked = append(g.asked, repos)
	return g.pulls, false, nil
}

func TestTheTeamViewReadsNothingWhileItIsOff(t *testing.T) {
	f := newLive(t)
	gh := &teamGitHub{fakeGitHub: f.gh, pulls: []team.Pull{
		{Ref: "example-org/shop#7", Title: "Faster cart", Author: "rosa-lin", Open: true, Created: f.clock.Add(-5 * 24 * time.Hour)},
		{Ref: "example-org/shop#6", Author: "rosa-lin", Merged: f.clock.Add(-2 * 24 * time.Hour)},
	}}
	f.Live.o.GitHub = gh
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "pick.set", Scope: "repo", ID: "example-org/shop", Mode: model.PickWorking}); err != nil {
		t.Fatal(err)
	}

	if f.Facts().Settings.Team.On {
		t.Fatal("the team view is on in a new app")
	}
	if _, ok := f.Team(); ok || len(gh.asked) != 0 {
		t.Fatalf("off, the team view answered or read GitHub %d times", len(gh.asked))
	}

	on := true
	if err := f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{TeamOn: &on}}); err != nil {
		t.Fatal(err)
	}
	got, ok := f.Team()
	if !ok || len(gh.asked) != 1 || !slices.Equal(gh.asked[0], []string{"example-org/shop"}) {
		t.Fatalf("on: %v, asked %v", ok, gh.asked)
	}
	if len(got.People) != 1 || got.People[0].Login != "rosa-lin" || got.People[0].Merged7 != 1 || len(got.People[0].Stuck) != 1 ||
		!slices.Equal(got.From, []string{"GitHub"}) {
		t.Errorf("%+v", got)
	}
	f.Team() // what was read a moment ago is shown again, not read again
	if len(gh.asked) != 1 {
		t.Errorf("read %d times", len(gh.asked))
	}
}

// teamOn turns the team view on.
func teamOn(t *testing.T, f *fixture) {
	t.Helper()
	on := true
	if err := f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{TeamOn: &on}}); err != nil {
		t.Fatal(err)
	}
}

func TestTheTeamViewReadsTheMergeRequestsOfTheOwnersGitLab(t *testing.T) {
	f, _, shop := working(t)
	git(t, shop, "remote", "add", "origin", "git@"+"gitlab.example.com:Example-Group/Tools/shop.git")
	company(t, f, github.Pulls{})
	gl := &teamGitHub{fakeGitHub: f.gl, pulls: []team.Pull{
		{Ref: tools + "!7", Title: "Sort the shelves", Author: "dana", Open: true, Created: f.clock.Add(-time.Hour)},
		{Ref: tools + "!5", Author: "dana", Merged: f.clock.Add(-24 * time.Hour)},
	}}
	f.Live.o.GitLab = func(string) host.Client { return gl }
	teamOn(t, f)

	got, ok := f.Team()
	if !ok || len(gl.asked) != 1 || !slices.Equal(gl.asked[0], []string{tools}) {
		t.Fatalf("GitLab was asked for %v", gl.asked)
	}
	if !slices.Equal(got.From, []string{"GitLab"}) || len(got.Problems) != 0 {
		t.Errorf("from %v, problems %v", got.From, got.Problems)
	}
	if len(got.People) != 1 || got.People[0].Login != "dana" || len(got.People[0].Now) != 1 || got.People[0].Merged7 != 1 {
		t.Errorf("%+v", got.People)
	}
}

const jiraTeamAnswer = `{"connected": true, "site": "acme.atlassian.net", "tasks": [
 {"key": "PAY-1", "title": "Refunds", "assignee": "dana", "state": "In Progress", "category": "started", "since": "2026-02-20T10:00:00Z"},
 {"key": "PAY-2", "title": "Waits on the bank", "assignee": "lee", "state": "Blocked", "category": "blocked", "since": "2026-02-28T10:00:00Z"},
 {"key": "PAY-3", "title": "Shipped", "assignee": "lee", "state": "Done", "category": "done", "resolved": "2026-02-27T10:00:00Z"},
 {"key": "PAY-4", "title": "Shipped long ago", "assignee": "lee", "state": "Done", "category": "done", "resolved": "2025-12-01T10:00:00Z"},
 {"key": "OPS-9", "title": "Another project", "assignee": "kim", "state": "In Progress", "category": "started"},
 {"key": "https://evil.example", "title": "Not a key", "assignee": "kim", "category": "started"}
]}`

func TestTheTeamViewReadsEveryonesJiraTasksThroughTheAgent(t *testing.T) {
	f, agent, _ := withConnectors(t, "Notion", "Atlassian")
	agent.answers = []answer{said(jiraTeamAnswer)}
	pickProjects(t, f, "jira", "PAY")
	teamOn(t, f)

	first, _ := f.Team() // the read starts in the background; the view does not wait for it
	if slices.Contains(first.From, "Jira") || len(first.Problems) != 0 {
		t.Errorf("before the read: from %v, problems %v", first.From, first.Problems)
	}
	until(t, "the team's Jira read ends", func() bool { return !f.feeding(teamFeedID("jira")) })
	asked := readsOf(agent, "Atlassian")
	if len(asked) != 1 {
		t.Fatalf("the agent was asked %d times", len(asked))
	}
	r := asked[0]
	if r.Access != runner.ReadOnly || !strings.Contains(r.Prompt, "project in (PAY)") || !strings.Contains(r.Prompt, "not only the owner's") ||
		!strings.Contains(r.Prompt, "summary, status, assignee") {
		t.Errorf("the read was asked as %+v", r)
	}

	got, _ := f.Team()
	if !slices.Equal(got.From, []string{"Jira"}) || len(got.Problems) != 0 {
		t.Fatalf("from %v, problems %v", got.From, got.Problems)
	}
	people := map[string]model.TeamPerson{}
	for _, p := range got.People {
		people[p.Login] = p
	}
	if _, ok := people["kim"]; ok {
		t.Error("a task of a project nobody works on, or with no key, is shown")
	}
	dana := people["dana"]
	if len(dana.Now) != 1 || dana.Now[0].Link != "https://acme.atlassian.net/browse/PAY-1" || len(dana.Stuck) != 1 {
		t.Errorf("dana: %+v", dana)
	}
	lee := people["lee"]
	if len(lee.Now) != 1 || lee.Closed7 != 1 || lee.Closed30 != 1 {
		t.Errorf("lee: %+v", lee)
	}

	f.Team() // read a moment ago: not read again
	if n := len(readsOf(agent, "Atlassian")); n != 1 {
		t.Errorf("read %d times", n)
	}
}

func TestTheTeamViewAsksLinearByTeamAndSaysWhatFailed(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said("I could not do that.")}
	pickProjects(t, f, "linear", "ENG")
	teamOn(t, f)

	f.Team()
	until(t, "the team's Linear read ends", func() bool { return !f.feeding(teamFeedID("linear")) })
	asked := readsOf(agent, "Linear")
	if len(asked) != 1 || !strings.Contains(asked[0].Prompt, "team as the filter") || !strings.Contains(asked[0].Prompt, "ENG") {
		t.Fatalf("asked %+v", asked)
	}
	got, _ := f.Team()
	if len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "Linear could not be read") {
		t.Errorf("problems %v", got.Problems)
	}

	// a tracker whose connector the agent lacks says so, and only that
	g, _, _ := withConnectors(t, "Notion")
	pickProjects(t, g, "linear", "ENG")
	teamOn(t, g)
	g.Team()
	until(t, "the read ends", func() bool { return !g.feeding(teamFeedID("linear")) })
	if got, _ := g.Team(); len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "Linear has no connector") {
		t.Errorf("problems %v", got.Problems)
	}
}

func TestATaskIsBlockedOnlyWhereTheTrackerSaysSo(t *testing.T) {
	youtrackKind, _ := trackerKindOf(youtrackID)
	usual := youtrackKind.stages
	for _, c := range []struct {
		state string
		rules []model.StageRule
		want  string
	}{
		{"Waiting for QA", usual, team.Doing}, // testing, by its usual words
		{"On hold", usual, team.Todo},
		{"Blocked by design", usual, team.Todo},
		{"In Progress", usual, team.Doing},
		{"On hold", []model.StageRule{{State: "on hold", Stage: 1}}, team.Doing}, // the owner's rule names it
	} {
		got := teamTask("acme.youtrack.cloud", youtrack.TeamIssue{Issue: youtrack.Issue{ID: "APP-1", State: c.state}, Assignee: "dana"}, c.rules)
		if got.State != c.want {
			t.Errorf("YouTrack %q with %v: %s, want %s", c.state, c.rules, got.State, c.want)
		}
	}

	jira, _ := trackerKindOf("jira")
	site := tracked{System: "jira", Site: "acme.atlassian.net"}
	for _, c := range []struct {
		state, category string
		want            string
	}{
		{"Waiting for QA", "testing", team.Doing},
		{"On hold", "todo", team.Todo},
		{"Impeded", "blocked", team.Blocked},
		{"In Progress", "todo", team.Doing}, // the usual rule names the state
	} {
		got := teamTrackerTask(site, teamTrackedTask{Key: "PAY-1", Title: "x", State: c.state, Category: c.category}, jira.stages)
		if got.State != c.want {
			t.Errorf("Jira %q (%s): %s, want %s", c.state, c.category, got.State, c.want)
		}
	}
}

func TestTheMostRecentlyActiveRepositoriesAreReadFirst(t *testing.T) {
	f := newLive(t)
	gh := &teamGitHub{fakeGitHub: f.gh}
	f.Live.o.GitHub = gh
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	p := f.picks()
	var listed []github.Repo
	for i := range maxTeamRepos + 2 {
		name := fmt.Sprintf("example-org/r%02d", i)
		if err := p.pick(pickRepo, "", name, model.PickWorking); err != nil {
			t.Fatal(err)
		}
		if i > 0 { // r00 was never seen on GitHub's list; r01 was pushed longest ago
			listed = append(listed, github.Repo{Name: name, Pushed: f.clock.Add(-time.Duration(maxTeamRepos+2-i) * time.Hour)})
		}
	}
	data, _ := json.Marshal(p)
	if err := f.store.SetMeta(metaPicks, string(data)); err != nil {
		t.Fatal(err)
	}
	f.Live.mu.Lock()
	f.Live.rlook.list.Repos = listed
	f.Live.mu.Unlock()
	teamOn(t, f)

	got, _ := f.Team()
	if len(gh.asked) != 1 || len(gh.asked[0]) != maxTeamRepos {
		t.Fatalf("asked %v", gh.asked)
	}
	read := gh.asked[0]
	if read[0] != fmt.Sprintf("example-org/r%02d", maxTeamRepos+1) || slices.Contains(read, "example-org/r00") || slices.Contains(read, "example-org/r01") {
		t.Errorf("read %v", read)
	}
	if !slices.ContainsFunc(got.Problems, func(s string) bool { return strings.Contains(s, "most recently active") }) {
		t.Errorf("problems %v", got.Problems)
	}
}
