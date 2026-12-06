// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/diff"
	"github.com/vossforge/slackoff/internal/knowledge"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/repo"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/source"
	"github.com/vossforge/slackoff/internal/store"
)

// A task goes this way: the owner writes it, the agent plans it without
// writing code, the owner agrees, the agent builds it in the task's own
// folder and branch, a second agent that did not write the change reviews
// it, and only then it is ready for the owner. A build in a copy the app
// made may push its own branch, never the default one (see pushFor).

const (
	phaseNew   = "new"   // written down, nobody started it
	phasePlan  = "plan"  // the agent plans and writes no code
	phaseBuild = "build" // the plan is agreed; the branch is being built, reviewed or read

	// MaxReviewRounds is how often a change goes to the second review in
	// one go: after a serious verdict the author fixes and it is reviewed
	// once more; a second serious verdict is the owner's to decide.
	MaxReviewRounds = 2
	// MaxFindings is how much of a review is kept and passed on.
	MaxFindings = 8_000

	lookEvery  = 15 * time.Second // how old what is known about a branch may be
	reposEvery = 30 * time.Second
)

// choice is what the owner picked next to one message: an agent, a model,
// an effort. Empty fields mean the usual ones.
type choice struct{ model, effort string }

// looked is what was last seen in a task's folder.
type looked struct {
	repo.State
	published bool
	sent      string // the commit the owner last pushed as this branch
	commits   []repo.Commit
	at        time.Time
}

func taskScope(key string) string { return taskPrefix + key }

func prID(t store.Task) string { return t.Repo + "@" + t.Branch }

func (l *Live) folder(key string) string { return filepath.Join(l.o.TasksDir, key) }

// repositories lists the owner's repositories; the folder is read anew
// every half minute at most.
func (l *Live) repositories() []repo.Repo {
	l.mu.Lock()
	defer l.mu.Unlock()
	dir := l.reposDir()
	if dir == "" && l.o.CopiesDir == "" {
		return nil
	}
	if l.reposAt.IsZero() || time.Since(l.reposAt) > reposEvery {
		// the owner's folder, and the copies the app made itself; one folder is read once
		var found []repo.Repo
		if dir != "" {
			found = l.o.Repos(dir)
		}
		if l.o.CopiesDir != "" && l.o.CopiesDir != dir {
			names := map[string]bool{}
			for _, r := range found {
				names[r.Name] = true
			}
			for _, r := range l.o.Repos(l.o.CopiesDir) {
				if !names[r.Name] { // a task names its repository by folder name
					found = append(found, r)
				}
			}
		}
		l.repos, l.reposAt = found, time.Now()
	}
	return l.repos
}

func (l *Live) repository(name string) (repo.Repo, bool) {
	for _, r := range l.repositories() {
		if r.Name == name {
			return r, true
		}
	}
	return repo.Repo{}, false
}

// look says what a task's branch holds. What was seen is reused for a short
// while, because the pages ask often; fresh looks again now.
func (l *Live) look(t store.Task, fresh bool) looked {
	if t.Branch == "" {
		return looked{}
	}
	l.mu.Lock()
	seen, ok := l.looks[t.Key]
	l.mu.Unlock()
	if ok && !fresh && time.Since(seen.at) < lookEvery {
		return seen
	}
	state, err := repo.Look(l.folder(t.Key), t.Base)
	if err != nil {
		return looked{}
	}
	seen = looked{State: state, at: time.Now()}
	seen.commits, _ = repo.Commits(l.folder(t.Key), t.Branch, t.Base)
	if r, known := l.repository(t.Repo); known {
		seen.sent = r.Sent(t.Branch)
		seen.published = state.Tip != "" && seen.sent == state.Tip
	}
	l.mu.Lock()
	l.looks[t.Key] = seen
	l.mu.Unlock()
	return seen
}

// lookAgain forgets what was seen, so the next page shows what is there now.
func (l *Live) lookAgain() {
	l.mu.Lock()
	l.looks, l.branches, l.reposAt = map[string]looked{}, map[string]branchLook{}, time.Time{}
	l.mu.Unlock()
}

// lookAtBranches forgets what was seen in the branches, after an agent's
// turn that may have committed.
func (l *Live) lookAtBranches() {
	l.mu.Lock()
	l.looks, l.branches = map[string]looked{}, map[string]branchLook{}
	l.mu.Unlock()
}

// branchLook is what was last read of a branch in one of the owner's own
// checkouts.
type branchLook struct {
	commits []repo.Commit
	at      time.Time
}

// ownCommits lists the commits of a pull request's head branch in the
// owner's own checkout, when it has that branch.
func (l *Live) ownCommits(r repo.Repo, head, base string) []repo.Commit {
	key := r.Dir + "\n" + head + "\n" + base
	l.mu.Lock()
	seen, ok := l.branches[key]
	l.mu.Unlock()
	if ok && time.Since(seen.at) < lookEvery {
		return seen.commits
	}
	seen = branchLook{at: time.Now()}
	if r.Has("refs/heads/" + head) {
		for _, b := range []string{"refs/remotes/origin/" + base, "refs/heads/" + base} {
			if r.Has(b) {
				seen.commits, _ = repo.Commits(r.Dir, head, b)
				break
			}
		}
	}
	l.mu.Lock()
	l.branches[key] = seen
	l.mu.Unlock()
	return seen.commits
}

// shownCommits are a branch's commits as the page gets them, and how many
// wait to be pushed.
func shownCommits(cs []repo.Commit) ([]model.Commit, int) {
	if len(cs) == 0 {
		return nil, 0
	}
	out, n := make([]model.Commit, 0, len(cs)), 0
	for _, c := range cs {
		out = append(out, model.Commit{Hash: c.Hash, Title: c.Title, Time: c.Time, Unpushed: !c.Pushed})
		if !c.Pushed {
			n++
		}
	}
	return out, n
}

