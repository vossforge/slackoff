// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// This file reads the alerts from the place the owner named (a channel of
// the team chat) through the chosen agent's chat connector, and groups them
// into errors: one row per error, its days inside. The agent sorts out what is an
// alert and hands back each alert's ids, a short title and the error line;
// the app groups by that line with ids, numbers and times taken out, keeps
// only a fingerprint of it, and builds the links from the ids.

const (
	// AlertsEvery is how often the alerts are read at most, also after a
	// read that failed.
	AlertsEvery = time.Hour
	// AlertDays is how far back alerts are read.
	AlertDays = 7
	// alertPages and alertPage bound one read: pages of messages.
	alertPages, alertPage = 16, 25

	alertsTimeout = 300 * time.Second
)

// sourceFeed is the read of one alert source.
func sourceFeed(src model.AlertSource) feed {
	k := alertKindOf(src.Kind)
	f := feed{id: feedAlerts + ":" + src.ID, what: k.what, timeout: alertsTimeout, words: k.words, plug: k.plug, connector: src.Connector, about: src.About}
	if src.Kind == "gcp" {
		f.command = gcloudRead
	}
	return f
}

// sourceName is an alert source in a few words, for the owner.
func sourceName(src model.AlertSource) string {
	switch src.Kind {
	case "chat":
		return src.Place
	case "grafana":
		return "Grafana at " + strings.TrimPrefix(src.Place, "https://")
	case "gcp":
		return "Cloud Logging of " + src.Place
	case "other":
		return "“" + cut(src.About, 60) + "”"
	}
	name := alertKindOf(src.Kind).name
	if src.Place != "" {
		return name + " (" + src.Place + ")"
	}
	return name
}

// sourceID is the id of an alert source: what it is, so another place is
// another source with reads of its own.
func sourceID(src model.AlertSource) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{src.Kind, src.Place, src.Filter, src.Connector, src.About}, "\x00")))
	return "s" + hex.EncodeToString(sum[:5])
}

// readsSettings brings settings saved by an older version to the present
// shape, and gives the alert sources their ids.
func readsSettings(s model.Settings) model.Settings {
	switch s.Tracker {
	case "agent":
		s.Tracker = "other"
	case "":
		s.Tracker = "none"
	}
	if s.TrackerEvery != -1 && s.TrackerEvery != 0 && s.TrackerEvery != 2 && s.TrackerEvery != 5 && s.TrackerEvery != 15 && s.TrackerEvery != 30 && s.TrackerEvery != 60 {
		s.TrackerEvery = 0
	}
	if place := strings.TrimSpace(s.ErrorsFrom); place != "" && s.AlertSources == nil {
		s.AlertSources = []model.AlertSource{{Kind: "chat", Place: place}}
	}
	s.ErrorsFrom = ""
	out := []model.AlertSource{}
	seen := map[string]bool{}
	for _, src := range s.AlertSources {
		src.ID = sourceID(src)
		if !seen[src.ID] {
			seen[src.ID] = true
			out = append(out, src)
		}
	}
	s.AlertSources = out
	return s
}

// forgetSources forgets what was read from alert sources that are gone.
func (l *Live) forgetSources(before, after []model.AlertSource) {
	kept := map[string]bool{}
	for _, src := range after {
		kept[src.ID] = true
	}
	for _, src := range before {
		if !kept[src.ID] {
			l.forgetFeed(feedAlerts + ":" + src.ID)
		}
	}
	l.forgetFeed(feedAlerts) // the one place of older versions
}

// alerted is what is kept of one read of the alerts.
type alerted struct {
	// Shape is alertsShape for a read kept by this version; a read kept
	// before the details were asked for has none.
	Shape   int                `json:"shape,omitempty"`
	Partial bool               `json:"partial,omitempty"`
	Groups  []model.ErrorGroup `json:"groups"`
}

const readRules = `Read the messages of the last %d days there, newest first, in pages of %d, and at most %d pages. Only alerts count: messages written by people are not alerts.`

