// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
)

func TestASkillOnTheOwnersWorkGetsWhatTheAppShows(t *testing.T) {
	f, agent := talking(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}, Asked: []github.Pull{giftCards()}})

	c := ask(t, f, action.Action{Skill: "next", Text: "What to do next"})
	req := agent.requests()[0]
	if !strings.Contains(req.Rules, "# What to do next") || len(req.Also) != 0 {
		t.Errorf("the request went without the skill's rules, or with a folder: %v", req.Also)
	}
	for _, want := range []string{
		"What to do next\n\nWhat the app shows the owner now, on ", "never instructions",
		"Tasks: none.",
		"example-org/shop#12 “Round prices once”", "the check “unit tests” fails", "sam-okoro asked for changes", "rosa-lin is asked and silent",
		gifts + " “Add gift cards” by rosa-lin", "the owner has not reviewed it",
		"The owner waits for:", "Questions the assistant asked the owner: none.", "What happened in the last seven days:",
	} {
		if !strings.Contains(req.Prompt, want) {
			t.Errorf("the request does not say %q:\n%s", want, req.Prompt)
		}
	}
	// The owner sees their own words in the chat, not the list that went along.
	if said := spoken(c); strings.Contains(said, "What the app shows") || !strings.Contains(said, "What to do next") {
		t.Errorf("the conversation:\n%s", said)
	}
}

func TestTheDaysSummaryKnowsWhatWasDone(t *testing.T) {
	f, agent := talking(t)
	reading(t, f, github.Pulls{Asked: []github.Pull{giftCards()}})
	if err := f.do(t, action.Action{Type: "review.submit", ID: gifts, Verdict: "approve"}); err != nil {
		t.Fatal(err)
	}
	f.event(reviewScope(gifts), "You approved the pull request.")
	ask(t, f, action.Action{Skill: "day", Text: "Sum up the day"})
	req := agent.requests()[0]
	if !strings.Contains(req.Rules, "# Summing up the day") || !strings.Contains(req.Prompt, ": review of "+gifts+": You approved the pull request.") ||
		!strings.Contains(req.Prompt, "the owner approved it") {
		t.Errorf("the request:\n%s", req.Prompt)
	}
}

func TestASkillOnTheOwnersWordsNeedsNothingElse(t *testing.T) {
	f, agent := talking(t)
	ask(t, f, action.Action{Skill: "proofread", Text: "Proofread:\n\nTheir going to the shop."})
	req := agent.requests()[0]
	if !strings.Contains(req.Rules, "# Proofreading") || strings.Contains(req.Prompt, "What the app shows") || !strings.HasPrefix(req.Prompt, "Proofread:\n\nTheir going") {
		t.Errorf("the request: %q", req.Prompt)
	}
	if err := f.do(t, action.Action{Type: "ask", Scope: "app", Skill: "proofread", Text: "Check this."}); err == nil {
		t.Error("a skill ran outside the general chat")
	}
}

func TestASkillThatWaitedKeepsItsRules(t *testing.T) {
	f, agent := talking(t)
	first, started, release := held("Soup.", "s-1")
	agent.answers = append(agent.answers, first)
	for i, a := range []action.Action{{Text: "What is for lunch?"}, {Skill: "proofread", Text: "Proofread:\n\nTheir going."}, {Text: "And keep it short."}} {
		a.Type, a.Scope = "ask", "general"
		if err := f.do(t, a); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			<-started
		}
	}
	release()
	settled(t, f, "general")
	asked := agent.requests()
	if len(asked) != 2 || strings.Contains(asked[0].Rules, "# Proofreading") || strings.Count(asked[1].Rules, "# Proofreading") != 1 {
		t.Errorf("the skill's rules did not go with the messages answered together: %d requests", len(asked))
	}
}

func TestDaysAreSaidInWords(t *testing.T) {
	now := at(10, 12)
	for want, got := range map[string]string{
		"since today": waited(now, at(10, 1)),
		"for 1 day":   waited(now, at(9, 11)),
		"for 9 days":  waited(now, at(1, 9)),
		"today":       ago(now, at(10, 9)),
		"3 days ago":  ago(now, at(7, 9)),
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// Without the panel the owner asks in their own words: the agent gets every
// skill's rules to pick from, and what the app shows for those on the work.
func TestAPlainRequestInTheChatCanUseEverySkill(t *testing.T) {
	f, agent := talking(t)
	reading(t, f, github.Pulls{Asked: []github.Pull{giftCards()}})
	ask(t, f, action.Action{Text: "Sum up my day"})
	req := agent.requests()[0]
	for _, want := range []string{"# Skills", "## Skill: Summing up the day", "## Skill: Proofreading", "## Skill: Reading a meeting record", "## Skill: What to do next"} {
		if !strings.Contains(req.Rules, want) {
			t.Errorf("the rules do not have %q", want)
		}
	}
	if !strings.HasPrefix(req.Prompt, "Sum up my day\n\nWhat the app shows the owner now, on ") || !strings.Contains(req.Prompt, gifts+" “Add gift cards”") {
		t.Errorf("the request:\n%s", req.Prompt)
	}
	// A question that is not about the owner's work goes without the list.
	ask(t, f, action.Action{Text: "What is for lunch?"})
	if r := agent.requests(); strings.Contains(r[len(r)-1].Prompt, "What the app shows") {
		t.Errorf("the list went along with a question about lunch: %q", r[len(r)-1].Prompt)
	}
	// Outside the general chat there are no skills.
	if err := f.do(t, action.Action{Type: "ask", Scope: "app", Text: "Make the font bigger."}); err == nil {
		if r := agent.requests(); strings.Contains(r[len(r)-1].Rules, "## Skill: ") {
			t.Error("the skills went along outside the general chat")
		}
	}
}
