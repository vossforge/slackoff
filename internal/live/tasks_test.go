// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/runner"
)

const (
	taskKey  = "T-1"
	taskConv = "task:T-1"
	branch   = "agent/t-1-round-the-tax"
	changes  = "shop@" + branch
)

// git is git as a person, or an agent, would use it in a test repository.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Tester", "-c", "user.email=tester@localhost", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// working is a source with both agents installed, Claude Code chosen, and
// one repository named shop that the owner has on the main branch.
func working(t *testing.T) (*fixture, *fakeAgent, string) {
	t.Helper()
	f, agent := talking(t)
	root := t.TempDir()
	shop := filepath.Join(root, "shop")
	os.Mkdir(shop, 0o755)
	git(t, shop, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(shop, "tax.txt"), []byte("rate 20\n"), 0o644)
	git(t, shop, "add", "tax.txt")
	git(t, shop, "commit", "-q", "-m", "start")
	f.o.ReposDir, f.o.TasksDir = root, filepath.Join(t.TempDir(), "tasks")
	if err := f.do(t, action.Action{Type: "task.add", Scope: "shop", Text: "Round the tax.\n\nHalf a cent goes missing on every order."}); err != nil {
		t.Fatal(err)
	}
	return f, agent, shop
}

type answer = func(context.Context, runner.Request, func(string)) (runner.Result, error)

// commits is an agent that changes a file in its folder, commits, and says so.
func commits(t *testing.T, line, text string) answer {
	return func(_ context.Context, req runner.Request, _ func(string)) (runner.Result, error) {
		file, err := os.OpenFile(filepath.Join(req.Dir, "tax.txt"), os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Error(err)
		}
		file.WriteString(line + "\n")
		file.Close()
		git(t, req.Dir, "commit", "-q", "-am", line)
		return runner.Result{Answer: text, Session: "s-1", Tokens: 100, Context: 1000}, nil
	}
}

func said(text string) answer {
	return says(runner.Result{Answer: text, Session: "s-1", Tokens: 100, Context: 1000}, nil)
}

const (
	thePlan  = "The tax is cut off instead of rounded.\n\n## Plan\n1. Round half up.\n2. Test the half cent."
	built    = "Rounding is in.\n\n## Checked\nTests: passed\n- ran the tax tests: 4 passed\n- tried an order of 0.125"
	minor    = "Verdict: minor\n- tax.txt:2 the wording could be shorter"
	serious  = "Verdict: serious\n- tax.txt:2 negative amounts round the wrong way"
	describe = "Rounds the tax half up instead of cutting it off.\n\nChecked with the tax tests."
)

func do(t *testing.T, f *fixture, a action.Action) model.Conversation {
	t.Helper()
	if err := f.do(t, a); err != nil {
		t.Fatal(err)
	}
	return settled(t, f, taskConv)
}

// ready brings the task to "ready for the owner's review" the usual way.
func readyTask(t *testing.T, f *fixture, agent *fakeAgent) {
	t.Helper()
	agent.answers = append(agent.answers, said(thePlan))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})
	agent.answers = append(agent.answers, commits(t, "round half up", built), said(minor), said(describe))
	do(t, f, action.Action{Type: "task.build", Task: taskKey})
	if pr := pull(f); pr == nil || pr.State != model.PRReady {
		t.Fatalf("the branch is not ready: %+v, the task: %+v", pr, theTask(f))
	}
}

func theTask(f *fixture) model.Task {
	for _, t := range f.Facts().Tasks {
		if t.Key == taskKey {
			return t
		}
	}
	return model.Task{}
}

func pull(f *fixture) *model.PullRequest {
	for _, p := range f.Facts().PullRequests {
		if p.ID == changes {
			return &p
		}
	}
	return nil
}

func events(c model.Conversation) string {
	var b strings.Builder
	for _, turn := range c.Turns {
		if turn.Role == "event" {
			b.WriteString(turn.Text + "\n")
		}
	}
	return b.String()
}

