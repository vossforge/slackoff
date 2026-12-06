// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/runner"
)

// This file reads the owner's other services (the tracker, the team chat,
// the alert channel) through the connectors the owner set up inside the
// chosen agent. The app holds no sign-in for them: it asks the agent which
// connectors it has, starts it read-only with only the fitting one allowed,
// and asks for one JSON object in a fixed shape. That answer is checked
// field by field; links are built here from the ids it holds, never taken
// from what the model wrote. Only short summaries and ids are kept, never
// the texts of messages.
//
// What was read is kept in the database, so a restart shows the last read
// at once. Each kind of read says itself when it is due; a read that fails
// keeps what was read before and says why.

// The names the feeds are kept under.
const (
	feedTracker = "tracker"
	feedChat    = "chat"
	feedAlerts  = "alerts"
)

// ConnectorsEvery is how long the list of an agent's connectors is reused.
const ConnectorsEvery = time.Hour

// A read that failed for a passing reason (a timeout, an answer in the
// wrong shape) is tried again by itself, after RetryFirst and then twice as
// long each time; the owner is told only after warnAfter failures in a row,
// or at once when it waits for them.
const (
	RetryFirst = 5 * time.Minute
	warnAfter  = 3
)

// retryDue says whether a failed read is tried again by itself now; never
// one that waits for the owner. most bounds the wait.
func retryDue(s fed, now time.Time, most time.Duration) bool {
	if !s.Failed || s.Act {
		return false
	}
	wait := RetryFirst
	for i := 1; i < s.Fails && wait < most; i++ {
		wait *= 2
	}
	return olderThan(s.Tried, now, min(wait, most))
}

// warns says whether a failed read is shown to the owner.
func (s fed) warns() bool { return s.Failed && (s.Act || s.Tell || s.Fails >= warnAfter) }

// feed is one kind of read through a connector.
type feed struct {
	id      string   // tracker, chat, alerts; also the name it is kept under
	what    string   // in words, for the owner: "team chat"
	words   []string // a connector whose name holds one of these fits
	timeout time.Duration
	plug    connector // how its connector is added, for the owner
	// connector is the connector the owner named; about, the owner's words
	// on what is read, where no words of the app's fit ("other").
	connector, about string
	// command is the one command the read may run instead of a connector,
	// where the agent can be held to it and the program is found.
	command string
}

// fed is what is kept about one feed.
type fed struct {
	At      *time.Time `json:"at,omitempty"`    // the last good read
	Tried   *time.Time `json:"tried,omitempty"` // the last try, good or not
	Failed  bool       `json:"failed,omitempty"`
	Problem string     `json:"problem,omitempty"`
	// Fails counts the failed tries in a row; Act says the last one waits
	// for the owner (a sign-in, an agent to choose), so trying again by
	// itself would not help.
	Fails int  `json:"fails,omitempty"`
	Act   bool `json:"act,omitempty"`
	// Tell says the failure is shown at once: the owner asked for the read,
	// or nothing was ever read to show instead.
	Tell    bool `json:"tell,omitempty"`
	Missing bool `json:"missing,omitempty"` // the agent has no fitting connector
	// Said is set when the agent had a fitting connector but answered that
	// it is not connected: a new list of connectors does not change that.
	Said bool `json:"said,omitempty"`
	// Waits names the fitting connector the agent has but cannot use yet,
	// and WaitState says why (agents.PlugSignIn and the like).
	Waits     string `json:"waits,omitempty"`
	WaitState string `json:"waitState,omitempty"`
	// Signed is how the agent was signed in at the last try, when it says.
	Signed string          `json:"signed,omitempty"`
	Engine string          `json:"engine,omitempty"` // the agent the last try went through
	Data   json.RawMessage `json:"data,omitempty"`   // what the last good read kept, in the feed's own shape
}

func metaFeed(id string) string { return "feed." + id }

func (l *Live) fed(id string) fed {
	var s fed
	if text, ok, _ := l.o.Store.Meta(metaFeed(id)); ok {
		_ = json.Unmarshal([]byte(text), &s)
	}
	return s
}

func (l *Live) saveFed(id string, s fed) {
	if data, err := json.Marshal(s); err == nil {
		_ = l.o.Store.SetMeta(metaFeed(id), string(data))
	}
}

// forgetFeed drops what was read, for example when the owner names another
// place to read from.
func (l *Live) forgetFeed(id string) { _ = l.o.Store.DeleteMeta(metaFeed(id)) }

