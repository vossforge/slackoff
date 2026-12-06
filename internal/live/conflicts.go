// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/gitlab"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/repo"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
)

// A merge conflict on one of the owner's own pull requests, one no task
// holds. The assistant fixes it in a folder of its own: the pull request's
// head as the code host has it, with the fresh base merged in, conflicts
// resolved and the tests it touched run. It pushes nothing. The owner sees
// what it did and presses for the push, which goes out under their name: the
// merge, as the pull request's own head branch, never forced, never the
// base. A pull request a task holds is the task's assistant's to fix.

const (
	metaConflictFixes = "conflictFixes"
	scopeConflict     = "conflict:"
	// maxFixDiff is how much of the fix's diff is kept to show.
	maxFixDiff = 64 << 10
	// maxConflictFixes is how many fixes are remembered; the oldest go.
	maxConflictFixes = 50
	// pushedFor is how long a pushed fix waits for the code host to look
	// at the pull request again; a conflict it still sees after that is a
	// new one, with its button.
	pushedFor = time.Hour
	// taskFixFor is how long what came of a task's fix is shown; after
	// that the conflict is asked about afresh.
	taskFixFor = 24 * time.Hour
)

// conflictFix is what is kept about one fix.
type conflictFix struct {
	PR       string     `json:"pr"`
	Repo     string     `json:"repo"` // the folder's name on this machine
	Head     string     `json:"head"`
	Base     string     `json:"base"`
	HeadTip  string     `json:"headTip,omitempty"`
	BaseTip  string     `json:"baseTip,omitempty"`
	Folder   string     `json:"folder,omitempty"`
	Asked    time.Time  `json:"asked"`
	Files    []string   `json:"files,omitempty"`
	Tests    string     `json:"tests,omitempty"`
	Diff     string     `json:"diff,omitempty"`
	Tip      string     `json:"tip,omitempty"` // the merge, once it is done
	Problem  string     `json:"problem,omitempty"`
	Pushed   *time.Time `json:"pushed,omitempty"`
	PushNote string     `json:"pushNote,omitempty"`
}

func (l *Live) conflictFixes() map[string]conflictFix {
	out := map[string]conflictFix{}
	if text, ok, _ := l.o.Store.Meta(metaConflictFixes); ok {
		_ = json.Unmarshal([]byte(text), &out)
	}
	return out
}

// keepFix changes what is kept about one fix, one change at a time.
func (l *Live) keepFix(id string, change func(*conflictFix)) error {
	l.nmu.Lock()
	defer l.nmu.Unlock()
	all := l.conflictFixes()
	fx := all[id]
	change(&fx)
	all[id] = fx
	for len(all) > maxConflictFixes {
		oldest := ""
		for k, v := range all {
			if oldest == "" || v.Asked.Before(all[oldest].Asked) {
				oldest = k
			}
		}
		delete(all, oldest)
	}
	data, err := json.Marshal(all)
	if err == nil {
		err = l.o.Store.SetMeta(metaConflictFixes, string(data))
	}
	if err != nil {
		return refuse("the fix could not be saved")
	}
	return nil
}

// fixRemote is where a pull request's repository lives on its code host,
// and the token for it; tests point it at a folder.
var fixRemote = func(siteID, gitlabHost, name, token string) repo.Remote {
	if siteID == gitlabID {
		url := "https://" + gitlabHost + "/" + name + ".git"
		return repo.Remote{URL: url, Env: repo.HostEnv("oauth2", token, url)}
	}
	url := "https://github.com/" + name + ".git"
	return repo.Remote{URL: url, Env: repo.HostEnv("x-access-token", token, url)}
}

func (l *Live) remoteFor(at found, token string) repo.Remote {
	return fixRemote(at.site.id, gitlab.Host(l.gitlabAddress()), at.pull.Repo, token)
}

// fixable says why the app does not touch a pull request's head branch, or
// nothing when it may.
func fixable(p host.Pull) string {
	switch {
	case !repo.ValidBranch(p.Head) || !repo.ValidBranch(p.Base):
		return "its branch names are not ones the app pushes to"
	case p.Head == p.Base || p.Head == p.DefaultBranch || p.Head == "main" || p.Head == "master":
		return p.Head + " is a default branch; the app never pushes there"
	}
	return ""
}

