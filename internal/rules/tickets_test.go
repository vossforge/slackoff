// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"slices"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

func ticketFacts() model.Facts {
	return model.Facts{
		Tasks: []model.Task{
			{Key: "KITE-12", Title: "Scrubber jumps back", TrackerPulls: []string{"https://code.example/acme/player/pull/9"}},
			{Key: "LOOM-3", Title: "Offline sync"},
		},
		PullRequests: []model.PullRequest{
			{ID: "held", Task: "LOOM-3", Title: "Sync queue", Head: "loom-3-queue", Repo: "acme/sync"},
			{ID: "branch", Title: "Scrubber keeps its place", Head: "feature/kite-12_scrubber", Repo: "acme/web"},
			{ID: "two", Title: "KITE-12, KITE-14: one seek bar for both", Head: "seek", Repo: "acme/api"},
			{ID: "commit", Title: "Faster seeking", Head: "seek-speed", Repo: "acme/api", CommitTitles: []string{"wip", "kite-15 cache the frames"}},
			{ID: "body", Title: "Thumbnails", Head: "thumbs", Repo: "acme/web", Description: "Part of [LOOM-4](https://tracker.example/LOOM-4)."},
			{ID: "linked", Title: "Player tweaks", Head: "tweaks", Repo: "acme/player", Link: "https://code.example/acme/player/pull/9"},
			{ID: "none", Title: "Bump UTF-8 decoder", Head: "fix-2024", Repo: "acme/web", Description: "See RFC-9110 and SHA-256."},
			{ID: "youtrack", Title: "Mixed: NOVA-77 in the title", Head: "x", Repo: "acme/web"},
			{ID: "glued", Title: "Glued fooKITE-12 is no key", Head: "fooKITE-13", Repo: "acme/web"},
		},
	}
}

func TestAPullRequestIsForTheTicketsItsTaskBranchTitleDescriptionAndCommitsName(t *testing.T) {
	f := ticketFacts()
	got := PullTickets(&f)
	want := map[string][]string{
		"held":     {"LOOM-3"},
		"branch":   {"KITE-12"},            // feature/kite-12_scrubber: the underscore ends the key
		"two":      {"KITE-12", "KITE-14"}, // both, the first one first
		"commit":   {"KITE-15"},            // a commit names it; its project is known from a task
		"body":     {"LOOM-4"},
		"linked":   {"KITE-12"}, // the tracker links it to the task
		"youtrack": {"NOVA-77"}, // a key in capitals in a title is a key, its project known or not
	}
	for id, w := range want {
		if !slices.Equal(got[id], w) {
			t.Errorf("%s: %v, want %v", id, got[id], w)
		}
	}
	for _, id := range []string{"none", "glued"} {
		if k, ok := got[id]; ok {
			t.Errorf("%s names no ticket, got %v", id, k)
		}
	}
}

func TestTheDerivedViewsGroupPullRequestsByTicketAndTheTaskPageSaysWhatElseOneIsFor(t *testing.T) {
	f := ticketFacts()
	d := Derive(&f, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	if v := d.PRs["two"].Tickets; !slices.Equal(v, []string{"KITE-12", "KITE-14"}) {
		t.Errorf("tickets of two: %v", v)
	}
	if v := d.PRs["none"].Tickets; v != nil {
		t.Errorf("none: %v", v)
	}
	var ids []string
	var also []string
	for _, p := range d.Tasks["KITE-12"].Pulls {
		ids = append(ids, p.ID)
		if p.ID == "two" {
			also = p.Also
		}
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"branch", "linked", "two"}) {
		t.Errorf("KITE-12's pull requests: %v", ids)
	}
	if !slices.Equal(also, []string{"KITE-14"}) {
		t.Errorf("also: %v", also)
	}
}
