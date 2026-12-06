// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// A direct message without threads holds one subject after another. An
// earlier exchange about something else is not the one before a message:
// it is left out where the agent says the subject starts, or after a long
// pause when it does not say.
func TestAnEarlierExchangeAboutAnotherSubjectIsNotShownBefore(t *testing.T) {
	p := chatPrompt([]string{"Slack"})
	for _, want := range []string{`"topic_ts"`, `"you_ts"`, "Never give an earlier exchange about another subject", "Messages about different subjects are separate items"} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt does not say %q", want)
		}
	}
	old := `"before": {"you": "Have you tried the review bot?", "you_ts": "` + chatTS(30*time.Hour) + `", "them": "Says it is good",
	  "thread": [{"ts": "` + chatTS(30*time.Hour) + `", "mine": true, "text": "Have you tried the review bot?"}, {"ts": "` + chatTS(29*time.Hour) + `", "who": "Mia Example", "text": "It is good"}]}`
	item := func(ch, ts, topic, before string) string {
		return fmt.Sprintf(`{"kind": "wants_reply", "who": "Mia Example", "channel_id": %q, "ts": %q, "topic_ts": %q, "summary": "Asks the rules for vendor tax setup", %s}`, ch, ts, topic, before)
	}
	for name, it := range map[string]string{
		"the agent marks where the subject starts": item("D0123ABCD", chatTS(time.Hour), chatTS(time.Hour), old),
		"the agent says nothing, a long pause":     item("D0123ABCD", chatTS(time.Hour), "", old),
		"no ts of the owner's words":               item("D0123ABCD", chatTS(time.Hour), "", `"before": {"you": "Have you tried the review bot?"}`),
	} {
		h := heardOf(t, it)
		if len(h.Items) != 1 || h.Items[0].Before != nil {
			t.Errorf("%s: the exchange about another subject is shown: %+v", name, h.Items)
		}
	}

	// the same subject: kept, without the lines from before it started
	h := heardOf(t, item("D0123ABCD", chatTS(time.Hour), chatTS(80*time.Minute), `"before": {"you": "Which vendor is it?", "you_ts": "`+chatTS(70*time.Minute)+`", "them": "The new one",
	  "thread": [{"ts": "`+chatTS(29*time.Hour)+`", "who": "Mia Example", "text": "It is good"}, {"ts": "`+chatTS(80*time.Minute)+`", "who": "Mia Example", "text": "A question on tax setup"},
	  {"ts": "`+chatTS(70*time.Minute)+`", "mine": true, "text": "Which vendor is it?"}]}`))
	b := h.Items[0].Before
	if b == nil || b.You != "Which vendor is it?" || len(b.Thread) != 2 || b.Thread[0].Text != "A question on tax setup" {
		t.Errorf("the exchange about the same subject: %+v", b)
	}
	if h.Topics[h.Items[0].ID] != chatTS(80*time.Minute) {
		t.Errorf("where the subject starts is not kept: %v", h.Topics)
	}

	// in a thread the thread is the subject: a day-old exchange there stays
	h = heardOf(t, `{"kind": "wants_reply", "who": "Mia Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(time.Hour)+`", "thread_ts": "`+chatTS(30*time.Hour)+`", "topic_ts": "`+chatTS(time.Hour)+`", "summary": "Asks again", `+old+`}`)
	if b := h.Items[0].Before; b == nil || len(b.Thread) != 2 || len(h.Topics) != 0 {
		t.Errorf("in a thread: %+v, topics %v", b, h.Topics)
	}
}