// localRepo finds the owner's checkout of a pull request's repository.
func (l *Live) localRepo(at found) (repo.Repo, bool) {
	for name, there := range l.hostedRepos(at.site) {
		if there == strings.ToLower(at.pull.Repo) {
			return l.repository(name)
		}
	}
	return repo.Repo{}, false
}

var fixFolderName = regexp.MustCompile(`[^A-Za-z0-9]+`)

// fixPull has the assistant fix the merge conflict of one of the owner's
// pull requests.
func (l *Live) fixPull(a action.Action) error {
	if t, ok := l.taskOf(a.PR); ok {
		return l.fixConflicts(action.Action{Type: "task.fixConflicts", Task: t.Key})
	}
	at, err := l.ownPull(a.PR)
	if err != nil {
		return err
	}
	if t, ok := l.taskPulls(at.site)[pullKey(at.pull)]; ok {
		return l.fixConflicts(action.Action{Type: "task.fixConflicts", Task: t.Key})
	}
	p, scope := at.pull, scopeConflict+a.PR
	if !p.Conflict {
		return refuse("It no longer conflicts with %s", p.Base)
	}
	if why := fixable(p); why != "" {
		return refuse("It cannot be fixed here: %s", why)
	}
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
	// A merge is a change made with nobody watching, where a wrong choice
	// loses someone's work: it gets the strongest model, like a change to
	// the app, unless the owner named one.
	use, note := l.choose(engine.ID, playbook.Change, playbook.Signs{}, playbook.Choice{Model: name, Effort: effortFor(engine.ID, a.Effort)})
	folder := filepath.Join(l.o.TasksDir, "fix-"+strings.Trim(fixFolderName.ReplaceAllString(strings.ToLower(a.PR), "-"), "-"))
	j := job{scope: scope, engine: engine, program: program, kind: playbook.Task, dir: folder, access: runner.Write, work: playbook.Change,
		rules: rules, model: use.Model, effort: use.Effort, note: note, owned: name != ""} // no push, no token: the run pushes nothing

	ctx, tk, err := l.begin(scope, "Fetching "+p.Head+" and "+p.Base)
	if err != nil {
		return refuse("The assistant is fixing this conflict already")
	}
	tk.title = "the conflict of " + a.PR
	now := l.o.Now().UTC()
	if err := l.keepFix(a.PR, func(fx *conflictFix) {
		*fx = conflictFix{PR: a.PR, Repo: r.Name, Head: p.Head, Base: p.Base, Folder: folder, Asked: now}
	}); err != nil {
		l.done(scope, tk)
		return err
	}
	remote := l.remoteFor(at, token)
	l.changed()
	go func() {
		defer l.changed()
		defer l.done(scope, tk)
		fx, problem := l.mergeFix(ctx, tk, j, r, remote, conflictFix{PR: a.PR, Head: p.Head, Base: p.Base, Folder: folder, Asked: now})
		if ctx.Err() != nil {
			problem = "Stopped before the conflict was fixed."
		}
		_ = l.keepFix(a.PR, func(kept *conflictFix) {
			if kept.Asked != now { // asked again since
				return
			}
			kept.HeadTip, kept.BaseTip, kept.Files, kept.Tests, kept.Diff, kept.Tip, kept.Problem = fx.HeadTip, fx.BaseTip, fx.Files, fx.Tests, fx.Diff, fx.Tip, problem
			if problem != "" {
				kept.Tip = ""
			}
		})
	}()
	return nil
}

const mergeFixRequest = `This folder holds the branch %s of a pull request, with %s being merged into it. Git stopped at merge conflicts in these files:
%s
Resolve every conflict so that both sides' intent is kept: what the pull request changes, and what changed on %s since. Then run the tests of the code you touched, if the project has any. Commit the merge with "git commit --no-edit". Do not start another merge, do not rebase, reset or amend, and do not push: the owner looks at the result first.
End your answer with one line: "Tests: passed", "Tests: failed" or "Tests: none".`

var fixTestsLine = regexp.MustCompile(`(?im)^\W*tests:\W*(passed|failed|none)\b`)

