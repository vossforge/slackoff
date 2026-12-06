// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"slices"
	"strings"
	"testing"
)

func rulesOf(t *testing.T, req Request) (tools string, allowed, refused []string) {
	t.Helper()
	a := claudeCode{}.args(req)
	i, j, k := slices.Index(a, "--tools"), slices.Index(a, "--allowedTools"), slices.Index(a, "--disallowedTools")
	if i < 0 || j < 0 || k < 0 {
		t.Fatalf("the rules are missing: %q", a)
	}
	return a[i+1], rules(a[j+1]), rules(a[k+1])
}

// rules splits a list of rules at the spaces between them, not those
// inside a rule.
func rules(list string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range list {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ' ' && depth == 0:
			out = append(out, list[start:i])
			start = i + 1
		}
	}
	return append(out, list[start:])
}

func TestAReadOverARepositoryMayRunGitsReadingCommands(t *testing.T) {
	tools, allowed, refused := rulesOf(t, Request{Commands: GitReads})
	if tools != "Read,Grep,Glob,ToolSearch,Bash" {
		t.Errorf("tools: %q", tools)
	}
	for _, want := range []string{"Bash(git log:*)", "Bash(git show:*)", "Bash(git diff:*)", "Bash(git blame:*)", "Bash(git status:*)",
		"Bash(git rev-parse:*)", "Bash(git ls-files:*)", "Bash(git grep:*)", "Bash(git branch)", "Bash(git branch -a)", "Bash(git branch --show-current)"} {
		if !slices.Contains(allowed, want) {
			t.Errorf("%s is not allowed: %q", want, allowed)
		}
	}
	// Nothing that changes the repository, and git branch only in forms that list.
	for _, rule := range allowed {
		for _, no := range []string{"commit", "push", "checkout", "switch", "reset", "merge", "rebase", "stash", "config", "remote", "restore", "tag", "branch:*", "branch -d", "branch -D", "branch -m", "Bash(git:*)", "Bash(*)"} {
			if strings.Contains(rule, no) {
				t.Errorf("%s is allowed", rule)
			}
		}
	}
	// The options of those commands that write a file or start a program.
	for _, want := range []string{"Bash(git log --output*)", "Bash(git log * --output*)", "Bash(git diff * --output*)", "Bash(git show --output*)",
		"Bash(git grep -O*)", "Bash(git grep * -O*)", "Bash(git grep * --open-files-in-pager*)", "Bash(git push:*)", "Bash(gh pr create:*)"} {
		if !slices.Contains(refused, want) {
			t.Errorf("%s is not refused: %q", want, refused)
		}
	}
}

func TestOnlyGitsOwnCommandsBringItsRefusals(t *testing.T) {
	_, allowed, refused := rulesOf(t, Request{Commands: []string{"gcloud logging read"}})
	if !slices.Equal(allowed[len(allowed)-1:], []string{"Bash(gcloud logging read:*)"}) || slices.Contains(refused, "Bash(git grep -O*)") {
		t.Errorf("allowed %q, refused %q", allowed, refused)
	}
	// A run that writes has the shell anyway, and Codex its read-only sandbox.
	if a := (claudeCode{}).args(Request{Access: Write, Commands: GitReads}); strings.Contains(strings.Join(a, " "), "git log:*") {
		t.Errorf("a writing run got the reading rules: %q", a)
	}
	if a := (codex{}).args(Request{Commands: GitReads}); !slices.Contains(a, "read-only") {
		t.Errorf("Codex: %q", a)
	}
}
