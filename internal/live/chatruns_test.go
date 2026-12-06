// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
)

// Several messages in a row from one person in the same thread or direct
// message are one: the newest gives its id, link and the place of a reply or
// a reaction, the summary covers them all, and a quiet count says how many.
// In a channel outside a thread, and from another person, they stay apart.
func TestMessagesInARowFromOnePersonAreOne(t *testing.T) {
	item := func(kind, who, ch, ts, thread, summary, more string) string {
		return fmt.Sprintf(`{"kind": %q, "who": %q, "channel_id": %q, "ts": %q, "thread_ts": %q, "summary": %q%s}`, kind, who, ch, ts, thread, summary, more)
	}
	list := []string{
		item("answered_me", "Mia Example", "D0123ABCD", "1772358000.000100", "", "Says the build is green", `, "before": {"you": "Asks about the build", "you_ts": "1772357000.000100", "you_asked": true}, "keys": ["PAY-1"]`),
		item("wants_reply", "Mia Example", "D0123ABCD", "1772358100.000100", "", "Asks for a review", `, "keys": ["PAY-2"]`),
		item("wants_work", "Mia Example", "D0123ABCD", "1772358200.000100", "", "Asks to update the docs", `, "before": {"you": "Not the first's"}`),
		// in a thread of a channel: one run
		item("wants_reply", "Sam Example", "C0123ABCD", "1772358300.000100", "1772350000.000200", "Asks about staging", ""),
		item("wants_reply", "Sam Example", "C0123ABCD", "1772358400.000100", "1772350000.000200", "Asks again", `, "count": 2`),
		// the same thread, another person: apart
		item("wants_reply", "Lee Example", "C0123ABCD", "1772358500.000100", "1772350000.000200", "Asks Lee's own thing", ""),
		// a channel's own messages: apart
		item("wants_reply", "Kai Example", "C0456EFGH", "1772358600.000100", "", "First in the channel", ""),
		item("wants_reply", "Kai Example", "C0456EFGH", "1772358700.000100", "", "Second in the channel", ""),
	}
	data, err := keepHeardAt(chatNow, []byte(`{"team_domain": "acme", "items": [`+strings.Join(list, ",")+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	var h heard
	_ = json.Unmarshal(data, &h)
	if len(h.Items) != 5 {
		t.Fatalf("%d messages: %+v", len(h.Items), h.Items)
	}
	byID := map[string]int{}
	for i, c := range h.Items {
		byID[c.ID] = i
	}
	mia := h.Items[byID["D0123ABCD/1772358200.000100"]]
	if mia.Count != 3 || !slices.Equal(mia.Merged, []string{"D0123ABCD/1772358000.000100", "D0123ABCD/1772358100.000100"}) {
		t.Errorf("the run is not one: count %d, merged %v", mia.Count, mia.Merged)
	}
	if mia.Text != "Says the build is green; Asks for a review; Asks to update the docs" {
		t.Errorf("the summary does not cover them all: %q", mia.Text)
	}
	if mia.Kind != "wants_reply" {
		t.Errorf("a question among them makes it one: %q", mia.Kind)
	}
	if mia.Link != "https://acme.slack.com/archives/D0123ABCD/p1772358200000100" {
		t.Errorf("the link is not the newest's: %q", mia.Link)
	}
	if mia.Before == nil || mia.Before.You != "Asks about the build" {
		t.Errorf("the exchange before is not the one before the first: %+v", mia.Before)
	}
	if !slices.Equal(h.Keys[mia.ID], []string{"PAY-1", "PAY-2"}) || h.Keys["D0123ABCD/1772358000.000100"] != nil {
		t.Errorf("keys = %v", h.Keys)
	}
	sam := h.Items[byID["C0123ABCD/1772358400.000100"]]
	if sam.Count != 3 || h.Threads[sam.ID] != "1772350000.000200" {
		t.Errorf("a run in a thread: count %d (the agent's two and one more), thread %q", sam.Count, h.Threads[sam.ID])
	}
	for _, id := range []string{"C0123ABCD/1772358500.000100", "C0456EFGH/1772358600.000100", "C0456EFGH/1772358700.000100"} {
		if i, ok := byID[id]; !ok || h.Items[i].Count != 0 || h.Items[i].Merged != nil {
			t.Errorf("%s was merged or lost", id)
		}
	}

	// the prompt asks for the same, so a run comes as one item in the first place
	p := chatPrompt([]string{"Slack"})
	for _, want := range []string{`several messages in a row in the same thread or direct message`, `"count"`} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt does not say %q", want)
		}
	}
}

