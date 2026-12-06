// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

type harness struct {
	*Mock
	t       *testing.T
	clock   time.Time
	pending []timer
	changes int
}

type timer struct {
	d time.Duration
	f func()
}

func newHarness(t *testing.T, path string) *harness {
	t.Helper()
	h := &harness{t: t, clock: time.Date(2030, 5, 14, 12, 0, 0, 0, time.UTC)}
	m, err := New(Options{Path: path, Now: func() time.Time { return h.clock }, Later: func(d time.Duration, f func()) { h.pending = append(h.pending, timer{d, f}) }})
	if err != nil {
		t.Fatal(err)
	}
	m.Subscribe(func() { h.changes++ })
	h.Mock = m
	return h
}

// elapse moves the clock and runs what the pretend assistant scheduled.
func (h *harness) elapse() []time.Duration {
	var ran []time.Duration
	for len(h.pending) > 0 {
		p := h.pending[0]
		h.pending = h.pending[1:]
		h.clock = h.clock.Add(p.d)
		p.f()
		ran = append(ran, p.d)
	}
	return ran
}

func (h *harness) do(a action.Action) error {
	h.t.Helper()
	_, err := h.Do(a)
	return err
}

func (h *harness) mustDo(a action.Action) {
	h.t.Helper()
	if err := h.do(a); err != nil {
		h.t.Fatalf("%s refused: %v", a.Type, err)
	}
}

func (h *harness) refused(a action.Action, want string) {
	h.t.Helper()
	err := h.do(a)
	if err == nil || !strings.Contains(err.Error(), want) {
		h.t.Fatalf("%s: error = %v, want it to contain %q", a.Type, err, want)
	}
}

func (h *harness) derived() (model.Facts, rules.Derived) {
	f := h.Facts()
	return f, rules.Derive(&f, h.clock)
}

func findPR(f model.Facts, id string) model.PullRequest {
	for _, p := range f.PullRequests {
		if p.ID == id {
			return p
		}
	}
	return model.PullRequest{}
}

func findTask(f model.Facts, key string) model.Task {
	for _, t := range f.Tasks {
		if t.Key == key {
			return t
		}
	}
	return model.Task{}
}

const (
	localReady = "lantern/api@agent/LAN-204-saved-cards"
	approved   = "lantern/api#405"
	docsBehind = "lantern/docs#77"
)

func TestSeedShowsEveryKindOfTurn(t *testing.T) {
	h := newHarness(t, "")
	_, d := h.derived()
	want := map[string]rules.Turn{
		"LAN-204": rules.Mine, "LAN-198": rules.Mine, "LAN-187": rules.Mine, "LAN-221": rules.Mine,
		"LAN-232": rules.Mine, "LAN-228": rules.Colleagues,
		"LAN-211": rules.Assistant, "LAN-219": rules.Assistant,
		"LAN-176": rules.Problem, "LAN-223": rules.Decision,
		"LAN-169": rules.Idle,
		"LAN-215": rules.NotStarted, "LAN-230": rules.NotStarted, "LAN-150": rules.Done,
		"LAN-250": rules.NotStarted, "LAN-251": rules.NotStarted,
		// begun outside the app: what their pull requests say, whatever the tracker calls the state
		"LAN-252": rules.Colleagues, "LAN-253": rules.Mine, "LAN-254": rules.Idle, "LAN-255": rules.Idle, "LAN-256": rules.Done,
	}
	seen := map[rules.Turn]bool{}
	for key, turn := range want {
		if got := d.Tasks[key]; got.Turn != turn {
			t.Errorf("%s: turn = %q (%s), want %q", key, got.Turn, got.Text, turn)
		}
		seen[turn] = true
	}
	if len(d.Tasks) != len(want) {
		t.Errorf("the seed has %d tasks, the test knows %d", len(d.Tasks), len(want))
	}
	if d.Tasks["LAN-176"].Problem == "" {
		t.Error("LAN-176 should show its failing checks next to the owner's action")
	}
	for _, turn := range []rules.Turn{rules.Mine, rules.Assistant, rules.Problem, rules.Decision, rules.Idle, rules.NotStarted, rules.Done} {
		if !seen[turn] {
			t.Errorf("no task shows the turn %q", turn)
		}
	}
	colleagues := false
	for _, v := range d.PRs {
		colleagues = colleagues || v.Turn == rules.Colleagues
	}
	if !colleagues {
		t.Error("no pull request waits for colleagues")
	}
	if d.Home.Count == 0 || d.Live.State != "working" || d.Live.Count != 2 {
		t.Errorf("home count = %d, live = %+v", d.Home.Count, d.Live)
	}
}

func TestSeedTimesAreRelativeToNow(t *testing.T) {
	h := newHarness(t, "")
	f := h.Facts()
	if age := h.clock.Sub(findTask(f, "LAN-211").AssistantNow.Since); age != 14*time.Minute {
		t.Fatalf("age = %v, want 14m", age)
	}
	if !f.FetchedAt.Equal(h.clock) {
		t.Fatalf("fetched at %v", f.FetchedAt)
	}
}

// The test data's agents lead to the task they work on, as the ones started later do.
func TestSeedAgentsLeadWhereTheyWork(t *testing.T) {
	h := newHarness(t, "")
	for _, a := range h.Facts().Assistant.Agents {
		if a.Place == nil || a.Place.Kind != "task" || a.Place.ID != a.Task {
			t.Errorf("%s leads to %+v", a.ID, a.Place)
		}
	}
}

// Every error of the test data says all a source can say of it, so the
// opened error shows each line.
func TestSeedErrorsHaveFullDetails(t *testing.T) {
	h := newHarness(t, "")
	groups := h.Facts().Errors.Groups
	if len(groups) == 0 {
		t.Fatal("the test data has no errors")
	}
	for _, g := range groups {
		d := g.Detail
		if d == nil || d.Message == "" || d.Stack == "" || d.Where == "" || d.Service == "" || d.Environment == "" || d.Count == 0 ||
			d.FirstSeen == nil || d.LastSeen == nil {
			t.Errorf("%s: detail = %+v", g.ID, d)
			continue
		}
		if d.FirstSeen.After(*d.LastSeen) || d.LastSeen.After(h.clock) {
			t.Errorf("%s: seen from %v to %v, now %v", g.ID, d.FirstSeen, d.LastSeen, h.clock)
		}
	}
}

// In the test data the owner replies under an error raised in the chat and
// keeps a note of their own on it; an empty note takes it away.
func TestTheOwnerRepliesUnderAnErrorAndNotesIt(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "error.reply", ID: "payment-timeout", Text: "Looking"})
	h.mustDo(action.Action{Type: "error.note", ID: "payment-timeout", Text: "Provider deploys"})
	var g model.ErrorGroup
	for _, x := range h.Facts().Errors.Groups {
		if x.ID == "payment-timeout" {
			g = x
		}
	}
	if g.Reply != "Looking" || g.RepliedAt == nil || g.Note != "Provider deploys" || g.NoteAt == nil || g.Alerts[0].Chat == "" {
		t.Fatalf("after the reply and the note: %+v", g)
	}
	h.mustDo(action.Action{Type: "error.note", ID: "payment-timeout"})
	h.refused(action.Action{Type: "error.note", ID: "nope", Text: "x"}, "")
}

