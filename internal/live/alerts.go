// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// This file reads the alerts from the place the owner named (a channel of
// the team chat) through the chosen agent's chat connector, and groups them
// into errors: one row per error per day. The agent sorts out what is an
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

var alertsFeed = feed{id: feedAlerts, what: "team chat", timeout: alertsTimeout, words: chatFeed.words}

// alerted is what is kept of one read of the alerts.
type alerted struct {
	Partial bool               `json:"partial,omitempty"`
	Groups  []model.ErrorGroup `json:"groups"`
}

func alertsPrompt(place string) func([]string) string {
	return func(use []string) string {
		return fmt.Sprintf(`Read the alerts posted in %q of the owner's team chat, through the connector %s.

Read the messages of the last %d days there, newest first, in pages of %d, and at most %d pages. Only alerts count: messages written by people are not alerts.

Answer with one JSON object of this shape:
{"connected": true,
 "team_domain": "the workspace's domain as in its links (acme for acme.slack.com)",
 "complete": true when you reached messages %d days old or the start of the channel, false when the read stopped early for another reason than the page limit,
 "partial": true when you stopped at the page limit,
 "alerts": [{"ts": "the alert message's ts exactly as the chat gives it",
   "channel_id": "the channel's id exactly as the chat gives it",
   "title": "what failed, in your own words, 12 words at most, without ids, numbers or names of customers",
   "signature": "the alert's error line (the exception or error message), as written",
   "reacted": true when the alert has a reaction or a reply from a person}]}`, place, strings.Join(use, ", "), AlertDays, alertPage, alertPages, AlertDays)
	}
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
func keepAlerted(now time.Time) func([]byte, json.RawMessage) (json.RawMessage, error) {
	return func(answer []byte, _ json.RawMessage) (json.RawMessage, error) {
		var got struct {
			Domain   string `json:"team_domain"`
			Complete *bool  `json:"complete"`
			Partial  bool   `json:"partial"`
			Alerts   []struct {
				TS        string `json:"ts"`
				Channel   string `json:"channel_id"`
				Title     string `json:"title"`
				Signature string `json:"signature"`
				Reacted   bool   `json:"reacted"`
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
		type one struct {
			at      time.Time
			link    string
			title   string
			reacted bool
		}
		groups := map[string][]one{}
		seen := map[string]bool{}
		since := now.Add(-AlertDays * 24 * time.Hour)
		for _, a := range got.Alerts {
			ts, ch := strings.TrimSpace(a.TS), strings.TrimSpace(a.Channel)
			if !slackTS.MatchString(ts) || !slackChannel.MatchString(ch) || seen[ch+ts] {
				continue
			}
			at := tsTime(ts)
			title := words(oneLine(a.Title, 200), 12)
			if at.Before(since) || at.After(now.Add(time.Hour)) || title == "" || strings.TrimSpace(a.Signature) == "" {
				continue
			}
			seen[ch+ts] = true
			o := one{at: at, title: title, reacted: a.Reacted}
			if domain != "" {
				o.link = slackLink(domain, ch, ts, "")
			}
			id := at.Format("2006-01-02") + "-" + fingerprint(a.Signature)
			groups[id] = append(groups[id], o)
		}
		out := alerted{Partial: got.Partial, Groups: []model.ErrorGroup{}}
		for id, list := range groups {
			sort.Slice(list, func(a, b int) bool { return list[a].at.After(list[b].at) })
			g := model.ErrorGroup{ID: id, Title: list[0].title, Reacted: list[0].reacted, Alerts: []model.Alert{}}
			for _, o := range list {
				g.Alerts = append(g.Alerts, model.Alert{Time: o.at, Link: o.link})
			}
			g.Text = fmt.Sprintf("%d alerts on %s.", len(list), list[0].at.Format("2 January"))
			if len(list) == 1 {
				g.Text = "One alert on " + list[0].at.Format("2 January") + "."
			}
			out.Groups = append(out.Groups, g)
		}
		sort.Slice(out.Groups, func(a, b int) bool {
			x, y := out.Groups[a].Alerts[0].Time, out.Groups[b].Alerts[0].Time
			if !x.Equal(y) {
				return x.After(y)
			}
			return out.Groups[a].ID < out.Groups[b].ID
		})
		return json.Marshal(out)
	}
}

// alertsFacts shows the errors read from the alerts, and reads them again
// when the last try is an hour old.
func (l *Live) alertsFacts(f *model.Facts, in *Inputs, engineReady bool) {
	place := strings.TrimSpace(f.Settings.ErrorsFrom)
	if place == "" {
		return
	}
	s := l.fed(feedAlerts)
	if engineReady && !l.feeding(feedAlerts) && olderThan(s.Tried, l.o.Now().UTC(), AlertsEvery) {
		l.readAlerts(false)
	}
	f.Errors.Reading = l.feeding(feedAlerts)
	f.Errors.ReadAt = s.At
	f.Errors.Error = feedNote(s, alertsFeed, in.Engine)
	in.AlertsNote, in.AlertsRead = f.Errors.Error, s.At != nil
	var a alerted
	if len(s.Data) > 0 && json.Unmarshal(s.Data, &a) == nil && a.Groups != nil {
		f.Errors.Groups, f.Errors.Partial = a.Groups, a.Partial
	}
}

// readAlerts reads the alerts in the background, at most once an hour:
// also the owner's refresh waits for the hour.
func (l *Live) readAlerts(fresh bool) {
	place := strings.TrimSpace(l.settings().ErrorsFrom)
	if place == "" {
		return
	}
	if !olderThan(l.fed(feedAlerts).Tried, l.o.Now().UTC(), AlertsEvery) {
		return
	}
	l.readFeed(alertsFeed, feedRead{prompt: alertsPrompt(place), keep: keepAlerted(l.o.Now().UTC())}, fresh)
}
