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

// sentryAnswer has the webhook's error again, an hour after the chat's
// last alert of it, and one alert whose id is not Sentry's.
const sentryAnswer = `{"connected": true, "complete": true, "partial": false, "site": "",
 "alerts": [
  {"id": "4501", "time": "2026-03-01T11:00:00Z", "title": "Webhook to the payment provider times out", "signature": "TimeoutError: webhook 9e9e9e9e9e took 30100ms at 2026-03-01T11:00:00Z", "reacted": false, "link": "https://evil.example"},
  {"id": "../../evil", "time": "2026-03-01T08:00:00Z", "title": "Cart total is negative", "signature": "ValueError: total below zero", "reacted": false}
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
	sources(t, f, model.AlertSource{Kind: "chat", Place: "#alerts"})
	return f, agent
}

func sources(t *testing.T, f *fixture, list ...model.AlertSource) {
	t.Helper()
	choose(t, f, action.SettingsPatch{AlertSources: &list})
}

// alertsID is the feed of the owner's n-th alert source.
func alertsID(f *fixture, n int) string {
	return sourceFeed(f.settings().AlertSources[n]).id
}

// settledAlerts waits for the reads of all alert sources the facts started.
func settledAlerts(t *testing.T, f *fixture) model.Facts {
	t.Helper()
	f.Facts()
	until(t, "the alerts' reads end", func() bool {
		for i := range f.settings().AlertSources {
			if f.feeding(alertsID(f, i)) {
				return false
			}
		}
		return true
	})
	return f.Facts()
}

func TestAlertsAreGroupedIntoOneRowPerErrorPerDay(t *testing.T) {
	f, agent := alerting(t)
	agent.answers = []answer{said(alertsAnswer)}
	facts := settledAlerts(t, f)

	r := agent.requests()[0]
	if !strings.Contains(r.Prompt, `"#alerts"`) || r.Timeout != alertsTimeout || len(r.Connectors) != 1 || len(r.Commands) != 0 {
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
	kept := string(f.fed(alertsID(f, 0)).Data)
	if strings.Contains(kept, "TimeoutError") || strings.Contains(kept, "evil") || strings.Contains(kept, "too many clients") {
		t.Errorf("the alert's text or a written link was kept: %s", kept)
	}
	if facts.Errors.ReadAt == nil || facts.Errors.Error != "" || facts.Errors.Partial {
		t.Errorf("errors = %+v", facts.Errors)
	}
	if c := capability(facts, "errors"); c.State != model.CapReady || c.Text != "" || !strings.Contains(c.Detail, "#alerts") {
		t.Errorf("errors capability = %+v", c)
	}
}

func TestErrorsFromSeveralSourcesAreOneList(t *testing.T) {
	f, agent, _ := withConnectors(t, "Slack", "sentry")
	f.o.Run = func(ctx context.Context, req runner.Request, step func(string)) (runner.Result, error) {
		agent.run(ctx, req, step) // only remembered
		switch {
		case strings.Contains(req.Prompt, "alerts posted"):
			return runner.Result{Answer: alertsAnswer}, nil
		case strings.Contains(req.Prompt, "Sentry issues"):
			return runner.Result{Answer: sentryAnswer}, nil
		}
		return runner.Result{Answer: `{"connected": true, "team_domain": "acme", "items": []}`}, nil
	}
	settledFeed(t, f, feedChat)
	sources(t, f, model.AlertSource{Kind: "chat", Place: "#alerts"}, model.AlertSource{Kind: "sentry", Place: "acme/backend"})
	facts := settledAlerts(t, f)

	sentry := readsOf(agent, "sentry")
	if len(sentry) != 1 || !strings.Contains(sentry[0].Prompt, `organization "acme" in the project "backend"`) || sentry[0].Access != runner.ReadOnly {
		t.Fatalf("Sentry was asked %+v", sentry)
	}
	g := facts.Errors.Groups
	if len(g) != 4 {
		t.Fatalf("groups = %+v", g)
	}
	today := g[0]
	if len(today.Alerts) != 3 || today.Title != "Webhook to the payment provider times out" || today.Alerts[0].Link != "https://acme.sentry.io/issues/4501/" {
		t.Errorf("the webhook's row today, from both sources = %+v", today)
	}
	for _, row := range g {
		for _, a := range row.Alerts {
			if strings.Contains(a.Link, "evil") {
				t.Errorf("a link from the answer was taken: %+v", row)
			}
		}
		if row.Title == "Cart total is negative" && row.Alerts[0].Link != "" {
			t.Errorf("a link was built from an id that is not Sentry's: %+v", row)
		}
	}
	if c := capability(facts, "errors"); c.State != model.CapReady || !strings.Contains(c.Detail, "#alerts, Sentry (acme/backend)") {
		t.Errorf("errors capability = %+v", c)
	}

	// A source that is taken away takes its errors with it.
	id := alertsID(f, 1)
	sources(t, f, model.AlertSource{Kind: "chat", Place: "#alerts"})
	if len(f.fed(id).Data) != 0 || len(f.Facts().Errors.Groups) != 3 {
		t.Error("the errors of a source that is gone are still kept")
	}
}

func TestCloudLoggingIsReadWithGcloudAndNothingElse(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said(`{"connected": true, "complete": true, "partial": false, "alerts": [
	 {"id": "1abc2def3", "time": "2026-03-01T10:00:00Z", "title": "Checkout crashed", "signature": "panic: runtime error: index out of range [3] with length 3"}]}`)}
	sources(t, f, model.AlertSource{Kind: "gcp", Place: "my-project-123", Filter: `resource.type="k8s_container"`})
	facts := settledAlerts(t, f)

	asked := agent.requests()
	if len(asked) != 1 {
		t.Fatalf("asked %+v", asked)
	}
	r := asked[0]
	if r.Access != runner.ReadOnly || len(r.Connectors) != 0 || len(r.Commands) != 1 || r.Commands[0] != "gcloud logging read" ||
		!strings.Contains(r.Prompt, "--project=my-project-123") || !strings.Contains(r.Prompt, `severity>=ERROR AND (resource.type=\"k8s_container\")`) {
		t.Errorf("asked %+v", r)
	}
	g := facts.Errors.Groups
	if len(g) != 1 || g[0].Alerts[0].Link != "https://console.cloud.google.com/logs/query;query=insertId=%221abc2def3%22;timeRange=2026-03-01T09:55:00Z%2F2026-03-01T10:05:00Z?project=my-project-123" {
		t.Errorf("groups = %+v", g)
	}

	// Without the Google Cloud CLI, the owner is told both ways.
	g2, _, _ := withConnectors(t, "Linear")
	g2.o.Look = func(command string) (string, bool) { return "/programs/" + command, command != "gcloud" }
	sources(t, g2, model.AlertSource{Kind: "gcp", Place: "my-project-123"})
	facts = settledAlerts(t, g2)
	if facts.Errors.Error != "Cloud Logging of my-project-123: not connected" || !strings.HasSuffix(facts.Errors.Detail, ": Google Cloud Logging isn't connected in Claude Code yet.") {
		t.Errorf("errors = %+v", facts.Errors)
	}

	// Codex cannot reach the network from its sandbox: it needs a connector.
	f.found[1].Installed = true
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "codex"}); err != nil {
		t.Fatal(err)
	}
	facts = settledAlerts(t, f)
	if facts.Errors.Error != "Cloud Logging of my-project-123: not connected" || !strings.HasSuffix(facts.Errors.Detail, "Google Cloud Logging isn't connected in Codex yet. Codex can't use gcloud here, so it needs a connector.") {
		t.Errorf("errors = %+v", facts.Errors)
	}
	var gcp model.AlertKind
	for _, k := range facts.Setup.AlertKinds {
		if k.ID == "gcp" {
			gcp = k
		}
	}
	if !gcp.Filter || len(gcp.Help) == 0 || !strings.Contains(gcp.Help[0].Text, "sandbox") {
		t.Errorf("the page is told %+v", gcp)
	}
}