func TestFactsAreAPrivateCopyWithoutNoteTexts(t *testing.T) {
	h := newHarness(t, "")
	f := h.Facts()
	f.Tasks[0].Title = "changed by the caller"
	if h.Facts().Tasks[0].Title == "changed by the caller" {
		t.Fatal("the caller could change the source's state")
	}
	for _, p := range f.Projects {
		for _, n := range p.Notes {
			if n.Markdown != "" {
				t.Fatal("knowledge note texts are read on demand, not sent with every snapshot")
			}
		}
	}
	if n, ok := h.Note("checkout", "guest-checkout-rules"); !ok || !strings.Contains(n.Markdown, "e-mail comes first") {
		t.Fatalf("note = %+v", n)
	}
}

func TestEverySeedDiffParses(t *testing.T) {
	h := newHarness(t, "")
	f := h.Facts()
	n := 0
	for _, p := range f.PullRequests {
		files, ok := h.Diff(p.ID)
		if !ok {
			t.Fatalf("%s: no diff answer", p.ID)
		}
		if p.Diff != "" && len(files) == 0 {
			t.Fatalf("%s: %s did not parse", p.ID, p.Diff)
		}
		n += len(files)
	}
	if _, ok := h.Diff("nope"); ok {
		t.Fatal("an unknown id has a diff")
	}
	if n < 6 {
		t.Fatalf("only %d files in all diffs", n)
	}
}

func TestStartingATaskBeginsWithAPlanAndNoCode(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "task.start", Task: "LAN-215"})
	f, d := h.derived()
	if task := findTask(f, "LAN-215"); !task.Started || task.Stage != 0 {
		t.Fatalf("task = %+v", task)
	}
	if got := d.Tasks["LAN-215"]; got.Turn != rules.Assistant {
		t.Fatalf("right after start: turn = %q", got.Turn)
	}
	h.refused(action.Action{Type: "task.start", Task: "LAN-215"}, "already started")
	h.elapse()
	f, d = h.derived()
	if findTask(f, "LAN-215").Plan == "" {
		t.Fatal("no plan")
	}
	for _, p := range f.PullRequests {
		if p.Task == "LAN-215" {
			t.Fatal("code appeared before the owner saw the plan")
		}
	}
	if got := d.Tasks["LAN-215"]; got.Turn != rules.Mine || got.Actions[0].Kind != "plan" {
		t.Fatalf("after the plan: %+v", got)
	}

	// the plan is the owner's to rewrite while it waits for their yes, and only then
	h.mustDo(action.Action{Type: "task.plan", Task: "LAN-215", Text: " 1. Only the field. "})
	if got := findTask(h.Facts(), "LAN-215").Plan; got != "1. Only the field." {
		t.Fatalf("the plan the owner wrote = %q", got)
	}
	h.refused(action.Action{Type: "task.plan", Task: "LAN-204", Text: "x"}, "no plan to change")
	h.refused(action.Action{Type: "task.plan", Task: "nope", Text: "x"}, "no longer exists")
}

func TestLineNoteGoesToTheAssistantAndComesBackFixed(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "note.add", PR: localReady, File: "payments/cards.go", Line: 3, Side: "new", Text: "Rename this."})
	_, d := h.derived()
	if v := d.PRs[localReady]; v.Turn != rules.Assistant || v.UnfixedNotes != 1 {
		t.Fatalf("with a new note: %+v", v)
	}
	h.refused(action.Action{Type: "task.approve", Task: "LAN-204"}, "not fixed yet")
	if ran := h.elapse(); len(ran) != 1 || ran[0] != NoteFixDelay {
		t.Fatalf("timers = %v, want one of %v", ran, NoteFixDelay)
	}
	f, d := h.derived()
	if v := d.PRs[localReady]; v.Turn != rules.Mine || v.UnfixedNotes != 0 {
		t.Fatalf("after the fix: %+v", v)
	}
	last := f.LineNotes[len(f.LineNotes)-1]
	if last.Status != model.NoteFixed || last.Reply == "" {
		t.Fatalf("note = %+v", last)
	}
}

func TestStoppingOneAgentLeavesTheOthersRunning(t *testing.T) {
	h := newHarness(t, "")
	agents := h.Facts().Assistant.Agents
	if len(agents) < 2 {
		t.Fatalf("the seed should start with two agents, got %d", len(agents))
	}
	h.mustDo(action.Action{Type: "assistant.stop", ID: agents[0].ID})
	left := h.Facts().Assistant
	if len(left.Agents) != len(agents)-1 || left.Agents[0].ID != agents[1].ID {
		t.Fatalf("after stopping %s the agents are %+v", agents[0].ID, left.Agents)
	}
	if left.Paused {
		t.Fatal("stopping an agent paused the assistant")
	}
}

func TestANewChatForgetsTheOldOne(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "ask", Scope: "general", Text: "hello"})
	if c, _ := h.Conversation("general"); len(c.Turns) == 0 {
		t.Fatal("the question was not kept")
	}
	h.mustDo(action.Action{Type: "conversation.new", Scope: "general"})
	if c, _ := h.Conversation("general"); len(c.Turns) != 0 {
		t.Fatalf("a new chat still has %d turns", len(c.Turns))
	}
}

func TestTheOwnerSaysHowToBeTalkedToAndSwitchesTheCleanupOff(t *testing.T) {
	h := newHarness(t, "")
	style, off := "Short answers, in plain words.", false
	h.mustDo(action.Action{Type: "settings.update", Settings: &action.SettingsPatch{AnswerStyle: &style, Cleanup: &off}})
	if s := h.Facts().Settings; s.AnswerStyle != style || !s.Schedule.NoCleanup {
		t.Fatalf("settings after the change: %+v", s)
	}
}

func TestRemovingFromTheQueue(t *testing.T) {
	h := newHarness(t, "")
	queue := h.Facts().Queue
	if len(queue) < 2 {
		t.Fatalf("the seed should queue at least two things, got %d", len(queue))
	}
	h.mustDo(action.Action{Type: "queue.remove", Task: queue[0].Task, Text: queue[0].Text})
	left := h.Facts().Queue
	if len(left) != len(queue)-1 || left[0].Text != queue[1].Text {
		t.Fatalf("after removing the first, the queue is %+v", left)
	}
	h.refused(action.Action{Type: "queue.remove", Text: "nothing like this"}, "no longer exists")
}

