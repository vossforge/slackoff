// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

// slow stands in for the real world, a hundred times faster: each step
// takes about as long as it does on a real machine, in hundredths.
type slow struct {
	version, whoami, pulls, list, signed time.Duration
	tracker, chat, alerts                time.Duration
}

// realWorld is how long each step takes, in hundredths: an agent's version
// 1 s, a token check 1.5 s, the pull requests 5 s, the list of connectors
// 15 s (the agent starts each connector to see that it answers), its
// sign-in 1 s; the agent's reads 60 s for the tracker and the alerts and
// 120 s for the chat.
var realWorld = slow{version: 10 * time.Millisecond, whoami: 15 * time.Millisecond, pulls: 50 * time.Millisecond,
	list: 150 * time.Millisecond, signed: 10 * time.Millisecond,
	tracker: 600 * time.Millisecond, chat: 1200 * time.Millisecond, alerts: 600 * time.Millisecond}

// counted counts what was asked of the machine.
type counted struct {
	lists, signs, versions, runs atomic.Int64
	mu                           sync.Mutex
	ran                          map[string]time.Time // when each read ended
}

// slowWorld is an owner with GitHub and GitLab, a tracker, the team chat and
// an alert channel, whose every answer takes as long as w says.
func slowWorld(t *testing.T, w slow) (*fixture, *counted) {
	t.Helper()
	f, _, p := withConnectors(t, "Linear", "Slack")
	c := &counted{ran: map[string]time.Time{}}
	list := p.list
	f.o.Connectors = func(ctx context.Context, engine, program string) ([]agents.Connector, error) {
		c.lists.Add(1)
		time.Sleep(w.list)
		return list(ctx, engine, program)
	}
	f.o.SignedIn = func(context.Context, string, string) string {
		c.signs.Add(1)
		time.Sleep(w.signed)
		return agents.SignedUnknown
	}
	found := f.found
	f.o.Detect = func() []agents.Found {
		for _, a := range found {
			if a.Installed {
				c.versions.Add(1)
				time.Sleep(w.version)
			}
		}
		return found
	}
	f.o.Run = func(ctx context.Context, req runner.Request, _ func(string)) (runner.Result, error) {
		c.runs.Add(1)
		what, wait, answer := "chat", w.chat, `{"connected": true, "team_domain": "acme", "items": []}`
		switch {
		case strings.Contains(req.Prompt, "alerts posted"):
			what, wait, answer = "alerts", w.alerts, `{"connected": true, "complete": true, "partial": false, "alerts": []}`
		case len(req.Connectors) == 1 && req.Connectors[0] == "Linear":
			what, wait, answer = "tracker", w.tracker, linearAnswer
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return runner.Result{}, ctx.Err()
		}
		c.mu.Lock()
		c.ran[what] = time.Now()
		c.mu.Unlock()
		return runner.Result{Answer: answer}, nil
	}
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "gitlab", Secret: token, Address: "gitlab.example.com"}); err != nil {
		t.Fatal(err)
	}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	sources(t, f, model.AlertSource{Kind: "chat", Place: "#alerts"})
	// what the facts start by themselves is read once, and ends
	settledFeed(t, f, feedTracker)
	settledFeed(t, f, feedChat)
	settledAlerts(t, f)
	until(t, "the first reads end", func() bool { return !f.busy() })
	f.gh.whoDelay, f.gl.whoDelay = w.whoami, w.whoami
	return f, c
}

// busy says whether anything a refresh starts still runs.
func (f *fixture) busy() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, h := range f.hubs {
		if h.loading {
			return true
		}
	}
	return len(f.feeds) > 0
}

// timings is when each block of the pages could show what a refresh read.
type timings struct {
	answer, code, tracker, chat, alerts, all time.Duration
	lists, signs, versions, runs             int64
}

