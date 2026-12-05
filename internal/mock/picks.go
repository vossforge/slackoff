// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
)

// The test data's "What I work on": the same page as one's own data, with
// repositories and projects of its own, some picked, and one proposal of
// each to confirm. A pick changes only the test data.

func demoPicks(now time.Time) *model.Picks {
	at := now.Add(-20 * time.Minute)
	repo := func(name, st string, archived bool) model.PickItem {
		owner, _, _ := strings.Cut(name, "/")
		return model.PickItem{ID: name, Name: name, Owner: owner, State: st, Archived: archived}
	}
	project := func(id, name, st string) model.PickItem {
		return model.PickItem{ID: id, Name: name, State: st}
	}
	return &model.Picks{
		Repos: &model.PickList{What: "GitHub", Unit: "repositories", Listed: true, ReadAt: &at,
			Items: []model.PickItem{
				repo("lantern/api", model.PickWorking, false), repo("lantern/web", model.PickWorking, false),
				repo("lantern/search", model.PickWorking, false), repo("lantern/docs", model.PickOther, false),
				repo("lantern/design-tokens", model.PickOther, false), repo("lantern/infra", model.PickOther, false),
				repo("lantern/old-site", model.PickHidden, true),
			},
			Proposals: []model.Proposal{{ID: "lantern/docs", Name: "lantern/docs", Why: "4 of your PRs · 2 reviews in 30 days"}}},
		Projects: &model.PickList{What: "Jira", Unit: "projects", Listed: true, ReadAt: &at,
			Items: []model.PickItem{
				project("checkout", "Checkout rewrite, take 3", model.PickWorking), project("search", "Search that finds things", model.PickWorking),
				project("mobile", "Mobile app", model.PickOther), project("marketing", "Marketing site", model.PickOther),
			},
			Proposals: []model.Proposal{{ID: "mobile", Name: "Mobile app", Why: "3 of your tasks · 2 tasks in your PRs"}}},
	}
}

// picks are the test data's lists, made the first time they are asked for
// (a state saved before they existed has none).
func (m *Mock) picks() *model.Picks {
	if m.st.Picks == nil {
		m.st.Picks = demoPicks(m.now().UTC())
	}
	return m.st.Picks
}

func (m *Mock) doPick(a action.Action) error {
	p := m.picks()
	list := p.Repos
	if a.Scope == "project" {
		list = p.Projects
	}
	switch a.Type {
	case "pick.list":
		now := m.now().UTC()
		list.ReadAt = &now
		return nil
	case "pick.search":
		return nil // the test data's list is whole
	}
	for i := range list.Items {
		if strings.EqualFold(list.Items[i].ID, a.ID) {
			list.Items[i].State = a.Mode
			kept := list.Proposals[:0]
			for _, pr := range list.Proposals {
				if !strings.EqualFold(pr.ID, a.ID) {
					kept = append(kept, pr)
				}
			}
			list.Proposals = kept
			return nil
		}
	}
	return errNotFound
}