func TestAlertLinksAreBuiltFromIdsAndWhatTheOwnerNamed(t *testing.T) {
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		src      model.AlertSource
		site, id string
		link     string
	}{
		{model.AlertSource{Kind: "sentry", Place: "acme"}, "", "4501", "https://acme.sentry.io/issues/4501/"},
		{model.AlertSource{Kind: "sentry", Place: "acme"}, "", "PROJ-1", ""},
		{model.AlertSource{Kind: "pagerduty"}, "acme", "Q1ABC2DEF3GHI", "https://acme.pagerduty.com/incidents/Q1ABC2DEF3GHI"},
		{model.AlertSource{Kind: "pagerduty"}, "evil.example/x", "Q1ABC2DEF3GHI", ""},
		{model.AlertSource{Kind: "datadog"}, "datadoghq.eu", "12345", "https://app.datadoghq.eu/monitors/12345"},
		{model.AlertSource{Kind: "datadog"}, "evil.example", "12345", ""},
		{model.AlertSource{Kind: "grafana", Place: "https://grafana.example.com"}, "", "aB3_x-9", "https://grafana.example.com/alerting/grafana/aB3_x-9/view"},
		{model.AlertSource{Kind: "grafana", Place: "https://grafana.example.com"}, "", "../admin", ""},
		{model.AlertSource{Kind: "other", About: "mail"}, "acme", "1", ""},
	}
	for _, c := range cases {
		if got := alertLink(c.src, c.site, c.id, at); got != c.link {
			t.Errorf("%s %s = %q, want %q", c.src.Kind, c.id, got, c.link)
		}
	}
}