func TestATaskIsWrittenDownAndNothingStarts(t *testing.T) {
	f, agent, _ := working(t)
	facts := f.Facts()
	if c := capability(facts, "tasks"); c.State != model.CapReady {
		t.Errorf("tasks: %+v", c)
	}
	if len(facts.Projects) != 1 || facts.Projects[0].ID != "shop" || len(facts.Repositories) != 1 || facts.Repositories[0].DefaultBranch != "main" {
		t.Errorf("the repository is shown as %+v, %+v", facts.Projects, facts.Repositories)
	}
	task := theTask(f)
	if task.Title != "Round the tax" || task.Project != "shop" || task.Started || task.Stage != 0 {
		t.Errorf("the new task: %+v", task)
	}
	x, ok := f.TaskExtras(taskKey)
	if !ok || !strings.Contains(x.Ticket.Description, "Half a cent") || len(x.Conversation.Turns) != 0 {
		t.Errorf("what the task page reads: %+v", x)
	}
	if len(agent.requests()) != 0 || len(facts.PullRequests) != 0 {
		t.Error("writing a task down started something")
	}
	for name, a := range map[string]action.Action{
		"an unknown repository":    {Type: "task.add", Scope: "bank", Text: "x"},
		"building without a plan":  {Type: "task.build", Task: taskKey},
		"a message before a start": {Type: "task.message", Task: taskKey, Text: "hello"},
		"approving nothing":        {Type: "task.approve", Task: taskKey},
		"a task that is not there": {Type: "task.start", Task: "T-9"},
	} {
		if err := f.do(t, a); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestATaskGoesFromAPlanToReadyForReview(t *testing.T) {
	f, agent, shop := working(t)

	// The plan first: the strongest model, and it may only read.
	agent.answers = append(agent.answers, said(thePlan))
	c := do(t, f, action.Action{Type: "task.start", Task: taskKey})
	task := theTask(f)
	if c.State != model.ConvWaiting || !task.Started || task.Stage != 0 || task.Plan != "1. Round half up.\n2. Test the half cent." {
		t.Fatalf("after the plan: %s, %+v", c.State, task)
	}
	if task.LastAnswer == nil || !task.LastAnswer.Asks {
		t.Error("a plan waits for the owner's word")
	}
	plan := agent.requests()[0]
	folder := filepath.Join(f.o.TasksDir, taskKey)
	if plan.Access != runner.ReadOnly || plan.Model != playbook.For("claude-code", playbook.Plan).Model || plan.Dir != folder || !strings.Contains(plan.Rules, "Working on a task") ||
		!strings.Contains(plan.Prompt, "write no code") || !strings.Contains(plan.Prompt, "Half a cent") {
		t.Errorf("the plan was asked for like this: %+v", plan)
	}
	if got := git(t, folder, "branch", "--show-current"); got != branch {
		t.Errorf("the task's folder is on %q", got)
	}
	if got := git(t, shop, "branch", "--show-current"); got != "main" {
		t.Errorf("the owner's own checkout moved to %q", got)
	}
	if pull(f) != nil {
		t.Error("a plan is not a change yet")
	}

	// Talking about the plan stays read-only and replaces the plan only when a new one is given.
	agent.answers = append(agent.answers, said("Yes, negative amounts too."))
	do(t, f, action.Action{Type: "task.message", Task: taskKey, Text: "Also for refunds?"})
	if r := agent.requests()[1]; r.Access != runner.ReadOnly || r.Session != "s-1" || !strings.Contains(r.Prompt, "Still planning") {
		t.Errorf("a message about the plan: %+v", r)
	}
	if got := theTask(f).Plan; !strings.HasPrefix(got, "1. Round half up.") {
		t.Errorf("an answer without a plan replaced the plan: %q", got)
	}

	// The owner changes the plan with their own hands: no agent is asked, and the plan is theirs now.
	do(t, f, action.Action{Type: "task.plan", Task: taskKey, Text: " 1. Round half up.\n2. Test the half cent.\n3. Refunds too. "})
	if got := theTask(f).Plan; got != "1. Round half up.\n2. Test the half cent.\n3. Refunds too." || len(agent.requests()) != 2 {
		t.Errorf("the plan the owner wrote: %q, %d requests", got, len(agent.requests()))
	}

	// The owner agrees: the author builds what the plan says now, the other agent reviews, the author describes.
	agent.answers = append(agent.answers, commits(t, "round half up", built), said(minor), said(describe))
	c = do(t, f, action.Action{Type: "task.build", Task: taskKey})
	asked := agent.requests()
	if len(asked) != 5 {
		t.Fatalf("%d requests, want 5", len(asked))
	}
	build, review, description := asked[2], asked[3], asked[4]
	if build.Engine != "claude-code" || build.Access != runner.Write || build.Model != "sonnet" || build.Session != "s-1" || !strings.Contains(build.Prompt, "## Checked") ||
		!strings.Contains(build.Prompt, "3. Refunds too.") {
		t.Errorf("the build: %+v", build)
	}
	if review.Engine != "codex" || review.Access != runner.ReadOnly || review.Session != "" || !strings.Contains(review.Rules, "Reviewing another agent's work") ||
		!strings.Contains(review.Prompt, "+round half up") || !strings.Contains(review.Prompt, "1. Round half up.") || strings.Contains(review.Rules, "How the owner wants") {
		t.Errorf("the review: engine %s, access %v, session %q, prompt:\n%s", review.Engine, review.Access, review.Session, review.Prompt)
	}
	if description.Engine != "claude-code" || description.Access != runner.ReadOnly || description.Session != "s-1" {
		t.Errorf("the description: %+v", description)
	}

	task, pr := theTask(f), pull(f)
	if pr == nil || pr.State != model.PRReady || pr.Number != 0 || pr.Task != taskKey || pr.Head != branch || pr.Base != "main" || pr.Description != describe || pr.Approved {
		t.Fatalf("the branch: %+v", pr)
	}
	if task.Stage != 2 || task.Checks.Tests != "passed" || len(task.Checks.Notes) != 2 || task.Problem != "" || task.StageDates[2] == nil {
		t.Errorf("the task when ready: %+v", task)
	}
	said := events(c)
	if c.State != model.ConvDone || !strings.Contains(said, "Second review by Codex") || !strings.Contains(said, "Ready for your review") {
		t.Errorf("the chat says %s:\n%s", c.State, said)
	}
	for _, turn := range c.Turns {
		if turn.Role == "assistant" && turn.Text == describe {
			t.Error("the description was shown as a chat answer")
		}
	}
	files, ok := f.Diff(changes)
	if !ok || len(files) != 1 || files[0].Name != "tax.txt" || files[0].Added != 1 {
		t.Errorf("the changes: %+v", files)
	}
	if n := len(f.Facts().Assistant.Agents); n != 0 {
		t.Errorf("%d agents still work", n)
	}
}

func TestASeriousVerdictGoesBackToTheAuthorOnce(t *testing.T) {
	f, agent, _ := working(t)
	agent.answers = append(agent.answers, said(thePlan))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})

	agent.answers = append(agent.answers, commits(t, "round half up", built), said(serious), commits(t, "also below zero", built), said("Verdict: clean"), said(describe))
	do(t, f, action.Action{Type: "task.build", Task: taskKey})
	asked := agent.requests()
	if len(asked) != 6 || !strings.Contains(asked[3].Prompt, "negative amounts round the wrong way") || asked[3].Access != runner.Write || asked[4].Engine != "codex" {
		t.Fatalf("%d requests; the fix was asked for like this: %+v", len(asked), asked[min(3, len(asked)-1)])
	}
	if pr := pull(f); pr == nil || pr.State != model.PRReady {
		t.Errorf("after the fix: %+v", pr)
	}
}

