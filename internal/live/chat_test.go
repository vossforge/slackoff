// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

// The ts values are moments of 1 March 2026, the fixture's day.
const chatAnswer = `{"connected": true, "team_domain": "acme",
 "items": [
  {"kind": "wants_reply", "who": "Mia Example", "channel_id": "C0123ABCD", "channel_name": "payments", "ts": "1772358000.000100", "thread_ts": "1772350000.000200",
   "summary": "Asks whether the tax rounding fix goes out today", "text": "the whole message, which must not be kept", "link": "https://evil.example/x"},
  {"kind": "answered_me", "who": "Sam Example", "channel_id": "D0456EFGH", "ts": "1772361000.000300", "summary": "Says the staging database is back"},
  {"kind": "wants_work", "who": "Bot", "channel_id": "not-an-id", "ts": "1772361000.000400", "summary": "Bad channel"},
  {"kind": "gossip", "who": "Lee Example", "channel_id": "C0123ABCD", "ts": "1772361000.000500", "summary": "Not a kind"},
  {"kind": "wants_work", "who": "Lee Example", "channel_id": "C0123ABCD", "ts": "1772361000", "summary": "Bad ts"}
 ]}`

func chatItem(f model.Facts, id string) *model.ChatItem {
	for i := range f.Chat.Items {
		if f.Chat.Items[i].ID == id {
			return &f.Chat.Items[i]
		}
	}
	return nil
}

func TestMessagesThatWaitAreReadThroughTheAgentsChat(t *testing.T) {
	f, agent, _ := withConnectors(t, "claude.ai Slack")
	agent.answers = []answer{said(chatAnswer)}
	facts := settledFeed(t, f, feedChat)

	asked := readsOf(agent, "claude.ai Slack")
	if len(asked) != 1 || asked[0].Access != runner.ReadOnly || asked[0].Timeout != chatTimeout || !strings.Contains(asked[0].Prompt, "wants_reply") {
		t.Fatalf("asked %+v", asked)
	}
	if len(facts.Chat.Items) != 2 {
		t.Fatalf("items = %+v", facts.Chat.Items)
	}
	first := facts.Chat.Items[0] // the newest first
	if first.ID != "D0456EFGH/1772361000.000300" || first.Where != "direct message" || first.Kind != "answered_me" || first.Link != "https://acme.slack.com/archives/D0456EFGH/p1772361000000300" {
		t.Errorf("first = %+v", first)
	}
	m := chatItem(facts, "C0123ABCD/1772358000.000100")
	if m == nil || m.Where != "#payments" || m.Who != "Mia Example" || m.Time != time.Unix(1772358000, 0).UTC() ||
		m.Link != "https://acme.slack.com/archives/C0123ABCD/p1772358000000100?thread_ts=1772350000.000200&cid=C0123ABCD" {
		t.Fatalf("message = %+v", m)
	}
	if m.Quote != "" || strings.Contains(string(f.fed(feedChat).Data), "must not be kept") || strings.Contains(string(f.fed(feedChat).Data), "evil") {
		t.Error("the text of a message or a link the model wrote was kept")
	}
	if facts.Chat.LookedAt == nil || facts.Chat.Error != "" || facts.Chat.Looking {
		t.Errorf("chat = %+v", facts.Chat)
	}
	if c := capability(facts, "chat"); c.State != model.CapReady {
		t.Errorf("chat capability = %+v", c)
	}
}

func TestTheChatIsLookedAtEveryFourHoursAndAFailureWaitsForTheOwner(t *testing.T) {
	f, agent, _ := withConnectors(t, "Slack")
	agent.answers = []answer{said(chatAnswer), says(runner.Result{}, errors.New("timed out")), said(chatAnswer)}
	settledFeed(t, f, feedChat)

	f.clock = f.clock.Add(3 * time.Hour)
	settledFeed(t, f, feedChat)
	if n := len(agent.requests()); n != 1 {
		t.Fatalf("looked %d times within four hours", n)
	}
	f.clock = f.clock.Add(time.Hour)
	facts := settledFeed(t, f, feedChat)
	if n := len(agent.requests()); n != 2 {
		t.Fatalf("looked %d times after four hours", n)
	}
	if len(facts.Chat.Items) != 2 || facts.Chat.Error == "" || facts.Chat.Note == nil || !strings.Contains(facts.Chat.Note.Detail, "timed out") {
		t.Errorf("a failed look lost the last one or hid why: %+v", facts.Chat)
	}
	if c := capability(facts, "chat"); c.State != model.CapNeeds || !strings.Contains(c.Detail, "timed out") {
		t.Errorf("chat capability = %+v", c)
	}

	// After a failure the app does not try again by itself, however long it waits.
	f.clock = f.clock.Add(24 * time.Hour)
	settledFeed(t, f, feedChat)
	if n := len(agent.requests()); n != 2 {
		t.Fatalf("a failed look was tried again by itself")
	}
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the owner's look", func() bool { return len(agent.requests()) == 3 && !f.feeding(feedChat) })
	if facts := f.Facts(); facts.Chat.Error != "" || facts.Chat.LookedAt == nil || !facts.Chat.LookedAt.Equal(f.clock) {
		t.Errorf("chat after the owner's look = %+v", facts.Chat)
	}
}

func TestWithoutAChatConnectorTheOwnerIsToldHowToConnectOne(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	facts := settledFeed(t, f, feedChat)
	if len(agent.requests()) != 0 {
		t.Error("the agent was started without a chat connector")
	}
	want := model.Note{Text: "Team chat: not connected", Detail: "No team chat is connected in Claude Code yet.", Link: ClaudeConnectors, Label: "Connect"}
	if n := facts.Chat.Note; n == nil || *n != want || facts.Chat.Error != want.Text || len(facts.Chat.Items) != 0 {
		t.Errorf("chat = %+v, note %+v", facts.Chat, n)
	}
	if c := capability(facts, "chat"); c.State != model.CapOptional || c.Text != want.Text {
		t.Errorf("chat capability = %+v", c)
	}

	g, agent2, _ := withConnectors(t, "slack")
	agent2.answers = []answer{said("Sorry, I have no Slack tools here.")}
	facts = settledFeed(t, g, feedChat)
	if facts.Chat.Note == nil || !strings.Contains(facts.Chat.Note.Detail, "agreed shape") {
		t.Errorf("an answer without JSON = %+v", facts.Chat)
	}
}

func TestAChatLinkNeedsAWorkspaceTheAppCanCheck(t *testing.T) {
	data, err := keepHeard([]byte(`{"team_domain": "evil.example/x?", "items": [{"kind": "wants_reply", "who": "A", "channel_id": "C0123ABCD", "ts": "1772358000.000100", "summary": "Hi there, a question"}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "http") || !strings.Contains(string(data), "C0123ABCD/1772358000.000100") {
		t.Errorf("kept %s", data)
	}
	if _, err := keepHeard([]byte(`{"connected": true}`), nil); err == nil {
		t.Error("an answer without items was taken for an empty chat")
	}
	long := strings.Repeat("word ", 40)
	data, _ = keepHeard([]byte(`{"team_domain": "acme", "items": [{"kind": "wants_work", "who": "A", "channel_id": "C0123ABCD", "ts": "1772358000.000100", "summary": "`+long+`"}]}`), nil)
	if strings.Count(string(data), "word") != chatWords {
		t.Errorf("a long summary was kept: %s", data)
	}
}
