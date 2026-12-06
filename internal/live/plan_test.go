// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"errors"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

func enginePlanOf(f *fixture, engine string) *model.EnginePlan {
	for _, e := range f.Facts().Setup.Engines {
		if e.ID == engine {
			return e.Plan
		}
	}
	return nil
}

// What keeps an agent from working shows next to it on Settings, with what
// to do and where, until a run works again or the limit resets.
func TestAnAgentItsPlanStopsSaysSoUntilItWorks(t *testing.T) {
	f := newLive(t)
	if p := enginePlanOf(f, "claude-code"); p != nil {
		t.Fatalf("all is fine, yet: %+v", p)
	}
	until := f.clock.Add(2 * time.Hour)
	f.ran("claude-code", runner.Result{}, &runner.PlanError{Kind: runner.PlanLimit, Until: until})
	p := enginePlanOf(f, "claude-code")
	if p == nil || p.Kind != runner.PlanLimit || p.Until == nil || !p.Until.Equal(until) || p.Link != "https://claude.ai/settings/usage" || p.Label != "Open usage" || p.Fix == "" {
		t.Fatalf("a limit: %+v", p)
	}
	// Another failure says nothing of the plan, and leaves it as it was.
	f.ran("claude-code", runner.Result{}, errors.New("the tool failed"))
	if enginePlanOf(f, "claude-code") == nil {
		t.Error("another failure cleared it")
	}
	// Once the limit resets, it is gone.
	f.clock = until.Add(time.Minute)
	if p := enginePlanOf(f, "claude-code"); p != nil {
		t.Errorf("after the reset: %+v", p)
	}
	f.ran("claude-code", runner.Result{}, &runner.PlanError{Kind: runner.PlanKey})
	if p := enginePlanOf(f, "claude-code"); p == nil || p.Label != "Open billing" || p.Until != nil {
		t.Errorf("a key with no credit: %+v", p)
	}
	f.ran("claude-code", runner.Result{}, nil)
	if p := enginePlanOf(f, "claude-code"); p != nil {
		t.Errorf("after a run that worked: %+v", p)
	}
	f.ran("claude-code", runner.Result{}, runner.ErrSignIn)
	if p := enginePlanOf(f, "claude-code"); p == nil || p.Kind != planSignIn || p.Link != "" {
		t.Errorf("signed out: %+v", p)
	}
}
