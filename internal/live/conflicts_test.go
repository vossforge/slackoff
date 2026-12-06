// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/repo"
	"github.com/vossforge/slackoff/internal/runner"
)

// ownConflict is a code host's repository (a bare one in a folder) whose
// branch mia/footer conflicts with main, the owner's checkout of it named
// shop, and the owner's pull request of that branch, which no task holds.
func ownConflict(t *testing.T) (f *fixture, agent *fakeAgent, remote string, p github.Pull) {
	t.Helper()
	f, agent = talking(t)
	root, there := t.TempDir(), t.TempDir()
	remote = filepath.Join(there, "shop.git")
	git(t, there, "init", "-q", "--bare", "-b", "main", remote)
	seed := filepath.Join(there, "seed")
	git(t, there, "init", "-q", "-b", "main", seed)
	os.WriteFile(filepath.Join(seed, "footer.txt"), []byte("links: home\n"), 0o644)
	git(t, seed, "add", ".")
	git(t, seed, "commit", "-q", "-m", "start")
	git(t, seed, "checkout", "-q", "-b", "mia/footer")
	os.WriteFile(filepath.Join(seed, "footer.txt"), []byte("links: home, about\n"), 0o644)
	git(t, seed, "commit", "-q", "-am", "about link")
	git(t, seed, "checkout", "-q", "main")
	os.WriteFile(filepath.Join(seed, "footer.txt"), []byte("links: home, help\n"), 0o644)
	git(t, seed, "commit", "-q", "-am", "help link")
	git(t, seed, "push", "-q", remote, "main", "mia/footer")
	shop := filepath.Join(root, "shop")
	git(t, root, "clone", "-q", remote, shop)
	git(t, shop, "remote", "set-url", "origin", "https://github.com/example-org/shop.git")
	f.o.ReposDir, f.o.TasksDir = root, filepath.Join(t.TempDir(), "tasks")

	was := fixRemote
	fixRemote = func(siteID, _, name, tok string) repo.Remote {
		if siteID != githubID || name != "example-org/shop" || tok != token {
			t.Errorf("fetched from %s %s with another token", siteID, name)
		}
		return repo.Remote{URL: remote}
	}
	t.Cleanup(func() { fixRemote = was })

	p = rounding()
	p.Head, p.Base, p.Conflict, p.HeadCommit = "mia/footer", "main", true, git(t, remote, "rev-parse", "mia/footer")
	reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	return f, agent, remote, p
}

// resolves is an agent that resolves the conflict, commits the merge and
// says how the tests went.
func resolves(t *testing.T, seen *runner.Request) answer {
	return func(_ context.Context, req runner.Request, _ func(string)) (runner.Result, error) {
		*seen = req
		os.WriteFile(filepath.Join(req.Dir, "footer.txt"), []byte("links: home, about, help\n"), 0o644)
		git(t, req.Dir, "add", "footer.txt")
		git(t, req.Dir, "commit", "-q", "--no-edit")
		return runner.Result{Answer: "Kept both links.\nTests: passed", Session: "s-1"}, nil
	}
}

func fixOf(t *testing.T, f *fixture) *model.ConflictFix {
	t.Helper()
	var fx *model.ConflictFix
	until(t, "the fix is done", func() bool {
		pr := hosted(f.Facts(), prices)
		if pr == nil || pr.Fix == nil || pr.Fix.Running {
			return false
		}
		fx = pr.Fix
		return true
	})
	return fx
}

func TestTheAssistantFixesTheConflictOfAnOwnPullRequestAndTheOwnerPushesIt(t *testing.T) {
	f, agent, remote, p := ownConflict(t)
	main, head := git(t, remote, "rev-parse", "main"), p.HeadCommit
	if pr := hosted(f.Facts(), prices); pr == nil || pr.Task != "" || !pr.Conflict || pr.Fix != nil {
		t.Fatalf("the pull request before: %+v", pr)
	}
	refused(t, f.do(t, action.Action{Type: "pr.pushFix", PR: prices}), "no fix to push")

	var req runner.Request
	agent.answers = append(agent.answers, resolves(t, &req))
	if err := f.do(t, action.Action{Type: "pr.fixConflicts", PR: prices, Model: "opus"}); err != nil {
		t.Fatal(err)
	}
	if pr := hosted(f.Facts(), prices); pr.Fix == nil || pr.Fix.Asked.IsZero() {
		t.Errorf("being asked does not show: %+v", pr.Fix)
	}
	fx := fixOf(t, f)
	if !fx.Ready || fx.Problem != "" || fx.Tests != "passed" || len(fx.Files) != 1 || fx.Files[0] != "footer.txt" || !strings.Contains(fx.Diff, "+links: home, about, help") {
		t.Fatalf("the fix: %+v", fx)
	}
	if req.Access != runner.Write || req.Push != "" || req.Model != "opus" || strings.Contains(strings.Join(req.Env, " "), token) {
		t.Errorf("the run may push, or has the token: %+v", req)
	}
	if !strings.Contains(req.Prompt, "- footer.txt") || !strings.Contains(req.Prompt, "do not push") {
		t.Errorf("the assistant was asked: %s", req.Prompt)
	}
	if git(t, remote, "rev-parse", "mia/footer") != head {
		t.Fatal("something was pushed before the owner pressed")
	}

	if err := f.do(t, action.Action{Type: "pr.pushFix", PR: prices}); err != nil {
		t.Fatal(err)
	}
	pushed := git(t, remote, "rev-parse", "mia/footer")
	if parents := git(t, remote, "rev-list", "--parents", "-n", "1", pushed); parents != pushed+" "+head+" "+main {
		t.Errorf("what was pushed is not the merge of main into the branch: %s", parents)
	}
	if git(t, remote, "rev-parse", "main") != main {
		t.Error("the base branch moved")
	}
	if refs := git(t, remote, "for-each-ref", "--format=%(refname)"); refs != "refs/heads/main\nrefs/heads/mia/footer" {
		t.Errorf("other refs were pushed: %s", refs)
	}
	if pr := hosted(f.Facts(), prices); pr.Conflict || pr.Fix != nil {
		t.Errorf("after the push: conflict %v, fix %+v", pr.Conflict, pr.Fix)
	}
	refused(t, f.do(t, action.Action{Type: "pr.pushFix", PR: prices}), "pushed already")
}