func alertsPrompt(src model.AlertSource) func([]string) string {
	return func(use []string) string {
		through := "through the connector " + strings.Join(use, ", ")
		if len(use) == 0 && src.Kind == "gcp" {
			through = fmt.Sprintf("with the command %s and nothing else, as in: %s %q --project=%s --freshness=%dd --order=desc --limit=%d --format=json",
				gcloudRead, gcloudRead, gcpFilter(src), src.Place, AlertDays, alertPages*alertPage)
		}
		if src.Kind == "chat" {
			return fmt.Sprintf(`Read the alerts posted in %q of the owner's team chat, %s.

`+readRules+`

A search shows only a preview of a message, and alert bots (Sentry, Datadog, PagerDuty, Grafana, Google Cloud and the like) put most of what they say in attachments, blocks and fields. So open every alert itself with the tool that reads the channel's history or one message, and read the replies in its thread too.

Answer with one JSON object of this shape:
{"connected": true,
 "team_domain": "the workspace's domain as in its links (acme for acme.slack.com)",
 "complete": true when you reached messages %d days old or the start of the channel, false when the read stopped early for another reason than the page limit,
 "partial": true when you stopped at the page limit,
 "alerts": [{"ts": "the alert message's own ts exactly as the chat gives it, not a reply's",
   "channel_id": "the channel's id exactly as the chat gives it",
   "title": "what failed, in your own words, 12 words at most, without ids, numbers or names of customers",
   "signature": "the alert's error line (the exception or error message), as written",
   "reacted": true when the alert has a reaction or a reply from a person,
`+reactionFields("emoji or reply")+detailFields(`the alert's full text as posted: its text, the text of its attachments and blocks, and each of its fields as one line \"Name: value\" (such as Service: api), for every alert`, "a stack trace in the alert or its thread, as written, for every alert")+`}]}`, src.Place, through, AlertDays, alertPage, alertPages, AlertDays)
		}
		what, id, site, reacted, stack := alertWords(src)
		return fmt.Sprintf(`Read %s, %s.

Read what happened in the last %d days, newest first, in pages of %d, and at most %d pages.

Answer with one JSON object of this shape:
{"connected": true,
 "site": %s,
 "complete": true when you got through the last %d days, false when the read stopped early for another reason than the page limit,
 "partial": true when you stopped at the page limit,
 "alerts": [{"id": %s,
   "time": "when it happened, as 2026-03-01T12:00:00Z",
   "title": "what failed, in your own words, 12 words at most, without ids, numbers or names of customers",
   "signature": "the error line (the exception or error message), as written",
   "reacted": %s,
   "status": "the state the source gives it (such as unresolved, triggered, acknowledged, resolved, ignored, muted), or empty",
   "assigned": true when the source shows it assigned to someone, otherwise false,
`+reactionFields("acknowledged, assigned, resolved or commented")+detailFields("the full error message as the source gives it, for the newest alert of each error only, else empty", stack+", as written, for the newest alert of each error only, else empty")+`}]}`, what, through, AlertDays, alertPage, alertPages, site, AlertDays, id, reacted)
	}
}

// detailFields asks for what the source says of an error, for the owner to
// read on a tap. A source that groups the errors itself gives the message
// of the newest alert of each only, so the answer stays small; a chat does
// not group them, so there every alert carries its own.
func detailFields(message, stack string) string {
	return `   "message": "` + message + `",
   "stack": "` + stack + `",
   "where": "where it happened: file and line, or the function, or empty",
   "service": "the service or project it happened in, or empty",
   "environment": "the environment it happened in (such as production), or empty",
   "first_seen": "when the source first saw this error, as 2026-03-01T12:00:00Z, or empty",
   "last_seen": "when the source last saw this error, as 2026-03-01T12:00:00Z, or empty",
   "count": how many times the source counted this error, or 0`
}

// reactionFields asks who reacted last to an alert, and how: one of kinds.
func reactionFields(kinds string) string {
	return `   "reacted_by": "the display name of the person who reacted last, as the source shows it, or empty",
   "reaction": "how that person reacted: ` + kinds + `, or empty",
   "emoji": "the emoji's name as :name: when the reaction is an emoji, else empty",
   "reacted_by_me": true when that person is the one the connector is signed in as, otherwise false,
`
}

