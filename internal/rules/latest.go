// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"slices"
	"sort"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// Tasks are listed newest first, everywhere: on the board, in the lists,
// on the phones. Newest is the task's latest activity: the last change to
// it or its ticket, the assistant's last turn on it, a pull request or a
// comment on one, a question it asked; when nothing says, when it was made.
// The server works the time out once (TaskView.Latest) and every client
// sorts by it the same way (NewestFirst here; newest in the web
// client, newestFirst on the phones), so they agree.

// latestActivity is, by task key, the newest time something happened to it.
func latestActivity(f *model.Facts, now time.Time) map[string]time.Time {
	out := map[string]time.Time{}
	see := func(key string, at time.Time) {
		if key == "" || at.IsZero() || at.After(now) { // a time to come says nothing about what happened
			return
		}
		if at.After(out[key]) {
			out[key] = at
		}
	}
	for i := range f.Tasks {
		t := &f.Tasks[i]
		see(t.Key, t.Updated)
		for _, at := range t.StageDates {
			if at != nil {
				see(t.Key, *at)
			}
		}
		if t.AssistantNow != nil {
			see(t.Key, t.AssistantNow.Since)
		}
		if t.LastAnswer != nil {
			see(t.Key, t.LastAnswer.Time)
		}
		for _, s := range t.Steps {
			see(t.Key, s.Time)
		}
		if t.Awaiting != nil {
			see(t.Key, t.Awaiting.Since)
		}
	}
	prTask := map[string]string{}
	for _, pr := range f.PullRequests {
		prTask[pr.ID] = pr.Task
		see(pr.Task, pr.Updated)
	}
	for _, th := range f.ReviewerThreads {
		see(prTask[th.PR], th.Time)
	}
	for _, q := range f.Questions {
		see(q.Task, q.Asked)
	}
	for _, a := range f.Activity {
		see(a.Task, a.Time)
	}
	for _, a := range f.Assistant.Agents {
		see(a.Task, a.Since)
	}
	return out
}

// NewestFirst is a copy of tasks, newest first by their Latest in tasks;
// a task with no time goes last, and tasks of one time go by key.
func NewestFirst(list []model.Task, views map[string]TaskView) []model.Task {
	out := slices.Clone(list) // the facts' own list stays as it is
	at := func(k string) time.Time {
		if v := views[k]; v.Latest != nil {
			return *v.Latest
		}
		return time.Time{}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := at(out[i].Key), at(out[j].Key)
		if !a.Equal(b) {
			return a.After(b)
		}
		return out[i].Key < out[j].Key
	})
	return out
}
