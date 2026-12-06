// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// codex speaks to "codex exec --json": a line when the thread starts, one
// line per finished item (a message, a command, a file change) and a line
// when the turn ends or fails.
type codex struct{}

func (codex) args(req Request) []string {
	a := []string{"exec"}
	if req.Session != "" {
		a = append(a, "resume")
	}
	a = append(a, "--json", "--skip-git-repo-check")
	if req.Access == Write {
		a = append(a, "-s", "workspace-write")
	} else {
		a = append(a, "-s", "read-only")
	}
	if req.Access != Write {
		// The connector tools that change something, or whose names do not
		// say, are switched off server by server; Codex names no tools
		// before it uses them, so only the ones seen before are known.
		_, changes, unclear := toolsFor(req.Tools)
		send := sendable(req)
		off := map[string][]string{}
		for _, t := range append(changes, unclear...) {
			if slices.Contains(send, t) {
				continue
			}
			server, tool := splitTool(t)
			off[server] = append(off[server], strconv.Quote(tool))
		}
		servers := make([]string, 0, len(off))
		for server := range off {
			servers = append(servers, server)
		}
		sort.Strings(servers)
		for _, server := range servers {
			a = append(a, "-c", "mcp_servers."+server+".disabled_tools=["+strings.Join(off[server], ",")+"]")
		}
	}
	if req.Model != "" {
		a = append(a, "-m", req.Model)
	}
	if req.Effort != "" {
		a = append(a, "-c", `model_reasoning_effort="`+req.Effort+`"`)
	}
	if req.Session != "" {
		a = append(a, req.Session)
	}
	return append(a, "-") // the request comes on standard input
}

// Codex has no separate place for rules, so a new conversation starts with
// them; a continued one already has them.
func (codex) stdin(req Request) string { return rulesFirst(req) }

type codexLine struct {
	Type     string `json:"type"`
	ThreadID string `json:"thread_id"`
	Message  string `json:"message"`
	Error    *struct {
		Message string `json:"message"`
	} `json:"error"`
	Item *struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Message string `json:"message"`
		Command string `json:"command"`
		Server  string `json:"server"`
		Tool    string `json:"tool"`
		Status  string `json:"status"`
		Error   *struct {
			Message string `json:"message"`
		} `json:"error"`
	} `json:"item"`
	Usage *struct {
		Input  int `json:"input_tokens"`
		Cached int `json:"cached_input_tokens"`
		Output int `json:"output_tokens"`
	} `json:"usage"`
	Limits *codexLimits `json:"rate_limits"`
}

// finish names the model and reads the plan's limits from the session
// log Codex keeps, where it runs on this machine.
func (codex) finish(req Request, r *reading) {
	if req.Wrap == nil {
		r.readCodexSession(codexHome(req))
	}
}

func (codex) read(line []byte, r *reading) {
	var l codexLine
	if json.Unmarshal(line, &l) != nil {
		return
	}
	switch l.Type {
	case "thread.started":
		r.Session = l.ThreadID
	case "item.completed":
		if l.Item == nil {
			return
		}
		switch l.Item.Type {
		case "agent_message":
			if strings.TrimSpace(l.Item.Text) != "" {
				r.Answer = l.Item.Text // the last message is the answer
			}
		case "command_execution":
			r.addStep(codexCommand(l.Item.Command))
		case "file_change":
			r.addStep("Edited files")
		case "web_search":
			r.addStep("Looked on the web")
		case "mcp_tool_call":
			if l.Item.Server != "" {
				r.addStep("Used " + strings.ReplaceAll(l.Item.Server, "_", " "))
			}
			if name := "mcp__" + l.Item.Server + "__" + l.Item.Tool; plainTool(name) {
				if !slices.Contains(r.Tools, name) && len(r.Tools) < maxTools {
					r.Tools = append(r.Tools, name)
				}
				if l.Item.Error != nil && codexRefused(l.Item.Error.Message) {
					r.block(name)
				}
			}
		case "error":
			r.signIn = r.signIn || signInTrouble(l.Item.Message)
			r.erred(l.Item.Message)
		}
	case "turn.completed":
		if l.Usage != nil {
			r.Tokens = l.Usage.Input - l.Usage.Cached + l.Usage.Output
			r.Context = l.Usage.Input + l.Usage.Output
			r.addUse(ModelUse{Input: l.Usage.Input - l.Usage.Cached, Output: l.Usage.Output, Cache: l.Usage.Cached})
		}
		r.readCodexLimits(l.Limits, time.Now())
	case "turn.failed":
		if l.Error != nil {
			r.failed = l.Error.Message
		}
	case "error":
		r.signIn = r.signIn || signInTrouble(l.Message)
		r.erred(l.Message)
	}
}

// codexCommand names the program a command ran, without its arguments.
func codexCommand(command string) string {
	fields := strings.Fields(command)
	// Codex wraps commands in a shell: "bash -lc '<the command>'".
	for len(fields) > 1 && (strings.HasSuffix(fields[0], "sh") || strings.HasPrefix(fields[0], "-")) {
		fields = fields[1:]
	}
	if len(fields) == 0 {
		return "Ran a command"
	}
	name := filepath.Base(strings.Trim(fields[0], `'"`))
	if name == "" || strings.ContainsAny(name, "=$`") {
		return "Ran a command"
	}
	return "Ran " + name
}

// codexRefused recognises a connector call Codex did not make because it
// was not allowed to.
func codexRefused(message string) bool {
	t := strings.ToLower(message)
	for _, mark := range []string{"disabled", "not allowed", "rejected", "denied", "approval"} {
		if strings.Contains(t, mark) {
			return true
		}
	}
	return false
}
