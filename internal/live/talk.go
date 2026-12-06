// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/media"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
)

const (
	// A conversation the agent holds is made shorter before the next
	// request once it fills this share of what the model can hold, or
	// LongContext tokens where the agent does not say: the agent writes
	// itself a short note and continues from it in a fresh conversation.
	// What the owner sees does not change.
	LongShare   = 65 // percent
	LongContext = 120_000

	// The changes handed to an agent to review take at most DiffShare of
	// what its model holds, or of DiffWindow tokens where the agent has not
	// said; a token is about tokenChars characters of code.
	DiffShare  = 40 // percent
	DiffWindow = 200_000
	tokenChars = 3

	// MaxTalks is how many conversations may be answered at once.
	MaxTalks = 4

	handoverTimeout = 5 * time.Minute
	stepEvery       = time.Second // how often a new step is announced to the browser
	recapTurns      = 8
	recapTurn       = 600 // characters of one turn in a summary made by the app

	scopeGeneral = "general"
	scopeApp     = "app"
	taskPrefix   = "task:" // the conversation of a task is named after its key

	handoverRequest = "Write the hand-over note for this conversation now."
	shortenedStep   = "Continued from a short summary of this chat"
)

// long is how full a conversation may grow before it is made shorter, for
// a model that holds window tokens; 0 is not known.
func long(window int) int {
	if window <= 0 {
		return LongContext
	}
	return window * LongShare / 100
}

// diffRoom is how many characters of changes one request may carry, for a
// model that holds window tokens; 0 is not known.
func diffRoom(window int) int {
	if window <= 0 {
		window = DiffWindow
	}
	return window * DiffShare / 100 * tokenChars
}

// window is how many tokens an agent's model holds, as its latest answer
// that said so told; 0 when none did.
func (l *Live) window(engine string) int {
	convs, err := l.o.Store.Conversations()
	if err != nil {
		return 0
	}
	var latest time.Time
	out := 0
	for _, c := range convs {
		if c.Engine == engine && c.Window > 0 && !c.Updated.Before(latest) {
			latest, out = c.Updated, c.Window
		}
	}
	return out
}

// talk is one answer in the making.
type talk struct {
	cancel context.CancelFunc
	since  time.Time
	began  time.Time // by the machine's own clock, for how long it has run
	text   string    // what the agent says it is doing
	told   time.Time
	failed string // why the last request got no answer, in words for the owner
	key    string // its place among the talks
	asked  string // the owner's words it answers

	// Work in the background (file errands.go):
	of     string // the conversation its result goes to; empty for the answer of a conversation
	title  string // what it works on, in a few words
	dir    string
	writes bool
}

// job is everything one answer needs, decided before it starts.
type job struct {
	scope   string
	engine  agents.Engine
	program string
	kind    playbook.Kind
	dir     string
	access  runner.Access
	work    playbook.Job // decides the model when the owner named none
	rules   string
	also    []string // more folders it may read
	prompt  string
	model   string
	effort  string
	note    string // why the model is a lower one, shown with each step
	owned   bool   // the owner named the model: it is never swapped
	lang    string // the language the owner writes in, when its letters tell
	shorten bool   // long conversations may be made shorter
	// The agent the owner talks to only reads and answers fast; what takes
	// longer it hands to a background agent, which gets these instead.
	talker     bool
	asked      string // the owner's own words
	workRules  string
	workAccess runner.Access
	quiet      bool // the answer is used by the app and not shown as a turn
	waits      bool // whatever is answered, the next word is the owner's
	// reads takes out of an answer what the app keeps and returns what is
	// shown; fails hears why no answer came.
	reads func(answer string) string
	fails func(err error)
	files []media.Kept // what the owner attached to the message
	skill string       // the rules of the skill the message asks for, if any
	// A task's build in a copy the app made may push its own branch: push
	// names it, protected the default branch, env the token for that
	// repository only (see pushFor).
	push, protected string
	env             []string
}

