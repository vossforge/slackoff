// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"encoding/json"
	"slices"
	"strings"
)

// claudeCode speaks to Claude Code's print mode, which answers as a stream
// of JSON lines: a start line with the session, one line per message of the
// agent (text and the tools it uses), and a result line at the end.
type claudeCode struct{}

// refused is never allowed, whatever the run: these are the ways work
// leaves the machine. A container without credentials is the real wall;
// this is the sign on it.
var refused = []string{"Bash(gh pr create:*)", "Bash(gh pr merge:*)", "Bash(gh pr comment:*)", "Bash(gh pr review:*)", "Bash(gh pr close:*)", "Bash(glab mr close:*)", "Bash(gh release:*)", "Bash(gh api:*)"}

// pushRefused is what a run may not push. One that names no branch of its
// own pushes nothing; one that does may push that branch, and still never
// to the default branch, with force, or by deleting. The copy's pre-push
// hook refuses the same (repo.Guard): these rules keep the agent from
// trying, and from turning the hook off.
func pushRefused(req Request) []string {
	if req.Access != Write || req.Push == "" {
		return []string{"Bash(git push:*)"}
	}
	out := []string{
		"Bash(git push)", // where it goes depends on the branch checked out: name it
		"Bash(git push --no-verify:*)", "Bash(git push * --no-verify*)", "Bash(git push -n:*)",
		"Bash(git push -f:*)", "Bash(git push * -f*)", "Bash(git push --force:*)", "Bash(git push * --force*)",
		"Bash(git push --force-with-lease:*)", "Bash(git push --force-if-includes:*)", "Bash(git push * +*)",
		"Bash(git push -d:*)", "Bash(git push * -d *)", "Bash(git push --delete:*)", "Bash(git push * --delete*)", "Bash(git push * :*/*)", // a deletion by refspec; one that ends in ":*" would read as "begins with"
		"Bash(git push --mirror:*)", "Bash(git push * --mirror*)", "Bash(git push --all:*)", "Bash(git push * --all*)",
		"Bash(git push --tags:*)", "Bash(git push * --tags*)", "Bash(git push --prune:*)", "Bash(git push * --prune*)",
		"Bash(git -c core.hooksPath*)", "Bash(git config core.hooksPath*)", "Bash(git config --local core.hooksPath*)",
		"Bash(git config slackoff.*)", "Bash(git config --unset slackoff.*)",
	}
	seen := map[string]bool{}
	for _, b := range []string{req.Protected, "main", "master"} {
		if b == "" || seen[b] {
			continue
		}
		seen[b] = true
		out = append(out, "Bash(git push origin "+b+")", "Bash(git push origin "+b+" *)", "Bash(git push -u origin "+b+")", "Bash(git push -u origin "+b+" *)",
			"Bash(git push * "+b+")", "Bash(git push *:"+b+")", "Bash(git push *:"+b+" *)", "Bash(git push *:refs/heads/"+b+"*)")
	}
	return out
}

func (claudeCode) args(req Request) []string {
	refused := append(slices.Clone(refused), pushRefused(req)...)
	a := []string{"-p", "--output-format", "stream-json", "--verbose"}
	if req.Session != "" {
		a = append(a, "--resume", req.Session)
	}
	if req.Model != "" {
		a = append(a, "--model", req.Model)
	}
	if req.Effort != "" {
		a = append(a, "--effort", req.Effort)
	}
	if req.Rules != "" {
		a = append(a, "--append-system-prompt", req.Rules)
	}
	if req.Access == Write {
		// Edits are accepted, commands run; nobody is there to be asked, so
		// anything else is refused by the agent itself.
		// ToolSearch keeps the connectors' tools out of the request until
		// one is wanted, as in a read-only run.
		a = append(a, "--permission-mode", "acceptEdits", "--allowedTools", "Bash Read Edit Write Grep Glob ToolSearch")
	} else {
		allowed := []string{"Read", "Grep", "Glob", "ToolSearch"}
		// The connector tools whose names say they only read; the ones that
		// change something are refused by name, the unclear ones by not
		// being allowed.
		// A connector whose tools are not known yet gets none of them: the
		// run lists them at its start, and Run asks again with the ones that
		// only read when the agent was refused one of them.
		reads, changes, _ := toolsFor(req.Tools)
		send := sendable(req)
		allowed = append(append(allowed, reads...), send...)
		for _, t := range changes {
			if !slices.Contains(send, t) {
				refused = append(refused, t)
			}
		}
		// ToolSearch must be among the tools: without it Claude Code puts the
		// whole description of every connector tool into each request
		// (some 150k tokens with a few connectors), and with it only their
		// names, loading a tool's description when the agent wants the tool.
		tools := "Read,Grep,Glob,ToolSearch"
		if len(req.Commands) > 0 { // these commands, and no other
			commands, no := commandRules(req.Commands)
			allowed, refused = append(allowed, commands...), append(refused, no...)
			tools = "Read,Grep,Glob,ToolSearch,Bash"
		}
		a = append(a, "--permission-mode", "dontAsk", "--tools", tools, "--allowedTools", strings.Join(allowed, " "))
	}
	if len(req.Also) > 0 {
		a = append(append(a, "--add-dir"), req.Also...)
	}
	// Codex needs no such flag: its sandbox limits writing, and reading is open.
	return append(a, "--disallowedTools", strings.Join(refused, " "))
}

func (claudeCode) stdin(req Request) string { return req.Prompt }