func TestTwoSeriousVerdictsAreTheOwnersToDecide(t *testing.T) {
	f, agent, _ := working(t)
	agent.answers = append(agent.answers, said(thePlan))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})

	agent.answers = append(agent.answers, commits(t, "round half up", built), said(serious), commits(t, "try again", built), said(serious))
	c := do(t, f, action.Action{Type: "task.build", Task: taskKey})
	task, pr := theTask(f), pull(f)
	if len(agent.requests()) != 5 || pr == nil || pr.State != model.PRDraft || !strings.Contains(task.Problem, "serious problems") || task.Stage != 1 {
		t.Fatalf("%d requests, the branch %+v, the task %+v", len(agent.requests()), pr, task)
	}
	if c.State != model.ConvWaiting {
		t.Errorf("the chat is %s", c.State)
	}
	// A word from the owner that changes no code does not send it round again.
	agent.answers = append(agent.answers, said("Understood, I leave it."))
	do(t, f, action.Action{Type: "task.message", Task: taskKey, Text: "Leave the second finding."})
	if n := len(agent.requests()); n != 6 {
		t.Errorf("%d requests after a message without a change, want 6", n)
	}
}

func TestWithoutTheOtherAgentTheAuthorsKindReviewsApart(t *testing.T) {
	f, agent, _ := working(t)
	agent.answers = append(agent.answers, said(thePlan))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})

	agent.answers = append(agent.answers, commits(t, "round half up", built), says(runner.Result{}, runner.ErrSignIn), said(minor), said(describe))
	c := do(t, f, action.Action{Type: "task.build", Task: taskKey})
	asked := agent.requests()
	if len(asked) != 5 || asked[2].Engine != "codex" || asked[3].Engine != "claude-code" || asked[3].Session != "" || asked[3].Model != playbook.For("claude-code", playbook.Review).Model {
		t.Fatalf("the reviews were asked for like this: %+v", asked[2:])
	}
	if said := events(c); !strings.Contains(said, "Codex is not signed in") || !strings.Contains(said, "Second review by Claude Code in a conversation of its own") {
		t.Errorf("the chat says:\n%s", said)
	}
	if pr := pull(f); pr == nil || pr.State != model.PRReady {
		t.Errorf("the branch: %+v", pr)
	}
}

