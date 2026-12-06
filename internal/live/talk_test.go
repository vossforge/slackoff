// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
)

// fakeAgent answers as told and remembers what it was asked.
type fakeAgent struct {
	mu      sync.Mutex
	asked   []runner.Request
	answers []func(ctx context.Context, req runner.Request, step func(string)) (runner.Result, error)
}

func (a *fakeAgent) run(ctx context.Context, req runner.Request, step func(string)) (runner.Result, error) {
	a.mu.Lock()
	a.asked = append(a.asked, req)
	var next func(context.Context, runner.Request, func(string)) (runner.Result, error)
	if len(a.answers) > 0 {
		next, a.answers = a.answers[0], a.answers[1:]
	}
	a.mu.Unlock()
	if next == nil {
		return runner.Result{Answer: "Done.", Session: "s-1", Tokens: 100, Context: 1000}, nil
	}
	return next(ctx, req, step)
}

func (a *fakeAgent) requests() []runner.Request {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]runner.Request{}, a.asked...)
}

func says(res runner.Result, err error) func(context.Context, runner.Request, func(string)) (runner.Result, error) {
	return func(context.Context, runner.Request, func(string)) (runner.Result, error) { return res, err }
}

// talking is a source with a chosen agent that is installed, and a fake
// program behind it.
func talking(t *testing.T) (*fixture, *fakeAgent) {
	t.Helper()
	f := newLive(t)
	agent := &fakeAgent{}
	f.o.Run = agent.run
	f.o.Look = func(command string) (string, bool) { return "/programs/" + command, true }
	f.o.WorkDir = t.TempDir()
	f.found[1].Installed = true
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	f.plugsSettled(t)
	return f, agent
}

// plugsSettled waits for the look at the agent's connectors that choosing
// it started, and forgets what it saw: a test may give the agent others.
func (f *fixture) plugsSettled(t *testing.T) {
	t.Helper()
	until(t, "the look at the connectors ends", func() bool { return !f.feeding(plugFeed) && !f.feeding(signFeed) })
	f.mu.Lock()
	f.plugs = map[string]plugged{}
	f.signs = map[string]signLook{}
	f.mu.Unlock()
}

// settled waits until the agent is done in a conversation.
func settled(t *testing.T, f *fixture, scope string) model.Conversation {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if len(f.Facts().Assistant.Agents) > 0 {
			continue
		}
		if c, _ := f.Conversation(scope); c.State != model.ConvWorking { // read last: the state an agent left, not one it passed through
			return c
		}
	}
	t.Fatal("the assistant never finished")
	return model.Conversation{}
}

func ask(t *testing.T, f *fixture, a action.Action) model.Conversation {
	t.Helper()
	a.Type = "ask"
	if a.Scope == "" {
		a.Scope = "general"
	}
	if err := f.do(t, a); err != nil {
		t.Fatal(err)
	}
	return settled(t, f, a.Scope)
}

func TestAQuestionIsAnsweredByTheChosenAgent(t *testing.T) {
	f, agent := talking(t)
	f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{AnswerStyle: ptr("Answer in short sentences.")}})
	agent.answers = append(agent.answers, says(runner.Result{Answer: "Soup. Shall I order it?", Session: "s-1", Steps: []string{"Read menu.txt"}, Tokens: 250, Context: 900}, nil))

	c := ask(t, f, action.Action{Text: "What is for lunch?", Page: "Home"})
	if c.State != model.ConvWaiting || len(c.Turns) != 2 {
		t.Fatalf("the conversation is %+v", c)
	}
	if mine, its := c.Turns[0], c.Turns[1]; mine.Role != "owner" || mine.Text != "What is for lunch?" || its.Role != "assistant" || its.Tokens != 250 || len(its.Steps) != 1 {
		t.Errorf("the turns are %+v", c.Turns)
	}
	req := agent.requests()[0]
	if req.Engine != "claude-code" || req.Program != "/programs/claude" || req.Dir != f.o.WorkDir || req.Access != runner.ReadOnly || req.Session != "" {
		t.Errorf("the agent was asked with %+v", req)
	}
	if !strings.HasPrefix(req.Prompt, "What is for lunch?") || !strings.Contains(req.Prompt, "“Home”") {
		t.Errorf("the request was %q", req.Prompt)
	}
	if !strings.Contains(req.Rules, "Never push") || !strings.Contains(req.Rules, "You are the one the owner talks to") || !strings.HasSuffix(req.Rules, "Answer in short sentences.\n") {
		t.Error("the rules or the owner's style did not go along")
	}
	if got := f.Facts(); got.Usage.Today != 250 || capability(got, "assistant").State != model.CapReady {
		t.Errorf("after the answer: %d tokens today, %+v", got.Usage.Today, capability(got, "assistant"))
	}

	// the next message continues the agent's own conversation
	c = ask(t, f, action.Action{Text: "Yes."})
	if req := agent.requests()[1]; req.Session != "s-1" || c.State != model.ConvDone || len(c.Turns) != 4 {
		t.Errorf("the second request: session %q, conversation %+v", req.Session, c)
	}
}