// Two open questions in one direct message are two messages, each with its
// own context; several messages about one subject are still one.
func TestTwoSubjectsInOneDirectMessageStayApart(t *testing.T) {
	item := func(ts, topic, summary string) string {
		return fmt.Sprintf(`{"kind": "wants_reply", "who": "Mia Example", "channel_id": "D0123ABCD", "ts": %q, "topic_ts": %q, "summary": %q}`, ts, topic, summary)
	}
	first, second := chatTS(5*time.Hour), chatTS(time.Hour)
	for name, items := range map[string][]string{
		"marked":         {item(first, first, "Asks about the review bot"), item(second, second, "Asks the rules for vendor tax setup")},
		"a long pause":   {item(first, "", "Asks about the review bot"), item(second, "", "Asks the rules for vendor tax setup")},
		"one marked":     {item(first, first, "Asks about the review bot"), item(second, "", "Asks the rules for vendor tax setup")},
		"subject starts": {item(first, "", "Asks about the review bot"), item(second, chatTS(2*time.Hour), "Asks the rules for vendor tax setup")},
	} {
		if h := heardOf(t, items...); len(h.Items) != 2 {
			t.Errorf("%s: two subjects became %d: %+v", name, len(h.Items), h.Items)
		}
	}
	start := chatTS(3 * time.Hour)
	h := heardOf(t, item(chatTS(3*time.Hour), start, "Asks the rules for vendor tax setup"), item(chatTS(2*time.Hour), start, "Asks whether field X is needed"),
		item(second, "", "Asks once more"))
	if len(h.Items) != 1 || h.Items[0].Count != 3 || h.Topics[h.Items[0].ID] != start {
		t.Errorf("one subject in a row is one: %+v, topics %v", h.Items, h.Topics)
	}
}

// Opened, a message outside a thread shows only its subject's messages: from
// where the agent says it starts to where it ends, or, when it does not say,
// up to a long pause on either side.
func TestAnOpenedDirectMessageShowsOnlyItsSubject(t *testing.T) {
	msgs := []struct{ ts, text string }{
		{chatTS(30 * time.Hour), "Have you tried the review bot?"},
		{chatTS(29 * time.Hour), "Yes, it is good"},
		{chatTS(80 * time.Minute), "What are the rules for vendor tax setup?"},
		{chatTS(70 * time.Minute), "Which vendor is it?"},
		{chatTS(time.Hour), "The new one. Is field X needed?"},
		{chatTS(20 * time.Minute), "Lunch later?"},
	}
	answer := func(topic, end string) []byte {
		var list []string
		for i, m := range msgs {
			list = append(list, fmt.Sprintf(`{"ts": %q, "who": "Mia Example", "mine": %v, "text": %q}`, m.ts, i == 0 || i == 3, m.text))
		}
		return []byte(fmt.Sprintf(`{"topic_ts": %q, "topic_end_ts": %q, "messages": [%s]}`, topic, end, strings.Join(list, ",")))
	}
	texts := func(answer []byte, known string) []string {
		got, err := keepContext(answer, "D0123ABCD/"+msgs[4].ts, false, known)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range got.Messages {
			out = append(out, m.Text)
		}
		return out
	}
	subject := strings.Join([]string{msgs[2].text, msgs[3].text, msgs[4].text}, "|")
	if got := strings.Join(texts(answer(msgs[2].ts, msgs[4].ts), ""), "|"); got != subject {
		t.Errorf("marked by the agent: %q", got)
	}
	if got := strings.Join(texts(answer("", msgs[4].ts), msgs[2].ts), "|"); got != subject {
		t.Errorf("where the look at the chat said it starts: %q", got)
	}
	if got := strings.Join(texts(answer("", ""), ""), "|"); got != subject+"|"+msgs[5].text {
		t.Errorf("by the pause alone, the older subject is left out: %q", got)
	}
	if got := strings.Join(texts(answer("not a ts", "9999999999.000000"), ""), "|"); !strings.HasPrefix(got, msgs[2].text) {
		t.Errorf("marks that are no use are not trusted: %q", got)
	}
	// in a thread every message of it stays
	if got, _ := keepContext(answer(msgs[4].ts, msgs[4].ts), "C0123ABCD/"+msgs[4].ts, true, ""); len(got.Messages) != len(msgs) {
		t.Errorf("in a thread: %d", len(got.Messages))
	}
	if p := contextPrompt([]string{"Slack"}, "D0123ABCD", msgs[4].ts, "", msgs[2].ts); !strings.Contains(p, "about the same subject") || !strings.Contains(p, msgs[2].ts) || !strings.Contains(p, `"topic_ts"`) {
		t.Errorf("the prompt: %s", p)
	}
}

func heardOf(t *testing.T, items ...string) heard {
	t.Helper()
	data, err := keepHeardAt(chatNow, []byte(`{"team_domain": "acme", "items": [`+strings.Join(items, ",")+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	var h heard
	if err := json.Unmarshal(data, &h); err != nil {
		t.Fatal(err)
	}
	return h
}