// update changes one task. Every change goes through here, so two things
// happening at once cannot overwrite each other.
func (l *Live) update(key string, change func(*store.Task)) (store.Task, error) {
	l.tmu.Lock()
	defer l.tmu.Unlock()
	t, ok, err := l.o.Store.Task(key)
	if err != nil || !ok {
		return t, refuse("this task no longer exists")
	}
	change(&t)
	t.Updated = l.o.Now().UTC()
	if err := l.o.Store.SaveTask(t); err != nil {
		return t, refuse("the task could not be saved")
	}
	return t, nil
}

// step ends the step that was going on and begins the next one. An empty
// text only ends.
func step(t *store.Task, now time.Time, text, state string) {
	if n := len(t.Steps); n > 0 && t.Steps[n-1].State == "working" {
		t.Steps[n-1].State = "done"
		if text == "" {
			t.Steps[n-1].State = state
		}
	}
	if text != "" {
		t.Steps = append(t.Steps, store.TaskStep{Text: text, State: state, Time: now})
	}
}

// verdictWaived stands where a verdict would: the owner asked for a quick
// fix, so no second agent reviewed that commit.
const verdictWaived = "waived"

func verdictPasses(v string) bool { return v == "clean" || v == "minor" || v == verdictWaived }

// ready says whether a branch is ready for the owner: something is
// committed and nothing is left uncommitted, its description is written,
// and the second review passed exactly this commit.
func ready(t store.Task, s looked) bool {
	return t.Phase == phaseBuild && s.Ahead > 0 && !s.Dirty && t.Description != "" && t.VerdictCommit == s.Tip && verdictPasses(t.Verdict)
}

// --- what the pages are shown ---

func (l *Live) work(f *model.Facts, in *Inputs) {
	repos := l.repositories()
	in.ReposNamed, in.Repos = l.reposDir() != "" || len(repos) > 0, len(repos) // copies the app made count as a named folder
	in.CanCopy = l.copyDir() != ""
	for _, r := range repos {
		// a repository is not a project: projects are the tracker's
		f.Repositories = append(f.Repositories, model.Repository{Name: r.Name, Kind: "code", DefaultBranch: r.DefaultBranch})
	}
	running := map[string]model.Agent{}
	for _, a := range f.Assistant.Agents {
		if a.Task != "" {
			running[a.Task] = a
		}
	}
	tasks, _ := l.o.Store.Tasks()
	in.OwnRepos = map[string]string{}
	prOf := map[string]string{}
	for _, t := range tasks {
		s := l.look(t, false)
		if s.published && t.Dates[3] == nil { // seen for the first time: remember when
			now := l.o.Now().UTC()
			t, _ = l.update(t.Key, func(t *store.Task) { t.Dates[3] = &now })
		}
		mt := model.Task{Key: t.Key, Project: t.Repo, Title: t.Title, Summary: firstLine(t.Text, 200), Started: t.Phase != phaseNew,
			Steps: []model.Step{}, Checks: model.Checks{Tests: t.Tests, Notes: append([]string{}, t.Checks...)}, Plan: t.Plan, Problem: t.Problem, Updated: t.Updated,
			ConflictAskedAt: t.ConflictAsked, KnowledgeNotes: t.Notes}
		in.OwnRepos[t.Key] = t.Repo // its project is found once the tracker is read
		copy(mt.StageDates[:], t.Dates[:])
		for _, st := range t.Steps {
			mt.Steps = append(mt.Steps, model.Step{Text: st.Text, State: st.State, Time: st.Time})
		}
		if a, ok := running[t.Key]; ok {
			mt.AssistantNow = &model.Activity{Text: a.Text, Since: a.Since}
		}
		if t.Answered != nil {
			mt.LastAnswer = &model.LastAnswer{Time: *t.Answered, Asks: t.Asks}
		}
		if t.Phase == phaseBuild {
			mt.Stage = 1
		}
		if t.Closed != nil {
			if mt.Closed = true; t.ClosedAs == closedMerged {
				mt.Stage = 5
			}
			f.Tasks = append(f.Tasks, mt)
			continue
		}
		mt.Closing = closing(t, s, false)
		if t.Branch != "" && s.Ahead > 0 {
			pr := model.PullRequest{ID: prID(t), Task: t.Key, Kind: "code", Title: t.Title, Repo: t.Repo, State: model.PRDraft,
				CI: model.CI{State: model.CINone, Checks: []model.Check{}}, Reviewers: []model.Reviewer{}, Head: t.Branch, Base: t.Base, Tip: s.Tip,
				Description: t.Description, Updated: t.Updated}
			pr.Commits, pr.ToPush = shownCommits(s.commits)
			switch {
			case s.published:
				pr.State, mt.Stage = model.PRPublished, 3
			case ready(t, s):
				pr.State, mt.Stage = model.PRReady, 2
				if r, ok := l.repository(t.Repo); ok && t.Approved == s.Tip {
					pr.Approved, pr.Publish = true, publishCommand(r, t.Branch)
				}
			}
			f.PullRequests = append(f.PullRequests, pr)
			prOf[t.Key] = pr.ID
		}
		f.Tasks = append(f.Tasks, mt)
	}
	notes, _ := l.o.Store.Notes("")
	for _, n := range notes {
		if id, ok := prOf[n.Task]; ok {
			f.LineNotes = append(f.LineNotes, lineNote(n, id))
		}
	}
}

func lineNote(n store.Note, pr string) model.LineNote {
	out := model.LineNote{ID: n.ID, PR: pr, File: n.File, Line: n.Line, Side: n.Side, Status: n.Status, Time: n.Created, Messages: []model.NoteMessage{}}
	for _, m := range n.Messages {
		out.Messages = append(out.Messages, model.NoteMessage(m))
		switch {
		case m.From == model.FromAssistant:
			out.Reply = m.Text
		case out.Text == "":
			out.Text = m.Text
		}
	}
	return out
}

