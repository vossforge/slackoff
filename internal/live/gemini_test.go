// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/runner"
)

func TestGeminiAnswersWhenPickedAndIsNeverGivenWork(t *testing.T) {
	f, agent, _ := working(t)
	refused(t, f.do(t, action.Action{Type: "ask", Scope: "general", Text: "Hi", Model: "gemini"}), "Gemini was not found")

	// Installed a moment ago: it is found without a restart, through the program that is there.
	f.found = append(f.found, agents.Found{ID: "gemini", Name: "Gemini", Command: "agy", Installed: true, ReadsOnly: true})
	ask(t, f, action.Action{Text: "Draw the order flow.", Model: "gemini", Effort: "high"})
	asked := agent.requests()
	if req := asked[len(asked)-1]; req.Engine != "gemini" || req.Program != "/programs/agy" || req.Access != runner.ReadOnly || req.Model != "" || req.Effort != "high" || req.Session != "" {
		t.Errorf("how Gemini was asked: %+v", req)
	}
	if info := f.Facts().Setup.Engines; len(info) != 3 || info[2].ID != "gemini" || !info[2].Installed || !info[2].ReadsOnly {
		t.Errorf("what the page is told about the agents: %+v", info)
	}

	// It is not the agent the app's work runs on, not the author of a task, and not the one that changes the app.
	n := len(agent.requests())
	refused(t, f.do(t, action.Action{Type: "setup.engine", ID: "gemini"}), "only answers and reviews")
	refused(t, f.do(t, action.Action{Type: "task.start", Task: taskKey, Model: "gemini"}), "only answers and reviews")
	f.o.SourceDir = t.TempDir()
	refused(t, f.do(t, action.Action{Type: "ask", Scope: "app", Text: "Make the buttons round.", Model: "gemini"}), "only answers and reviews")
	if got := f.Facts().Setup.Engine; got != "claude-code" || len(agent.requests()) != n {
		t.Errorf("the app's agent is %s, and %d more requests went out", got, len(agent.requests())-n)
	}
}
