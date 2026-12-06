// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import "strings"

// GitReads are git's commands that only read, which a read-only run over a
// repository may use: a question about why something changed is answered
// from the history, not with "I cannot tell without running git". Nothing
// that commits, pushes, checks out, resets, merges, rebases, stashes or
// changes the configuration or the remotes is among them.
//
// Claude Code matches each part of a chained command on its own ("git log;
// rm" or "git log && rm" needs rm allowed too), so a prefix rule does not
// open the shell. What is left are the options of these commands that
// write or start a program, refused by name below, and git branch, which
// can also delete: only its forms that list are allowed.
var GitReads = []string{"git log", "git show", "git diff", "git blame", "git status", "git branch", "git rev-parse", "git ls-files", "git grep"}

// branchLists are the forms of git branch that only list, allowed exactly.
var branchLists = []string{"git branch", "git branch -a", "git branch -r", "git branch -v", "git branch -vv", "git branch -av", "git branch --list", "git branch --show-current"}

// gitWrites are the options of the reading commands that write a file or
// start a program, whatever comes before them.
func gitWrites() []string {
	var out []string
	for _, c := range []string{"git log", "git show", "git diff"} {
		out = append(out, "Bash("+c+" --output*)", "Bash("+c+" * --output*)")
	}
	for _, o := range []string{"-O", "--open-files-in-pager"} {
		out = append(out, "Bash(git grep "+o+"*)", "Bash(git grep * "+o+"*)")
	}
	return out
}

// commandRules are the rules that allow a read-only run's commands, and
// those that refuse what they must not do.
func commandRules(commands []string) (allowed, refused []string) {
	git := false
	for _, c := range commands {
		if c == "git branch" {
			for _, form := range branchLists {
				allowed = append(allowed, "Bash("+form+")")
			}
		} else {
			allowed = append(allowed, "Bash("+c+":*)")
		}
		git = git || strings.HasPrefix(c, "git ")
	}
	if git {
		refused = gitWrites()
	}
	return allowed, refused
}