func firstLine(text string, max int) string {
	text = strings.TrimSpace(text)
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	return cut(text, max)
}

// TaskExtras returns what the owner asked for and what was said since.
func (l *Live) TaskExtras(key string) (source.Extras, bool) {
	t, ok, _ := l.o.Store.Task(key)
	if !ok {
		if !l.tracks(key) {
			return source.Extras{}, false
		}
		// a tracker's task: its ticket is not read here, the page shows its title
		conv, _ := l.Conversation(taskScope(key))
		return source.Extras{Conversation: &conv}, true
	}
	conv, _ := l.Conversation(taskScope(key))
	return source.Extras{Ticket: &model.Ticket{Reporter: "You", Created: t.Created, Description: t.Text, Comments: []model.TicketComment{}}, Conversation: &conv}, true
}

func (l *Live) taskOf(pr string) (store.Task, bool) {
	tasks, _ := l.o.Store.Tasks()
	for _, t := range tasks {
		if t.Branch != "" && prID(t) == pr {
			return t, true
		}
	}
	return store.Task{}, false
}

// Diff returns what a task's branch changes, or what a pull request read
// from GitHub changes.
func (l *Live) Diff(id string) ([]model.DiffFile, bool) {
	t, ok := l.taskOf(id)
	if !ok {
		return l.hubDiff(id)
	}
	text, err := repo.Diff(l.folder(t.Key), t.Base)
	if err != nil {
		return nil, false
	}
	return diff.Parse(text), true
}

// codeAt says where on this machine the code of a pull request can be
// read: a task's own folder, or the owner's checkout once it holds the
// commit. Nothing is fetched for it.
func (l *Live) codeAt(id string) (dir, rev string, err error) {
	if t, ok := l.taskOf(id); ok {
		return l.folder(t.Key), "HEAD", nil
	}
	at, ok := l.pulled(id, false)
	if !ok {
		if at, ok = l.pulled(id, true); !ok {
			return "", "", refuse("this pull request no longer exists")
		}
	}
	for local, there := range l.hostedRepos(at.site) {
		if r, known := l.repository(local); known && there == strings.ToLower(at.pull.Repo) {
			if !repo.Has(r.Dir, at.pull.HeadCommit) {
				return "", "", refuse("your copy of %s does not have the latest commit of this pull request yet: fetch it there, and its files can be read here", r.Name)
			}
			return r.Dir, at.pull.HeadCommit, nil
		}
	}
	return "", "", refuse("the repository of this pull request is not on this machine, so only its changes can be shown")
}

// Code reads the code of a pull request from the repository on this
// machine: all files, one file, or where a name is used.
func (l *Live) Code(id string, ask model.CodeAsk) (model.Code, error) {
	dir, rev, err := l.codeAt(id)
	if err != nil {
		return model.Code{}, err
	}
	switch {
	case ask.File != "":
		text, err := repo.File(dir, rev, ask.File)
		return model.Code{File: ask.File, Text: text}, err
	case ask.Word != "":
		found, more, err := repo.Uses(dir, rev, ask.Word)
		out := model.Code{Word: ask.Word, More: more, Found: make([]model.CodeLine, 0, len(found))}
		for _, f := range found {
			out.Found = append(out.Found, model.CodeLine(f))
		}
		return out, err
	}
	files, err := repo.Files(dir, rev)
	if err != nil {
		return model.Code{}, refuse("the files could not be read")
	}
	return model.Code{Files: files}, nil
}

// --- what the owner does ---

// addTask writes a task down. Nothing starts yet.
func (l *Live) addTask(a action.Action) error {
	if _, ok := l.repository(a.Scope); !ok {
		return refuse("this repository is not among the ones the app knows")
	}
	text := strings.TrimSpace(a.Text)
	title := strings.TrimRight(firstLine(text, action.MaxTitle), " .:;,")
	if title == "" {
		return refuse("say what should be done")
	}
	now := l.o.Now().UTC()
	if _, err := l.o.Store.AddTask(store.Task{Repo: a.Scope, Title: title, Text: text, Phase: phaseNew, Created: now, Updated: now}); err != nil {
		return refuse("the task could not be saved")
	}
	return nil
}

// taskJob is one request about a task: who is asked, with which rules and
// model, and how much it may do in the task's folder.
func (l *Live) taskJob(t store.Task, engine agents.Engine, kind playbook.Kind, work playbook.Job, access runner.Access, c choice) (job, error) {
	program, ok := engine.Program(l.o.Look)
	if !ok {
		return job{}, refuse("%s was not found on this machine", engine.Name)
	}
	set := l.settings()
	style := set.AnswerStyle
	if kind == playbook.SecondReview {
		style = "" // the review is read by the author first, in the words the rules ask for
	}
	rules, also, err := l.rulesFor(kind, style)
	if err != nil {
		return job{}, err
	}
	rules += l.learnedRules(kind, t.Repo, false)
	notes, attached := l.matchNotes(knowledge.Query{Keys: knowledge.TicketKeys(t.Title, t.Text, t.Branch), Projects: l.placedIn(t), Repo: t.Repo, Branch: t.Branch})
	rules += notes
	if !slices.Equal(attached, t.Notes) {
		l.update(t.Key, func(t *store.Task) { t.Notes = attached })
	}
	// the model by the size of the task: its words, and for building its plan
	signs := playbook.Signs{Text: t.Title + "\n" + t.Text, Failed: failedLast(t)}
	if work == playbook.Build {
		signs.Plan = t.Plan
	}
	use, note := l.choose(engine.ID, work, signs, playbook.Choice{Model: c.model, Effort: effortFor(engine.ID, c.effort)})
	j := job{scope: taskScope(t.Key), engine: engine, program: program, kind: kind, dir: l.folder(t.Key), access: access, work: work,
		rules: rules, also: l.withAttached(taskScope(t.Key), also, nil), model: use.Model, effort: use.Effort, note: note, shorten: !set.Schedule.NoCleanup}
	if access == runner.Write && kind == playbook.Task {
		j.push, j.protected, j.env = l.pushFor(t)
	}
	return j, nil
}