// readFeeds reads every feed the owner set up again, now, because the owner
// asked: also one whose last read failed, and with a fresh list of the
// agent's connectors; but not one read well a moment ago (FreshFor). They
// run side by side.
func (l *Live) readFeeds() {
	_, _, err := l.pick("")
	kind, _ := trackerKindOf(l.settings().Tracker)
	if l.stale(feedTracker) && (err == nil || direct(kind.id)) { // YouTrack is read without an agent
		l.readTracker(true)
	}
	if err != nil {
		return
	}
	if l.stale(feedChat) {
		l.readChat(true)
	}
	l.readAlerts(true)
}

// feedsAnew forgets how the last reads went, but not what they read, when
// another agent is chosen: it may have other connectors.
func (l *Live) feedsAnew() {
	ids := []string{feedTracker, feedProjects, feedChat}
	for _, src := range l.settings().AlertSources {
		ids = append(ids, sourceFeed(src).id)
	}
	for _, id := range ids {
		if s := l.fed(id); s.Tried != nil {
			s.Tried, s.Failed, s.Problem, s.Fails, s.Act, s.Missing, s.Said, s.Waits, s.WaitState, s.Signed = nil, false, "", 0, false, false, false, "", "", ""
			l.saveFed(id, s)
		}
	}
}

// readAgain starts read once the read of this feed that runs now ends: a
// read asked for with something new, as a project just picked, is not lost
// to one that began before it. False when none runs: read is to start now.
func (l *Live) readAgain(id string, read func()) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.feeds[id] {
		return false
	}
	l.again[id] = read
	return true
}

// fedDone ends a read of a feed, and starts the one asked for meanwhile.
func (l *Live) fedDone(id string) {
	l.mu.Lock()
	delete(l.feeds, id)
	delete(l.fedSince, id)
	next := l.again[id]
	delete(l.again, id)
	l.mu.Unlock()
	if next != nil {
		go next()
	}
}

// feeding says whether a read of this feed runs right now.
func (l *Live) feeding(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.feeds[id]
}

// idle gives how the last read of a feed went, when none runs now. It
// looks whether one runs first and only then at the outcome: a read saves
// its outcome before it stops running, so one that ends in between is seen
// with its outcome, never as a feed that was not tried and is read again.
func (l *Live) idle(id string) (fed, bool) {
	if l.feeding(id) {
		return fed{}, false
	}
	return l.fed(id), true
}

// plugKey is a connector's name as it is compared: without case, without
// the "claude.ai " that Claude Code puts before a claude.ai connector, and
// without spaces, underscores and dashes. "claude.ai Linear",
// "claude_ai_Linear" and "linear" are one connector.
func plugKey(name string) string {
	low := strings.ToLower(strings.TrimSpace(name))
	for _, p := range []string{"claude.ai ", "claude.ai_", "claude_ai_", "claude.ai"} {
		if rest, ok := strings.CutPrefix(low, p); ok {
			low = rest
			break
		}
	}
	return strings.NewReplacer(" ", "", "_", "", "-", "").Replace(low)
}

// fitting keeps the connectors whose names hold one of the words.
func fitting(names, words []string) []string {
	var out []string
	for _, n := range names {
		key := plugKey(n)
		for _, w := range words {
			if w := plugKey(w); w != "" && strings.Contains(key, w) {
				out = append(out, n)
				break
			}
		}
	}
	return out
}

// errNotConnected is a read whose agent says the connector is not there.
var errNotConnected = errors.New("not connected")

// feedRead is one read: the request for the agent, and what keeps its
// answer. keep gets the JSON object the agent answered and what the last
// good read kept; it returns what to keep now.
type feedRead struct {
	prompt func(connectors []string) string
	keep   func(answer []byte, before json.RawMessage) (json.RawMessage, error)
}

// readFeed starts one read in the background, unless one runs already. It
// returns at once; the pages are told when the read is done.
func (l *Live) readFeed(k feed, r feedRead, fresh bool) {
	l.mu.Lock()
	if l.feeds[k.id] {
		l.mu.Unlock()
		return
	}
	l.feeds[k.id] = true
	l.fedSince[k.id] = l.o.Now().UTC()
	l.mu.Unlock()
	go func() {
		defer l.changed()
		defer l.fedDone(k.id)
		l.feedOnce(k, r, fresh)
	}()
	// Not here and now: readFeed is called while the facts are read, and
	// whoever is told of the change may read the facts again.
	go l.changed()
}

