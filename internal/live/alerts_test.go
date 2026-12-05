// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

// The fixture's clock is 1 March 2026, 12:00 UTC (1772366400). The ts values
// are on 1 March (1772350000…) and 28 February (1772280000…).
const alertsAnswer = `{"connected": true, "team_domain": "acme", "complete": true, "partial": false,
 "alerts": [
  {"ts": "1772360000.000100", "channel_id": "C0ALERTS1", "title": "Payment webhook times out", "signature": "TimeoutError: webhook 7f3a9c21e4 took 30012ms at 2026-03-01T10:13:20Z", "reacted": false},
  {"ts": "1772350000.000100", "channel_id": "C0ALERTS1", "title": "Payment webhook times out", "signature": "TimeoutError: webhook 0b8d11aa93 took 30480ms at 2026-03-01T07:26:40Z", "reacted": true},
  {"ts": "1772280000.000100", "channel_id": "C0ALERTS1", "title": "Payment webhook times out", "signature": "TimeoutError: webhook 55aa00ff11 took 30001ms at 2026-02-28T12:00:00Z", "reacted": true},
  {"ts": "1772355000.000100", "channel_id": "C0ALERTS1", "title": "Database connections run out", "signature": "pq: sorry, too many clients already", "reacted": true, "link": "https://evil.example"},
  {"ts": "1771000000.000100", "channel_id": "C0ALERTS1", "title": "Too old", "signature": "x"},
  {"ts": "bad", "channel_id": "C0ALERTS1", "title": "Bad ts", "signature": "x"}
 ]}`

// alerting is a source whose agent has a chat connector and the owner named
// a place for alerts. The chat's own look, which runs too, always finds
// nothing; the alerts' reads are answered from the agent's list.
func alerting(t *testing.T) (*fixture, *fakeAgent) {
	t.Helper()
	f, agent, _ := withConnectors(t, "Slack")
	alerts := f.o.Run
	f.o.Run = func(ctx context.Context, req runner.Request, step func(string)) (runner.Result, error) {
		if strings.Contains(req.Prompt, "alerts posted") {
			return alerts(ctx, req, step)
		}
		return runner.Result{Answer: `{"connected": true, "team_domain": "acme", "items": []}`}, nil
	}
	settledFeed(t, f, feedChat)
	choose(t, f, action.SettingsPatch{ErrorsFrom: ptr("#alerts")})
	return f, agent
}

func TestAlertsAreGroupedIntoOneRowPerErrorPerDay(t *testing.T) {
	f, agent := alerting(t)
	agent.answers = []answer{said(alertsAnswer)}
	facts := settledFeed(t, f, feedAlerts)

	r := agent.requests()[0]
	if !strings.Contains(r.Prompt, `"#alerts"`) || r.Timeout != alertsTimeout || len(r.Connectors) != 1 {
		t.Errorf("asked %+v", r)
	}
	g := facts.Errors.Groups
	if len(g) != 3 {
		t.Fatalf("groups = %+v", g)
	}
	today := g[0]
	if today.Title != "Payment webhook times out" || len(today.Alerts) != 2 || today.Reacted || !strings.HasPrefix(today.ID, "2026-03-01-") {
		t.Errorf("the webhook's row today = %+v", today)
	}
	if today.Alerts[0].Link != "https://acme.slack.com/archives/C0ALERTS1/p1772360000000100" || today.Alerts[0].Time != time.Unix(1772360000, 0).UTC() {
		t.Errorf("alert = %+v", today.Alerts[0])
	}
	if g[1].Title != "Database connections run out" || !g[1].Reacted || len(g[1].Alerts) != 1 {
		t.Errorf("second row = %+v", g[1])
	}
	if g[2].Title != "Payment webhook times out" || !strings.HasPrefix(g[2].ID, "2026-02-28-") || strings.TrimPrefix(g[2].ID, "2026-02-28-") != strings.TrimPrefix(today.ID, "2026-03-01-") {
		t.Errorf("the same error yesterday = %+v", g[2])
	}
	kept := string(f.fed(feedAlerts).Data)
	if strings.Contains(kept, "TimeoutError") || strings.Contains(kept, "evil") || strings.Contains(kept, "too many clients") {
		t.Errorf("the alert's text or a written link was kept: %s", kept)
	}
	if facts.Errors.ReadAt == nil || facts.Errors.Error != "" || facts.Errors.Partial {
		t.Errorf("errors = %+v", facts.Errors)
	}
	if c := capability(facts, "errors"); c.State != model.CapReady {
		t.Errorf("errors capability = %+v", c)
	}
}

