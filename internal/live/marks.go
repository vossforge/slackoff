// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/store"
)

// The owner's own word on an error group (on it, checked, fine) is kept by
// the group's id, so the next read of the alerts shows it again. Where the
// error was raised in the team chat, the word goes there too, as the owner's
// reaction on the newest alert's message: 👀 for on it, ✅ for checked, 👍
// for fine. The owner may also reply in the alert's thread, and keep a note
// of their own on the error, which stays in the app.

const (
	metaErrorMarks = "errors.marks"
	maxErrorMarks  = 200
	// markGrace is how long after the owner's "on it" or "checked" the
	// same error may come again without taking the mark away.
	markGrace = 30 * time.Minute
)

// markEmoji is the reaction in the chat that says each mark.
var markEmoji = map[string]string{"on_it": "👀", "checked": "✅", "fine": "👍"}

type errorMark struct {
	Mark string    `json:"mark,omitempty"`
	At   time.Time `json:"at"` // when the mark was put
	// On is the chat message that carries the owner's reaction Put; Here
	// says the chat does not show the mark as it is in the app.
	On   string `json:"on,omitempty"`
	Put  string `json:"put,omitempty"`
	Here bool   `json:"here,omitempty"`
	// Note is the owner's own, only in the app; Reply, the last reply
	// sent in the alert's thread.
	Note      string     `json:"note,omitempty"`
	NoteAt    *time.Time `json:"noteAt,omitempty"`
	Reply     string     `json:"reply,omitempty"`
	RepliedAt *time.Time `json:"repliedAt,omitempty"`
	// Touched is the owner's last change of any of it, for which go first
	// past the cap.
	Touched time.Time `json:"touched,omitzero"`
}

func (m errorMark) empty() bool {
	return m.Mark == "" && m.Put == "" && m.Note == "" && m.Reply == ""
}

func (m errorMark) last() time.Time {
	if m.Touched.After(m.At) {
		return m.Touched
	}
	return m.At
}

func (l *Live) errorMarks() map[string]errorMark {
	out := map[string]errorMark{}
	if text, ok, _ := l.o.Store.Meta(metaErrorMarks); ok {
		_ = json.Unmarshal([]byte(text), &out)
	}
	return out
}