func TestTheOwnerAnswersInTheirOwnWords(t *testing.T) {
	h := newHarness(t, "")
	f := h.Facts()
	var chat, key string
	for _, c := range f.Chat.Items {
		if c.Kind == "wants_reply" {
			chat = c.ID
		}
	}
	for _, task := range f.Tasks {
		if x, _ := h.TaskExtras(task.Key); x.Ticket != nil && len(x.Ticket.Comments) > 0 {
			key = task.Key
		}
	}
	if chat == "" || key == "" {
		t.Fatal("the seed needs a chat message that wants a reply and a ticket with a comment")
	}

	h.mustDo(action.Action{Type: "chat.reply", ID: chat, Text: " Yes, it does. "})
	_, d := h.derived()
	for _, id := range d.Home.Chat {
		if id == chat {
			t.Fatal("the answered message is still waiting on Home")
		}
	}
	h.refused(action.Action{Type: "chat.reply", ID: "nope", Text: "x"}, "no longer exists")

	before, _ := h.TaskExtras(key)
	h.mustDo(action.Action{Type: "ticket.comment", Task: key, Text: "Cached for a minute."})
	after, _ := h.TaskExtras(key)
	if n := len(after.Ticket.Comments); n != len(before.Ticket.Comments)+1 || after.Ticket.Comments[n-1].Text != "Cached for a minute." {
		t.Fatalf("comments after mine: %+v", after.Ticket.Comments)
	}

	h.mustDo(action.Action{Type: "line.comment", PR: approved, File: "pricing/tax.go", Line: 1, Side: "new", Text: "Why here?"})
	notes := h.Facts().LineNotes
	if last := notes[len(notes)-1]; last.Status != model.NotePosted || last.Text != "Why here?" {
		t.Fatalf("my comment was kept as %+v", last)
	}
}

func TestADialogueUnderALine(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "note.add", PR: localReady, File: "payments/cards.go", Line: 3, Side: "new", Text: "Why did you do this?"})
	note := func() model.LineNote { n := h.Facts().LineNotes; return n[len(n)-1] }
	id := note().ID
	h.elapse()
	if n := note(); len(n.Messages) != 2 || n.Messages[0].From != model.FromOwner || n.Messages[1].From != model.FromAssistant {
		t.Fatalf("after the first answer: %+v", n.Messages)
	}

	// the owner answers: it is the assistant's turn again, and the branch waits for it
	h.mustDo(action.Action{Type: "note.reply", ID: id, Text: "And why not simpler?"})
	if _, d := h.derived(); note().Status != model.NoteNew || d.PRs[localReady].UnfixedNotes != 1 {
		t.Fatalf("after the reply: %+v", note())
	}
	if ran := h.elapse(); len(ran) != 1 || ran[0] != ReplyDelay {
		t.Fatalf("timers = %v", ran)
	}
	if n := note(); n.Status != model.NoteAnswered || len(n.Messages) != 4 || n.Reply != n.Messages[3].Text {
		t.Fatalf("after the second answer: %+v", n)
	}

	// only the owner closes it, and can open it again
	h.mustDo(action.Action{Type: "note.resolve", ID: id})
	if note().Status != model.NoteResolved {
		t.Fatalf("after closing: %+v", note())
	}
	h.refused(action.Action{Type: "note.resolve", ID: "nope"}, "no longer exists")
	h.mustDo(action.Action{Type: "note.reopen", ID: id})
	if note().Status != model.NoteAnswered {
		t.Fatalf("after opening again: %+v", note())
	}
	h.refused(action.Action{Type: "note.reopen", ID: id}, "not closed")

	// closed before the answer came: nothing is added behind the owner's back, and opening it again brings the answer
	h.mustDo(action.Action{Type: "note.reply", ID: id, Text: "One more thing."})
	h.mustDo(action.Action{Type: "note.resolve", ID: id})
	h.elapse()
	if n := note(); n.Status != model.NoteResolved || len(n.Messages) != 5 {
		t.Fatalf("a closed dialogue was answered: %+v", n)
	}
	h.mustDo(action.Action{Type: "note.reopen", ID: id})
	h.elapse()
	if n := note(); n.Status != model.NoteAnswered || len(n.Messages) != 6 {
		t.Fatalf("after opening an unanswered dialogue: %+v", n)
	}
}

func TestANoteFromBeforeDialoguesShowsWhatWasSaid(t *testing.T) {
	h := newHarness(t, "")
	for _, n := range h.Facts().LineNotes {
		if len(n.Messages) == 0 || n.Messages[0].Text != n.Text || (n.Reply != "" && n.Messages[len(n.Messages)-1].Text != n.Reply) {
			t.Errorf("note %s has no dialogue: %+v", n.ID, n.Messages)
		}
	}
	h.mustDo(action.Action{Type: "line.comment", PR: localReady, File: "f", Line: 1, Side: "new", Text: "For the reviewers."})
	notes := h.Facts().LineNotes
	h.refused(action.Action{Type: "note.reply", ID: notes[len(notes)-1].ID, Text: "Hello?"}, "does not answer")
}

func TestACommentOnALocalBranchWaitsForPublishing(t *testing.T) {
	h := newHarness(t, "")
	var local model.PullRequest
	for _, p := range h.Facts().PullRequests {
		if p.Number == 0 && p.State == model.PRReady {
			local = p
			break
		}
	}
	if local.ID == "" {
		t.Fatal("the seed needs a local branch that is ready")
	}
	h.mustDo(action.Action{Type: "line.comment", PR: local.ID, File: "f", Line: 1, Side: "new", Text: "For the reviewers: this is on purpose."})
	last := func() model.LineNote { n := h.Facts().LineNotes; return n[len(n)-1] }
	if last().Status != model.NoteWaiting {
		t.Fatalf("a comment on a local branch was kept as %+v", last())
	}
	if _, d := h.derived(); d.PRs[local.ID].UnfixedNotes != 0 {
		t.Fatal("the owner's own comment must not count as a note the assistant still fixes")
	}
	h.mustDo(action.Action{Type: "task.approve", Task: local.Task})
	if last().Status != model.NoteWaiting { // the app pushes nothing, so nothing is posted either
		t.Fatalf("after the approval the comment is %+v", last())
	}
}

func TestRemindingSomeoneTheOwnerWaitsFor(t *testing.T) {
	h := newHarness(t, "")
	f := h.Facts()
	if len(f.WaitingAnswers) == 0 {
		t.Fatal("the seed needs an answer the owner waits for")
	}
	w := f.WaitingAnswers[0]
	h.mustDo(action.Action{Type: "remind", Scope: w.Project, ID: w.Person, About: w.About, Text: "Any news?"})
	if got := h.Facts().WaitingAnswers[0]; got.Reminded == nil || !got.Sent {
		t.Fatalf("after the reminder: %+v", got)
	}
	for _, p := range f.Projects {
		if p.Brief == nil || len(p.Brief.Blockers) == 0 {
			continue
		}
		b := p.Brief.Blockers[0]
		h.mustDo(action.Action{Type: "remind", Scope: p.ID, ID: b.Who, About: b.Text, Text: "Any news?"})
		for _, q := range h.Facts().Projects {
			if q.ID == p.ID && q.Brief.Blockers[0].Reminded == nil {
				t.Fatalf("the blocker was not marked: %+v", q.Brief.Blockers[0])
			}
		}
		h.refused(action.Action{Type: "remind", Scope: p.ID, ID: "nobody", About: b.Text, Text: "x"}, "no longer exists")
		return
	}
	t.Fatal("the seed needs a project overview with someone to wait for")
}

