// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"slices"

	"github.com/vossforge/slackoff/internal/model"
)

// Work that already has a pull request is not begun from nothing: the
// owner opened it by hand, or the tracker's ticket was taken up before the
// app saw it. Its stage is what its pull requests say, whatever the tracker
// or the app thought: no plan is asked for code that is written already.

// pullStage is the stage one of the owner's pull requests puts its task at,
// and whether it sends the task back to work: reviewers asked for changes.
func pullStage(p *model.PullRequest) (stage int, rework bool) {
	switch p.State {
	case model.PRDraft, model.PRReady:
		return 1, false
	case model.PRChanges:
		return 1, true
	case model.PRApproved:
		return 4, false
	case model.PRMerged:
		return 5, false
	case model.PRClosed:
		return 0, false
	}
	return 3, false
}

// Settle gives every open task the stage its own pull requests show, and
// marks it started when it has one: a pull request open for review puts it
// in review, one approved at the merge, one where changes were asked back
// at work, and all of them merged at the release. A task's own stage stands
// where it is further on, except that changes asked always send it back. It
// returns a new list; the facts it is given are left as they are.
func Settle(f *model.Facts) []model.Task {
	out := slices.Clone(f.Tasks)
	if len(out) == 0 {
		return out
	}
	tickets := PullTickets(f)
	for i := range out {
		t := &out[i]
		if t.Closed || t.Key == "" {
			continue
		}
		stage, rework, found := settledStage(f, t, tickets)
		if !found {
			continue
		}
		t.Started = true
		if rework || stage > t.Stage {
			t.Stage = stage
		}
	}
	return out
}

// settledStage reads a task's open and merged pull requests: the stage the
// furthest open one is at (an open one is newer truth than a merged one),
// or the release when all are merged.
func settledStage(f *model.Facts, t *model.Task, tickets map[string][]string) (stage int, rework, found bool) {
	named := keyPattern(t.Key)
	open, merged := 0, 0
	for _, list := range [][]model.PullRequest{f.PullRequests, f.OtherPulls} {
		for i := range list {
			p := &list[i]
			if !(pullOf(p, t, named) || p.Task == "" && slices.Contains(tickets[p.ID], t.Key)) {
				continue
			}
			s, back := pullStage(p)
			switch {
			case s == 0:
				continue
			case p.State == model.PRMerged:
				merged++
				continue
			}
			open++
			if back {
				rework = true
			}
			if s > stage {
				stage = s
			}
		}
	}
	switch {
	case open > 0 && rework:
		return 1, true, true
	case open > 0:
		return stage, false, true
	case merged > 0:
		return 5, false, true
	}
	return 0, false, false
}
