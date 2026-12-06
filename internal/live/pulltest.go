// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/repo"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
)

// Two things the owner can do about a pull request's checks.
//
// "Run checks again" asks the code host to run the failed, cancelled or
// stale checks of the owner's own pull request again, under the owner's
// token. Until the code host says they run, the page shows that they were
// asked for.
//
// "Test it" has the assistant run the project's tests and lint on a pull
// request's head, the owner's own or one the owner reviews, in a folder of
// its own made from the owner's copy of the repository. It pushes nothing
// and posts nothing; its short report comes in the pull request's
// conversation on this machine.

const (
	// rerunHold is how long a pull request shows its checks as asked to run
	// again while the code host does not say they run yet.
	rerunHold = 3 * time.Minute
	// testTimeout is how long one test run may take.
	testTimeout = 30 * time.Minute
)

// rerun is a request to run checks again: when, and for which commit.
type rerun struct {
	at     time.Time
	commit string
}

// rerunChecks asks the code host to run the checks of one of the owner's
// pull requests again.
func (l *Live) rerunChecks(a action.Action) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	at, err := l.ownPull(a.PR)
	if err != nil {
		return err
	}
	if !at.pull.Rerunnable() {
		if at.pull.CI == host.CheckRunning {
			return refuse("Its checks are running already")
		}
		return refuse("No check failed, was cancelled or went stale")
	}
	if err := l.change(at, hostTimeout, func(ctx context.Context, c host.Client, token string) error {
		return c.RerunChecks(ctx, token, at.pull)
	}); err != nil {
		return err
	}
	l.mu.Lock()
	if l.reruns == nil {
		l.reruns = map[string]rerun{}
	}
	l.reruns[a.PR] = rerun{at: time.Now(), commit: at.pull.HeadCommit}
	l.mu.Unlock()
	l.seen(at, func(p *host.Pull) {}) // read again soon
	return nil
}

// testPull has the assistant test a pull request's head: one of the
// owner's own, or one the owner is asked to review.
func (l *Live) testPull(a action.Action) error {
	at, ok := l.pulled(a.PR, false)
	scope := pullScope(a.PR)
	if ok && at.pull.Merged {
		return refuse("It is already merged")
	}
	if !ok {
		if at, ok = l.pulled(a.PR, true); !ok {
			if _, local := l.taskOf(a.PR); local {
				return refuse("This branch is not published yet; its task's assistant tests it")
			}
			return refuse("this pull request is no longer among the ones read from the code host")
		}
		scope = reviewScope(a.PR)
	}
	p := at.pull
	r, ok := l.localRepo(at)
	if !ok {
		return refuse("%s is not among your repositories on this machine", p.Repo)
	}
	if l.o.TasksDir == "" {
		return refuse("the app has no folder to work in")
	}
	token, missing, err := l.token(at.site.id)
	if err != nil || missing {
		return refuse("%s is not connected", at.site.name)
	}
	engine, name, err := l.pick(a.Model)
	if err != nil {
		return err
	}
	program, ok := engine.Program(l.o.Look)
	if !ok {
		return refuse("%s was not found on this machine", engine.Name)
	}
	rules, _, err := l.rulesFor(playbook.Task, l.settings().AnswerStyle)
	if err != nil {
		return err
	}
	rules += l.learnedRules(playbook.Task, r.Name, false)
	// After a run that ended without a report, the next one gets a stronger model.
	l.mu.Lock()
	failed := l.tested[a.PR].Problem
	l.mu.Unlock()
	use, note := l.choose(engine.ID, playbook.Build, playbook.Signs{Failed: failed}, playbook.Choice{Model: name, Effort: effortFor(engine.ID, a.Effort)})
	folder := filepath.Join(l.o.TasksDir, "test-"+strings.Trim(fixFolderName.ReplaceAllString(strings.ToLower(a.PR), "-"), "-"))
	// It may run the project's commands; it may not push (no branch of its
	// own, no token) and may not post on the code host.
	j := job{scope: scope, engine: engine, program: program, kind: playbook.Task, dir: folder, access: runner.Write, work: playbook.Build,
		rules: rules, model: use.Model, effort: use.Effort, note: note, owned: name != ""}

	// The run has a place of its own, apart from the conversation, so the
	// owner can go on asking there meanwhile; the report arrives in it.
	work := testScope(a.PR)
	ctx, tk, err := l.begin(work, "Fetching "+p.Head)
	if err != nil {
		return refuse("The assistant is testing it already")
	}
	name = at.site.pullID(p.Repo, p.Number)
	l.mu.Lock()
	tk.title, tk.asked = "Tests of "+name, testAsked
	l.mu.Unlock()
	if err := l.o.Store.AddTurn(scope, store.Turn{Role: "owner", Text: testAsked, Time: l.o.Now().UTC()}); err != nil {
		l.done(work, tk)
		return refuse("your message could not be saved")
	}
	remote := l.remoteFor(at, token)
	l.changed()
	go func() {
		defer l.changed()
		defer l.done(work, tk)
		ctx, cancel := context.WithTimeout(ctx, testTimeout)
		defer cancel()
		report, res, problem := l.runTests(ctx, tk, j, r, remote, testRun{id: a.PR, name: name, pull: p, gitlab: at.site.id == gitlabID})
		_ = r.RemoveFix(folder)
		turn := store.Turn{Role: "assistant", Text: report, Steps: res.Steps, Tokens: res.Tokens, Time: l.o.Now().UTC()}
		if problem != "" {
			turn = store.Turn{Role: "event", Text: problem, Time: l.o.Now().UTC()}
		}
		_ = l.o.Store.AddTurn(scope, turn)
		commit := p.HeadCommit
		if len(commit) > 12 {
			commit = commit[:12]
		}
		l.mu.Lock()
		if l.tested == nil {
			l.tested = map[string]model.TestReport{}
		}
		l.tested[a.PR] = model.TestReport{Time: turn.Time, Commit: commit, Text: turn.Text, Problem: problem != ""}
		l.mu.Unlock()
		if !l.answering(scope) { // an answer being written there sets the state when it ends
			l.mark(scope, model.ConvDone)
		}
	}()
	return nil
}