func TestADocumentWrittenFromATask(t *testing.T) {
	h := newHarness(t, "")
	var task model.Task
	for _, x := range h.Facts().Tasks {
		if x.Plan != "" {
			task = x
			break
		}
	}
	if task.Key == "" {
		t.Fatal("the seed needs a task with a plan")
	}
	h.refused(action.Action{Type: "document.write", Scope: "nope", Mode: "design"}, "no longer exists")
	h.refused(action.Action{Type: "document.write", Scope: "other", Task: task.Key, Mode: "design"}, "no longer exists") // a task of another project
	h.mustDo(action.Action{Type: "document.write", Scope: task.Project, Task: task.Key, Mode: "design", Text: "Keep it to one page."})
	last := func() model.KnowledgeNote {
		for _, p := range h.Facts().Projects {
			if p.ID == task.Project {
				return p.Notes[len(p.Notes)-1]
			}
		}
		return model.KnowledgeNote{}
	}
	if n := last(); !n.Writing || n.Title != "Design note: "+task.Title || n.Task != task.Key {
		t.Fatalf("while it is written the document is %+v", n)
	}
	h.elapse()
	n := last()
	if n.Writing || n.Markdown != "" {
		t.Fatalf("the finished document in the snapshot: %+v (its text is served on demand)", n)
	}
	full, ok := h.Note(task.Project, n.ID)
	if !ok || !strings.Contains(full.Markdown, "Keep it to one page.") || !strings.Contains(full.Markdown, "## Plan") {
		t.Fatalf("the document reads: %q", full.Markdown)
	}
	for _, x := range h.Facts().Tasks {
		if x.Key == task.Key {
			if a := x.Artefacts[len(x.Artefacts)-1]; a.Label != n.Title || !strings.HasSuffix(a.Link, "/"+n.ID) {
				t.Fatalf("the task does not list the document: %+v", a)
			}
		}
	}
}

func TestAReplyDraftedByTheAssistantAndAReaction(t *testing.T) {
	h := newHarness(t, "")
	item := func(id string) model.ChatItem {
		for _, c := range h.Facts().Chat.Items {
			if c.ID == id {
				return c
			}
		}
		t.Fatalf("no chat item %s", id)
		return model.ChatItem{}
	}
	first := h.Facts().Chat.Items[0]
	h.mustDo(action.Action{Type: "chat.draft", ID: first.ID, Text: "it works since Tuesday"})
	if c := item(first.ID); !c.Drafting || c.Draft != "" {
		t.Fatalf("while the assistant writes: %+v", c)
	}
	h.elapse()
	c := item(first.ID)
	if c.Drafting || !strings.Contains(c.Draft, "it works since Tuesday") || c.Reply != "" {
		t.Fatalf("the draft must wait for the owner, unsent: %+v", c)
	}
	h.mustDo(action.Action{Type: "chat.reply", ID: first.ID, Text: c.Draft})
	if c := item(first.ID); c.Draft != "" || c.Reply == "" {
		t.Fatalf("after sending: %+v", c)
	}

	second := h.Facts().Chat.Items[1]
	h.mustDo(action.Action{Type: "chat.react", ID: second.ID, Text: action.Reactions[0]})
	if c := item(second.ID); c.Reaction != action.Reactions[0] || c.ReactedAt == nil {
		t.Fatalf("after the reaction: %+v", c)
	}
	_, d := h.derived()
	for _, id := range d.Home.Chat {
		if id == second.ID {
			t.Fatal("a message the owner reacted to still waits on Home")
		}
	}
	// another emoji takes the place of the first; taken off, nothing is left
	h.mustDo(action.Action{Type: "chat.react", ID: second.ID, Text: action.Reactions[2]})
	if c := item(second.ID); c.Reaction != action.Reactions[2] {
		t.Fatalf("after changing the reaction: %+v", c)
	}
	h.mustDo(action.Action{Type: "chat.unreact", ID: second.ID})
	if c := item(second.ID); c.Reaction != "" || c.ReactedAt != nil {
		t.Fatalf("after removing the reaction: %+v", c)
	}
	h.refused(action.Action{Type: "chat.draft", ID: "nope"}, "no longer exists")
	h.refused(action.Action{Type: "chat.react", ID: "nope", Text: action.Reactions[0]}, "no longer exists")
	h.refused(action.Action{Type: "chat.unreact", ID: "nope"}, "no longer exists")
}

func TestHidingAChatMessageAndBringingItBack(t *testing.T) {
	h := newHarness(t, "")
	id := h.Facts().Chat.Items[0].ID
	onHome := func() bool {
		_, d := h.derived()
		for _, x := range append(d.Home.Chat, d.Home.Work...) {
			if x == id {
				return true
			}
		}
		return false
	}
	h.mustDo(action.Action{Type: "chat.hide", ID: id})
	if onHome() {
		t.Fatal("a hidden message is still on Home")
	}
	h.mustDo(action.Action{Type: "chat.unhide", ID: id})
	if !onHome() {
		t.Fatal("the message did not come back")
	}
	h.refused(action.Action{Type: "chat.hide", ID: "nope"}, "no longer exists")
}

func TestATaskFromAChatMessage(t *testing.T) {
	h := newHarness(t, "")
	var ask model.ChatItem
	for _, c := range h.Facts().Chat.Items {
		if c.Kind == "wants_work" {
			ask = c
		}
	}
	if ask.ID == "" || ask.Quote == "" || ask.TaskTitle == "" {
		t.Fatalf("the seed needs a request for work with the person's words and a title: %+v", ask)
	}
	before := len(h.Facts().Tasks)
	h.mustDo(action.Action{Type: "chat.task", ID: ask.ID, Text: " " + ask.TaskTitle + " "})
	f, d := h.derived()
	made := f.Tasks[len(f.Tasks)-1]
	if len(f.Tasks) != before+1 || made.Title != ask.TaskTitle || made.Project == "" || !strings.HasSuffix(made.Link, "/"+made.Key) {
		t.Fatalf("the new task is %+v", made)
	}
	for _, other := range f.Tasks[:before] {
		if other.Key == made.Key {
			t.Fatalf("the key %s is already taken", made.Key)
		}
	}
	if len(d.Home.Work) != 0 {
		t.Fatalf("a task covers the message now, yet Home still lists %v", d.Home.Work)
	}
	h.refused(action.Action{Type: "chat.task", ID: ask.ID, Text: "Again"}, "already covers")
	h.refused(action.Action{Type: "chat.task", ID: "nope", Text: "x"}, "no longer exists")
}

func TestTheOwnersReviewComments(t *testing.T) {
	h := newHarness(t, "")
	review := func(id string) model.ReviewRequest {
		for _, r := range h.Facts().ReviewRequests {
			if r.ID == id {
				return r
			}
		}
		t.Fatalf("no review %s", id)
		return model.ReviewRequest{}
	}
	h.refused(action.Action{Type: "review.submit", ID: "rr2", Verdict: "comment"}, "nothing to post")
	h.mustDo(action.Action{Type: "review.comment", ID: "rr2", File: "queue/retry.go", Line: 3, Side: "new", Text: " Why five? "})
	mine := review("rr2").Drafts[0]
	if !mine.Mine || mine.Text != "Why five?" || mine.Line != 3 || mine.Side != "new" {
		t.Fatalf("my comment was kept as %+v", mine)
	}
	h.mustDo(action.Action{Type: "review.editDraft", ID: "rr2", Draft: mine.ID, Text: "Why five attempts?"})
	if got := review("rr2").Drafts[0].Text; got != "Why five attempts?" {
		t.Fatalf("after editing: %q", got)
	}
	h.refused(action.Action{Type: "review.editDraft", ID: "rr2", Draft: "nope", Text: "x"}, "no longer exists")

	// comments only: they go out, the review itself stays open
	h.mustDo(action.Action{Type: "review.submit", ID: "rr2", Verdict: "comment", IncludeDrafts: true})
	if r := review("rr2"); r.Verdict != nil || len(r.Drafts) != 0 {
		t.Fatalf("after posting only comments: %+v", r)
	}
	h.mustDo(action.Action{Type: "review.submit", ID: "rr2", Verdict: "approve"})
	h.refused(action.Action{Type: "review.comment", ID: "rr2", File: "f", Line: 1, Text: "late"}, "already reviewed")
}