func TestAlertsAreReadAtMostOnceAnHour(t *testing.T) {
	f, agent := alerting(t)
	agent.answers = []answer{said(`{"connected": true, "complete": false, "partial": false, "alerts": []}`), said(alertsAnswer),
		said(strings.Replace(alertsAnswer, `"partial": false`, `"partial": true`, 1))}
	facts := settledFeed(t, f, feedAlerts)
	if !strings.Contains(facts.Errors.Error, "stopped before") {
		t.Errorf("an incomplete read = %+v", facts.Errors)
	}

	// Also after a failure, and also on the owner's refresh, the hour is kept.
	f.clock = f.clock.Add(30 * time.Minute)
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	settledFeed(t, f, feedAlerts)
	if n := len(agent.requests()); n != 1 {
		t.Fatalf("%d reads within the hour", n)
	}
	f.clock = f.clock.Add(30 * time.Minute)
	facts = settledFeed(t, f, feedAlerts)
	if len(facts.Errors.Groups) != 3 || facts.Errors.Error != "" {
		t.Fatalf("after an hour = %+v", facts.Errors)
	}

	// A read cut at the page limit is shown, and says so.
	f.clock = f.clock.Add(time.Hour)
	facts = settledFeed(t, f, feedAlerts)
	if !facts.Errors.Partial || len(facts.Errors.Groups) != 3 {
		t.Errorf("a partial read = %+v", facts.Errors)
	}
}

func TestABadAlertsAnswerKeepsTheLastRead(t *testing.T) {
	f, agent := alerting(t)
	agent.answers = []answer{said(alertsAnswer), said("No alerts channel found.")}
	settledFeed(t, f, feedAlerts)
	f.clock = f.clock.Add(time.Hour)
	facts := settledFeed(t, f, feedAlerts)
	if len(facts.Errors.Groups) != 3 || !strings.Contains(facts.Errors.Error, "agreed shape") {
		t.Errorf("errors = %+v", facts.Errors)
	}
	if c := capability(facts, "errors"); c.State != model.CapNeeds {
		t.Errorf("errors capability = %+v", c)
	}

	// Naming another place forgets what was read from the old one.
	choose(t, f, action.SettingsPatch{ErrorsFrom: ptr("#incidents")})
	if len(f.fed(feedAlerts).Data) != 0 {
		t.Error("alerts of the old place are still kept")
	}
}

func TestWithoutAPlaceOrAConnectorNoAlertsAreRead(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	facts := settledFeed(t, f, feedAlerts)
	if f.fed(feedAlerts).Tried != nil || len(facts.Errors.Groups) != 0 {
		t.Error("alerts were read though no place is named")
	}
	choose(t, f, action.SettingsPatch{ErrorsFrom: ptr("#alerts")})
	facts = settledFeed(t, f, feedAlerts)
	if len(readsOf(agent, "Linear")) != 0 || !strings.Contains(facts.Errors.Error, "has no team chat connected") {
		t.Errorf("errors = %+v", facts.Errors)
	}
}

func TestAFingerprintIgnoresWhatChangesBetweenAlerts(t *testing.T) {
	same := [][2]string{
		{"TimeoutError: webhook 7f3a9c21e4 took 30012ms", "TimeoutError: webhook 0b8d11aa93 took 812ms"},
		{"order 123e4567-e89b-12d3-a456-426614174000 failed at 2026-03-01T10:00:00Z", "order 00000000-0000-0000-0000-000000000001 failed at 2026-02-28 09:13"},
		{"pointer 0xc000123abc is nil", "pointer 0xc000999def is nil"},
	}
	for _, s := range same {
		if fingerprint(s[0]) != fingerprint(s[1]) {
			t.Errorf("%q and %q are different errors", s[0], s[1])
		}
	}
	if fingerprint("TimeoutError: webhook") == fingerprint("KeyError: webhook") {
		t.Error("two errors share a fingerprint")
	}
}
