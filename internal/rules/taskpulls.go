// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/vossforge/slackoff/internal/model"
)

// TaskPull is one pull request of a task, as its page lists it.
type TaskPull struct {
	ID     string `json:"id"`
	Repo   string `json:"repo"`
	Number int    `json:"number,omitempty"`
	Title  string `json:"title"`
	// State is open, draft, merged or closed.
	State string `json:"state"`
	// Review is what reviewers said: "approved", "changes asked",
	// "review needed", or empty.
	Review string `json:"review,omitempty"`
	Link   string `json:"link,omitempty"`
	Host   string `json:"host,omitempty"`
	// Reason is why a closed one was closed, when the app closed it.
	Reason string `json:"reason,omitempty"`
	// Also are the other tickets it is for, said quietly beside it.
	Also []string `json:"also,omitempty"`
}

// Pull request states on a task's page.
const (
	PullOpen   = "open"
	PullDraft  = "draft"
	PullMerged = "merged"
	PullClosed = "closed"
)

// The two times a task and its pull requests disagree.
const (
	OffAllMerged = "All merged, the task is not done"
	OffStillOpen = "Done, a pull request is still open"
)

// TaskPulls lists the pull requests of one task, from every connected code
// host and repository: the ones it holds, the ones that name its key in the
// title, the branch or the description, and the ones the tracker links to
// it. Open ones first, then by repository.
func TaskPulls(f *model.Facts, t *model.Task) []TaskPull {
	return taskPulls(f, t, PullTickets(f))
}

// taskPulls is TaskPulls with the tickets of every pull request found once for all tasks.
func taskPulls(f *model.Facts, t *model.Task, tickets map[string][]string) []TaskPull {
	var out []TaskPull
	if t.Key == "" {
		return out
	}
	named, seen := keyPattern(t.Key), map[string]bool{}
	for _, list := range [][]model.PullRequest{f.PullRequests, f.OtherPulls, f.ClosedPulls} {
		for i := range list {
			p := &list[i]
			if seen[p.ID] || !(pullOf(p, t, named) || p.Task == "" && slices.Contains(tickets[p.ID], t.Key)) {
				continue
			}
			seen[p.ID] = true
			var also []string
			for _, k := range tickets[p.ID] {
				if k != t.Key {
					also = append(also, k)
				}
			}
			out = append(out, TaskPull{ID: p.ID, Repo: p.Repo, Number: p.Number, Title: p.Title, State: pullState(p.State),
				Review: pullReview(p), Link: p.Link, Host: p.Host, Also: also, Reason: p.CloseReason})
		}
	}
	open := func(p TaskPull) bool { return p.State == PullOpen || p.State == PullDraft }
	sort.SliceStable(out, func(i, j int) bool {
		if open(out[i]) != open(out[j]) {
			return open(out[i])
		}
		return strings.ToLower(out[i].Repo) < strings.ToLower(out[j].Repo)
	})
	return out
}

// PullsOff says when a task and its pull requests disagree: all of them are
// merged and the task is not done, or it is done and one is still open.
// Empty otherwise.
func PullsOff(t *model.Task, pulls []TaskPull) string {
	if len(pulls) == 0 {
		return ""
	}
	merged, open := 0, 0
	for _, p := range pulls {
		switch p.State {
		case PullMerged:
			merged++
		case PullOpen, PullDraft:
			open++
		}
	}
	switch {
	case merged == len(pulls) && !t.Closed:
		return OffAllMerged
	case t.Closed && open > 0:
		return OffStillOpen
	}
	return ""
}

// PullRepos counts the repositories the pull requests are in.
func PullRepos(pulls []TaskPull) int {
	var repos []string
	for _, p := range pulls {
		if r := strings.ToLower(p.Repo); !slices.Contains(repos, r) {
			repos = append(repos, r)
		}
	}
	return len(repos)
}

// pullOf says whether a pull request belongs to a task.
func pullOf(p *model.PullRequest, t *model.Task, named *regexp.Regexp) bool {
	if p.Task == t.Key || p.Key == t.Key || (p.Link != "" && slices.Contains(t.TrackerPulls, p.Link)) {
		return true
	}
	if p.Task != "" { // one a task holds is that task's
		return false
	}
	return named.MatchString(strings.ToUpper(p.Head)) || named.MatchString(p.Title) || named.MatchString(p.Description)
}

// keyPattern finds a tracker key named as a word of its own: PAY-12 is not
// named by PAY-123 or XPAY-12.
func keyPattern(key string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^A-Za-z0-9])` + regexp.QuoteMeta(key) + `($|[^0-9])`)
}

func pullState(state string) string {
	switch state {
	case model.PRMerged:
		return PullMerged
	case model.PRDraft, model.PRReady:
		return PullDraft
	case PullClosed:
		return PullClosed
	}
	return PullOpen
}

func pullReview(p *model.PullRequest) string {
	switch {
	case p.State == model.PRChanges:
		return "changes asked"
	case p.State == model.PRApproved:
		return "approved"
	case p.State == model.PRPublished && p.Review == "required":
		return "review needed"
	}
	return ""
}