type claudeLine struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	SessionID string `json:"session_id"`
	IsError   bool   `json:"is_error"`
	Result    string `json:"result"`
	Usage     *claudeUsage
	Models    map[string]claudeModelUse `json:"modelUsage"`
	RateLimit *claudeRateLimit          `json:"rate_limit_info"`
	Tools     []string                  `json:"tools"`       // in the first line: every tool the agent has
	Servers   []Server                  `json:"mcp_servers"` // in the first line: each connector and its state
	Message   *struct {
		Content []struct {
			Type      string          `json:"type"`
			Text      string          `json:"text"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ID        string          `json:"id"`
			ToolUseID string          `json:"tool_use_id"`
			IsError   bool            `json:"is_error"`
			Content   json.RawMessage `json:"content"`
		} `json:"content"`
		Usage *claudeUsage `json:"usage"`
	} `json:"message"`
}

type claudeUsage struct {
	Input      int `json:"input_tokens"`
	Output     int `json:"output_tokens"`
	CacheNew   int `json:"cache_creation_input_tokens"`
	CacheReads int `json:"cache_read_input_tokens"`
}

func (claudeCode) read(line []byte, r *reading) {
	var l claudeLine
	if json.Unmarshal(line, &l) != nil {
		return
	}
	if l.SessionID != "" {
		r.Session = l.SessionID
	}
	switch l.Type {
	case "assistant":
		if l.Message == nil {
			return
		}
		if u := l.Message.Usage; u != nil { // the latest request shows how full the conversation is
			r.Context = u.Input + u.CacheNew + u.CacheReads + u.Output
		}
		for _, c := range l.Message.Content {
			switch c.Type {
			case "text":
				if strings.TrimSpace(c.Text) != "" {
					r.Answer = c.Text // kept in case no result line follows
				}
			case "tool_use":
				r.addStep(claudeStep(c.Name, c.Input))
				if c.ID != "" && c.Name != "" && len(r.uses) < maxTools {
					if r.uses == nil {
						r.uses = map[string]string{}
					}
					r.uses[c.ID] = c.Name
				}
			}
		}
	case "system":
		if l.Subtype == "init" {
			r.Tools = r.Tools[:0]
			for _, t := range l.Tools {
				if strings.HasPrefix(t, "mcp__") && len(r.Tools) < maxTools {
					r.Tools = append(r.Tools, t)
				}
			}
			r.Servers, r.Listed = r.Servers[:0], true
			for _, sv := range l.Servers {
				if sv.Name != "" && len(r.Servers) < maxTools {
					r.Servers = append(r.Servers, sv)
				}
			}
		}
	case "user": // what the tools answered: a tool the app refused says so
		if l.Message == nil {
			return
		}
		for _, c := range l.Message.Content {
			if name := r.uses[c.ToolUseID]; c.Type == "tool_result" && c.IsError && name != "" && refusedByPermission(c.Content) {
				r.block(name)
			}
		}
	case "rate_limit_event":
		r.readClaudeLimits(l.RateLimit)
	case "result":
		if l.Usage != nil {
			r.Tokens = l.Usage.Input + l.Usage.Output + l.Usage.CacheNew
		}
		r.readClaudeModels(l.Models)
		if l.IsError || (l.Subtype != "" && l.Subtype != "success") {
			r.failed = l.Result
			if r.failed == "" {
				r.failed = "the agent stopped: " + strings.ReplaceAll(l.Subtype, "_", " ")
			}
			return
		}
		if strings.TrimSpace(l.Result) != "" {
			r.Answer = l.Result
		}
	}
}

// claudeStep says in a few words what a tool call does. It uses the
// description the agent gave, never the command line itself: a command can
// carry things that must not be shown.
func claudeStep(name string, input json.RawMessage) string {
	var in struct {
		Description string `json:"description"`
		FilePath    string `json:"file_path"`
		Path        string `json:"notebook_path"`
	}
	_ = json.Unmarshal(input, &in)
	switch name {
	case "Bash":
		if in.Description != "" {
			return in.Description
		}
		return "Ran a command"
	case "Read":
		return "Read " + base(in.FilePath)
	case "Edit", "Write", "MultiEdit":
		return "Edited " + base(in.FilePath)
	case "NotebookEdit":
		return "Edited " + base(in.Path)
	case "Grep", "Glob":
		return "Searched the files"
	case "WebSearch", "WebFetch":
		return "Looked on the web"
	case "Task", "Agent":
		if in.Description != "" {
			return in.Description
		}
		return "Started a helper"
	case "TodoWrite", "TaskCreate", "TaskUpdate", "TaskList", "TaskGet", "ExitPlanMode", "ToolSearch":
		return "" // bookkeeping, not a step
	}
	if rest, ok := strings.CutPrefix(name, "mcp__"); ok { // a connection of the agent: say which one
		server, _, _ := strings.Cut(rest, "__")
		return "Used " + strings.ReplaceAll(strings.TrimPrefix(server, "claude_ai_"), "_", " ")
	}
	return "Used " + name
}

// maxTools is how many connector tools of the agent are kept.
const maxTools = 500

// refusedByPermission recognises the answer Claude Code gives the agent
// when a tool is not allowed: "Claude requested permissions to use …, but
// you haven't granted it yet."
// A tool left out of --tools is not there at all: "No such tool available".
func refusedByPermission(content json.RawMessage) bool {
	t := strings.ToLower(string(content))
	return strings.Contains(t, "requested permissions") || strings.Contains(t, "haven't granted") || strings.Contains(t, "permission to use") && strings.Contains(t, "denied") ||
		strings.Contains(t, "no such tool available")
}