// mergeFix does the work of one fix and says what came of it, or why
// nothing did.
func (l *Live) mergeFix(ctx context.Context, tk *talk, j job, r repo.Repo, remote repo.Remote, fx conflictFix) (conflictFix, string) {
	var err error
	fx.HeadTip, fx.BaseTip, err = r.FetchFix(fx.PR, remote, fx.Head, fx.Base)
	if err != nil {
		return fx, sentence(err.Error())
	}
	if err := r.FixFolder(fx.Folder, fx.HeadTip); err != nil {
		return fx, sentence(err.Error())
	}
	l.doing(tk, "Merging "+fx.Base+" into "+fx.Head)
	fx.Files, err = repo.StartMerge(fx.Folder, fx.BaseTip, fmt.Sprintf("Merge branch '%s' into %s", fx.Base, fx.Head))
	if err != nil {
		return fx, sentence(err.Error())
	}
	fx.Tests = "none"
	// the page says how many files while the assistant resolves them
	_ = l.keepFix(fx.PR, func(kept *conflictFix) {
		if kept.Asked.Equal(fx.Asked) {
			kept.Files = fx.Files
		}
	})
	l.changed()
	if len(fx.Files) > 0 {
		files := "1 file"
		if len(fx.Files) != 1 {
			files = fmt.Sprintf("%d files", len(fx.Files))
		}
		l.doing(tk, "Resolving the conflicts in "+files)
		list := ""
		for _, f := range fx.Files {
			list += "- " + f + "\n"
		}
		res, err := l.run(ctx, tk, j, "", fmt.Sprintf(mergeFixRequest, fx.Head, fx.Base, list, fx.Base))
		switch {
		case errors.Is(err, runner.ErrSignIn):
			return fx, j.engine.Name + " is not signed in on this machine. Sign in once in a terminal there, then ask again."
		case err != nil:
			return fx, sentence("The assistant could not fix it: " + err.Error())
		}
		if m := fixTestsLine.FindAllStringSubmatch(res.Answer, -1); len(m) > 0 {
			fx.Tests = strings.ToLower(m[len(m)-1][1])
		}
	}
	tip, err := repo.Merged(fx.Folder, fx.HeadTip, fx.BaseTip)
	if err != nil {
		return fx, sentence("The assistant did not finish the merge: " + err.Error())
	}
	fx.Tip = tip
	if diff, err := repo.FixDiff(fx.Folder, fx.HeadTip, fx.Files); err == nil {
		fx.Diff = cut(diff, maxFixDiff)
	}
	return fx, ""
}

// sentence makes one line of git's or the agent's words a sentence.
func sentence(text string) string {
	text = strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	if text == "" {
		return "Something went wrong."
	}
	text = strings.ToUpper(text[:1]) + text[1:]
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}

// pushFix pushes a finished fix, when the owner presses for it: the merge
// as the pull request's head branch, under the owner's name, and nothing else.
func (l *Live) pushFix(a action.Action) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	scope := scopeConflict + a.PR
	fx, ok := l.conflictFixes()[a.PR]
	switch {
	case l.answering(scope):
		return refuse("The assistant is still fixing the conflict")
	case !ok || fx.Tip == "":
		return refuse("There is no fix to push; ask the assistant for one first")
	case fx.Pushed != nil:
		return refuse("The fix is pushed already")
	}
	at, err := l.ownPull(a.PR)
	if err != nil {
		return err
	}
	p := at.pull
	switch {
	case p.Head != fx.Head || p.Base != fx.Base:
		return refuse("The pull request changed since; ask for a new fix")
	case p.HeadCommit != "" && p.HeadCommit != fx.HeadTip:
		return refuse("%s has new commits since the fix was made; ask for a new fix", p.Head)
	}
	if why := fixable(p); why != "" {
		return refuse("It cannot be pushed: %s", why)
	}
	if tip, err := repo.Merged(fx.Folder, fx.HeadTip, fx.BaseTip); err != nil || tip != fx.Tip {
		return refuse("The fix's folder changed since; ask for a new fix")
	}
	token, missing, err := l.token(at.site.id)
	if err != nil || missing {
		return refuse("%s is not connected", at.site.name)
	}
	if err := repo.PushFix(fx.Folder, l.remoteFor(at, token), fx.Tip, p.Head); err != nil {
		note := "The push was refused: " + strings.TrimSuffix(strings.TrimSpace(err.Error()), ".")
		_ = l.keepFix(a.PR, func(kept *conflictFix) { kept.PushNote = note })
		l.changed()
		return refuse("%s", note)
	}
	now := l.o.Now().UTC()
	_ = l.keepFix(a.PR, func(kept *conflictFix) { kept.Pushed, kept.PushNote = &now, "" })
	l.seen(at, func(p *host.Pull) { p.Conflict, p.HeadCommit = false, fx.Tip })
	if r, ok := l.repository(fx.Repo); ok {
		_ = r.RemoveFix(fx.Folder)
	}
	return nil
}

