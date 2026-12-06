// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
)

// The owner is never kept waiting by long work. The agent that talks in a
// conversation only reads and answers fast; what takes longer it hands to a
// background agent with a brief (an errand). The conversation is free at
// once, the errand's report arrives there as a message of its own, and the
// talking agent is told about it with the owner's next message.
//
// Two things hold even when the talking agent misjudges: a message sent
// while an answer is being written is never refused, it waits behind that
// answer; and when the answer takes longer than Patience, it goes on in the
// background like an errand and the new message is answered at once.

const (
	// Patience is how long a new message of the owner waits for the answer
	// that is being written.
	Patience = time.Minute
	// MaxErrands is how many pieces of work run in the background at once;
	// more wait for a free place.
	MaxErrands = 3

	backgroundHeading = "## In the background"
	errandMark        = "#bg" // between a conversation's name and the number of its errand
	metaErrands       = "errands"
	titleLength       = 80
	newsLength        = 3000 // characters of one report the talking agent is told
)

// errand is work for the background that waits for a free place.
type errand struct {
	key   string
	title string
	since time.Time
	j     job
}

// errandNote is what is kept of an errand, so a restart can start it again,
// or say it was lost.
type errandNote struct {
	Of    string    `json:"of"`
	Title string    `json:"title"`
	Work  *keptWork `json:"work,omitempty"` // a handed-over errand: enough to start it again
}

// keptWork is what an errand that was handed over needs to start again
// after a restart. It starts again once: if it was under way at a second
// restart too, it is said to be lost.
type keptWork struct {
	Engine  string        `json:"engine"`
	Kind    playbook.Kind `json:"kind"`
	Dir     string        `json:"dir"`
	Access  runner.Access `json:"access"`
	Work    playbook.Job  `json:"work"`
	Rules   string        `json:"rules"`
	Also    []string      `json:"also,omitempty"`
	Prompt  string        `json:"prompt"`
	Model   string        `json:"model,omitempty"`
	Effort  string        `json:"effort,omitempty"`
	Owned   bool          `json:"owned,omitempty"`
	Resumed bool          `json:"resumed,omitempty"`
}

func keep(j job) *keptWork {
	return &keptWork{Engine: j.engine.ID, Kind: j.kind, Dir: j.dir, Access: j.access, Work: j.work, Rules: j.rules, Also: j.also,
		Prompt: j.prompt, Model: j.model, Effort: j.effort, Owned: j.owned}
}

// resumable is the job of a kept errand, when its agent is still on this
// machine.
func (l *Live) resumable(of string, w *keptWork) (job, bool) {
	if w == nil || w.Resumed {
		return job{}, false
	}
	engine, ok := agents.Known(w.Engine)
	if !ok {
		return job{}, false
	}
	program, ok := engine.Program(l.o.Look)
	if !ok {
		return job{}, false
	}
	return job{scope: of, engine: engine, program: program, kind: w.Kind, dir: w.Dir, access: w.Access, work: w.Work, rules: w.Rules,
		also: w.Also, prompt: w.Prompt + resumedNote, model: w.Model, effort: w.Effort, owned: w.Owned}, true
}

// resumedNote goes with work started again after a restart: part of it may
// be done already.
const resumedNote = "\n\n(This work was started before the app restarted and is started again now. Part of it may be done already: look at what is there, in the files and in the repository's history, before you begin.)"

// handedOver splits the answer of the talking agent into what the owner
// reads and the work it hands over: a short name and the brief.
func handedOver(answer string) (shown, title, brief string, ok bool) {
	before, after, found := cutAt(answer, backgroundHeading)
	if brief = strings.TrimSpace(after); !found || brief == "" {
		return answer, "", "", false
	}
	if title = strings.Trim(firstLine(brief, titleLength), "#*_`:. "); title == "" {
		title = "Work in the background"
	}
	if shown = strings.TrimSpace(before); shown == "" {
		shown = "Started in the background: " + title + "."
	}
	return shown, title, brief, true
}

// handOver gives a piece of work to a background agent. It starts at once
// when a place is free, and never while another agent changes files in the
// same folder.
func (l *Live) handOver(j job, title, brief string) {
	w := j
	w.rules, w.access, w.prompt = j.workRules, j.workAccess, brief+attachedNote(j.files)
	if given := l.given(j.scope); given != "" {
		w.prompt += "\n\n" + given
	}
	if j.kind == playbook.App {
		// A change to the app runs with nobody watching: the background
		// agent reads what the owner actually said, not only the brief, and
		// gets the strongest model unless the owner named one.
		if said := l.recap(j.scope); said != "" {
			w.prompt += "\n\n## The conversation this work came from\n\n" + said
		}
		if !j.owned {
			use, note := l.choose(j.engine.ID, playbook.Change, playbook.Signs{Text: j.asked, Plan: brief}, playbook.Choice{})
			w.work, w.model, w.effort, w.note = playbook.Change, use.Model, use.Effort, note
		}
	}
	w.talker, w.shorten = false, false
	l.mu.Lock()
	key := l.errandKey(j.scope)
	l.queued = append(l.queued, errand{key: key, title: title, since: l.o.Now().UTC(), j: w})
	l.mu.Unlock()
	l.keepErrand(key, errandNote{Of: j.scope, Title: title, Work: keep(w)})
	l.startErrands()
}