// working lists the conversations an agent is answering in, oldest first.
func (l *Live) working() []model.Agent {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]model.Agent, 0, len(l.talks))
	for name, t := range l.talks {
		a := model.Agent{ID: name, Text: t.text, Since: t.since, About: t.title, Place: l.placeOf(name)}
		if key, ok := strings.CutPrefix(name, taskPrefix); ok {
			a.Task = key
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since.Before(out[j].Since) })
	return out
}

func (l *Live) today() string { return l.o.Now().Format("2006-01-02") }

// Conversation returns what was said, oldest first. A conversation nobody
// started yet is empty, not missing.
func (l *Live) Conversation(name string) (model.Conversation, bool) {
	out := model.Conversation{Name: name, State: model.ConvIdle, Turns: []model.ConversationTurn{}}
	if c, ok, _ := l.o.Store.Conversation(name); ok {
		out.State = c.State
	}
	turns, _ := l.o.Store.Turns(name)
	for _, t := range turns {
		turn := model.ConversationTurn{Role: t.Role, Text: t.Text, Time: t.Time, Tokens: t.Tokens, Files: read(t.Files)}
		for _, s := range t.Steps {
			turn.Steps = append(turn.Steps, model.TurnStep{Text: s})
		}
		out.Turns = append(out.Turns, turn)
	}
	out.Background = l.background(name)
	return out, true
}

// recover runs once at the start: an answer that was being written when the
// app stopped will never arrive, so its conversation says so.
func (l *Live) recover() {
	all, _ := l.o.Store.Conversations()
	for _, c := range all {
		if c.State != model.ConvWorking {
			continue
		}
		l.event(c.Name, "The app was restarted while the assistant was answering. Send your message again.")
		c.State, c.Updated = model.ConvError, l.o.Now().UTC()
		_ = l.o.Store.SaveConversation(c)
	}
	l.lostErrands()
}

func (l *Live) event(conversation, text string) {
	_ = l.o.Store.AddTurn(conversation, store.Turn{Role: "event", Text: text, Time: l.o.Now().UTC()})
}

// fail writes into the conversation why a request got no answer and keeps
// the sentence for whoever started the request.
func (l *Live) fail(t *talk, conversation, text string) {
	l.event(conversation, text)
	l.mu.Lock()
	t.failed = text
	l.mu.Unlock()
}

// workFor says what kind of work a scope is: a question keeps the agent's
// own default model, a change to the app is building.
func workFor(kind playbook.Kind) playbook.Job {
	if kind == playbook.App {
		return playbook.Build
	}
	return playbook.Question
}

// askedAgain says the owner asks again in a conversation because what they
// asked for did not come: see playbook.AskedAgain. The turns are the ones
// before this message.
func askedAgain(asked string, turns []store.Turn) bool {
	var earlier []string
	since := ""
	for _, t := range turns {
		switch t.Role {
		case "owner":
			earlier, since = append(earlier, t.Text), ""
		case "assistant", "event":
			since += t.Text + "\n"
		}
	}
	return playbook.AskedAgain(asked, earlier, since)
}

// place says, for a scope, which rules apply, where the agent works and how
// much it may do there.
func (l *Live) place(scope string) (playbook.Kind, string, runner.Access, error) {
	switch scope {
	case scopeGeneral:
		if l.o.WorkDir == "" {
			return "", "", 0, refuse("the assistant has no folder to work in")
		}
		return playbook.General, l.o.WorkDir, runner.ReadOnly, nil
	case scopeApp:
		if l.o.SourceDir == "" {
			return "", "", 0, refuse("changing this app needs the folder of its code: start the app with -source and that folder")
		}
		return playbook.App, l.o.SourceDir, runner.Write, nil
	}
	if name, ok := strings.CutPrefix(scope, "project:"); ok {
		if r, known := l.repository(name); known {
			return playbook.General, r.Dir, runner.ReadOnly, nil // it reads the owner's own checkout and changes nothing
		}
	}
	return "", "", 0, refuse("this project is not among the repositories the app knows")
}

