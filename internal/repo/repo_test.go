// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package repo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// run is git as a person would use it in a test repository.
func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Tester", "-c", "user.email=tester@localhost", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// shop is a folder with one repository named shop that has one commit.
func shop(t *testing.T) (root string, r Repo) {
	t.Helper()
	root = t.TempDir()
	dir := filepath.Join(root, "shop")
	os.Mkdir(dir, 0o755)
	run(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "tax.txt", "rate 20\n")
	run(t, dir, "add", "tax.txt")
	run(t, dir, "commit", "-q", "-m", "start")
	found := Find(root)
	if len(found) != 1 {
		t.Fatalf("found %+v", found)
	}
	return root, found[0]
}

func TestRepositoriesAreFoundByTheirFolders(t *testing.T) {
	root, r := shop(t)
	os.Mkdir(filepath.Join(root, "notes"), 0o755) // not a repository
	os.Mkdir(filepath.Join(root, ".hidden"), 0o755)
	if r.Name != "shop" || r.DefaultBranch != "main" || r.Dir != filepath.Join(root, "shop") {
		t.Errorf("the repository is %+v", r)
	}
	if one := Find(r.Dir); len(one) != 1 || one[0].Name != "shop" {
		t.Errorf("a repository named itself is found as %+v", one)
	}
	if none := Find(filepath.Join(root, "notes")); len(none) != 0 {
		t.Errorf("found %+v in a folder without repositories", none)
	}
	if Find("") != nil {
		t.Error("no folder, no repositories")
	}
}

func TestBranchNamesAreReadableAndSafe(t *testing.T) {
	for title, want := range map[string]string{
		"Round the tax":                 "agent/t-1-round-the-tax",
		"  Fix: 2 bugs (again)!  ":      "agent/t-1-fix-2-bugs-again",
		"../../etc; rm -rf ~":           "agent/t-1-etc-rm-rf",
		"":                              "agent/t-1",
		"…":                             "agent/t-1",
		strings.Repeat("very long ", 9): "agent/t-1-very-long-very-long-very-long-very-long",
	} {
		if got := Branch("T-1", title); got != want {
			t.Errorf("the branch for %q is %q, want %q", title, got, want)
		}
	}
}

func TestATaskGetsItsOwnFolderAndBranch(t *testing.T) {
	root, r := shop(t)
	path := filepath.Join(root, "tasks", "T-1")
	if err := r.Worktree(path, "agent/t-1-round", "main"); err != nil {
		t.Fatal(err)
	}
	if err := r.Worktree(path, "agent/t-1-round", "main"); err != nil {
		t.Errorf("continuing in the same folder: %v", err)
	}
	if got := run(t, r.Dir, "branch", "--show-current"); got != "main" {
		t.Errorf("the owner's own checkout moved to %q", got)
	}

	s, err := Look(path, "main")
	if err != nil || s.Ahead != 0 || s.Dirty || s.Tip == "" {
		t.Fatalf("a fresh folder looks like %+v, %v", s, err)
	}
	write(t, path, "tax.txt", "rate 20\nround half up\n")
	if s, _ = Look(path, "main"); !s.Dirty || s.Ahead != 0 {
		t.Errorf("with an unsaved change: %+v", s)
	}
	run(t, path, "commit", "-q", "-am", "round half up")
	s, _ = Look(path, "main")
	if s.Dirty || s.Ahead != 1 {
		t.Errorf("after a commit: %+v", s)
	}
	diff, err := Diff(path, "main")
	if err != nil || !strings.Contains(diff, "+round half up") || !strings.Contains(diff, "tax.txt") {
		t.Errorf("the diff: %q, %v", diff, err)
	}

	if r.Published("agent/t-1-round", s.Tip) {
		t.Error("nothing was pushed, yet it counts as published")
	}
	run(t, r.Dir, "update-ref", "refs/remotes/origin/agent/t-1-round", s.Tip) // what a push leaves behind
	if !r.Published("agent/t-1-round", s.Tip) {
		t.Error("the pushed commit does not count as published")
	}
	if r.Published("agent/t-1-round", "") {
		t.Error("no commit is never published")
	}
}

func TestOnlyAgentBranchesAndKnownBasesAreUsed(t *testing.T) {
	root, r := shop(t)
	for branch, base := range map[string]string{"main": "main", "agent/a b": "main", "agent/a..b": "main", "agent/t-2": "nowhere"} {
		if err := r.Worktree(filepath.Join(root, "tasks", "x"), branch, base); err == nil {
			t.Errorf("a folder was made for the branch %q from %q", branch, base)
		}
	}
	other := filepath.Join(root, "tasks", "T-3")
	if err := r.Worktree(other, "agent/t-3", "main"); err != nil {
		t.Fatal(err)
	}
	if err := r.Worktree(other, "agent/t-4", "main"); err == nil {
		t.Error("a folder that holds another task's branch was reused")
	}
	if err := r.Worktree(filepath.Join("tasks", "T-5"), "agent/t-5", "main"); err == nil {
		t.Error("a folder without a full path was accepted: git would make it inside the repository")
	}
}