// Putting away messages in a row taken into one puts them all away: a read
// that finds only an older one of them does not bring it back, a newer
// message does, and Undo brings them all back.
func TestAMessageMadeOfSeveralIsPutAwayWhole(t *testing.T) {
	item := func(ts, summary string) string {
		return `{"kind": "wants_reply", "who": "Mia Example", "channel_id": "D0123ABCD", "ts": "` + ts + `", "summary": "` + summary + `"}`
	}
	reply := func(items ...string) string {
		return `{"connected": true, "team_domain": "acme", "items": [` + strings.Join(items, ",") + `]}`
	}
	first, second := item("1772358000.000100", "Asks one thing"), item("1772358100.000100", "Asks another")
	f, agent, _ := withConnectors(t, "claude.ai Slack")
	agent.answers = []answer{said(reply(first, second))}
	facts := settledFeed(t, f, feedChat)
	const merged = "D0123ABCD/1772358100.000100"
	if m := chatItem(facts, merged); m == nil || m.Count != 2 || len(facts.Chat.Items) != 1 {
		t.Fatalf("items = %+v", facts.Chat.Items)
	}
	if err := f.do(t, action.Action{Type: "chat.hide", ID: merged}); err != nil {
		t.Fatal(err)
	}
	facts = readAgain(t, f, agent, reply(first))
	if m := chatItem(facts, "D0123ABCD/1772358000.000100"); m == nil || m.HiddenAt == nil {
		t.Errorf("an older one of them came back: %+v", m)
	}
	f.clock = f.clock.Add(time.Minute)
	newer := item(fmt.Sprintf("%d.000100", f.clock.Unix()), "Writes again")
	facts = readAgain(t, f, agent, reply(first, second, newer))
	if len(facts.Chat.Items) != 1 || facts.Chat.Items[0].Count != 3 {
		t.Fatalf("items = %+v", facts.Chat.Items)
	}
	if c := facts.Chat.Items[0]; c.HiddenAt != nil && !c.HiddenAt.Before(c.Time) {
		t.Errorf("a newer message did not bring it back: hidden %v, time %v", c.HiddenAt, c.Time)
	}
	if err := f.do(t, action.Action{Type: "chat.unhide", ID: facts.Chat.Items[0].ID}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"D0123ABCD/1772358000.000100", merged} {
		if m, ok := f.chatMarks()[id]; ok && m.Hidden != nil {
			t.Errorf("%s stayed put away after Undo", id)
		}
	}
}

// Direct messages are read one conversation at a time, not only found by a
// search for mentions; a short one, or a greeting with a question, is not
// left out; past the cap direct messages are kept first, and the app says
// quietly how many more wait.
func TestDirectMessagesAreReadAndKeptFirst(t *testing.T) {
	p := chatPrompt([]string{"Slack"})
	for _, want := range []string{"direct message conversations (ids D…)", "group direct messages (ids G…, also called mpim)", "read each of them one by one",
		"Never leave out a direct message for being short", `a greeting with a question in it ("hi, got a minute?")`,
		`keep direct messages first`, `"more"`} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt does not say %q", want)
		}
	}
	if strings.Contains(p, "messages of only emoji, greetings,") {
		t.Error("the prompt still leaves out every greeting")
	}

	var list []string
	for i := range MaxChatItems + 2 { // older channel threads, which would win by waiting longest
		list = append(list, fmt.Sprintf(`{"kind": "wants_reply", "who": "Person %d", "channel_id": "C0123ABCD", "ts": %q, "thread_ts": "1772300000.000100", "summary": "In a channel %d"}`, i, chatTS(time.Duration(10+i)*time.Hour), i))
	}
	list = append(list,
		fmt.Sprintf(`{"kind": "wants_reply", "who": "Mia Example", "channel_id": "D0123ABCD", "ts": %q, "summary": "Hi, got a minute?"}`, chatTS(time.Hour)),
		fmt.Sprintf(`{"kind": "wants_reply", "who": "Sam Example", "channel_id": "G0123ABCD", "ts": %q, "summary": "Asks the group"}`, chatTS(2*time.Hour)))
	data, err := keepHeardAt(chatNow, []byte(`{"team_domain": "acme", "more": 3, "items": [`+strings.Join(list, ",")+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	var h heard
	_ = json.Unmarshal(data, &h)
	if len(h.Items) != MaxChatItems {
		t.Fatalf("%d kept", len(h.Items))
	}
	var direct int
	for _, c := range h.Items {
		if directChat(c.ID) {
			direct++
		}
	}
	if direct != 2 {
		t.Errorf("%d direct messages kept past the cap, want 2", direct)
	}
	if h.More != 4+3 {
		t.Errorf("more = %d, want the four left out here and the agent's three", h.More)
	}

	f, agent, _ := withConnectors(t, "claude.ai Slack")
	agent.answers = []answer{said(`{"connected": true, "team_domain": "acme", "more": 5, "items": [` + list[len(list)-1] + `]}`)}
	if facts := settledFeed(t, f, feedChat); facts.Chat.More != 5 {
		t.Errorf("the chat says %d more", facts.Chat.More)
	}
}
