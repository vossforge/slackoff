// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/runner"
)

// The agent does not always answer with the bare object: it may put it in a
// code fence or write a line around it, with braces of its own. Made-up text.
func TestTheAnswerIsFoundInFencesAndProse(t *testing.T) {
	want := `{"connected": true, "items": []}`
	for _, answer := range []string{
		want,
		"```json\n" + want + "\n```",
		"Here is what waits {as asked}:\n\n```\n" + want + "\n```\nNothing else {}.",
		"I looked at the chat. " + want + " That is all.",
		"For example {\"items\": null} would mean nothing; the answer is " + `{"connected": true, "items": [], "team_domain": "acme"}`,
	} {
		got, err := jsonObject(answer)
		if err != nil || !strings.Contains(string(got), `"connected": true`) || !strings.Contains(string(got), `"items": []`) {
			t.Errorf("%q gave %s, %v", answer, got, err)
		}
	}
	for _, answer := range []string{"Sorry, I cannot.", "Half an answer {\"items\": [", ""} {
		if got, err := jsonObject(answer); err == nil {
			t.Errorf("%q gave %s", answer, got)
		}
	}
}

func TestAnErrorObjectSaysWhyInOneLine(t *testing.T) {
	for answer, want := range map[string]string{
		`{"error": "The workspace could not be searched"}`:                "The workspace could not be searched.",
		`{"error": {"message": "rate limited, try later.", "code": 429}}`: "rate limited, try later.",
		`{"error": {}}`:                    "an error without words.",
		`{"error": "x", "items": []}`:      "",
		`{"connected": true, "items": []}`: "",
	} {
		if got := saidError([]byte(answer)); got != want {
			t.Errorf("%s: %q, want %q", answer, got, want)
		}
	}
}

// Nothing waiting is a good answer, whichever way the agent says so; a
// read that does not finish says so in plain words and what happens next.
func TestAnEmptyChatIsReadAndATimeoutSaysSoPlainly(t *testing.T) {
	f, agent, _ := withConnectors(t, "Slack")
	agent.answers = []answer{said("Nothing waits.\n```json\n{\"connected\": true, \"items\": null}\n```")}
	facts := settledFeed(t, f, feedChat)
	if facts.Chat.LookedAt == nil || facts.Chat.Error != "" || facts.Chat.Note != nil || len(facts.Chat.Items) != 0 {
		t.Errorf("an empty chat = %+v", facts.Chat)
	}

	g, agent2, _ := withConnectors(t, "Slack")
	agent2.answers = []answer{says(runner.Result{}, runner.TimedOut(chatTimeout))}
	facts = settledFeed(t, g, feedChat)
	want := "The team chat took longer than 7 minutes to read and was stopped. It is tried again by itself."
	if n := facts.Chat.Note; n == nil || n.Detail != want || !n.Broken {
		t.Errorf("a first read that timed out = %+v", n)
	}
}

// A refresh with a good read to show: a failure that passes keeps that read
// and says nothing; one the owner must act on is told at once.
func TestARefreshThatFailsKeepsTheLastGoodRead(t *testing.T) {
	f, agent, _ := withConnectors(t, "Slack")
	agent.answers = []answer{said(chatAnswer), said(`{"error": "The search failed"}`), says(runner.Result{}, runner.ErrSignIn)}
	if n := len(settledFeed(t, f, feedChat).Chat.Items); n != 2 {
		t.Fatalf("%d messages", n)
	}
	refresh := func(want int) {
		t.Helper()
		f.clock = f.clock.Add(FreshFor) // a look a moment old is not looked again
		if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
			t.Fatal(err)
		}
		until(t, "the owner's look", func() bool { return len(readsOf(agent, "Slack")) == want && !f.feeding(feedChat) })
	}
	refresh(2)
	facts := f.Facts()
	if facts.Chat.Note != nil || len(facts.Chat.Items) != 2 {
		t.Errorf("a passing failure on a refresh = %+v", facts.Chat)
	}
	if p := f.fed(feedChat).Problem; !strings.Contains(p, "said: The search failed.") || !strings.HasSuffix(p, "tried again by itself.") {
		t.Errorf("the reason kept = %q", p)
	}
	refresh(3)
	facts = f.Facts()
	if n := facts.Chat.Note; n == nil || !n.Broken || !strings.Contains(n.Detail, "Sign in") || len(facts.Chat.Items) != 2 {
		t.Errorf("a failure for the owner = %+v, note %+v", facts.Chat, n)
	}
	if errors.Is(errors.New("x"), runner.ErrTimeout) || !errors.Is(runner.TimedOut(time.Minute), runner.ErrTimeout) {
		t.Error("a timeout is not told from other errors")
	}
}