func TestLineNoteNeedsALocalBranch(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "note.add", PR: approved, File: "pricing/tax.go", Line: 1, Text: "x"}, "local branch")
	h.refused(action.Action{Type: "note.add", PR: "nope", File: "f", Text: "x"}, "no longer exists")
}

func TestMergeRefusals(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "pr.merge", PR: localReady}, "not published")
	h.refused(action.Action{Type: "pr.merge", PR: "lantern/api#398"}, "Checks are failing")
	h.mu.Lock()
	h.pr("lantern/api#412").Conflict = true // the seed has no conflict of its own
	h.mu.Unlock()
	h.refused(action.Action{Type: "pr.merge", PR: "lantern/api#412"}, "conflicts with main")
	h.refused(action.Action{Type: "pr.merge", PR: "lantern/web#388"}, "not approved")
	h.refused(action.Action{Type: "pr.merge", PR: docsBehind}, "must merge first")
	h.refused(action.Action{Type: "pr.merge", PR: "lantern/web#371"}, "already merged")
	if h.changes != 0 {
		t.Fatalf("a refused action told the clients something changed (%d times)", h.changes)
	}
}

func TestAskingForAReview(t *testing.T) {
	h := newHarness(t, "")
	const id = "lantern/web#388"
	h.refused(action.Action{Type: "pr.addReviewers", PR: localReady, Text: "elif"}, "not published")
	h.refused(action.Action{Type: "pr.addReviewers", PR: "lantern/web#371", Text: "elif"}, "already merged")
	h.refused(action.Action{Type: "pr.addReviewers", PR: id, Text: "nobody"}, "Nobody here is called")
	h.refused(action.Action{Type: "pr.addReviewers", PR: id, Text: "tomas"}, "asked already")

	// a first name, a login with the at sign, and somebody who answered before
	h.mustDo(action.Action{Type: "pr.addReviewers", PR: id, Text: "Elif, @jonas-weber priya"})
	f, _ := h.derived()
	verdicts := map[string]string{}
	for _, p := range f.PullRequests {
		if p.ID != id {
			continue
		}
		for _, r := range p.Reviewers {
			if _, twice := verdicts[r.Person]; twice {
				t.Fatalf("%s is listed twice", r.Person)
			}
			verdicts[r.Person] = r.Verdict
		}
	}
	for _, who := range []string{"tomas-lind", "elif-kaya", "jonas-weber", "priya-raman"} {
		if verdicts[who] != "silent" {
			t.Fatalf("%s should be asked and silent: %v", who, verdicts)
		}
	}
}

func TestMergingEverythingClosesTheTaskAFewSecondsLater(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "pr.merge", PR: approved})
	f, d := h.derived()
	if findPR(f, approved).State != model.PRMerged || !d.PRs[docsBehind].Mergeable {
		t.Fatal("the code change is merged, so the docs change should be mergeable now")
	}
	if len(h.pending) != 0 {
		t.Fatal("the task must not close while a change is still open")
	}
	h.mustDo(action.Action{Type: "pr.merge", PR: docsBehind})
	f, _ = h.derived()
	if task := findTask(f, "LAN-187"); task.Closed || task.Stage != 5 {
		t.Fatalf("right after the last merge: closed=%v stage=%d", task.Closed, task.Stage)
	}
	if ran := h.elapse(); len(ran) != 1 || ran[0] != CloseDelay {
		t.Fatalf("timers = %v", ran)
	}
	f, d = h.derived()
	if !findTask(f, "LAN-187").Closed || d.Tasks["LAN-187"].Turn != rules.Done {
		t.Fatal("the task did not close")
	}
}

func TestApproveHandsOverTheCommandAndPushesNothing(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "task.approve", Task: "LAN-204"})
	f, d := h.derived()
	for _, p := range f.PullRequests {
		if p.Task == "LAN-204" && p.State == model.PRReady && (!p.Approved || p.Number != 0 || !strings.HasPrefix(p.Publish, "git push -u origin ")) {
			t.Fatalf("%s: approved=%v number=%d publish=%q", p.ID, p.Approved, p.Number, p.Publish)
		}
	}
	if d.Tasks["LAN-204"].Turn != rules.Mine {
		t.Fatalf("turn = %q: publishing is the owner's", d.Tasks["LAN-204"].Turn)
	}
	h.refused(action.Action{Type: "task.approve", Task: "LAN-204"}, "Nothing is ready")
}

func TestClosingATaskSaysWhatIsLost(t *testing.T) {
	h := newHarness(t, "")
	c := findTask(h.Facts(), "LAN-204").Closing
	if c == nil || c.Safe {
		t.Fatalf("a task with a local branch closes safely: %+v", c)
	}
	h.refused(action.Action{Type: "task.close", Task: "LAN-204"}, "never published")
	h.mustDo(action.Action{Type: "task.close", Task: "LAN-204", Mode: action.CloseLose})
	if tk := findTask(h.Facts(), "LAN-204"); !tk.Closed || tk.Closing != nil {
		t.Fatalf("closed=%v closing=%+v", tk.Closed, tk.Closing)
	}
}

func TestQuestions(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "question.snooze", ID: "q1", Days: 1})
	_, d := h.derived()
	if d.Tasks["LAN-221"].Turn == rules.Mine && d.Tasks["LAN-221"].Actions[0].Kind == "answer" {
		t.Fatal("a snoozed question still asks")
	}
	h.clock = h.clock.Add(25 * time.Hour)
	_, d = h.derived()
	if len(d.Home.Questions) == 0 {
		t.Fatal("the question did not come back after the snooze")
	}
	h.mustDo(action.Action{Type: "question.answer", ID: "q1", Answer: "yes"})
	h.refused(action.Action{Type: "question.answer", ID: "q1", Answer: "no"}, "already answered")
	h.refused(action.Action{Type: "question.snooze", ID: "q1", Days: 1}, "already answered")
}

