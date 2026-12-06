// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

func keys(list []model.Task) string {
	var s []string
	for _, t := range list {
		s = append(s, t.Key)
	}
	return strings.Join(s, " ")
}

func TestLatestIsTheNewestOfEverythingThatHappenedToATask(t *testing.T) {
	made := ago(30 * 24 * time.Hour)
	at := func(d time.Duration) *time.Time { x := ago(d); return &x }
	mk := func(key string, mut ...func(*model.Task)) model.Task {
		t := model.Task{Key: key, Project: "p", Title: "A task"}
		t.StageDates[0] = &made
		for _, m := range mut {
			m(&t)
		}
		return t
	}
	f := &model.Facts{
		People: people(),
		Tasks: []model.Task{
			mk("T-made"),
			mk("T-updated", func(t *model.Task) { t.Updated = ago(20 * time.Hour) }),
			mk("T-stage", func(t *model.Task) { t.StageDates[2] = at(19 * time.Hour) }),
			mk("T-turn", func(t *model.Task) { t.LastAnswer = &model.LastAnswer{Time: ago(18 * time.Hour)} }),
			mk("T-step", func(t *model.Task) { t.Steps = []model.Step{{Time: ago(17 * time.Hour)}} }),
			mk("T-working", func(t *model.Task) { t.AssistantNow = &model.Activity{Since: ago(16 * time.Hour)} }),
			mk("T-awaits", func(t *model.Task) { t.Awaiting = &model.Awaiting{Since: ago(15 * time.Hour)} }),
			mk("T-pr"), mk("T-comment"), mk("T-question"), mk("T-activity"), mk("T-agent"),
			mk("T-future", func(t *model.Task) { t.Updated = now.Add(time.Hour) }),
			{Key: "T-nothing", Project: "p", Title: "Nothing known"},
		},
		PullRequests: []model.PullRequest{
			pr("p1", model.PRPublished, task("T-pr"), func(p *model.PullRequest) { p.Updated = ago(14 * time.Hour) }),
			pr("p2", model.PRPublished, task("T-comment"), func(p *model.PullRequest) { p.Updated = ago(40 * 24 * time.Hour) }),
		},
		ReviewerThreads: []model.ReviewerThread{{ID: "th", PR: "p2", Person: "rosa", Status: model.ThreadOpen, Time: ago(13 * time.Hour)}},
		Questions:       []model.Question{{ID: "q", Task: "T-question", Status: model.QuestionOpen, Asked: ago(12 * time.Hour)}},
		Activity:        []model.ActivityItem{{Task: "T-activity", Time: ago(11 * time.Hour)}},
	}
	f.Assistant.Agents = []model.Agent{{Task: "T-agent", Since: ago(10 * time.Hour)}}

	d := Derive(f, now)
	want := map[string]time.Time{
		"T-made": made, "T-updated": ago(20 * time.Hour), "T-stage": ago(19 * time.Hour), "T-turn": ago(18 * time.Hour),
		"T-step": ago(17 * time.Hour), "T-working": ago(16 * time.Hour), "T-awaits": ago(15 * time.Hour), "T-pr": ago(14 * time.Hour),
		"T-comment": ago(13 * time.Hour), "T-question": ago(12 * time.Hour), "T-activity": ago(11 * time.Hour), "T-agent": ago(10 * time.Hour),
		"T-future": made, // a time to come says nothing about what happened
	}
	for key, at := range want {
		if got := d.Tasks[key].Latest; got == nil || !got.Equal(at) {
			t.Errorf("%s: latest = %v, want %v", key, got, at)
		}
	}
	if got := d.Tasks["T-nothing"].Latest; got != nil {
		t.Errorf("a task with no time has no latest, got %v", got)
	}

	got := keys(NewestFirst(f.Tasks, d.Tasks))
	if want := "T-agent T-activity T-question T-comment T-pr T-awaits T-working T-step T-turn T-stage T-updated T-future T-made T-nothing"; got != want {
		t.Fatalf("newest first = %s\nwant %s", got, want)
	}
	if f.Tasks[0].Key != "T-made" {
		t.Fatal("NewestFirst must leave the facts' own list as it was")
	}
}

func TestOneMomentFallsBackToTheKey(t *testing.T) {
	same := ago(time.Hour)
	views := map[string]TaskView{"B-2": {Latest: &same}, "B-1": {Latest: &same}}
	list := []model.Task{{Key: "B-3"}, {Key: "B-2"}, {Key: "B-1"}}
	if got, want := keys(NewestFirst(list, views)), "B-1 B-2 B-3"; got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
}

func TestHomeShowsTheNewerOfTwoPlansFirstWhenTheRankGivesNoOrder(t *testing.T) {
	plan := func(key string, updated time.Duration) model.Task {
		return startedTask(stage(0), func(t *model.Task) {
			t.Key, t.Plan, t.Updated = key, "1. Do it.", ago(updated)
			t.LastAnswer = &model.LastAnswer{Time: ago(30 * 24 * time.Hour), Asks: true}
		})
	}
	f := &model.Facts{People: people(), Tasks: []model.Task{plan("P-old", 5*time.Hour), plan("P-new", time.Hour)}}
	var got []string
	for _, r := range Derive(f, now).Home.Order {
		got = append(got, r.Kind+":"+r.ID)
	}
	if want := "plan:P-new plan:P-old"; strings.Join(got, " ") != want {
		t.Fatalf("order = %v, want %s", got, want)
	}
}
