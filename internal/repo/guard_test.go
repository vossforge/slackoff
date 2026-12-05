// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package repo

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// guarded makes a remote whose default branch is trunk, and a guarded copy
// of it, as CopyGitHub leaves one.
func guarded(t *testing.T) (copyDir, remote string) {
	t.Helper()
	root := t.TempDir()
	remote = filepath.Join(root, "origin.git")
	run(t, root, "init", "--quiet", "--bare", "-b", "trunk", remote)
	seed := filepath.Join(root, "seed")
	run(t, root, "init", "--quiet", "-b", "trunk", seed)
	write(t, seed, "cart.txt", "total\n")
	run(t, seed, "add", "cart.txt")
	run(t, seed, "commit", "--quiet", "-m", "start")
	run(t, seed, "push", "--quiet", remote, "trunk")
	copyDir = filepath.Join(root, "shop")
	run(t, root, "clone", "--quiet", remote, copyDir)
	if err := Guard(copyDir, "trunk"); err != nil {
		t.Fatal(err)
	}
	return copyDir, remote
}

// push runs git push in dir and says whether it went through.
func push(t *testing.T, dir string, env []string, args ...string) (bool, string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"push", "--quiet"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

func commit(t *testing.T, dir, text string) {
	t.Helper()
	write(t, dir, "cart.txt", text)
	run(t, dir, "commit", "--quiet", "-am", text)
}

func TestACopyIsNeverPushedToItsDefaultBranch(t *testing.T) {
	dir, remote := guarded(t)
	if !IsCopy(dir) {
		t.Fatal("a guarded copy is not known as one")
	}
	run(t, dir, "checkout", "--quiet", "-b", "agent/a-1-cart")
	commit(t, dir, "total with tax\n")

	refused := map[string][]string{
		"the default branch":                     {"origin", "HEAD:trunk"},
		"the default branch by its full name":    {"origin", "HEAD:refs/heads/trunk"},
		"main":                                   {"origin", "HEAD:main"},
		"master":                                 {"origin", "agent/a-1-cart:master"},
		"a tag":                                  {"origin", "HEAD:refs/tags/v1"},
		"the default branch, with a forced push": {"--force", "origin", "HEAD:trunk"},
		"the default branch, without a remote's name": {remote, "HEAD:trunk"},
	}
	for what, args := range refused {
		if ok, out := push(t, dir, nil, args...); ok {
			t.Errorf("pushed to %s", what)
		} else if !strings.Contains(out, "SlackOff:") {
			t.Errorf("%s: refused, but not by the guard: %s", what, out)
		}
	}
	if got := run(t, remote, "rev-parse", "trunk"); got == run(t, dir, "rev-parse", "HEAD") {
		t.Fatal("the default branch moved")
	}

	// its own branch goes through
	if ok, out := push(t, dir, []string{PushVar + "=agent/a-1-cart"}, "origin", "agent/a-1-cart"); !ok {
		t.Fatalf("the agent's own branch is refused: %s", out)
	}
	// another branch, in a run that may push its own only
	if ok, _ := push(t, dir, []string{PushVar + "=agent/a-1-cart"}, "origin", "HEAD:agent/b-2-other"); ok {
		t.Error("a run pushed a branch that is not its own")
	}
	// rewritten and forced
	run(t, dir, "commit", "--quiet", "--amend", "-m", "rewritten")
	for _, args := range [][]string{{"--force", "origin", "agent/a-1-cart"}, {"origin", "+agent/a-1-cart"}, {"--force-with-lease", "origin", "agent/a-1-cart"}} {
		if ok, _ := push(t, dir, nil, args...); ok {
			t.Errorf("a forced push went through: %v", args)
		}
	}
	// deleted
	if ok, _ := push(t, dir, nil, "origin", ":agent/a-1-cart"); ok {
		t.Error("a branch was deleted")
	}
	if ok, _ := push(t, dir, nil, "origin", "--delete", "agent/a-1-cart"); ok {
		t.Error("a branch was deleted with --delete")
	}
}

// When the default branch is another one on GitHub by now, that one is
// refused too, whatever name the copy was made with.
func TestTheDefaultBranchUnderAnotherNameIsRefused(t *testing.T) {
	dir, remote := guarded(t)
	run(t, remote, "branch", "develop", "trunk")
	run(t, remote, "symbolic-ref", "HEAD", "refs/heads/develop")
	run(t, dir, "fetch", "--quiet", "origin")
	run(t, dir, "remote", "set-head", "origin", "--auto")
	run(t, dir, "checkout", "--quiet", "-b", "agent/a-1-cart", "origin/develop")
	commit(t, dir, "on develop\n")
	if ok, _ := push(t, dir, nil, "origin", "HEAD:develop"); ok {
		t.Error("pushed to the default branch under its new name")
	}
	if ok, out := push(t, dir, nil, "origin", "agent/a-1-cart"); !ok {
		t.Errorf("the agent's own branch is refused: %s", out)
	}
}

// A task's folder is a worktree of the copy: the guard holds there too.
func TestTheGuardHoldsInATasksFolder(t *testing.T) {
	dir, _ := guarded(t)
	folder := filepath.Join(t.TempDir(), "A-1")
	run(t, dir, "worktree", "add", "--quiet", "-b", "agent/a-1-cart", folder, "trunk")
	commit(t, folder, "total with tax\n")
	if ok, _ := push(t, folder, nil, "origin", "HEAD:trunk"); ok {
		t.Error("pushed to the default branch from a task's folder")
	}
	if ok, out := push(t, folder, nil, "origin", "agent/a-1-cart"); !ok {
		t.Errorf("the task's branch is refused from its folder: %s", out)
	}
}

func TestATokenIsHandedForOneRepositoryOnly(t *testing.T) {
	env := strings.Join(PushEnv("example-org/shop", "tok", "agent/a-1-cart"), "\n")
	for _, must := range []string{PushVar + "=agent/a-1-cart", "http.https://github.com/example-org/shop.git.extraHeader", "http.https://github.com/example-org/shop.extraHeader",
		"Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:tok"))} {
		if !strings.Contains(env, must) {
			t.Errorf("missing %q in %s", must, env)
		}
	}
	if strings.Contains(env, "http.https://github.com/.extraHeader") {
		t.Error("the token is handed for every repository on GitHub")
	}
	if strings.Contains(strings.Join(PushEnv("example-org/shop", "", "agent/a-1-cart"), " "), "GIT_CONFIG") {
		t.Error("an empty token is handed")
	}
	if Guard(t.TempDir(), "trunk; rm") == nil {
		t.Error("a default branch that is not a plain name is written into the hook's config")
	}
}
