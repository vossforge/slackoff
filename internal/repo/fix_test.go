// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package repo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// conflicted makes a code host's repository (a bare one here) whose branch
// mia/footer conflicts with trunk, and the owner's own clone of it.
func conflicted(t *testing.T) (r Repo, remote string) {
	t.Helper()
	root := t.TempDir()
	remote = filepath.Join(root, "web.git")
	run(t, root, "init", "--quiet", "--bare", "-b", "trunk", remote)
	seed := filepath.Join(root, "seed")
	run(t, root, "init", "--quiet", "-b", "trunk", seed)
	write(t, seed, "footer.txt", "links: home\n")
	write(t, seed, "other.txt", "same\n")
	run(t, seed, "add", ".")
	run(t, seed, "commit", "--quiet", "-m", "start")
	run(t, seed, "checkout", "--quiet", "-b", "mia/footer")
	write(t, seed, "footer.txt", "links: home, about\n")
	run(t, seed, "commit", "--quiet", "-am", "about link")
	run(t, seed, "checkout", "--quiet", "trunk")
	write(t, seed, "footer.txt", "links: home, help\n")
	run(t, seed, "commit", "--quiet", "-am", "help link")
	run(t, seed, "push", "--quiet", remote, "trunk", "mia/footer")
	dir := filepath.Join(root, "web")
	run(t, root, "clone", "--quiet", remote, dir)
	return Repo{Name: "web", Dir: dir, DefaultBranch: "trunk"}, remote
}

// resolved fetches the pull request, merges trunk into it in a fix folder,
// resolves the conflict as an agent would and returns the folder and merge.
func resolved(t *testing.T, r Repo, remote string) (dir, tip string) {
	t.Helper()
	head, base, err := r.FetchFix("lantern/web#7", Remote{URL: remote}, "mia/footer", "trunk")
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(t.TempDir(), "fix-web-7")
	if err := r.FixFolder(dir, head); err != nil {
		t.Fatal(err)
	}
	files, err := StartMerge(dir, base, "Merge trunk")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != "footer.txt" {
		t.Fatalf("the files in conflict are %v", files)
	}
	if _, err := Merged(dir, head, base); err == nil {
		t.Fatal("a merge still in conflict counts as done")
	}
	write(t, dir, "footer.txt", "links: home, about, help\n")
	run(t, dir, "add", "footer.txt")
	run(t, dir, "commit", "--quiet", "--no-edit")
	tip, err = Merged(dir, head, base)
	if err != nil {
		t.Fatal(err)
	}
	diff, err := FixDiff(dir, head, files)
	if err != nil || !strings.Contains(diff, "+links: home, about, help") {
		t.Fatalf("the fix's diff: %v\n%s", err, diff)
	}
	return dir, tip
}

func TestAFixPushesOnlyThePullRequestsHeadBranch(t *testing.T) {
	r, remote := conflicted(t)
	trunk := run(t, remote, "rev-parse", "trunk")
	branches := run(t, r.Dir, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes")
	dir, tip := resolved(t, r, remote)

	if err := PushFix(dir, Remote{URL: remote}, tip, "mia/footer"); err != nil {
		t.Fatal(err)
	}
	if got := run(t, remote, "rev-parse", "mia/footer"); got != tip {
		t.Fatalf("the head branch is at %s, not the fix %s", got, tip)
	}
	if got := run(t, remote, "rev-parse", "trunk"); got != trunk {
		t.Fatal("the base branch moved")
	}
	if got := run(t, remote, "for-each-ref", "--format=%(refname)"); got != "refs/heads/mia/footer\nrefs/heads/trunk" {
		t.Fatalf("the code host has other refs now: %s", got)
	}
	if got := run(t, r.Dir, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes"); got != branches {
		t.Fatalf("the owner's own branches changed:\n%s", got)
	}
	if err := r.RemoveFix(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("the fix's folder is still there")
	}
}

func TestAFixIsNeverForced(t *testing.T) {
	r, remote := conflicted(t)
	dir, tip := resolved(t, r, remote)
	before := run(t, remote, "rev-parse", "mia/footer")

	// the base's commit is behind the head: pushing it would rewind the branch
	base := run(t, dir, "rev-parse", "HEAD^2")
	if err := PushFix(dir, Remote{URL: remote}, base, "mia/footer"); err == nil {
		t.Fatal("a push that is no fast-forward went through")
	}
	if got := run(t, remote, "rev-parse", "mia/footer"); got != before {
		t.Fatal("the head branch was overwritten")
	}
	for _, name := range []string{"+mia/footer", "-f", "mia/footer:trunk", "a..b", "", "mia/footer.lock", "refs/heads/x y"} {
		if err := PushFix(dir, Remote{URL: remote}, tip, name); err == nil {
			t.Errorf("pushed to %q", name)
		}
	}
	if err := PushFix(dir, Remote{URL: remote}, "HEAD", "mia/footer"); err == nil {
		t.Error("pushed something other than a commit")
	}
}

func TestARefusedPushSaysWhyInOneLine(t *testing.T) {
	r, remote := conflicted(t)
	dir, tip := resolved(t, r, remote)
	hook := "#!/bin/sh\necho 'Permission to lantern/web.git denied to mia-example.' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(remote, "hooks", "pre-receive"), []byte(hook), 0o700); err != nil {
		t.Fatal(err)
	}
	err := PushFix(dir, Remote{URL: remote}, tip, "mia/footer")
	if err == nil {
		t.Fatal("the refused push went through")
	}
	if msg := err.Error(); strings.Contains(msg, "\n") || msg != "Permission to lantern/web.git denied to mia-example." {
		t.Fatalf("the refusal says %q", msg)
	}
}

func TestAMergeWithoutConflictsIsCommittedAtOnce(t *testing.T) {
	r, remote := conflicted(t)
	_, base, err := r.FetchFix("lantern/web#8", Remote{URL: remote}, "mia/footer", "trunk")
	if err != nil {
		t.Fatal(err)
	}
	old := run(t, r.Dir, "rev-parse", base+"~1")
	dir := filepath.Join(t.TempDir(), "fix")
	if err := r.FixFolder(dir, old); err != nil {
		t.Fatal(err)
	}
	files, err := StartMerge(dir, base, "Merge trunk")
	if err != nil || len(files) != 0 {
		t.Fatalf("%v %v", files, err)
	}
	if _, err := Merged(dir, old, base); err != nil {
		t.Fatal(err)
	}
	if err := r.FixFolder(dir, base); err != nil { // an earlier fix's folder is replaced
		t.Fatal(err)
	}
	if got := run(t, dir, "rev-parse", "HEAD"); got != base {
		t.Fatal("the folder was not made anew")
	}
}