func TestWorkThatIsNotCommittedOrFailsItsTestsIsNotReviewed(t *testing.T) {
	f, agent, _ := working(t)
	agent.answers = append(agent.answers, said(thePlan))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})

	leaves := func(_ context.Context, req runner.Request, _ func(string)) (runner.Result, error) {
		commits(t, "round half up", built)(context.Background(), req, nil)
		os.WriteFile(filepath.Join(req.Dir, "scratch.txt"), []byte("left behind"), 0o644)
		return runner.Result{Answer: built, Session: "s-1"}, nil
	}
	agent.answers = append(agent.answers, leaves)
	do(t, f, action.Action{Type: "task.build", Task: taskKey})
	if task := theTask(f); !strings.Contains(task.Problem, "not committed") || len(agent.requests()) != 2 {
		t.Fatalf("uncommitted work: %+v after %d requests", task, len(agent.requests()))
	}
	if pr := pull(f); pr == nil || pr.State != model.PRDraft {
		t.Errorf("the branch: %+v", pr)
	}

	tidies := func(_ context.Context, req runner.Request, _ func(string)) (runner.Result, error) {
		os.Remove(filepath.Join(req.Dir, "scratch.txt"))
		return runner.Result{Answer: "Removed it.\n\n## Checked\nTests: failed\n- the refund test fails", Session: "s-1"}, nil
	}
	agent.answers = append(agent.answers, tidies)
	do(t, f, action.Action{Type: "task.message", Task: taskKey, Text: "Remove the scratch file."})
	if task := theTask(f); !strings.Contains(task.Problem, "tests fail") || task.Checks.Tests != "failed" || len(agent.requests()) != 3 {
		t.Errorf("failing tests: %+v after %d requests", task, len(agent.requests()))
	}
}

