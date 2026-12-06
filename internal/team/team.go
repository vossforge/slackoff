// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package team builds the team lead's view: for every person in the
// repositories and projects worked on, what they work on now, what they
// finished lately and what is stuck. It only counts and sorts what was read;
// it gives nobody a score and ranks nobody.
package team

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

const (
	// StuckDays is how long something may wait when the owner set nothing.
	StuckDays = 3
	// Overloaded is how many open items make a person overloaded.
	Overloaded = 5
	// maxTags is how many state tags a person's card shows.
	maxTags = 2
	// maxItems is how many items one person's lists keep.
	maxItems = 50
	day      = 24 * time.Hour
)

// Pull is one pull request as the view needs it.
type Pull struct {
	Ref    string // owner/name#12
	Title  string
	Link   string
	Author string
	Draft  bool
	Open   bool
	// Merged is when it was merged; zero when it was not.
	Merged   time.Time
	Created  time.Time
	Approved bool
	// ChecksFail: the checks of its latest commit failed.
	ChecksFail bool
	// Asked are the reviews asked for that have not come yet.
	Asked []Ask
}

// Ask is a review asked of one person, and since when.
type Ask struct {
	Login string
	Since time.Time
}

// Task states.
const (
	Todo    = "todo"
	Doing   = "doing"
	Blocked = "blocked"
	Done    = "done"
)

// Task is one task of a tracker as the view needs it.
type Task struct {
	Ref      string // APP-12
	Title    string
	Link     string
	Assignee string
	State    string // Todo, Doing, Blocked or Done
	// Since is when it came into its state, or when it last changed where
	// the tracker does not tell.
	Since time.Time
	// Closed is when it was done; zero when it was not.
	Closed time.Time
}

// Input is everything read for the view.
type Input struct {
	Pulls    []Pull
	Tasks    []Task
	Names    map[string]string // a person's name by login, where known
	From     []string
	Problems []string
}

// Build turns what was read into the view's rows, one per person, sorted by
// name. When the owner narrowed the view, only those people have a row.
func Build(in Input, set model.TeamSettings, now time.Time) model.Team {
	days := set.StuckDays
	if days <= 0 {
		days = StuckDays
	}
	limit := time.Duration(days) * day
	out := model.Team{ReadAt: now, StuckDays: days, From: nonNil(in.From), Problems: nonNil(in.Problems), People: []model.TeamPerson{}, Everyone: []string{}}

	rows := map[string]*model.TeamPerson{}
	row := func(login string) *model.TeamPerson {
		key := strings.ToLower(login)
		if login == "" || bot(login) {
			return nil
		}
		if r, ok := rows[key]; ok {
			return r
		}
		r := &model.TeamPerson{Login: login, Name: in.Names[login], Now: []model.TeamItem{}, Stuck: []model.TeamItem{}}
		rows[key] = r
		return r
	}

	for _, p := range in.Pulls {
		author := row(p.Author)
		item := model.TeamItem{Kind: model.TeamPull, Title: p.Title, Ref: p.Ref, Link: p.Link, Since: p.Created,
			Draft: p.Draft, Approved: p.Approved, ChecksFail: p.ChecksFail}
		if !p.Merged.IsZero() && author != nil {
			if age := now.Sub(p.Merged); age <= 7*day {
				author.Merged7++
			}
			if now.Sub(p.Merged) <= 30*day {
				author.Merged30++
			}
		}
		if !p.Open {
			continue
		}
		if author != nil {
			author.Now = append(author.Now, item)
			if p.ChecksFail {
				author.Stuck = append(author.Stuck, why(item, "checks fail", model.TeamAct))
			}
		}
		if p.Draft || p.Approved {
			continue
		}
		waiting := p.Created
		for _, a := range p.Asked {
			if !a.Since.IsZero() && a.Since.Before(waiting) {
				waiting = a.Since
			}
		}
		if author != nil && now.Sub(waiting) > limit {
			author.Stuck = append(author.Stuck, why(item, "waits for a review "+ago(now, waiting), model.TeamInfo))
		}
		for _, a := range p.Asked {
			if strings.EqualFold(a.Login, p.Author) || a.Since.IsZero() || now.Sub(a.Since) <= limit {
				continue
			}
			if r := row(a.Login); r != nil {
				asked := item
				asked.Kind, asked.Since = model.TeamReview, a.Since
				r.Stuck = append(r.Stuck, why(asked, "review asked "+ago(now, a.Since)+" ago", model.TeamNudge))
			}
		}
	}

	for _, t := range in.Tasks {
		r := row(t.Assignee)
		if r == nil {
			continue
		}
		item := model.TeamItem{Kind: model.TeamTask, Title: t.Title, Ref: t.Ref, Link: t.Link, Since: t.Since, Blocked: t.State == Blocked}
		switch t.State {
		case Done:
			if !t.Closed.IsZero() && now.Sub(t.Closed) <= 7*day {
				r.Closed7++
			}
			if !t.Closed.IsZero() && now.Sub(t.Closed) <= 30*day {
				r.Closed30++
			}
		case Blocked: // the tracker says so: shown at once
			r.Now = append(r.Now, item)
			reason := "blocked"
			if !t.Since.IsZero() && now.Sub(t.Since) >= day {
				reason += " " + ago(now, t.Since)
			}
			r.Stuck = append(r.Stuck, why(item, reason, model.TeamAct))
		case Doing:
			r.Now = append(r.Now, item)
			if !t.Since.IsZero() && now.Sub(t.Since) > limit {
				r.Stuck = append(r.Stuck, why(item, "in progress "+ago(now, t.Since), model.TeamInfo))
			}
		}
	}

	for _, r := range rows {
		out.Everyone = append(out.Everyone, r.Login)
	}
	slices.SortFunc(out.Everyone, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })

	show := out.Everyone
	if len(set.People) > 0 {
		show = set.People
	}
	for _, login := range show {
		r := rows[strings.ToLower(login)]
		if r == nil { // chosen, and nothing of theirs was read
			r = &model.TeamPerson{Login: login, Name: in.Names[login], Now: []model.TeamItem{}, Stuck: []model.TeamItem{}}
		}
		slices.SortStableFunc(r.Now, newestFirst)
		slices.SortStableFunc(r.Stuck, oldestFirst)
		r.Tags, r.Load, r.Attention = state(r.Now, r.Stuck)
		r.Now, r.Stuck = r.Now[:min(len(r.Now), maxItems)], r.Stuck[:min(len(r.Stuck), maxItems)]
		out.People = append(out.People, *r)
	}
	slices.SortStableFunc(out.People, func(a, b model.TeamPerson) int {
		return strings.Compare(strings.ToLower(nameOf(a)), strings.ToLower(nameOf(b)))
	})
	return out
}

