// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Connectors are the outside services an agent was connected to by the
// owner, inside the agent itself (MCP servers): a team chat, a tracker. The
// app never connects them and never reads their sign-ins; it only asks the
// agent which ones exist, by name, so a read can be limited to them.

// ConnectorsTimeout is how long listing an agent's connectors may take; the
// agent checks each of them while listing.
const ConnectorsTimeout = 60 * time.Second

// maxConnectors is how many names are kept from one listing.
const maxConnectors = 40

// The states of a connector, as the agent's own list says them.
const (
	PlugReady  = "connected" // it answers, and its tools can be used
	PlugSignIn = "sign-in"   // it is there, but waits for a sign-in to it
	PlugFailed = "failed"    // it is there, but did not answer
	PlugOff    = "off"       // it is there, but waits for an approval or is blocked
	PlugKnown  = ""          // the list gives no state (Codex)
)

// Connector is one connector by its name, and its state.
type Connector struct {
	Name  string `json:"name"`
	State string `json:"state,omitempty"`
}

// Usable says whether reads may go through the connector.
func (c Connector) Usable() bool { return c.State == PlugReady || c.State == PlugKnown }

// FromClaudeAI says whether the connector is one of the owner's claude.ai
// account, which Claude Code lists as "claude.ai Name".
func (c Connector) FromClaudeAI() bool { return strings.HasPrefix(c.Name, "claude.ai ") }

// ListConnectors asks an installed agent for its connectors. Only the names
// and the states are kept: the rest of each line can hold an address or a
// command with a secret in it.
func (d Detector) ListConnectors(ctx context.Context, engine, path string) ([]Connector, error) {
	run := d.Run
	if run == nil {
		run = runCommand
	}
	ctx, cancel := context.WithTimeout(ctx, ConnectorsTimeout)
	defer cancel()
	out, err := run(ctx, path, "mcp", "list")
	if err != nil {
		return nil, err
	}
	return ConnectorList(engine, out), nil
}

// ConnectorNames reads the names out of what "mcp list" printed.
func ConnectorNames(engine, out string) []string {
	names := []string{}
	for _, c := range ConnectorList(engine, out) {
		names = append(names, c.Name)
	}
	return names
}

// ConnectorList reads the names and states out of what "mcp list" printed.
// Claude Code prints "name: where - status" per line; Codex prints a table
// whose first column is the name, under a heading line.
func ConnectorList(engine, out string) []Connector {
	list := []Connector{}
	seen := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var c Connector
		switch engine {
		case "claude-code":
			// "Checking MCP server health…" and "No MCP servers configured…" have no " - " status part.
			at := strings.LastIndex(line, " - ")
			if at < 0 {
				continue
			}
			before, _, ok := strings.Cut(line, ": ")
			if !ok {
				continue
			}
			c = Connector{Name: before, State: plugState(line[at+3:])}
		case "codex":
			fields := strings.Fields(line)
			if len(fields) < 2 || strings.EqualFold(fields[0], "name") || strings.HasPrefix(fields[0], "-") || strings.HasSuffix(line, ".") {
				continue // the heading, a ruler, or a sentence such as "No MCP servers configured yet."
			}
			c = Connector{Name: fields[0]}
		default:
			return list
		}
		c.Name = strings.TrimSpace(c.Name)
		if !plainName(c.Name) {
			continue
		}
		if i, ok := seen[c.Name]; ok { // listed twice: the better state wins
			if c.Usable() && !list[i].Usable() {
				list[i].State = c.State
			}
			continue
		}
		if len(list) >= maxConnectors {
			continue
		}
		seen[c.Name] = len(list)
		list = append(list, c)
	}
	return list
}

// plugState reads the state Claude Code printed after a connector, such as
// "✔ Connected", "! Needs authentication" or "✘ Failed to connect".
func plugState(status string) string {
	low := strings.ToLower(status)
	switch {
	case strings.Contains(low, "needs auth"), strings.Contains(low, "authenticat"):
		return PlugSignIn
	case strings.Contains(low, "fail"):
		return PlugFailed
	case strings.Contains(low, "pending"), strings.Contains(low, "blocked"), strings.Contains(low, "disabled"):
		return PlugOff
	case strings.Contains(low, "connected"):
		return PlugReady
	}
	return PlugFailed
}