func TestTheDialogueUnderALineOfATask(t *testing.T) {
	f, agent, _ := working(t)
	readyTask(t, f, agent)
	note := func() model.LineNote {
		notes := f.Facts().LineNotes
		if len(notes) == 0 {
			t.Fatal("no note")
		}
		return notes[0]
	}

	// A question: the author answers, changes nothing, and the review still holds.
	agent.answers = append(agent.answers, said("Half up is what the tax office asks for."))
	c := do(t, f, action.Action{Type: "note.add", PR: changes, File: "tax.txt", Line: 2, Side: "new", Text: "Why half up?"})
	n := note()
	if n.Status != model.NoteAnswered || n.Reply != "Half up is what the tax office asks for." || len(n.Messages) != 2 || n.PR != changes {
		t.Fatalf("the answered note: %+v", n)
	}
	asked := agent.requests()
	if last := asked[len(asked)-1]; !strings.Contains(last.Prompt, "tax.txt, line 2") || !strings.Contains(last.Prompt, "Why half up?") || last.Access != runner.Write {
		t.Errorf("the note was handed over like this: %+v", last)
	}
	if !strings.Contains(events(c), "Your note on tax.txt, line 2") || pull(f).State != model.PRReady {
		t.Errorf("after an answer the branch is %s; the chat:\n%s", pull(f).State, events(c))
	}

	// A reply that makes the author change the code: fixed, reviewed again, described again.
	before := len(agent.requests())
	agent.answers = append(agent.answers, commits(t, "say why", "Added the reason as a comment."), said("Verdict: clean"), said(describe))
	do(t, f, action.Action{Type: "note.reply", ID: n.ID, Text: "Write that next to it."})
	n = note()
	if n.Status != model.NoteFixed || len(n.Messages) != 4 || n.Reply != "Added the reason as a comment." {
		t.Errorf("the fixed note: %+v", n)
	}
	if got := len(agent.requests()) - before; got != 3 || pull(f).State != model.PRReady {
		t.Errorf("%d requests after a fix, the branch is %s", got, pull(f).State)
	}

	// Only the owner closes a dialogue, and can open it again.
	f.do(t, action.Action{Type: "note.resolve", ID: n.ID})
	if note().Status != model.NoteResolved {
		t.Error("the dialogue is not closed")
	}
	if err := f.do(t, action.Action{Type: "note.reopen", ID: n.ID}); err != nil || note().Status != model.NoteAnswered {
		t.Errorf("opened again: %v, %s", err, note().Status)
	}
	if err := f.do(t, action.Action{Type: "note.reopen", ID: n.ID}); err == nil {
		t.Error("a dialogue that is open was opened again")
	}

	// A note for reviewers is the owner's own: nobody answers it.
	before = len(agent.requests())
	if err := f.do(t, action.Action{Type: "line.comment", PR: changes, File: "tax.txt", Line: 1, Text: "Reviewers: the rate stays."}); err != nil {
		t.Fatal(err)
	}
	settled(t, f, taskConv)
	own := f.Facts().LineNotes[1]
	if own.Status != model.NoteWaiting || len(agent.requests()) != before {
		t.Errorf("the owner's own comment: %+v, %d new requests", own, len(agent.requests())-before)
	}
	if err := f.do(t, action.Action{Type: "note.reply", ID: own.ID, Text: "x"}); err == nil {
		t.Error("the assistant was asked to answer the owner's own comment")
	}
	if err := f.do(t, action.Action{Type: "note.add", PR: "shop@nowhere", File: "a", Line: 1, Text: "x"}); err == nil {
		t.Error("a note on changes that do not exist was saved")
	}
}