// feedOnce reads one feed and keeps the outcome.
func (l *Live) feedOnce(k feed, r feedRead, fresh bool) {
	s := l.fed(k.id)
	now := l.o.Now().UTC()
	s.Tried = &now
	fails := s.Fails
	if s.Failed && fails == 0 {
		fails = 1 // kept by an older version
	}
	// A failure that passes by itself is told at once only when nothing was
	// ever read to show instead: with a last good read, the owner keeps
	// seeing it, also after pressing refresh, until warnAfter failures in a
	// row say that something is wrong for longer.
	fail := func(problem string) {
		s.Failed, s.Problem, s.Fails, s.Act, s.Tell = true, problem+triedAgain, fails+1, false, s.At == nil
		l.saveFed(k.id, s)
	}
	failOwner := func(problem string) { // trying again by itself would not help
		s.Failed, s.Problem, s.Fails, s.Act, s.Tell = true, problem, fails+1, true, true
		l.saveFed(k.id, s)
	}
	engine, _, err := l.pick("")
	if err != nil {
		failOwner("Choose Claude Code or Codex first.")
		return
	}
	s.Engine = engine.ID
	program, ok := engine.Program(l.o.Look)
	if !ok {
		failOwner(engine.Name + " was not found on this machine.")
		return
	}
	p := l.connectors(context.Background(), engine, program, fresh)
	if p.err != nil {
		fail(engine.Name + " could not list its connectors: " + p.err.Error() + ".")
		return
	}
	s.Signed, s.Waits, s.WaitState = p.signed, "", ""
	names := make([]string, 0, len(p.list))
	for _, c := range p.list {
		names = append(names, c.Name)
	}
	var use, commands []string
	for _, n := range k.fits(names) { // only the ones that answer: one waiting for a sign-in would only fail
		if c := p.find(n); c.Usable() {
			use = append(use, n)
		} else if s.Waits == "" {
			s.Waits, s.WaitState = c.Name, c.State
		}
	}
	if len(use) > 0 {
		s.Waits, s.WaitState = "", ""
	}
	if len(use) == 0 && k.command != "" && engine.ID == "claude-code" {
		if _, ok := l.o.Look(strings.Fields(k.command)[0]); ok {
			commands = []string{k.command}
		}
	}
	if len(use) == 0 && len(commands) == 0 {
		l.mu.Lock()
		newer := l.plugs[engine.ID].at.After(p.at)
		l.mu.Unlock()
		if newer { // the list changed while this read ran: it is read again with the new one
			s.Tried = nil
			l.saveFed(k.id, s)
			return
		}
		s.Missing, s.Said, s.Failed, s.Problem, s.Fails, s.Act = true, false, false, "", 0, false
		l.saveFed(k.id, s)
		return
	}
	rules, err := playbook.Rules(playbook.Connector, "")
	if err != nil {
		fail("The assistant's rules could not be read.")
		return
	}
	choice, _ := l.choose(engine.ID, playbook.Bulk, playbook.Signs{}, playbook.Choice{})
	res, err := l.o.Run(context.Background(), runner.Request{Engine: engine.ID, Program: program, Dir: l.o.WorkDir, Prompt: r.prompt(use),
		Rules: rules, Model: choice.Model, Effort: choice.Effort, Access: runner.ReadOnly, Connectors: use, Tools: toolsOf(l.readTools(engine.ID), use), Commands: commands, Timeout: k.timeout, Env: l.agentEnv(engine.ID)}, func(string) {})
	l.ran(engine.ID, res, err)
	switch {
	case errors.Is(err, runner.ErrSignIn):
		failOwner(engine.Name + " is not signed in on this machine. Sign in once in a terminal there, then check again.")
		return
	case errors.Is(err, runner.ErrTimeout):
		fail(the(k.what) + " took longer than " + minutes(k.timeout) + " to read and was stopped.")
		return
	case err != nil:
		fail(the(k.what) + " could not be read: " + err.Error() + ".")
		return
	}
	answer, err := jsonObject(res.Answer)
	if err != nil {
		fail(the(k.what) + " could not be read: " + engine.Name + " did not answer in the agreed shape.")
		return
	}
	if why := saidError(answer); why != "" { // the agent answered with what went wrong instead
		fail(the(k.what) + " could not be read. " + engine.Name + " said: " + why)
		return
	}
	var said struct {
		Connected *bool `json:"connected"`
	}
	_ = json.Unmarshal(answer, &said)
	if said.Connected != nil && !*said.Connected {
		if why, owner := notReached(engine.Name, the(k.what), use, res); why != "" { // the connector is there: say what kept the agent from it
			if owner {
				failOwner(why)
			} else {
				fail(why)
			}
			return
		}
		s.Missing, s.Said, s.Failed, s.Problem, s.Fails, s.Act = true, true, false, "", 0, false
		l.saveFed(k.id, s)
		return
	}
	data, err := r.keep(answer, s.Data)
	if err != nil {
		fail(the(k.what) + " could not be read: " + err.Error() + ".")
		return
	}
	s.At, s.Data, s.Failed, s.Problem, s.Fails, s.Act, s.Missing, s.Said, s.Waits, s.WaitState = &now, data, false, "", 0, false, false, false, "", ""
	l.saveFed(k.id, s)
}

