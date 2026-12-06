// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/repo"
)

// A task is built in a copy of its repository on this machine. The app
// makes that copy itself, of every repository picked on GitHub that has
// none here yet: when it is picked, and when the app finds one missing.
// The copy is writable and guarded (repo.Guard): its pre-push hook
// refuses the default branch, force and deletion, and only a task's build
// gets the token, for its own branch of that repository.

// copyState is the copying that runs, and how the last one went.
type copyState struct {
	running string          // the repository being copied, owner/name
	note    string          // why the last copy failed; empty when it did not
	tried   map[string]bool // what was tried in this run of the app, so a failure is not retried on its own
}

// copyDir is where copies are made: the folder named with -repos when it
// holds repositories, otherwise the app's own folder for them.
func (l *Live) copyDir() string {
	if d := l.reposDir(); d != "" {
		if _, err := os.Stat(filepath.Join(d, ".git")); err != nil {
			return d
		}
	}
	return l.o.CopiesDir
}

// missingCopies lists the repositories picked on GitHub that have no copy
// on this machine, by owner/name in lower case.
func (l *Live) missingCopies() []string {
	have := map[string]bool{}
	for _, r := range l.repositories() {
		if r.GitHub != "" {
			have[strings.ToLower(r.GitHub)] = true
		}
	}
	var out []string
	for _, id := range workingIDs(l.picks().Repos) {
		if !have[id] && repo.ValidGitHub(id) {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// copyFacts says whether a copy is being made, or why the last one failed.
// Asked, again: a copy that is missing and was not tried yet is started.
func (l *Live) copyFacts(in *Inputs) {
	if !in.GitHub || l.copyDir() == "" {
		return
	}
	l.getCopies(false)
	l.mu.Lock()
	in.Copying, in.CopyNote = l.copies.running != "", l.copies.note
	l.mu.Unlock()
}

// getCopies starts copying, in the background, the picked repositories
// that have none here. again: the owner asked, so what failed is tried again.
func (l *Live) getCopies(again bool) error {
	dir := l.copyDir()
	if dir == "" {
		return refuse("there is no folder for copies of repositories")
	}
	missing := l.missingCopies()
	l.mu.Lock()
	if l.copies.tried == nil || again {
		l.copies.tried = map[string]bool{}
	}
	if again {
		l.copies.note = ""
	}
	var todo []string
	for _, id := range missing {
		if !l.copies.tried[id] {
			todo = append(todo, id)
		}
	}
	if l.copies.running != "" || len(todo) == 0 {
		l.mu.Unlock()
		return nil
	}
	for _, id := range todo {
		l.copies.tried[id] = true
	}
	l.copies.running = todo[0]
	l.mu.Unlock()
	go l.copyAll(dir, todo)
	return nil
}

func (l *Live) copyAll(dir string, todo []string) {
	note := ""
	if err := os.MkdirAll(dir, 0o700); err != nil {
		note = "The folder for copies can't be made"
		todo = nil
	}
	token, _, _ := l.token(githubID)
	for _, id := range todo {
		l.mu.Lock()
		l.copies.running = id
		l.mu.Unlock()
		l.changed()
		if _, err := l.o.Copy(context.Background(), dir, id, token); err != nil {
			note = "Could not get a copy of " + id
		}
		l.mu.Lock()
		l.reposAt = time.Time{} // look for the new copy at once
		l.mu.Unlock()
	}
	l.mu.Lock()
	l.copies.running, l.copies.note = "", note
	l.mu.Unlock()
	l.changed()
}