func TestApprovingHandsOverTheCommandAndPushesNothing(t *testing.T) {
	f, agent, shop := working(t)
	readyTask(t, f, agent)
	before := len(agent.requests())

	if err := f.do(t, action.Action{Type: "task.approve", Task: taskKey}); err != nil {
		t.Fatal(err)
	}
	c, _ := f.Conversation(taskConv)
	if said := events(c); !strings.Contains(said, "push -u origin "+branch) || !strings.Contains(said, "git -C '"+shop+"'") {
		t.Errorf("the chat does not hand over the command:\n%s", said)
	}
	if pr := pull(f); !pr.Approved || pr.State != model.PRReady || pr.Publish != "git -C '"+shop+"' push -u origin "+branch {
		t.Errorf("after the approval: %+v", pr)
	}
	if err := f.do(t, action.Action{Type: "task.approve", Task: taskKey}); err == nil {
		t.Error("approved twice")
	}
	if len(agent.requests()) != before {
		t.Error("approving asked an agent for something")
	}
	if out := git(t, shop, "for-each-ref", "refs/remotes"); out != "" {
		t.Errorf("something was sent somewhere: %s", out)
	}

	// The owner pushes; git remembers it, and the app sees it at the next look.
	tip := git(t, filepath.Join(f.o.TasksDir, taskKey), "rev-parse", "HEAD")
	git(t, shop, "update-ref", "refs/remotes/origin/"+branch, tip)
	f.do(t, action.Action{Type: "context.refresh"})
	if pr, task := pull(f), theTask(f); pr.State != model.PRPublished || task.Stage != 3 || task.StageDates[3] == nil {
		t.Errorf("after the push: %+v, %+v", pr, task)
	}
}

func TestStoppingATaskLeavesItWhereItWas(t *testing.T) {
	f, agent, _ := working(t)
	started := make(chan struct{})
	agent.answers = append(agent.answers, func(ctx context.Context, _ runner.Request, _ func(string)) (runner.Result, error) {
		close(started)
		<-ctx.Done()
		return runner.Result{}, ctx.Err()
	})
	if err := f.do(t, action.Action{Type: "task.start", Task: taskKey}); err != nil {
		t.Fatal(err)
	}
	<-started
	if agents := f.Facts().Assistant.Agents; len(agents) != 1 || agents[0].Task != taskKey || theTask(f).AssistantNow == nil || agents[0].Place == nil || *agents[0].Place != (model.Place{Kind: "task", ID: taskKey, Name: taskKey}) {
		t.Errorf("while planning: %+v", agents)
	}
	if err := f.do(t, action.Action{Type: "task.message", Task: taskKey, Text: "And?"}); err == nil {
		t.Error("a second request was accepted while the first runs")
	}
	f.do(t, action.Action{Type: "assistant.stop", ID: taskConv})
	c := settled(t, f, taskConv)
	time.Sleep(20 * time.Millisecond) // the last step is closed right after the agent is gone
	task := theTask(f)
	if c.State != model.ConvIdle || !strings.Contains(events(c), "Stopped.") || task.Plan != "" || task.Steps[len(task.Steps)-1].State != "failed" {
		t.Errorf("after stopping: %s, %+v", c.State, task)
	}
}

func TestATaskSaysWhyItGotNoPlanAndCanBeAskedAgain(t *testing.T) {
	f, agent, _ := working(t)
	agent.answers = append(agent.answers, says(runner.Result{}, runner.ErrSignIn))
	c := do(t, f, action.Action{Type: "task.start", Task: taskKey})
	time.Sleep(20 * time.Millisecond) // the reason is put on the task right after the agent is gone
	task := theTask(f)
	if c.State != model.ConvError || !strings.Contains(task.Problem, "is not signed in") || task.AssistantNow != nil || task.Steps[len(task.Steps)-1].State != "failed" {
		t.Fatalf("after a start that failed: %s, %+v", c.State, task)
	}
	if err := f.do(t, action.Action{Type: "task.build", Task: taskKey}); err == nil {
		t.Error("a task without a plan was built")
	}

	agent.answers = append(agent.answers, said(thePlan))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})
	time.Sleep(20 * time.Millisecond)
	if task := theTask(f); task.Problem != "" || !strings.Contains(task.Plan, "Round half up") {
		t.Errorf("after asking again: %+v", task)
	}
	if err := f.do(t, action.Action{Type: "task.start", Task: taskKey}); err == nil {
		t.Error("a task with a plan was started once more")
	}
}