// given lists, word for word, the concrete things the owner gave in a
// conversation: addresses, keys of tickets, names in quotes. A brief is
// written in a few lines and drops them easily; a background agent that
// does not have them builds a field where the owner must type them again.
func (l *Live) given(scope string) string {
	turns, _ := l.o.Store.Turns(scope)
	var texts []string
	for _, t := range turns {
		if t.Role == "owner" {
			texts = append(texts, t.Text)
		}
	}
	found := givenFacts(texts)
	if len(found) == 0 {
		return ""
	}
	return "## What the owner gave in the conversation\n\nUse these values as they are; never ask the owner for them again or build a place to type them in.\n\n- " + strings.Join(found, "\n- ")
}

const (
	maxGiven    = 20 // facts handed on, the latest ones
	quotedRunes = 60 // a longer quote is a sentence, not a name
)

var (
	givenURL    = regexp.MustCompile(`https?://[^\s<>"'«»()\[\]]+`)
	givenKey    = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-\d+\b`)
	givenQuoted = regexp.MustCompile(`«([^«»\n]+)»|“([^“”\n]+)”|"([^"\n]+)"`)
)

// givenFacts finds the addresses, ticket keys and quoted names in the
// owner's messages, each once, the latest last.
func givenFacts(texts []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(f string) {
		f = strings.TrimRight(strings.TrimSpace(f), ".,;:!?")
		if f == "" || seen[f] {
			return
		}
		seen[f] = true
		out = append(out, f)
	}
	for _, text := range texts {
		for _, u := range givenURL.FindAllString(text, -1) {
			add(u)
		}
		for _, k := range givenKey.FindAllString(text, -1) {
			add(k)
		}
		for _, m := range givenQuoted.FindAllStringSubmatch(text, -1) {
			q := m[1] + m[2] + m[3]
			if utf8.RuneCountInString(q) <= quotedRunes && !givenURL.MatchString(q) {
				add("“" + strings.TrimSpace(q) + "”")
			}
		}
	}
	if len(out) > maxGiven {
		out = out[len(out)-maxGiven:]
	}
	return out
}

// errandKey names the next errand of a conversation. The caller holds l.mu.
func (l *Live) errandKey(scope string) string {
	l.seq++
	return scope + errandMark + strconv.Itoa(l.seq)
}

// inBackground counts the agents that work in the background and notes the
// folders one of them changes. The caller holds l.mu.
func (l *Live) inBackground() (running int, writing map[string]bool) {
	writing = map[string]bool{}
	for _, t := range l.talks {
		if t.of != "" {
			running++
			writing[t.dir] = writing[t.dir] || t.writes
		}
	}
	return running, writing
}

// startErrands starts the waiting errands that have a place now.
func (l *Live) startErrands() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.startQueued()
}

