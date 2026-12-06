// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// Alert bots in a team chat (Sentry, Datadog, PagerDuty, Grafana, Google
// Cloud and the like) post what they know as fields: one "Name: value" or
// "name = value" per line once the agent has written them out, tags such as
// "env:production service:api", and a stack trace. botDetail reads from them
// what the agent's answer left empty: where, the service, the environment,
// when it was first and last seen, and how many times.

// botKeys are the fields' names the bots use, for what each one says.
var botKeys = map[string]string{
	"culprit": "where", "transaction": "where", "where": "where", "location": "where", "source location": "where",
	"sourcelocation": "where", "file": "where", "function": "where", "endpoint": "where", "route": "where",
	"handler": "where", "resource name": "where",

	"service": "service", "service name": "service", "project": "service", "app": "service", "application": "service",
	"component": "service", "job": "service", "module id": "service", "function name": "service",

	"environment": "env", "env": "env", "stage": "env", "deployment environment": "env",

	"first seen": "first", "first occurrence": "first", "first event": "first", "started at": "first",
	"triggered at": "first", "created at": "first",

	"last seen": "last", "last occurrence": "last", "last event": "last",

	"events": "count", "count": "count", "event count": "count", "occurrences": "count", "times seen": "count", "hits": "count",
}

var (
	// A field: its name, ":" or "=", and its value.
	botPair = regexp.MustCompile(`^([A-Za-z][\w .\-]{0,40}?)\s*(?::|=)\s+(\S.*)$`)
	// A tag: env:production, service=api.
	botTag = regexp.MustCompile(`(?i)(?:^|[\s,(\[#])(env|environment|service)[:=]([A-Za-z0-9][\w.\-/]*)`)
	// A chat link, <https://…|its words> or <https://…>.
	chatLink = regexp.MustCompile(`<([^<>|]+)\|([^<>]+)>|<((?:https?|mailto):[^<>]+)>`)
	// Frames of a stack: a Python one, then a file and line of any language.
	pyFrame  = regexp.MustCompile(`File "([^"]+)", line (\d+)(?:, in (\S+))?`)
	anyFrame = regexp.MustCompile(`([\w./\-]+\.(?:go|js|mjs|ts|tsx|jsx|py|rb|java|kt|php|cs|rs|swift|scala|ex|exs)):(\d+)`)
	botCount = regexp.MustCompile(`\d[\d,]*`)
)

// botTimes are the ways bots write a time.
var botTimes = []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05 MST", "2006-01-02 15:04:05 -0700",
	"2006-01-02 15:04:05", "2006-01-02 15:04 MST", "2006-01-02 15:04", "Jan 2, 2006 15:04:05 MST", "Jan 2, 2006 at 3:04 PM MST",
	"Mon, 02 Jan 2006 15:04:05 MST"}

// botDetail reads an alert's text and stack as an alert bot posts them;
// nil when they hold nothing it knows.
func botDetail(text, stack string) *model.ErrorDetail {
	var d model.ErrorDetail
	set := func(what, value string) {
		value = oneLine(strings.Trim(value, " .;"), 300)
		if value == "" {
			return
		}
		switch what {
		case "where":
			if d.Where == "" {
				d.Where = value
			}
		case "service":
			if d.Service == "" {
				d.Service = oneLine(value, 100)
			}
		case "env":
			if d.Environment == "" {
				d.Environment = oneLine(value, 60)
			}
		case "first":
			if d.FirstSeen == nil {
				d.FirstSeen = botTime(value)
			}
		case "last":
			if d.LastSeen == nil {
				d.LastSeen = botTime(value)
			}
		case "count":
			if n := botCount.FindString(value); d.Count == 0 && n != "" {
				d.Count, _ = strconv.Atoi(strings.ReplaceAll(n, ",", ""))
			}
		}
	}
	text = chatLink.ReplaceAllStringFunc(text, func(m string) string {
		p := chatLink.FindStringSubmatch(m)
		if p[2] != "" {
			return p[2]
		}
		return p[3]
	})
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		for _, part := range splitFields(line) {
			part = strings.TrimLeft(strings.NewReplacer("*", "", "`", "").Replace(part), " \t-•>")
			if m := botPair.FindStringSubmatch(part); m != nil {
				if what, ok := botKeys[botKey(m[1])]; ok {
					set(what, strings.Trim(m[2], `"'`))
					continue
				}
			}
			for _, m := range botTag.FindAllStringSubmatch(part, -1) {
				set(botKeys[strings.ToLower(m[1])], m[2])
			}
		}
	}
	if d.Where == "" {
		if all := pyFrame.FindAllStringSubmatch(stack, -1); len(all) > 0 {
			m := all[len(all)-1] // the frame that failed is the last one in Python
			where := m[1] + ":" + m[2]
			if m[3] != "" {
				where += " in " + m[3]
			}
			set("where", where)
		} else if m := anyFrame.FindStringSubmatch(stack); m != nil {
			set("where", m[1]+":"+m[2])
		}
	}
	if d == (model.ErrorDetail{}) {
		return nil
	}
	return &d
}

// splitFields parts one line of fields put side by side.
func splitFields(line string) []string {
	for _, sep := range []string{" · ", " | ", " • ", "\t"} {
		line = strings.ReplaceAll(line, sep, "\n")
	}
	return strings.Split(line, "\n")
}

// botKey is a field's name as botKeys holds it: Service_Name and
// resource.labels.service_name are both "service name".
func botKey(name string) string {
	name = strings.ToLower(strings.Trim(name, " _\"'"))
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	name = strings.NewReplacer("_", " ", "-", " ").Replace(name)
	return strings.Join(strings.Fields(name), " ")
}

func botTime(value string) *time.Time {
	value = strings.TrimSpace(value)
	for _, layout := range botTimes {
		if at, err := time.Parse(layout, value); err == nil {
			at = at.UTC()
			return &at
		}
	}
	if n, err := strconv.ParseInt(value, 10, 64); err == nil && n > 1e9 && n < 1e10 {
		at := time.Unix(n, 0).UTC()
		return &at
	}
	return nil
}
