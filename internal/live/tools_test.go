// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/runner"
)

// The bug: a chat that only reads was refused a search in Google Drive.
// The tools a run lists go to the next read-only runs, for the connectors
// the agent really has and that answer.
func TestAChatThatOnlyReadsMaySearchTheOwnersDrive(t *testing.T) {
	f, agent, p := withConnectors(t, "claude.ai Google Drive", "claude.ai Gmail")
	p.states = map[string]string{"claude.ai Gmail": agents.PlugSignIn}
	f.lookPlugs(true)
	f.plugsSettled(t)
	listed := []string{"mcp__claude_ai_Google_Drive__search_files", "mcp__claude_ai_Google_Drive__create_file", "mcp__claude_ai_Gmail__search_threads", "mcp__old_server__get_thing"}
	agent.answers = append(agent.answers,
		says(runner.Result{Answer: "Hello.", Session: "s-1", Tools: listed}, nil),
		func(_ context.Context, req runner.Request, _ func(string)) (runner.Result, error) {
			return runner.Result{Answer: "I found the plan, but could not make a copy.", Session: "s-1", Tools: listed, Blocked: []string{"mcp__claude_ai_Google_Drive__create_file"}}, nil
		})
	ask(t, f, action.Action{Text: "Hello."})
	c := ask(t, f, action.Action{Text: "Find the plan in my Drive and copy it."})
	req := agent.requests()[1]
	if req.Access != runner.ReadOnly || !slices.Equal(req.Tools, []string{"mcp__claude_ai_Google_Drive__search_files", "mcp__claude_ai_Google_Drive__create_file"}) {
		t.Errorf("the second request: access %v, tools %v", req.Access, req.Tools)
	}
	if said := spoken(c); !strings.Contains(said, "could not make a copy.\n\nThis chat only reads, so the app did not let the agent use Google Drive's create_file.") {
		t.Errorf("the conversation:\n%s", said)
	}
}