// pick turns the owner's choice for one request into an engine and a model.
// Codex and Gemini are other engines, not models; a named Claude model is answered
// by Claude Code; no choice means the engine chosen for the app.
func (l *Live) pick(choice string) (agents.Engine, string, error) {
	return l.pickFrom(choice, l.engine())
}

// pickFrom is pick for a conversation that already has its own agent: no
// choice keeps that one.
func (l *Live) pickFrom(choice, usual string) (agents.Engine, string, error) {
	id, name := usual, ""
	switch choice {
	case "", "auto":
	case "codex", "gemini":
		id = choice
	default:
		id, name = "claude-code", choice
	}
	e, ok := agents.Known(id)
	if !ok {
		return e, "", refuse("choose Claude Code or Codex first, in Settings")
	}
	installed := func() bool {
		for _, f := range l.engines {
			if f.ID == id && f.Installed {
				return true
			}
		}
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !installed() {
		l.engines = l.o.Detect() // it may have been installed a moment ago
	}
	if !installed() {
		return e, "", refuse("%s was not found on this machine", e.Name)
	}
	return e, name, nil
}

// effortFor passes the owner's choice on in the words the engine knows.
func effortFor(engine, effort string) string {
	switch {
	case effort == "auto":
		return ""
	case engine == "codex" && effort == "max":
		return "xhigh"
	}
	return effort
}

// ask takes the owner's message, shows it at once and lets the agent answer
// in the background.
func (l *Live) ask(a action.Action) error {
	kind, dir, access, err := l.place(a.Scope)
	if err != nil {
		return err
	}
	skill, how, isSkill := playbook.SkillOf(a.Skill)
	choice := a.Model
	if isSkill && skill.Writes && (choice == "" || choice == "auto") {
		// Words for other people are Gemini's when it is there, unless the owner named somebody for this message.
		if writer := playbook.Writer("", l.hasGemini()); writer != "" {
			choice = writer
		}
	}
	engine, name, err := l.pick(choice)
	if err != nil {
		return err
	}
	program, ok := engine.Program(l.o.Look)
	if !ok {
		return refuse("%s was not found on this machine", engine.Name)
	}
	if engine.ReadsOnly && access == runner.Write {
		return refuse("%s only answers and reviews here: pick Claude Code or Codex for what changes files", engine.Name)
	}
	set := l.settings()
	// The one who talks only reads, so the owner is never kept waiting by
	// long work: that goes to a background agent with the rights of the place.
	rules, also, err := l.rulesFor(kind, set.AnswerStyle, playbook.Talker)
	if err != nil {
		return err
	}
	workRules, _, err := l.rulesFor(kind, set.AnswerStyle, playbook.Background)
	if err != nil {
		return err
	}
	// What was learned about the repository of a project's conversation goes along.
	project, _ := strings.CutPrefix(a.Scope, "project:")
	if project == a.Scope {
		project = "" // not a project's conversation
	}
	learnt := l.learnedRules(kind, project, isSkill && skill.Writes)
	rules, workRules = rules+learnt, workRules+learnt
	shown, skillRules := "", ""
	if a.Skill != "" {
		switch ok := isSkill; {
		case !ok || kind != playbook.General:
			return refuse("the assistant cannot do this here")
		case skill.Needs == playbook.NeedsFile && len(also) == 0:
			return refuse("the assistant cannot do this here") // without the file there is nothing to apply the rules to
		case skill.Needs == playbook.NeedsWork:
			shown = "\n\n" + l.digest()
		}
		rules, workRules, skillRules = rules+"\n"+how, workRules+"\n"+how, how
	} else if kind == playbook.General {
		// The owner asks in their own words and the agent picks the skill
		// that fits (its rules are the talker's); the ones on the owner's
		// work need what the app shows.
		if playbook.AboutWork(a.Text) {
			shown = "\n\n" + l.digest()
		}
	}
	files, err := l.attached(a.Scope, a.Attachments)
	if err != nil {
		return err
	}
	prompt := a.Text + attachedNote(files) + shown
	also = l.withAttached(a.Scope, also, files)
	if a.Page != "" && kind == playbook.General {
		// Only the page's name goes along, never what is on it.
		prompt += "\n\n(The owner is looking at the page “" + a.Page + "” of the app.)"
	}
	// The right model for the job, unless the owner named one for this message.
	// A lookup keeps the agent's default; a question that needs reasoning,
	// or one asked again after a failed or empty answer, gets a stronger model.
	conv, _, _ := l.o.Store.Conversation(a.Scope)
	turns, _ := l.o.Store.Turns(a.Scope)
	failed := conv.State == model.ConvError || askedAgain(a.Text, turns)
	use, note := l.choose(engine.ID, workFor(kind), playbook.Signs{Text: a.Text, Failed: failed},
		playbook.Choice{Model: name, Effort: effortFor(engine.ID, a.Effort)})
	j := job{scope: a.Scope, engine: engine, program: program, kind: kind, dir: dir, access: runner.ReadOnly, work: workFor(kind), also: also,
		rules: rules, talker: true, asked: a.Text, workRules: workRules, workAccess: access,
		prompt: prompt, model: use.Model, effort: use.Effort, note: note, owned: name != "", shorten: !set.Schedule.NoCleanup, files: files, skill: skillRules}

	return l.put(j)
}

// put shows the owner's message at once and has it answered: now, or behind
// the answer that is being written in its conversation.
func (l *Live) put(j job) error {
	heard := false
	for {
		ctx, t, err := l.begin(j.scope, "Reading your message")
		if err != nil && !errors.Is(err, errBusy) {
			return err
		}
		if !heard { // shown at once, whoever answers it
			if herr := l.heard(j.scope, "owner", j.asked, j.files...); herr != nil {
				if err == nil {
					l.done(j.scope, t)
				}
				return herr
			}
			heard = true
		}
		if err == nil {
			l.mu.Lock()
			t.asked = j.asked
			l.mu.Unlock()
			go l.answer(ctx, t, j)
			return nil
		}
		// An answer is being written here: the message waits behind it, but
		// not for long.
		if writing := l.queue(j); writing != nil {
			time.AfterFunc(max(l.o.Patience-time.Since(writing.began), 0), func() { l.impatient(j.scope, writing) })
			return nil
		}
	}
}

// errBusy says that an answer is being written in a conversation.
var errBusy = errors.New("the assistant is still answering here; wait for it or stop it")

// begin takes the one place an agent has in a conversation. Whoever got it
// gives it back with done.
func (l *Live) begin(scope, doing string) (context.Context, *talk, error) {
	ctx, cancel := context.WithCancel(context.Background())
	l.mu.Lock()
	defer l.mu.Unlock()
	answering := 0
	for _, t := range l.talks {
		if t.of == "" { // work in the background has its own limit
			answering++
		}
	}
	switch {
	case l.talks[scope] != nil:
		cancel()
		return nil, nil, errBusy
	case answering >= MaxTalks:
		cancel()
		return nil, nil, refuse("the assistant is answering in %d chats already; wait for one or stop it", MaxTalks)
	}
	t := l.newTalk(scope, doing, cancel)
	l.talks[scope] = t
	return ctx, t, nil
}

func (l *Live) newTalk(key, doing string, cancel context.CancelFunc) *talk {
	return &talk{cancel: cancel, since: l.o.Now().UTC(), began: time.Now(), text: doing, key: key}
}

// mark writes down the state a conversation is in.
func (l *Live) mark(scope, state string) {
	conv, _, _ := l.o.Store.Conversation(scope)
	conv.Name, conv.State, conv.Updated = scope, state, l.o.Now().UTC()
	_ = l.o.Store.SaveConversation(conv)
}

// heard adds what was just said to a conversation and marks it as being
// answered.
func (l *Live) heard(scope, role, text string, files ...media.Kept) error {
	now := l.o.Now().UTC()
	conv, _, _ := l.o.Store.Conversation(scope)
	conv.Name, conv.State, conv.Updated = scope, model.ConvWorking, now
	err := l.o.Store.AddTurn(scope, store.Turn{Role: role, Text: text, Time: now, Files: written(files)})
	if err == nil {
		err = l.o.Store.SaveConversation(conv)
	}
	if err != nil {
		return refuse("your message could not be saved")
	}
	return nil
}

// mine says whether this talk is still the one its conversation waits for.
func (l *Live) mine(scope string, t *talk) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.talks[scope] == t
}