func TestReadingWhatAnAgentAnswered(t *testing.T) {
	if plan, marked := planOf("I see.\n\n## Plan\n\n1. One.\n2. Two.\n\n## Not touched\nThe rate."); !marked || plan != "1. One.\n2. Two." {
		t.Errorf("the plan: %q, %v", plan, marked)
	}
	if plan, marked := planOf("  Just do it.  "); marked || plan != "Just do it." {
		t.Errorf("an unmarked plan: %q, %v", plan, marked)
	}
	tests, notes, ok := checksOf("Done.\n\n## Checked\n**Tests: passed**\n- ran `make test`: 12 passed\n* opened the page\n\n")
	if !ok || tests != "passed" || len(notes) != 2 || notes[0] != "ran `make test`: 12 passed" {
		t.Errorf("checks: %q, %q, %v", tests, notes, ok)
	}
	if tests, _, ok := checksOf("## Checked\nTests: not run\n- nothing to run here"); !ok || tests != "" {
		t.Errorf("tests that were not run: %q, %v", tests, ok)
	}
	if tests, _, ok := checksOf("All good.\nTests: FAILED"); !ok || tests != "failed" {
		t.Errorf("a bare tests line: %q, %v", tests, ok)
	}
	if _, _, ok := checksOf("Half up is what the tax office asks for."); ok {
		t.Error("an answer about nothing checked counts as a check")
	}
	many := "## Checked\nTests: passed\n" + strings.Repeat("- one more\n", 9)
	if _, notes, _ := checksOf(many); len(notes) != MaxChecks {
		t.Errorf("%d notes are kept", len(notes))
	}
	for text, want := range map[string]string{
		"Verdict: clean":                      "clean",
		"**Verdict:** minor\n- a.go:3 naming": "minor",
		"First I thought Verdict: clean.\n\nVerdict: serious\n- it loses data": "serious",
		"verdict: `minor`":          "minor",
		"Looks fine to me.":         "",
		"The verdict: clean enough": "",
	} {
		if got := verdictOf(text); got != want {
			t.Errorf("the verdict of %q is %q, want %q", text, got, want)
		}
	}
}