// notReached says why an agent answered that a connector it listed as
// connected is not, when its run shows why: the connector had not started
// in that run, or the app kept the agent from its tools. Nothing when the
// run does not say, as with Codex. owner says whether it waits for the
// owner, rather than passing by itself.
func notReached(agent, what string, use []string, res runner.Result) (why string, owner bool) {
	var problems []string
	for _, name := range use {
		prefix, label := agents.ToolPrefix(name), strings.TrimPrefix(name, "claude.ai ")
		var blocked []string
		for _, t := range res.Blocked {
			if runner.ToolServer(t) == prefix {
				blocked = append(blocked, runner.ToolLabel(t))
			}
		}
		i := slices.IndexFunc(res.Servers, func(sv runner.Server) bool { return agents.ToolPrefix(sv.Name) == prefix })
		switch {
		case len(blocked) > 0:
			owner = true
			problems = append(problems, what+" could not be read: the app lets the agent only read there, and kept it from "+strings.Join(blocked, ", ")+", as their names do not say they only read.")
		case !res.Listed: // the run does not say
		case i < 0:
			problems = append(problems, label+" is in the list of connectors, but it was not among the connectors "+agent+" had started when the read began.")
		case res.Servers[i].Status == "pending":
			problems = append(problems, label+" was still starting in "+agent+" when it was asked, so it had none of its tools yet.")
		case res.Servers[i].Status == "needs-auth":
			owner = true
			problems = append(problems, label+" asked "+agent+" for a sign-in when it was asked. Connect it again at claude.ai, or type /mcp in Claude Code.")
		case res.Servers[i].Status == "disabled":
			owner = true
			problems = append(problems, label+" is switched off in "+agent+" for the folder it reads in. Switch it on with /mcp in Claude Code there.")
		case res.Servers[i].Status != "connected":
			problems = append(problems, label+" did not start in "+agent+" when it was asked ("+res.Servers[i].Status+").")
		default:
			problems = append(problems, label+" was connected, but "+agent+" answered that it could not reach it.")
		}
	}
	return strings.Join(problems, " "), owner
}

// fits gives the connectors among names that fit this feed.
func (k feed) fits(names []string) []string {
	switch {
	case k.connector != "":
		return named(names, k.connector, "")
	case len(k.words) > 0:
		return fitting(names, k.words)
	}
	return named(names, "", k.about)
}

// missingAgain reads again, at once, each feed that was not read for want of
// a connector, now that the agent's connectors were listed anew and hold a
// fitting one that answers: the owner never sees "isn't connected" beside a
// list that shows it connected. With all, because the owner asked to check
// again, it reads every such feed again, fitting or not, and every one whose
// last read failed.
func (l *Live) missingAgain(p plugged, all bool) {
	if p.err != nil {
		return
	}
	names := make([]string, 0, len(p.list))
	for _, c := range p.list {
		names = append(names, c.Name)
	}
	usable := func(k feed) bool {
		for _, n := range k.fits(names) {
			if p.find(n).Usable() {
				return true
			}
		}
		return false
	}
	set, now := l.settings(), l.o.Now().UTC()
	type missed struct {
		k    feed
		read func()
	}
	var feeds []missed
	if k, ok := trackerFeed(set); ok {
		feeds = append(feeds, missed{k, func() { l.readTracker(false) }})
	}
	feeds = append(feeds, missed{chatFeed, func() { l.readChat(false) }})
	for _, src := range set.AlertSources {
		k := sourceFeed(src)
		feeds = append(feeds, missed{k, func() { l.readFeed(k, feedRead{prompt: alertsPrompt(src), keep: keepAlerted(src, now)}, false) }})
	}
	for _, m := range feeds {
		s, ok := l.idle(m.k.id)
		if !ok || !s.Missing && !(all && s.Failed) || !all && (s.Said || !usable(m.k)) {
			continue
		}
		s.Tried, s.Missing, s.Said, s.Waits, s.WaitState, s.Signed = nil, false, false, "", "", ""
		l.saveFed(m.k.id, s)
		m.read()
	}
}