// done forgets a talk that ended, unless a newer one took its place.
func (l *Live) done(scope string, t *talk) {
	t.cancel()
	l.mu.Lock()
	if l.talks[scope] == t {
		delete(l.talks, scope)
	}
	l.mu.Unlock()
}

// doing records what the agent says it is doing and tells the browser, but
// not more often than once a second.
func (l *Live) doing(t *talk, text string) {
	l.mu.Lock()
	t.text = text
	tell := time.Since(t.told) >= stepEvery
	if tell {
		t.told = time.Now()
	}
	l.mu.Unlock()
	if tell {
		l.changed()
	}
}

func (l *Live) run(ctx context.Context, t *talk, j job, session, prompt string) (runner.Result, error) {
	res, err := l.o.Run(ctx, runner.Request{Engine: j.engine.ID, Program: j.program, Dir: j.dir, Session: session, Prompt: prompt,
		Rules: j.rules, Also: j.also, Model: j.model, Effort: j.effort, Language: j.lang, Access: j.access, Commands: readCommands(j), Tools: l.readTools(j.engine.ID), Env: append(l.agentEnv(j.engine.ID), j.env...),
		Push: j.push, Protected: j.protected}, func(step string) { l.doing(t, stepLine(step, j.note)) })
	l.ran(j.engine.ID, res, err)
	if j.dir != "" { // it may have committed: the pages read the branches again
		l.lookAtBranches()
	}
	if line := runner.BlockedLine(res.Blocked); line != "" && err == nil && j.access == runner.ReadOnly {
		res.Answer = strings.TrimSpace(res.Answer) + "\n\n" + line
	}
	return res, err
}