func TestARefusedPushIsSaidInOneLine(t *testing.T) {
	f, agent, remote, p := ownConflict(t)
	var req runner.Request
	agent.answers = append(agent.answers, resolves(t, &req))
	if err := f.do(t, action.Action{Type: "pr.fixConflicts", PR: prices}); err != nil {
		t.Fatal(err)
	}
	fixOf(t, f)
	hook := "#!/bin/sh\necho 'Permission to example-org/shop.git denied to example-login.' >&2\nexit 1\n"
	os.WriteFile(filepath.Join(remote, "hooks", "pre-receive"), []byte(hook), 0o700)

	err := f.do(t, action.Action{Type: "pr.pushFix", PR: prices})
	const want = "The push was refused: Permission to example-org/shop.git denied to example-login"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if fx := hosted(f.Facts(), prices).Fix; fx == nil || fx.PushNote != want || !fx.Ready {
		t.Errorf("the pull request does not say it: %+v", fx)
	}
	if git(t, remote, "rev-parse", "mia/footer") != p.HeadCommit {
		t.Error("the branch moved")
	}
}

func TestAConflictFixIsRefusedWhereItCannotBeDone(t *testing.T) {
	f, agent, _, p := ownConflict(t)

	clean := p
	clean.Conflict = false
	reading(t, f, github.Pulls{Mine: []github.Pull{clean}})
	refused(t, f.do(t, action.Action{Type: "pr.fixConflicts", PR: prices}), "no longer conflicts")

	onMain := p
	onMain.Head, onMain.Base = "main", "release"
	reading(t, f, github.Pulls{Mine: []github.Pull{onMain}})
	refused(t, f.do(t, action.Action{Type: "pr.fixConflicts", PR: prices}), "never pushes there")

	// the branch was changed after the fix: the fix is not pushed over it
	reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	var req runner.Request
	agent.answers = append(agent.answers, resolves(t, &req))
	if err := f.do(t, action.Action{Type: "pr.fixConflicts", PR: prices}); err != nil {
		t.Fatal(err)
	}
	fixOf(t, f)
	moved := p
	moved.HeadCommit = "0123456789abcdef0123456789abcdef01234567"
	reading(t, f, github.Pulls{Mine: []github.Pull{moved}})
	refused(t, f.do(t, action.Action{Type: "pr.pushFix", PR: prices}), "new commits")
	if len(agent.requests()) != 1 {
		t.Errorf("the assistant ran %d times", len(agent.requests()))
	}
}

func TestAnAgentThatLeavesTheMergeUnfinishedGivesNoFix(t *testing.T) {
	f, agent, _, _ := ownConflict(t)
	agent.answers = append(agent.answers, said("I could not decide.\nTests: none"))
	if err := f.do(t, action.Action{Type: "pr.fixConflicts", PR: prices}); err != nil {
		t.Fatal(err)
	}
	fx := fixOf(t, f)
	if fx.Ready || !strings.Contains(fx.Problem, "did not finish the merge") {
		t.Fatalf("the fix: %+v", fx)
	}
	refused(t, f.do(t, action.Action{Type: "pr.pushFix", PR: prices}), "no fix to push")
}

func TestAConflictIsResolvedByTheStrongestModel(t *testing.T) {
	f, agent, _, _ := ownConflict(t)
	var req runner.Request
	agent.answers = append(agent.answers, resolves(t, &req))
	if err := f.do(t, action.Action{Type: "pr.fixConflicts", PR: prices}); err != nil {
		t.Fatal(err)
	}
	fixOf(t, f)
	if req.Model != "fable" || req.Effort != "high" {
		t.Errorf("the conflict was resolved with %q at %q", req.Model, req.Effort)
	}
}

// While the assistant resolves, the pull request says how many files and
// what stops it, and nothing of what the assistant says; stopped, it says
// so at once, with the way to ask again.
func TestARunningFixShowsItsFilesAndStops(t *testing.T) {
	f, agent, _, _ := ownConflict(t)
	started := make(chan struct{})
	agent.answers = append(agent.answers, func(ctx context.Context, _ runner.Request, _ func(string)) (runner.Result, error) {
		close(started)
		<-ctx.Done()
		return runner.Result{}, ctx.Err()
	})
	if err := f.do(t, action.Action{Type: "pr.fixConflicts", PR: prices}); err != nil {
		t.Fatal(err)
	}
	<-started
	pr := hosted(f.Facts(), prices)
	if pr.Fix == nil || !pr.Fix.Running || pr.Fix.Stop != "conflict:"+prices || len(pr.Fix.Files) != 1 || pr.Fix.Files[0] != "footer.txt" || pr.Fix.Ready || pr.Fix.Problem != "" {
		t.Fatalf("while it runs: %+v", pr.Fix)
	}
	if err := f.do(t, action.Action{Type: "assistant.stop", ID: pr.Fix.Stop}); err != nil {
		t.Fatal(err)
	}
	if fx := fixOf(t, f); fx.Ready || !strings.Contains(fx.Problem, "Stopped") {
		t.Fatalf("after Stop: %+v", fx)
	}
}