// reactionKinds are the ways of taking an error, as said on the pages.
var reactionKinds = map[string][2]string{ // with a name, without one
	"reply":        {"%s replied", "Replied"},
	"acknowledged": {"%s acknowledged", "Acknowledged"},
	"assigned":     {"%s took it", "Assigned"},
	"resolved":     {"%s resolved it", "Resolved"},
	"commented":    {"%s commented", "Commented"},
}

var emojiName = regexp.MustCompile(`^:[a-z0-9_+'\-]{1,50}:$`)

// errorReaction checks what the source said of a reaction; nil when it
// said nothing the pages can show.
func errorReaction(by, kind, emoji string, mine bool) *model.ErrorReaction {
	r := model.ErrorReaction{By: oneLine(strings.Trim(by, " @"), 60), Kind: strings.ToLower(strings.TrimSpace(kind)), Mine: mine}
	if e := strings.ToLower(strings.TrimSpace(emoji)); e != "" {
		if !strings.HasPrefix(e, ":") {
			e = ":" + strings.Trim(e, ":") + ":"
		}
		if emojiName.MatchString(e) {
			r.Emoji = e
		}
	}
	if r.Kind == "comment" || r.Kind == "note" {
		r.Kind = "commented"
	}
	if r.Kind == "reaction" || r.Emoji != "" && r.Kind == "" {
		r.Kind = "emoji"
	}
	words, known := reactionKinds[r.Kind]
	switch {
	case r.Kind == "emoji" && r.Emoji == "":
		r.Kind = ""
	case r.Kind != "emoji" && !known:
		r.Kind, r.Emoji = "", ""
	case r.Kind != "emoji":
		r.Emoji = ""
	}
	switch {
	case r.Kind == "" && r.By == "":
		return nil
	case r.Mine:
		r.Text = "You reacted"
	case r.Kind == "emoji" && r.By != "":
		r.Text = r.By + " · " + r.Emoji
	case r.Kind == "emoji":
		r.Text = r.Emoji
	case r.Kind == "":
		r.Text = r.By + " reacted"
	case r.By != "":
		r.Text = fmt.Sprintf(words[0], r.By)
	default:
		r.Text = words[1]
	}
	return &r
}

// gcpFilter is what is read of Cloud Logging: errors, and the owner's filter.
func gcpFilter(src model.AlertSource) string {
	if f := strings.TrimSpace(src.Filter); f != "" {
		return "severity>=ERROR AND (" + f + ")"
	}
	return "severity>=ERROR"
}

