// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/host"
)

// A request for changes carries the latest such review and the open
// conversations, every person's words in them, and nothing an automation
// account said.
func TestChangesAskedIsTheLatestReviewAndTheOpenConversations(t *testing.T) {
	at := time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)
	p := host.Pull{
		Reviews: []host.Review{
			{Login: "sam-okoro", State: host.ReviewChanges, At: at.Add(-time.Hour), Text: "older"},
			{Login: "rosa-lin", State: host.ReviewChanges, At: at, Text: " Two things first. ", Link: "https://example.com/r/2"},
			{Login: "lint-helper", Bot: true, State: host.ReviewChanges, At: at.Add(time.Hour)},
			{Login: owner, State: host.ReviewChanges, At: at.Add(2 * time.Hour)},
			{Login: "kim-park", State: host.ReviewApproved, At: at.Add(3 * time.Hour)},
		},
		Threads: []host.Thread{
			{ID: "T1", File: "price.go", Line: 14, Code: "+\tx := 1", Link: "https://example.com/t/1", Said: []host.Comment{
				{Login: "rosa-lin", Text: "Why here?", At: at, Link: "https://example.com/c/1"},
				{Login: "lint-helper", Bot: true, Text: "noise"},
				{Login: owner, Text: "Because.", At: at.Add(time.Minute)}}},
			{ID: "T2", Resolved: true, File: "old.go", Said: []host.Comment{{Login: "rosa-lin", Text: "Done"}}},
			{ID: "T3", File: "bot.go", Said: []host.Comment{{Login: "lint-helper", Bot: true, Text: "only noise"}}},
		},
	}
	a := changesAsked(p, owner)
	if a == nil || a.Person != "rosa-lin" || !a.Time.Equal(at) || a.Summary != "Two things first." || a.Link != "https://example.com/r/2" {
		t.Fatalf("the review: %+v", a)
	}
	if len(a.Threads) != 1 {
		t.Fatalf("only open conversations a person spoke in: %+v", a.Threads)
	}
	th := a.Threads[0]
	if th.File != "price.go" || th.Line != 14 || th.Code != "+\tx := 1" || th.Link != "https://example.com/c/1" || len(th.Comments) != 2 ||
		th.Comments[0].Text != "Why here?" || th.Comments[1].Person != owner {
		t.Errorf("the conversation: %+v", th)
	}

	if changesAsked(host.Pull{Reviews: []host.Review{{Login: "kim-park", State: host.ReviewApproved}}}, owner) != nil {
		t.Error("an approval is no request for changes")
	}
	p.Merged = true
	if changesAsked(p, owner) != nil {
		t.Error("a merged pull request asks nothing")
	}
}
