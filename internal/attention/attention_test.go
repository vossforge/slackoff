// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package attention

import (
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/mock"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

func TestItemsAreWhatHomeCounts(t *testing.T) {
	m, err := mock.New(mock.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f := m.Facts()
	d := rules.Derive(&f, time.Now())
	items := Items(&f, d)
	if d.Home.Count == 0 {
		t.Fatal("the demo should have something waiting")
	}
	if len(items) != d.Home.Count {
		t.Fatalf("%d items for a count of %d: %+v", len(items), d.Home.Count, items)
	}
	titles := map[string]bool{}
	for _, p := range f.PullRequests {
		titles[p.Title] = true
	}
	for _, task := range f.Tasks {
		titles[task.Title] = true
	}
	for _, it := range items {
		if it.Text == "" || it.Kind == "" || !strings.HasPrefix(it.ID, it.Kind+":") {
			t.Errorf("item %+v", it)
		}
		if titles[it.Text] {
			t.Errorf("a title in a notification: %q", it.Text)
		}
		switch {
		case it.Open == "home", strings.HasPrefix(it.Open, "task:"), strings.HasPrefix(it.Open, "changes:"), strings.HasPrefix(it.Open, "review:"):
		default:
			t.Errorf("open %q", it.Open)
		}
	}
}

func TestItemsOpenWhereTheyBelong(t *testing.T) {
	f := model.Facts{
		Questions:        []model.Question{{ID: "q1", Task: "LAN-1"}, {ID: "q2"}},
		OutgoingMessages: []model.OutgoingMessage{{ID: "m1", Task: "LAN-2"}},
		ReviewerThreads:  []model.ReviewerThread{{ID: "t1", PR: "pr7"}},
	}
	d := rules.Derived{Home: rules.Home{
		Questions: []string{"q1", "q2"}, Messages: []string{"m1"}, Replies: []string{"t1", "t9"},
		Merges: []string{"pr1"}, Problems: []string{"pr2"}, Pulls: []string{"pr3"}, Reviews: []string{"r1"},
		Plans: []string{"LAN-3"}, Approvals: []string{"LAN-4"}, Chat: []string{"c1"}, Work: []string{"w1"},
	}}
	want := map[string]string{
		"question:q1": "task:LAN-1", "question:q2": "home", "message:m1": "task:LAN-2",
		"reply:t1": "changes:pr7", "reply:t9": "home", "merge:pr1": "changes:pr1", "problem:pr2": "changes:pr2",
		"pull:pr3": "changes:pr3", "review:r1": "review:r1", "plan:LAN-3": "task:LAN-3", "approval:LAN-4": "task:LAN-4",
	}
	items := Items(&f, d)
	if len(items) != len(want) {
		t.Fatalf("items = %+v; chat items are not counted on Home and are not sent", items)
	}
	for _, it := range items {
		if want[it.ID] != it.Open {
			t.Errorf("%s opens %q, want %q", it.ID, it.Open, want[it.ID])
		}
	}
}

func TestNew(t *testing.T) {
	a, b, c := Item{ID: "a"}, Item{ID: "b"}, Item{ID: "c"}
	got := New([]Item{a, b}, []Item{b, c})
	if len(got) != 1 || got[0].ID != "c" {
		t.Fatalf("New = %+v", got)
	}
	if New(nil, nil) != nil {
		t.Fatal("nothing new from nothing")
	}
}
