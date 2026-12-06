// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"sort"
	"strings"

	"github.com/vossforge/slackoff/internal/model"
)

// placeOf names the page where the work of a conversation shows.
func (l *Live) placeOf(name string) *model.Place {
	return model.PlaceOf(name, func(id string) (string, string, bool) {
		for _, d := range l.documents() {
			if d.ID == id {
				return d.Project, d.Title, true
			}
		}
		return "", "", false
	})
}

// The reads an agent makes through a connector, by the page they fill.
var readPlaces = map[string]model.Place{
	feedChat:    {Kind: "colleagues", Name: "Colleagues ask"},
	feedAlerts:  {Kind: "errors", Name: "Errors"},
	feedTracker: {Kind: "projects", Name: "Projects"},
}

var readWords = map[string]string{feedChat: "Reading the team chat", feedAlerts: "Reading the alerts", feedTracker: "Reading the tracker"}

// reads lists the reads through an agent that run now, oldest first, each
// with the page it fills. Reads of the code host need no agent and are
// not listed: the pages say "reading…" by their blocks.
func (l *Live) reads() []model.Agent {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []model.Agent
	for id, since := range l.fedSince {
		kind, _, _ := strings.Cut(id, ":")
		p, ok := readPlaces[kind]
		if !ok || !l.feeds[id] {
			continue
		}
		out = append(out, model.Agent{ID: "read:" + id, Text: readWords[kind], Since: since, Place: &p})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Since.Before(out[j].Since) || out[i].Since.Equal(out[j].Since) && out[i].ID < out[j].ID
	})
	return out
}
