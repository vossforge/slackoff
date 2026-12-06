// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
)

// Gemini is reached through one of two programs of the same maker: the
// newer one, "agy", and the older one, "gemini". Both answer as a stream of
// JSON lines, each in its own shape. Here Gemini only reads: it answers,
// reviews and explains, and work that changes files stays with the agents
// whose runs can be held to "never push" by more than their word.

// geminiProgram is the name of the older program.
const geminiProgram = "gemini"

// geminiDialect picks the dialect by the program that was found.
func geminiDialect(req Request) dialect {
	if strings.TrimSuffix(filepath.Base(req.Program), ".exe") == geminiProgram {
		return geminiCLI{}
	}
	return antigravity{}
}

// rulesFirst puts the rules before the request for a program that has no
// separate place for them; a continued conversation already has them.
func rulesFirst(req Request) string {
	if req.Session != "" || req.Rules == "" {
		return req.Prompt
	}
	return req.Rules + "\n---\n\nThe owner's request:\n\n" + req.Prompt
}

// --- the newer program ---

// antigravity speaks to "agy" with JSON lines in both directions: the
// request is one line on standard input, so it never shows among the
// arguments.
type antigravity struct{}

func (antigravity) readsOnly() bool { return true }

func (antigravity) args(req Request) []string {
	// plan is the mode that looks and reads and changes nothing
	a := []string{"--input-format", "stream-json", "--output-format", "stream-json", "--mode", "plan"}
	if req.Session != "" {
		a = append(a, "--conversation", req.Session)
	}
	if req.Model != "" {
		a = append(a, "--model", req.Model)
	}
	if req.Effort != "" {
		a = append(a, "--effort", req.Effort)
	}
	for _, dir := range req.Also {
		a = append(a, "--add-dir", dir)
	}
	return a
}

func (antigravity) stdin(req Request) string {
	var line struct {
		Event   string `json:"event"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	line.Event, line.Message.Content = "user", rulesFirst(req)
	out, _ := json.Marshal(line)
	return string(out) + "\n"
}

type antigravityUsage struct {
	Input     int `json:"input_tokens"`
	Output    int `json:"output_tokens"`
	Thinking  int `json:"thinking_tokens"`
	CacheRead int `json:"cache_read_tokens"`
	Total     int `json:"total_tokens"`
}

type antigravityLine struct {
	Event        string `json:"event"`
	Conversation string `json:"conversation_id"`
	Step         *struct {
		State string `json:"state"`
		Type  string `json:"step_type"`
		Tool  string `json:"tool_name"`
	} `json:"step_update"`
	Result *struct {
		Conversation string            `json:"conversation_id"`
		Status       string            `json:"status"`
		Response     string            `json:"response"`
		Error        json.RawMessage   `json:"error"`
		Usage        *antigravityUsage `json:"usage"`
	} `json:"result"`
}

func (antigravity) read(line []byte, r *reading) {
	var l antigravityLine
	if json.Unmarshal(line, &l) != nil {
		return
	}
	switch l.Event {
	case "init":
		r.Session = l.Conversation
	case "step_update":
		if l.Step != nil && l.Step.Type == "tool" && l.Step.State == "DONE" {
			r.addStep(toolStep(l.Step.Tool))
		}
	case "result":
		res := l.Result
		if res == nil {
			return
		}
		if res.Conversation != "" {
			r.Session = res.Conversation
		}
		if strings.TrimSpace(res.Response) != "" {
			r.Answer = res.Response
		}
		if u := res.Usage; u != nil {
			r.Tokens = u.Input - u.CacheRead + u.Output + u.Thinking
			r.addUse(ModelUse{Input: u.Input - u.CacheRead, Output: u.Output + u.Thinking, Cache: u.CacheRead})
			r.Context = u.Total
		}
		if res.Status != "" && res.Status != "SUCCESS" {
			r.failed = said(res.Error)
			if r.failed == "" {
				r.failed = "the agent ended with " + strings.ToLower(res.Status)
			}
		}
	}
}

// said reads an error that is either plain words or an object with a message.
func said(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var obj struct {
		Message string `json:"message"`
	}
	json.Unmarshal(raw, &obj)
	return obj.Message
}

// --- the older program ---

// geminiCLI speaks to "gemini": the request is piped in, which makes the
// run one without a person, and there what would need the person's yes
// (writing a file, running a command) is refused by the program itself.
type geminiCLI struct{}

func (geminiCLI) readsOnly() bool { return true }

// signInCode is how the program ends when nobody is signed in.
func (geminiCLI) signInCode() int { return 41 }

func (geminiCLI) args(req Request) []string {
	a := []string{"--output-format", "stream-json", "--approval-mode", "default"}
	if req.Session != "" {
		a = append(a, "--resume", req.Session)
	}
	if req.Model != "" {
		a = append(a, "--model", req.Model)
	}
	if len(req.Also) > 0 {
		a = append(a, "--include-directories", strings.Join(req.Also, ","))
	}
	return a // it knows no flag for effort
}

func (geminiCLI) stdin(req Request) string { return rulesFirst(req) }

type geminiLine struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	Delta     bool   `json:"delta"`
	ToolName  string `json:"tool_name"`
	Severity  string `json:"severity"`
	Message   string `json:"message"`
	Status    string `json:"status"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error"`
	Stats *struct {
		Total  int `json:"total_tokens"`
		Input  int `json:"input_tokens"`
		Output int `json:"output_tokens"`
		Cached int `json:"cached"`
		Models map[string]struct {
			Input  int `json:"input_tokens"`
			Output int `json:"output_tokens"`
			Cached int `json:"cached"`
		} `json:"models"`
	} `json:"stats"`
}

func (geminiCLI) read(line []byte, r *reading) {
	var l geminiLine
	if json.Unmarshal(line, &l) != nil {
		return
	}
	switch l.Type {
	case "init":
		r.Session = l.SessionID
	case "message":
		if l.Role != "assistant" {
			return
		}
		if l.Delta {
			r.Answer += l.Content // the answer comes in pieces
		} else {
			r.Answer = l.Content
		}
	case "tool_use":
		r.addStep(toolStep(l.ToolName))
	case "error":
		if l.Severity == "error" && r.failed == "" {
			r.failed = l.Message
		}
		r.signIn = r.signIn || signInTrouble(l.Message)
		r.erred(l.Message)
	case "result":
		if l.Stats != nil {
			r.Tokens = l.Stats.Input - l.Stats.Cached + l.Stats.Output
			r.Context = l.Stats.Total
			names := make([]string, 0, len(l.Stats.Models))
			for name := range l.Stats.Models {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				m := l.Stats.Models[name]
				r.addUse(ModelUse{Model: name, Input: m.Input - m.Cached, Output: m.Output, Cache: m.Cached})
			}
		}
		if l.Status == "error" && l.Error != nil && l.Error.Message != "" {
			r.failed = l.Error.Message
		}
	}
}

// toolStep says in a few words what a tool of either program did.
func toolStep(name string) string {
	switch name {
	case "":
		return ""
	case "read_file", "read_many_files", "view_file":
		return "Read a file"
	case "list_directory", "glob", "grep_search", "search_file_content":
		return "Searched the files"
	case "google_web_search", "web_fetch", "read_url":
		return "Looked on the web"
	case "run_shell_command", "run_command":
		return "Ran a command"
	case "write_file", "write_to_file", "replace":
		return "Edited files"
	}
	return "Used " + strings.ReplaceAll(name, "_", " ")
}