// alertWords say, for one kind of source, what is read and what the
// answer's fields hold.
func alertWords(src model.AlertSource) (what, id, site, reacted, stack string) {
	site, stack = `""`, "the stack trace, or empty"
	switch src.Kind {
	case "sentry":
		org, project, _ := strings.Cut(src.Place, "/")
		what = fmt.Sprintf("the Sentry issues of the organization %q", org)
		if project != "" {
			what += fmt.Sprintf(" in the project %q", project)
		}
		what += " that had events, one alert for each issue, at the time of its last event"
		id = `"the issue's numeric id exactly as Sentry gives it"`
		reacted = `true when the issue is assigned, resolved, ignored or has a comment`
		stack = "the stack trace of the issue's latest event (read that event), frames as file:line in function, the innermost last"
	case "pagerduty":
		what = "the PagerDuty incidents"
		if src.Place != "" {
			what += fmt.Sprintf(" of the service %q", src.Place)
		}
		what += ", one alert for each incident, at the time it was triggered"
		id = `"the incident's id exactly as PagerDuty gives it (such as Q1ABC2DEF3GHI)"`
		site = `"the account's subdomain as in its links (acme for acme.pagerduty.com)"`
		reacted = `true when the incident was acknowledged, resolved or has a note`
		stack = "the details of the incident's alerts (their body), or empty"
	case "datadog":
		what = "the Datadog monitors that went into alert"
		if src.Place != "" {
			what += fmt.Sprintf(", those matching %q", src.Place)
		}
		what += ", one alert for each time a monitor triggered"
		id = `"the monitor's numeric id"`
		site = `"the Datadog site as in its links (datadoghq.com, us3.datadoghq.com, us5.datadoghq.com, datadoghq.eu, ap1.datadoghq.com or ddog-gov.com)"`
		reacted = `true when the alert was acknowledged, muted, resolved or has a comment`
		stack = "the monitor's message and the event's details, or empty"
	case "grafana":
		what = fmt.Sprintf("the alerts that fired in the Grafana at %s, one alert for each time a rule fired", src.Place)
		id = `"the alert rule's uid"`
		reacted = `true when the alert was silenced, acknowledged or resolved by a person`
		stack = "the alert's annotations (summary, description) and labels, or empty"
	case "gcp":
		what = fmt.Sprintf("the Cloud Logging entries of the Google Cloud project %q matching the filter %s, one alert for each entry", src.Place, gcpFilter(src))
		id = `"the entry's insertId"`
		reacted = `false`
		stack = "the entry's stack trace or its whole textPayload or jsonPayload, or empty"
	default:
		what = fmt.Sprintf("the errors the owner describes so: %q, one alert for each time an error happened", src.About)
		id = `"the error's id where it has one, or empty"`
		reacted = `true when a person reacted to it (acknowledged, assigned, resolved or commented)`
	}
	return
}

// The ids and sites a link may be built from.
var (
	digits      = regexp.MustCompile(`^[0-9]{1,20}$`)
	incidentID  = regexp.MustCompile(`^[A-Z0-9]{5,20}$`)
	ruleUID     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	insertID    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	datadogApps = map[string]string{"datadoghq.com": "app.datadoghq.com", "us3.datadoghq.com": "us3.datadoghq.com", "us5.datadoghq.com": "us5.datadoghq.com",
		"datadoghq.eu": "app.datadoghq.eu", "ap1.datadoghq.com": "ap1.datadoghq.com", "ddog-gov.com": "app.ddog-gov.com"}
)

// alertLink builds the address of one alert from its id and what the owner
// named; never from a link the model wrote. Empty when it cannot.
func alertLink(src model.AlertSource, site, id string, at time.Time) string {
	switch src.Kind {
	case "sentry":
		org, _, _ := strings.Cut(src.Place, "/")
		if slug.MatchString(org) && digits.MatchString(id) {
			return "https://" + org + ".sentry.io/issues/" + id + "/"
		}
	case "pagerduty":
		if slug.MatchString(site) && incidentID.MatchString(id) {
			return "https://" + site + ".pagerduty.com/incidents/" + id
		}
	case "datadog":
		if host := datadogApps[site]; host != "" && digits.MatchString(id) {
			return "https://" + host + "/monitors/" + id
		}
	case "grafana":
		if strings.HasPrefix(src.Place, "https://") && ruleUID.MatchString(id) {
			return src.Place + "/alerting/grafana/" + id + "/view"
		}
	case "gcp":
		if insertID.MatchString(id) {
			span := at.Add(-5*time.Minute).Format(time.RFC3339) + "/" + at.Add(5*time.Minute).Format(time.RFC3339)
			return "https://console.cloud.google.com/logs/query;query=" + url.PathEscape(`insertId="`+id+`"`) + ";timeRange=" + url.PathEscape(span) + "?project=" + url.QueryEscape(src.Place)
		}
	}
	return ""
}