// startQueued starts the waiting errands that have a place now. The caller
// holds l.mu.
func (l *Live) startQueued() {
	running, writing := l.inBackground()
	var wait []errand
	for _, e := range l.queued {
		writes := e.j.access == runner.Write
		if running >= MaxErrands || writes && writing[e.j.dir] {
			wait = append(wait, e)
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		t := l.newTalk(e.key, "Starting", cancel)
		t.of, t.title, t.dir, t.writes = e.j.scope, e.title, e.j.dir, writes
		l.talks[e.key] = t
		running++
		writing[t.dir] = writing[t.dir] || writes
		go l.errand(ctx, t, e.j)
	}
	l.queued = wait
}

// unqueue takes the waiting errands that match out of the line and returns
// their names. The caller holds l.mu.
func (l *Live) unqueue(match func(errand) bool) []string {
	var gone []string
	kept := l.queued[:0:0]
	for _, e := range l.queued {
		if match(e) {
			gone = append(gone, e.key)
		} else {
			kept = append(kept, e)
		}
	}
	l.queued = kept
	return gone
}

// errand is one piece of work in the background from start to end.
func (l *Live) errand(ctx context.Context, t *talk, j job) {
	defer l.changed()
	l.changed()
	res, err := l.run(ctx, t, j, "", j.prompt)
	l.report(t, j.engine.Name, res, err)
	l.startErrands()
}

// report ends work in the background: what came of it is written into its
// conversation as a message of its own, and kept for the talking agent. The
// agent is listed as working until its report is written, and its place goes
// to the next waiting errand in the same step: no one looking in between sees
// the assistant idle while work still waits for it.
func (l *Live) report(t *talk, agent string, res runner.Result, err error) {
	t.cancel()
	l.mu.Lock()
	wanted := l.talks[t.key] == t
	key, of, title := t.key, t.of, t.title
	l.mu.Unlock()
	if !wanted { // a new chat was started meanwhile: nothing is added behind the owner's back
		return
	}
	defer func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.talks[key] == t {
			delete(l.talks, key)
		}
		l.startQueued()
	}()
	l.dropErrands(key)
	answer, _, _ := cutAt(res.Answer, backgroundHeading) // work in the background hands nothing on
	answer = strings.TrimSpace(answer)
	var news string
	switch {
	case err == nil && answer != "":
		l.event(of, "Finished in the background: "+title)
		_ = l.o.Store.AddTurn(of, store.Turn{Role: "assistant", Text: answer, Steps: res.Steps, Tokens: res.Tokens, Time: l.o.Now().UTC()})
		news = "finished. Its report:\n\n" + cut(answer, newsLength)
	case err == nil:
		l.event(of, "Finished in the background without a report: "+title)
		news = "finished without a report."
	case errors.Is(err, context.Canceled):
		l.event(of, "Stopped in the background: "+title)
		news = "was stopped before it finished."
	case errors.Is(err, runner.ErrSignIn):
		l.event(of, "Not done in the background: "+title+". "+agent+" is not signed in on this machine. Sign in once in a terminal there, then ask again.")
		news = "could not start: the agent is not signed in on this machine."
	default:
		l.event(of, "Not done in the background: "+title+". The assistant could not finish: "+err.Error()+".")
		news = "did not finish: " + err.Error() + "."
	}
	_ = l.o.Store.AddNews(of, "- The work in the background “"+title+"” "+news+"\n\n")
	if of == scopeApp {
		l.settingsFromSource(false)
		l.changed()
	}
}

// background lists the errands of a conversation that have not reported
// yet: the running ones, oldest first, then the ones that wait for a place.
func (l *Live) background(scope string) []model.Agent {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []model.Agent
	for key, t := range l.talks {
		if t.of == scope {
			out = append(out, model.Agent{ID: key, Text: t.text, Since: t.since, About: t.title})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since.Before(out[j].Since) })
	for _, e := range l.queued {
		if e.j.scope == scope {
			out = append(out, model.Agent{ID: e.key, Text: "Waits for a free agent", Since: e.since, About: e.title})
		}
	}
	return out
}

// --- the owner's messages while an answer is being written ---

// queue puts a message of the owner behind the answer that is being written
// in its conversation and returns that answer; nil when none is being
// written any more.
func (l *Live) queue(j job) *talk {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.talks[j.scope]
	if t != nil {
		l.waiting[j.scope] = append(l.waiting[j.scope], j)
	}
	return t
}

// together makes one request of the messages that waited: they are
// answered like one message written in several parts, with what the owner
// chose for the last of them.
func together(list []job) job {
	j := list[len(list)-1]
	if len(list) > 1 {
		var prompts, asked []string
		for _, w := range list {
			prompts, asked = append(prompts, w.prompt), append(asked, w.asked)
			if w.skill != "" && !strings.Contains(j.rules, w.skill) { // a skill asked for earlier still has its rules
				j.rules, j.workRules = j.rules+"\n"+w.skill, j.workRules+"\n"+w.skill
			}
		}
		j.prompt, j.asked = strings.Join(prompts, "\n\n"), strings.Join(asked, " ")
	}
	return j
}

// next ends one answer in a conversation and takes the messages the owner
// wrote meanwhile; the same place answers them. It reports whether there
// is anything more to answer.
func (l *Live) next(t *talk) (context.Context, *talk, job, bool) {
	t.cancel()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.talks[t.key] != t || t.of != "" { // a new chat was started, or this answer went on in the background and has reported
		return nil, nil, job{}, false
	}
	list := l.waiting[t.key]
	delete(l.waiting, t.key)
	if len(list) == 0 {
		delete(l.talks, t.key)
		return nil, nil, job{}, false
	}
	j := together(list)
	ctx, cancel := context.WithCancel(context.Background())
	nt := l.newTalk(t.key, "Reading your message", cancel)
	nt.asked = j.asked
	l.talks[t.key] = nt
	return ctx, nt, j, true
}

// moved says whether an answer went on in the background.
func (l *Live) moved(t *talk) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return t.of != ""
}

