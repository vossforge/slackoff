// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package agents

import (
	"context"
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

// ListConnectors asks an installed agent for the names of its connectors.
// Only the names are kept: the rest of each line can hold an address or a
// command with a secret in it.
func (d Detector) ListConnectors(ctx context.Context, engine, path string) ([]string, error) {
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
	return ConnectorNames(engine, out), nil
}

// ConnectorNames reads the names out of what "mcp list" printed. Claude Code
// prints "name: where - status" per line; Codex prints a table whose first
// column is the name, under a heading line.
func ConnectorNames(engine, out string) []string {
	names := []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var name string
		switch engine {
		case "claude-code":
			// "Checking MCP server health…" and "No MCP servers configured…" have no " - " status part.
			if !strings.Contains(line, " - ") {
				continue
			}
			before, _, ok := strings.Cut(line, ": ")
			if !ok {
				continue
			}
			name = before
		case "codex":
			fields := strings.Fields(line)
			if len(fields) < 2 || strings.EqualFold(fields[0], "name") || strings.HasPrefix(fields[0], "-") || strings.HasSuffix(line, ".") {
				continue // the heading, a ruler, or a sentence such as "No MCP servers configured yet."
			}
			name = fields[0]
		default:
			return names
		}
		name = strings.TrimSpace(name)
		if !plainName(name) || seen[name] || len(names) >= maxConnectors {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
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