func TestClosingATaskRemovesItsFolderOnlyWhenNothingIsLost(t *testing.T) {
	f, agent, shop := working(t)
	closeIt := func(mode string) error { return f.do(t, action.Action{Type: "task.close", Task: taskKey, Mode: mode}) }
	if c := theTask(f).Closing; c == nil || !c.Safe || !strings.Contains(c.Text, "Nothing was built") {
		t.Fatalf("a task nobody started: %+v", c)
	}
	readyTask(t, f, agent)
	folder := f.folder(taskKey)

	// Commits that are nowhere else: the owner is told, and nothing is removed.
	c := theTask(f).Closing
	if c == nil || c.Safe || !strings.Contains(c.Text, "never published") {
		t.Fatalf("with unpublished commits: %+v", c)
	}
	refused(t, closeIt(""), "never published")
	if _, err := os.Stat(folder); err != nil {
		t.Fatal("the folder was removed without the owner's word")
	}

	// Published: nothing is lost, so the folder and the local branch go; the owner's checkout stays as it is.
	tip := git(t, folder, "rev-parse", "HEAD")
	git(t, shop, "update-ref", "refs/remotes/origin/"+branch, tip) // what a push leaves behind
	f.lookAgain()
	if c = theTask(f).Closing; c == nil || !c.Safe || !strings.Contains(c.Text, "published as the branch "+branch) {
		t.Fatalf("once published: %+v", c)
	}
	os.WriteFile(filepath.Join(folder, "tax.txt"), []byte("not saved\n"), 0o644)
	f.lookAgain()
	refused(t, closeIt(""), "not committed")
	git(t, folder, "checkout", "-q", "tax.txt")
	answer, started, _ := held("Looking.", "s-1")
	agent.answers = []reply{answer}
	if err := f.do(t, action.Action{Type: "task.message", Task: taskKey, Text: "One more thing."}); err != nil {
		t.Fatal(err)
	}
	<-started
	refused(t, closeIt(""), "stop it first")
	f.do(t, action.Action{Type: "assistant.stop", ID: taskConv})
	settled(t, f, taskConv)

	if err := closeIt(""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); err == nil {
		t.Error("the folder is still there")
	}
	if out := git(t, shop, "branch", "--list", "agent/*"); out != "" {
		t.Errorf("the local branch is still there: %q", out)
	}
	if got := git(t, shop, "rev-parse", "refs/remotes/origin/"+branch); got != tip || git(t, shop, "branch", "--show-current") != "main" {
		t.Error("something else changed in the owner's repository")
	}
	task := theTask(f)
	if !task.Closed || task.Closing != nil || pull(f) != nil {
		t.Errorf("the closed task: %+v, its pull request %+v", task, pull(f))
	}
	c2, _ := f.Conversation(taskConv)
	if !strings.Contains(events(c2), "You closed the task. Its folder and its local branch were removed") {
		t.Errorf("the chat does not say it:\n%s", events(c2))
	}
	refused(t, f.do(t, action.Action{Type: "task.message", Task: taskKey, Text: "Again."}), "closed")
	if err := closeIt(""); err != nil {
		t.Errorf("closing twice: %v", err)
	}
}

func TestWorkThatIsNowhereElseGoesOnlyOnTheOwnersWord(t *testing.T) {
	f, agent, shop := working(t)
	if err := f.do(t, action.Action{Type: "task.add", Scope: "shop", Text: "Another one."}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "task.close", Task: "T-2"}); err != nil { // never started: nothing to remove
		t.Fatal(err)
	}
	readyTask(t, f, agent)
	if err := f.do(t, action.Action{Type: "task.close", Task: taskKey, Mode: action.CloseLose}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.folder(taskKey)); err == nil || git(t, shop, "branch", "--list", "agent/*") != "" {
		t.Error("the folder or the branch is still there")
	}
	closed := 0
	for _, tk := range f.Facts().Tasks {
		if tk.Closed {
			closed++
		}
	}
	if closed != 2 {
		t.Errorf("%d tasks are closed, want 2", closed)
	}
}

func TestATaskWhoseBranchHoldsWorkStartsWhereItIsWithoutAPlan(t *testing.T) {
	f, agent, shop := working(t)
	// the owner began it by hand before: its branch holds a commit
	git(t, shop, "checkout", "-q", "-b", branch)
	os.WriteFile(filepath.Join(shop, "tax.txt"), []byte("rate 20\nround half up\n"), 0o644)
	git(t, shop, "commit", "-q", "-am", "round half up")
	git(t, shop, "checkout", "-q", "main")

	if err := f.do(t, action.Action{Type: "task.start", Task: taskKey}); err != nil {
		t.Fatal(err)
	}
	c := settled(t, f, taskConv)
	if n := len(agent.requests()); n != 0 {
		t.Errorf("a plan was asked for written code: %d requests", n)
	}
	task, pr := theTask(f), pull(f)
	if !task.Started || task.Stage != 1 || task.Plan != "" || task.StageDates[1] == nil {
		t.Errorf("the task: %+v", task)
	}
	if pr == nil || pr.Head != branch || pr.Task != taskKey {
		t.Errorf("its branch is not its pull request: %+v", pr)
	}
	if said := events(c); !strings.Contains(said, "No plan is written") {
		t.Errorf("the chat says:\n%s", said)
	}
	if err := f.do(t, action.Action{Type: "task.build", Task: taskKey}); err == nil {
		t.Error("a plan was built for work that had none")
	}
}