func ptr[T any](v T) *T { return &v }

func TestTheOwnersChoiceForOneRequest(t *testing.T) {
	f, agent := talking(t)
	ask(t, f, action.Action{Text: "One.", Model: "opus", Effort: "high"})
	ask(t, f, action.Action{Text: "Two.", Model: "codex", Effort: "max"})
	ask(t, f, action.Action{Text: "Three.", Model: "auto", Effort: "auto"})
	got := agent.requests()
	if got[0].Engine != "claude-code" || got[0].Model != "opus" || got[0].Effort != "high" {
		t.Errorf("a named model: %+v", got[0])
	}
	// Codex is the other agent: it never saw the chat, so it starts anew from a summary
	if got[1].Engine != "codex" || got[1].Program != "/programs/codex" || got[1].Model != "" || got[1].Effort != "xhigh" || got[1].Session != "" {
		t.Errorf("Codex: %+v", got[1])
	}
	if !strings.Contains(got[1].Prompt, "Owner: One.") || !strings.Contains(got[1].Prompt, "Assistant: Done.") || !strings.HasSuffix(got[1].Prompt, "Two.") {
		t.Errorf("Codex was not told what was said: %q", got[1].Prompt)
	}
	if got[2].Engine != "claude-code" || got[2].Model != "" || got[2].Effort != "" || got[2].Session != "" {
		t.Errorf("no choice: %+v", got[2])
	}
	c, _ := f.Conversation("general")
	events := 0
	for _, turn := range c.Turns {
		if turn.Role == "event" && strings.Contains(turn.Text, "answers from here on") {
			events++
		}
	}
	if events != 2 {
		t.Errorf("%d notices about another agent taking over, want 2", events)
	}
}

func TestWhatCannotBeAskedIsRefusedInPlainWords(t *testing.T) {
	f, agent := talking(t)
	for name, c := range map[string]struct {
		a    action.Action
		want string
	}{
		"a project":          {action.Action{Scope: "project:p1", Text: "x"}, "not among the repositories"},
		"the app, no folder": {action.Action{Scope: "app", Text: "x"}, "-source"},
	} {
		c.a.Type = "ask"
		if err := f.do(t, c.a); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	f.found[1].Installed = false
	f.do(t, action.Action{Type: "integration.check"})
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "x", Model: "codex"}); err == nil || !strings.Contains(err.Error(), "Codex was not found") {
		t.Errorf("a missing agent: %v", err)
	}
	f.store.DeleteMeta(metaEngine)
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "x"}); err == nil || !strings.Contains(err.Error(), "choose Claude Code or Codex") {
		t.Errorf("no agent chosen: %v", err)
	}
	if len(agent.requests()) != 0 {
		t.Error("a refused question reached an agent")
	}
	if c, _ := f.Conversation("general"); len(c.Turns) != 0 || c.State != model.ConvIdle {
		t.Errorf("a refused question was kept: %+v", c)
	}
}

