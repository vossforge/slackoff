// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
   "summary": "Asks whether the tax rounding fix goes out today", "text": "the whole message, which must not be kept", "link": "https://evil.example/x", "before": {"you": "Says the fix is in review", "them": "Asks for the date"}},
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
	first := facts.Chat.Items[1] // a question first, then an answer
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

func TestTheChatIsLookedAtEveryFourHoursAndAFailedLookIsTriedAgain(t *testing.T) {
	f, agent, _ := withConnectors(t, "Slack")
	timeout := says(runner.Result{}, errors.New("timed out"))
	agent.answers = []answer{said(chatAnswer), timeout, timeout, timeout, said(chatAnswer), timeout}
	settledFeed(t, f, feedChat)

	f.clock = f.clock.Add(3 * time.Hour)
	settledFeed(t, f, feedChat)
	if n := len(agent.requests()); n != 1 {
		t.Fatalf("looked %d times within four hours", n)
	}
	looks := func(want int, after time.Duration) model.Facts {
		t.Helper()
		f.clock = f.clock.Add(after)
		facts := settledFeed(t, f, feedChat)
		if n := len(agent.requests()); n != want {
			t.Fatalf("looked %d times, want %d", n, want)
		}
		return facts
	}
	// One failed look is not the owner's business: the last look stays,
	// and the app tries again by itself, waiting longer each time.
	facts := looks(2, time.Hour)
	if len(facts.Chat.Items) != 2 || facts.Chat.Error != "" || facts.Chat.Note != nil {
		t.Errorf("one failed look was shown: %+v", facts.Chat)
	}
	if c := capability(facts, "chat"); c.State != model.CapReady {
		t.Errorf("chat capability after one failure = %+v", c)
	}
	looks(2, RetryFirst-time.Minute)
	looks(3, time.Minute)
	looks(3, 2*RetryFirst-time.Minute)
	facts = looks(4, time.Minute)

	// The third failure in a row is told, with why.
	if len(facts.Chat.Items) != 2 || facts.Chat.Error == "" || facts.Chat.Note == nil || !strings.Contains(facts.Chat.Note.Detail, "timed out") {
		t.Errorf("three failed looks lost the last one or hid why: %+v", facts.Chat)
	}
	if c := capability(facts, "chat"); c.State != model.CapNeeds || !strings.Contains(c.Detail, "timed out") {
		t.Errorf("chat capability = %+v", c)
	}
	facts = looks(5, 4*RetryFirst)
	if facts.Chat.Error != "" || facts.Chat.LookedAt == nil || !facts.Chat.LookedAt.Equal(f.clock) {
		t.Errorf("chat after a good look = %+v", facts.Chat)
	}

	// A look the owner asked for that fails once, with a good read to show,
	// keeps showing that read and says nothing: a refresh is no reason to
	// warn of what passes by itself.
	f.clock = f.clock.Add(FreshFor) // a look a moment old is not looked again
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the owner's look", func() bool { return len(agent.requests()) == 6 && !f.feeding(feedChat) })
	if facts := f.Facts(); facts.Chat.Note != nil || facts.Chat.Error != "" || len(facts.Chat.Items) != 2 {
		t.Errorf("chat after the owner's failed look = %+v", facts.Chat)
	}
}

