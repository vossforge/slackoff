// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

func TestTheCardShowsEachModelAndHowFullThePlanIs(t *testing.T) {
	f, agent := talking(t)
	now := f.clock
	agent.answers = append(agent.answers, says(runner.Result{Answer: "Done.", Session: "s-1", Tokens: 185,
		Models: []runner.ModelUse{{Model: "claude-opus-4-7", Input: 100, Output: 50, Cache: 4000}, {Model: "claude-haiku-4-5-20251001", Input: 30, Output: 5}},
		Limits: []runner.Limit{{Minutes: 300, Used: 61.6, Resets: now.Add(2 * time.Hour)}, {Minutes: 10080, Used: 30, Resets: now.Add(72 * time.Hour)}, {Minutes: 10080, Scope: "Opus", Used: 45, Resets: now.Add(-time.Minute)}},
	}, nil))
	ask(t, f, action.Action{Text: "What is new?"})

	// days before: three days ago counts in the week, eight days ago does not
	day := func(d int) string { return now.AddDate(0, 0, -d).Format("2006-01-02") }
	_ = f.store.AddModelSpent(day(3), "claude-code", "claude-opus-4-7", 1000, 500, 0)
	_ = f.store.AddModelSpent(day(8), "claude-code", "claude-opus-4-7", 9000, 9000, 0)
	_ = f.store.AddSpent(day(3), "claude-code", 1500)
	_ = f.store.AddSpent(day(8), "claude-code", 18000)

	u := f.Facts().Usage
	if u.Today != 185 || u.Week != 185+1500 {
		t.Errorf("today %d, week %d", u.Today, u.Week)
	}
	want := []model.ModelSpent{
		{Engine: "Claude Code", Model: "Opus 4.7", Today: model.Tokens{Input: 100, Output: 50, Cache: 4000}, Week: model.Tokens{Input: 1100, Output: 550, Cache: 4000}},
		{Engine: "Claude Code", Model: "Haiku 4.5", Today: model.Tokens{Input: 30, Output: 5}, Week: model.Tokens{Input: 30, Output: 5}},
	}
	if fmt.Sprint(u.Models) != fmt.Sprint(want) {
		t.Errorf("models %+v\nwant %+v", u.Models, want)
	}
	if len(u.Limits) != 3 {
		t.Fatalf("limits %+v", u.Limits)
	}
	five, week, opus := u.Limits[0], u.Limits[1], u.Limits[2]
	if five.Engine != "Claude Code" || five.Name != "5-hour window" || five.Used != 62 || five.Resets == nil || !five.Resets.Equal(now.Add(2*time.Hour)) {
		t.Errorf("the 5-hour window: %+v", five)
	}
	if week.Name != "Week" || week.Used != 30 {
		t.Errorf("the week: %+v", week)
	}
	if opus.Name != "Week, Opus" || opus.Used != 0 || opus.Resets != nil {
		t.Errorf("a window that started again since: %+v", opus)
	}
	for _, q := range u.Quiet {
		if strings.HasPrefix(q, "Claude Code") {
			t.Errorf("Claude Code said its limits, yet: %q", q)
		}
	}

	// the next answer names only one window: the others are kept
	agent.answers = append(agent.answers, says(runner.Result{Answer: "Done.", Session: "s-1", Tokens: 10,
		Limits: []runner.Limit{{Minutes: 300, Used: 70, Resets: now.Add(2 * time.Hour)}}}, nil))
	ask(t, f, action.Action{Text: "And now?"})
	if u := f.Facts().Usage; len(u.Limits) != 3 || u.Limits[0].Used != 70 || u.Limits[1].Used != 30 {
		t.Errorf("after one window more: %+v", u.Limits)
	}
}

func TestAnAgentWithoutLimitsGetsOneLine(t *testing.T) {
	for _, c := range []struct {
		e    model.EngineInfo
		want string
	}{
		{model.EngineInfo{ID: "claude-code", Name: "Claude Code", Signed: agents.SignedOther}, "Claude Code: pay as you go, no plan limit."},
		{model.EngineInfo{ID: "gemini", Name: "Gemini", KeySaved: true}, "Gemini: pay as you go, no plan limit."},
		{model.EngineInfo{ID: "gemini", Name: "Gemini", Signed: agents.SignedYes}, "Gemini does not report its limits."},
		{model.EngineInfo{ID: "codex", Name: "Codex", Signed: agents.SignedYes}, "Codex has not said how full its plan is yet. It does after its next answer."},
	} {
		if got := quietLine(c.e); got != c.want {
			t.Errorf("%+v: %q, want %q", c.e, got, c.want)
		}
	}
}

func TestModelNamesAreShort(t *testing.T) {
	for in, want := range map[string]string{
		"claude-opus-4-7": "Opus 4.7", "claude-sonnet-4-6[1m]": "Sonnet 4.6", "claude-haiku-4-5-20251001": "Haiku 4.5",
		"claude-opus-5": "Opus 5", "claude-fable-5-2": "Fable 5.2", "gpt-5.5-codex": "gpt-5.5-codex", "gemini-2.5-pro": "gemini-2.5-pro",
	} {
		if got := modelName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// The card names models and windows, never who is signed in.
func TestTheCardKeepsNoAccount(t *testing.T) {
	f, agent := talking(t)
	agent.answers = append(agent.answers, says(runner.Result{Answer: "Done.", Tokens: 5, Models: []runner.ModelUse{{Model: "claude-opus-4-7", Input: 5}},
		Limits: []runner.Limit{{Minutes: 300, Used: 1, Resets: f.clock.Add(time.Hour)}}}, nil))
	ask(t, f, action.Action{Text: "Hi"})
	b, _ := json.Marshal(f.Facts().Usage)
	for _, bad := range []string{"@", "email", "org", "account"} {
		if strings.Contains(strings.ToLower(string(b)), bad) {
			t.Errorf("the card holds %q: %s", bad, b)
		}
	}
}