func TestChangingTheAppWorksInItsOwnFolder(t *testing.T) {
	f, agent := talking(t)
	f.o.SourceDir = t.TempDir()
	agent.answers = append(agent.answers, says(runner.Result{Answer: "I started it.\n\n## In the background\nRounder buttons\nGive every button a radius of 8px in app.css and run the tests.", Session: "s-1"}, nil),
		says(runner.Result{Answer: "The buttons are rounder; the tests pass.", Session: "w-1"}, nil))
	c := ask(t, f, action.Action{Scope: "app", Text: "Make the buttons rounder.", Page: "System"})
	req := agent.requests()[0]
	// the one who talks reads the code and changes nothing
	if req.Dir != f.o.SourceDir || req.Access != runner.ReadOnly || !strings.Contains(req.Rules, "Work only in the app's own repository") {
		t.Errorf("the request was %+v", req)
	}
	if req.Prompt != "Make the buttons rounder." {
		t.Errorf("something was added to the request: %q", req.Prompt)
	}
	// the change itself is made in the background, with the right to write
	if made := agent.requests()[1]; made.Dir != f.o.SourceDir || made.Access != runner.Write || made.Session != "" || !strings.HasPrefix(made.Prompt, "Rounder buttons\n") ||
		!strings.Contains(made.Rules, "You work in the background") || strings.Contains(made.Rules, "the one the owner talks to") || made.Model != "fable" || made.Effort != "high" {
		t.Errorf("the change was asked for with %+v", made)
	}
	if len(c.Turns) != 4 || c.Turns[1].Text != "I started it." || c.Turns[2].Text != "Finished in the background: Rounder buttons" || c.Turns[3].Text != "The buttons are rounder; the tests pass." {
		t.Errorf("the chat: %+v", c.Turns)
	}
	// building runs on the model for building, unless the owner names another for this message
	if want := playbook.For("claude-code", playbook.Build); req.Model != want.Model || req.Effort != want.Effort {
		t.Errorf("the change ran on %q at %q, want %+v", req.Model, req.Effort, want)
	}
	ask(t, f, action.Action{Scope: "app", Text: "And the corners.", Model: "opus", Effort: "max"})
	if req := agent.requests()[2]; req.Model != "opus" || req.Effort != "max" {
		t.Errorf("the owner's choice lost: %q at %q", req.Model, req.Effort)
	}
	if uses := f.Facts().Setup.Models; len(uses) == 0 || uses[0].Model == "" {
		t.Errorf("which model does what is not said: %+v", uses)
	}
	if got := capability(f.Facts(), "app"); got.State != model.CapReady {
		t.Errorf("the ability is %+v", got)
	}
}

func TestWhileTheAgentWorks(t *testing.T) {
	f, agent := talking(t)
	started, release := make(chan struct{}), make(chan struct{})
	agent.answers = append(agent.answers, func(ctx context.Context, _ runner.Request, step func(string)) (runner.Result, error) {
		step("Read menu.txt")
		close(started)
		select {
		case <-release:
			return runner.Result{Answer: "Soup.", Session: "s-1"}, nil
		case <-ctx.Done():
			return runner.Result{Session: "s-1"}, context.Canceled
		}
	})
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "What is for lunch?"}); err != nil {
		t.Fatal(err)
	}
	<-started
	got := f.Facts().Assistant.Agents
	if len(got) != 1 || got[0].ID != "general" || got[0].Text != "Read menu.txt" {
		t.Errorf("working now: %+v", got)
	}
	if c, _ := f.Conversation("general"); c.State != model.ConvWorking || len(c.Turns) != 1 {
		t.Errorf("while it works: %+v", c)
	}
	// a second message is never refused: it is shown and waits behind the answer
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "And for dinner?"}); err != nil {
		t.Fatalf("a second message while it works: %v", err)
	}
	if c, _ := f.Conversation("general"); c.State != model.ConvWorking || len(c.Turns) != 2 || c.Turns[1].Text != "And for dinner?" || len(agent.requests()) != 1 {
		t.Errorf("with a message waiting: %+v", c)
	}

	// stopping leaves the owner's messages, says so, and the message that
	// waited is answered next, in the agent's same conversation
	if err := f.do(t, action.Action{Type: "assistant.stop", ID: "general"}); err != nil {
		t.Fatal(err)
	}
	c := settled(t, f, "general")
	if c.State != model.ConvDone || len(c.Turns) != 4 || c.Turns[2].Role != "event" || c.Turns[2].Text != "Stopped." || c.Turns[3].Role != "assistant" {
		t.Errorf("after stopping: %+v", c)
	}
	close(release)
	if req := agent.requests()[1]; req.Session != "s-1" || req.Prompt != "And for dinner?" {
		t.Errorf("after a stop the conversation was not continued: %+v", req)
	}
}

