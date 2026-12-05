// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/model"
)

// The picker proposes what to work on from what the owner did: the
// repositories with the owner's pull requests, reviews, review requests and
// commits of the last 30 days, and the tracker projects with the owner's
// tasks and comments, or whose keys the owner's pull requests name. That a
// repository or a project exists proposes nothing. A proposal is only a
// line with a button: nothing is picked until the owner presses it.

const (
	// ActivityFor is how far back what the owner did counts.
	ActivityFor = 30 * 24 * time.Hour
	// MaxProposals is how many are proposed at most, of each list.
	MaxProposals = 5
)

// activityReader is a code host client that can say what the owner did.
type activityReader interface {
	Activity(ctx context.Context, token, login string, since time.Time) ([]github.RepoActivity, error)
}

// readActivity asks GitHub what the owner did lately; nil when it cannot.
// What it reads proposes; it never picks.
func (l *Live) readActivity(now time.Time) []github.RepoActivity {
	reader, ok := l.client(githubID).(activityReader)
	if !ok {
		return nil
	}
	login, ok := connected(sites[0], l.integration(githubID), now)
	key, missing, err := l.token(githubID)
	if !ok || missing || err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	acts, err := reader.Activity(ctx, key, login, now.Add(-ActivityFor))
	if err != nil {
		return nil
	}
	return acts
}

// repoScore weighs what the owner did in a repository: a pull request of
// one's own counts most, a review or a review asked next, a commit a
// little; the older the latest of it, the less it counts.
func repoScore(a github.RepoActivity, now time.Time) float64 {
	w := 3*float64(a.Pulls) + 2*float64(a.Reviews) + 2*float64(a.Asked) + 0.2*math.Min(float64(a.Commits), 50)
	recent := 0.5 // only commits: GitHub does not say when
	if !a.Last.IsZero() {
		recent = 1 / (1 + math.Max(now.Sub(a.Last).Hours()/24, 0)/7)
	}
	return w * recent
}

// count says a number with its word: "1 review", "3 reviews".
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// repoWhy is the reason in one line: "12 of your PRs · 3 reviews in 30 days".
func repoWhy(a github.RepoActivity, linked []string) string {
	var parts []string
	if a.Pulls > 0 {
		parts = append(parts, fmt.Sprintf("%d of your PRs", a.Pulls))
	}
	if a.Reviews > 0 {
		parts = append(parts, count(a.Reviews, "review", "reviews"))
	}
	if a.Commits > 0 && len(parts) < 2 {
		parts = append(parts, count(a.Commits, "commit", "commits"))
	}
	why := ""
	if len(parts) > 0 {
		why = strings.Join(parts, " · ") + " in 30 days"
	}
	if a.Asked > 0 {
		why = strings.TrimPrefix(why+" · "+count(a.Asked, "review asked of you", "reviews asked of you"), " · ")
	}
	if len(linked) > 0 {
		why += " · tasks in " + strings.Join(linked, ", ")
	}
	return why
}

// keyProjects are the tracker projects the keys name, as the tracker's
// project ids, with how many keys name each.
func keyProjects(kind string, keys []string) map[string]int {
	out := map[string]int{}
	if kind != "jira" && kind != "linear" && kind != "youtrack" {
		return out
	}
	for _, k := range keys {
		p, _, _ := strings.Cut(k, "-")
		if id, ok := projectKey(kind, p); ok {
			out[id]++
		}
	}
	return out
}

// repoProposals are the repositories to propose, busiest first: only ones
// the owner did something in, and none already worked on or hidden.
// listed are the tracker's projects by id, to name the ones a repository's
// pull requests link to.
func repoProposals(acts []github.RepoActivity, states map[string]string, kind string, listed map[string]bool, now time.Time) []model.Proposal {
	type scored struct {
		a     github.RepoActivity
		score float64
	}
	var all []scored
	for _, a := range acts {
		id := strings.ToLower(a.Name)
		if stateOr(states[id]) != model.PickOther {
			continue
		}
		if s := repoScore(a, now); s > 0 {
			all = append(all, scored{a, s})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].score != all[j].score {
			return all[i].score > all[j].score
		}
		return strings.ToLower(all[i].a.Name) < strings.ToLower(all[j].a.Name)
	})
	out := []model.Proposal{}
	for _, s := range all {
		var linked []string
		for id := range keyProjects(kind, s.a.Keys) {
			if listed[id] {
				linked = append(linked, id)
			}
		}
		sort.Strings(linked)
		out = append(out, model.Proposal{ID: strings.ToLower(s.a.Name), Name: s.a.Name, Why: repoWhy(s.a, linked)})
		if len(out) == MaxProposals {
			break
		}
	}
	return out
}

// projectProposals are the tracker's projects to propose, busiest first:
// the ones with the owner's tasks or comments, or named by the owner's pull
// requests; none already worked on or hidden.
func projectProposals(listed []listedProject, states map[string]string, named map[string]int) []model.Proposal {
	type scored struct {
		p     listedProject
		score int
	}
	var all []scored
	for _, p := range listed {
		if stateOr(states[p.ID]) != model.PickOther {
			continue
		}
		if s := 3*p.Mine + p.Commented + named[p.ID]; s > 0 {
			all = append(all, scored{p, s})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].score != all[j].score {
			return all[i].score > all[j].score
		}
		return strings.ToLower(all[i].p.Name) < strings.ToLower(all[j].p.Name)
	})
	out := []model.Proposal{}
	for _, s := range all {
		var parts []string
		if s.p.Mine > 0 {
			parts = append(parts, fmt.Sprintf("%d of your tasks", s.p.Mine))
		}
		if s.p.Commented > 0 {
			parts = append(parts, fmt.Sprintf("commented on %d lately", s.p.Commented))
		}
		if n := named[s.p.ID]; n > 0 {
			parts = append(parts, count(n, "task in your PRs", "tasks in your PRs"))
		}
		out = append(out, model.Proposal{ID: s.p.ID, Name: s.p.Name, Why: strings.Join(parts, " · ")})
		if len(out) == MaxProposals {
			break
		}
	}
	return out
}

// namedProjects counts, by project id, the tracker keys the owner's pull
// requests name.
func namedProjects(kind string, acts []github.RepoActivity) map[string]int {
	out := map[string]int{}
	for _, a := range acts {
		for id, n := range keyProjects(kind, a.Keys) {
			out[id] += n
		}
	}
	return out
}