// The ways an agent can be signed in, as far as its connectors care.
const (
	SignedClaudeAI = "claude.ai" // a claude.ai account: its connectors come along
	SignedOther    = "other"     // an API key, a token or another provider: they do not
	SignedYes      = "yes"       // signed in, for an agent whose kind of sign-in does not matter here
	SignedNone     = "none"      // not signed in
	SignedUnknown  = ""          // the agent does not say
)

// GeminiKeys are the environment variables Gemini takes a key or a
// sign-in from; one that is set counts as signed in.
var GeminiKeys = []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_GCA"}

// SignedIn asks an agent how it is signed in. Only whether, and the kind
// of sign-in, is kept; never an account, an address or a key. An answer
// that is not understood gives SignedUnknown.
func (d Detector) SignedIn(ctx context.Context, engine, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	switch engine {
	case "claude-code":
		run := d.Run
		if run == nil {
			run = runCommand
		}
		out, err := run(ctx, path, "auth", "status", "--json")
		if err != nil && out == "" {
			return SignedUnknown
		}
		return SignInKind(out)
	case "codex":
		run := d.Run
		if run == nil {
			run = runBoth // Codex says it on its error output
		}
		out, _ := run(ctx, path, "login", "status")
		return CodexSignIn(out)
	case "gemini":
		return d.geminiSignedIn(path)
	}
	return SignedUnknown
}

// CodexSignIn reads what "codex login status" printed. The line can hold
// a shortened key: only whether it says signed in, and with what, is kept.
// A key pays as it goes; a ChatGPT plan has limits.
func CodexSignIn(out string) string {
	low := strings.ToLower(out)
	switch {
	case strings.Contains(low, "not logged in"):
		return SignedNone
	case strings.Contains(low, "logged in") && strings.Contains(low, "api key"):
		return SignedOther
	case strings.Contains(low, "logged in"):
		return SignedYes
	}
	return SignedUnknown
}

// geminiSignedIn says whether the program gemini has a sign-in. It has no
// command that says so; its own files are only looked at, never read.
// Its newer program, agy, keeps its sign-in elsewhere: it gives
// SignedUnknown.
func (d Detector) geminiSignedIn(path string) string {
	for _, k := range GeminiKeys {
		if os.Getenv(k) != "" {
			return SignedYes
		}
	}
	if strings.TrimSuffix(filepath.Base(path), ".exe") != "gemini" {
		return SignedUnknown
	}
	home := d.Home
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return SignedUnknown
		}
		home = h
	}
	dir := filepath.Join(home, ".gemini")
	if _, err := os.Stat(filepath.Join(dir, "oauth_creds.json")); err == nil {
		return SignedYes // signed in with Google, in a terminal
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); err == nil {
		return SignedUnknown // may hold a key; it is not read
	}
	return SignedNone
}

// SignInKind reads what "claude auth status --json" printed.
func SignInKind(out string) string {
	var s struct {
		LoggedIn    *bool  `json:"loggedIn"`
		AuthMethod  string `json:"authMethod"`
		APIProvider string `json:"apiProvider"`
	}
	start, end := strings.IndexByte(out, '{'), strings.LastIndexByte(out, '}')
	if start < 0 || end < start || json.Unmarshal([]byte(out[start:end+1]), &s) != nil || s.LoggedIn == nil {
		return SignedUnknown
	}
	method := strings.ToLower(s.AuthMethod)
	switch {
	case !*s.LoggedIn || method == "none":
		return SignedNone
	case s.APIProvider != "" && s.APIProvider != "firstParty":
		return SignedOther // Bedrock, Vertex and the like
	case method == "claude.ai" || method == "claudeai" || method == "claude_ai" || method == "claudeai_login":
		return SignedClaudeAI
	case strings.Contains(method, "key"), strings.Contains(method, "token"), strings.Contains(method, "third"), strings.Contains(method, "console"):
		return SignedOther
	}
	return SignedUnknown
}

// plainName accepts a short name of letters, digits, spaces and a few marks.
func plainName(name string) bool {
	if name == "" || len(name) > 80 {
		return false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" ._:-", r) {
			return false
		}
	}
	return true
}

// ToolPrefix is how Claude Code names the tools of a connector:
// "claude.ai Slack" becomes "mcp__claude_ai_Slack".
func ToolPrefix(name string) string {
	var b strings.Builder
	b.WriteString("mcp__")
	for _, r := range name {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
