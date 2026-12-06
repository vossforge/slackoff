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
// ConnectorsEvery unless asked to look again. Reads that ask while a list
// is being made share that one: a refresh starts several reads at once,
// and each list starts the agent with every connector, which takes
// seconds.
func (l *Live) connectors(ctx context.Context, engine agents.Engine, program string, fresh bool) plugged {
	now := l.o.Now()
	l.mu.Lock()
	p, ok := l.plugs[engine.ID]
	if ok && !fresh && now.Sub(p.at) < ConnectorsEvery {
		l.mu.Unlock()
		return p
	}
	if wait, listing := l.listing[engine.ID]; listing { // made right now: that one is fresh
		l.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
		}
		l.mu.Lock()
		p = l.plugs[engine.ID]
		l.mu.Unlock()
		return p
	}
	done := make(chan struct{})
	l.listing[engine.ID] = done
	l.mu.Unlock()
	list, err := l.o.Connectors(ctx, engine.ID, program)
	p = plugged{list: list, at: now, err: err, signed: l.signedIn(ctx, engine.ID, program)}
	l.mu.Lock()
	l.plugs[engine.ID] = p
	l.signs[engine.ID] = signLook{signed: p.signed, at: now}
	delete(l.listing, engine.ID)
	l.mu.Unlock()
	close(done)
	return p
}

// lookPlugs looks at the chosen agent's connectors in the background,
// unless a look runs already; the pages are told when it is done. A feed
// that was missing its connector is read again when the new list has one.
func (l *Live) lookPlugs(fresh bool) { l.lookPlugsThen(fresh, false) }

// lookPlugsThen is lookPlugs; with again, because the owner asked to check
// again, it also reads again every feed that was missing its connector.
func (l *Live) lookPlugsThen(fresh, again bool) {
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
		p := l.connectors(context.Background(), engine, program, fresh)
		l.missingAgain(p, again)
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
			note = "Sign in with your Claude account to get connectors."
		case p.signed == agents.SignedOther:
			note = "API key sign-in: no claude.ai connectors."
		case off && fromClaudeAI == 0:
			note = "claude.ai connectors are off (ENABLE_CLAUDEAI_MCP_SERVERS=false)."
		case fromClaudeAI == 0 && p.signed == agents.SignedClaudeAI:
			note = "None from claude.ai yet."
		case len(p.list) == 0:
			note = "No connectors yet."
		}
	} else if len(p.list) == 0 {
		note = "No connectors yet."
	}
	if waiting > 0 {
		more := "Some need a sign-in: /mcp in Claude Code."
		if engineID != "claude-code" {
			more = "Some need a look in Codex."
		}
		note = strings.TrimSpace(note + " " + more)
	}
	return note
}

// waitNote says in one line why a fitting connector is not used. The
// owner set it up, so it counts as broken.
func waitNote(agent, name, state string) model.Note {
	switch state {
	case agents.PlugSignIn:
		n := model.Note{Text: name + ": needs a sign-in", Detail: name + " is in " + agent + ", but it waits for a sign-in.", Broken: true}
		if (agents.Connector{Name: name}).FromClaudeAI() {
			n.Link, n.Label = ClaudeConnectors, "Sign in"
		}
		return n
	case agents.PlugOff:
		return model.Note{Text: name + ": switched off", Detail: name + " is in " + agent + ", but it is switched off: it waits for an approval, or a policy blocks it.", Broken: true}
	}
	return model.Note{Text: name + ": not answering", Detail: name + " is in " + agent + ", but it didn't answer the last time it was asked.", Broken: true}
}

// signFeed is the name a look at the agents' sign-ins runs under.
const signFeed = "signed"

// signLook is how one agent was last seen signed in.
type signLook struct {
	signed string
	at     time.Time
}

// engineSigned says how an installed agent was last seen signed in, and
// whether a look runs. When it was never looked at, or long ago, it
// starts a look in the background.
func (l *Live) engineSigned(id string) (string, bool) {
	l.mu.Lock()
	s, ok := l.signs[id]
	checking := l.feeds[signFeed]
	l.mu.Unlock()
	if !checking && (!ok || l.o.Now().Sub(s.at) >= ConnectorsEvery) {
		l.lookSigned(false)
		checking = true
	}
	return s.signed, checking
}

// lookSigned asks each installed agent how it is signed in, in the
// background, unless a look runs already; the pages are told when it is
// done. The engine step says it before an agent is chosen.
func (l *Live) lookSigned(fresh bool) {
	l.mu.Lock()
	if l.feeds[signFeed] {
		l.mu.Unlock()
		return
	}
	l.feeds[signFeed] = true
	engines := append([]agents.Found(nil), l.engines...)
	l.mu.Unlock()
	go func() {
		defer l.changed()
		defer func() {
			l.mu.Lock()
			delete(l.feeds, signFeed)
			l.mu.Unlock()
		}()
		for _, f := range engines {
			if !f.Installed {
				continue
			}
			l.mu.Lock()
			s, seen := l.signs[f.ID]
			l.mu.Unlock()
			if seen && !fresh && l.o.Now().Sub(s.at) < ConnectorsEvery {
				continue
			}
			signed := agents.SignedUnknown // kept too, so that it is not asked again at once
			if e, ok := agents.Known(f.ID); ok {
				if program, ok := e.Program(l.o.Look); ok {
					signed = l.signedIn(context.Background(), f.ID, program)
				}
			}
			l.mu.Lock()
			l.signs[f.ID] = signLook{signed: signed, at: l.o.Now()}
			l.mu.Unlock()
		}
	}()
	go l.changed() // not here and now: this may be called while the facts are read
}
