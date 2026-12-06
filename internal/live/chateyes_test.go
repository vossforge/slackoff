// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
)

// 👀 on a message says "I am on it", not "answered": the message stays, marked.
// Any other reaction of the owner's answers it. Made-up people and channels.
func TestALookingReactionKeepsTheMessageAndAnotherAnswersIt(t *testing.T) {
	if !strings.Contains(chatPrompt([]string{"claude.ai Slack"}), `"owner_reactions"`) {
		t.Error("the prompt does not ask which emoji the owner put")
	}
	item := func(ts, more string) string {
		return `{"kind": "wants_reply", "who": "Person ` + ts[6:10] + `", "channel_id": "C0123ABCD", "ts": "` + ts + `", "thread_ts": "1772350000.000200", "summary": "Asks about the fix"` + more + `}`
	}
	reply := `{"connected": true, "team_domain": "acme", "items": [` +
		item("1772358000.000100", `, "owner_reactions": ["eyes"]`) + `,` +
		item("1772358100.000100", `, "owner_reactions": [":hourglass_flowing_sand:"]`) + `,` +
		item("1772358200.000100", `, "owner_reactions": ["white_check_mark"]`) + `,` +
		item("1772358300.000100", `, "owner_reactions": ["eyes", "+1"]`) + `,` + // looked, then answered
		item("1772358400.000100", `, "owner_reactions": []`) + `,` +
		item("1772358500.000100", `, "owner_reacted": true`) + `,` + // the older shape: some reaction
		item("1772358600.000100", `, "owner_reactions": ["eyes::skin-tone-3"], "owner_reacted": true`) + `]}`
	f, agent, _ := withConnectors(t, "claude.ai Slack")
	agent.answers = []answer{said(reply)}
	facts := settledFeed(t, f, feedChat)
	looking := map[string]bool{}
	for _, c := range facts.Chat.Items {
		looking[strings.TrimPrefix(c.ID, "C0123ABCD/")] = c.Looking
	}
	want := map[string]bool{"1772358000.000100": true, "1772358100.000100": true, "1772358400.000100": false, "1772358600.000100": true}
	if len(looking) != len(want) {
		t.Fatalf("shown %v, want %v", looking, want)
	}
	for ts, l := range want {
		if got, ok := looking[ts]; !ok || got != l {
			t.Errorf("%s: shown %v, looking %v; want looking %v", ts, ok, got, l)
		}
	}
}

func TestTheAppsOwnEyesKeepTheMessageAndAnotherEmojiAnswers(t *testing.T) {
	f, agent := readChatOnce(t, slackTools)
	agent.answers = append(agent.answers, said(`{"done": true}`))
	if err := f.do(t, action.Action{Type: "chat.react", ID: samsMessage, Text: "👀"}); err != nil {
		t.Fatal(err)
	}
	if m := chatItem(f.Facts(), samsMessage); m == nil || !m.Looking || m.Reaction != "👀" {
		t.Fatalf("after 👀: %+v", m)
	}
	agent.answers = append(agent.answers, said(`{"done": true}`), said(`{"done": true}`))
	if err := f.do(t, action.Action{Type: "chat.react", ID: samsMessage, Text: "✅"}); err != nil {
		t.Fatal(err)
	}
	if m := chatItem(f.Facts(), samsMessage); m == nil || m.Looking || m.Reaction != "✅" {
		t.Errorf("after ✅: %+v", m)
	}
	asked := agent.requests()
	if r := asked[len(asked)-2]; !strings.Contains(r.Prompt, "eyes") || !slices.Equal(r.Send, []string{unreactTool}) {
		t.Errorf("👀 was not taken off first: %+v", r)
	}
}
