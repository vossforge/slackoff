// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"regexp"
	"testing"

	"github.com/vossforge/slackoff/internal/model"
)

// Every "Fix" and "Set up" opens one of the four tabs of Settings, or the
// Assistant page, and names the item there that is lit: never a page that is
// gone (the System page, the picker) or a tab without the place to fix it.
func TestEveryLinkOpensATabAndTheItemOnIt(t *testing.T) {
	place := regexp.MustCompile(`^#/(settings/(connections|scope|behaviour|app)|assistant)\?at=[a-z]+$`)
	for _, l := range []string{agentsPage, hostsPage, trackerPage, errorsPage, connectorsPage, pickPage, projectsPickPage, nightPage, notesPage, signInPage} {
		if !place.MatchString(l) {
			t.Errorf("the link %q leads nowhere", l)
		}
	}
	many := []Inputs{
		{},
		{Hosts: []string{"GitHub"}},
		{Hosts: []string{"GitHub"}, GitHub: true},
		{Engine: "Codex", EngineOK: true},
		{Engine: "Codex", EngineOK: true, GitHub: true, Picked: 1},
		{Tracker: "none", Engine: "Codex", EngineOK: true},
		{Tracker: "linear", TrackerName: "Linear", TrackerUnit: "teams", Engine: "Codex", EngineOK: true},
		{Tracker: "other", Engine: "Codex", EngineOK: true, TrackerNote: model.Note{Text: "Tracker: not connected"}},
		{Engine: "Codex", EngineOK: true, ChatNote: model.Note{Text: "Slack: not answering", Broken: true}},
		{Alerts: []sourceState{{Name: "#alerts"}}},
		{Hosts: []string{"GitHub"}, Overnight: true},
	}
	for _, in := range many {
		for _, c := range Capabilities(in) {
			if c.Link != "" && !place.MatchString(c.Link) {
				t.Errorf("%s links to %q, which is no tab of Settings", c.ID, c.Link)
			}
		}
	}
}