// A failure that waits for the owner is told at once and not tried again by
// itself; one that passes is tried again later each time, at most as late
// as the next look.
func TestAFailedReadIsTriedAgainLaterEachTime(t *testing.T) {
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		s     fed
		after time.Duration
		due   bool
		warns bool
	}{
		{fed{Tried: &at, Failed: true, Fails: 1}, RetryFirst - time.Second, false, false},
		{fed{Tried: &at, Failed: true, Fails: 1}, RetryFirst, true, false},
		{fed{Tried: &at, Failed: true, Fails: 2}, RetryFirst, false, false},
		{fed{Tried: &at, Failed: true, Fails: 2}, 2 * RetryFirst, true, false},
		{fed{Tried: &at, Failed: true, Fails: 3}, 4 * RetryFirst, true, true},
		{fed{Tried: &at, Failed: true, Fails: 20}, ChatEvery, true, true},
		{fed{Tried: &at, Failed: true, Fails: 1, Act: true}, 48 * time.Hour, false, true},
		{fed{Tried: &at, Failed: true, Fails: 1, Tell: true}, RetryFirst, true, true},
		{fed{Tried: &at}, 48 * time.Hour, false, false},
	}
	for i, c := range cases {
		if got := retryDue(c.s, at.Add(c.after), ChatEvery); got != c.due {
			t.Errorf("%d: due = %v after %v", i, got, c.after)
		}
		if got := c.s.warns(); got != c.warns {
			t.Errorf("%d: warns = %v", i, got)
		}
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
	data, err := keepHeard(chatNow)([]byte(`{"team_domain": "evil.example/x?", "items": [{"kind": "wants_reply", "who": "A", "channel_id": "C0123ABCD", "ts": "1772358000.000100", "summary": "Hi there, a question"}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "http") || !strings.Contains(string(data), "C0123ABCD/1772358000.000100") {
		t.Errorf("kept %s", data)
	}
	for _, empty := range []string{`{"connected": true}`, `{"connected": true, "items": null}`, `{"items": null}`, `{"items": []}`} {
		if data, err := keepHeard(chatNow)([]byte(empty), nil); err != nil || strings.Contains(string(data), "kind") {
			t.Errorf("%s, where nothing waits, = %s, %v", empty, data, err)
		}
	}
	if _, err := keepHeard(chatNow)([]byte(`{"team_domain": "acme"}`), nil); err == nil {
		t.Error("an answer that says nothing of the chat was taken for an empty chat")
	}
	long := strings.Repeat("word ", 40)
	data, _ = keepHeard(chatNow)([]byte(`{"team_domain": "acme", "items": [{"kind": "wants_work", "who": "A", "channel_id": "C0123ABCD", "ts": "1772358000.000100", "summary": "`+long+`"}]}`), nil)
	if strings.Count(string(data), "word") != chatWords {
		t.Errorf("a long summary was kept: %s", data)
	}
}

var chatNow = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

// chatTS is a Slack ts some time before chatNow.
func chatTS(before time.Duration) string {
	return fmt.Sprintf("%d.000100", chatNow.Add(-before).Unix())
}

// The age of a message is checked in code, not only asked of the agent:
// an ask waits five days, an answer two; a kept message expires the same
// way. When more wait than are kept, the longest-waiting ask stays.
func TestOldMessagesAreDroppedAndTheLongestWaitingStay(t *testing.T) {
	item := func(kind string, before time.Duration, n int) string {
		return fmt.Sprintf(`{"kind": %q, "who": "Mia Example", "channel_id": "C0123ABCD", "ts": %q, "summary": "Message %d"}`, kind, chatTS(before), n)
	}
	day := 24 * time.Hour
	list := []string{
		item("answered_me", time.Hour, 1),
		item("answered_me", 3*day, 2), // too old for an answer
		item("wants_reply", 4*day, 3),
		item("wants_reply", 6*day, 4), // too old for an ask
		item("wants_work", 2*day, 5),
		item("wants_reply", 2*time.Hour, 6),
	}
	data, err := keepHeard(chatNow)([]byte(`{"team_domain": "acme", "items": [`+strings.Join(list, ",")+`]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	var h heard
	_ = json.Unmarshal(data, &h)
	var got []string
	for _, c := range h.Items {
		got = append(got, c.Text)
	}
	if want := []string{"Message 3", "Message 6", "Message 5", "Message 1"}; !slices.Equal(got, want) {
		t.Errorf("kept %v, want %v", got, want)
	}

	// More than are kept: the newest are left for the next look.
	list = list[:0]
	for i := range MaxChatItems + 5 {
		list = append(list, item("wants_reply", time.Duration(i+1)*time.Hour, i))
	}
	data, _ = keepHeard(chatNow)([]byte(`{"team_domain": "acme", "items": [`+strings.Join(list, ",")+`]}`), nil)
	_ = json.Unmarshal(data, &h)
	if len(h.Items) != MaxChatItems || h.Items[0].Text != fmt.Sprintf("Message %d", MaxChatItems+4) || h.Items[MaxChatItems-1].Text != "Message 5" {
		t.Errorf("kept %d, first %q, last %q", len(h.Items), h.Items[0].Text, h.Items[len(h.Items)-1].Text)
	}

	// What was kept expires by its age too.
	f, agent, _ := withConnectors(t, "Slack")
	agent.answers = []answer{said(chatAnswer)}
	if n := len(settledFeed(t, f, feedChat).Chat.Items); n != 2 {
		t.Fatalf("%d messages", n)
	}
	f.clock = f.clock.Add(2*day - 30*time.Minute) // the answer from 10:30 is two days old
	agent.answers = []answer{says(runner.Result{}, errors.New("timed out"))}
	facts := settledFeed(t, f, feedChat)
	if len(facts.Chat.Items) != 1 || facts.Chat.Items[0].Kind != "wants_reply" {
		t.Errorf("after two days = %+v", facts.Chat.Items)
	}
}

// A message comes with what the owner last wrote to the person just before,
// and what they answered then, read in the same look at the chat; the reply
// the assistant drafts goes on from there. No exchange, no context.
func TestAMessageKeepsTheExchangeJustBeforeIt(t *testing.T) {
	if p := chatPrompt([]string{"slack"}); !strings.Contains(p, `"before"`) || !strings.Contains(p, "do not look for more") {
		t.Errorf("the prompt does not ask for the exchange before: %s", p)
	}
	long := strings.Repeat("word ", 40)
	thread := `{"ts": "` + chatTS(100*time.Minute) + `", "mine": true, "text": "Old one"}`
	for k := range maxBefore + 2 {
		thread += `, {"ts": "` + chatTS(time.Duration(90-k)*time.Minute) + `", "who": "Mia Example", "text": "` + long + `"}`
	}
	data, err := keepHeard(chatNow)([]byte(`{"team_domain": "acme", "items": [
	  {"kind": "wants_reply", "who": "Mia Example", "channel_id": "D0123ABCD", "ts": "`+chatTS(time.Hour)+`", "summary": "Asks for a look",
	   "before": {"you": "Is it ready?", "you_ts": "`+chatTS(100*time.Minute)+`", "you_asked": true, "them": "Almost, tests run.", "thread": [`+thread+`]}},
	  {"kind": "wants_reply", "who": "Sam Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(2*time.Hour)+`", "summary": "Asks something", "before": {"you": "  ", "them": "x"}},
	  {"kind": "wants_reply", "who": "Kim Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(3*time.Hour)+`", "summary": "Asks something else", "before": null}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	var h heard
	_ = json.Unmarshal(data, &h)
	by := map[string]model.ChatItem{}
	for _, c := range h.Items {
		by[c.Who] = c
	}
	b := by["Mia Example"].Before
	if b == nil || b.You != "Is it ready?" || !b.Asked || b.Them != "Almost, tests run." {
		t.Fatalf("before = %+v", b)
	}
	if len(b.Thread) != maxBefore || b.Thread[0].Mine || b.Thread[0].Who != "Mia Example" || len(strings.Fields(b.Thread[0].Text)) > chatWords+1 {
		t.Errorf("the thread keeps the last %d lines, each short: %+v", maxBefore, b.Thread)
	}
	if by["Sam Example"].Before != nil || by["Kim Example"].Before != nil {
		t.Errorf("no words of the owner's, no context: %+v %+v", by["Sam Example"].Before, by["Kim Example"].Before)
	}
}
