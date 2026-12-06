// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
)

func shownList(pr *model.PullRequest) string {
	var out []string
	for _, c := range pr.Commits {
		out = append(out, fmt.Sprintf("%s %v", c.Title, c.Unpushed))
	}
	return strings.Join(out, "|")
}

// The page of a task's branch lists its commits as the task's folder holds
// them, the ones not pushed yet first, and says how many wait: before
// there is a pull request, after a push, and right after the assistant
// committed again.
func TestATasksPageListsTheCommitsNotPushedYet(t *testing.T) {
	f, agent, shop := working(t)
	readyTask(t, f, agent)

	// no pull request yet: every commit waits to be pushed
	pr := pull(f)
	if pr.ToPush != 1 || shownList(pr) != "round half up true" || pr.Commits[0].Hash == "" || pr.Commits[0].Time.IsZero() {
		t.Fatalf("a branch never pushed: %d to push, %+v", pr.ToPush, pr.Commits)
	}

	// the owner pushes it by hand, then the assistant commits once more
	remote := filepath.Join(t.TempDir(), "shop.git")
	git(t, shop, "init", "-q", "--bare", remote)
	git(t, shop, "remote", "add", "origin", remote)
	git(t, shop, "push", "-q", "origin", branch)
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	if pr := pull(f); pr.ToPush != 0 || shownList(pr) != "round half up false" {
		t.Errorf("after the push: %d to push, %s", pr.ToPush, shownList(pr))
	}
	agent.answers = append(agent.answers, commits(t, "half a cent below zero", built), said(minor), said(describe))
	do(t, f, action.Action{Type: "task.message", Task: taskKey, Text: "Negative amounts too."})
	pr = pull(f)
	if pr.ToPush != 1 || shownList(pr) != "half a cent below zero true|round half up false" {
		t.Errorf("after the assistant's commit: %d to push, %s", pr.ToPush, shownList(pr))
	}
}

// One of the owner's own pull requests, with no task: when the owner's
// checkout has its branch, the commits there not pushed yet are listed too.
func TestAnOwnPullRequestListsTheCommitsOfTheLocalBranch(t *testing.T) {
	f, _, shop := working(t)
	remote := filepath.Join(t.TempDir(), "shop.git")
	git(t, shop, "init", "-q", "--bare", remote)
	git(t, shop, "remote", "add", "origin", remote)
	git(t, shop, "push", "-q", "-u", "origin", "main")
	git(t, shop, "checkout", "-q", "-b", "footer-links")
	add := func(title string) {
		os.WriteFile(filepath.Join(shop, "tax.txt"), []byte(title+"\n"), 0o644)
		git(t, shop, "commit", "-q", "-am", title)
	}
	add("Link the footer")
	git(t, shop, "push", "-q", "-u", "origin", "footer-links")
	add("Fix the footer link")
	add("Test the footer link")
	git(t, shop, "fetch", "-q", "origin")

	r, ok := f.repository("shop")
	if !ok {
		t.Fatal("no repository named shop")
	}
	cs, n := shownCommits(f.ownCommits(r, "footer-links", "main"))
	if n != 2 || len(cs) != 3 || cs[0].Title != "Test the footer link" || !cs[0].Unpushed || cs[2].Unpushed {
		t.Errorf("%d to push: %+v", n, cs)
	}
	if cs, _ := shownCommits(f.ownCommits(r, "not-here", "main")); cs != nil {
		t.Errorf("a branch the checkout lacks: %+v", cs)
	}
}