// answer answers the owner in a conversation: the message it was started
// for, then whatever the owner wrote meanwhile.
func (l *Live) answer(ctx context.Context, t *talk, j job) {
	defer l.changed()
	for {
		l.say(ctx, t, j)
		more := false
		if ctx, t, j, more = l.next(t); !more {
			return
		}
		l.mark(j.scope, model.ConvWorking)
		l.changed()
	}
}

// say sends one request in a conversation and records what came back: the
// answer, or what went wrong. It reports whether an answer came, and never
// leaves the conversation in the working state.
func (l *Live) say(ctx context.Context, t *talk, j job) (runner.Result, bool) {
	conv, _, _ := l.o.Store.Conversation(j.scope)
	if !l.mine(j.scope, t) { // a new chat was started meanwhile
		return runner.Result{}, false
	}
	fresh := func(note string) {
		conv.Handover, conv.Session, conv.Answers, conv.Context = note, "", 0, 0
	}
	shortened := false
	switch {
	case conv.Session != "" && conv.Engine != j.engine.ID:
		// The other agent never saw this conversation: it gets a summary.
		fresh(l.recap(j.scope))
		l.event(j.scope, j.engine.Name+" answers from here on; it got a short summary of what was said.")
	case conv.Session != "" && j.shorten && conv.Context >= long(conv.Window):
		l.doing(t, "Making the conversation shorter")
		if note := l.handover(ctx, t, j, conv.Session); ctx.Err() == nil { // stopped meanwhile: the conversation stays as it was
			fresh(note)
			// Nothing the owner has to do: it is told only among the
			// steps of the answer.
			shortened = true
		}
	}

	// What happened in the background since the agent was last asked goes
	// along, so it knows what the owner has already read.
	news, _ := l.o.Store.News(j.scope)
	// The app's own words go along in English: the agent is told which
	// language the owner writes in, so it does not drift into English.
	j.lang = l.ownerLanguage(j.scope)
	request := func() string { return withNews(news, withNote(conv.Handover, j.prompt)) + runner.AnswerIn(j.lang) }
	if j.note != "" {
		l.doing(t, j.note)
	}
	res, err := l.run(ctx, t, j, conv.Session, request())
	if errors.Is(err, runner.ErrNoModel) && ctx.Err() == nil && j.model != "" && !j.owned {
		// The account cannot use the model: once more, one tier lower or
		// with the agent's own default, and not that model again.
		l.lacks(j.engine.ID, j.model)
		gone := j.model
		j.model = playbook.Below(gone)
		j.note = playbook.Instead(j.model, gone)
		l.doing(t, j.note)
		res, err = l.run(ctx, t, j, conv.Session, request())
	}
	if err != nil && conv.Session != "" && ctx.Err() == nil && !errors.Is(err, runner.ErrSignIn) && len(res.Steps) == 0 && res.Answer == "" {
		// The agent could not continue its own conversation (it may have
		// tidied it away): start a new one from a summary, once.
		fresh(l.recap(j.scope))
		res, err = l.run(ctx, t, j, "", request())
	}

	if l.moved(t) { // the owner wrote again meanwhile: this answer went on in the background and reports like any work there
		switch {
		case err == nil && j.reads != nil:
			res.Answer = j.reads(res.Answer)
		case err != nil && j.fails != nil:
			j.fails(err)
		}
		l.report(t, j.engine.Name, res, err)
		l.startErrands()
		return runner.Result{}, false
	}
	if !l.mine(j.scope, t) { // a new chat was started while the agent worked: nothing is added behind the owner's back
		if j.fails != nil {
			j.fails(context.Canceled)
		}
		return runner.Result{}, false
	}
	if res.Session != "" {
		conv.Engine, conv.Session, conv.Context = j.engine.ID, res.Session, res.Context
		if res.Window > 0 {
			conv.Window = res.Window
		}
		conv.Handover = "" // it is part of the agent's conversation now
	}
	var title, brief string
	hands := false
	switch {
	case err == nil:
		conv.Answers++
		answer := res.Answer
		if j.talker {
			answer, title, brief, hands = handedOver(res.Answer)
		}
		if j.reads != nil {
			answer = j.reads(answer)
		}
		conv.State = model.ConvDone
		if j.waits || strings.HasSuffix(strings.TrimSpace(answer), "?") {
			conv.State = model.ConvWaiting
		}
		if shortened {
			res.Steps = append([]string{shortenedStep}, res.Steps...)
		}
		if !j.quiet {
			_ = l.o.Store.AddTurn(j.scope, store.Turn{Role: "assistant", Text: answer, Steps: res.Steps, Tokens: res.Tokens, Time: l.o.Now().UTC()})
		}
		if news != "" {
			_ = l.o.Store.DropNews(j.scope, news)
		}
	case errors.Is(err, context.Canceled):
		conv.State = model.ConvIdle
		l.event(j.scope, "Stopped.")
	case errors.Is(err, runner.ErrSignIn):
		conv.State = model.ConvError
		l.fail(t, j.scope, j.engine.Name+" is not signed in on this machine. Sign in once in a terminal there, then send your message again.")
	default:
		conv.State = model.ConvError
		l.fail(t, j.scope, "The assistant could not answer: "+err.Error()+".")
	}
	conv.Updated = l.o.Now().UTC()
	_ = l.o.Store.SaveConversation(conv)
	if err != nil && j.fails != nil {
		j.fails(err)
	}
	if hands {
		l.handOver(j, title, brief)
	}
	return res, err == nil
}

