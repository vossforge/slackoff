// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
)

// This file keeps what the chosen agent says about its connectors, for the
// reads and for the pages. Claude Code brings the connectors of the
// claude.ai account it is signed in with by itself, but only with a
// claude.ai sign-in: with an API key, a long-lived token or another
// provider it has only the ones added to it by hand. So the app asks it
// both how it is signed in and what it lists, and says plainly which step,
// if any, is left to the owner.

// plugFeed is the name a look at the connectors runs under, among the feeds.
const plugFeed = "plugs"

// plugged is the last look at one agent's connectors.
type plugged struct {
	list   []agents.Connector
	signed string
	at     time.Time
	err    error
}

// find gives the connector of that name.
func (p plugged) find(name string) agents.Connector {
	for _, c := range p.list {
		if c.Name == name {
			return c
		}
	}
	return agents.Connector{Name: name, State: agents.PlugFailed}
}

// connectors lists the chosen agent's connectors, reusing the last list for
// ConnectorsEvery unless asked to look again.
func (l *Live) connectors(ctx context.Context, engine agents.Engine, program string, fresh bool) plugged {
	now := l.o.Now()
	l.mu.Lock()
	p, ok := l.plugs[engine.ID]
	l.mu.Unlock()
	if ok && !fresh && now.Sub(p.at) < ConnectorsEvery {
		return p
	}
	list, err := l.o.Connectors(ctx, engine.ID, program)
	p = plugged{list: list, at: now, err: err, signed: l.o.SignedIn(ctx, engine.ID, program)}
	l.mu.Lock()
	l.plugs[engine.ID] = p
	l.mu.Unlock()
	return p
}

// lookPlugs looks at the chosen agent's connectors in the background,
// unless a look runs already; the pages are told when it is done.
func (l *Live) lookPlugs(fresh bool) {
	engine, _, err := l.pick("")
	if err != nil {
		return
	}
	program, ok := engine.Program(l.o.Look)
	if !ok {
		return
	}
	l.mu.Lock()
	if l.feeds[plugFeed] {
		l.mu.Unlock()
		return
	}
	l.feeds[plugFeed] = true
	l.mu.Unlock()
	go func() {
		defer l.changed()
		defer func() {
			l.mu.Lock()
			delete(l.feeds, plugFeed)
			l.mu.Unlock()
		}()
		l.connectors(context.Background(), engine, program, fresh)
	}()
	go l.changed() // not here and now: this may be called while the facts are read
}

// setupPlugs says for the pages what the chosen agent has. The first time,
// and when the last look is old, it starts a look in the background.
func (l *Live) setupPlugs(engineID string) *model.AgentPlugs {
	l.mu.Lock()
	p, ok := l.plugs[engineID]
	checking := l.feeds[plugFeed]
	l.mu.Unlock()
	if !checking && (!ok || l.o.Now().Sub(p.at) >= ConnectorsEvery) {
		l.lookPlugs(false)
		checking = true
	}
	out := &model.AgentPlugs{Engine: engineID, Checking: checking, List: []model.Plug{}}
	if !ok {
		return out
	}
	at := p.at.UTC()
	out.Checked, out.Signed = &at, p.signed
	if p.err != nil {
		out.Problem = "The list of connectors could not be read: " + p.err.Error() + "."
	}
	for _, c := range p.list {
		out.List = append(out.List, model.Plug{Name: c.Name, State: c.State, ClaudeAI: c.FromClaudeAI()})
	}
	out.Note = plugsNote(engineID, p, claudeAIOff())
	return out
}

// claudeAIOff says whether the app was started with the connectors of
// claude.ai turned off for Claude Code: the agents it starts inherit it.
func claudeAIOff() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("ENABLE_CLAUDEAI_MCP_SERVERS")))
	return v == "0" || v == "false" || v == "no" || v == "off"
}

// plugsNote says in plain words what is left to do, or nothing.
func plugsNote(engineID string, p plugged, off bool) string {
	if p.err != nil {
		return ""
	}
	waiting := 0
	fromClaudeAI := 0
	for _, c := range p.list {
		if !c.Usable() {
			waiting++
		}
		if c.FromClaudeAI() {
			fromClaudeAI++
		}
	}
	var note string
	if engineID == "claude-code" {
		switch {
		case p.signed == agents.SignedNone:
			note = "Claude Code on this machine is not signed in, so it has none of your claude.ai connectors. Sign in once with your claude.ai account: the connectors switched on there come along by themselves."
		case p.signed == agents.SignedOther:
			note = "Claude Code is signed in with an API key or a token, not with a claude.ai account. The connectors of a claude.ai account come along only with a claude.ai sign-in: sign in to Claude Code again and choose your Claude account. Connectors added by hand work either way."
		case off && fromClaudeAI == 0:
			note = "The app was started with ENABLE_CLAUDEAI_MCP_SERVERS set to false, which keeps the connectors of claude.ai out of Claude Code. Start it without that setting."
		case fromClaudeAI == 0 && p.signed == agents.SignedClaudeAI:
			note = "Claude Code is signed in with a claude.ai account, but has none of its connectors yet. Switch on the ones you use on claude.ai, with this same account, then check again. If they are on already, Claude Code may have them turned off in its settings (disableClaudeAiConnectors)."
		case len(p.list) == 0:
			note = "Claude Code lists no connectors yet. Switch on the ones you use on claude.ai, with the account Claude Code is signed in with, then check again."
		}
	} else if len(p.list) == 0 {
		note = "Codex lists no connectors yet. Add the ones you use to Codex, as its guide says, then check again."
	}
	if waiting > 0 {
		more := "Those marked as needing a sign-in wait for one: connect them again on claude.ai, or start Claude Code, type /mcp and sign in to them."
		if engineID != "claude-code" {
			more = "Those not connected need a look in Codex."
		}
		note = strings.TrimSpace(note + " " + more)
	}
	return note
}

// waitNote says why a fitting connector is not used.
func waitNote(agent, name, state string) string {
	switch state {
	case agents.PlugSignIn:
		return agent + " has " + name + ", but it waits for a sign-in. Connect it again on claude.ai under Settings, Connectors, or start " + agent + ", type /mcp and sign in to it. Then check again on the System page."
	case agents.PlugOff:
		return agent + " has " + name + ", but it is not switched on: it waits for an approval, or a policy blocks it. Start " + agent + " and type /mcp to see why. Then check again on the System page."
	}
	return agent + " has " + name + ", but it did not answer when it was last checked. Check again on the System page; if it stays so, start " + agent + " and type /mcp to see why."
}
