// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// botPosts are alerts as bots post them in a chat channel, written out by
// the agent: made up, as each bot words them. Each is on 1 March 2026.
var botPosts = []struct {
	bot, signature, message, stack string
	where, service, env            string
	count                          int
	first, last                    string
}{
	{bot: "Sentry", signature: "TypeError: Cannot read properties of undefined (reading 'total')",
		message: "TypeError: Cannot read properties of undefined (reading 'total')\n*Project:* shop-web\n*Environment:* production\n*Culprit:* src/cart/summary.ts in renderTotal\nEvents: 1,204 · First Seen: 2026-02-27T08:00:00Z · Last Seen: 2026-03-01T09:59:00Z\n<https://example.invalid/issues/1|View on Sentry>",
		where:   "src/cart/summary.ts in renderTotal", service: "shop-web", env: "production", count: 1204, first: "2026-02-27T08:00:00Z", last: "2026-03-01T09:59:00Z"},
	{bot: "Datadog", signature: "KeyError: 'sku'",
		message: "[Triggered] Error rate on checkout-api is above 5%\nKeyError: 'sku'\nResource Name: POST /orders\nTags: env:staging, service:checkout-api, team:payments",
		where:   "POST /orders", service: "checkout-api", env: "staging"},
	{bot: "PagerDuty", signature: "TimeoutError: upstream ledger did not answer",
		message: "*Triggered*: TimeoutError: upstream ledger did not answer\n*Service:* Ledger Sync\n*Urgency:* high\n*Triggered at:* 2026-03-01 09:30:00 UTC",
		stack:   "Traceback (most recent call last):\n  File \"ledger/main.py\", line 12, in run\n  File \"ledger/sync.py\", line 88, in pull\nTimeoutError: upstream ledger did not answer",
		where:   "ledger/sync.py:88 in pull", service: "Ledger Sync", first: "2026-03-01T09:30:00Z"},
	{bot: "Grafana", signature: "panic: index out of range [3] with length 3",
		message: "[FIRING:1] HighErrorRate\nLabels:\n - alertname = HighErrorRate\n - service = search\n - env = prod\n - location = indexer/merge.go:214\nAnnotations:\n - summary = panic: index out of range [3] with length 3",
		where:   "indexer/merge.go:214", service: "search", env: "prod"},
	{bot: "Google Cloud", signature: "Error: template not found: invoice.html",
		message: "Error Reporting: a new error in invoice-worker\nError: template not found: invoice.html\nresource.labels.service_name: invoice-worker\nlabels.environment: prod-eu\nsourceLocation: worker/render.go:57\nCount: 3",
		where:   "worker/render.go:57", service: "invoice-worker", env: "prod-eu", count: 3},
	{bot: "a script", signature: "nightly export failed: disk full",
		message: "nightly export failed: disk full\nwhere: jobs/nightly.rb:12\nservice: reports\nenv: qa",
		where:   "jobs/nightly.rb:12", service: "reports", env: "qa"},
}

