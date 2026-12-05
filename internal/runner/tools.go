// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"slices"
	"sort"
	"strings"
	"unicode"
)

// The tools of the agent's connectors are named "mcp__<server>__<tool>".
// A read-only run may use the ones whose name says they only read; the ones
// that say they change something are refused, and the ones whose name says
// neither are refused too. A refused call is named in the run's steps.

// What a connector tool does, as its name says.
const (
	ToolReads   = "reads"
	ToolChanges = "changes"
	ToolUnclear = ""
)

// changingWords in a tool's name say it changes something. They win over
// reading words: "search_and_delete" changes.
var changingWords = wordSet("create new add insert update edit modify patch put set write save delete remove trash archive restore " +
	"send post reply comment respond forward publish share unshare invite assign unassign move rename copy duplicate upload import " +
	"merge close reopen approve reject submit cancel schedule mark star label tag lock unlock start stop run execute trigger " +
	"enable disable install uninstall grant revoke transfer pay refund book react pin unpin mute unmute join leave apply push")

// readingWords in a tool's name say it only reads.
var readingWords = wordSet("search find get fetch read list query view show describe lookup look retrieve count summarize summarise " +
	"download export browse inspect check status whoami me info details preview peek scan extract analyze analyse")

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// splitTool splits "mcp__claude_ai_Google_Drive__search_files" into the
// server's part and the tool's own name. A name of another form has none.
func splitTool(name string) (server, tool string) {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return "", ""
	}
	server, tool, ok = strings.Cut(rest, "__")
	if !ok {
		return "", ""
	}
	return server, tool
}

// nameWords splits a tool's name into lower-case words: by underscores,
// dashes, dots and camel case.
func nameWords(tool string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, strings.ToLower(b.String()))
			b.Reset()
		}
	}
	prev := rune(0)
	for _, r := range tool {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && unicode.IsLower(prev):
			flush()
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
		prev = r
	}
	flush()
	return out
}

// ToolWords are the words of a connector tool's own name, in lower case:
// "slack_send_message" is slack, send, message.
func ToolWords(name string) []string {
	_, tool := splitTool(name)
	return nameWords(tool)
}

// sendable are the tools of req.Send a read-only run may use: plain names
// that are also among the tools it knows of.
func sendable(req Request) []string {
	var out []string
	for _, t := range req.Send {
		if plainTool(t) && slices.Contains(req.Tools, t) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// ToolKind says what a connector tool does, from its name alone.
func ToolKind(name string) string {
	_, tool := splitTool(name)
	if tool == "" {
		return ToolUnclear
	}
	ws := nameWords(tool)
	for _, w := range ws {
		if changingWords[w] {
			return ToolChanges
		}
	}
	for _, w := range ws {
		if readingWords[w] {
			return ToolReads
		}
	}
	return ToolUnclear
}

// ToolServer is the server's part of a connector tool's name, as
// agents.ToolPrefix writes it: "mcp__claude_ai_Google_Drive".
func ToolServer(name string) string {
	server, _ := splitTool(name)
	if server == "" {
		return ""
	}
	return "mcp__" + server
}

// ToolLabel names a connector tool for the owner: "Google Drive's
// create_file".
func ToolLabel(name string) string {
	server, tool := splitTool(name)
	if server == "" {
		return name
	}
	server = strings.TrimPrefix(server, "claude_ai_")
	return strings.ReplaceAll(server, "_", " ") + "'s " + tool
}

// toolsFor sorts the connector tools a read-only run knows of into the
// ones it may use, the ones that change something and the unclear ones.
// Only plain names are taken: they go on the command line.
func toolsFor(tools []string) (reads, changes, unclear []string) {
	seen := map[string]bool{}
	for _, t := range tools {
		if seen[t] || !plainTool(t) {
			continue
		}
		seen[t] = true
		switch ToolKind(t) {
		case ToolReads:
			reads = append(reads, t)
		case ToolChanges:
			changes = append(changes, t)
		default:
			unclear = append(unclear, t)
		}
	}
	sort.Strings(reads)
	sort.Strings(changes)
	sort.Strings(unclear)
	return reads, changes, unclear
}

func plainTool(name string) bool {
	if server, tool := splitTool(name); server == "" || tool == "" || len(name) > 200 {
		return false
	}
	for _, r := range name {
		if !(r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-')) {
			return false
		}
	}
	return true
}

// BlockedLine says in one line which tools the app kept the agent from in
// a run that only reads.
func BlockedLine(blocked []string) string {
	if len(blocked) == 0 {
		return ""
	}
	labels := make([]string, 0, len(blocked))
	for _, t := range blocked {
		labels = append(labels, ToolLabel(t))
	}
	return "Not allowed in this read-only chat: " + strings.Join(labels, ", ") + "."
}
