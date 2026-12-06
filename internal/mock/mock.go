// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package mock is the demo data source: fictional data, state in one file,
// and an assistant that only pretends to work. Nothing here talks to any
// outside system.
package mock

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/diff"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/repo"
	"github.com/vossforge/slackoff/internal/rules"
	"github.com/vossforge/slackoff/internal/source"
)

//go:embed seed.json diffs/*.diff
var seedFS embed.FS

// How long the pretend assistant takes.
const (
	ReplyDelay   = 1 * time.Second
	PlanDelay    = 4 * time.Second
	NoteFixDelay = 12 * time.Second
	CloseDelay   = 5 * time.Second
	ReviewDelay  = 5 * time.Second
	LookDelay    = 2 * time.Second
	SignInFor    = 8 * time.Hour
)

type state struct {
	model.Facts
	Tickets       map[string]model.Ticket        `json:"tickets"`
	Conversations map[string]*model.Conversation `json:"conversations"`
	Seq           int                            `json:"seq"`
	Picks         *model.Picks                   `json:"picks,omitempty"` // what is worked on (picks.go)
	// TeamShown says the team view was turned on as the demo starts, so the
	// demo shows it; turned off later, it stays off. A state saved before
	// the demo showed it has none and is turned on once.
	TeamShown bool `json:"teamShown,omitempty"`
	// ProjectNotes are the notes the owner chose as their projects' own, by project.
	ProjectNotes map[string]string `json:"projectNotes,omitempty"`
	// Stowed are the projects the owner hid, with their tasks, to be shown
	// again as they were.
	Stowed      []model.Project `json:"stowed,omitempty"`
	StowedTasks []model.Task    `json:"stowedTasks,omitempty"`
	// OtherPulls are the owner's pull requests in repositories not worked
	// on: the demo shows them only on the task they name.
	OtherPulls []model.PullRequest `json:"otherPulls,omitempty"`
}

// Mock implements source.Source.
type Mock struct {
	mu    sync.Mutex
	st    state
	path  string // state file; empty keeps the state in memory only
	subs  []func()
	now   func() time.Time
	later func(time.Duration, func())
}

var _ source.Source = (*Mock)(nil)

// Options change how the demo source runs; the zero value is fine.
type Options struct {
	// Path is the file the state is kept in. Empty means memory only.
	Path string
	// Now and Later replace the clock and the timer in tests.
	Now   func() time.Time
	Later func(time.Duration, func())
}

// New loads the saved state, or the seed when there is none.
func New(o Options) (*Mock, error) {
	m := &Mock{path: o.Path, now: o.Now, later: o.Later}
	if m.now == nil {
		m.now = time.Now
	}
	if m.later == nil {
		m.later = func(d time.Duration, f func()) { time.AfterFunc(d, f) }
	}
	if m.path != "" {
		if data, err := os.ReadFile(m.path); err == nil {
			if json.Unmarshal(data, &m.st) == nil && len(m.st.Tasks) > 0 {
				m.st.Assistant.Paused = false // stopping an agent no longer pauses; an older saved state may still say so
				if !m.st.TeamShown {
					m.st.Settings.Team.On, m.st.TeamShown = true, true
				}
				return m, nil
			}
		}
	}
	st, err := loadSeed(m.now())
	if err != nil {
		return nil, err
	}
	m.st = st
	return m, nil
}

var relative = regexp.MustCompile(`^@([+-])(\d+)([mhd])$`)

// loadSeed reads the embedded seed and turns its relative times ("@-3h")
// into moments around now.
func loadSeed(now time.Time) (state, error) {
	var st state
	raw, err := seedFS.ReadFile("seed.json")
	if err != nil {
		return st, err
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return st, fmt.Errorf("seed: %w", err)
	}
	resolved, err := json.Marshal(resolveTimes(doc, now))
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(resolved, &st); err != nil {
		return st, fmt.Errorf("seed: %w", err)
	}
	for name, c := range st.Conversations {
		c.Name = name
	}
	st.TeamShown = true                     // the seed turns the team view on
	for i, a := range st.Assistant.Agents { // the seed's agents lead where they work, as the ones started later do
		st.Assistant.Agents[i].Place = model.PlaceOf(a.ID, nil)
	}
	return st, nil
}

func resolveTimes(v any, now time.Time) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = resolveTimes(e, now)
		}
	case []any:
		for i, e := range x {
			x[i] = resolveTimes(e, now)
		}
	case string:
		if m := relative.FindStringSubmatch(x); m != nil {
			n, _ := strconv.Atoi(m[2])
			d := time.Duration(n) * map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[3]]
			if m[1] == "-" {
				d = -d
			}
			return now.Add(d).UTC().Format(time.RFC3339)
		}
	}
	return v
}

// --- provider ---

func (m *Mock) Name() string { return "Test data" }

func (m *Mock) Subscribe(f func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.subs = append(m.subs, f)
}

// Facts returns a private copy; knowledge note texts are left out because
// they are read on demand.
func (m *Mock) Facts() model.Facts {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f model.Facts
	m.learned()
	m.known().Reading = m.runs(knowledgeAgent)
	data, _ := json.Marshal(m.st.Facts)
	_ = json.Unmarshal(data, &f)
	for _, a := range f.Assistant.Agents {
		if a.ID == learningAgent {
			f.Learned.Studying = a.Text
		}
	}
	for i := range f.Projects {
		for j := range f.Projects[i].Notes {
			f.Projects[i].Notes[j].Markdown = ""
		}
		f.Projects[i].Own = m.ownNote(f.Projects[i])
	}
	if f.Knowledge != nil { // the projects the notes tell of are projects too
		model.MergeKnown(&f, f.Knowledge.Projects)
	}
	for i := range f.LineNotes {
		fillDialogue(&f.LineNotes[i])
	}
	for i := range f.Tasks {
		f.Tasks[i].Closing = closing(f.Tasks[i], f.PullRequests)
	}
	var picks model.Picks
	data, _ = json.Marshal(m.picks())
	_ = json.Unmarshal(data, &picks)
	f.Setup = &model.Setup{Picks: &picks}
	f.OtherPulls = slices.Clone(m.st.OtherPulls)
	f.FetchedAt = m.now().UTC()
	f.Server.Source = m.Name()
	return f
}