func (s timings) String() string {
	real := func(d time.Duration) string { return fmt.Sprintf("%5.1fs", (d * 100).Seconds()) }
	return fmt.Sprintf("answer %s · code %s · tracker %s · chat %s · alerts %s · all %s · connector lists %d, sign-in looks %d, version looks %d, agent runs %d",
		real(s.answer), real(s.code), real(s.tracker), real(s.chat), real(s.alerts), real(s.all), s.lists, s.signs, s.versions, s.runs)
}

// refreshed presses refresh and times when each block lands.
func refreshed(t *testing.T, f *fixture, c *counted, w slow) timings {
	t.Helper()
	f.gh.mu.Lock()
	f.gh.delay = w.pulls
	f.gh.mu.Unlock()
	f.gl.mu.Lock()
	f.gl.delay = w.pulls
	f.gl.mu.Unlock()
	c.lists.Store(0)
	c.signs.Store(0)
	c.versions.Store(0)
	c.runs.Store(0)
	c.mu.Lock()
	c.ran = map[string]time.Time{}
	c.mu.Unlock()
	readings := func() int {
		f.gh.mu.Lock()
		defer f.gh.mu.Unlock()
		f.gl.mu.Lock()
		defer f.gl.mu.Unlock()
		return f.gh.readings + f.gl.readings
	}
	before := readings()

	start := time.Now()
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	var s timings
	s.answer = time.Since(start)
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if s.code == 0 && readings()-before >= 2 {
			s.code = time.Since(start)
			// the pull requests are shown while the agent still reads the chat
			if r := f.Facts().Reading; r.Code || w.chat > 0 && c.runs.Load() > 0 && !r.Chat {
				t.Errorf("when the code hosts answered: reading %+v", r)
			}
		}
		if !f.busy() && s.code != 0 {
			break
		}
	}
	s.all = time.Since(start)
	c.mu.Lock()
	for what, at := range c.ran {
		d := at.Sub(start)
		switch what {
		case "tracker":
			s.tracker = d
		case "chat":
			s.chat = d
		case "alerts":
			s.alerts = d
		}
	}
	c.mu.Unlock()
	s.lists, s.signs, s.versions, s.runs = c.lists.Load(), c.signs.Load(), c.versions.Load(), c.runs.Load()
	return s
}

// TestARefreshShowsEachBlockWhenItLands times a refresh with stand-in
// delays: the first after hours, when every read is due, and one pressed
// again a moment later, when what was just read is still fresh.
func TestARefreshShowsEachBlockWhenItLands(t *testing.T) {
	f, c := slowWorld(t, realWorld)
	f.clock = f.clock.Add(5 * time.Hour) // every read is due
	due := refreshed(t, f, c, realWorld)
	t.Logf("due:   %v", due)
	// The answer does not wait for any read, and the pull requests come
	// long before the agent's reads.
	if due.answer >= realWorld.pulls || due.code >= realWorld.tracker || due.runs != 3 {
		t.Errorf("due: %v", due)
	}
	// The reads started at once share one list of connectors.
	if due.lists != 1 {
		t.Errorf("the connectors were listed %d times", due.lists)
	}
	if r := f.Facts().Reading; r != (model.Reading{}) {
		t.Errorf("all landed, still reading: %+v", r)
	}

	f.clock = f.clock.Add(30 * time.Second) // pressed again a moment later
	again := refreshed(t, f, c, realWorld)
	t.Logf("again: %v", again)
	if again.runs != 0 {
		t.Errorf("what was read a moment ago was read again: %v", again)
	}
	// Each token is checked once an hour at most, not on every refresh.
	f.gh.mu.Lock()
	checks := len(f.gh.asked)
	f.gh.mu.Unlock()
	f.clock = f.clock.Add(2 * time.Hour)
	refreshed(t, f, c, slow{})
	f.gh.mu.Lock()
	defer f.gh.mu.Unlock()
	if len(f.gh.asked) != checks+1 {
		t.Errorf("the token was checked %d times after an hour", len(f.gh.asked)-checks)
	}
}
