// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/store"
)

// The owner's own word on an error group (on it, checked, fine) is kept by
// the group's id, so the next read of the alerts shows it again. The alert
// channel itself is not touched.

const (
	metaErrorMarks = "errors.marks"
	maxErrorMarks  = 200
	// markGrace is how long after the owner's "on it" or "checked" the
	// same error may come again without taking the mark away.
	markGrace = 30 * time.Minute
)

type errorMark struct {
	Mark string    `json:"mark"`
	At   time.Time `json:"at"`
}

func (l *Live) errorMarks() map[string]errorMark {
	out := map[string]errorMark{}
	if text, ok, _ := l.o.Store.Meta(metaErrorMarks); ok {
		_ = json.Unmarshal([]byte(text), &out)
	}
	return out
}

// markError keeps the owner's word on one error group; an empty mark
// takes it back.
func (l *Live) markError(a action.Action, shown []model.ErrorGroup) error {
	known := false
	for _, g := range shown {
		known = known || g.ID == a.ID
	}
	if !known {
		return refuse("this error is not there anymore")
	}
	l.cmu.Lock()
	defer l.cmu.Unlock()
	all := l.errorMarks()
	delete(all, a.ID)
	if a.Mark != "" {
		all[a.ID] = errorMark{Mark: a.Mark, At: l.o.Now().UTC()}
	}
	if len(all) > maxErrorMarks { // the oldest go first
		ids := make([]string, 0, len(all))
		for id := range all {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return all[ids[i]].At.Before(all[ids[j]].At) })
		for _, id := range ids[:len(all)-maxErrorMarks] {
			delete(all, id)
		}
	}
	text, err := json.Marshal(all)
	if err != nil {
		return refuse("the mark could not be saved")
	}
	return l.o.Store.SetMeta(metaErrorMarks, string(text))
}

// markGroups shows the owner's word on the error groups. A group is one
// error, by its fingerprint, over all days; a mark made when groups were
// still one per day ("2026-03-01-<fingerprint>") counts too, the newest
// of them. "Fine" holds for good; "on it" and "checked" hold until the
// error comes again later than markGrace after the mark: an error that
// keeps firing while the owner looks into it does not take the mark away.
// The owner's mark is theirs, not a reaction in the channel: the row keeps
// its place in the list.
func (l *Live) markGroups(groups []model.ErrorGroup) {
	marks := l.errorMarks()
	byID := map[string]errorMark{}
	for id, m := range marks {
		if len(id) > 11 && id[4] == '-' && id[7] == '-' && id[10] == '-' {
			id = id[11:]
		}
		if old, ok := byID[id]; !ok || m.At.After(old.At) {
			byID[id] = m
		}
	}
	for i := range groups {
		g := &groups[i]
		m, ok := byID[g.ID]
		if !ok || (m.Mark != "fine" && lastAlert(*g).After(m.At.Add(markGrace))) {
			continue
		}
		g.Mark = m.Mark
	}
}

// lastAlert is when the group's error came last.
func lastAlert(g model.ErrorGroup) time.Time {
	var last time.Time
	for _, a := range g.Alerts {
		if a.Time.After(last) {
			last = a.Time
		}
	}
	return last
}

// --- a task's merge conflict ---

const fixConflictsRequest = `The pull request of this task has merge conflicts with its base branch. Merge the fresh base branch into the task's branch, resolve the conflicts so that both sides' intent is kept, run the tests of the code you touched, and commit the merge.
Push only the task's own branch, and only if you are allowed to; never the base branch, never with force.`

// fixConflicts asks the task's assistant to merge the base and resolve
// the conflicts, as if the owner had written it in the task's chat.
func (l *Live) fixConflicts(a action.Action) error {
	t, ok, _ := l.o.Store.Task(a.Task)
	switch {
	case !ok:
		return refuse("this task no longer exists")
	case t.Branch == "" || t.Phase == phaseNew || t.Phase == phasePlan:
		return refuse("nothing was built for this task yet")
	}
	if err := l.tellTaskAs(action.Action{Type: "task.message", Task: t.Key, Text: fixConflictsRequest}, "event", "You asked the assistant to resolve the merge conflicts."); err != nil {
		return err
	}
	now, tip := l.o.Now().UTC(), l.look(t, false).Tip
	l.update(t.Key, func(t *store.Task) { t.ConflictAsked, t.ConflictTip = &now, tip })
	return nil
}