func TestReviewerReplies(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "thread.publish", ID: "t2"}, "no longer open")
	h.mustDo(action.Action{Type: "thread.publish", ID: "t1"})
	f := h.Facts()
	if th := f.ReviewerThreads[0]; th.Status != model.ThreadPublished || th.OwnerReply != th.DraftReply {
		t.Fatalf("publishing as is should post the draft: %+v", th)
	}
	h.refused(action.Action{Type: "thread.skip", ID: "t1"}, "no longer open")

	h = newHarness(t, "")
	h.mustDo(action.Action{Type: "thread.publish", ID: "t1", Text: "My own words."})
	if th := h.Facts().ReviewerThreads[0]; th.OwnerReply != "My own words." {
		t.Fatalf("the edited text should be posted: %q", th.OwnerReply)
	}

	h = newHarness(t, "")
	h.mustDo(action.Action{Type: "thread.skip", ID: "t1"})
	_, d := h.derived()
	if len(d.Home.Replies) != 0 {
		t.Fatal("a skipped thread is still on the owner's list")
	}
}

func TestAReviewersCommentHandedToTheAssistant(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "thread.work", ID: "t2", Mode: action.WorkQuick}, "no longer open")
	h.mustDo(action.Action{Type: "thread.work", ID: "t1", Mode: action.WorkQuick})
	c, ok := h.Conversation("task:LAN-198")
	if !ok || c.State != model.ConvWorking || !strings.Contains(c.Turns[len(c.Turns)-1].Text, "for a quick fix, without the second review") {
		t.Fatalf("the task's chat after the hand-over: %+v", c)
	}
	h.elapse()
	c, _ = h.Conversation("task:LAN-198")
	if last := c.Turns[len(c.Turns)-1]; c.State != model.ConvDone || last.Role != "assistant" || !strings.Contains(last.Text, "demo data") {
		t.Fatalf("the pretend assistant did not answer: %+v", last)
	}
	if th := h.Facts().ReviewerThreads[0]; th.Status != model.ThreadOpen {
		t.Fatalf("the comment is the owner's to answer still: %+v", th)
	}
}

func TestReviewVerdict(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "review.submit", ID: "rr2", Verdict: "changes"}, "needs a note")
	h.refused(action.Action{Type: "review.submit", ID: "rr2", Verdict: "changes", IncludeDrafts: true}, "needs a note")
	h.mustDo(action.Action{Type: "review.comment", ID: "rr2", File: "queue/retry.go", Line: 3, Side: "new", Text: "Why five?"})
	h.mustDo(action.Action{Type: "review.submit", ID: "rr2", Verdict: "changes", IncludeDrafts: true})
	f, d := h.derived()
	for _, r := range f.ReviewRequests {
		if r.ID == "rr2" && (r.Verdict == nil || len(r.Drafts) != 0) {
			t.Fatalf("posted drafts should be removed: %+v", r)
		}
	}
	if len(d.Home.Reviews) != 0 {
		t.Fatalf("reviews on home = %v", d.Home.Reviews)
	}
	h.refused(action.Action{Type: "review.submit", ID: "rr2", Verdict: "approve"}, "already reviewed")
}

func TestSignInIsGoodForEightHours(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "access.signIn", ID: "chat"})
	for _, a := range h.Facts().Accesses {
		if a.ID == "chat" && (a.Status != model.AccessOk || a.Expires.Sub(h.clock) != 8*time.Hour) {
			t.Fatalf("access = %+v", a)
		}
	}
}

func TestChatMessageGetsACannedReply(t *testing.T) {
	h := newHarness(t, "")
	h.mustDo(action.Action{Type: "task.message", Task: "LAN-204", Text: "Why a token?"})
	x, _ := h.TaskExtras("LAN-204")
	if last := x.Conversation.Turns[len(x.Conversation.Turns)-1]; last.Role != "owner" || x.Conversation.State != model.ConvWorking {
		t.Fatalf("last = %+v state = %s", last, x.Conversation.State)
	}
	if ran := h.elapse(); len(ran) != 1 || ran[0] != ReplyDelay {
		t.Fatalf("timers = %v", ran)
	}
	x, _ = h.TaskExtras("LAN-204")
	if last := x.Conversation.Turns[len(x.Conversation.Turns)-1]; last.Role != "assistant" || x.Conversation.State != model.ConvDone {
		t.Fatalf("last = %+v", last)
	}
}

func TestConversationKeepsTheLast30Turns(t *testing.T) {
	h := newHarness(t, "")
	for i := 0; i < 40; i++ {
		h.mustDo(action.Action{Type: "ask", Scope: "general", Text: "again"})
	}
	if c, _ := h.Conversation("general"); len(c.Turns) != 30 {
		t.Fatalf("turns = %d, want 30", len(c.Turns))
	}
}

func TestStateFileIsPrivateSurvivesARestartAndResets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "demo.json")
	h := newHarness(t, path)
	theme := "dark"
	h.mustDo(action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Theme: &theme}})
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("state file mode = %v, want 0600", info.Mode().Perm())
	}
	if dir, _ := os.Stat(filepath.Dir(path)); dir.Mode().Perm() != 0o700 {
		t.Fatalf("data folder mode = %v, want 0700", dir.Mode().Perm())
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".state-*"))
	if len(left) != 0 {
		t.Fatalf("temporary files left behind: %v", left)
	}

	again := newHarness(t, path)
	if again.Facts().Settings.Theme != "dark" {
		t.Fatal("the saved state was not read back")
	}
	if fav := again.Facts().Settings.Favourites; len(fav) != 2 {
		t.Fatalf("a patch with one key changed another: favourites = %v", fav)
	}
	again.mustDo(action.Action{Type: "demo.reset"})
	if again.Facts().Settings.Theme != "system" {
		t.Fatal("reset did not restore the seed")
	}
}

func TestUnknownActionIsRefused(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "something.else"}, "not available")
}

func TestTheDemoShowsTheCodeItsChangesHold(t *testing.T) {
	h := newHarness(t, "")
	const id, name = "lantern/api#412", "orders/receipt.go"
	all, err := h.Code(id, model.CodeAsk{})
	if err != nil || len(all.Files) == 0 || all.Files[0] != name || all.Note == "" {
		t.Fatalf("the files: %+v, %v", all, err)
	}
	// A line stands where the changes say it does, whatever was left out above it.
	file, err := h.Code(id, model.CodeAsk{File: name})
	if lines := strings.Split(file.Text, "\n"); err != nil || len(lines) < 18 || lines[0] != "" || !strings.HasPrefix(lines[17], "func (r Receipt) FileName()") {
		t.Fatalf("the file: %v\n%s", err, file.Text)
	}
	uses, err := h.Code(id, model.CodeAsk{Word: "FileName"})
	if err != nil || len(uses.Found) != 2 || uses.Found[0].File != name || uses.Found[0].Line != 17 || uses.Found[1].Line != 18 {
		t.Fatalf("where the name stands: %+v, %v", uses.Found, err)
	}
	if part, _ := h.Code(id, model.CodeAsk{Word: "File"}); len(part.Found) != 0 {
		t.Errorf("a part of a name was found: %+v", part.Found)
	}
	for _, ask := range []model.CodeAsk{{File: "nope.go"}, {Word: "two words"}} {
		if _, err := h.Code(id, ask); err == nil {
			t.Errorf("%+v was answered", ask)
		}
	}
	if _, err := h.Code("nope", model.CodeAsk{}); err == nil {
		t.Error("an unknown pull request has code")
	}
}