// jsonObject takes the JSON object out of an answer, also when the agent
// put it in a code fence or wrote prose around it, braces and all. Of the
// objects found, the largest is the answer: a word in braces in the prose
// is not valid JSON, and an example the agent quoted is smaller.
func jsonObject(answer string) ([]byte, error) {
	var best []byte
	for i := 0; i < len(answer); i++ {
		if answer[i] != '{' {
			continue
		}
		var raw json.RawMessage
		d := json.NewDecoder(strings.NewReader(answer[i:]))
		if d.Decode(&raw) != nil {
			continue
		}
		if len(raw) > len(best) {
			best = raw
		}
		i += int(d.InputOffset()) - 1 // the next object starts after this one
	}
	if best == nil {
		if strings.Contains(answer, "{") {
			return nil, errors.New("not valid JSON")
		}
		return nil, errors.New("no JSON object")
	}
	return best, nil
}

// again closes the reason of a failure that passes by itself: the owner
// has nothing to do.
const triedAgain = " It is tried again by itself."

// saidError gives what an agent wrote when it answered with an error
// instead of the agreed shape, {"error": "..."} or {"error": {"message":
// "..."}}, in one short line; nothing for an answer in the agreed shape.
func saidError(answer []byte) string {
	var got map[string]json.RawMessage
	if json.Unmarshal(answer, &got) != nil {
		return ""
	}
	raw, ok := got["error"]
	if !ok || got["items"] != nil || got["connected"] != nil {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		var obj struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &obj) != nil || obj.Message == "" {
			return "an error without words."
		}
		text = obj.Message
	}
	text = oneLine(text, 160)
	if text == "" {
		return "an error without words."
	}
	if !strings.HasSuffix(text, ".") && !strings.HasSuffix(text, "…") {
		text += "."
	}
	return text
}

// minutes says a duration in whole minutes: "7 minutes".
func minutes(d time.Duration) string {
	n := int(d.Round(time.Minute) / time.Minute)
	if n == 1 {
		return "a minute"
	}
	return strconv.Itoa(n) + " minutes"
}

// the puts "the" before a common noun: the team chat, but Sentry.
func the(what string) string {
	if what != "" && what[0] >= 'A' && what[0] <= 'Z' {
		return what
	}
	return "The " + what
}

// feedNote says to the owner in one short line why a feed is not read,
// with the one link that helps; nothing when the last read went well. How
// to add a connector by hand is not here: it is in the steps folded below
// the note.
func feedNote(s fed, k feed, agent string) model.Note {
	if agent == "" {
		agent = "Your agent"
	}
	switch {
	case s.Missing && s.Waits != "":
		return waitNote(agent, s.Waits, s.WaitState)
	case s.Missing && s.Engine == "claude-code" && s.Signed == agents.SignedNone:
		return model.Note{Text: "Claude Code: not signed in", Detail: "Claude Code isn't signed in, so it has no connectors yet.", Link: signInPage, Label: "Sign in"}
	case s.Missing && s.Engine == "claude-code" && s.Signed == agents.SignedOther:
		return model.Note{Text: "Claude Code: signed in with an API key", Detail: "Claude Code is signed in with an API key, not your Claude account, so your claude.ai connectors don't come along.", Link: signInPage, Label: "Sign in"}
	case s.Missing && k.connector != "":
		return model.Note{Text: k.connector + ": no such connector", Detail: agent + " has no connector named " + k.connector + ".", Broken: true}
	case s.Missing && k.command != "" && s.Engine == "codex":
		n := missingNote("Codex", "codex", k.what, k.plug)
		n.Detail += " Codex can't use gcloud here, so it needs a connector."
		return n
	case s.Missing:
		return missingNote(agent, s.Engine, k.what, k.plug)
	case s.warns():
		return model.Note{Text: upper(k.what) + ": not read", Detail: s.Problem, Broken: true}
	}
	return model.Note{}
}

// stateOf is the state in a note, without the name before it: "not
// connected" of "Team chat: not connected". A source of errors is named
// by the owner's own name for it, not by its connector.
func stateOf(text string) string {
	if i := strings.LastIndex(text, ": "); i >= 0 {
		return text[i+2:]
	}
	return text
}

// upper starts a name with a capital: "Team chat".
func upper(what string) string {
	if what == "" {
		return what
	}
	return strings.ToUpper(what[:1]) + what[1:]
}

// signInPage is the page where the owner signs the agent in: its
// connectors are shown there, with the sign-in when it is missing.
const signInPage = connectorsPage

// olderThan says whether a time is missing or further back than d.
func olderThan(t *time.Time, now time.Time, d time.Duration) bool {
	return t == nil || now.Sub(*t) >= d
}
