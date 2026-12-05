// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package team

import (
	"slices"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

var now = time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)

func daysAgo(n float64) time.Time { return now.Add(-time.Duration(n * float64(day))) }

func input() Input {
	return Input{
		Names: map[string]string{"mira": "Mira Holt"},
		From:  []string{"GitHub"},
		Pulls: []Pull{
			// waits for a review for five days; the reviewer asked has not answered
			{Ref: "acme/api#1", Title: "Retry uploads", Author: "mira", Open: true, Created: daysAgo(6), Asked: []Ask{{Login: "theo", Since: daysAgo(5)}, {Login: "core-team"}}}, // a team asked is not a person,
			// fresh, checks fail
			{Ref: "acme/api#2", Title: "Faster search", Author: "mira", Open: true, Created: daysAgo(1), ChecksFail: true},
			// a draft and an approved one are not waiting
			{Ref: "acme/web#3", Title: "Try a new menu", Author: "theo", Open: true, Draft: true, Created: daysAgo(20)},
			{Ref: "acme/web#4", Title: "Fix the footer", Author: "theo", Open: true, Approved: true, Created: daysAgo(9)},
			// merged: counted, not shown
			{Ref: "acme/api#5", Author: "mira", Merged: daysAgo(2)},
			{Ref: "acme/api#6", Author: "mira", Merged: daysAgo(12)},
			{Ref: "acme/api#7", Author: "theo", Merged: daysAgo(40)},
			{Ref: "acme/api#8", Author: "dependabot[bot]", Open: true, Created: daysAgo(30)},
		},
		Tasks: []Task{
			{Ref: "APP-1", Title: "Billing export", Assignee: "theo", State: Doing, Since: daysAgo(8)},
			{Ref: "APP-2", Title: "Login loop", Assignee: "ana", State: Blocked, Since: daysAgo(4)},
			{Ref: "APP-3", Title: "Docs", Assignee: "ana", State: Doing, Since: daysAgo(1)},
			{Ref: "APP-4", Assignee: "ana", State: Done, Closed: daysAgo(3)},
			{Ref: "APP-5", Assignee: "ana", State: Done, Closed: daysAgo(25)},
			{Ref: "APP-6", Assignee: "theo", State: Todo, Since: daysAgo(50)},
		},
	}
}

func person(t *testing.T, team model.Team, login string) model.TeamPerson {
	t.Helper()
	for _, p := range team.People {
		if p.Login == login {
			return p
		}
	}
	t.Fatalf("no row for %s in %+v", login, team.People)
	return model.TeamPerson{}
}

func whys(items []model.TeamItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Ref+": "+it.Why)
	}
	return out
}

func TestEveryPersonGetsOneRowOfFacts(t *testing.T) {
	team := Build(input(), model.TeamSettings{}, now)
	if !slices.Equal(team.Everyone, []string{"ana", "mira", "theo"}) || team.StuckDays != StuckDays {
		t.Fatalf("everyone %v, days %d", team.Everyone, team.StuckDays)
	}
	// sorted by name; a bot is nobody
	var order []string
	for _, p := range team.People {
		order = append(order, p.Login)
	}
	if !slices.Equal(order, []string{"ana", "mira", "theo"}) {
		t.Errorf("rows %v", order)
	}

	mira := person(t, team, "mira")
	if mira.Name != "Mira Holt" || len(mira.Now) != 2 || mira.Now[0].Ref != "acme/api#2" || mira.Merged7 != 1 || mira.Merged30 != 2 {
		t.Errorf("mira: %+v", mira)
	}
	if got := whys(mira.Stuck); !slices.Equal(got, []string{"acme/api#1: waits for a review 6 days", "acme/api#2: checks fail"}) {
		t.Errorf("mira stuck %q", got)
	}

	theo := person(t, team, "theo")
	if got := whys(theo.Stuck); !slices.Equal(got, []string{"APP-1: in progress 8 days", "acme/api#1: review asked 5 days ago"}) {
		t.Errorf("theo stuck %q", got)
	}
	if len(theo.Now) != 3 || theo.Merged30 != 0 {
		t.Errorf("theo: %+v", theo)
	}
	if theo.Stuck[1].Kind != model.TeamReview {
		t.Errorf("a review asked is not a review: %+v", theo.Stuck[1])
	}

	ana := person(t, team, "ana")
	if got := whys(ana.Stuck); !slices.Equal(got, []string{"APP-2: blocked 4 days"}) || ana.Closed7 != 1 || ana.Closed30 != 2 || len(ana.Now) != 2 {
		t.Errorf("ana: %+v", ana)
	}
}

func TestTheLeadNarrowsTheViewAndSetsWhenItIsStuck(t *testing.T) {
	team := Build(input(), model.TeamSettings{People: []string{"Theo", "nobody-here"}, StuckDays: 10}, now)
	if len(team.People) != 2 || team.People[0].Login != "nobody-here" || team.People[1].Login != "theo" {
		t.Fatalf("rows %+v", team.People)
	}
	if len(team.Everyone) != 3 {
		t.Errorf("everyone is still offered: %v", team.Everyone)
	}
	if empty := team.People[0]; len(empty.Now)+len(empty.Stuck)+empty.Merged30 != 0 || empty.Now == nil {
		t.Errorf("a chosen person without anything: %+v", empty)
	}
	if theo := team.People[1]; len(theo.Stuck) != 0 {
		t.Errorf("after 10 days nothing of theo's is stuck yet: %q", whys(theo.Stuck))
	}
}

func TestNothingReadIsAnEmptyView(t *testing.T) {
	team := Build(Input{}, model.TeamSettings{}, now)
	if team.People == nil || team.Everyone == nil || team.From == nil || team.Problems == nil || len(team.People) != 0 {
		t.Errorf("%+v", team)
	}
}
