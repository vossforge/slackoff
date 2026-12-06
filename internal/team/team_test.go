// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package team

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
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

func tags(p model.TeamPerson) []string {
	var out []string
	for _, t := range p.Tags {
		out = append(out, t.Tone+" "+t.Text)
	}
	return out
}

func TestEachPersonHasAStateInAFewWords(t *testing.T) {
	team := Build(input(), model.TeamSettings{}, now)

	// mira's PR waits on theo: gray on her card, orange on his
	mira := person(t, team, "mira")
	if got := tags(mira); !slices.Equal(got, []string{"act Checks failing", "info Waiting on review"}) || !mira.Attention || mira.Load != "In work" {
		t.Errorf("mira: %q %v %q", got, mira.Attention, mira.Load)
	}
	theo := person(t, team, "theo")
	if got := tags(theo); !slices.Equal(got, []string{"nudge Owes 1 review", "info Task taking long"}) || !theo.Attention {
		t.Errorf("theo: %q", got)
	}
	ana := person(t, team, "ana")
	if got := tags(ana); !slices.Equal(got, []string{"act Blocked"}) || !ana.Attention {
		t.Errorf("ana: %q", got)
	}

	// only waiting on others is no reason for the lead to step in
	in := Input{Pulls: []Pull{{Ref: "a/b#1", Author: "kai", Open: true, Created: daysAgo(9)}}}
	kai := person(t, Build(in, model.TeamSettings{}, now), "kai")
	if got := tags(kai); !slices.Equal(got, []string{"info Waiting on review"}) || kai.Attention {
		t.Errorf("kai: %q %v", got, kai.Attention)
	}
}

func TestACardShowsAtMostTwoTagsTheMostUrgentFirst(t *testing.T) {
	in := Input{
		Pulls: []Pull{
			{Ref: "a/b#1", Author: "kai", Open: true, Created: daysAgo(1), ChecksFail: true},
			{Ref: "a/b#2", Author: "lea", Open: true, Created: daysAgo(9), Asked: []Ask{{Login: "kai", Since: daysAgo(8)}}},
			{Ref: "a/b#3", Author: "lea", Open: true, Created: daysAgo(9), Asked: []Ask{{Login: "kai", Since: daysAgo(7)}}},
		},
		Tasks: []Task{{Ref: "X-1", Assignee: "kai", State: Blocked, Since: daysAgo(0.5)}},
	}
	kai := person(t, Build(in, model.TeamSettings{}, now), "kai")
	if got := tags(kai); !slices.Equal(got, []string{"act Blocked", "act Checks failing"}) {
		t.Errorf("kai: %q", got)
	}
	// a task the tracker marks blocked is stuck at once, in the server's order
	if got := whys(kai.Stuck); !slices.Equal(got, []string{"a/b#2: review asked 8 days ago", "a/b#3: review asked 7 days ago", "a/b#1: checks fail", "X-1: blocked"}) {
		t.Errorf("kai stuck %q", got)
	}
	if kai.Stuck[0].Tone != model.TeamNudge || kai.Stuck[3].Tone != model.TeamAct {
		t.Errorf("tones %+v", kai.Stuck)
	}
	in.Tasks = nil
	in.Pulls[0].ChecksFail = false
	kai = person(t, Build(in, model.TeamSettings{}, now), "kai")
	if got := tags(kai); !slices.Equal(got, []string{"nudge Owes 2 reviews"}) {
		t.Errorf("kai owes: %q", got)
	}
}

func TestTheItemsSayWhatTheSourceSays(t *testing.T) {
	team := Build(input(), model.TeamSettings{}, now)
	flags := map[string]model.TeamItem{}
	for _, p := range team.People {
		for _, it := range p.Now {
			flags[it.Ref] = it
		}
	}
	if !flags["acme/web#3"].Draft || !flags["acme/web#4"].Approved || !flags["acme/api#2"].ChecksFail || !flags["APP-2"].Blocked {
		t.Errorf("flags %+v", flags)
	}
	if it := flags["APP-3"]; it.Draft || it.Approved || it.ChecksFail || it.Blocked || it.Tone != "" {
		t.Errorf("a plain task %+v", it)
	}
}

func TestLoadIsSaidInAWord(t *testing.T) {
	in := Input{}
	for i := range Overloaded {
		in.Tasks = append(in.Tasks, Task{Ref: fmt.Sprint("X-", i), Assignee: "kai", State: Doing, Since: daysAgo(0)})
	}
	in.Tasks = append(in.Tasks, Task{Ref: "Y-1", Assignee: "lea", State: Doing, Since: daysAgo(0)}, Task{Ref: "Y-2", Assignee: "max", State: Done, Closed: daysAgo(1)})
	team := Build(in, model.TeamSettings{}, now)
	for login, want := range map[string]string{"kai": "Overloaded", "lea": "In work", "max": "Clear"} {
		if p := person(t, team, login); p.Load != want || p.Tags == nil || p.Attention {
			t.Errorf("%s: %q %v", login, p.Load, p.Tags)
		}
	}
	if b, _ := json.Marshal(person(t, team, "max")); !strings.Contains(string(b), `"tags":[]`) {
		t.Errorf("tags are a list: %s", b)
	}
}