// impatient runs when a message of the owner has waited for Patience. If
// the answer before it is still being written, that answer goes on in the
// background and the conversation continues at once, from a summary: the
// agent's own conversation is still busy with the earlier answer.
func (l *Live) impatient(scope string, t *talk) {
	l.mu.Lock()
	list := l.waiting[scope]
	running, _ := l.inBackground()
	if l.talks[scope] != t || len(list) == 0 || running >= MaxErrands {
		l.mu.Unlock()
		return // answered meanwhile, or no place in the background: the message waits for the answer to end
	}
	key, title := l.errandKey(scope), firstLine(t.asked, titleLength)
	if title == "" {
		title = "The earlier answer"
	}
	delete(l.talks, scope)
	t.key, t.of, t.title = key, scope, title
	l.talks[key] = t
	delete(l.waiting, scope)
	j := together(list)
	ctx, cancel := context.WithCancel(context.Background())
	nt := l.newTalk(scope, "Reading your message", cancel)
	nt.asked = j.asked
	l.talks[scope] = nt
	l.mu.Unlock()

	l.noteErrand(key, scope, title)
	conv, _, _ := l.o.Store.Conversation(scope)
	conv.Name, conv.Session, conv.Answers, conv.Context, conv.Handover = scope, "", 0, 0, l.recap(scope)
	conv.State, conv.Updated = model.ConvWorking, l.o.Now().UTC()
	_ = l.o.Store.SaveConversation(conv)
	_ = l.o.Store.AddNews(scope, "- The answer to “"+title+"” was still being written when the owner wrote again. Another agent finishes it in the background; it arrives here as a message of its own. Do not start that work again.\n\n")
	l.event(scope, "This takes longer, so it goes on in the background: "+title)
	go l.answer(ctx, nt, j)
	l.changed()
}

// --- what is kept, so a restart can say what was lost ---

func (l *Live) errandNotes() map[string]errandNote {
	out := map[string]errandNote{}
	if text, ok, _ := l.o.Store.Meta(metaErrands); ok {
		_ = json.Unmarshal([]byte(text), &out)
	}
	return out
}

func (l *Live) saveErrandNotes(notes map[string]errandNote) {
	if text, err := json.Marshal(notes); err == nil {
		_ = l.o.Store.SetMeta(metaErrands, string(text))
	}
}

func (l *Live) noteErrand(key, of, title string) { l.keepErrand(key, errandNote{Of: of, Title: title}) }

func (l *Live) keepErrand(key string, n errandNote) {
	l.emu.Lock()
	defer l.emu.Unlock()
	notes := l.errandNotes()
	notes[key] = n
	l.saveErrandNotes(notes)
}

func (l *Live) dropErrands(keys ...string) {
	if len(keys) == 0 {
		return
	}
	l.emu.Lock()
	defer l.emu.Unlock()
	notes := l.errandNotes()
	for _, key := range keys {
		delete(notes, key)
	}
	l.saveErrandNotes(notes)
}

// lostErrands runs once at the start: work in the background that was
// under way when the app stopped (pressing Apply restarts it) will never
// report. Work that was handed over with a brief starts again, once; other
// work is said to be lost in its conversation.
func (l *Live) lostErrands() {
	l.emu.Lock()
	notes := l.errandNotes()
	if len(notes) == 0 {
		l.emu.Unlock()
		return
	}
	keys := make([]string, 0, len(notes))
	for key := range notes {
		keys = append(keys, key)
		if _, n, ok := strings.Cut(key, errandMark); ok {
			if i, err := strconv.Atoi(n); err == nil && i > l.seq {
				l.seq = i // new errands do not take the names of the old ones
			}
		}
	}
	sort.Strings(keys)
	kept := map[string]errandNote{}
	for _, key := range keys {
		n := notes[key]
		if j, ok := l.resumable(n.Of, n.Work); ok {
			l.mu.Lock()
			again := l.errandKey(n.Of)
			l.queued = append(l.queued, errand{key: again, title: n.Title, since: l.o.Now().UTC(), j: j})
			l.mu.Unlock()
			w := *n.Work
			w.Resumed = true
			kept[again] = errandNote{Of: n.Of, Title: n.Title, Work: &w}
			l.event(n.Of, "The app was restarted while the assistant worked in the background on “"+n.Title+"”. It starts again.")
			_ = l.o.Store.AddNews(n.Of, "- The work in the background “"+n.Title+"” was stopped by a restart of the app and started again. Its result arrives here; do not start it again.\n\n")
			continue
		}
		l.event(n.Of, "The app was restarted while the assistant worked in the background on “"+n.Title+"”. Ask for it again.")
		_ = l.o.Store.AddNews(n.Of, "- The work in the background “"+n.Title+"” was lost when the app was restarted. It has no result.\n\n")
	}
	l.saveErrandNotes(kept)
	l.emu.Unlock()
	l.startErrands()
}