// handover asks the agent for a note about its conversation so far, without
// tools. When that fails the app writes the summary itself.
func (l *Live) handover(ctx context.Context, t *talk, j job, session string) string {
	rules, also, err := l.rulesFor(playbook.Handover, "") // the note names the owner's projects and people the way their notes do
	if err != nil {
		return l.recap(j.scope)
	}
	if len(also) > 0 && !slices.Contains(j.also, also[0]) {
		j.also = append(slices.Clone(j.also), also...)
	}
	ctx, cancel := context.WithTimeout(ctx, handoverTimeout)
	defer cancel()
	// The note is simple work, so the effort is low. The model stays the
	// conversation's own: another model would have to read all of it anew at
	// full price, which costs more than the note saves.
	j.rules, j.access, j.model, j.effort = rules, runner.ReadOnly, "", playbook.For(j.engine.ID, playbook.Bulk).Effort
	res, err := l.run(ctx, t, j, session, handoverRequest)
	if err != nil || strings.TrimSpace(res.Answer) == "" {
		return l.recap(j.scope)
	}
	return res.Answer
}

// recap is the app's own summary: the last things said, cut short. The
// message being answered is left out; it follows the note anyway.
func (l *Live) recap(scope string) string {
	turns, _ := l.o.Store.Turns(scope)
	var said []string
	for _, t := range turns {
		switch t.Role {
		case "owner":
			said = append(said, "Owner: "+cut(t.Text, recapTurn))
		case "assistant":
			said = append(said, "Assistant: "+cut(t.Text, recapTurn))
		}
	}
	if len(said) > 0 && strings.HasPrefix(said[len(said)-1], "Owner: ") {
		said = said[:len(said)-1]
	}
	if len(said) > recapTurns {
		said = said[len(said)-recapTurns:]
	}
	if len(said) == 0 {
		return ""
	}
	return "The last things said, written down by the app:\n\n" + strings.Join(said, "\n\n")
}

