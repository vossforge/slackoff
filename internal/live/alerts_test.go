// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"slices"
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

func TestAlertsAreGroupedIntoOneRowPerErrorWithItsDays(t *testing.T) {
	f, agent := alerting(t)
	agent.answers = []answer{said(alertsAnswer)}
	facts := settledAlerts(t, f)

	r := agent.requests()[0]
	if !strings.Contains(r.Prompt, `"#alerts"`) || r.Timeout != alertsTimeout || len(r.Connectors) != 1 || len(r.Commands) != 0 {
		t.Errorf("asked %+v", r)
	}
	g := facts.Errors.Groups
	if len(g) != 2 {
		t.Fatalf("groups = %+v", g)
	}
	webhook := g[0]
	if webhook.Title != "Payment webhook times out" || len(webhook.Alerts) != 3 || webhook.Reacted || webhook.ID != fingerprint("TimeoutError: webhook 7f3a9c21e4 took 30012ms at 2026-03-01T10:13:20Z") {
		t.Errorf("the webhook's row = %+v", webhook)
	}
	if webhook.Alerts[0].Link != "https://acme.slack.com/archives/C0ALERTS1/p1772360000000100" || webhook.Alerts[0].Time != time.Unix(1772360000, 0).UTC() {
		t.Errorf("alert = %+v", webhook.Alerts[0])
	}
	if !slices.Equal(webhook.Days, []model.ErrorDay{{Day: "2026-03-01", Count: 2}, {Day: "2026-02-28", Count: 1}}) || webhook.Text != "3 alerts on 2 days, the last on 1 March." {
		t.Errorf("the webhook's days = %+v, %q", webhook.Days, webhook.Text)
	}
	if webhook.Source != "#alerts" || webhook.Detail == nil || !strings.Contains(webhook.Detail.Message, "TimeoutError: webhook 7f3a9c21e4") {
		t.Errorf("the webhook's details = %q, %+v", webhook.Source, webhook.Detail)
	}
	if g[1].Title != "Database connections run out" || !g[1].Reacted || len(g[1].Alerts) != 1 || g[1].Text != "One alert on 1 March." {
		t.Errorf("second row = %+v", g[1])
	}
	if kept := string(f.fed(alertsID(f, 0)).Data); strings.Contains(kept, "evil") {
		t.Errorf("a written link was kept: %s", kept)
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
	if len(g) != 3 {
		t.Fatalf("groups = %+v", g)
	}
	webhook := g[0]
	if len(webhook.Alerts) != 4 || webhook.Title != "Webhook to the payment provider times out" || webhook.Alerts[0].Link != "https://acme.sentry.io/issues/4501/" || webhook.Source != "#alerts, Sentry (acme/backend)" {
		t.Errorf("the webhook's row, from both sources = %+v", webhook)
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
	if len(f.fed(id).Data) != 0 || len(f.Facts().Errors.Groups) != 2 {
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
	if len(facts.Errors.Groups) != 2 || facts.Errors.Error != "" {
		t.Fatalf("after an hour = %+v", facts.Errors)
	}

	// A read cut at the page limit is shown, and says so.
	f.clock = f.clock.Add(time.Hour)
	facts = settledAlerts(t, f)
	if !facts.Errors.Partial || len(facts.Errors.Groups) != 2 {
		t.Errorf("a partial read = %+v", facts.Errors)
	}
}

func TestABadAlertsAnswerKeepsTheLastRead(t *testing.T) {
	f, agent := alerting(t)
	bad := said("No alerts channel found.")
	agent.answers = []answer{said(alertsAnswer), bad, bad, bad}
	settledAlerts(t, f)
	f.clock = f.clock.Add(time.Hour)
	facts := settledAlerts(t, f)
	if len(facts.Errors.Groups) != 2 || facts.Errors.Error != "" || facts.Errors.Detail != "" {
		t.Errorf("one bad answer was told: %+v", facts.Errors)
	}
	for range warnAfter - 1 {
		f.clock = f.clock.Add(time.Hour)
		facts = settledAlerts(t, f)
	}
	if n := len(agent.requests()); n != 1+warnAfter {
		t.Fatalf("%d reads", n)
	}
	if len(facts.Errors.Groups) != 2 || !strings.Contains(facts.Errors.Detail, "agreed shape") {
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

// An error the source shows as acknowledged, resolved or assigned is one
// somebody took, though nobody reacted to it in the chat; the card's fold
// has what the source told of it, and the stack of its newest event.
func TestAnErrorSomebodyTookIsNotOpenAndItsDetailsAreKept(t *testing.T) {
	f, agent, _ := withConnectors(t, "sentry")
	agent.answers = []answer{said(`{"connected": true, "complete": true, "partial": false, "site": "",
	 "alerts": [
	  {"id": "4601", "time": "2026-03-01T11:00:00Z", "title": "Invoice creation failed for missing customer address", "signature": "ValueError: missing customer address", "status": "unresolved",
	   "message": "ValueError: missing customer address\u0007 for invoice 812", "stack": "app/invoice.py:40 in build\napp/invoice.py:42 in create", "where": "app/invoice.py:42",
	   "service": "billing", "environment": "production", "first_seen": "2026-02-20T09:00:00Z", "last_seen": "2026-03-01T11:00:00Z", "count": 17},
	  {"id": "4602", "time": "2026-03-01T10:00:00Z", "title": "Cache is cold", "signature": "CacheMiss", "status": "Acknowledged"},
	  {"id": "4603", "time": "2026-03-01T09:00:00Z", "title": "Disk is slow", "signature": "SlowDisk", "status": "unresolved", "assigned": true},
	  {"id": "4604", "time": "2026-03-01T08:00:00Z", "title": "Queue is long", "signature": "", "status": "unresolved"}
	 ]}`)}
	sources(t, f, model.AlertSource{Kind: "sentry", Place: "acme/backend"})
	facts := settledAlerts(t, f)
	if p := readsOf(agent, "sentry")[0].Prompt; !strings.Contains(p, "latest event") || !strings.Contains(p, `"stack"`) || !strings.Contains(p, `"assigned"`) {
		t.Errorf("Sentry was not asked for the details: %s", p)
	}
	byTitle := map[string]model.ErrorGroup{}
	for _, g := range facts.Errors.Groups {
		byTitle[g.Title] = g
	}
	invoice := byTitle["Invoice creation failed for missing customer address"]
	d := invoice.Detail
	if invoice.Reacted || d == nil || d.Message != "ValueError: missing customer address for invoice 812" || d.Stack != "app/invoice.py:40 in build\napp/invoice.py:42 in create" ||
		d.Where != "app/invoice.py:42" || d.Service != "billing" || d.Environment != "production" || d.Count != 17 ||
		d.FirstSeen == nil || !d.FirstSeen.Equal(time.Date(2026, 2, 20, 9, 0, 0, 0, time.UTC)) || d.LastSeen == nil || invoice.Source != "Sentry (acme/backend)" {
		t.Errorf("the invoice error = %+v, details %+v", invoice, d)
	}
	if !byTitle["Cache is cold"].Reacted || !byTitle["Disk is slow"].Reacted {
		t.Errorf("an acknowledged or assigned error is open: %+v", facts.Errors.Groups)
	}
	if q := byTitle["Queue is long"]; q.Reacted || q.Detail != nil {
		t.Errorf("an error the source told nothing of = %+v", q)
	}
	for status, want := range map[string]bool{"resolved": true, "ignored": true, "ack": true, " Snoozed ": true, "unresolved": false, "": false, "triggered": false} {
		if handled(status, false) != want {
			t.Errorf("%q handled = %v", status, !want)
		}
	}
	if !handled("", true) {
		t.Error("an assigned error is not handled")
	}
}

// "Fine" stays on an error by its fingerprint for good, also when it comes
// again and also when it was set while errors were one row per day; "on it"
// lasts only until the error comes again.
func TestTheFineMarkStaysOnTheErrorAndOnItEndsWhenItComesAgain(t *testing.T) {
	f, agent := alerting(t)
	later := strings.NewReplacer("1772360000.000100", "1772370000.000100", "1772355000.000100", "1772369000.000100").Replace(alertsAnswer)
	agent.answers = []answer{said(alertsAnswer), said(later)}
	g := settledAlerts(t, f).Errors.Groups
	webhook, db := g[0].ID, g[1].ID
	if err := f.do(t, action.Action{Type: "error.mark", ID: webhook, Mark: "fine"}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "error.mark", ID: db, Mark: "on_it"}); err != nil {
		t.Fatal(err)
	}
	marks := map[string]string{}
	for _, g := range f.Facts().Errors.Groups {
		marks[g.ID] = g.Mark
	}
	if marks[webhook] != "fine" || marks[db] != "on_it" {
		t.Fatalf("marks = %v", marks)
	}

	f.clock = f.clock.Add(time.Hour)
	marks = map[string]string{}
	for _, g := range settledAlerts(t, f).Errors.Groups {
		marks[g.ID] = g.Mark
	}
	if marks[webhook] != "fine" || marks[db] != "" {
		t.Errorf("after both came again: %v", marks)
	}

	// A mark from the days of one row per day counts for the error.
	_ = f.o.Store.SetMeta(metaErrorMarks, `{"2026-02-27-`+db+`": {"mark": "checked", "at": "2026-02-27T10:00:00Z"}, "2026-03-01-`+db+`": {"mark": "fine", "at": "2026-03-01T10:00:00Z"}}`)
	for _, g := range f.Facts().Errors.Groups {
		if g.ID == db && g.Mark != "fine" {
			t.Errorf("an old day's mark = %+v", g)
		}
	}
}

// A time ahead of now is a local time read as UTC: it is read as now, not
// dropped, and an "on it" made now holds. The same error coming again soon
// after the mark, while the owner looks into it, does not take it away.
func TestAnAlertFromAheadIsReadAsNowAndOnItHoldsWhileTheErrorKeepsComing(t *testing.T) {
	f, agent := alerting(t)
	ahead := strings.Replace(alertsAnswer, "1772355000.000100", "1772373600.000100", 1) // 14:00, two hours ahead
	soon := strings.Replace(alertsAnswer, "1772355000.000100", "1772370000.000100", 1)  // 13:00
	agent.answers = []answer{said(ahead), said(soon)}
	var db model.ErrorGroup
	for _, g := range settledAlerts(t, f).Errors.Groups {
		if g.Title == "Database connections run out" {
			db = g
		}
	}
	if len(db.Alerts) != 1 || !db.Alerts[0].Time.Equal(f.clock) {
		t.Fatalf("the alert from ahead: %+v", db)
	}
	f.clock = f.clock.Add(50 * time.Minute)
	if err := f.do(t, action.Action{Type: "error.mark", ID: db.ID, Mark: "on_it"}); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(10 * time.Minute)
	for _, g := range settledAlerts(t, f).Errors.Groups {
		if g.ID == db.ID && g.Mark != "on_it" {
			t.Errorf("the error came again ten minutes after the mark: %+v", g)
		}
	}
}

func TestClampAlertsReadsTimesAheadAsNow(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	g := []model.ErrorGroup{{Alerts: []model.Alert{{Time: now.Add(3 * time.Hour)}, {Time: now.Add(-time.Hour)}}}}
	clampAlerts(g, now)
	if !g[0].Alerts[0].Time.Equal(now) || !g[0].Alerts[1].Time.Equal(now.Add(-time.Hour)) {
		t.Errorf("clamped: %+v", g[0].Alerts)
	}
}