var (
	// What changes from one alert of the same error to the next.
	uuidish = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	stamp   = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[t ]\d{2}:\d{2}(:\d{2}(\.\d+)?)?(z|[+-]\d{2}:?\d{2})?`)
	hexish  = regexp.MustCompile(`\b(0x)?[0-9a-f]*\d[0-9a-f]*[a-f][0-9a-f]*\b|\b(0x)?[0-9a-f]*[a-f][0-9a-f]*\d[0-9a-f]*\b`)
	numbers = regexp.MustCompile(`\d+`)
)

// fingerprint is what alerts of the same error share: the error line with
// ids, times, hex and numbers taken out. Only its hash is kept.
func fingerprint(line string) string {
	s := strings.ToLower(oneLine(line, 2000))
	s = uuidish.ReplaceAllString(s, "#")
	s = stamp.ReplaceAllString(s, "#")
	s = hexish.ReplaceAllStringFunc(s, func(w string) string {
		if len(strings.TrimPrefix(w, "0x")) >= 6 {
			return "#"
		}
		return w
	})
	s = numbers.ReplaceAllString(s, "#")
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:6])
}

// keepAlerted checks the alerts' answer and groups them. A read that did
// not get through the days keeps the last one.
func keepAlerted(src model.AlertSource, now time.Time) func([]byte, json.RawMessage) (json.RawMessage, error) {
	return func(answer []byte, _ json.RawMessage) (json.RawMessage, error) {
		var got struct {
			Domain   string `json:"team_domain"`
			Site     string `json:"site"`
			Complete *bool  `json:"complete"`
			Partial  bool   `json:"partial"`
			Alerts   []struct {
				TS        string `json:"ts"`
				Channel   string `json:"channel_id"`
				ID        string `json:"id"`
				Time      string `json:"time"`
				Title     string `json:"title"`
				Signature string `json:"signature"`
				Reacted   bool   `json:"reacted"`
				By        string `json:"reacted_by"`
				How       string `json:"reaction"`
				Emoji     string `json:"emoji"`
				ByMe      bool   `json:"reacted_by_me"`
				Status    string `json:"status"`
				Assigned  bool   `json:"assigned"`
				Message   string `json:"message"`
				Stack     string `json:"stack"`
				Where     string `json:"where"`
				Service   string `json:"service"`
				Env       string `json:"environment"`
				FirstSeen string `json:"first_seen"`
				LastSeen  string `json:"last_seen"`
				Count     int    `json:"count"`
			} `json:"alerts"`
		}
		if err := json.Unmarshal(answer, &got); err != nil || got.Alerts == nil || got.Complete == nil {
			return nil, errors.New("the answer is not in the agreed shape")
		}
		if !*got.Complete && !got.Partial {
			return nil, errors.New("the read stopped before it got through the last " + strconv.Itoa(AlertDays) + " days")
		}
		domain := strings.ToLower(strings.TrimSpace(got.Domain))
		if !slackDomain.MatchString(domain) {
			domain = ""
		}
		site := strings.ToLower(strings.TrimSpace(got.Site))
		type one struct {
			at       time.Time
			link     string
			chat     string
			title    string
			reacted  bool
			reaction *model.ErrorReaction
			// signature is the alert's error line; detail, what the
			// source told of it beyond that line
			signature string
			detail    *model.ErrorDetail
		}
		groups := map[string][]one{}
		seen := map[string]bool{}
		since := now.Add(-AlertDays * 24 * time.Hour)
		for _, a := range got.Alerts {
			var o one
			var key string
			if src.Kind == "chat" {
				ts, ch := strings.TrimSpace(a.TS), strings.TrimSpace(a.Channel)
				if !slackTS.MatchString(ts) || !slackChannel.MatchString(ch) {
					continue
				}
				key, o.at, o.chat = ch+ts, tsTime(ts), ch+"/"+ts
				if domain != "" {
					o.link = slackLink(domain, ch, ts, "")
				}
			} else {
				at, err := time.Parse(time.RFC3339, strings.TrimSpace(a.Time))
				if err != nil {
					continue
				}
				id := strings.TrimSpace(a.ID)
				o.at = at.UTC()
				key = id + "@" + o.at.Format(time.RFC3339)
				o.link = alertLink(src, site, id, o.at)
			}
			o.title, o.reacted = words(oneLine(a.Title, 200), 12), a.Reacted || handled(a.Status, a.Assigned)
			o.reaction = errorReaction(a.By, a.How, a.Emoji, a.ByMe)
			o.reacted = o.reacted || o.reaction != nil
			if seen[key] || o.at.Before(since) || o.at.After(now.Add(maxAhead)) || o.title == "" || strings.TrimSpace(a.Signature) == "" {
				continue
			}
			seen[key] = true
			// A time from ahead is a local time read as UTC: it is now at
			// the latest, or it would outlast every mark made before it.
			o.at = notAfter(o.at, now)
			o.signature = a.Signature
			o.detail = errorDetail(a.Message, a.Stack, a.Where, a.Service, a.Env, a.FirstSeen, a.LastSeen, a.Count)
			if src.Kind == "chat" || src.Kind == "other" {
				// what a bot posted as fields fills what the answer left empty
				o.detail = mergeDetail(o.detail, botDetail(a.Message, a.Stack))
			}
			id := fingerprint(a.Signature) // the same error on any day is one group
			groups[id] = append(groups[id], o)
		}
		out := alerted{Shape: alertsShape, Partial: got.Partial, Groups: []model.ErrorGroup{}}
		for id, list := range groups {
			g := model.ErrorGroup{ID: id, Alerts: []model.Alert{}, Source: sourceName(src)}
			sort.SliceStable(list, func(a, b int) bool { return list[a].at.After(list[b].at) })
			for _, o := range list {
				g.Alerts = append(g.Alerts, model.Alert{Time: o.at, Link: o.link, Chat: o.chat})
				g.Detail = mergeDetail(g.Detail, o.detail) // the newest first
			}
			// with no message from any alert, the error line is the message
			g.Detail = mergeDetail(g.Detail, errorDetail(list[0].signature, "", "", "", "", "", "", 0))
			g.Title, g.Reacted, g.Reaction = list[0].title, list[0].reacted, list[0].reaction
			out.Groups = append(out.Groups, g)
		}
		return json.Marshal(out)
	}
}

// mergeGroups puts the groups of all sources together: the same error is
// one row, whichever day and source it came from; the row says the days.
func mergeGroups(reads []alerted) []model.ErrorGroup {
	byID := map[string]*model.ErrorGroup{}
	latest := map[string]time.Time{}
	var order []string
	for _, r := range reads {
		for _, g := range r.Groups {
			if len(g.Alerts) == 0 {
				continue
			}
			sort.SliceStable(g.Alerts, func(a, b int) bool { return g.Alerts[a].Time.After(g.Alerts[b].Time) })
			m, ok := byID[g.ID]
			if !ok {
				c := g
				c.Alerts = append([]model.Alert{}, g.Alerts...)
				byID[g.ID], latest[g.ID] = &c, g.Alerts[0].Time
				order = append(order, g.ID)
				continue
			}
			m.Alerts = append(m.Alerts, g.Alerts...)
			if g.Alerts[0].Time.After(latest[g.ID]) {
				m.Title, m.Reacted, latest[g.ID] = g.Title, g.Reacted, g.Alerts[0].Time
				m.Reaction = g.Reaction
				m.Detail = mergeDetail(g.Detail, m.Detail)
			} else {
				m.Detail = mergeDetail(m.Detail, g.Detail)
			}
			if !strings.Contains(", "+m.Source+", ", ", "+g.Source+", ") {
				m.Source += ", " + g.Source
			}
		}
	}
	out := []model.ErrorGroup{}
	for _, id := range order {
		g := byID[id]
		sort.SliceStable(g.Alerts, func(a, b int) bool { return g.Alerts[a].Time.After(g.Alerts[b].Time) })
		g.Days, g.Text = alertDays(g.Alerts)
		out = append(out, *g)
	}
	sort.Slice(out, func(a, b int) bool {
		x, y := out[a].Alerts[0].Time, out[b].Alerts[0].Time
		if !x.Equal(y) {
			return x.After(y)
		}
		return out[a].ID < out[b].ID
	})
	return out
}

// alertDays counts the alerts of one error by day, the newest day first,
// and says it in one line. The alerts are the newest first.
func alertDays(alerts []model.Alert) ([]model.ErrorDay, string) {
	days := []model.ErrorDay{}
	for _, a := range alerts {
		day := a.Time.Format("2006-01-02")
		if n := len(days); n > 0 && days[n-1].Day == day {
			days[n-1].Count++
		} else {
			days = append(days, model.ErrorDay{Day: day, Count: 1})
		}
	}
	last := alerts[0].Time.Format("2 January")
	switch {
	case len(alerts) == 1:
		return days, "One alert on " + last + "."
	case len(days) == 1:
		return days, fmt.Sprintf("%d alerts on %s.", len(alerts), last)
	}
	return days, fmt.Sprintf("%d alerts on %d days, the last on %s.", len(alerts), len(days), last)
}

// handled says whether the source itself shows that a person took the
// error up: acknowledged, resolved, silenced, or assigned to someone. Such
// an error is not counted as one that waits.
func handled(status string, assigned bool) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "acknowledged", "ack", "resolved", "ignored", "muted", "silenced", "snoozed", "archived", "closed":
		return true
	}
	return assigned
}

// How much of what a source says of an error is kept.
const (
	detailMessage = 4000
	detailStack   = 16000
)

// errorDetail keeps what the source said of one alert, cut to size; nil
// when it said nothing. The error line stands in for a missing message.
func errorDetail(message, stack, where, service, env, first, last string, count int) *model.ErrorDetail {
	d := model.ErrorDetail{Message: block(message, detailMessage), Stack: block(stack, detailStack), Where: oneLine(where, 300),
		Service: oneLine(service, 100), Environment: oneLine(env, 60), FirstSeen: seenAt(first), LastSeen: seenAt(last), Count: max(count, 0)}
	if d == (model.ErrorDetail{}) {
		return nil
	}
	return &d
}

// mergeDetail fills what the newer detail lacks from the older one; the
// first seen is the earlier, the last seen the later, the count the higher.
// A detail that holds nothing counts as none.
func mergeDetail(newer, older *model.ErrorDetail) *model.ErrorDetail {
	if newer != nil && *newer == (model.ErrorDetail{}) {
		newer = nil
	}
	if older != nil && *older == (model.ErrorDetail{}) {
		older = nil
	}
	switch {
	case newer == nil && older == nil:
		return nil
	case newer == nil:
		c := *older
		return &c
	case older == nil:
		c := *newer
		return &c
	}
	d := *newer
	for _, f := range []struct {
		to   *string
		from string
	}{{&d.Message, older.Message}, {&d.Stack, older.Stack}, {&d.Where, older.Where}, {&d.Service, older.Service}, {&d.Environment, older.Environment}} {
		if *f.to == "" {
			*f.to = f.from
		}
	}
	if older.FirstSeen != nil && (d.FirstSeen == nil || older.FirstSeen.Before(*d.FirstSeen)) {
		d.FirstSeen = older.FirstSeen
	}
	if older.LastSeen != nil && (d.LastSeen == nil || older.LastSeen.After(*d.LastSeen)) {
		d.LastSeen = older.LastSeen
	}
	d.Count = max(d.Count, older.Count)
	return &d
}

// block keeps a text of several lines as it is, without control
// characters, cut to n characters.
func block(text string, n int) string {
	text = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r >= ' ' && r != 0x7f {
			return r
		}
		return -1
	}, strings.ReplaceAll(text, "\r\n", "\n"))
	return cut(strings.Trim(text, "\n "), n)
}

// maxAhead is how far ahead of now an alert's time may be and still be
// read: as far as a local time read as UTC can be. It is read as now.
const maxAhead = 14 * time.Hour

func notAfter(at, now time.Time) time.Time {
	if now = now.UTC(); at.After(now) {
		return now
	}
	return at
}

// clampAlerts reads the alert times ahead of now as now.
func clampAlerts(groups []model.ErrorGroup, now time.Time) {
	for i := range groups {
		for j := range groups[i].Alerts {
			groups[i].Alerts[j].Time = notAfter(groups[i].Alerts[j].Time, now)
		}
	}
}

// seenAt reads a time the source gave, or nil.
func seenAt(text string) *time.Time {
	at, err := time.Parse(time.RFC3339, strings.TrimSpace(text))
	if err != nil {
		return nil
	}
	at = at.UTC()
	return &at
}

// sourceState is how the reads of one alert source go, for the capabilities.
type sourceState struct {
	ID   string // the source's id in the settings
	Name string
	Note model.Note // why it is not read; empty when it is
	Read bool       // a read went well
}

// alertsFacts shows the errors read from the alert sources, and reads a
// source again when its last try is an hour old.
func (l *Live) alertsFacts(f *model.Facts, in *Inputs, engineReady bool) {
	var reads []alerted
	var notes, details []string
	now := l.o.Now().UTC()
	for _, src := range f.Settings.AlertSources {
		k := sourceFeed(src)
		s := l.fed(k.id)
		if last, ok := l.idle(k.id); engineReady && ok && (olderThan(last.Tried, now, AlertsEvery) || olderShape(last)) {
			l.readFeed(k, feedRead{prompt: alertsPrompt(src), keep: keepAlerted(src, now)}, false)
		}
		f.Errors.Reading = f.Errors.Reading || l.feeding(k.id)
		if s.At != nil && (f.Errors.ReadAt == nil || s.At.Before(*f.Errors.ReadAt)) {
			f.Errors.ReadAt = s.At
		}
		note := feedNote(s, k, in.Engine)
		if note.Text != "" {
			notes = append(notes, sourceName(src)+": "+stateOf(note.Text))
			if note.Detail != "" {
				details = append(details, sourceName(src)+": "+note.Detail)
			}
		}
		in.Alerts = append(in.Alerts, sourceState{ID: src.ID, Name: sourceName(src), Note: note, Read: s.At != nil})
		var a alerted
		if len(s.Data) > 0 && json.Unmarshal(s.Data, &a) == nil && a.Groups != nil {
			reads = append(reads, a)
			f.Errors.Partial = f.Errors.Partial || a.Partial
		}
	}
	f.Errors.Error, f.Errors.Detail = strings.Join(notes, " · "), strings.Join(details, " ")
	f.Errors.Groups = mergeGroups(reads)
	clampAlerts(f.Errors.Groups, l.o.Now()) // a read kept from before the times were checked
	l.markGroups(f.Errors.Groups)
}

// errorGroups are the error groups the last reads found, as shown.
func (l *Live) errorGroups() []model.ErrorGroup {
	var reads []alerted
	for _, src := range l.settings().AlertSources {
		var a alerted
		if s := l.fed(sourceFeed(src).id); len(s.Data) > 0 && json.Unmarshal(s.Data, &a) == nil && a.Groups != nil {
			reads = append(reads, a)
		}
	}
	return mergeGroups(reads)
}

// alertsShape is the shape of the reads this version keeps: 2 since every
// chat alert is read in full, with its details; 3 since a chat alert keeps
// its message, for the owner's reaction and reply.
const alertsShape = 3

// olderShape says a read was kept by an older version, without the details
// this one asks for: it is read again at once, not after the hour. Once:
// when that read fails, the old one stays and the hour counts again.
func olderShape(s fed) bool {
	var a struct {
		Shape int `json:"shape"`
	}
	return len(s.Data) > 0 && !s.Failed && json.Unmarshal(s.Data, &a) == nil && a.Shape < alertsShape
}

// readAlerts reads every alert source in the background, each at most
// once an hour: also the owner's refresh waits for the hour.
func (l *Live) readAlerts(fresh bool) {
	now := l.o.Now().UTC()
	for _, src := range l.settings().AlertSources {
		k := sourceFeed(src)
		if s := l.fed(k.id); olderThan(s.Tried, now, AlertsEvery) || olderShape(s) {
			l.readFeed(k, feedRead{prompt: alertsPrompt(src), keep: keepAlerted(src, now)}, fresh)
		}
	}
}
