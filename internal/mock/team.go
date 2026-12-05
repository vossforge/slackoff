// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"fmt"
	"time"

	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/team"
)

// Team shows the demo's people as a team lead would see them: a few pull
// requests and tasks each, some of them stuck. Off, nothing is made.
func (m *Mock) Team() (model.Team, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	set := m.st.Settings.Team
	if !set.On {
		return model.Team{}, false
	}
	now := m.now().UTC()
	in := demoTeam(now)
	in.Names = map[string]string{}
	for _, p := range m.st.People {
		in.Names[p.ID] = p.Name
	}
	return team.Build(in, set, now), true
}

// demoTeam is the made-up work of the demo's people, relative to now.
func demoTeam(now time.Time) team.Input {
	day := func(n int) time.Time { return now.Add(-time.Duration(n) * 24 * time.Hour) }
	pull := func(repo string, n int, title, author string, created int) team.Pull {
		ref := fmt.Sprintf("lantern/%s#%d", repo, n)
		return team.Pull{Ref: ref, Title: title, Author: author, Open: true, Created: day(created),
			Link: fmt.Sprintf("https://github.com/lantern/%s/pull/%d", repo, n)}
	}
	merged := func(repo string, n int, author string, ago int) team.Pull {
		return team.Pull{Ref: fmt.Sprintf("lantern/%s#%d", repo, n), Author: author, Merged: day(ago)}
	}
	task := func(n int, title, who, state string, since int) team.Task {
		t := team.Task{Ref: fmt.Sprintf("LAN-%d", n), Title: title, Assignee: who, State: state, Since: day(since)}
		if state == team.Done {
			t.Closed = day(since)
		}
		return t
	}

	waits := pull("api", 412, "Rate limits per API key", "tomas-lind", 6)
	waits.Asked = []team.Ask{{Login: "priya-raman", Since: day(5)}, {Login: "jonas-weber", Since: day(4)}}
	slow := pull("web", 236, "Cart keeps items across devices", "elif-kaya", 4)
	slow.Asked = []team.Ask{{Login: "mira-okafor", Since: day(4)}}
	failing := pull("web", 233, "Search box keeps the last query", "elif-kaya", 1)
	failing.ChecksFail = true
	approved := pull("search", 88, "Faster index rebuild", "priya-raman", 2)
	approved.Approved = true
	fresh := pull("api", 415, "Health check shows the queue length", "jonas-weber", 0)
	fresh.Asked = []team.Ask{{Login: "mira-okafor", Since: day(0)}}
	draft := pull("docs", 57, "Upgrade guide for 3.0", "mira-okafor", 9)
	draft.Draft = true

	return team.Input{
		From: []string{"Test data"},
		Pulls: []team.Pull{
			waits, slow, failing, approved, fresh, draft,
			merged("api", 401, "tomas-lind", 2), merged("api", 398, "tomas-lind", 12),
			merged("web", 229, "elif-kaya", 4), merged("web", 221, "elif-kaya", 20),
			merged("search", 85, "priya-raman", 1), merged("search", 80, "priya-raman", 3), merged("search", 77, "priya-raman", 25),
			merged("api", 395, "jonas-weber", 16), merged("docs", 55, "mira-okafor", 6),
		},
		Tasks: []team.Task{
			task(311, "Rate limits per API key", "tomas-lind", team.Doing, 7),
			task(318, "Remember the last search", "elif-kaya", team.Doing, 2),
			task(305, "Index rebuild takes an hour", "priya-raman", team.Blocked, 5),
			task(322, "Cart across devices", "elif-kaya", team.Doing, 4),
			task(320, "Queue length in the health check", "jonas-weber", team.Doing, 1),
			task(290, "Upgrade guide for 3.0", "mira-okafor", team.Doing, 10),
			task(299, "Retry failed webhooks", "jonas-weber", team.Done, 3),
			task(296, "Dark mode for the docs", "elif-kaya", team.Done, 9),
			task(301, "Sort search results by date", "priya-raman", team.Done, 6),
		},
	}
}