// pushFor is what a task's build may push: its own branch, to GitHub, from
// a copy the app made, with the saved token for that repository only.
// Anything else (the owner's own checkouts, no token) pushes nothing. The
// copy's guard is written again first, so it holds whatever happened to it.
func (l *Live) pushFor(t store.Task) (branch, protected string, env []string) {
	r, ok := l.repository(t.Repo)
	if !ok || r.GitHub == "" || t.Branch == "" || !strings.HasPrefix(t.Branch, repo.BranchPrefix) || !repo.IsCopy(r.Dir) {
		return "", "", nil
	}
	token, _, err := l.token(githubID)
	if err != nil || token == "" {
		return "", "", nil
	}
	base := t.Base
	if base == "" {
		base = r.DefaultBranch
	}
	if repo.Guard(r.Dir, base) != nil {
		return "", "", nil
	}
	return t.Branch, base, repo.PushEnv(r.GitHub, token, t.Branch)
}

// author is the agent that works on a task: the one the owner picks for
// this message, else the one that has been working on it.
func (l *Live) author(t store.Task, a action.Action) (agents.Engine, choice, error) {
	usual := t.Author
	if usual == "" {
		usual = l.engine()
	}
	engine, name, err := l.pickFrom(a.Model, usual)
	if err == nil && engine.ReadsOnly {
		return engine, choice{}, refuse("%s only answers and reviews here: pick Claude Code or Codex for the work on a task", engine.Name)
	}
	return engine, choice{model: name, effort: a.Effort}, err
}

// startTask gives the task its folder and branch and asks for a plan.
func (l *Live) startTask(a action.Action) error {
	t, ok, _ := l.o.Store.Task(a.Task)
	switch {
	case !ok:
		return refuse("this task no longer exists")
	case t.Phase == phasePlan && t.Plan == "": // the first try got no plan: asking again is fine
	case t.Phase != phaseNew:
		return refuse("this task is already started")
	}
	r, ok := l.repository(t.Repo)
	if !ok {
		return refuse("the repository %s is no longer where the app looks for repositories", t.Repo)
	}
	engine, c, err := l.author(t, a)
	if err != nil {
		return err
	}
	if _, err := l.taskJob(t, engine, playbook.Task, playbook.Plan, runner.ReadOnly, c); err != nil {
		return err
	}
	ctx, tk, err := l.begin(taskScope(t.Key), "Reading the task and writing a plan")
	if err != nil {
		return err
	}
	branch := repo.Branch(t.Key, t.Title)
	if err := r.Worktree(l.folder(t.Key), branch, r.DefaultBranch); err != nil {
		l.done(taskScope(t.Key), tk)
		return refuse("%s", err.Error())
	}
	now := l.o.Now().UTC()
	// the branch holds commits already, from before: the work is begun, and
	// no plan is asked for code that is written. It goes on from there.
	begun := t
	begun.Branch, begun.Base = branch, r.DefaultBranch
	if s := l.look(begun, true); s.Ahead > 0 {
		l.done(taskScope(t.Key), tk)
		_, err = l.update(t.Key, func(t *store.Task) {
			t.Phase, t.Branch, t.Base, t.Author, t.Problem = phaseBuild, branch, r.DefaultBranch, engine.ID, ""
			for _, i := range []int{0, 1} {
				if t.Dates[i] == nil {
					t.Dates[i] = &now
				}
			}
			step(t, now, "Found its branch with work on it; no plan is needed", "done")
		})
		if err != nil {
			return err
		}
		// said, not asked: nobody answers it, so the chat is not marked as being answered
		turn := store.Turn{Role: "event", Text: "Task started from its branch " + branch + ", which holds work already. No plan is written: it goes on from there.", Time: now}
		if err := l.o.Store.AddTurn(taskScope(t.Key), turn); err != nil {
			return refuse("the task is started, but the chat could not be told")
		}
		return nil
	}
	_, err = l.update(t.Key, func(t *store.Task) {
		t.Phase, t.Branch, t.Base, t.Author, t.Problem = phasePlan, branch, r.DefaultBranch, engine.ID, ""
		if t.Dates[0] == nil {
			t.Dates[0] = &now
		}
		step(t, now, "Reading the task and writing a plan", "working")
	})
	if err == nil {
		err = l.heard(taskScope(t.Key), "event", "Task started. The assistant begins with a plan and writes no code yet.")
	}
	if err != nil {
		l.done(taskScope(t.Key), tk)
		return err
	}
	go l.flow(ctx, tk, t.Key, func() bool { return l.plan(ctx, tk, t.Key, engine, c, "") })
	return nil
}

// buildTask is the owner agreeing with the plan.
// changePlan is the owner rewriting the plan with their own hands. It is
// theirs to change only while it waits for their yes, and not while the
// assistant is writing in the task's chat: its answer may carry a new plan.
func (l *Live) changePlan(a action.Action) error {
	t, ok, _ := l.o.Store.Task(a.Task)
	switch {
	case !ok:
		return refuse("this task no longer exists")
	case t.Phase != phasePlan || strings.TrimSpace(t.Plan) == "":
		return refuse("there is no plan to change here")
	case l.answering(taskScope(t.Key)):
		return errBusy
	}
	if _, err := l.update(t.Key, func(t *store.Task) { t.Plan = strings.TrimSpace(a.Text) }); err != nil {
		return err
	}
	turn := store.Turn{Role: "event", Text: "You changed the plan yourself. What is built is the plan as it stands now.", Time: l.o.Now().UTC()}
	if err := l.o.Store.AddTurn(taskScope(t.Key), turn); err != nil {
		return refuse("the plan is changed, but the chat could not be told")
	}
	return nil
}

