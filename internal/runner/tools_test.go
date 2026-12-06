// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"os"
	"path/filepath"
	"slices"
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

	// A connector named for a feed whose tools are not known yet gets none of them.
	f = newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Who waits?", Connectors: []string{"claude.ai Slack", "claude.ai Google Drive"}, Tools: driveTools}, nil); err != nil {
		t.Fatal(err)
	}
	if allowed := between(f.read(t, ".args"), "--allowedTools\n", "\n"); strings.Contains(allowed, "mcp__claude_ai_Slack") || strings.Contains(allowed+" ", "mcp__claude_ai_Google_Drive ") || !strings.Contains(allowed, "mcp__claude_ai_Google_Drive__fetch") {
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
	// Claude Code leaves the tool refused by name out of its list; the agent
	// still has it, so it is put back.
	if len(res.Tools) != 4 || res.Tools[0] != "mcp__claude_ai_Google_Drive__search_files" || res.Tools[3] != "mcp__claude_ai_Google_Drive__copyFile" {
		t.Errorf("tools %v", res.Tools)
	}
	if len(res.Blocked) != 1 || res.Blocked[0] != "mcp__claude_ai_Google_Drive__permissions" {
		t.Errorf("blocked %v", res.Blocked)
	}
	if want := "Not allowed in this read-only chat: Google Drive's permissions."; BlockedLine(res.Blocked) != want {
		t.Errorf("line %q", BlockedLine(res.Blocked))
	}
	// The refused call is one short step; nothing is said before the agent tries.
	if want := []string{"Used Google Drive", "Not allowed: Google Drive's permissions", "Used Google Drive"}; !slices.Equal(steps, want) {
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

func TestASendRunMayUseOnlyTheOneToolItNames(t *testing.T) {
	slack := []string{"mcp__claude_ai_Slack__slack_read_channel", "mcp__claude_ai_Slack__slack_send_message", "mcp__claude_ai_Slack__slack_delete_message"}
	f := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Send it", Connectors: []string{"claude.ai Slack"},
		Tools: slack, Send: []string{"mcp__claude_ai_Slack__slack_send_message", "mcp__other__send_mail"}}, nil); err != nil {
		t.Fatal(err)
	}
	args := f.read(t, ".args")
	if !strings.Contains(args, "--allowedTools\nRead Grep Glob ToolSearch mcp__claude_ai_Slack__slack_read_channel mcp__claude_ai_Slack__slack_send_message\n") {
		t.Errorf("the named tool was not allowed:\n%s", args)
	}
	if refused := between(args, "--disallowedTools\n", "\n"); strings.Contains(refused, "slack_send_message") || !strings.Contains(refused, "slack_delete_message") || strings.Contains(args, "send_mail") {
		t.Errorf("refused %q", refused)
	}
	c := newFake(t, "codex", codexAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "codex", Program: c.path, Dir: t.TempDir(), Prompt: "Send it", Tools: []string{"mcp__slack__send_message", "mcp__slack__delete_message"},
		Send: []string{"mcp__slack__send_message"}}, nil); err != nil {
		t.Fatal(err)
	}
	if args := c.read(t, ".args"); !strings.Contains(args, "\nmcp_servers.slack.disabled_tools=[\"delete_message\"]\n") {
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

// twice is a fake agent that answers its first run with one output and
// every later run with another, and keeps the arguments of each.
func twice(t *testing.T, first, then string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "claude")
	script := "#!/bin/sh\nn=1; [ -f \"$0.args1\" ] && n=2\nprintf '%s\\n' \"$@\" > \"$0.args$n\"\ncat > \"$0.in$n\"\ncat \"$0.out$n\"\n"
	for name, body := range map[string]string{path: script, path + ".out1": first, path + ".out2": then} {
		if err := os.WriteFile(name, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, _ := os.ReadFile(path)
	return string(b)
}

// The first chat of a new connector: the app knew none of its tools, the
// agent tried one that only reads and was refused.
const claudeUnknownTool = `{"type":"system","subtype":"init","session_id":"s-7","tools":["Read","mcp__claude_ai_Microsoft_365__read_resource","mcp__claude_ai_Microsoft_365__sharepoint_search","mcp__claude_ai_Microsoft_365__send_mail"],"mcp_servers":[{"name":"claude.ai Microsoft 365","status":"connected"}]}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"mcp__claude_ai_Microsoft_365__read_resource","input":{"uri":"file:///budget.xlsx"}}]}}
{"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_1","type":"tool_result","content":"Claude requested permissions to use mcp__claude_ai_Microsoft_365__read_resource, but you haven't granted it yet.","is_error":true}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_2","name":"WebFetch","input":{"url":"https://example.com/budget.xlsx"}}]}}
{"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_2","type":"tool_result","content":"<tool_use_error>Error: No such tool available: WebFetch</tool_use_error>","is_error":true}]}}
{"type":"result","subtype":"success","is_error":false,"result":"I may not open the spreadsheet.","session_id":"s-7","usage":{"input_tokens":10,"output_tokens":5}}
`

const claudeReadsNow = `{"type":"system","subtype":"init","session_id":"s-7","tools":["Read","mcp__claude_ai_Microsoft_365__read_resource","mcp__claude_ai_Microsoft_365__sharepoint_search","mcp__claude_ai_Microsoft_365__send_mail"],"mcp_servers":[{"name":"claude.ai Microsoft 365","status":"connected"}]}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_3","name":"mcp__claude_ai_Microsoft_365__read_resource","input":{"uri":"file:///budget.xlsx"}}]}}
{"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_3","type":"tool_result","content":[{"type":"text","text":"rent,1200"}]}]}}
{"type":"result","subtype":"success","is_error":false,"result":"Row 2 lacks a total.","session_id":"s-7","usage":{"input_tokens":20,"output_tokens":7}}
`

func TestARefusedReadIsAskedAgain(t *testing.T) {
	path := twice(t, claudeUnknownTool, claudeReadsNow)
	var steps []string
	res, err := Run(context.Background(), Request{Engine: "claude-code", Program: path, Dir: t.TempDir(), Prompt: "Why is the budget wrong?"}, func(s string) { steps = append(steps, s) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Answer != "Row 2 lacks a total." || res.Tokens != 42 {
		t.Errorf("answer %q, tokens %d", res.Answer, res.Tokens)
	}
	second := readFile(t, path+".args2")
	allowed := between(second, "--allowedTools\n", "\n")
	if !strings.Contains(second, "--resume\ns-7\n") || allowed != "Read Grep Glob ToolSearch mcp__claude_ai_Microsoft_365__read_resource mcp__claude_ai_Microsoft_365__sharepoint_search" {
		t.Errorf("asked again with:\n%s", second)
	}
	if strings.Contains(allowed, "send_mail") || !strings.Contains(between(second, "--disallowedTools\n", "\n"), "send_mail") || strings.Contains(second, "WebFetch") {
		t.Errorf("more than reading was allowed:\n%s", second)
	}
	if in := readFile(t, path+".in2"); !strings.Contains(in, "mcp__claude_ai_Microsoft_365__read_resource") || strings.Contains(in, "WebFetch") || strings.Contains(in, "Answer the owner in") {
		t.Errorf("asked: %q", in)
	}

	// The re-ask is the app's own words: it says which language the owner writes in.
	path = twice(t, claudeUnknownTool, claudeReadsNow)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: path, Dir: t.TempDir(), Prompt: "Почему бюджет не сходится?", Language: "Russian"}, nil); err != nil {
		t.Fatal(err)
	}
	if in := readFile(t, path+".in2"); !strings.HasSuffix(strings.TrimSpace(in), "Answer the owner in Russian.)") {
		t.Errorf("the re-ask in Russian: %q", in)
	}
	// The web stays closed and is named; the tool allowed since is not.
	if !slices.Equal(res.Blocked, []string{"WebFetch"}) || BlockedLine(res.Blocked) != "Not allowed in this read-only chat: WebFetch." {
		t.Errorf("blocked %v", res.Blocked)
	}
	for _, want := range []string{"Not allowed: Microsoft 365's read_resource", "Not allowed: WebFetch", "Asked again with Microsoft 365's read_resource allowed"} {
		if !slices.Contains(steps, want) {
			t.Errorf("no step %q in %q", want, steps)
		}
	}

	// A tool that changes something, or one of a connector the run was not
	// for, is not asked for again.
	for _, req := range []Request{
		{Tools: []string{"mcp__claude_ai_Microsoft_365__read_resource"}},
		{Connectors: []string{"claude.ai Slack"}},
		{Access: Write},
	} {
		path := twice(t, claudeUnknownTool, claudeReadsNow)
		req.Engine, req.Program, req.Dir, req.Prompt = "claude-code", path, t.TempDir(), "Why?"
		if res, err := Run(context.Background(), req, nil); err != nil || res.Answer != "I may not open the spreadsheet." {
			t.Errorf("%+v: asked again: %q %v", req, res.Answer, err)
		}
	}
}

func TestSpreadsheetToolsOfTheConnectorsThatOnlyRead(t *testing.T) {
	for _, name := range []string{
		"mcp__claude_ai_Google_Drive__google_drive_search", "mcp__claude_ai_Google_Drive__google_drive_fetch", "mcp__claude_ai_Google_Drive__read_file_content",
		"mcp__claude_ai_Google_Drive__get_file_metadata", "mcp__claude_ai_Google_Drive__list_recent_files", "mcp__claude_ai_Google_Drive__download_file_content",
		"mcp__claude_ai_Microsoft_365__read_resource", "mcp__claude_ai_Microsoft_365__sharepoint_search", "mcp__claude_ai_Microsoft_365__sharepoint_folder_search",
		"mcp__sheets__getSpreadsheetValues", "mcp__sheets__extract_table", "mcp__excel__analyze_workbook",
	} {
		if got := ToolKind(name); got != ToolReads {
			t.Errorf("%s: %q, want reads", name, got)
		}
	}
	for _, name := range []string{"mcp__sheets__open_sheet", "mcp__sheets__update_values", "mcp__excel__extract_and_upload", "mcp__claude_ai_Google_Drive__copy_file"} {
		if got := ToolKind(name); got == ToolReads {
			t.Errorf("%s may be used in a read", name)
		}
	}
}

// Every run keeps ToolSearch, and the agent may use it: without it Claude
// Code sends the whole description of every connector tool with each
// request, some 150k tokens with a few connectors, and the chat soon has to
// be made shorter.
func TestEveryRunCanLookUpTools(t *testing.T) {
	for _, req := range []Request{
		{},
		{Commands: []string{"gcloud logging read"}},
		{Tools: []string{"mcp__claude_ai_Slack__slack_read_channel", "mcp__claude_ai_Slack__slack_send_message"}},
		{Access: Write},
	} {
		a := claudeCode{}.args(req)
		if i := slices.Index(a, "--tools"); i >= 0 && !slices.Contains(strings.Split(a[i+1], ","), "ToolSearch") {
			t.Errorf("%+v: ToolSearch is not among the tools: %q", req, a[i+1])
		}
		i := slices.Index(a, "--allowedTools")
		if i < 0 || !slices.Contains(strings.Fields(a[i+1]), "ToolSearch") {
			t.Errorf("%+v: ToolSearch is not allowed: %q", req, a)
		}
		if strings.Contains(a[len(a)-1], "ToolSearch") {
			t.Errorf("%+v: ToolSearch is refused", req)
		}
	}
}