func TestStudyingTheRepositoriesWritesNotesTheOwnerCanCorrect(t *testing.T) {
	h := newHarness(t, "")
	le := h.Facts().Learned
	if le == nil || len(le.Repos) != 2 || le.Repos[0].Text != "" || le.Voice.Text != "" || le.Studying != "" {
		t.Fatalf("before any study: %+v", le)
	}
	h.mustDo(action.Action{Type: "learn.study"})
	if le = h.Facts().Learned; le.Studying != "Studying lantern/api, 1 of 4" {
		t.Fatalf("right after the start: %q", le.Studying)
	}
	h.refused(action.Action{Type: "learn.study"}, "studying already")
	h.refused(action.Action{Type: "learn.edit", ID: "voice", Text: "Short."}, "stop it first")
	for i := 0; i < 4; i++ {
		h.elapse()
	}
	le = h.Facts().Learned
	if le.Studying != "" || !strings.Contains(le.Repos[0].Text, "## Do not copy") || le.Repos[1].At == nil || !strings.Contains(le.Voice.Text, "Examples:") || le.Chat == nil || !strings.Contains(le.Chat.Text, "direct messages") {
		t.Fatalf("after the study: %+v", le)
	}
	// The owner's own wording stays when everything is studied again, and goes when that note is.
	h.mustDo(action.Action{Type: "learn.edit", ID: "repo:lantern/api", Text: " Money is whole cents. "})
	h.mustDo(action.Action{Type: "learn.study"})
	for i := 0; i < 2; i++ {
		h.elapse()
	}
	if n := h.Facts().Learned.Repos[0]; n.Text != "Money is whole cents." || !n.Edited {
		t.Fatalf("the owner's wording: %+v", n)
	}
	h.mustDo(action.Action{Type: "learn.study", ID: "repo:lantern/api"})
	h.elapse()
	if n := h.Facts().Learned.Repos[0]; n.Edited || !strings.Contains(n.Text, "## What it is") {
		t.Fatalf("studied again: %+v", n)
	}
	h.mustDo(action.Action{Type: "learn.edit", ID: "voice"})
	if n := h.Facts().Learned.Voice; n.Text != "" || n.At != nil {
		t.Fatalf("the removed note: %+v", n)
	}
	h.refused(action.Action{Type: "learn.edit", ID: "repo:nowhere", Text: "x"}, "")
	// Stopped in the middle, nothing more is written.
	h.mustDo(action.Action{Type: "learn.study", ID: "voice"})
	h.mustDo(action.Action{Type: "assistant.stop", ID: "learning"})
	h.elapse()
	if le = h.Facts().Learned; le.Studying != "" || le.Voice.Text != "" {
		t.Fatalf("after a stop: %+v", le)
	}
}

func TestAFileGivenToTheDemoIsListedAndNeverKept(t *testing.T) {
	h := newHarness(t, "")
	k := h.Facts().Knowledge
	if k == nil || !k.Pretend || len(k.Archives) != 0 || k.MaxUpload == 0 {
		t.Fatalf("before any file: %+v", k)
	}
	h.refused(action.Action{Type: "knowledge.read"}, "a file first")
	h.refused(action.Action{Type: "knowledge.try", Text: "notes.zip", Bytes: k.MaxUpload + 1}, "too large")
	h.mustDo(action.Action{Type: "knowledge.try", Text: " notes.zip ", Bytes: 3 << 20})
	k = h.Facts().Knowledge
	if len(k.Archives) != 1 || k.Archives[0].Name != "notes.zip" || k.Archives[0].Bytes != 3<<20 || k.Archives[0].Files != 0 {
		t.Fatalf("the listed file: %+v", k.Archives)
	}
	h.mustDo(action.Action{Type: "knowledge.read"})
	if k = h.Facts().Knowledge; !k.Reading || k.Summary != "" {
		t.Fatalf("while it reads: %+v", k)
	}
	h.refused(action.Action{Type: "knowledge.read"}, "reading already")
	h.elapse()
	if k = h.Facts().Knowledge; k.Reading || k.Summary == "" || k.SummaryAt == nil || k.Stale {
		t.Fatalf("after the reading: %+v", k)
	}
	// The projects the notes tell of: one the tracker has, by its tickets,
	// and one of the notes alone.
	f := h.Facts()
	byID := map[string]model.Project{}
	for _, p := range f.Projects {
		byID[p.ID] = p
	}
	if c := byID["checkout"]; !slices.Equal(c.From, []string{model.FromTracker, model.FromDocument}) || c.Known == nil ||
		c.Name != "Checkout rewrite, take 3" || c.Known.File != "notes/checkout-decisions.md" {
		t.Fatalf("the tracker's project found in the notes: %+v", c)
	}
	if g := byID["gift-cards"]; !slices.Equal(g.From, []string{model.FromDocument}) || g.Known == nil || g.Focus == "" || len(g.Known.People) != 2 {
		t.Fatalf("the project of the notes alone: %+v", g)
	}
	if s := byID["search"]; !slices.Equal(s.From, []string{model.FromTracker}) || s.Known != nil {
		t.Fatalf("a project the notes do not tell of: %+v", s)
	}
	if n := len(f.Projects); n != len(newHarness(t, "").Facts().Projects)+1 {
		t.Fatalf("%d projects: one more than before, none twice", n)
	}
	// Another file makes the summary an old one; with no file left there is none.
	h.mustDo(action.Action{Type: "knowledge.try", Text: "more.md", Bytes: 10})
	if k = h.Facts().Knowledge; !k.Stale || len(k.Archives) != 2 || k.Archives[0].ID == k.Archives[1].ID {
		t.Fatalf("after a second file: %+v", k)
	}
	h.refused(action.Action{Type: "knowledge.remove", ID: "nothing"}, "")
	for _, a := range k.Archives {
		h.mustDo(action.Action{Type: "knowledge.remove", ID: a.ID})
	}
	if k = h.Facts().Knowledge; len(k.Archives) != 0 || k.Summary != "" || k.Stale {
		t.Fatalf("with every file removed: %+v", k)
	}
	if slices.ContainsFunc(h.Facts().Projects, func(p model.Project) bool { return p.ID == "gift-cards" }) {
		t.Fatal("the notes' project stays with no notes")
	}
	// Stopped in the middle, nothing is written.
	h.mustDo(action.Action{Type: "knowledge.try", Text: "notes.zip", Bytes: 1})
	h.mustDo(action.Action{Type: "knowledge.read"})
	h.mustDo(action.Action{Type: "assistant.stop", ID: "knowledge"})
	h.elapse()
	if k = h.Facts().Knowledge; k.Reading || k.Summary != "" {
		t.Fatalf("after a stop: %+v", k)
	}
}

