// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

func TestTrackerKeysAreFoundOnlyWhereTheyAre(t *testing.T) {
	if got := keysOf([]string{" pay-12 ", "PAY-12", "not a key", "PAY-12; DROP", "X-1", "ENG-7"}, "Asks to fix ENG-7 and OPS-301 today"); !slices.Equal(got, []string{"PAY-12", "ENG-7", "OPS-301"}) {
		t.Errorf("keys = %v", got)
	}
	known := map[string]bool{"PAY-12": true}
	for head, want := range map[string]string{"pay-12-rounding": "PAY-12", "feature/PAY-12": "PAY-12", "fix-2024": "", "pay-120": ""} {
		if got := prKey(model.PullRequest{Head: head}, known); got != want {
			t.Errorf("%s: key %q, want %q", head, got, want)
		}
	}
	if got := prKey(model.PullRequest{Head: "rounding", Title: "PAY-12: round the tax"}, known); got != "PAY-12" {
		t.Errorf("from the title: %q", got)
	}
}

// The ask in the chat, the issue in the tracker and the pull request that
// does it name the same key: the ask for work leaves Home, a question
// about it leads to the task and the pull request, and the pull request
// stays on Home with its task's key.
func TestTheChatAskTheIssueAndThePullRequestAreOneItem(t *testing.T) {
	data, err := keepHeard(chatNow)([]byte(`{"team_domain": "acme", "items": [
	  {"kind": "wants_work", "who": "Mia Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(3*time.Hour)+`", "summary": "Asks to round the tax on invoices", "keys": ["pay-12"]},
	  {"kind": "wants_reply", "who": "Sam Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(2*time.Hour)+`", "summary": "Asks when PAY-12 ships"},
	  {"kind": "wants_work", "who": "Sam Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(time.Hour)+`", "summary": "Asks to add a refund button"}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	var h heard
	_ = json.Unmarshal(data, &h)
	f := &model.Facts{
		Tasks: []model.Task{{Key: "PAY-12", Title: "Round the tax"}},
		PullRequests: []model.PullRequest{
			{ID: "pr-1", Title: "Round the tax", Head: "pay-12-rounding"},
			{ID: "pr-2", Title: "Bump the linter", Head: "fix-2024"},
		},
		Chat: model.Chat{Items: h.Items},
	}
	linkByKey(f, h.Keys)
	if f.PullRequests[0].Key != "PAY-12" || f.PullRequests[0].Task != "" || f.PullRequests[1].Key != "" {
		t.Errorf("pull requests = %+v", f.PullRequests)
	}
	byText := map[string]model.ChatItem{}
	for _, c := range f.Chat.Items {
		byText[c.Text] = c
	}
	if c := byText["Asks to round the tax on invoices"]; c.Task != "PAY-12" || c.PR != "pr-1" {
		t.Errorf("the ask for work = %+v", c)
	}
	if c := byText["Asks when PAY-12 ships"]; c.Task != "PAY-12" || c.PR != "pr-1" {
		t.Errorf("the question = %+v", c)
	}
	if c := byText["Asks to add a refund button"]; c.Task != "" || c.PR != "" {
		t.Errorf("a message without a key was linked: %+v", c)
	}

	home := rules.Derive(f, chatNow).Home
	if len(home.Work) != 1 || len(home.Chat) != 1 {
		t.Errorf("work = %v, chat = %v: the ask a task covers is still on Home", home.Work, home.Chat)
	}
}
