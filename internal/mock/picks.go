// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"slices"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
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
	if a.Type == "pick.set" && a.Scope == "shown" {
		return m.showProject(a.ID, a.Mode != model.PickHidden)
	}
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

// showProject hides a project of the pages with its tasks, or shows it
// again as it was; one hidden in the test data from the start comes back
// empty.
func (m *Mock) showProject(id string, show bool) error {
	if !show {
		i := slices.IndexFunc(m.st.Projects, func(p model.Project) bool { return p.ID == id })
		if i < 0 {
			return errNotFound
		}
		p := m.st.Projects[i]
		m.st.Projects = slices.Delete(m.st.Projects, i, i+1)
		m.st.Stowed = append(m.st.Stowed, p)
		m.st.HiddenProjects = append(m.st.HiddenProjects, model.HiddenProject{ID: p.ID, Name: p.Name})
		begun := map[string]bool{} // a ticket with a pull request is begun, whatever its ticket says
		for _, t := range rules.Settle(&m.st.Facts) {
			begun[t.Key] = t.Started
		}
		kept := m.st.Tasks[:0]
		for _, t := range m.st.Tasks {
			if t.Project == id && !begun[t.Key] {
				m.st.StowedTasks = append(m.st.StowedTasks, t)
			} else {
				kept = append(kept, t)
			}
		}
		m.st.Tasks = kept
		return nil
	}
	h := slices.IndexFunc(m.st.HiddenProjects, func(p model.HiddenProject) bool { return p.ID == id })
	if h < 0 {
		return errNotFound
	}
	p := model.Project{ID: id, Name: m.st.HiddenProjects[h].Name, DecisionsThisWeek: []model.Decision{}, Notes: []model.KnowledgeNote{}}
	m.st.HiddenProjects = slices.Delete(m.st.HiddenProjects, h, h+1)
	if i := slices.IndexFunc(m.st.Stowed, func(p model.Project) bool { return p.ID == id }); i >= 0 {
		p = m.st.Stowed[i]
		m.st.Stowed = slices.Delete(m.st.Stowed, i, i+1)
	}
	m.st.Projects = append(m.st.Projects, p)
	kept := m.st.StowedTasks[:0]
	for _, t := range m.st.StowedTasks {
		if t.Project == id {
			m.st.Tasks = append(m.st.Tasks, t)
		} else {
			kept = append(kept, t)
		}
	}
	m.st.StowedTasks = kept
	return nil
}

// overviewOf is the test data's overview of a project, made of its tasks.
func (m *Mock) overviewOf(p *model.Project) *model.Brief {
	b := &model.Brief{GeneratedAt: m.now().UTC(), About: p.Name + " as its tasks tell it.", OwnerPart: "You hold its open tasks.",
		Needs: []model.BriefNeed{}, Blockers: []model.BriefBlocker{}, Decisions: []model.Decision{}, Threads: []model.BriefThread{}, Documents: []model.Artefact{}}
	area := model.BriefArea{Name: "Tasks", Parts: []model.BriefPart{}}
	for _, t := range rules.Settle(&m.st.Facts) { // a task with a pull request is begun, whatever its ticket says
		if t.Project != p.ID || len(area.Parts) == 6 {
			continue
		}
		state := "not_started"
		switch {
		case t.Closed:
			state = "done"
		case t.Started:
			state = "in_progress"
		}
		area.Parts = append(area.Parts, model.BriefPart{Name: t.Title, What: t.Summary, State: state, Tasks: []string{t.Key}})
	}
	b.Areas = []model.BriefArea{area}
	return b
}
