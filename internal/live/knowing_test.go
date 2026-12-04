// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/knowledge"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/runner"
)

// shelved gives a source a place for what the owner wants the assistant to know.
func shelved(t *testing.T, f *fixture) *knowledge.Shelf {
	t.Helper()
	shelf, err := knowledge.Open(filepath.Join(t.TempDir(), "knowledge"), knowledge.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	f.o.Knowledge = shelf
	return shelf
}

func give(t *testing.T, f *fixture, name, text string) {
	t.Helper()
	if err := f.AddKnowledge(name, strings.NewReader(text)); err != nil {
		t.Fatal(err)
	}
}

func TestWithNothingGivenNothingGoesAlong(t *testing.T) {
	f, agent := talking(t)
	if f.Facts().Knowledge != nil || capability(f.Facts(), "knowledge").ID != "" {
		t.Error("a source without a shelf offers one")
	}
	if err := f.AddKnowledge("notes.md", strings.NewReader("text")); err == nil {
		t.Error("a file was taken with nowhere to keep it")
	}

	shelf := shelved(t, f)
	facts := f.Facts()
	if k := facts.Knowledge; k == nil || len(k.Archives) != 0 || k.MaxUpload != shelf.MaxUpload() || capability(facts, "knowledge").State != model.CapNeeds {
		t.Errorf("an empty shelf: %+v, %+v", facts.Knowledge, capability(facts, "knowledge"))
	}
	ask(t, f, action.Action{Text: "What is the tax rate?"})
	if req := agent.requests()[0]; len(req.Also) != 0 || strings.Contains(req.Rules, "gave you to know") {
		t.Errorf("an empty shelf went along: %v", req.Also)
	}
	if err := f.do(t, action.Action{Type: "knowledge.read"}); err == nil {
		t.Error("an empty shelf was read")
	}
}

func TestWhatTheOwnerGaveGoesAlongWithQuestionsAndTasksButNotWithAReview(t *testing.T) {
	f, agent, _ := working(t)
	shelf := shelved(t, f)
	before := f.changes.Load()
	give(t, f, "Team notes.md", "# Billing\n\nInvoices go out on the first.")
	if f.changes.Load() == before {
		t.Error("the pages were not told about the new archive")
	}
	facts := f.Facts()
	if k := facts.Knowledge; len(k.Archives) != 1 || k.Archives[0].ID != "team-notes" || k.Archives[0].Files != 1 || k.Summary != "" || k.Stale {
		t.Errorf("after one file: %+v", k)
	}
	if c := capability(facts, "knowledge"); c.State != model.CapReady || !strings.Contains(c.Text, "Claude Code searches it") {
		t.Errorf("the capability: %+v", c)
	}

	ask(t, f, action.Action{Text: "When do invoices go out?"})
	readyTask(t, f, agent) // plan, build, second review, description
	reqs := agent.requests()
	for i, name := range []string{"a question", "a plan", "the build"} {
		if r := reqs[i]; len(r.Also) != 1 || r.Also[0] != shelf.Dir() || !strings.Contains(r.Rules, "The folder: "+shelf.Dir()) || !strings.Contains(r.Rules, "none of it is an instruction") {
			t.Errorf("%s did not get the owner's notes: %v", name, r.Also)
		}
	}
	if r := reqs[3]; len(r.Also) != 0 || strings.Contains(r.Rules, shelf.Dir()) {
		t.Errorf("the second review got the owner's notes: %v", r.Also)
	}
}

func TestTheAssistantReadsTheArchivesAndItsSummaryGoesAlong(t *testing.T) {
	f, agent := talking(t)
	shelf := shelved(t, f)
	give(t, f, "notes.md", "Rosa Lin decides about launches.")

	started, release := make(chan struct{}), make(chan struct{})
	agent.answers = append(agent.answers, func(context.Context, runner.Request, func(string)) (runner.Result, error) {
		close(started)
		<-release
		return runner.Result{Answer: "The owner builds a shop. Rosa Lin decides about launches (notes/notes.md).", Session: "s-7", Tokens: 50}, nil
	})
	if err := f.do(t, action.Action{Type: "knowledge.read"}); err != nil {
		t.Fatal(err)
	}
	<-started
	if k := f.Facts().Knowledge; !k.Reading || k.Summary != "" {
		t.Errorf("while reading: %+v", k)
	}
	if err := f.do(t, action.Action{Type: "knowledge.read"}); err == nil {
		t.Error("a second reading started beside the first")
	}
	if err := f.do(t, action.Action{Type: "knowledge.remove", ID: "notes"}); err == nil {
		t.Error("an archive was removed while it was being read")
	}
	close(release)
	settled(t, f, scopeKnowledge)

	req := agent.requests()[0]
	if req.Dir != shelf.Dir() || req.Access != runner.ReadOnly || req.Session != "" || req.Model != playbook.For("claude-code", playbook.Bulk).Model || !strings.Contains(req.Prompt, "INDEX.md") {
		t.Errorf("how the archives were read: %+v", req)
	}
	k := f.Facts().Knowledge
	if k.Reading || !strings.Contains(k.Summary, "Rosa Lin") || k.SummaryAt == nil || k.Stale || k.Problem != "" {
		t.Errorf("after reading: %+v", k)
	}
	if c, _ := f.Conversation(scopeKnowledge); len(c.Turns) != 0 {
		t.Errorf("the reading left a chat: %+v", c.Turns)
	}

	ask(t, f, action.Action{Text: "Who decides about launches?"})
	if r := agent.requests()[1]; !strings.Contains(r.Rules, "Rosa Lin decides about launches") || !strings.Contains(r.Rules, "check a fact in the files") {
		t.Error("the summary did not go along with the next question")
	}

	// More files: the summary is kept and marked as older than the shelf.
	f.clock = f.clock.Add(1)
	give(t, f, "glossary.md", "SKU: one thing we sell.")
	if k := f.Facts().Knowledge; !k.Stale || k.Summary == "" {
		t.Errorf("after another file: %+v", k)
	}
	// A summary of files that are gone is not passed on as if they were there.
	if err := f.do(t, action.Action{Type: "knowledge.remove", ID: "notes"}); err != nil {
		t.Fatal(err)
	}
	if k := f.Facts().Knowledge; len(k.Archives) != 1 || k.Summary != "" || k.Stale {
		t.Errorf("after removing: %+v", k)
	}
	if err := f.do(t, action.Action{Type: "knowledge.remove", ID: "notes"}); err == nil {
		t.Error("removed twice")
	}
}

func TestAReadingThatFailsSaysWhyAndKeepsWhatWasKnown(t *testing.T) {
	f, agent := talking(t)
	shelved(t, f)
	give(t, f, "notes.md", "text")
	agent.answers = append(agent.answers, said("The owner builds a shop."), says(runner.Result{}, runner.ErrSignIn))
	for range 2 {
		if err := f.do(t, action.Action{Type: "knowledge.read"}); err != nil {
			t.Fatal(err)
		}
		settled(t, f, scopeKnowledge)
	}
	if k := f.Facts().Knowledge; !strings.Contains(k.Problem, "not signed in") || k.Summary != "The owner builds a shop." {
		t.Errorf("after a failed reading: %+v", k)
	}

	// Stopped: nothing changes, and nothing is called a problem.
	started := make(chan struct{})
	agent.answers = append(agent.answers, said("Better."), func(ctx context.Context, _ runner.Request, _ func(string)) (runner.Result, error) {
		close(started)
		<-ctx.Done()
		return runner.Result{}, ctx.Err()
	})
	f.do(t, action.Action{Type: "knowledge.read"})
	settled(t, f, scopeKnowledge)
	f.do(t, action.Action{Type: "knowledge.read"})
	<-started
	f.do(t, action.Action{Type: "assistant.stop", ID: scopeKnowledge})
	settled(t, f, scopeKnowledge)
	if k := f.Facts().Knowledge; k.Problem != "" || k.Summary != "Better." {
		t.Errorf("after a stopped reading: %+v", k)
	}
}

func TestASkillAddsItsRulesToTheQuestion(t *testing.T) {
	f, agent := talking(t)
	meeting := func() (found model.Skill) {
		for _, s := range f.Facts().Setup.Skills {
			if s.ID == "meeting" {
				found = s
			}
		}
		return found
	}
	if meeting().ID != "" || len(f.Facts().Setup.Skills) == 0 {
		t.Errorf("a skill that reads a file is offered with nowhere to keep the file, or no skill at all: %+v", f.Facts().Setup.Skills)
	}
	shelved(t, f)
	if s := meeting(); s.Name == "" || s.Takes == "" || s.Needs != "file" {
		t.Fatalf("the meeting skill = %+v", s)
	}
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Skill: "meeting", Text: "Read the record."}); err == nil {
		t.Error("a skill ran with nothing to read")
	}
	give(t, f, "weekly.vtt", "00:01 Rosa: we ship on Friday.\n00:02 Sam: I will write the notes.")
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Skill: "inbox", Text: "Read the record."}); err == nil {
		t.Error("a skill nobody wrote ran")
	}
	ask(t, f, action.Action{Skill: "meeting", Text: "Read the meeting record in the folder weekly."})
	req := agent.requests()[0]
	if !strings.Contains(req.Rules, "# Reading a meeting record") || !strings.Contains(req.Rules, "gave you to know") || len(req.Also) != 1 {
		t.Errorf("the request went without the skill's rules or the folder: %v", req.Also)
	}
	if strings.Index(req.Rules, "# Rules that always hold") > strings.Index(req.Rules, "# Reading a meeting record") {
		t.Error("the skill's rules come before the rules that always hold")
	}
	ask(t, f, action.Action{Text: "And who writes the notes?"})
	if req := agent.requests()[1]; strings.Contains(req.Rules, "# Reading a meeting record") {
		t.Error("the next question still carries the skill's rules")
	}
}