// chatAlerts is the agent's answer for alerts read in a chat.
func chatAlerts(t *testing.T, alerts ...map[string]any) []byte {
	t.Helper()
	answer, err := json.Marshal(map[string]any{"connected": true, "team_domain": "acme", "complete": true, "partial": false, "alerts": alerts})
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func keptGroups(t *testing.T, src model.AlertSource, answer []byte) []model.ErrorGroup {
	t.Helper()
	kept, err := keepAlerted(src, time.Unix(1772366400, 0).UTC())(answer, nil)
	if err != nil {
		t.Fatal(err)
	}
	var a alerted
	if err := json.Unmarshal(kept, &a); err != nil || a.Shape != alertsShape {
		t.Fatalf("kept %s, %v", kept, err)
	}
	return a.Groups
}

func TestEveryBotsAlertInAChatComesWithItsDetails(t *testing.T) {
	src := model.AlertSource{Kind: "chat", Place: "#alerts"}
	var alerts []map[string]any
	for i, p := range botPosts {
		alerts = append(alerts, map[string]any{"ts": "17723600" + string(rune('0'+i)) + "0.000100", "channel_id": "C0ALERTS1",
			"title": p.bot + " says it failed", "signature": p.signature, "message": p.message, "stack": p.stack})
	}
	groups := keptGroups(t, src, chatAlerts(t, alerts...))
	if len(groups) != len(botPosts) {
		t.Fatalf("%d groups", len(groups))
	}
	byTitle := map[string]model.ErrorGroup{}
	for _, g := range groups {
		byTitle[g.Title] = g
	}
	for i, p := range botPosts {
		g := byTitle[p.bot+" says it failed"]
		d := g.Detail
		if d == nil {
			t.Errorf("%s: no details", p.bot)
			continue
		}
		if !strings.Contains(d.Message, p.signature) || d.Where != p.where || d.Service != p.service || d.Environment != p.env || d.Count != p.count {
			t.Errorf("%s: details %+v", p.bot, d)
		}
		if at := func(x *time.Time) string {
			if x == nil {
				return ""
			}
			return x.Format(time.RFC3339)
		}; at(d.FirstSeen) != p.first || at(d.LastSeen) != p.last {
			t.Errorf("%s: seen %s to %s", p.bot, at(d.FirstSeen), at(d.LastSeen))
		}
		// Open in the source is the chat message itself.
		ts := "17723600" + string(rune('0'+i)) + "0000100"
		if g.Source != "#alerts" || len(g.Alerts) != 1 || g.Alerts[0].Link != "https://acme.slack.com/archives/C0ALERTS1/p"+ts {
			t.Errorf("%s: from %q, alerts %+v", p.bot, g.Source, g.Alerts)
		}
	}
}

func TestWhatTheAgentSaidComesBeforeWhatTheBotPosted(t *testing.T) {
	groups := keptGroups(t, model.AlertSource{Kind: "chat", Place: "#alerts"}, chatAlerts(t, map[string]any{
		"ts": "1772360000.000100", "channel_id": "C0ALERTS1", "title": "Search is down", "signature": "panic: boom",
		"message": "panic: boom\nservice: search-old", "service": "search", "where": "main.go:1"}))
	if d := groups[0].Detail; d == nil || d.Service != "search" || d.Where != "main.go:1" || d.Message != "panic: boom\nservice: search-old" {
		t.Errorf("details = %+v", d)
	}
}

func TestAnOlderAlertsMessageFillsANewerOneWithout(t *testing.T) {
	groups := keptGroups(t, model.AlertSource{Kind: "chat", Place: "#alerts"}, chatAlerts(t,
		map[string]any{"ts": "1772360000.000100", "channel_id": "C0ALERTS1", "title": "Invoices fail", "signature": "ValueError: address missing"},
		map[string]any{"ts": "1772350000.000100", "channel_id": "C0ALERTS1", "title": "Invoices fail", "signature": "ValueError: address missing",
			"message": "ValueError: address missing\nService: billing\nEnvironment: production"}))
	d := groups[0].Detail
	if len(groups) != 1 || d == nil || !strings.Contains(d.Message, "Service: billing") || d.Service != "billing" || d.Environment != "production" {
		t.Errorf("details = %+v", d)
	}
	// with no message from any alert, the error line is the message
	groups = keptGroups(t, model.AlertSource{Kind: "chat", Place: "#alerts"}, chatAlerts(t,
		map[string]any{"ts": "1772360000.000100", "channel_id": "C0ALERTS1", "title": "Invoices fail", "signature": "ValueError: address missing"}))
	if d := groups[0].Detail; d == nil || d.Message != "ValueError: address missing" {
		t.Errorf("details = %+v", d)
	}
}

func TestAnEmptyOlderDetailIsReplaced(t *testing.T) {
	fresh := &model.ErrorDetail{Message: "panic: boom", Service: "search"}
	for _, d := range []*model.ErrorDetail{mergeDetail(fresh, &model.ErrorDetail{}), mergeDetail(&model.ErrorDetail{}, fresh), mergeDetail(nil, fresh)} {
		if d == nil || *d != *fresh {
			t.Errorf("merged = %+v", d)
		}
	}
	if d := mergeDetail(&model.ErrorDetail{}, nil); d != nil {
		t.Errorf("nothing merged = %+v", d)
	}
}

func TestAReadKeptWithoutDetailsIsReadAgainAtOnce(t *testing.T) {
	f, agent := alerting(t)
	now := f.clock
	old, _ := json.Marshal(alerted{Groups: []model.ErrorGroup{{ID: fingerprint("ValueError: address missing"), Title: "Invoices fail",
		Alerts: []model.Alert{{Time: now.Add(-time.Hour), Link: "https://acme.slack.com/archives/C0ALERTS1/p1772362800000100"}}}}})
	f.saveFed(alertsID(f, 0), fed{At: &now, Tried: &now, Data: old})
	agent.answers = []answer{said(string(chatAlerts(t, map[string]any{"ts": "1772362800.000100", "channel_id": "C0ALERTS1", "title": "Invoices fail",
		"signature": "ValueError: address missing", "message": "ValueError: address missing\nService: billing"})))}

	facts := settledAlerts(t, f)
	reads := agent.requests()
	if len(reads) != 1 {
		t.Fatalf("%d reads", len(reads))
	}
	if p := reads[0].Prompt; !strings.Contains(p, "attachments, blocks and fields") || !strings.Contains(p, "thread") || strings.Contains(p, "newest alert of each error only") {
		t.Errorf("the chat was not asked for every alert in full: %s", p)
	}
	g := facts.Errors.Groups
	if len(g) != 1 || g[0].Detail == nil || g[0].Detail.Service != "billing" || g[0].Source != "#alerts" ||
		g[0].Alerts[0].Link != "https://acme.slack.com/archives/C0ALERTS1/p1772362800000100" {
		t.Fatalf("groups = %+v", g)
	}
	// once read in the present shape, the hour counts again
	settledAlerts(t, f)
	if n := len(agent.requests()); n != 1 {
		t.Errorf("%d reads", n)
	}
}
