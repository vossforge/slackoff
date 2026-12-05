// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/store"
)

func TestAPullRequestsStateFollowsTheCodeHostsDecisionAndWhoIsAskedAgain(t *testing.T) {
	at := time.Date(2030, 5, 1, 12, 0, 0, 0, time.UTC)
	changes := host.Review{Login: "rosa", State: host.ReviewChanges, At: at}
	approved := host.Review{Login: "ben", State: host.ReviewApproved, At: at}
	cases := []struct {
		name string
		p    host.Pull
		want string
	}{
		{"changes asked, and not asked again: the owner's step",
			host.Pull{Decision: host.ReviewChanges, Reviews: []host.Review{changes}}, model.PRChanges},
		{"the reviewer who asked for changes is asked again: waits for them",
			host.Pull{Decision: host.ReviewChanges, Reviews: []host.Review{changes}, Asked: []host.Asked{{Login: "rosa", Since: at.Add(time.Hour)}}}, model.PRPublished},
		{"asked again with no time said: waits for them",
			host.Pull{Decision: host.ReviewChanges, Reviews: []host.Review{changes}, Asked: []host.Asked{{Login: "Rosa"}}}, model.PRPublished},
		{"asked before the review that asked for changes: the owner's step",
			host.Pull{Decision: host.ReviewChanges, Reviews: []host.Review{changes}, Asked: []host.Asked{{Login: "rosa", Since: at.Add(-time.Hour)}}}, model.PRChanges},
		{"changes asked by a team the reviews do not show: the owner's step",
			host.Pull{Decision: host.ReviewChanges}, model.PRChanges},
		{"one approval where the rules want more: not ready",
			host.Pull{Decision: host.ReviewRequired, Ruled: true, Reviews: []host.Review{approved}}, model.PRPublished},
		{"approved by the rules",
			host.Pull{Decision: host.ReviewApproved, Ruled: true}, model.PRApproved},
		{"no decision: the reviews count",
			host.Pull{Reviews: []host.Review{approved}}, model.PRApproved},
		{"no decision, the approver asked again: not approved",
			host.Pull{Reviews: []host.Review{approved}, Asked: []host.Asked{{Login: "ben", Since: at.Add(time.Minute)}}}, model.PRPublished},
	}
	for _, c := range cases {
		if got := prState(c.p, "example-login"); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestWhatTheBranchRulesWantIsKeptOnlyWhenTheCodeHostSaid(t *testing.T) {
	cases := []struct {
		p    host.Pull
		want string
	}{
		{host.Pull{}, ""},
		{host.Pull{Decision: host.ReviewRequired}, ""},
		{host.Pull{Ruled: true}, "none"},
		{host.Pull{Ruled: true, Decision: host.ReviewRequired}, "required"},
		{host.Pull{Ruled: true, Decision: host.ReviewApproved}, ""},
	}
	for _, c := range cases {
		if got := prRules(c.p); got != c.want {
			t.Errorf("%+v: %q, want %q", c.p, got, c.want)
		}
	}
}

func TestTheDiffSentToTheModelIsSizedFromItsWindow(t *testing.T) {
	if got := diffRoom(0); got != 240_000 {
		t.Errorf("unknown window: %d", got)
	}
	if got := diffRoom(1_000_000); got != 1_200_000 {
		t.Errorf("a long window: %d", got)
	}
	f := newLive(t)
	if got := f.window("claude-code"); got != 0 {
		t.Fatalf("no conversation yet: %d", got)
	}
	t0 := time.Date(2030, 5, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []store.Conversation{
		{Name: "a", Engine: "claude-code", Window: 200_000, Updated: t0},
		{Name: "b", Engine: "claude-code", Window: 1_000_000, Updated: t0.Add(time.Hour)},
		{Name: "c", Engine: "claude-code", Updated: t0.Add(2 * time.Hour)}, // its window is not known
		{Name: "d", Engine: "codex", Window: 400_000, Updated: t0.Add(3 * time.Hour)},
	} {
		if err := f.store.SaveConversation(c); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.window("claude-code"); got != 1_000_000 {
		t.Errorf("the latest known window of the engine: %d", got)
	}
	// a colleague's change is cut where the room ends, not at a fixed size
	big := model.DiffFile{Name: "big.go"}
	for i := 0; i < 2000; i++ {
		big.Lines = append(big.Lines, model.DiffLine{Kind: "add", New: i + 1, Text: strings.Repeat("x", 100)})
	}
	p := host.Pull{Title: "Big", Author: "rosa", Head: "big", Base: "main"}
	small, large := colleagueRequest("example-org/shop#1", p, []model.DiffFile{big}, false, 10_000), colleagueRequest("example-org/shop#1", p, []model.DiffFile{big}, false, 1_000_000)
	if len(small) > 20_000 || len(large) < 200_000 {
		t.Errorf("the change is not cut by the room: %d and %d", len(small), len(large))
	}
}

func TestATrackerTaskAssignedToSomeoneElseIsDropped(t *testing.T) {
	data, err := keepTracked("youtrack", time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))([]byte(`{"site": "example.youtrack.cloud", "issues": [
		{"key": "APP-1", "title": "Mine", "category": "todo", "mine": true},
		{"key": "APP-2", "title": "Someone else's", "category": "todo", "mine": false, "assignee": "someone"},
		{"key": "APP-3", "title": "Not said", "category": "todo"}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.Contains(got, "APP-1") || strings.Contains(got, "APP-2") || !strings.Contains(got, "APP-3") {
		t.Errorf("kept: %s", got)
	}
	if strings.Contains(got, "someone") {
		t.Errorf("the assignee is kept: %s", got)
	}
	if prompt := trackerPrompt(model.Settings{Tracker: "jira"})([]string{"atlassian"}); !strings.Contains(prompt, `"mine"`) || !strings.Contains(prompt, "assignee") {
		t.Errorf("the tracker is not asked whose a task is: %s", prompt)
	}
}