func TestTroubleIsSaidInTheChat(t *testing.T) {
	f, agent := talking(t)
	agent.answers = append(agent.answers,
		says(runner.Result{}, runner.ErrSignIn),
		says(runner.Result{Steps: []string{"Ran the tests"}}, errors.New("claude stopped with code 1: out of patience")))

	c := ask(t, f, action.Action{Text: "Hello?"})
	if last := c.Turns[len(c.Turns)-1]; c.State != model.ConvError || last.Role != "event" || !strings.Contains(last.Text, "Claude Code is not signed in") {
		t.Errorf("not signed in: %+v", c)
	}
	c = ask(t, f, action.Action{Text: "Hello again?"})
	if last := c.Turns[len(c.Turns)-1]; c.State != model.ConvError || !strings.Contains(last.Text, "could not answer: claude stopped with code 1") {
		t.Errorf("a failure: %+v", c)
	}
}

func TestALongConversationContinuesFromANote(t *testing.T) {
	f, agent := talking(t)
	ask(t, f, action.Action{Text: "Remember: the answer is 42."})
	// the agent's conversation has grown past the limit
	c, _, _ := f.store.Conversation("general")
	c.Context = LongContext
	f.store.SaveConversation(c)

	agent.answers = append(agent.answers,
		says(runner.Result{Answer: "The owner's number is 42.", Session: "s-1", Tokens: 40}, nil),
		says(runner.Result{Answer: "42.", Session: "s-2", Tokens: 60, Context: 500}, nil))
	got := ask(t, f, action.Action{Text: "What was the number?"})

	reqs := agent.requests()
	if len(reqs) != 3 {
		t.Fatalf("%d requests, want the first answer, the note and the new answer", len(reqs))
	}
	if note := reqs[1]; note.Session != "s-1" || note.Model != "" || note.Effort != "low" || note.Access != runner.ReadOnly || !strings.Contains(note.Rules, "At most 300 words") || !strings.Contains(note.Prompt, "hand-over note") {
		t.Errorf("the note was asked with %+v", note)
	}
	if next := reqs[2]; next.Session != "" || !strings.Contains(next.Prompt, "The owner's number is 42.") || !strings.HasSuffix(next.Prompt, "What was the number?") {
		t.Errorf("the new conversation started with %+v", next)
	}
	kept, _, _ := f.store.Conversation("general")
	if kept.Session != "s-2" || kept.Context != 500 || kept.Answers != 1 || kept.Handover != "" {
		t.Errorf("kept for next time: %+v", kept)
	}
	// everything that was said stays on screen, with no line about it in the chat: only a step of the answer says so; the note is paid for too
	if len(got.Turns) != 4 || got.Turns[3].Role != "assistant" || len(got.Turns[3].Steps) == 0 || got.Turns[3].Steps[0].Text != shortenedStep {
		t.Errorf("what is shown: %+v", got.Turns)
	}
	if f.Facts().Usage.Today != 200 {
		t.Errorf("today cost %d, want 200", f.Facts().Usage.Today)
	}
}

// The limit follows what the model can hold, where the agent says it; a
// long chat of short answers is not made shorter for its length alone.
func TestHowLongAConversationMayGrowFollowsTheModel(t *testing.T) {
	if long(0) != LongContext || long(200_000) != 130_000 || long(1_000_000) != 650_000 {
		t.Errorf("limits: %d %d %d", long(0), long(200_000), long(1_000_000))
	}
	f, agent := talking(t)
	agent.answers = append(agent.answers, says(runner.Result{Answer: "Noted.", Session: "s-1", Context: 9_000, Window: 1_000_000}, nil))
	ask(t, f, action.Action{Text: "Remember: the answer is 42."})
	c, _, _ := f.store.Conversation("general")
	if c.Window != 1_000_000 {
		t.Fatalf("the window was not kept: %+v", c)
	}
	// past the old fixed limit, far from full, after many answers: it goes on as it is
	c.Context, c.Answers = 200_000, 100
	f.store.SaveConversation(c)
	ask(t, f, action.Action{Text: "What was the number?"})
	if reqs := agent.requests(); len(reqs) != 2 || reqs[1].Session != "s-1" {
		t.Errorf("made shorter too soon: %+v", reqs)
	}
}