func TestTheDemoPretendsToConnectANotesFolder(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "knowledge.sync"}, "No folder")
	h.refused(action.Action{Type: "knowledge.folder", Text: "notes"}, "full path")
	h.mustDo(action.Action{Type: "knowledge.folder", Text: "/srv/notes"})
	k := h.Facts().Knowledge
	if k.Folder == nil || k.Folder.Path != "/srv/notes" || k.Folder.ReadAt == nil || len(k.Archives) != 1 || k.Archives[0].Folder == "" || len(k.Folders) == 0 {
		t.Fatalf("after connecting: %+v", k)
	}
	project := k.Folders[len(k.Folders)-1]
	h.mustDo(action.Action{Type: "knowledge.main", Text: project + "\n" + project})
	if k = h.Facts().Knowledge; len(k.Main) != 1 || k.Main[0] != project {
		t.Fatalf("the main folders: %q", k.Main)
	}
	h.refused(action.Action{Type: "knowledge.main", Text: "elsewhere"}, "not a folder")
	h.mustDo(action.Action{Type: "knowledge.sync"})

	// each project shows its own note, and the owner may pick another
	f := h.Facts()
	own := f.Projects[0].Own
	if own == nil || own.Path != k.Archives[0].ID+"/projects/"+f.Projects[0].ID+".md" || own.Text == "" || own.Chosen {
		t.Fatalf("the project's note: %+v", own)
	}
	other := f.Projects[1].Own.Path
	h.mustDo(action.Action{Type: "project.note", Scope: f.Projects[0].ID, Text: other})
	if own = h.Facts().Projects[0].Own; own.Path != other || !own.Chosen {
		t.Fatalf("after choosing: %+v", own)
	}
	h.refused(action.Action{Type: "project.note", Scope: f.Projects[0].ID, Text: "elsewhere.md"}, "not among")
	h.mustDo(action.Action{Type: "project.note", Scope: f.Projects[0].ID})
	if own = h.Facts().Projects[0].Own; own.Chosen {
		t.Fatalf("found again: %+v", own)
	}
	h.mustDo(action.Action{Type: "knowledge.remove", ID: k.Archives[0].ID})
	if k = h.Facts().Knowledge; k.Folder != nil || len(k.Main) != 0 || len(k.Folders) != 0 {
		t.Fatalf("after letting go: %+v", k)
	}
	if own := h.Facts().Projects[0].Own; own != nil {
		t.Fatalf("a note with no folder: %+v", own)
	}
}

func TestQueueingATaskForTheNight(t *testing.T) {
	h := newHarness(t, "")
	before := len(h.Facts().Queue)
	h.mustDo(action.Action{Type: "task.night", Task: "LAN-230"})
	h.mustDo(action.Action{Type: "task.night", Task: "LAN-230"}) // twice is still once
	q := h.Facts().Queue
	if len(q) != before+1 || q[len(q)-1].Task != "LAN-230" || q[len(q)-1].When != "overnight" {
		t.Fatalf("queue = %+v", q)
	}
	h.mustDo(action.Action{Type: "task.start", Task: "LAN-215"})
	h.refused(action.Action{Type: "task.night", Task: "LAN-215"}, "already started")
}

// The test data has a colleague asking the owner to look at a pull request
// whose ticket is someone else's: it is on Home with the link and the key.
func TestSeedHasAnAskToReviewAPullRequestWhoseTicketIsNotTheOwners(t *testing.T) {
	h := newHarness(t, "")
	f, d := h.derived()
	var ask *model.ChatItem
	for i, c := range f.Chat.Items {
		if c.PRLink != "" {
			ask = &f.Chat.Items[i]
		}
	}
	if ask == nil || ask.Ticket == "" || ask.TicketLink == "" || ask.TicketMine {
		t.Fatalf("the ask to review = %+v", ask)
	}
	if !slices.Contains(d.Home.Chat, ask.ID) {
		t.Errorf("home chat = %v: the ask to review is not on Home", d.Home.Chat)
	}
	for _, x := range f.Tasks {
		if x.Key == ask.Ticket {
			t.Errorf("%s is one of the owner's tasks: the ticket should be someone else's", x.Key)
		}
	}
}

// Every review Home leads to is an open request of the test data, and one
// the owner gave a verdict on is no longer listed, nor counted.
func TestEveryReviewOnHomeIsOneThatWaits(t *testing.T) {
	h := newHarness(t, "")
	waits := func() []string {
		f, d := h.derived()
		open := map[string]bool{}
		for _, r := range f.ReviewRequests {
			open[r.ID] = r.Verdict == nil
		}
		ids := slices.Clone(d.Home.Reviews)
		for _, r := range d.Home.Order {
			if r.Kind == "review" {
				ids = append(ids, r.ID)
			}
		}
		for _, id := range ids {
			if !open[id] {
				t.Errorf("Home leads to the review %q, which no open request has", id)
			}
		}
		return d.Home.Reviews
	}
	before := waits()
	if !slices.Contains(before, "rr2") {
		t.Fatalf("reviews = %v, want rr2 among them", before)
	}
	_, d := h.derived()
	count := d.Home.Count
	h.mustDo(action.Action{Type: "review.submit", ID: "rr2", Verdict: "approve"})
	if after := waits(); slices.Contains(after, "rr2") {
		t.Errorf("a review given is still listed: %v", after)
	}
	if _, d := h.derived(); d.Home.Count != count-1 {
		t.Errorf("count = %d, want %d", d.Home.Count, count-1)
	}
}

func TestTicketsBegunOutsideTheAppStandWhereTheirPullRequestsAre(t *testing.T) {
	h := newHarness(t, "")
	f, d := h.derived()
	f.Tasks = rules.Settle(&f) // as Derive sends them
	for _, c := range []struct {
		key   string
		stage int
		col   int
	}{
		{"LAN-252", 3, 3}, // "Code Review", its pull request waits for reviewers
		{"LAN-253", 1, 1}, // "Ready for dev", yet changes were asked on its pull request: back at work
		{"LAN-254", 5, 5}, // "QA": testing, by the kind of its state
		{"LAN-255", 5, 5}, // "Waiting for deploy", its pull request merged
	} {
		tk, v := findTask(f, c.key), d.Tasks[c.key]
		if !tk.Started || tk.Stage != c.stage || v.Column != c.col {
			t.Errorf("%s: started %v, stage %d, column %d; want stage %d, column %d", c.key, tk.Started, tk.Stage, v.Column, c.stage, c.col)
		}
		for _, a := range v.Actions {
			if a.Kind == "plan" {
				t.Errorf("%s offers a plan for written code", c.key)
			}
		}
	}
	if v := d.Tasks["LAN-256"]; v.Column != -1 {
		t.Errorf("a ticket the tracker cancelled is on the board: column %d", v.Column)
	}
	if v := d.Tasks["LAN-250"]; v.Turn != rules.NotStarted || v.Column != 0 {
		t.Errorf("a ticket nobody began: %+v", v)
	}
	if p := d.Projects["receipts"]; p.NotStarted != 2 || p.InReview != 3 || p.InProgress != 1 || p.Done != 1 {
		t.Errorf("the receipts' progress: %+v", p)
	}

	// starting one begun before keeps where it is: no plan is written
	h.mustDo(action.Action{Type: "task.start", Task: "LAN-252"})
	f = h.Facts()
	if tk := findTask(f, "LAN-252"); !tk.Started || tk.Stage != 3 || tk.Plan != "" || slices.ContainsFunc(f.Assistant.Agents, func(a model.Agent) bool { return a.Task == "LAN-252" }) {
		t.Errorf("started again from nothing: %+v, agents %v", tk, f.Assistant.Agents)
	}
}