func (l *Live) buildTask(a action.Action) error {
	t, ok, _ := l.o.Store.Task(a.Task)
	switch {
	case !ok:
		return refuse("this task no longer exists")
	case t.Phase == phaseNew:
		return refuse("start the task first: the assistant begins with a plan")
	case t.Phase != phasePlan:
		return refuse("the assistant is building this already")
	case strings.TrimSpace(t.Plan) == "":
		return refuse("there is no plan to build yet")
	}
	engine, c, err := l.author(t, a)
	if err != nil {
		return err
	}
	ctx, tk, err := l.begin(taskScope(t.Key), "Writing the code")
	if err != nil {
		return err
	}
	now := l.o.Now().UTC()
	_, err = l.update(t.Key, func(t *store.Task) {
		t.Phase, t.Asks = phaseBuild, false
		t.Dates[1] = &now
		step(t, now, "Writing the code", "working")
	})
	if err == nil {
		err = l.heard(taskScope(t.Key), "event", "You agreed with the plan. The assistant builds it now, in its own folder and branch.")
	}
	if err != nil {
		l.done(taskScope(t.Key), tk)
		return err
	}
	go l.flow(ctx, tk, t.Key, func() bool { return l.write(ctx, tk, t.Key, engine, c, buildRequest(t)) })
	return nil
}

// tellTask is the owner writing in the task's chat: about the plan while
// planning, about the code after that.
func (l *Live) tellTask(a action.Action) error { return l.tellTaskAs(a, "owner", a.Text) }

// tellTaskAs sends a.Text to the task's assistant and shows it in the
// task's chat as shown, said by who: the owner, or an event of the app.
func (l *Live) tellTaskAs(a action.Action, who, shown string) error {
	t, ok, _ := l.o.Store.Task(a.Task)
	switch {
	case !ok:
		return refuse("this task no longer exists")
	case t.Phase == phaseNew:
		return refuse("start the task first: the assistant begins with a plan")
	}
	engine, c, err := l.author(t, a)
	if err != nil {
		return err
	}
	files, err := l.attached(taskScope(t.Key), a.Attachments)
	if err != nil {
		return err
	}
	ctx, tk, err := l.begin(taskScope(t.Key), "Reading your message")
	if err != nil {
		return err
	}
	if err := l.heard(taskScope(t.Key), who, shown, files...); err != nil {
		l.done(taskScope(t.Key), tk)
		return err
	}
	now := l.o.Now().UTC()
	l.update(t.Key, func(t *store.Task) {
		t.Asks = false
		step(t, now, "Reading your message", "working")
	})
	said := a.Text + attachedNote(files)
	first := func() bool { return l.write(ctx, tk, t.Key, engine, c, said+buildReminder) }
	if t.Phase == phasePlan {
		first = func() bool { return l.plan(ctx, tk, t.Key, engine, c, said+planReminder) }
	}
	go l.flow(ctx, tk, t.Key, first)
	return nil
}

const (
	closedMerged  = "merged"
	closedDropped = "dropped"
)

// closing says what closing a task removes and whether anything would be
// lost by it. Lost is only what exists nowhere but in the task's folder:
// changes that are not committed, commits that were never published.
func closing(t store.Task, s looked, merged bool) *model.Closing {
	const removed = " The task's folder and its local branch are removed from this machine."
	switch {
	case t.Branch == "":
		return &model.Closing{Safe: true, Text: "Nothing was built for this task yet."}
	case s.Dirty:
		return &model.Closing{Text: "Changes in the task's folder are not committed. They exist only on this machine and will be lost." + removed}
	case s.Ahead > 0 && !s.published && s.sent != "":
		return &model.Closing{Text: "The latest commits of this task were never published. They exist only on this machine and will be lost." + removed}
	case s.Ahead > 0 && !s.published:
		return &model.Closing{Text: "The commits of this task were never published. They exist only on this machine and will be lost." + removed}
	case merged:
		return &model.Closing{Safe: true, Text: "Its changes are merged." + removed}
	case s.Ahead > 0:
		return &model.Closing{Safe: true, Text: "Its commits are published as the branch " + t.Branch + ", which stays on the code host." + removed}
	}
	return &model.Closing{Safe: true, Text: "Nothing was committed for this task." + removed}
}

// closeTask ends a task on the owner's word and takes its folder and its
// local branch away. Work that exists nowhere else goes only when the owner
// said so after being told.
func (l *Live) closeTask(a action.Action) error {
	t, ok, _ := l.o.Store.Task(a.Task)
	switch {
	case !ok:
		return refuse("this task no longer exists")
	case t.Closed != nil:
		return nil
	case l.answering(taskScope(t.Key)):
		return refuse("the assistant is at work on this task; stop it first")
	}
	how, said := closedDropped, "You closed the task."
	if t.Branch != "" {
		merged := false
		for _, tk := range l.Facts().Tasks {
			merged = merged || tk.Key == t.Key && tk.Closed
		}
		if c := closing(t, l.look(t, true), merged); !c.Safe && a.Mode != action.CloseLose {
			return refuse("%s Close it only if that may go.", strings.TrimSuffix(c.Text, " The task's folder and its local branch are removed from this machine."))
		}
		r, known := l.repository(t.Repo)
		if !known {
			return refuse("the repository of this task is not among the ones the app knows, so its folder was left as it is")
		}
		if err := r.Remove(l.folder(t.Key), t.Branch); err != nil {
			return refuse("%s", err.Error())
		}
		if said += " Its folder and its local branch were removed from this machine."; merged {
			how = closedMerged
		}
	}
	now := l.o.Now().UTC()
	if _, err := l.update(t.Key, func(t *store.Task) {
		t.Closed, t.ClosedAs, t.Asks, t.Problem = &now, how, false, ""
	}); err != nil {
		return refuse("the task could not be saved")
	}
	l.event(taskScope(t.Key), said)
	l.rest(t.Key, model.ConvDone)
	l.lookAgain()
	return nil
}

