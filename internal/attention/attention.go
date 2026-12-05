// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package attention names what waits for the owner, one item each, for the
// phones' notifications. What waits is what package rules counts on Home
// (rules.Home.Count); nothing here decides it again. The words name only the
// kind of thing that waits, never its title: a notification travels through
// the phone maker's servers and shows on a locked screen.
package attention

import (
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

// Item is one thing that waits for the owner.
type Item struct {
	// ID stays the same for as long as the thing waits: "review:r1".
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	// Open is where the phone opens it: "task:<key>", "changes:<pull request
	// id>", "review:<id>" or "home".
	Open string `json:"open"`
}

// Kinds, in the order Home lists them, with their words.
var words = map[string]string{
	"question": "The assistant asks you something",
	"plan":     "A plan waits for your yes",
	"approval": "Changes are ready for your review",
	"message":  "A message to a colleague waits for your yes",
	"problem":  "A pull request has a problem",
	"reply":    "A reply to a reviewer waits for your yes",
	"merge":    "A pull request is ready to merge",
	"pull":     "A pull request waits for you",
	"review":   "Your review is asked",
}

// Items lists what waits for the owner in these facts, as d (derived from
// the same facts) counts it.
func Items(f *model.Facts, d rules.Derived) []Item {
	task := func(key string) string {
		if key == "" {
			return "home"
		}
		return "task:" + key
	}
	questionTask := map[string]string{}
	for _, q := range f.Questions {
		questionTask[q.ID] = q.Task
	}
	messageTask := map[string]string{}
	for _, m := range f.OutgoingMessages {
		messageTask[m.ID] = m.Task
	}
	threadPR := map[string]string{}
	for _, t := range f.ReviewerThreads {
		threadPR[t.ID] = t.PR
	}

	h := d.Home
	items := []Item{}
	seen := map[string]bool{}
	add := func(kind, id, open string) {
		item := Item{ID: kind + ":" + id, Kind: kind, Text: words[kind], Open: open}
		if !seen[item.ID] {
			seen[item.ID] = true
			items = append(items, item)
		}
	}
	for _, id := range h.Questions {
		add("question", id, task(questionTask[id]))
	}
	for _, key := range h.Plans {
		add("plan", key, task(key))
	}
	for _, key := range h.Approvals {
		add("approval", key, task(key))
	}
	for _, id := range h.Messages {
		add("message", id, task(messageTask[id]))
	}
	for _, id := range h.Problems {
		add("problem", id, "changes:"+id)
	}
	for _, id := range h.Replies {
		open := "home"
		if pr := threadPR[id]; pr != "" {
			open = "changes:" + pr
		}
		add("reply", id, open)
	}
	for _, id := range h.Merges {
		add("merge", id, "changes:"+id)
	}
	for _, id := range h.Pulls {
		add("pull", id, "changes:"+id)
	}
	for _, id := range h.Reviews {
		add("review", id, "review:"+id)
	}
	return items
}

// New gives the items of now that were not in before, in their order.
func New(before, now []Item) []Item {
	had := map[string]bool{}
	for _, it := range before {
		had[it.ID] = true
	}
	var fresh []Item
	for _, it := range now {
		if !had[it.ID] {
			fresh = append(fresh, it)
		}
	}
	return fresh
}