// testScope is where a test run works: apart from the conversation.
func testScope(id string) string { return "test:" + id }

// testAsked is the owner's turn in the conversation.
const testAsked = "Test it: run the tests and lint on its latest commit."

// testRun is what one test run is about.
type testRun struct {
	id, name string
	pull     host.Pull
	gitlab   bool
}

const testRequest = `This folder holds %s, the head of the pull request %s (branch %s into %s), checked out on no branch.
Run the project's tests and its lint the way the project runs them (its Makefile, package scripts, CI configuration or README say how). Install nothing globally and change no code; build files the commands make are fine. Do not commit, do not push, and do not comment or post anywhere: this run only reports.
Then report to the owner in a few lines, in the language the owner writes to you in (from your rules; English when you cannot tell): either that everything passes, naming what ran, or for each failure what fails and where (the test or lint rule, the file and line). No long logs.`

// runTests fetches the pull request's head into a folder of its own, has
// the agent test it there and returns its report, or why there is none.
func (l *Live) runTests(ctx context.Context, tk *talk, j job, r repo.Repo, remote repo.Remote, t testRun) (string, runner.Result, string) {
	tip, err := r.FetchPull("test-"+t.id, remote, repo.PullRef(t.gitlab, t.pull.Number))
	if err != nil {
		return "", runner.Result{}, sentence(err.Error())
	}
	if err := r.FixFolder(j.dir, tip); err != nil {
		return "", runner.Result{}, sentence(err.Error())
	}
	l.doing(tk, "Running the tests and lint")
	short := tip
	if len(short) > 12 {
		short = short[:12]
	}
	res, err := l.run(ctx, tk, j, "", fmt.Sprintf(testRequest, short, t.name, t.pull.Head, t.pull.Base))
	switch {
	case ctx.Err() != nil:
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", res, "The tests took longer than " + testTimeout.String() + " and were stopped."
		}
		return "", res, "Stopped before the tests were done."
	case errors.Is(err, runner.ErrSignIn):
		return "", res, j.engine.Name + " is not signed in on this machine. Sign in once in a terminal there, then ask again."
	case err != nil:
		return "", res, sentence("The assistant could not test it: " + err.Error())
	}
	report := strings.TrimSpace(res.Answer)
	if report == "" {
		return "", res, "The assistant gave no report."
	}
	return report, res, ""
}

// testFacts shows which pull requests are being tested, and which have
// their checks asked to run again.
func (l *Live) testFacts(f *model.Facts) {
	l.mu.Lock()
	defer l.mu.Unlock()
	testing := func(id string) bool { return l.talks[testScope(id)] != nil }
	tested := func(id string) *model.TestReport {
		if r, ok := l.tested[id]; ok {
			return &r
		}
		return nil
	}
	for i := range f.PullRequests {
		pr := &f.PullRequests[i]
		pr.Testing, pr.Tested = testing(pr.ID), tested(pr.ID)
		if r, ok := l.reruns[pr.ID]; ok {
			switch {
			case time.Since(r.at) > rerunHold || r.commit != pr.Tip && pr.Tip != "" || pr.CI.State == model.CIRunning:
				delete(l.reruns, pr.ID)
			default:
				pr.CI.Rerunning, pr.CI.Again = true, false
			}
		}
	}
	for i := range f.ReviewRequests {
		f.ReviewRequests[i].Testing, f.ReviewRequests[i].Tested = testing(f.ReviewRequests[i].ID), tested(f.ReviewRequests[i].ID)
	}
}
