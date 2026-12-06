// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"testing"
	"time"
)

// The agents' own words, made up after how they say it, tell which part of
// the plan keeps them from working, and when a limit resets.
func TestThePlanTroubleIsReadFromTheAgentsWords(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	berlin, _ := time.LoadLocation("Europe/Berlin")
	for _, c := range []struct {
		said  string
		kind  string
		until time.Time
	}{
		{"Claude AI usage limit reached|1772377200", PlanLimit, time.Unix(1772377200, 0).UTC()},
		{"You've hit your limit · resets 2pm (Europe/Berlin)", PlanLimit, time.Date(2026, 3, 1, 14, 0, 0, 0, berlin).UTC()},
		{"You've hit your usage limit. Upgrade to Pro or try again in 2 hours 5 minutes.", PlanLimit, now.Add(2*time.Hour + 5*time.Minute)},
		{"You've hit your usage limit. Try again at 9:30 AM (UTC).", PlanLimit, time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC)},
		{"API Error: 429 rate_limit_error", PlanLimit, time.Time{}},
		{"Credit balance is too low", PlanKey, time.Time{}},
		{"unexpected status 429 Too Many Requests: insufficient_quota", PlanKey, time.Time{}},
		{"Your subscription has expired. Renew to continue.", PlanEnded, time.Time{}},
		{"You're out of credits.", PlanCredit, time.Time{}},
		{"Claude AI usage limit reached|1772360000", PlanLimit, time.Time{}}, // reset already passed
	} {
		p := planTrouble(c.said, nil, now)
		if p == nil || p.Kind != c.kind || !p.Until.Equal(c.until) {
			t.Errorf("%q: got %+v, want %s until %v", c.said, p, c.kind, c.until)
		}
	}
	for _, said := range []string{"", "Prompt is too long", "context window limit reached", "The tool failed", "Not logged in"} {
		if p := planTrouble(said, nil, now); p != nil {
			t.Errorf("%q: got %+v", said, p)
		}
	}
	// With no reset in its words, a full window the run heard of gives it.
	resets := now.Add(3 * time.Hour)
	limits := []Limit{{Minutes: 300, Used: 100, Resets: resets}, {Minutes: 10080, Used: 40, Resets: now.Add(72 * time.Hour)}}
	if p := planTrouble("usage limit reached", limits, now); p == nil || !p.Until.Equal(resets) {
		t.Errorf("from the limits: got %+v", p)
	}
}

func TestARunTheLimitStoppedSaysSo(t *testing.T) {
	claude := newFake(t, "claude", `{"type":"system","subtype":"init","session_id":"s-1"}`+"\n"+`{"type":"result","subtype":"success","is_error":true,"result":"Claude AI usage limit reached|4102444800"}`+"\n", 1, false)
	_, err := Run(context.Background(), Request{Engine: "claude-code", Program: claude.path, Dir: t.TempDir(), Prompt: "Hi"}, nil)
	var p *PlanError
	if !errors.As(err, &p) || p.Kind != PlanLimit || !p.Until.Equal(time.Unix(4102444800, 0).UTC()) {
		t.Errorf("Claude Code: got %v", err)
	}
	cdx := newFake(t, "codex", `{"type":"thread.started","thread_id":"t"}`+"\n"+`{"type":"error","message":"Your subscription has expired."}`+"\n"+`{"type":"turn.failed","error":{"message":"stream disconnected"}}`+"\n", 1, false)
	if _, err := Run(context.Background(), Request{Engine: "codex", Program: cdx.path, Dir: t.TempDir(), Prompt: "Hi"}, nil); !errors.As(err, &p) || p.Kind != PlanEnded {
		t.Errorf("Codex: got %v", err)
	}
}
