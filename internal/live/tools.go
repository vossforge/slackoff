// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"slices"
	"strings"

	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/runner"
)

// The connector tools each agent has, as its last run listed them, are kept
// so that the next read-only run may use the ones that only read. Only the
// names are kept.

func toolsKey(engine string) string { return "tools:" + engine }

// learnTools keeps what a run said about the agent's connector tools.
// Claude Code lists the tools of every connector that has started at the
// start of every run, so its list replaces what was known of those
// connectors; Codex names only the ones it used, so those are added.
func (l *Live) learnTools(engine string, res runner.Result) {
	if len(res.Tools) == 0 {
		return
	}
	tools := slices.Clone(res.Tools)
	if engine != "claude-code" {
		tools = append(l.knownTools(engine), res.Tools...)
		slices.Sort(tools)
		tools = slices.Compact(tools)
	} else {
		// A connector that had not started when the run began, or that the
		// run did not have, lists no tools: what was known of it is kept.
		listed := map[string]bool{}
		for _, t := range res.Tools {
			listed[runner.ToolServer(t)] = true
		}
		for _, t := range l.knownTools(engine) {
			if !listed[runner.ToolServer(t)] {
				tools = append(tools, t)
			}
		}
	}
	_ = l.o.Store.SetMeta(toolsKey(engine), strings.Join(tools, "\n"))
}

func (l *Live) knownTools(engine string) []string {
	v, ok, err := l.o.Store.Meta(toolsKey(engine))
	if err != nil || !ok || v == "" {
		return nil
	}
	return strings.Split(v, "\n")
}

// readTools are the connector tools a read-only run of the agent is told
// about: those of every connector the agent has and that answers, by the
// last look at its list. Before the first look, all it is known to have.
func (l *Live) readTools(engine string) []string {
	tools := l.knownTools(engine)
	l.mu.Lock()
	p, looked := l.plugs[engine]
	l.mu.Unlock()
	if !looked || p.err != nil {
		return tools
	}
	usable := map[string]bool{}
	for _, c := range p.list {
		if c.Usable() {
			usable[agents.ToolPrefix(c.Name)] = true
		}
	}
	out := tools[:0:0]
	for _, t := range tools {
		if usable[runner.ToolServer(t)] {
			out = append(out, t)
		}
	}
	return out
}

// toolsOf keeps the tools of the named connectors: a feed reads through
// its own connectors and no other.
func toolsOf(tools, names []string) []string {
	var out []string
	for _, t := range tools {
		if slices.ContainsFunc(names, func(n string) bool { return agents.ToolPrefix(n) == runner.ToolServer(t) }) {
			out = append(out, t)
		}
	}
	return out
}
