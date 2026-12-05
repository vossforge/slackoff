// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"strings"
	"testing"
)

// The connector tools a Claude Code run lists at its start, the way 2.1
// writes its first line.
var driveTools = []string{
	"mcp__claude_ai_Google_Drive__search_files", "mcp__claude_ai_Google_Drive__fetch", "mcp__claude_ai_Google_Drive__create_file",
	"mcp__claude_ai_Google_Drive__copyFile", "mcp__claude_ai_Google_Drive__permissions",
	"mcp__claude_ai_Linear__list_issues", "mcp__claude_ai_Linear__save_issue",
}

func TestToolNamesSayWhetherTheyOnlyRead(t *testing.T) {
	for name, want := range map[string]string{
		"mcp__claude_ai_Google_Drive__search_files": ToolReads,
		"mcp__claude_ai_Google_Drive__fetch":        ToolReads,
		"mcp__claude_ai_Slack__slack_read_channel":  ToolReads,
		"mcp__github__getPullRequest":               ToolReads,
		"mcp__claude_ai_Google_Drive__create_file":  ToolChanges,
		"mcp__claude_ai_Gmail__send_message":        ToolChanges,
		"mcp__claude_ai_Linear__save_issue":         ToolChanges,
		"mcp__jira__searchAndDelete":                ToolChanges,
		"mcp__claude_ai_Google_Drive__copyFile":     ToolChanges,
		"mcp__claude_ai_Google_Drive__permissions":  ToolUnclear,
		"Read": ToolUnclear,
	} {
		if got := ToolKind(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestAReadUsesTheConnectorToolsThatOnlyRead(t *testing.T) {
	f := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Find the plan in my Drive", Tools: driveTools}, nil); err != nil {
		t.Fatal(err)
	}
	args := f.read(t, ".args")
	allowed := between(args, "--allowedTools\n", "\n")
	refused := between(args, "--disallowedTools\n", "\n")
	for _, tool := range []string{"mcp__claude_ai_Google_Drive__search_files", "mcp__claude_ai_Google_Drive__fetch", "mcp__claude_ai_Linear__list_issues"} {
		if !strings.Contains(" "+allowed+" ", " "+tool+" ") {
			t.Errorf("%s is not allowed: %q", tool, allowed)
		}
	}
	for _, tool := range []string{"mcp__claude_ai_Google_Drive__create_file", "mcp__claude_ai_Google_Drive__copyFile", "mcp__claude_ai_Linear__save_issue"} {
		if strings.Contains(allowed, tool) || !strings.Contains(refused, tool) {
			t.Errorf("%s is allowed or not refused: %q / %q", tool, allowed, refused)
		}
	}
	if strings.Contains(allowed, "permissions") || strings.Contains(allowed, "mcp__claude_ai_Google_Drive ") || !strings.Contains(refused, "Bash(git push:*)") {
		t.Errorf("an unclear tool, the whole connector, or no push refusal: %q / %q", allowed, refused)
	}

	// A connector named for a feed whose tools are not known yet stays whole, as before.
	f = newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Who waits?", Connectors: []string{"claude.ai Slack", "claude.ai Google Drive"}, Tools: driveTools}, nil); err != nil {
		t.Fatal(err)
	}
	if allowed := between(f.read(t, ".args"), "--allowedTools\n", "\n"); !strings.Contains(allowed, "mcp__claude_ai_Slack") || strings.Contains(allowed+" ", "mcp__claude_ai_Google_Drive ") {
		t.Errorf("allowed: %q", allowed)
	}

	// A run that writes is not changed.
	f = newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Fix it", Access: Write, Tools: driveTools}, nil); err != nil {
		t.Fatal(err)
	}
	if args := f.read(t, ".args"); strings.Contains(args, "mcp__") {
		t.Errorf("a run that writes got connector tools:\n%s", args)
	}
}

// Recorded the way Claude Code 2.1 answers when a tool is not allowed in
// dontAsk mode.
const claudeRefused = `{"type":"system","subtype":"init","session_id":"s-4","tools":["Read","Grep","Glob","mcp__claude_ai_Google_Drive__search_files","mcp__claude_ai_Google_Drive__create_file","mcp__claude_ai_Google_Drive__permissions"],"mcp_servers":[{"name":"claude.ai Google Drive","status":"connected"}]}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"mcp__claude_ai_Google_Drive__permissions","input":{"fileId":"x"}}]}}
{"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_1","type":"tool_result","content":"Claude requested permissions to use mcp__claude_ai_Google_Drive__permissions, but you haven't granted it yet.","is_error":true}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_2","name":"mcp__claude_ai_Google_Drive__search_files","input":{"query":"plan"}}]}}
{"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_2","type":"tool_result","content":[{"type":"text","text":"No file matched."}]}]}}
{"type":"result","subtype":"success","is_error":false,"result":"I found no plan.","session_id":"s-4","usage":{"input_tokens":10,"output_tokens":5}}
`

func TestARunListsTheConnectorToolsAndWhatWasRefused(t *testing.T) {
	f := newFake(t, "claude", claudeRefused, 0, false)
	var steps []string
	res, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Find the plan", Tools: driveTools}, func(s string) { steps = append(steps, s) })
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != 3 || res.Tools[0] != "mcp__claude_ai_Google_Drive__search_files" {
		t.Errorf("tools %v", res.Tools)
	}
	if len(res.Blocked) != 1 || res.Blocked[0] != "mcp__claude_ai_Google_Drive__permissions" {
		t.Errorf("blocked %v", res.Blocked)
	}
	if want := "This chat only reads, so the app did not let the agent use Google Drive's permissions."; BlockedLine(res.Blocked) != want {
		t.Errorf("line %q", BlockedLine(res.Blocked))
	}
	if len(steps) == 0 || steps[0] != "Not allowed here, as their names do not say they only read: Google Drive's permissions" {
		t.Errorf("steps %q", steps)
	}
}

func TestACodexReadSwitchesOffTheConnectorToolsThatChange(t *testing.T) {
	f := newFake(t, "codex", codexAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "codex", Program: f.path, Dir: t.TempDir(), Prompt: "Find it", Tools: []string{"mcp__drive__search", "mcp__drive__create_file", "mcp__drive__permissions"}}, nil); err != nil {
		t.Fatal(err)
	}
	if args := f.read(t, ".args"); !strings.Contains(args, "\nmcp_servers.drive.disabled_tools=[\"create_file\",\"permissions\"]\n") || strings.Contains(args, `"search"`) {
		t.Errorf("args:\n%s", args)
	}
}

func between(s, from, to string) string {
	_, rest, ok := strings.Cut(s, from)
	if !ok {
		return ""
	}
	out, _, _ := strings.Cut(rest, to)
	return out
}
