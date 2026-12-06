// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package playbook

import "testing"

func TestTheRightModelForTheJob(t *testing.T) {
	plan, build, bulk := For("claude-code", Plan), For("claude-code", Build), For("claude-code", Bulk)
	if plan.Model == "" || build.Model == "" || bulk.Model == "" {
		t.Fatalf("a job has no model: %+v %+v %+v", plan, build, bulk)
	}
	if plan.Model == build.Model || build.Model == bulk.Model {
		t.Errorf("thinking, building and bulk work share a model: %q %q %q", plan.Model, build.Model, bulk.Model)
	}
	if plan.Effort != "high" || bulk.Effort != "low" {
		t.Errorf("a plan runs at %q effort, bulk work at %q", plan.Effort, bulk.Effort)
	}
	if q := For("claude-code", Question); q != (Choice{}) {
		t.Errorf("a question got %+v, want the agent's own default", q)
	}
	// Codex keeps its own model and is steered by effort
	if c := For("codex", Plan); c.Model != "" || c.Effort != "high" {
		t.Errorf("a plan on Codex: %+v", c)
	}
	if c := For("no such agent", Plan); c != (Choice{}) {
		t.Errorf("an unknown agent got %+v", c)
	}
}

func TestTheOwnersChoiceWins(t *testing.T) {
	if c := Pick("claude-code", Build, "", ""); c != For("claude-code", Build) {
		t.Errorf("without a choice: %+v", c)
	}
	if c := Pick("claude-code", Build, "opus", ""); c.Model != "opus" {
		t.Errorf("a named model lost: %+v", c)
	}
	if c := Pick("claude-code", Plan, "", "low"); c.Model != For("claude-code", Plan).Model || c.Effort != "low" {
		t.Errorf("a named effort: %+v", c)
	}
}

func TestTheReviewerIsAlwaysTheOtherAgent(t *testing.T) {
	if Reviewer("claude-code") != "codex" || Reviewer("codex") != "claude-code" {
		t.Error("an agent reviews its own work")
	}
	for _, engine := range []string{"claude-code", "codex"} {
		uses := Uses(engine, false)
		if len(uses) != 7 {
			t.Fatalf("%s: %d lines", engine, len(uses))
		}
		for _, u := range uses {
			if u.What == "" || u.Model == "" {
				t.Errorf("%s: an empty line %+v", engine, u)
			}
		}
	}
}
