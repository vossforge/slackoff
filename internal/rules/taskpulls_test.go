// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"testing"

	"github.com/vossforge/slackoff/internal/model"
)

func TestPullRequestsInSeveralReposLinkToOneTask(t *testing.T) {
	task := model.Task{Key: "PAY-12", Started: true, TrackerPulls: []string{"https://code.example.test/acme/docs/pull/3"}}
	f := model.Facts{
		Tasks: []model.Task{task},
		PullRequests: []model.PullRequest{
			pr("acme/app#1", model.PRPublished, func(p *model.PullRequest) { p.Task = "PAY-12" }),
			pr("acme/api#2", model.PRMerged, func(p *model.PullRequest) { p.Task, p.Repo, p.Head = "", "acme/api", "fix/pay-12-rounding" }),
			pr("acme/web#4", model.PRPublished, func(p *model.PullRequest) { p.Task, p.Repo, p.Description = "", "acme/web", "Part of PAY-12." }),
			// another task's, and one that names a longer key: neither is this task's
			pr("acme/app#5", model.PRPublished, func(p *model.PullRequest) { p.Task, p.Title = "PAY-7", "PAY-12 follow-up" }),
			pr("acme/app#6", model.PRPublished, func(p *model.PullRequest) { p.Task, p.Title = "", "PAY-123 cleanup" }),
		},
		OtherPulls: []model.PullRequest{
			pr("acme/docs#3", model.PRMerged, func(p *model.PullRequest) {
				p.Task, p.Repo, p.Link = "", "acme/docs", "https://code.example.test/acme/docs/pull/3"
			}),
			pr("acme/api#2", model.PRMerged, func(p *model.PullRequest) { p.Task, p.Repo, p.Head = "", "acme/api", "fix/pay-12-rounding" }), // read twice, listed once
		},
	}
	pulls := TaskPulls(&f, &f.Tasks[0])
	var ids []string
	for _, p := range pulls {
		ids = append(ids, p.ID)
	}
	want := []string{"acme/app#1", "acme/web#4", "acme/api#2", "acme/docs#3"}
	if len(ids) != len(want) {
		t.Fatalf("pulls = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("pulls = %v, want %v (open first, then by repository)", ids, want)
		}
	}
	if n := PullRepos(pulls); n != 4 {
		t.Errorf("repos = %d, want 4", n)
	}
	v := Derive(&f, now).Tasks["PAY-12"]
	if len(v.Pulls) != 4 || v.Repos != 4 {
		t.Errorf("derived: %d pulls in %d repos, want 4 in 4", len(v.Pulls), v.Repos)
	}
	if pulls[0].State != PullOpen || pulls[2].State != PullMerged {
		t.Errorf("states = %s, %s", pulls[0].State, pulls[2].State)
	}
}

func TestATaskAndItsPullRequestsDisagreeOnlyTwoWays(t *testing.T) {
	merged := TaskPull{ID: "a", Repo: "acme/app", State: PullMerged}
	open := TaskPull{ID: "b", Repo: "acme/api", State: PullOpen}
	draft := TaskPull{ID: "c", Repo: "acme/web", State: PullDraft}
	closed := TaskPull{ID: "d", Repo: "acme/web", State: PullClosed}
	for _, c := range []struct {
		name  string
		done  bool
		pulls []TaskPull
		want  string
	}{
		{"all merged, not done", false, []TaskPull{merged, merged}, OffAllMerged},
		{"done, one still open", true, []TaskPull{merged, open}, OffStillOpen},
		{"done, a draft still open", true, []TaskPull{draft}, OffStillOpen},
		{"all merged and done", true, []TaskPull{merged}, ""},
		{"one merged, one open, not done", false, []TaskPull{merged, open}, ""},
		{"merged and closed, not done", false, []TaskPull{merged, closed}, ""},
		{"done, merged and closed", true, []TaskPull{merged, closed}, ""},
		{"no pull requests", true, nil, ""},
		{"no pull requests, not done", false, nil, ""},
	} {
		task := model.Task{Key: "PAY-12", Closed: c.done}
		if got := PullsOff(&task, c.pulls); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAClosedPullRequestStaysOnItsTaskWithWhy(t *testing.T) {
	f := model.Facts{
		Tasks:        []model.Task{{Key: "PAY-12", Started: true}},
		PullRequests: []model.PullRequest{pr("acme/app#7", model.PRPublished, func(p *model.PullRequest) { p.Task = "PAY-12" })},
		ClosedPulls: []model.PullRequest{pr("acme/app#6", model.PRClosed, func(p *model.PullRequest) {
			p.Task, p.CloseReason = "PAY-12", "Replaced by #7"
		})},
	}
	pulls := TaskPulls(&f, &f.Tasks[0])
	if len(pulls) != 2 || pulls[0].ID != "acme/app#7" || pulls[1].ID != "acme/app#6" {
		t.Fatalf("pulls = %+v", pulls)
	}
	if p := pulls[1]; p.State != PullClosed || p.Reason != "Replaced by #7" {
		t.Errorf("the closed one: %+v", p)
	}
	if pulls[0].Reason != "" {
		t.Errorf("an open one has no reason: %+v", pulls[0])
	}
}