func TestWhereOriginPointsIsReadInEveryFormGitWrites(t *testing.T) {
	const lab = "gitlab.example.com" // written apart from the name before it, as an address of git is not an e-mail
	for address, want := range map[string][2]string{
		"https://gitlab.example.com/example-group/tools/shop.git":     {lab, "example-group/tools/shop"},
		"git@" + "GitLab.Example.com:example-group/shop.git":          {lab, "example-group/shop"},
		"ssh://git@" + lab + ":2222/example-group/shop":               {lab, "example-group/shop"},
		"https://somebody:a-password@" + lab + "/example-group/shop/": {lab, "example-group/shop"},
		"https://github.com/example-org/shop.git":                     {"github.com", "example-org/shop"},
		"/srv/git/shop.git":                                      {},
		"https://gitlab.example.com/shop.git":                    {},
		"https://gitlab.example.com/example-group/shop?ref=main": {},
		"": {},
	} {
		if host, path := Origin(address); host != want[0] || path != want[1] {
			t.Errorf("Origin(%q) = %q, %q, want %q, %q", address, host, path, want[0], want[1])
		}
	}
}

func TestATasksFolderAndBranchAreTakenAwayAgain(t *testing.T) {
	root, r := shop(t)
	path := filepath.Join(root, "tasks", "T-1")
	if err := r.Worktree(path, "agent/t-1-round", "main"); err != nil {
		t.Fatal(err)
	}
	write(t, path, "tax.txt", "rate 20\nnot saved\n")

	// Only what was made for a task is ever removed.
	for name, err := range map[string]error{
		"the owner's branch":   r.Remove(path, "main"),
		"a path of its own":    r.Remove("tasks/T-1", "agent/t-1-round"),
		"another branch there": r.Remove(path, "agent/t-2-other"),
		"the owner's checkout": r.Remove(r.Dir, "agent/t-1-round"),
	} {
		if err == nil {
			t.Errorf("%s was removed", name)
		}
	}
	if _, err := os.Stat(filepath.Join(path, "tax.txt")); err != nil {
		t.Fatalf("the folder suffered: %v", err)
	}

	if err := r.Remove(path, "agent/t-1-round"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("the folder is still there")
	}
	if out := run(t, r.Dir, "branch", "--list", "agent/*"); out != "" {
		t.Errorf("the branch is still there: %q", out)
	}
	if got := run(t, r.Dir, "branch", "--show-current"); got != "main" || !strings.Contains(run(t, r.Dir, "log", "--oneline"), "start") {
		t.Errorf("the owner's own checkout changed: %q", got)
	}

	// A folder somebody deleted by hand: git forgets it and the branch goes.
	if err := r.Worktree(path, "agent/t-1-round", "main"); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(path)
	if err := r.Remove(path, "agent/t-1-round"); err != nil {
		t.Fatal(err)
	}
	if out := run(t, r.Dir, "branch", "--list", "agent/*"); out != "" {
		t.Errorf("the branch of a deleted folder is still there: %q", out)
	}
	if err := r.Remove(path, "agent/t-1-round"); err != nil {
		t.Errorf("removing what is gone: %v", err)
	}
}

func TestAFolderSaysWhenItWasLastActive(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	r := Repo{Dir: dir}
	if !r.Active().IsZero() {
		t.Error("a folder with no commit was active")
	}
	write(t, dir, "a.txt", "a")
	run(t, dir, "add", "a.txt")
	cmd := exec.Command("git", "-c", "user.name=Tester", "-c", "user.email=tester@localhost", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "a")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2026-02-03T04:05:06Z", "GIT_AUTHOR_DATE=2026-02-03T04:05:06Z")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if got := r.Active(); !got.Equal(time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)) {
		t.Errorf("active %v", got)
	}
}

func TestABranchListsItsCommitsNotPushedYetFirst(t *testing.T) {
	_, r := shop(t)
	remote := filepath.Join(t.TempDir(), "shop.git")
	run(t, r.Dir, "init", "-q", "--bare", remote)
	run(t, r.Dir, "remote", "add", "origin", remote)
	run(t, r.Dir, "push", "-q", "origin", "main")
	run(t, r.Dir, "checkout", "-q", "-b", "agent/gift-cards")
	commit := func(title string) {
		write(t, r.Dir, "tax.txt", title+"\n")
		run(t, r.Dir, "commit", "-q", "-am", title)
	}

	// never pushed: every commit is to push, newest first
	commit("Add gift cards")
	commit("Test gift cards")
	cs, err := Commits(r.Dir, "agent/gift-cards", "main")
	if err != nil || len(cs) != 2 || cs[0].Title != "Test gift cards" || cs[0].Pushed || cs[1].Pushed || len(cs[0].Hash) < 7 || cs[0].Time.IsZero() {
		t.Fatalf("a branch never pushed: %v %+v", err, cs)
	}

	// pushed with an upstream, then two more: those two first
	run(t, r.Dir, "push", "-q", "-u", "origin", "agent/gift-cards")
	commit("Round the balance")
	commit("Show the balance")
	cs, _ = Commits(r.Dir, "agent/gift-cards", "main")
	var got []string
	for _, c := range cs {
		got = append(got, fmt.Sprintf("%s %v", c.Title, c.Pushed))
	}
	if want := "Show the balance false|Round the balance false|Test gift cards true|Add gift cards true"; strings.Join(got, "|") != want {
		t.Errorf("after a push:\n%s\nwant\n%s", strings.Join(got, "|"), want)
	}

	// no upstream set, but origin has the branch of that name (a task's folder pushed by hand)
	run(t, r.Dir, "branch", "-q", "--unset-upstream")
	if cs, _ := Commits(r.Dir, "agent/gift-cards", "main"); len(cs) != 4 || cs[0].Pushed || !cs[2].Pushed {
		t.Errorf("by origin's branch: %+v", cs)
	}

	// what a page could pass that is not a branch is refused
	for _, bad := range [][2]string{{"--all", "main"}, {"agent/gift-cards", "--all"}, {"agent/gift-cards", ""}} {
		if _, err := Commits(r.Dir, bad[0], bad[1]); err == nil {
			t.Errorf("%q read", bad)
		}
	}
}
