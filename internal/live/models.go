// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
)

// choose is the model and effort for one run: by the job and its signs,
// fitted to what the agent's account last said about its limits and its
// models. What the owner named for the message wins. The note says, for
// the step line, why the model is a lower one.
func (l *Live) choose(engine string, work playbook.Job, s playbook.Signs, owner playbook.Choice) (playbook.Choice, string) {
	limits, _ := l.o.Store.Limits()
	return playbook.Choose(engine, work, s, owner, l.account(engine, limits))
}

// account is what the agent's account says about a model: how full the
// windows that count it are, and whether it turned the model down.
func (l *Live) account(engine string, limits []store.Limit) playbook.Account {
	now := l.o.Now()
	return playbook.Account{
		Used: func(m string) float64 {
			most := 0.0
			for _, x := range limits {
				if x.Engine != engine || !x.Resets.IsZero() && !x.Resets.After(now) {
					continue // another agent's, or the window started again since
				}
				if x.Scope == "" || strings.EqualFold(x.Scope, playbook.Name(m)) {
					most = max(most, x.Used)
				}
			}
			return most
		},
		Lacks: func(m string) bool {
			l.mu.Lock()
			defer l.mu.Unlock()
			return l.lacking[engine+"/"+m]
		},
	}
}

// lacks remembers that the agent's account turned a model down, until the
// app starts again.
func (l *Live) lacks(engine, m string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.lacking == nil {
		l.lacking = map[string]bool{}
	}
	l.lacking[engine+"/"+m] = true
}

// failedLast says the last run on a task failed or was refused.
func failedLast(t store.Task) bool {
	n := len(t.Steps)
	return t.Problem != "" || n > 0 && t.Steps[n-1].State == "failed"
}

// stepLine is what the agent says it is doing, with why the model is a
// lower one when it is.
func stepLine(step, note string) string {
	if note == "" || step == "" {
		return step
	}
	return step + " · " + note
}

// ownerLanguage is the language of the owner's last own message in a
// conversation; for a task the owner has not written in yet, the language
// of the task itself. Empty when its letters do not tell.
func (l *Live) ownerLanguage(scope string) string {
	turns, _ := l.o.Store.Turns(scope)
	for i := len(turns) - 1; i >= 0; i-- {
		if turns[i].Role == "owner" {
			return runner.Language(turns[i].Text)
		}
	}
	if key, ok := strings.CutPrefix(scope, taskPrefix); ok {
		if t, found, _ := l.o.Store.Task(key); found {
			return runner.Language(t.Title + "\n" + t.Text)
		}
	}
	return ""
}

// readCommands are the commands a read-only run may use besides reading
// files: git's reading commands when it works in a repository, so it looks
// at the history instead of saying it cannot.
func readCommands(j job) []string {
	if j.access == runner.Write || j.dir == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(j.dir, ".git")); err != nil {
		return nil
	}
	return runner.GitReads
}
