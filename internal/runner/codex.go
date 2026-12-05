// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"encoding/json"
	"path/filepath"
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
		case "error":
			r.signIn = r.signIn || signInTrouble(l.Item.Message)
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