// fixFacts shows on the owner's pull requests what became of the fixes of
// their conflicts: being made, with the files it resolves; ready to push;
// pushed, while the code host has not looked again; or why there is none.
// What the assistant does meanwhile is in its chat, never here.
func (l *Live) fixFacts(f *model.Facts) {
	fixes := l.conflictFixes()
	now := l.o.Now().UTC()
	for i := range f.PullRequests {
		pr := &f.PullRequests[i]
		if pr.Task != "" {
			l.taskFixFacts(pr, now)
			continue
		}
		fx, ok := fixes[pr.ID]
		if !ok {
			continue
		}
		scope := scopeConflict + pr.ID
		running := l.answering(scope)
		if fx.Pushed != nil {
			if pr.Conflict && now.Sub(*fx.Pushed) < pushedFor {
				pr.Fix = &model.ConflictFix{Asked: fx.Asked, Files: fx.Files, Tests: fx.Tests, Pushed: fx.Pushed}
			}
			continue
		}
		if !running && !pr.Conflict {
			continue // fixed some other way
		}
		pr.Fix = &model.ConflictFix{Asked: fx.Asked, Running: running, Files: fx.Files, Tests: fx.Tests, Diff: fx.Diff,
			Problem: fx.Problem, Ready: !running && fx.Tip != "" && fx.Problem == "", PushNote: fx.PushNote}
		if running {
			pr.Fix.Stop, pr.Fix.Tests, pr.Fix.Diff, pr.Fix.Problem, pr.Fix.PushNote = scope, "", "", "", ""
		}
	}
}

// taskFixFacts says the same of a task's pull request, from the task's own
// run: its assistant at work in the task's chat, a merge it committed and
// pushed (or not yet), or that the run ended without one.
func (l *Live) taskFixFacts(pr *model.PullRequest, now time.Time) {
	if !pr.Conflict {
		return
	}
	t, ok, _ := l.o.Store.Task(pr.Task)
	if !ok || t.ConflictAsked == nil || now.Sub(*t.ConflictAsked) >= taskFixFor {
		return
	}
	fx := &model.ConflictFix{Asked: *t.ConflictAsked}
	scope := taskScope(t.Key)
	switch moved := t.ConflictTip != "" && pr.Tip != "" && pr.Tip != t.ConflictTip; {
	case l.answering(scope):
		fx.Running, fx.Stop = true, scope
	case moved && pr.ToPush == 0 && pr.Unpublished == "":
		fx.Pushed = latestDone(t, *t.ConflictAsked)
		if fx.Pushed == nil {
			fx.Pushed = t.ConflictAsked
		}
		if now.Sub(*fx.Pushed) >= pushedFor {
			return // the code host still sees a conflict: a new one
		}
	case moved:
		fx.Committed = true
	case failedSince(t, *t.ConflictAsked):
		fx.Problem = "The assistant stopped before the conflict was fixed. Its chat says why."
	default:
		fx.Problem = "The assistant finished without a fix. Its chat says why."
	}
	pr.Fix = fx
}

// latestDone is when the task's last step after since ended, if one did.
func latestDone(t store.Task, since time.Time) *time.Time {
	for i := len(t.Steps) - 1; i >= 0; i-- {
		if st := t.Steps[i]; !st.Time.Before(since) && st.State != "working" {
			at := st.Time
			return &at
		}
	}
	return nil
}

// failedSince says whether the task's last step after since failed.
func failedSince(t store.Task, since time.Time) bool {
	for i := len(t.Steps) - 1; i >= 0; i-- {
		if st := t.Steps[i]; !st.Time.Before(since) && st.State != "working" {
			return st.State == "failed"
		}
	}
	return false
}