// approveTask is the owner's yes to the changes. Publishing stays theirs:
// the app hands over the exact command and pushes nothing.
func (l *Live) approveTask(a action.Action) error {
	t, ok, _ := l.o.Store.Task(a.Task)
	if !ok {
		return refuse("this task no longer exists")
	}
	s := l.look(t, true)
	switch {
	case !ready(t, s):
		return refuse("this is not ready for your review yet")
	case t.Approved == s.Tip:
		return refuse("you approved this already; the command to publish it is on the task's page")
	}
	if _, waiting := l.waitingNote(t.Key); waiting {
		return refuse("the assistant is still on your notes")
	}
	r, ok := l.repository(t.Repo)
	if !ok {
		return refuse("the repository %s is no longer where the app looks for repositories", t.Repo)
	}
	if _, err := l.update(t.Key, func(t *store.Task) { t.Approved = s.Tip }); err != nil {
		return err
	}
	then := "then open the pull request on the code host"
	if _, there := l.pulled(prID(t), false); there {
		then = "its pull request picks the new commits up"
	}
	l.event(taskScope(t.Key), "You approved the changes. Publishing is yours: run this in a terminal; "+then+".\n\n    "+publishCommand(r, t.Branch))
	return nil
}

// publishCommand is what the owner runs to publish a task's branch.
func publishCommand(r repo.Repo, branch string) string {
	return "git -C " + quote(r.Dir) + " push -u origin " + branch
}

