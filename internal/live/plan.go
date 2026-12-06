// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"time"

	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

// planSignIn is the kind kept when a run found the agent signed out.
const planSignIn = "signin"

// planLook is what last kept an agent from working, from its own words.
type planLook struct {
	kind  string
	until time.Time
}

// ran counts what a run cost and keeps what its plan said: the latest
// trouble with money or limits stays until a run works again.
func (l *Live) ran(engine string, res runner.Result, err error) {
	l.spend(engine, res)
	var p *runner.PlanError
	kind, until := "", time.Time{}
	switch {
	case err == nil:
	case errors.As(err, &p):
		kind, until = p.Kind, p.Until
	case errors.Is(err, runner.ErrSignIn):
		kind = planSignIn
	default: // anything else says nothing of the plan
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	l.mu.Lock()
	before, had := l.plans[engine]
	if kind == "" {
		delete(l.plans, engine)
	} else {
		if l.plans == nil {
			l.plans = map[string]planLook{}
		}
		l.plans[engine] = planLook{kind: kind, until: until}
	}
	l.mu.Unlock()
	if had != (kind != "") || before.kind != kind || !before.until.Equal(until) {
		l.changed()
	}
}

// planWords are what each kind says on Settings, and what to do.
var planWords = map[string][2]string{
	runner.PlanLimit:  {"Usage limit", "It works again after the reset, or raise the plan's limit."},
	runner.PlanEnded:  {"Subscription ended", "Renew the plan to keep working."},
	runner.PlanCredit: {"Out of credits", "Add credits to keep working."},
	runner.PlanKey:    {"The API key has no credit", "Add credit to the API account, or sign in with a subscription."},
	planSignIn:        {"Signed out", "Sign in again."},
}

// planPages are where each provider shows its usage and billing.
var planPages = map[string]map[string]string{
	"claude-code": {
		runner.PlanLimit:  "https://claude.ai/settings/usage",
		runner.PlanEnded:  "https://claude.ai/settings/billing",
		runner.PlanCredit: "https://claude.ai/settings/usage",
		runner.PlanKey:    "https://console.anthropic.com/settings/billing",
	},
	"codex": {
		runner.PlanLimit:  "https://chatgpt.com/codex/settings/usage",
		runner.PlanEnded:  "https://chatgpt.com/#pricing",
		runner.PlanCredit: "https://chatgpt.com/codex/settings/usage",
		runner.PlanKey:    "https://platform.openai.com/settings/organization/billing",
	},
}

// enginePlan is what keeps an agent from working, for Settings; nil while
// all is fine, and once a limit has reset.
func (l *Live) enginePlan(engine string) *model.EnginePlan {
	l.mu.Lock()
	p, ok := l.plans[engine]
	l.mu.Unlock()
	if !ok || (!p.until.IsZero() && !p.until.After(l.o.Now())) {
		return nil
	}
	w := planWords[p.kind]
	out := &model.EnginePlan{Kind: p.kind, Say: w[0], Fix: w[1], Link: planPages[engine][p.kind]}
	if !p.until.IsZero() {
		u := p.until.UTC()
		out.Until = &u
	}
	if out.Link != "" {
		out.Label = "Open usage"
		if p.kind != runner.PlanLimit {
			out.Label = "Open billing"
		}
	}
	return out
}