func cut(text string, max int) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max-1]) + "…"
}

// withNote puts the note about the earlier conversation in front of the
// request that starts a new one.
func withNote(note, prompt string) string {
	if strings.TrimSpace(note) == "" {
		return prompt
	}
	return "Hand-over note from the earlier part of this conversation:\n\n" + strings.TrimSpace(note) + "\n\n---\n\nThe owner's request:\n\n" + prompt
}

// withNews puts what happened in the background in front of a request.
func withNews(news, prompt string) string {
	if strings.TrimSpace(news) == "" {
		return prompt
	}
	return "Since your last answer in this conversation (the owner has seen all of it here):\n\n" + strings.TrimSpace(news) + "\n\n---\n\n" + prompt
}

// forget starts a new chat: the agent is stopped, with its work in the
// background, and everything said is removed, here and for the agent's
// next request.
func (l *Live) forget(scope string) error {
	l.mu.Lock()
	var gone []string
	for key, t := range l.talks {
		if key == scope || t.of == scope {
			t.cancel()
			delete(l.talks, key) // its answer, if one still comes, is not wanted
			gone = append(gone, key)
		}
	}
	gone = append(gone, l.unqueue(func(e errand) bool { return e.j.scope == scope })...)
	delete(l.waiting, scope)
	l.mu.Unlock()
	l.dropErrands(gone...)
	l.startErrands()
	if err := l.o.Store.DropConversation(scope); err != nil {
		return refuse("the chat could not be removed")
	}
	if l.o.Media != nil {
		l.o.Media.Forget(scope) // what was attached there goes with it
	}
	return nil
}

// stop stops one agent, by the name it is listed under, or all of them.
// Stopping all also drops what waits to be started.
func (l *Live) stop(id string) {
	l.mu.Lock()
	for name, t := range l.talks {
		if id == "" || id == name {
			t.cancel()
		}
	}
	var waited []errand
	for _, e := range l.queued {
		if id == "" || id == e.key {
			waited = append(waited, e)
		}
	}
	l.unqueue(func(e errand) bool { return id == "" || id == e.key })
	if id == "" {
		l.waiting = map[string][]job{}
	}
	l.mu.Unlock()
	for _, e := range waited {
		l.dropErrands(e.key)
		l.event(e.j.scope, "Not started in the background, as you stopped it: "+e.title)
	}
}