func TestAlertsAreReadAtMostOnceAnHour(t *testing.T) {
	f, agent := alerting(t)
	agent.answers = []answer{said(`{"connected": true, "complete": false, "partial": false, "alerts": []}`), said(alertsAnswer),
		said(strings.Replace(alertsAnswer, `"partial": false`, `"partial": true`, 1))}
	facts := settledAlerts(t, f)
	if !strings.Contains(facts.Errors.Detail, "stopped before") {
		t.Errorf("an incomplete read = %+v", facts.Errors)
	}

	// Also after a failure, and also on the owner's refresh, the hour is kept.
	f.clock = f.clock.Add(30 * time.Minute)
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	settledAlerts(t, f)
	if n := len(agent.requests()); n != 1 {
		t.Fatalf("%d reads within the hour", n)
	}
	f.clock = f.clock.Add(30 * time.Minute)
	facts = settledAlerts(t, f)
	if len(facts.Errors.Groups) != 3 || facts.Errors.Error != "" {
		t.Fatalf("after an hour = %+v", facts.Errors)
	}

	// A read cut at the page limit is shown, and says so.
	f.clock = f.clock.Add(time.Hour)
	facts = settledAlerts(t, f)
	if !facts.Errors.Partial || len(facts.Errors.Groups) != 3 {
		t.Errorf("a partial read = %+v", facts.Errors)
	}
}

func TestABadAlertsAnswerKeepsTheLastRead(t *testing.T) {
	f, agent := alerting(t)
	agent.answers = []answer{said(alertsAnswer), said("No alerts channel found.")}
	settledAlerts(t, f)
	f.clock = f.clock.Add(time.Hour)
	facts := settledAlerts(t, f)
	if len(facts.Errors.Groups) != 3 || !strings.Contains(facts.Errors.Detail, "agreed shape") {
		t.Errorf("errors = %+v", facts.Errors)
	}
	if c := capability(facts, "errors"); c.State != model.CapNeeds {
		t.Errorf("errors capability = %+v", c)
	}

	// Naming another place forgets what was read from the old one.
	old := alertsID(f, 0)
	sources(t, f, model.AlertSource{Kind: "chat", Place: "#incidents"})
	if len(f.fed(old).Data) != 0 || alertsID(f, 0) == old {
		t.Error("alerts of the old place are still kept")
	}
}

func TestWithoutAPlaceOrAConnectorNoAlertsAreRead(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	facts := f.Facts()
	if len(facts.Errors.Groups) != 0 || len(facts.Settings.AlertSources) != 0 {
		t.Error("alerts were read though no place is named")
	}
	if c := capability(facts, "errors"); c.Text != "No source set" || c.Link != "#/settings/connections?at=errors" {
		t.Errorf("errors capability = %+v", c)
	}
	sources(t, f, model.AlertSource{Kind: "chat", Place: "#alerts"}, model.AlertSource{Kind: "pagerduty"})
	facts = settledAlerts(t, f)
	if len(readsOf(agent, "Linear")) != 0 || facts.Errors.Error != "#alerts: not connected · PagerDuty: not connected" ||
		!strings.Contains(facts.Errors.Detail, "#alerts: No team chat is connected in Claude Code yet.") ||
		!strings.Contains(facts.Errors.Detail, "PagerDuty: PagerDuty isn't connected in Claude Code yet.") || strings.Contains(facts.Errors.Detail, "http") {
		t.Errorf("errors = %+v", facts.Errors)
	}
	if c := capability(facts, "errors"); c.State != model.CapNeeds || strings.Contains(c.Text, "claude mcp") {
		t.Errorf("errors capability = %+v", c)
	}
	// Each source's note stands beside it in Settings, under its own id.
	notes := facts.Setup.SourceNotes
	if len(notes) != 2 {
		t.Fatalf("source notes = %+v", notes)
	}
	for _, src := range facts.Settings.AlertSources {
		n := notes[src.ID]
		short(t, n)
		if n.Link != ClaudeConnectors || n.Broken {
			t.Errorf("%s: note = %+v", src.ID, n)
		}
	}
	// A connector the owner named that is not there is broken.
	sources(t, f, model.AlertSource{Kind: "sentry", Connector: "errors-prod"})
	facts = settledAlerts(t, f)
	if n := facts.Setup.SourceNotes[facts.Settings.AlertSources[0].ID]; n != (model.Note{Text: "errors-prod: no such connector", Detail: "Claude Code has no connector named errors-prod.", Broken: true}) {
		t.Errorf("a named connector that is missing: %+v", n)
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