func why(it model.TeamItem, reason, tone string) model.TeamItem {
	it.Why, it.Tone = reason, tone
	return it
}

// state says a person's state from what they have open and what is stuck:
// at most two tags, the most urgent first, and how loaded they are. Only a
// tag that asks the lead to act or to nudge needs attention.
func state(open, stuck []model.TeamItem) (tags []model.TeamTag, load string, attention bool) {
	var blocked, checks, waiting, slow bool
	owes := 0
	for _, it := range open {
		blocked = blocked || it.Blocked
		checks = checks || it.ChecksFail
	}
	for _, it := range stuck {
		switch {
		case it.Kind == model.TeamReview:
			owes++
		case it.Tone == model.TeamInfo && it.Kind == model.TeamPull:
			waiting = true
		case it.Tone == model.TeamInfo && it.Kind == model.TeamTask:
			slow = true
		}
	}
	add := func(on bool, tone, text string) {
		if on && len(tags) < maxTags {
			tags = append(tags, model.TeamTag{Tone: tone, Text: text})
			attention = attention || tone != model.TeamInfo
		}
	}
	add(blocked, model.TeamAct, "Blocked")
	add(checks, model.TeamAct, "Checks failing")
	add(owes == 1, model.TeamNudge, "Owes 1 review")
	add(owes > 1, model.TeamNudge, fmt.Sprintf("Owes %d reviews", owes))
	add(waiting, model.TeamInfo, "Waiting on review")
	add(slow, model.TeamInfo, "Task taking long")
	if tags == nil {
		tags = []model.TeamTag{}
	}
	switch {
	case len(open) >= Overloaded:
		load = "Overloaded"
	case len(open) == 0:
		load = "Clear"
	default:
		load = "In work"
	}
	return tags, load, attention
}

// ago says how long ago in whole days, the way a person says it.
func ago(now, since time.Time) string {
	n := int(now.Sub(since) / day)
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

func newestFirst(a, b model.TeamItem) int { return b.Since.Compare(a.Since) }
func oldestFirst(a, b model.TeamItem) int { return a.Since.Compare(b.Since) }

func nameOf(p model.TeamPerson) string {
	if p.Name != "" {
		return p.Name
	}
	return p.Login
}

// bot says whether a login is an automation's, which is nobody's work.
func bot(login string) bool {
	l := strings.ToLower(login)
	return strings.HasSuffix(l, "[bot]") || strings.HasSuffix(l, "-bot") || l == "dependabot" || l == "renovate"
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