// changeErrorMark changes what is kept of one error group and saves it.
func (l *Live) changeErrorMark(id string, change func(*errorMark)) error {
	l.cmu.Lock()
	defer l.cmu.Unlock()
	all := l.errorMarks()
	m := all[id]
	change(&m)
	m.Touched = l.o.Now().UTC()
	delete(all, id)
	if !m.empty() {
		all[id] = m
	}
	if len(all) > maxErrorMarks { // the oldest go first
		ids := make([]string, 0, len(all))
		for id := range all {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return all[ids[i]].last().Before(all[ids[j]].last()) })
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

// shownGroup is the error group the owner acts on, as the reads found it.
func shownGroup(id string, shown []model.ErrorGroup) (model.ErrorGroup, bool) {
	for _, g := range shown {
		if g.ID == id {
			return g, true
		}
	}
	return model.ErrorGroup{}, false
}

// chatAlert is the message in the team chat of the group's newest alert
// raised there; empty when none was.
func chatAlert(g model.ErrorGroup) string {
	var at time.Time
	var out string
	for _, a := range g.Alerts {
		if a.Chat != "" && (out == "" || a.Time.After(at)) {
			at, out = a.Time, a.Chat
		}
	}
	return out
}

// markError keeps the owner's word on one error group; an empty mark
// takes it back. The reaction in the chat follows in the background: the
// mark is the owner's at once, however long the chat takes.
func (l *Live) markError(a action.Action, shown []model.ErrorGroup) error {
	g, ok := shownGroup(a.ID, shown)
	if !ok {
		return refuse("this error is not there anymore")
	}
	err := l.changeErrorMark(a.ID, func(m *errorMark) {
		m.Mark, m.At = a.Mark, l.o.Now().UTC()
		if a.Mark == "" {
			m.At = time.Time{}
		}
	})
	if err != nil {
		return err
	}
	target := chatAlert(g)
	go func() {
		defer l.changed()
		l.markInChat(a.ID, target)
	}()
	return nil
}

// markInChat makes the owner's reaction in the chat say the mark the app
// keeps for the group: the old reaction is taken off where the connector
// can, and the mark's own put on the newest alert. What the chat cannot
// show is said quietly on the error.
func (l *Live) markInChat(id, target string) {
	l.smu.Lock()
	defer l.smu.Unlock()
	m, ok := l.errorMarks()[id]
	if !ok {
		return
	}
	want := markEmoji[m.Mark]
	if m.Put == want && (want == "" || m.On == target) {
		_ = l.changeErrorMark(id, func(m *errorMark) { m.Here = false })
		return
	}
	var react, unreact string
	if engine, _, err := l.pick(""); err == nil {
		_, react, unreact = chatTools(l.knownTools(engine.ID))
	}
	on, put := m.On, m.Put
	if put != "" && unreact != "" && l.takeErrorReaction(on, put, unreact) == nil {
		on, put = "", ""
	}
	here := false
	switch {
	case want == "":
		here = put != "" // the old one stays: the connector cannot take it off
	case target == "" || react == "":
		here = true
	default:
		channel, ts, _ := strings.Cut(target, "/")
		if l.sendInChat(react, fmt.Sprintf("Add the reaction %q (%s) to the message %s in the channel %s, as the owner.", emojiNames[want], want, ts, channel)) == nil {
			on, put = target, want // an old one the connector could not take off is left as it is
		} else {
			here = true
		}
	}
	_ = l.changeErrorMark(id, func(m *errorMark) { m.On, m.Put, m.Here = on, put, here })
}

// takeErrorReaction removes the owner's reaction from an alert's message.
// The caller holds smu.
func (l *Live) takeErrorReaction(on, emoji, tool string) error {
	channel, ts, _ := strings.Cut(on, "/")
	return l.sendInChat(tool, fmt.Sprintf("Remove the owner's reaction %q (%s) from the message %s in the channel %s.", emojiNames[emoji], emoji, ts, channel))
}

// replyError sends the owner's reply into the thread of the error's newest
// alert in the chat, as the owner, and keeps it to show on the error.
func (l *Live) replyError(a action.Action, shown []model.ErrorGroup) error {
	text := strings.TrimSpace(a.Text)
	if text == "" {
		return refuse("the reply is empty")
	}
	g, ok := shownGroup(a.ID, shown)
	if !ok {
		return refuse("this error is not there anymore")
	}
	target := chatAlert(g)
	if target == "" {
		return refuse("this error was not raised in the team chat: there is no thread to reply in")
	}
	engine, _, err := l.pick("")
	if err != nil {
		return refuse("choose Claude Code or Codex first")
	}
	tool, _, _ := chatTools(l.knownTools(engine.ID))
	if tool == "" {
		return l.chatMissing(engine.ID, "the team chat's connector cannot send a message")
	}
	channel, ts, _ := strings.Cut(target, "/")
	what := fmt.Sprintf("Send this reply of the owner in the channel %s, in the thread of the message %s, as the owner's own message. The text, exactly, between the lines:\n---\n%s\n---", channel, ts, text)
	l.smu.Lock()
	defer l.smu.Unlock()
	if err := l.sendInChat(tool, what); err != nil {
		return err
	}
	now := l.o.Now().UTC()
	return l.changeErrorMark(a.ID, func(m *errorMark) { m.Reply, m.RepliedAt = text, &now })
}

// noteError keeps the owner's own note on an error, only in the app; an
// empty note takes it away.
func (l *Live) noteError(a action.Action, shown []model.ErrorGroup) error {
	if _, ok := shownGroup(a.ID, shown); !ok {
		return refuse("this error is not there anymore")
	}
	text := strings.TrimSpace(a.Text)
	now := l.o.Now().UTC()
	return l.changeErrorMark(a.ID, func(m *errorMark) {
		m.Note, m.NoteAt = text, &now
		if text == "" {
			m.NoteAt = nil
		}
	})
}

// markGroups shows the owner's word on the error groups. A group is one
// error, by its fingerprint, over all days; a mark made when groups were
// still one per day ("2026-03-01-<fingerprint>") counts too, the newest
// of them. "Fine" holds for good; "on it" and "checked" hold until the
// error comes again later than markGrace after the mark: an error that
// keeps firing while the owner looks into it does not take the mark away.
// The owner's mark is theirs, not someone's reaction in the channel: the
// row keeps its place in the list. The note and the reply always show.
func (l *Live) markGroups(groups []model.ErrorGroup) {
	marks := l.errorMarks()
	byID := map[string]errorMark{}
	for id, m := range marks {
		if len(id) > 11 && id[4] == '-' && id[7] == '-' && id[10] == '-' {
			id = id[11:]
		}
		if old, ok := byID[id]; !ok || m.last().After(old.last()) {
			byID[id] = m
		}
	}
	for i := range groups {
		g := &groups[i]
		m, ok := byID[g.ID]
		if !ok {
			continue
		}
		g.Note, g.NoteAt, g.Reply, g.RepliedAt = m.Note, m.NoteAt, m.Reply, m.RepliedAt
		switch {
		case m.Mark == "":
			if m.Here && m.Put != "" {
				g.MarkChat = "left"
			}
		case m.Mark != "fine" && lastAlert(*g).After(m.At.Add(markGrace)):
		default:
			g.Mark = m.Mark
			if m.Here {
				g.MarkChat = "here"
			}
		}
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