func quote(path string) string { return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'" }

// --- the dialogues under the lines ---

// addNote saves what the owner wrote under a line. A comment is for the
// assistant, which answers it; a note for reviewers waits until the branch
// is published.
func (l *Live) addNote(a action.Action, status string) error {
	t, ok := l.taskOf(a.PR)
	if !ok {
		return refuse("these changes no longer exist")
	}
	now := l.o.Now().UTC()
	side := a.Side
	if side == "" {
		side = "new"
	}
	_, err := l.o.Store.AddNote(store.Note{Task: t.Key, File: a.File, Line: a.Line, Side: side, Status: status, Created: now,
		Messages: []store.NoteMessage{{From: model.FromOwner, Text: a.Text, Time: now}}})
	if err != nil {
		return refuse("your note could not be saved")
	}
	l.kick(t.Key)
	return nil
}

func (l *Live) changeNote(a action.Action) error {
	n, ok, _ := l.o.Store.Note(a.ID)
	if !ok {
		return refuse("this note no longer exists")
	}
	mine := n.Status == model.NoteWaiting || n.Status == model.NotePosted
	switch a.Type {
	case "note.reply":
		if mine {
			return refuse("this is your own comment for reviewers; the assistant does not answer it")
		}
		n.Messages = append(n.Messages, store.NoteMessage{From: model.FromOwner, Text: a.Text, Time: l.o.Now().UTC()})
		n.Status = model.NoteNew
	case "note.resolve":
		if mine {
			return refuse("this is your own comment for reviewers")
		}
		n.Status = model.NoteResolved
	case "note.reopen":
		if n.Status != model.NoteResolved {
			return refuse("this dialogue is not closed")
		}
		n.Status = model.NoteAnswered
		if len(n.Messages) > 0 && n.Messages[len(n.Messages)-1].From == model.FromOwner {
			n.Status = model.NoteNew // the owner spoke last: the assistant still owes an answer
		}
	}
	if err := l.o.Store.SaveNote(n); err != nil {
		return refuse("the note could not be saved")
	}
	l.kick(n.Task)
	return nil
}

// waitingNote returns the oldest note the assistant still owes an answer.
func (l *Live) waitingNote(key string) (store.Note, bool) {
	notes, _ := l.o.Store.Notes(key)
	for _, n := range notes {
		if n.Status == model.NoteNew {
			return n, true
		}
	}
	return store.Note{}, false
}

// kick lets the assistant answer the notes that wait, unless it is busy in
// this task already: then it finds them when it is done.
func (l *Live) kick(key string) {
	if _, waiting := l.waitingNote(key); !waiting {
		return
	}
	if t, ok, _ := l.o.Store.Task(key); !ok || t.Phase != phaseBuild {
		return
	}
	ctx, tk, err := l.begin(taskScope(key), "Reading your note")
	if err != nil {
		return
	}
	go l.flow(ctx, tk, key, nil)
}

// --- the work itself, in the background ---

// flow is everything the agents do for a task in one go: the first request,
// then the notes that wait, then what makes a branch ready. It stops at the
// first thing that goes wrong or is stopped.
func (l *Live) flow(ctx context.Context, tk *talk, key string, first func() bool) {
	l.flowTo(ctx, tk, key, first, true)
}

// flowTo is flow that may end after the first request, when the owner asked
// for an answer or a quick fix and not for a branch made ready. Notes that
// wait are answered in a flow of their own afterwards.
func (l *Live) flowTo(ctx context.Context, tk *talk, key string, first func() bool, settle bool) {
	scope := taskScope(key)
	ok := true
	defer l.changed()
	defer func() {
		stopped := ctx.Err() != nil // asked before the talk is closed, which ends ctx too
		l.done(scope, tk)
		l.mu.Lock()
		why := tk.failed
		l.mu.Unlock()
		l.update(key, func(t *store.Task) {
			step(t, time.Time{}, "", "failed") // nothing stays "working" behind a flow that ended
			if !ok && !stopped && why != "" {
				t.Problem = why // the task says it itself: the owner need not open the chat to find out
			}
		})
		if ok && !stopped {
			l.kick(key) // a note written in the last moment
		}
	}()
	if first != nil {
		ok = first()
	}
	if !settle {
		return
	}
	for ok && ctx.Err() == nil {
		if n, waiting := l.waitingNote(key); waiting {
			ok = l.answerNote(ctx, tk, key, n)
			continue
		}
		if t, found, _ := l.o.Store.Task(key); !found || t.Phase != phaseBuild {
			return
		}
		ok = l.settle(ctx, tk, key)
		if _, waiting := l.waitingNote(key); !waiting {
			return
		}
	}
}

// answered records the agent's latest answer on the task.
func answered(t *store.Task, now time.Time, text string) {
	t.Answered = &now
	t.Asks = strings.HasSuffix(strings.TrimSpace(text), "?")
}

// plan asks for the plan, or talks about it. No code is written: the agent
// may only read.
func (l *Live) plan(ctx context.Context, tk *talk, key string, engine agents.Engine, c choice, text string) bool {
	t, _, _ := l.o.Store.Task(key)
	j, err := l.taskJob(t, engine, playbook.Task, playbook.Plan, runner.ReadOnly, c)
	if err != nil {
		l.fail(tk, taskScope(key), "The assistant could not start: "+err.Error()+".")
		l.rest(key, model.ConvError)
		return false
	}
	j.prompt, j.waits = text, true // a plan always waits for the owner's word
	if text == "" {
		j.prompt = planRequest(t)
	}
	res, ok := l.say(ctx, tk, j)
	now := l.o.Now().UTC()
	l.update(key, func(t *store.Task) {
		if !ok {
			step(t, now, "", "failed")
			return
		}
		if p, marked := planOf(res.Answer); marked || t.Plan == "" {
			t.Plan = p
		}
		t.Author, t.Problem = engine.ID, ""
		step(t, now, "Wrote the plan", "done")
		answered(t, now, res.Answer)
		t.Asks = true // a plan always waits for the owner's word
	})
	return ok
}

// write lets the author work in the task's folder: build the plan, change
// what the owner asked for, fix what a review found.
func (l *Live) write(ctx context.Context, tk *talk, key string, engine agents.Engine, c choice, prompt string) bool {
	return l.turn(ctx, tk, key, engine, c, prompt, runner.Write)
}

// turn is one request to the author in the task's conversation, with as
// much access to the task's folder as the request needs.
func (l *Live) turn(ctx context.Context, tk *talk, key string, engine agents.Engine, c choice, prompt string, access runner.Access) bool {
	t, _, _ := l.o.Store.Task(key)
	j, err := l.taskJob(t, engine, playbook.Task, playbook.Build, access, c)
	if err != nil {
		l.fail(tk, taskScope(key), "The assistant could not start: "+err.Error()+".")
		l.rest(key, model.ConvError)
		return false
	}
	j.prompt = prompt
	res, ok := l.say(ctx, tk, j)
	now := l.o.Now().UTC()
	l.update(key, func(t *store.Task) {
		if !ok {
			step(t, now, "", "failed")
			return
		}
		t.Author = engine.ID
		if tests, notes, said := checksOf(res.Answer); said {
			t.Tests, t.Checks = tests, notes
		}
		step(t, now, "", "done")
		answered(t, now, res.Answer)
	})
	return ok
}

// answerNote hands one note to the author and records its answer under the
// line. A note is fixed when the branch got a new commit, answered otherwise.
func (l *Live) answerNote(ctx context.Context, tk *talk, key string, n store.Note) bool {
	t, _, _ := l.o.Store.Task(key)
	engine, known := agents.Known(t.Author)
	if !known {
		return false
	}
	before := l.look(t, true).Tip
	last := n.Messages[len(n.Messages)-1].Text
	l.heard(taskScope(key), "event", "Your note on "+n.File+", line "+itoa(n.Line)+": “"+cut(last, 300)+"”")
	now := l.o.Now().UTC()
	l.update(key, func(t *store.Task) { step(t, now, "Working on your note on "+n.File, "working") })
	l.doing(tk, "Working on your note on "+n.File)
	if !l.write(ctx, tk, key, engine, choice{}, noteRequest(n)) {
		return false
	}
	answer := ""
	if turns, _ := l.o.Store.Turns(taskScope(key)); len(turns) > 0 && turns[len(turns)-1].Role == "assistant" {
		answer = turns[len(turns)-1].Text
	}
	// The note may have been closed or answered again meanwhile: take it as it is now.
	if now, ok, _ := l.o.Store.Note(n.ID); ok {
		n = now
	}
	n.Messages = append(n.Messages, store.NoteMessage{From: model.FromAssistant, Text: answer, Time: l.o.Now().UTC()})
	if n.Status == model.NoteNew {
		n.Status = model.NoteAnswered
		if l.look(t, true).Tip != before {
			n.Status = model.NoteFixed
		}
	}
	return l.o.Store.SaveNote(n) == nil
}

// rest sets the state a task's conversation is left in.
func (l *Live) rest(key, state string) {
	l.mark(taskScope(key), state)
}

// settle looks at what the author left and does what makes a branch ready
// for the owner: the second review, a fix after a serious verdict, the
// description. It reports whether it could do its work; a branch that is
// not ready afterwards says why.
func (l *Live) settle(ctx context.Context, tk *talk, key string) bool {
	t, _, _ := l.o.Store.Task(key)
	s := l.look(t, true)
	problem := func(text string) {
		l.update(key, func(t *store.Task) { t.Problem = text })
	}
	switch {
	case s.Ahead == 0:
		return true // nothing is committed: there is nothing to review yet
	case s.Dirty:
		problem("Some changes are not committed, so the work is not ready for your review")
		return true
	case t.Tests == "failed":
		problem("The assistant says the tests fail")
		return true
	}
	for round := 1; ; round++ {
		reviewed := false
		if t.VerdictCommit != s.Tip {
			if !l.review(ctx, tk, key, s) {
				return false
			}
			reviewed = true
			t, _, _ = l.o.Store.Task(key)
		}
		if verdictPasses(t.Verdict) {
			break
		}
		if !reviewed || round >= MaxReviewRounds {
			problem("The second review finds serious problems; read them in the chat and say what to do")
			l.rest(key, model.ConvWaiting)
			return true
		}
		engine, known := agents.Known(t.Author)
		if !known {
			return false
		}
		now := l.o.Now().UTC()
		l.update(key, func(t *store.Task) { step(t, now, "Fixing what the second review found", "working") })
		l.doing(tk, "Fixing what the second review found")
		l.rest(key, model.ConvWorking)
		if !l.write(ctx, tk, key, engine, choice{}, fixRequest(t.VerdictText)) {
			return false
		}
		t, _, _ = l.o.Store.Task(key)
		if s = l.look(t, true); s.Dirty || s.Tip == t.VerdictCommit {
			problem("The second review finds serious problems and they are not fixed; read them in the chat and say what to do")
			return true
		}
	}
	if t.Description == "" || t.Described != s.Tip {
		if !l.describe(ctx, tk, key, s.Tip) {
			return false
		}
	}
	now := l.o.Now().UTC()
	l.update(key, func(t *store.Task) {
		t.Problem = ""
		if t.Dates[2] == nil {
			t.Dates[2] = &now
		}
		step(t, now, "Ready for your review", "done")
	})
	l.event(taskScope(key), "Ready for your review: the work is committed in its branch and the second review passed it.")
	return true
}

// review asks an agent that did not write the change for a verdict on
// exactly this commit. It is the other agent when that one is installed and
// signed in; otherwise the author's kind in a conversation of its own, which
// the owner is told.
func (l *Live) review(ctx context.Context, tk *talk, key string, s looked) bool {
	t, _, _ := l.o.Store.Task(key)
	changes, err := repo.Diff(l.folder(key), t.Base)
	if err != nil {
		l.event(taskScope(key), "The second review could not run: the changes could not be read.")
		return false
	}
	candidates := []string{playbook.Reviewer(t.Author), t.Author}
	for i, id := range candidates {
		engine, known := agents.Known(id)
		if !known || (id != t.Author && !l.installed(id)) {
			continue
		}
		by := engine.Name
		if id == t.Author {
			by += " in a conversation of its own"
		}
		j, err := l.taskJob(t, engine, playbook.SecondReview, playbook.Review, runner.ReadOnly, choice{})
		if err != nil {
			continue
		}
		now := l.o.Now().UTC()
		l.update(key, func(t *store.Task) { step(t, now, by+" reviews the change", "working") })
		l.doing(tk, by+" reviews the change")
		l.rest(key, model.ConvWorking)
		res, err := l.run(ctx, tk, j, "", reviewRequest(t, changes, diffRoom(l.window(engine.ID))))
		switch {
		case ctx.Err() != nil:
			l.event(taskScope(key), "Stopped.")
			l.rest(key, model.ConvIdle)
			return false
		case errors.Is(err, runner.ErrSignIn) && i == 0:
			author, _ := agents.Known(t.Author)
			l.event(taskScope(key), engine.Name+" is not signed in on this machine, so "+author.Name+" reviews the change in a conversation of its own.")
			continue
		}
		verdict := verdictOf(res.Answer)
		if err != nil || verdict == "" {
			reason := "it gave no verdict"
			if err != nil {
				reason = err.Error()
			}
			l.event(taskScope(key), "The second review could not run: "+reason+".")
			l.update(key, func(t *store.Task) {
				t.Problem = "The second review could not run"
				step(t, l.o.Now().UTC(), "", "failed")
			})
			l.rest(key, model.ConvError)
			return false
		}
		text := cut(res.Answer, MaxFindings)
		l.update(key, func(t *store.Task) {
			t.Verdict, t.VerdictCommit, t.VerdictText, t.VerdictBy = verdict, s.Tip, text, by
			step(t, l.o.Now().UTC(), "", "done")
		})
		_ = l.o.Store.AddTurn(taskScope(key), store.Turn{Role: "event", Text: "Second review by " + by + ":\n\n" + text, Steps: res.Steps, Tokens: res.Tokens, Time: l.o.Now().UTC()})
		l.rest(key, model.ConvDone)
		return true
	}
	l.event(taskScope(key), "The second review could not run: no agent is there to do it.")
	return false
}

func (l *Live) installed(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, f := range l.engines {
		if f.ID == id && f.Installed {
			return true
		}
	}
	return false
}

// describe has the author write the pull request description for the
// commit that passed the review. It changes no files.
func (l *Live) describe(ctx context.Context, tk *talk, key, tip string) bool {
	t, _, _ := l.o.Store.Task(key)
	engine, known := agents.Known(t.Author)
	if !known {
		return false
	}
	j, err := l.taskJob(t, engine, playbook.Task, playbook.Build, runner.ReadOnly, choice{})
	if err != nil {
		return false
	}
	j.prompt, j.quiet = describeRequest, true
	l.doing(tk, "Writing the description")
	l.rest(key, model.ConvWorking)
	res, ok := l.say(ctx, tk, j)
	if !ok || strings.TrimSpace(res.Answer) == "" {
		return false
	}
	_, err = l.update(key, func(t *store.Task) { t.Description, t.Described = strings.TrimSpace(res.Answer), tip })
	return err == nil
}