func (m *Mock) Diff(id string) ([]model.DiffFile, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	name, found := "", false
	if pr := m.pr(id); pr != nil {
		name, found = pr.Diff, true
	} else if r := m.review(id); r != nil {
		name, found = r.Diff, true
	}
	if !found {
		return nil, false
	}
	if name == "" || strings.ContainsAny(name, `/\`) {
		return []model.DiffFile{}, true
	}
	text, err := seedFS.ReadFile("diffs/" + name)
	if err != nil {
		return []model.DiffFile{}, true
	}
	return diff.Parse(string(text)), true
}

// Code answers from the changes of a pull request, the only code the demo
// has: its files, the changed part of one, or where a name stands in them.
func (m *Mock) Code(id string, ask model.CodeAsk) (model.Code, error) {
	files, ok := m.Diff(id)
	if !ok {
		return model.Code{}, refuse("This pull request no longer exists")
	}
	const note = "The demo holds only the changed files, and of each only the lines around the changes."
	out := model.Code{Note: note, File: ask.File, Word: ask.Word}
	word := regexp.MustCompile(`(^|[^\pL\pN_])` + regexp.QuoteMeta(ask.Word) + `($|[^\pL\pN_])`)
	for _, f := range files {
		var text strings.Builder
		at := 1
		for _, l := range f.Lines {
			if l.New == 0 {
				continue
			}
			text.WriteString(strings.Repeat("\n", l.New-at) + l.Text + "\n")
			at = l.New + 1
			if ask.Word != "" && word.MatchString(l.Text) && len(out.Found) < repo.MaxFound {
				out.Found = append(out.Found, model.CodeLine{File: f.Name, Line: l.New, Text: l.Text})
			}
		}
		switch {
		case ask.File == f.Name:
			out.Text = text.String()
			return out, nil
		case ask.File == "" && ask.Word == "":
			out.Files = append(out.Files, f.Name)
		}
	}
	switch {
	case ask.File != "":
		return model.Code{}, refuse("The demo does not have this file")
	case ask.Word != "" && !repo.Word(ask.Word):
		return model.Code{}, refuse("This is not a name that can be looked for")
	}
	return out, nil
}

func (m *Mock) TaskExtras(key string) (source.Extras, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.task(key) == nil {
		return source.Extras{}, false
	}
	var x source.Extras
	if t, ok := m.st.Tickets[key]; ok {
		x.Ticket = &t
	}
	if c := m.st.Conversations["task:"+key]; c != nil {
		cp := copyConversation(c)
		x.Conversation = &cp
	}
	return x, true
}

func (m *Mock) Conversation(name string) (model.Conversation, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.st.Conversations[name]
	if c == nil {
		return model.Conversation{Name: name, State: model.ConvIdle, Turns: []model.ConversationTurn{}}, true
	}
	return copyConversation(c), true
}

func copyConversation(c *model.Conversation) model.Conversation {
	cp := *c
	cp.Turns = append([]model.ConversationTurn{}, c.Turns...)
	return cp
}

func (m *Mock) Note(project, note string) (model.KnowledgeNote, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.st.Projects {
		if p.ID != project {
			continue
		}
		for _, n := range p.Notes {
			if n.ID == note {
				return n, true
			}
		}
	}
	return model.KnowledgeNote{}, false
}

// --- lookups; callers hold the lock ---

// noteOf finds the project and the title of a note, for where the agent writing it works.
func (m *Mock) noteOf(id string) (string, string, bool) {
	for _, p := range m.st.Projects {
		for _, n := range p.Notes {
			if n.ID == id {
				return p.ID, n.Title, true
			}
		}
	}
	return "", "", false
}

func (m *Mock) task(key string) *model.Task {
	for i := range m.st.Tasks {
		if m.st.Tasks[i].Key == key {
			return &m.st.Tasks[i]
		}
	}
	return nil
}

// who returns a person's name as the pages show it.
func (m *Mock) who(id string) string {
	for _, p := range m.st.People {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

func (m *Mock) pr(id string) *model.PullRequest {
	for i := range m.st.PullRequests {
		if m.st.PullRequests[i].ID == id {
			return &m.st.PullRequests[i]
		}
	}
	return nil
}

func (m *Mock) review(id string) *model.ReviewRequest {
	for i := range m.st.ReviewRequests {
		if m.st.ReviewRequests[i].ID == id {
			return &m.st.ReviewRequests[i]
		}
	}
	return nil
}

func (m *Mock) chatItem(id string) *model.ChatItem {
	for i := range m.st.Chat.Items {
		if m.st.Chat.Items[i].ID == id {
			return &m.st.Chat.Items[i]
		}
	}
	return nil
}

// draftReply is the demo's stand-in for a reply the assistant would write: a polite
// sentence for the kind of message, around the owner's hint when there is one.
// planChanged is what the task's chat says after the owner rewrote the plan.
const planChanged = "You changed the plan yourself. What is built is the plan as it stands now."

func draftReply(c model.ChatItem, hint string) string {
	first, _, _ := strings.Cut(c.Who, " ")
	if hint != "" {
		return fmt.Sprintf("Hi %s, %s. Tell me if you need anything else from me.", first, strings.TrimRight(hint, ". "))
	}
	if c.Before != nil && c.Kind == "wants_reply" {
		// it goes on from what was said before
		return fmt.Sprintf("Hi %s, thanks for waiting on the tests. Yes, I will look at it before standup.", first)
	}
	switch c.Kind {
	case "answered_me":
		return fmt.Sprintf("Thanks, %s, that works for me. I will try to look patient.", first)
	case "wants_work":
		return fmt.Sprintf("Hi %s, noted. I will make a task for it today, so it stops living only in this chat.", first)
	}
	return fmt.Sprintf("Hi %s, good question. I will check and come back to you today, with an answer and not a shrug.", first)
}

// nextTaskKey continues the numbering of the tracker: the highest number in use plus one,
// with the prefix of the task that holds it.
func (m *Mock) nextTaskKey() string {
	prefix, top := "TASK", 0
	for _, t := range m.st.Tasks {
		if p, num, ok := strings.Cut(t.Key, "-"); ok {
			if n, err := strconv.Atoi(num); err == nil && n > top {
				prefix, top = p, n
			}
		}
	}
	return fmt.Sprintf("%s-%d", prefix, top+1)
}

// projectForNewTasks is where a task made from a chat message lands: the catch-all project when there is one.
func (m *Mock) projectForNewTasks() string {
	for _, p := range m.st.Projects {
		if p.ID == "other" {
			return p.ID
		}
	}
	if len(m.st.Projects) > 0 {
		return m.st.Projects[0].ID
	}
	return ""
}

// documentText is the demo's stand-in for a document the assistant would write:
// it is put together from what the test data knows about the task or the project.
func (m *Mock) documentText(title string, p *model.Project, t *model.Task, wishes string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	if wishes != "" {
		fmt.Fprintf(&b, "You asked for: %s\n\n", wishes)
	}
	if t != nil {
		fmt.Fprintf(&b, "%s\n\n", t.Summary)
		if t.Plan != "" {
			fmt.Fprintf(&b, "## Plan\n\n%s\n\n", t.Plan)
		}
		if len(t.Decisions) > 0 {
			b.WriteString("## Decisions\n\n")
			for _, d := range t.Decisions {
				fmt.Fprintf(&b, "- %s\n", d)
			}
			b.WriteString("\n")
		}
	} else {
		if p.Brief != nil {
			fmt.Fprintf(&b, "%s\n\n%s\n\n", p.Brief.About, p.Brief.OwnerPart)
		} else if p.Focus != "" {
			fmt.Fprintf(&b, "%s\n\n", p.Focus)
		}
		b.WriteString("## Tasks\n\n")
		for _, x := range m.st.Tasks {
			if x.Project == p.ID {
				fmt.Fprintf(&b, "- %s — %s\n", x.Key, x.Title)
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("This is test data: with your agents connected the assistant writes the document from the code, the tickets and the notes.\n")
	return b.String()
}

// taskLink builds the tracker address of a new task from the address of an existing one.
func taskLink(tasks []model.Task, key string) string {
	for _, t := range tasks {
		if i := strings.LastIndex(t.Link, "/"); i >= 0 && strings.HasSuffix(t.Link, "/"+t.Key) {
			return t.Link[:i+1] + key
		}
	}
	return ""
}

func (m *Mock) nextID(prefix string) string {
	m.st.Seq++
	return fmt.Sprintf("%s%d", prefix, 1000+m.st.Seq)
}

func (m *Mock) conversation(name string) *model.Conversation {
	if m.st.Conversations == nil {
		m.st.Conversations = map[string]*model.Conversation{}
	}
	c := m.st.Conversations[name]
	if c == nil {
		c = &model.Conversation{Name: name, State: model.ConvIdle}
		m.st.Conversations[name] = c
	}
	return c
}

func (m *Mock) say(conv, role, text string, steps ...string) {
	c := m.conversation(conv)
	turn := model.ConversationTurn{Role: role, Text: text, Time: m.now().UTC()}
	for _, s := range steps {
		turn.Steps = append(turn.Steps, model.TurnStep{Text: s})
	}
	if role == "assistant" { // an invented cost, so the usage numbers move like real ones
		turn.Tokens = 900 + 4*len(text)
		m.st.Usage.Today += turn.Tokens
	}
	c.Turns = append(c.Turns, turn)
	if len(c.Turns) > 30 {
		c.Turns = c.Turns[len(c.Turns)-30:]
	}
}

func (m *Mock) startAgent(id, taskKey, text string) {
	m.stopAgent(id)
	now := m.now().UTC()
	m.st.Assistant.Agents = append(m.st.Assistant.Agents, model.Agent{ID: id, Task: taskKey, Text: text, Since: now, Place: model.PlaceOf(id, m.noteOf)})
	if t := m.task(taskKey); t != nil {
		t.AssistantNow = &model.Activity{Text: text, Since: now}
	}
	m.st.Activity = append([]model.ActivityItem{{Text: text, Time: now, Task: taskKey}}, m.st.Activity...)
}

func (m *Mock) stopAgent(id string) {
	kept := m.st.Assistant.Agents[:0]
	for _, a := range m.st.Assistant.Agents {
		if a.ID != id {
			kept = append(kept, a)
			continue
		}
		if t := m.task(a.Task); t != nil {
			t.AssistantNow = nil
		}
	}
	m.st.Assistant.Agents = kept
}

func (m *Mock) note(id string) *model.LineNote {
	for i := range m.st.LineNotes {
		if m.st.LineNotes[i].ID == id {
			return &m.st.LineNotes[i]
		}
	}
	return nil
}

// fillDialogue gives a note written before dialogues existed its messages:
// what the owner wrote and, when there is one, the assistant's answer.
func fillDialogue(n *model.LineNote) {
	if len(n.Messages) > 0 {
		return
	}
	n.Messages = []model.NoteMessage{{From: model.FromOwner, Text: n.Text, Time: n.Time}}
	if n.Reply != "" {
		n.Messages = append(n.Messages, model.NoteMessage{From: model.FromAssistant, Text: n.Reply, Time: n.Time})
	}
}

// answerNote plays the assistant: it works for a while and then answers
// under the line, unless the owner has closed the dialogue meanwhile.
func (m *Mock) answerNote(id, doing string, after time.Duration, status, answer string) {
	n := m.note(id)
	if n == nil {
		return
	}
	pr := m.pr(n.PR)
	if pr == nil {
		return
	}
	agent := "task:" + pr.Task
	m.startAgent(agent, pr.Task, doing)
	m.soon(after, func() {
		if n := m.note(id); n != nil && n.Status == model.NoteNew {
			n.Status, n.Reply = status, answer
			n.Messages = append(n.Messages, model.NoteMessage{From: model.FromAssistant, Text: answer, Time: m.now().UTC()})
		}
		m.stopAgent(agent)
	})
}

func (m *Mock) step(t *model.Task, text, state string) {
	for i := range t.Steps {
		if t.Steps[i].State == "working" {
			t.Steps[i].State = "done"
		}
	}
	t.Steps = append(t.Steps, model.Step{Text: text, State: state, Time: m.now().UTC()})
	if len(t.Steps) > 10 {
		t.Steps = t.Steps[len(t.Steps)-10:]
	}
	t.Updated = m.now().UTC()
}

var prStage = map[string]int{model.PRDraft: 1, model.PRReady: 2, model.PRPublished: 3, model.PRChanges: 3, model.PRApproved: 4, model.PRMerged: 5}

// restage gives a task the stage of its least advanced pull request.
func (m *Mock) restage(key string) {
	t := m.task(key)
	if t == nil {
		return
	}
	stage, any := 5, false
	for _, pr := range m.st.PullRequests {
		if pr.Task == key {
			any = true
			if s := prStage[pr.State]; s < stage {
				stage = s
			}
		}
	}
	if !any {
		return
	}
	now := m.now().UTC()
	for s := t.Stage + 1; s <= stage; s++ {
		t.StageDates[s] = &now
	}
	t.Stage = stage
}

// --- change plumbing ---

// change runs f under the lock, saves the state and tells the subscribers.
func (m *Mock) change(f func() error) error {
	m.mu.Lock()
	err := f()
	var subs []func()
	if err == nil {
		m.save()
		subs = append(subs, m.subs...)
	}
	m.mu.Unlock()
	for _, s := range subs {
		s()
	}
	return err
}

// soon runs f as a change after d; it is how the assistant pretends to work.
func (m *Mock) soon(d time.Duration, f func()) {
	m.later(d, func() { _ = m.change(func() error { f(); return nil }) })
}

// save writes the state to its private file atomically.
func (m *Mock) save() {
	if m.path == "" {
		return
	}
	data, err := json.Marshal(m.st)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(m.path), ".state-*")
	if err != nil {
		return
	}
	_ = tmp.Chmod(0o600)
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), m.path) != nil {
		_ = os.Remove(tmp.Name())
	}
}

// --- handler ---

func refuse(format string, args ...any) error { return fmt.Errorf(format, args...) }

var errNotFound = errors.New("this item no longer exists; refresh the page")

// Do performs one action on the demo data.
func (m *Mock) Do(a action.Action) (source.Result, error) {
	return source.Result{}, m.change(func() error { return m.do(a) })
}

func (m *Mock) do(a action.Action) error {
	now := m.now().UTC()
	switch a.Type {

	case "task.night":
		t := m.task(a.Task)
		if t == nil {
			return errNotFound
		}
		if t.Started {
			return refuse("This task is already started")
		}
		for _, q := range m.st.Queue {
			if q.Task == t.Key && q.When == "overnight" {
				return nil
			}
		}
		m.st.Queue = append(m.st.Queue, model.QueueItem{Text: t.Title, When: "overnight", Task: t.Key})

	case "task.start":
		t := m.task(a.Task)
		if t == nil {
			return errNotFound
		}
		if t.Started {
			return refuse("This task is already started")
		}
		// work begun before, in the tracker or in a pull request, goes on where it is: no plan for written code
		for _, s := range rules.Settle(&m.st.Facts) {
			if s.Key != t.Key || s.Stage == 0 {
				continue
			}
			t.Started, t.Stage = true, s.Stage
			if t.StageDates[s.Stage] == nil {
				t.StageDates[s.Stage] = &now
			}
			m.say("task:"+t.Key, "event", "Task started where it stands: "+model.Stages[s.Stage]+". It has work on it already, so no plan is written.")
			return nil
		}
		t.Started, t.Stage, t.TrackerState = true, 0, "In progress"
		t.StageDates[0] = &now
		conv := "task:" + t.Key
		m.say(conv, "event", "Task started. The assistant begins with a plan and writes no code yet.")
		m.conversation(conv).State = model.ConvWorking
		m.startAgent(conv, t.Key, "Reading the ticket and writing a plan")
		m.step(t, "Reading the ticket and writing a plan", "working")
		key := t.Key
		m.soon(PlanDelay, func() {
			t := m.task(key)
			if t == nil {
				return
			}
			t.Plan = "1. Read the ticket and the code around it.\n2. Make the smallest change that does what the ticket asks.\n3. Cover it with tests.\n4. Hand it over for your review."
			m.stopAgent(conv)
			m.step(t, "Wrote the plan", "done")
			m.say(conv, "assistant", "The plan is ready: the smallest change the ticket asks for, then tests, then your review.\n\nShall I start with the code?", "Read the ticket", "Looked at the code around it")
			m.conversation(conv).State = model.ConvWaiting
			t.LastAnswer = &model.LastAnswer{Time: m.now().UTC(), Asks: true}
		})

	case "task.add":
		known := false
		for _, p := range m.st.Projects {
			known = known || p.ID == a.Scope
		}
		if !known {
			return refuse("This project no longer exists")
		}
		text := strings.TrimSpace(a.Text)
		title, _, _ := strings.Cut(text, "\n")
		if len([]rune(title)) > action.MaxTitle {
			title = string([]rune(title)[:action.MaxTitle])
		}
		key := m.nextTaskKey()
		m.st.Tasks = append(m.st.Tasks, model.Task{Key: key, Project: a.Scope, Title: strings.TrimRight(strings.TrimSpace(title), " .:;,"),
			Summary: text, TrackerState: "To do", Updated: now, Link: taskLink(m.st.Tasks, key)})

	case "task.plan":
		t := m.task(a.Task)
		if t == nil {
			return errNotFound
		}
		if !t.Started || t.Stage != 0 || t.Plan == "" {
			return refuse("There is no plan to change here")
		}
		t.Plan, t.Updated = strings.TrimSpace(a.Text), now
		m.say("task:"+t.Key, "event", planChanged)

	case "task.build":
		t := m.task(a.Task)
		if t == nil {
			return errNotFound
		}
		if !t.Started || t.Stage != 0 || t.Plan == "" {
			return refuse("There is no plan to build here")
		}
		t.Stage, t.LastAnswer = 1, nil
		t.StageDates[1] = &now
		conv := "task:" + t.Key
		m.say(conv, "event", "You agreed with the plan. The assistant builds it now, in its own folder and branch.")
		m.conversation(conv).State = model.ConvWorking
		m.startAgent(conv, t.Key, "Writing the code")
		m.step(t, "Writing the code", "working")
		key := t.Key
		m.soon(NoteFixDelay, func() {
			m.stopAgent(conv)
			m.say(conv, "assistant", "This is demo data, so no code is written: I am an actor playing an assistant. The real one would build the plan in its own branch now, have a second agent review it, and then ask for your review.", "Read the plan")
			m.conversation(conv).State = model.ConvDone
			if t := m.task(key); t != nil {
				m.step(t, "Pretended to write the code", "done")
				t.LastAnswer = &model.LastAnswer{Time: m.now().UTC(), Asks: false}
			}
		})

	case "task.message":
		t := m.task(a.Task)
		if t == nil {
			return errNotFound
		}
		conv := "task:" + t.Key
		m.say(conv, "owner", a.Text)
		m.conversation(conv).State = model.ConvWorking
		t.LastAnswer = nil
		m.startAgent(conv, t.Key, "Reading your message")
		key := t.Key
		m.soon(ReplyDelay, func() {
			m.stopAgent(conv)
			m.say(conv, "assistant", "Got it. This is demo data, so nothing really runs: I am an actor playing an assistant. The real one would answer your message here.", "Read your message")
			m.conversation(conv).State = model.ConvDone
			if t := m.task(key); t != nil {
				t.LastAnswer = &model.LastAnswer{Time: m.now().UTC(), Asks: false}
			}
		})

	case "ask":
		conv := a.Scope
		m.say(conv, "owner", a.Text)
		m.conversation(conv).State = model.ConvWorking
		m.soon(ReplyDelay, func() {
			text := "This is demo data, so there is no real assistant behind this box, only one very confident sentence. With your own agents connected, the answer would appear here."
			if conv == "app" {
				text = "With the test data nothing is changed. With your own agent connected it would edit this app, run its tests, save the change on this machine without publishing it, and tell you here what is different."
			}
			m.say(conv, "assistant", text)
			m.conversation(conv).State = model.ConvDone
		})

	case "assistant.stop": // one agent by its id, or all of them; stopping never pauses the assistant
		for _, ag := range append([]model.Agent{}, m.st.Assistant.Agents...) {
			if a.ID == "" || a.ID == ag.ID {
				m.stopAgent(ag.ID)
			}
		}
		for i := range m.st.PullRequests { // a stopped fix says so, with Try again
			if fx := m.st.PullRequests[i].Fix; fx != nil && fx.Running && (a.ID == "" || a.ID == fx.Stop) {
				fx.Running, fx.Stop, fx.Files, fx.Problem = false, "", nil, "Stopped before the conflict was fixed."
			}
		}

	case "conversation.new": // everything said so far is dropped; the next question starts from nothing
		delete(m.st.Conversations, a.Scope)

	case "queue.remove":
		for i, q := range m.st.Queue {
			if q.Text == a.Text && q.Task == a.Task {
				m.st.Queue = append(m.st.Queue[:i:i], m.st.Queue[i+1:]...)
				return nil
			}
		}
		return errNotFound

	case "assistant.resume":
		m.st.Assistant.Paused = false

	case "note.add":
		pr := m.pr(a.PR)
		if pr == nil {
			return errNotFound
		}
		if pr.Number != 0 {
			return refuse("Line notes need a local branch; this one is already published")
		}
		id := m.nextID("n")
		m.st.LineNotes = append(m.st.LineNotes, model.LineNote{ID: id, PR: pr.ID, File: a.File, Line: a.Line, Side: a.Side, Text: a.Text, Status: model.NoteNew, Time: now,
			Messages: []model.NoteMessage{{From: model.FromOwner, Text: a.Text, Time: now}}})
		m.answerNote(id, "Fixing your note in "+a.File, NoteFixDelay, model.NoteFixed, "Fixed as you asked, and committed locally.")

	case "note.reply": // the owner answers the assistant: it is its turn again, also when the dialogue was closed
		n := m.note(a.ID)
		if n == nil {
			return errNotFound
		}
		if n.Status == model.NotePosted || n.Status == model.NoteWaiting {
			return refuse("This comment is for the people on the code host; the assistant does not answer it")
		}
		fillDialogue(n)
		n.Messages = append(n.Messages, model.NoteMessage{From: model.FromOwner, Text: a.Text, Time: now})
		n.Status = model.NoteNew
		m.answerNote(n.ID, "Answering you in "+n.File, ReplyDelay, model.NoteAnswered, "This is demo data, so I can only nod convincingly. The real assistant would answer you here, and change the code if you asked for it.")

	case "note.resolve":
		n := m.note(a.ID)
		if n == nil {
			return errNotFound
		}
		if n.Status == model.NotePosted || n.Status == model.NoteWaiting {
			return refuse("A comment for the code host is closed there, not here")
		}
		n.Status = model.NoteResolved

	case "note.reopen":
		n := m.note(a.ID)
		if n == nil {
			return errNotFound
		}
		if n.Status != model.NoteResolved {
			return refuse("This dialogue is not closed")
		}
		fillDialogue(n)
		n.Status = model.NoteAnswered
		if last := n.Messages[len(n.Messages)-1]; last.From == model.FromOwner { // closed before an answer came: the answer is still owed
			n.Status = model.NoteNew
			m.answerNote(n.ID, "Answering you in "+n.File, ReplyDelay, model.NoteAnswered, "You closed this before I answered, so here is the short version: in demo data I agree with everything.")
		}

	case "line.comment":
		pr := m.pr(a.PR)
		if pr == nil {
			return errNotFound
		}
		status := model.NotePosted
		if pr.Number == 0 { // nothing to post it on yet: it is kept and goes out when the branch is published
			status = model.NoteWaiting
		}
		m.st.LineNotes = append(m.st.LineNotes, model.LineNote{ID: m.nextID("n"), PR: pr.ID, File: a.File, Line: a.Line, Side: a.Side, Text: a.Text, Status: status, Time: now})

	case "ticket.comment":
		ticket, ok := m.st.Tickets[a.Task]
		if m.task(a.Task) == nil || !ok {
			return errNotFound
		}
		ticket.Comments = append(ticket.Comments, model.TicketComment{Who: m.st.Owner.Name, Time: now, Text: strings.TrimSpace(a.Text)})
		m.st.Tickets[a.Task] = ticket

	case "chat.reply":
		for i := range m.st.Chat.Items {
			if c := &m.st.Chat.Items[i]; c.ID == a.ID {
				c.Reply, c.RepliedAt = strings.TrimSpace(a.Text), &now
				c.Draft, c.Drafting = "", false
				return nil
			}
		}
		return errNotFound

	case "remind":
		found := false
		for i := range m.st.Projects {
			if p := &m.st.Projects[i]; p.ID == a.Scope && p.Brief != nil {
				for j := range p.Brief.Blockers {
					if b := &p.Brief.Blockers[j]; b.Who == a.ID && b.Text == a.About {
						b.Reminded, found = &now, true
					}
				}
			}
		}
		for i := range m.st.WaitingAnswers {
			if w := &m.st.WaitingAnswers[i]; w.Project == a.Scope && w.Person == a.ID && w.About == a.About {
				w.Reminded, w.Sent, found = &now, true, true
			}
		}
		if !found {
			return errNotFound
		}

	case "document.write":
		var p *model.Project
		for i := range m.st.Projects {
			if m.st.Projects[i].ID == a.Scope {
				p = &m.st.Projects[i]
			}
		}
		if p == nil {
			return errNotFound
		}
		about := p.Name
		var t *model.Task
		if a.Task != "" {
			if t = m.task(a.Task); t == nil || t.Project != p.ID {
				return errNotFound
			}
			about = t.Title
		}
		id := m.nextID("doc")
		title := action.DocumentKinds[a.Mode] + ": " + about
		p.Notes = append(p.Notes, model.KnowledgeNote{ID: id, Title: title, Updated: now, Task: a.Task, Writing: true})
		agent, project, wishes := "document:"+id, p.ID, strings.TrimSpace(a.Text)
		m.startAgent(agent, a.Task, "Writing “"+title+"”")
		m.soon(ReviewDelay, func() {
			m.stopAgent(agent)
			for i := range m.st.Projects {
				if m.st.Projects[i].ID != project {
					continue
				}
				for j := range m.st.Projects[i].Notes {
					if n := &m.st.Projects[i].Notes[j]; n.ID == id {
						n.Writing, n.Updated = false, m.now().UTC()
						n.Markdown = m.documentText(title, &m.st.Projects[i], m.task(n.Task), wishes)
						if t := m.task(n.Task); t != nil {
							when := n.Updated
							t.Artefacts = append(t.Artefacts, model.Artefact{Kind: "document", Label: title, Link: "#/note/" + project + "/" + id, Date: &when})
						}
					}
				}
			}
		})

	case "project.overview":
		var p *model.Project
		for i := range m.st.Projects {
			if m.st.Projects[i].ID == a.Scope {
				p = &m.st.Projects[i]
			}
		}
		if p == nil {
			return errNotFound
		}
		p.BriefWriting, p.BriefError = true, ""
		agent, project := "overview:"+p.ID, p.ID
		m.startAgent(agent, "", "Writing the overview of "+p.Name)
		m.soon(ReviewDelay, func() {
			m.stopAgent(agent)
			for i := range m.st.Projects {
				if p := &m.st.Projects[i]; p.ID == project {
					p.BriefWriting, p.Brief = false, m.overviewOf(p)
				}
			}
		})

	case "chat.draft":
		c := m.chatItem(a.ID)
		if c == nil {
			return errNotFound
		}
		c.Drafting, c.Draft = true, ""
		id, hint := c.ID, strings.TrimSpace(a.Text)
		m.soon(ReplyDelay, func() {
			if c := m.chatItem(id); c != nil && c.Drafting {
				c.Drafting, c.Draft = false, draftReply(*c, hint)
			}
		})

	case "chat.react":
		c := m.chatItem(a.ID)
		if c == nil {
			return errNotFound
		}
		c.Reaction, c.ReactedAt, c.Looking = a.Text, &now, model.LookingEmoji(a.Text)

	case "chat.unreact":
		c := m.chatItem(a.ID)
		if c == nil {
			return errNotFound
		}
		c.Reaction, c.ReactedAt, c.Looking = "", nil, false

	case "chat.hide", "chat.unhide":
		for i := range m.st.Chat.Items {
			if c := &m.st.Chat.Items[i]; c.ID == a.ID {
				c.HiddenAt = nil
				if a.Type == "chat.hide" {
					c.HiddenAt = &now
				}
				return nil
			}
		}
		return errNotFound

	case "chat.task":
		for i := range m.st.Chat.Items {
			c := &m.st.Chat.Items[i]
			if c.ID != a.ID {
				continue
			}
			if c.Kind != "wants_work" || c.Task != "" {
				return refuse("A task already covers this message")
			}
			key := m.nextTaskKey()
			m.st.Tasks = append(m.st.Tasks, model.Task{
				Key: key, Project: m.projectForNewTasks(), Title: strings.TrimSpace(a.Text),
				Summary: c.Text, TrackerState: "To do", Updated: now, Link: taskLink(m.st.Tasks, key),
			})
			c.Task = key
			return nil
		}
		return errNotFound

	case "thread.work": // a reviewer's comment handed to the pretend assistant of its task
		var th *model.ReviewerThread
		for i := range m.st.ReviewerThreads {
			if m.st.ReviewerThreads[i].ID == a.ID {
				th = &m.st.ReviewerThreads[i]
			}
		}
		if th == nil {
			return errNotFound
		}
		pr := m.pr(th.PR)
		switch {
		case th.Status != model.ThreadOpen:
			return refuse("This thread is no longer open")
		case pr == nil || pr.Task == "" || m.task(pr.Task) == nil:
			return refuse("No assistant looks after this pull request")
		}
		asked := map[string]string{action.WorkDiscuss: "to talk it over; it changes nothing", action.WorkQuick: "for a quick fix, without the second review",
			action.WorkFull: "to fix it, test it and have it reviewed"}[a.Mode]
		key, conv := pr.Task, "task:"+pr.Task
		m.say(conv, "event", fmt.Sprintf("%s wrote on %s, line %d: “%s”\n\nYou asked the assistant %s.", m.who(th.Person), th.File, th.Line, th.Text, asked))
		m.conversation(conv).State = model.ConvWorking
		m.startAgent(conv, key, "Reading the reviewer's comment")
		m.soon(ReplyDelay, func() {
			m.stopAgent(conv)
			m.say(conv, "assistant", "This is demo data, so nothing is changed: I am an actor playing an assistant. The real one would answer the comment here, change the code in the task's branch when you asked for a fix, and suggest a reply for you to post.", "Read the comment")
			m.conversation(conv).State = model.ConvDone
			if t := m.task(key); t != nil {
				t.LastAnswer = &model.LastAnswer{Time: m.now().UTC(), Asks: false}
			}
		})

	case "thread.publish", "thread.skip", "thread.pushReply":
		var th *model.ReviewerThread
		for i := range m.st.ReviewerThreads {
			if m.st.ReviewerThreads[i].ID == a.ID {
				th = &m.st.ReviewerThreads[i]
			}
		}
		if th == nil {
			return errNotFound
		}
		if th.Status != model.ThreadOpen {
			return refuse("This thread is no longer open")
		}
		if a.Type == "thread.skip" {
			th.Status = model.ThreadSkipped
			break
		}
		text := strings.TrimSpace(a.Text)
		if text == "" {
			text = strings.TrimSpace(th.DraftReply)
		}
		if text == "" {
			return refuse("The reply is empty")
		}
		if a.Type == "thread.pushReply" && !th.FixPending {
			return refuse("There is no fix to push for this reply")
		}
		th.OwnerReply, th.Status, th.FixPending = text, model.ThreadPublished, false

	case "pr.addReviewers":
		pr := m.pr(a.PR)
		switch {
		case pr == nil:
			return errNotFound
		case pr.Number == 0:
			return refuse("This branch is not published yet")
		case pr.State == model.PRMerged:
			return refuse("It is already merged")
		case pr.State == model.PRDraft:
			return refuse("It is a draft: reviewers are asked once it is ready")
		}
		// Names are looked up among the people the app knows; nothing is guessed.
		var ask []string
		for _, word := range strings.FieldsFunc(a.Text, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) }) {
			word = strings.TrimPrefix(word, "@")
			var hits []string
			for _, p := range m.st.People {
				known := strings.EqualFold(p.ID, word)
				for _, part := range strings.Fields(p.Name) {
					known = known || strings.EqualFold(part, word)
				}
				if known {
					hits = append(hits, p.ID)
				}
			}
			switch {
			case len(hits) == 0:
				return refuse("Nobody here is called “%s”", action.Cut(word, 40))
			case len(hits) > 1:
				return refuse("More than one person is called “%s”; write the login", action.Cut(word, 40))
			}
			asked := slices.Contains(ask, hits[0])
			for _, r := range pr.Reviewers {
				asked = asked || r.Person == hits[0] && r.Verdict == "silent"
			}
			if !asked {
				ask = append(ask, hits[0])
			}
		}
		if len(ask) == 0 {
			return refuse("They are asked already")
		}
		kept := pr.Reviewers[:0]
		for _, r := range pr.Reviewers { // asked again: what they said before no longer counts
			if !slices.Contains(ask, r.Person) {
				kept = append(kept, r)
			}
		}
		pr.Reviewers = kept
		for _, who := range ask {
			pr.Reviewers = append(pr.Reviewers, model.Reviewer{Person: who, Verdict: "silent", Since: now})
		}
		pr.Updated = now

	case "pr.merge":
		pr := m.pr(a.PR)
		if pr == nil {
			return errNotFound
		}
		if pr.Number == 0 {
			return refuse("This branch is not published yet")
		}
		if pr.State == model.PRMerged {
			return refuse("It is already merged")
		}
		if pr.CI.State == model.CIFail {
			return refuse("Checks are failing; it cannot be merged")
		}
		if pr.Conflict {
			return refuse("It conflicts with %s; it cannot be merged", pr.Base)
		}
		if v := rules.NewIndex(&m.st.Facts, now).PR(pr); !v.Mergeable {
			if v.MergeBlock != "" {
				return refuse("%s", v.MergeBlock)
			}
			return refuse("It is not approved yet")
		}
		pr.State, pr.Updated = model.PRMerged, now
		m.restage(pr.Task)
		key, allMerged := pr.Task, true
		for _, other := range m.st.PullRequests {
			allMerged = allMerged && (other.Task != key || other.State == model.PRMerged)
		}
		if t := m.task(key); t != nil {
			m.step(t, "Merged “"+pr.Title+"”", "done")
		}
		if allMerged {
			m.soon(CloseDelay, func() {
				if t := m.task(key); t != nil && !t.Closed {
					t.Closed, t.TrackerState = true, "Done"
					m.step(t, "Released; the ticket is resolved", "done")
				}
			})
		}

	case "task.approve":
		t := m.task(a.Task)
		if t == nil {
			return errNotFound
		}
		var ready []*model.PullRequest
		for i := range m.st.PullRequests {
			pr := &m.st.PullRequests[i]
			if pr.Task != t.Key {
				continue
			}
			for _, n := range m.st.LineNotes {
				if n.PR == pr.ID && n.Status == model.NoteNew {
					return refuse("Some of your notes are not fixed yet")
				}
			}
			if pr.State == model.PRReady && !pr.Approved {
				ready = append(ready, pr)
			}
		}
		if len(ready) == 0 {
			return refuse("Nothing is ready to approve on this task")
		}
		// As with one's own data: the app pushes nothing. The owner's yes is
		// kept and the command that publishes the branch is handed over;
		// the owner's notes for reviewers wait for that push.
		for _, pr := range ready {
			pr.Approved, pr.Publish, pr.Updated = true, "git push -u origin "+pr.Head, now
		}
		m.step(t, "You approved the changes. Publishing is yours, with the command on the page", "done")

	case "task.fixConflicts":
		t := m.task(a.Task)
		if t == nil {
			return errNotFound
		}
		t.ConflictAskedAt = &now
		conv := "task:" + t.Key
		for i := range m.st.PullRequests {
			if pr := &m.st.PullRequests[i]; pr.Task == t.Key && pr.Conflict {
				pr.Fix = &model.ConflictFix{Asked: now, Running: true, Stop: conv}
			}
		}
		m.say(conv, "event", "You asked the assistant to resolve the merge conflicts.")
		m.startAgent(conv, t.Key, "Resolving the merge conflict")
		m.soon(NoteFixDelay, func() {
			m.stopAgent(conv)
			for i := range m.st.PullRequests {
				if pr := &m.st.PullRequests[i]; pr.Task == t.Key && pr.Fix != nil && pr.Fix.Asked.Equal(now) && pr.Fix.Running {
					pr.Fix.Running, pr.Fix.Stop, pr.Fix.Committed = false, "", true
				}
			}
			m.say(conv, "assistant", "The conflict is resolved and committed locally. Push the branch yourself when you are ready; nothing was pushed.", "Merged the fresh base", "Ran the tests of the touched code")
			m.conversation(conv).State = model.ConvDone
		})

	case "task.close":
		t := m.task(a.Task)
		switch {
		case t == nil:
			return errNotFound
		case t.Closed:
			return nil
		}
		for _, ag := range m.st.Assistant.Agents {
			if ag.Task == t.Key {
				return refuse("The assistant is at work on this task; stop it first")
			}
		}
		if c := closing(*t, m.st.PullRequests); c != nil && !c.Safe && a.Mode != action.CloseLose {
			return refuse("%s Close it only if that may go.", c.Text)
		}
		t.Closed, t.Awaiting, t.Problem = true, nil, ""
		m.say("task:"+t.Key, "event", "You closed the task.")
	case "pr.fixConflicts":
		pr := m.pr(a.PR)
		if pr == nil {
			return errNotFound
		}
		if pr.Task != "" {
			return m.do(action.Action{Type: "task.fixConflicts", Task: pr.Task})
		}
		if !pr.Conflict {
			return refuse("It no longer conflicts with %s", pr.Base)
		}
		if pr.Fix != nil && pr.Fix.Running {
			return refuse("The assistant is fixing it already")
		}
		id, head := pr.ID, pr.Head
		pr.Fix = &model.ConflictFix{Asked: now, Running: true, Stop: "conflict:" + id, Files: []string{"src/footer.tsx"}}
		conv := "conflict:" + id
		m.startAgent(conv, "", "Resolving the merge conflict of "+head)
		m.soon(NoteFixDelay, func() {
			m.stopAgent(conv)
			if pr := m.pr(id); pr != nil && pr.Fix != nil && pr.Fix.Asked.Equal(now) && pr.Fix.Running {
				pr.Fix.Running, pr.Fix.Stop, pr.Fix.Ready = false, "", true
				pr.Fix.Files, pr.Fix.Tests = []string{"src/footer.tsx"}, "passed"
				pr.Fix.Diff = demoFixDiff
			}
		})

	case "pr.pushFix":
		pr := m.pr(a.PR)
		if pr == nil {
			return errNotFound
		}
		if pr.Fix == nil || pr.Fix.Running || !pr.Fix.Ready {
			return refuse("There is no fix to push; ask the assistant for one first")
		}
		pr.Conflict, pr.Fix, pr.Updated = false, nil, now

	case "pr.close":
		pr := m.pr(a.PR)
		if pr == nil {
			return errNotFound
		}
		switch {
		case pr.Number == 0:
			return refuse("This branch is not published yet")
		case pr.State == model.PRMerged:
			return refuse("It is already merged")
		}
		reason := strings.TrimSpace(a.Text)
		if reason == "" {
			return refuse("Say why it is closed")
		}
		gone, now := *pr, m.now().UTC()
		gone.State, gone.CloseReason, gone.ClosedAt, gone.Updated, gone.Reviewers = model.PRClosed, reason, &now, now, nil
		m.st.PullRequests = slices.DeleteFunc(m.st.PullRequests, func(p model.PullRequest) bool { return p.ID == a.PR })
		m.st.ClosedPulls = append([]model.PullRequest{gone}, slices.DeleteFunc(m.st.ClosedPulls, func(p model.PullRequest) bool { return p.ID == a.PR })...)

	case "pr.rerunChecks":
		pr := m.pr(a.PR)
		if pr == nil {
			return errNotFound
		}
		switch {
		case pr.Number == 0:
			return refuse("This branch is not published yet")
		case pr.CI.State == model.CIRunning || pr.CI.Rerunning:
			return refuse("Its checks are running already")
		case !pr.CI.Again:
			return refuse("No check failed, was cancelled or went stale")
		}
		pr.CI.Again, pr.CI.Rerunning = false, true
		id := pr.ID
		m.soon(ReplyDelay, func() {
			if pr := m.pr(id); pr != nil && pr.CI.Rerunning {
				pr.CI.Rerunning, pr.CI.State = false, model.CIRunning
				for i := range pr.CI.Checks {
					if pr.CI.Checks[i].State == model.CIFail {
						pr.CI.Checks[i].State, pr.CI.Checks[i].Detail = model.CIRunning, ""
					}
				}
			}
		})
		m.soon(NoteFixDelay, func() {
			if pr := m.pr(id); pr != nil && pr.CI.State == model.CIRunning {
				pr.CI.State = model.CIOk
				for i := range pr.CI.Checks {
					pr.CI.Checks[i].State = model.CIOk
				}
			}
		})

	case "pr.test":
		conv, title := "", ""
		var testing *bool
		if pr := m.pr(a.PR); pr != nil {
			if pr.Number == 0 {
				return refuse("This branch is not published yet; its task's assistant tests it")
			}
			if pr.State == model.PRMerged {
				return refuse("It is already merged")
			}
			conv, title, testing = "pr:"+pr.ID, pr.ID, &pr.Testing
		} else if r := m.review(a.PR); r != nil {
			conv, title, testing = "review:"+r.ID, r.ID, &r.Testing
		} else {
			return errNotFound
		}
		if *testing {
			return refuse("The assistant is testing it already")
		}
		*testing = true
		m.say(conv, "owner", "Test it: run the tests and lint on its latest commit.")
		work := "test:" + a.PR
		m.startAgent(work, "", "Tests of "+title)
		id := a.PR
		m.soon(NoteFixDelay, func() {
			m.stopAgent(work)
			const report = "In the demo nothing really runs. With your agents connected, the assistant tests the latest commit in a folder of its own and reports here: everything passes, or what fails and where."
			tested := &model.TestReport{Time: m.now().UTC(), Text: report}
			if pr := m.pr(id); pr != nil {
				pr.Testing, pr.Tested = false, tested
			} else if r := m.review(id); r != nil {
				r.Testing, r.Tested = false, tested
			}
			m.say(conv, "assistant", report, "Ran the tests", "Ran the lint")
			m.conversation(conv).State = model.ConvDone
		})

	case "pr.ask":
		pr := m.pr(a.PR)
		if pr == nil {
			return errNotFound
		}
		if pr.Number == 0 {
			return refuse("This branch is not published yet")
		}
		conv := "pr:" + pr.ID
		m.say(conv, "owner", a.Text)
		m.conversation(conv).State = model.ConvWorking
		m.soon(ReplyDelay, func() {
			m.say(conv, "assistant", "In the demo there is no real assistant, just a note pretending to be one. With your agents connected the answer about this line would appear here, under it.")
			m.conversation(conv).State = model.ConvDone
		})

	case "task.release":
		t := m.task(a.Task)
		if t == nil {
			return errNotFound
		}
		merged := false
		for _, pr := range m.st.PullRequests {
			merged = merged || (pr.Task == t.Key && pr.State == model.PRMerged)
		}
		if !t.Started || t.Closed || !merged {
			return refuse("A release branch needs a started, open task with at least one merged change")
		}
		t.ReleaseAskedAt = &now
		m.say("task:"+t.Key, "event", "You asked the assistant to prepare a release branch. It will not push it.")

	case "question.answer", "question.snooze":
		var q *model.Question
		for i := range m.st.Questions {
			if m.st.Questions[i].ID == a.ID {
				q = &m.st.Questions[i]
			}
		}
		if q == nil {
			return errNotFound
		}
		if q.Status == model.QuestionAnswered {
			return refuse("This question is already answered")
		}
		if a.Type == "question.snooze" {
			until := now.Add(time.Duration(a.Days * 24 * float64(time.Hour)))
			q.Status, q.SnoozedUntil = model.QuestionSnoozed, &until
			break
		}
		q.Status, q.Answer, q.SnoozedUntil = model.QuestionAnswered, a.Answer, nil
		if t := m.task(q.Task); t != nil {
			t.LastAnswer = nil
			m.step(t, "You answered: "+action.Cut(a.Answer, 80), "done")
		}

	case "message.sent":
		for i := range m.st.OutgoingMessages {
			if msg := &m.st.OutgoingMessages[i]; msg.ID == a.ID {
				msg.Status, msg.SentAt = "sent", &now
				return nil
			}
		}
		return errNotFound

	case "review.start":
		r := m.review(a.ID)
		if r == nil {
			return errNotFound
		}
		if r.Status == "working" {
			return refuse("The review is already under way")
		}
		r.Status, r.ReviewStarted = "working", &now
		conv := "review:" + r.ID
		m.conversation(conv).State = model.ConvWorking
		id := r.ID
		m.soon(ReviewDelay, func() {
			r := m.review(id)
			if r == nil {
				return
			}
			r.Status = "ready"
			r.SummaryForAuthor = "Looks good. One small remark below."
			r.Drafts = append(r.Drafts, model.DraftComment{ID: m.nextID("d"), Text: "A short test for the empty state would make this safer."})
			m.say(conv, "assistant", "This change does what its title says and can be approved.\n\nI left one draft remark; nothing was published.", "Read the diff")
			m.conversation(conv).State = model.ConvDone
		})

	case "review.ask":
		r := m.review(a.ID)
		if r == nil {
			return errNotFound
		}
		conv := "review:" + r.ID
		m.say(conv, "owner", a.Text)
		m.conversation(conv).State = model.ConvWorking
		m.soon(ReplyDelay, func() {
			m.say(conv, "assistant", "In the demo there is no real assistant, just a note pretending to be one. With your agents connected the answer about this change would appear here.")
			m.conversation(conv).State = model.ConvDone
		})

	case "review.dropDraft":
		r := m.review(a.ID)
		if r == nil {
			return errNotFound
		}
		kept := r.Drafts[:0]
		for _, d := range r.Drafts {
			if d.ID != a.Draft {
				kept = append(kept, d)
			}
		}
		if len(kept) == len(r.Drafts) {
			return errNotFound
		}
		r.Drafts = kept

	case "review.comment":
		r := m.review(a.ID)
		if r == nil {
			return errNotFound
		}
		if r.Verdict != nil {
			return refuse("You already reviewed this commit")
		}
		r.Drafts = append(r.Drafts, model.DraftComment{ID: m.nextID("d"), File: a.File, Line: a.Line, Side: a.Side, Text: strings.TrimSpace(a.Text), Mine: true})

	case "review.editDraft":
		r := m.review(a.ID)
		if r == nil {
			return errNotFound
		}
		for i := range r.Drafts {
			if d := &r.Drafts[i]; d.ID == a.Draft {
				d.Text, d.Mine = strings.TrimSpace(a.Text), true // the owner's wording now
				return nil
			}
		}
		return errNotFound

	case "review.submit":
		r := m.review(a.ID)
		if r == nil {
			return errNotFound
		}
		if r.Verdict != nil {
			return refuse("You already reviewed this commit")
		}
		drafts := a.IncludeDrafts && len(r.Drafts) > 0
		if a.Verdict == "changes" && strings.TrimSpace(a.Text) == "" && !drafts {
			return refuse("Requesting changes needs a note to the author or at least one draft comment")
		}
		if a.Verdict == "comment" { // comments only: the review itself stays open
			if strings.TrimSpace(a.Text) == "" && !drafts {
				return refuse("There is nothing to post yet: write a comment first")
			}
			if drafts {
				r.Drafts = []model.DraftComment{}
			}
			return nil
		}
		r.Verdict = &model.Verdict{Kind: a.Verdict, Time: now}
		if drafts {
			r.Drafts = []model.DraftComment{}
		}

	case "access.signIn":
		for i := range m.st.Accesses {
			if ac := &m.st.Accesses[i]; ac.ID == a.ID {
				until := now.Add(SignInFor)
				ac.Status, ac.Expires, ac.Note = model.AccessOk, &until, "Signed in."
				return nil
			}
		}
		return errNotFound

	case "error.mark":
		for i := range m.st.Errors.Groups {
			if g := &m.st.Errors.Groups[i]; g.ID == a.ID {
				g.Mark = a.Mark // the owner's own mark, not someone's reaction in the channel: the row keeps its place
				return nil
			}
		}
		return errNotFound

	case "error.reply":
		for i := range m.st.Errors.Groups {
			if g := &m.st.Errors.Groups[i]; g.ID == a.ID {
				if !slices.ContainsFunc(g.Alerts, func(x model.Alert) bool { return x.Chat != "" }) {
					return refuse("This error was not raised in the team chat: there is no thread to reply in")
				}
				g.Reply, g.RepliedAt = strings.TrimSpace(a.Text), &now
				return nil
			}
		}
		return errNotFound

	case "error.note":
		for i := range m.st.Errors.Groups {
			if g := &m.st.Errors.Groups[i]; g.ID == a.ID {
				g.Note, g.NoteAt = strings.TrimSpace(a.Text), &now
				if g.Note == "" {
					g.NoteAt = nil
				}
				return nil
			}
		}
		return errNotFound

	case "settings.update":
		p, s := a.Settings, &m.st.Settings
		if p == nil {
			return refuse("Nothing to change")
		}
		set(&s.Theme, p.Theme)
		set(&s.PingAfterDays, p.PingAfterDays)
		set(&s.QuietHours.From, p.QuietFrom)
		set(&s.QuietHours.To, p.QuietTo)
		set(&s.DoNotPing, p.DoNotPing)
		set(&s.Schedule.TrackerSync, p.TrackerSync)
		set(&s.Schedule.Overnight, p.Overnight)
		if p.Cleanup != nil {
			s.Schedule.NoCleanup = !*p.Cleanup
		}
		set(&s.Favourites, p.Favourites)
		set(&s.TaskOrder, p.TaskOrder)
		set(&s.Tracker, p.Tracker)
		set(&s.TrackerAbout, p.TrackerAbout)
		set(&s.TrackerConnector, p.TrackerConnector)
		set(&s.TrackerEvery, p.TrackerEvery)
		set(&s.AlertSources, p.AlertSources)
		if sp := p.TrackerStages; sp != nil {
			if s.TrackerStages == nil {
				s.TrackerStages = map[string][]model.StageRule{}
			}
			if len(sp.Rules) == 0 {
				delete(s.TrackerStages, sp.Kind)
			} else {
				s.TrackerStages[sp.Kind] = sp.Rules
			}
		}
		set(&s.AnswerStyle, p.AnswerStyle)
		set(&s.MyRules, p.MyRules)
		set(&s.Team.On, p.TeamOn)
		set(&s.Team.People, p.TeamPeople)
		set(&s.Team.StuckDays, p.TeamStuckDays)

	case "context.refresh":
		m.st.Chat.Looking = true
		m.soon(LookDelay, func() {
			at := m.now().UTC()
			m.st.Chat.Looking, m.st.Chat.LookedAt, m.st.Chat.Error = false, &at, ""
		})

	case "cleanup.run":
		if m.st.Cleanup.Running {
			return refuse("A cleanup is already running")
		}
		m.st.Cleanup.Running = true
		m.soon(LookDelay, func() {
			at := m.now().UTC()
			c := &m.st.Cleanup
			c.Running, c.LastRun, c.Compacted, c.StillLong = false, &at, c.Compacted+c.StillLong, 0
		})

	case "knowledge.try":
		return m.tryKnowledge(a.Text, a.Bytes)

	case "knowledge.remove":
		return m.removeKnowledge(a.ID)

	case "knowledge.read":
		return m.readKnowledge()

	case "knowledge.folder":
		return m.linkFolder(a.Text)

	case "knowledge.sync":
		return m.syncFolder()

	case "knowledge.main":
		return m.markMain(a.Text)

	case "project.note":
		return m.chooseNote(a.Scope, a.Text)

	case "learn.study":
		return m.study(a.ID)

	case "learn.edit":
		return m.editLearned(a.ID, a.Text)

	case "demo.reset":
		st, err := loadSeed(m.now())
		if err != nil {
			return refuse("The demo data could not be reset")
		}
		m.st = st

	case "repos.get": // the test data has its copies already

	case "pick.set", "pick.list", "pick.search":
		return m.doPick(a)

	default:
		return refuse("This action is not available in the demo yet")
	}
	return nil
}

func set[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

// closing says what closing a task would lose, as with one's own data:
// only commits that were never published exist nowhere but here.
func closing(t model.Task, prs []model.PullRequest) *model.Closing {
	if t.Closed {
		return nil
	}
	if !t.Started {
		return &model.Closing{Safe: true, Text: "Nothing was built for this task yet."}
	}
	merged, local := true, false
	for _, p := range prs {
		if p.Task != t.Key {
			continue
		}
		merged = merged && p.State == model.PRMerged
		local = local || p.Number == 0
	}
	switch {
	case local:
		return &model.Closing{Text: "The commits of this task were never published. They exist only on this machine and will be lost."}
	case merged:
		return &model.Closing{Safe: true, Text: "Its changes are merged."}
	}
	return &model.Closing{Safe: true, Text: "Its commits are published and stay on the code host."}
}

// demoFixDiff is what the assistant's merge of a conflicted branch changed, in the demo.
const demoFixDiff = `diff --cc src/footer.tsx
--- a/src/footer.tsx
+++ b/src/footer.tsx
@@@ -1,3 -1,3 +1,3 @@@
  export const links = [
- 	"home", "about",
 -	"home", "help",
++	"home", "about", "help",
  ];
`

// ChatContext is the demo's stand-in for the messages around a chat
// message: what came before it in the demo, then the message as written.
func (m *Mock) ChatContext(id string, _ bool) (model.ChatContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.chatItem(id)
	if c == nil {
		return model.ChatContext{}, fmt.Errorf("no message %q", id)
	}
	text := c.Quote
	if text == "" {
		text = c.Text
	}
	out := model.ChatContext{ID: id, Messages: []model.ChatMessage{}}
	var lines []model.ChatLine
	if b := c.Before; b != nil {
		out.Thread = len(b.Thread) > 0
		lines = append(lines, b.Thread...)
		if len(lines) == 0 && b.You != "" {
			lines = append(lines, model.ChatLine{Mine: true, Text: b.You})
			if b.Them != "" {
				lines = append(lines, model.ChatLine{Who: c.Who, Text: b.Them})
			}
		}
	}
	if len(lines) == 0 {
		lines = []model.ChatLine{{Who: c.Who, Text: "Morning! Quick one when you have a minute."}, {Mine: true, Text: "Sure, go ahead."}}
	}
	at := c.Time.Add(-time.Duration(len(lines)) * 4 * time.Minute)
	for _, l := range lines {
		who := l.Who
		if l.Mine {
			who = "You"
		} else if who == "" {
			who = c.Who
		}
		out.Messages = append(out.Messages, model.ChatMessage{Who: who, Mine: l.Mine, Time: at, Text: l.Text})
		at = at.Add(4 * time.Minute)
	}
	out.Messages = append(out.Messages, model.ChatMessage{Who: c.Who, This: true, Time: c.Time, Text: text})
	return out, nil
}
