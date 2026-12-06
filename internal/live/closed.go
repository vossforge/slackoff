// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// metaClosed keeps the pull requests the owner closed from the app, with the
// reason the owner gave: the code host keeps the comment, and the app shows
// the reason on the closed one in its lists.
const metaClosed = "pulls.closed"

// How long and how many closed pull requests are kept.
const (
	closedKept = 30 * 24 * time.Hour
	closedMax  = 100
)

// closedOnes returns what is kept, newest first.
func (l *Live) closedOnes() []model.PullRequest {
	var list []model.PullRequest
	if raw, ok, _ := l.o.Store.Meta(metaClosed); ok && raw != "" {
		_ = json.Unmarshal([]byte(raw), &list)
	}
	return list
}

// keepClosed remembers a pull request the owner just closed, and why.
func (l *Live) keepClosed(pr model.PullRequest, reason string, at time.Time) {
	at = at.UTC()
	kept := model.PullRequest{
		ID: pr.ID, Task: pr.Task, Key: pr.Key, Number: pr.Number, Kind: pr.Kind, Title: pr.Title, Repo: pr.Repo,
		State: model.PRClosed, Link: pr.Link, Head: pr.Head, Base: pr.Base, Yours: pr.Yours, Host: pr.Host,
		Reviewers: []model.Reviewer{}, Updated: at, CloseReason: reason, ClosedAt: &at,
	}
	list := slices.DeleteFunc(l.closedOnes(), func(p model.PullRequest) bool { return p.ID == pr.ID })
	list = append([]model.PullRequest{kept}, list...)
	if len(list) > closedMax {
		list = list[:closedMax]
	}
	if data, err := json.Marshal(list); err == nil {
		_ = l.o.Store.SetMeta(metaClosed, string(data))
	}
}

// closedPulls are the ones closed lately that the code host does not list
// as open again: one reopened there is open, and its reason is old news.
func (l *Live) closedPulls(f *model.Facts) []model.PullRequest {
	open := map[string]bool{}
	for _, list := range [][]model.PullRequest{f.PullRequests, f.OtherPulls} {
		for _, p := range list {
			open[p.ID] = true
		}
	}
	var out []model.PullRequest
	for _, p := range l.closedOnes() {
		if open[p.ID] || p.ClosedAt == nil || f.FetchedAt.Sub(*p.ClosedAt) > closedKept {
			continue
		}
		out = append(out, p)
	}
	return out
}

// closeComment is what goes to the pull request when the owner closes it:
// the reason, said as the owner's comment.
func closeComment(reason string) string { return "Closing: " + reason }