func TestTheNoteIsWrittenByTheAppWhenTheAgentCannot(t *testing.T) {
	f, agent := talking(t)
	ask(t, f, action.Action{Text: "Remember: the answer is 42."})
	c, _, _ := f.store.Conversation("general")
	c.Context = LongContext
	f.store.SaveConversation(c)
	agent.answers = append(agent.answers, says(runner.Result{}, errors.New("no")))
	ask(t, f, action.Action{Text: "What was the number?"})
	if next := agent.requests()[2]; next.Session != "" || !strings.Contains(next.Prompt, "Owner: Remember: the answer is 42.") || !strings.Contains(next.Prompt, "Assistant: Done.") {
		t.Errorf("the new conversation started with %q", next.Prompt)
	}

	// with the cleanup switched off the conversation is left as long as it is
	f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Cleanup: ptr(false)}})
	c, _, _ = f.store.Conversation("general")
	c.Context = LongContext
	f.store.SaveConversation(c)
	ask(t, f, action.Action{Text: "Again?"})
	if reqs := agent.requests(); len(reqs) != 4 || reqs[3].Session != c.Session {
		t.Errorf("with the cleanup off: %d requests, the last with session %q", len(reqs), reqs[len(reqs)-1].Session)
	}
}

func TestAConversationTheAgentLostStartsAgainFromASummary(t *testing.T) {
	f, agent := talking(t)
	ask(t, f, action.Action{Text: "Remember: the answer is 42."})
	agent.answers = append(agent.answers, says(runner.Result{}, errors.New("claude stopped with code 1: no conversation found")))
	c := ask(t, f, action.Action{Text: "What was the number?"})
	reqs := agent.requests()
	if len(reqs) != 3 || reqs[1].Session != "s-1" || reqs[2].Session != "" || !strings.Contains(reqs[2].Prompt, "the answer is 42") {
		t.Fatalf("the requests were %+v", reqs)
	}
	if c.State != model.ConvDone || c.Turns[len(c.Turns)-1].Role != "assistant" {
		t.Errorf("the conversation is %+v", c)
	}
}

func TestANewChatForgetsEverything(t *testing.T) {
	f, agent := talking(t)
	ask(t, f, action.Action{Text: "Remember: the answer is 42."})
	if err := f.do(t, action.Action{Type: "conversation.new", Scope: "general"}); err != nil {
		t.Fatal(err)
	}
	if c, _ := f.Conversation("general"); len(c.Turns) != 0 || c.State != model.ConvIdle {
		t.Errorf("after a new chat: %+v", c)
	}
	ask(t, f, action.Action{Text: "What was the number?"})
	if req := agent.requests()[1]; req.Session != "" || strings.Contains(req.Prompt, "42") {
		t.Errorf("the new chat remembered: %+v", req)
	}
	if f.Facts().Usage.Today != 200 {
		t.Error("a new chat made the day look cheaper")
	}

	// a new chat while the agent answers: its late answer is not added
	started := make(chan struct{})
	agent.answers = append(agent.answers, func(ctx context.Context, _ runner.Request, _ func(string)) (runner.Result, error) {
		close(started)
		<-ctx.Done()
		return runner.Result{}, context.Canceled
	})
	f.do(t, action.Action{Type: "ask", Scope: "general", Text: "Slow one."})
	<-started
	f.do(t, action.Action{Type: "conversation.new", Scope: "general"})
	if c := settled(t, f, "general"); len(c.Turns) != 0 {
		t.Errorf("a dropped chat got turns: %+v", c)
	}
}

func TestAnAnswerInterruptedByARestartSaysSo(t *testing.T) {
	f, _ := talking(t)
	f.store.SaveConversation(store.Conversation{Name: "general", State: model.ConvWorking, Updated: f.clock})
	f.store.AddTurn("general", store.Turn{Role: "owner", Text: "Hello?", Time: f.clock})
	again, err := New(f.o)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := again.Conversation("general")
	if c.State != model.ConvError || len(c.Turns) != 2 || !strings.Contains(c.Turns[1].Text, "restarted") {
		t.Errorf("after a restart: %+v", c)
	}
}
