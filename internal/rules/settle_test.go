// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// byHand is a pull request the owner opened without the app, for a ticket it names.
func byHand(id, state, head string) model.PullRequest {
	return pr(id, state, func(p *model.PullRequest) { p.Task, p.Head, p.Yours = "", head, true })
}

func withReviewer(p model.PullRequest, now time.Time) model.PullRequest {
	p.Reviewers = []model.Reviewer{{Person: "rev", Verdict: "silent", Since: now.Add(-time.Hour)}}
	return p
}

func TestWorkWithAPullRequestIsNotBegunFromNothing(t *testing.T) {
	now := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	ticket := func(key string, started bool, stage int) model.Task {
		return model.Task{Key: key, Project: "p", Title: key, Started: started, Stage: stage, Plan: "", Steps: []model.Step{}}
	}
	f := model.Facts{
		Projects: []model.Project{{ID: "p"}},
		Tasks: []model.Task{
			ticket("PAY-1", false, 0), // "Ready for dev" in the tracker, its pull request open for review
			ticket("PAY-2", true, 3),  // in review, and a reviewer asked for changes: back at work
			ticket("PAY-3", false, 0), // approved: at the merge
			ticket("PAY-4", false, 0), // merged, in two repositories: at the release
			ticket("PAY-5", false, 0), // nothing anywhere: not begun
			ticket("PAY-6", true, 5),  // testing in the tracker; a draft does not send it back
			ticket("PAY-7", false, 0), // the pull request was closed unmerged: nothing begun
			{Key: "PAY-8", Project: "p", Closed: true},
		},
		PullRequests: []model.PullRequest{
			withReviewer(byHand("a#1", model.PRPublished, "feature/pay-1-rounding"), now),
			byHand("a#2", model.PRChanges, "pay-2"),
			byHand("a#3", model.PRApproved, "fix/PAY-3"),
			byHand("a#4", model.PRMerged, "pay-4-api"),
			byHand("a#6", model.PRDraft, "pay-6-more"),
			byHand("a#8", model.PRPublished, "pay-8"),
		},
		OtherPulls:  []model.PullRequest{byHand("b#4", model.PRMerged, "pay-4-web")},
		ClosedPulls: []model.PullRequest{byHand("a#7", model.PRClosed, "pay-7")},
	}
	before := f.Tasks[0]
	settled := Settle(&f)
	if f.Tasks[0].Started != before.Started {
		t.Error("the facts given were changed")
	}
	want := map[string]struct {
		started bool
		stage   int
	}{"PAY-1": {true, 3}, "PAY-2": {true, 1}, "PAY-3": {true, 4}, "PAY-4": {true, 5}, "PAY-5": {false, 0}, "PAY-6": {true, 5}, "PAY-7": {false, 0}, "PAY-8": {false, 0}}
	for _, tk := range settled {
		if w := want[tk.Key]; tk.Started != w.started || tk.Stage != w.stage {
			t.Errorf("%s: started %v at %d, want %v at %d", tk.Key, tk.Started, tk.Stage, w.started, w.stage)
		}
	}

	d := Derive(&f, now)
	for key, col := range map[string]int{"PAY-1": 3, "PAY-2": 1, "PAY-3": 4, "PAY-4": 5, "PAY-5": 0, "PAY-8": -1} {
		if got := d.Tasks[key].Column; got != col {
			t.Errorf("%s is in column %d, want %d", key, got, col)
		}
	}
	if v := d.Tasks["PAY-1"]; v.Turn != Colleagues || v.Text == "" {
		t.Errorf("a ticket whose pull request waits for reviewers: %+v", v)
	}
	if v := d.Tasks["PAY-2"]; v.Turn != Mine {
		t.Errorf("a ticket whose reviewers asked for changes: %+v", v)
	}
	if v := d.Tasks["PAY-4"]; v.Turn != Idle || v.Text != "Everything is merged; waiting for the release" {
		t.Errorf("a ticket all merged: %+v", v)
	}
	if v := d.Tasks["PAY-5"]; v.Turn != NotStarted {
		t.Errorf("a ticket nobody began: %+v", v)
	}
	if !f.Tasks[0].Started || f.Tasks[0].Stage != 3 {
		t.Errorf("the clients are sent the ticket as it was: %+v", f.Tasks[0])
	}
	if p := d.Projects["p"]; p.NotStarted != 2 || p.InReview != 4 || p.InProgress != 1 || p.Done != 1 {
		t.Errorf("progress %+v", p)
	}
}

func TestAPlanIsNotAskedForCodeThatIsWritten(t *testing.T) {
	now := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	f := model.Facts{
		Tasks:        []model.Task{{Key: "T-1", Started: true, Stage: 0, Plan: "1. Do it.", LastAnswer: &model.LastAnswer{Time: now, Asks: true}}},
		PullRequests: []model.PullRequest{byHand("a#1", model.PRPublished, "agent/t-1-x")},
	}
	d := Derive(&f, now)
	for _, a := range d.Tasks["T-1"].Actions {
		if a.Kind == "plan" {
			t.Errorf("a plan is offered for code that is written: %+v", d.Tasks["T-1"])
		}
	}
	if len(d.Home.Plans) != 0 || d.Tasks["T-1"].Column != 3 {
		t.Errorf("plans %v, column %d", d.Home.Plans, d.Tasks["T-1"].Column)
	}
}
