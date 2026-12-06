// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/store"
	"github.com/vossforge/slackoff/internal/vault"
)

const token = "test-token-0123456789abcdef"

// fakeGitHub answers as told and remembers what it was asked.
type fakeGitHub struct {
	account github.Account
	err     error
	asked   []string

	mu       sync.Mutex // the pull requests are asked for from the background too
	pulls    github.Pulls
	pullsErr error
	readings int
	diffs    []string // the pull requests whose changes were asked for
	wait     chan struct{}
	delay    time.Duration // how long the pull requests take, as a code host far away
	whoDelay time.Duration // how long the check of a token takes

	remarks    []host.Said // what was written in the reviews of a repository
	remarksErr error
	remarked   []string // the repositories whose review comments were asked for

	head      string   // the commit a pull request stands on now; the reading's own when empty
	changes   []string // every change the owner made, in plain words
	changeErr error    // what the next change answers

	repos     github.RepoList // the repositories the sign-in sees
	reposErr  error
	reposRead int
	found     []github.Repo         // what a search by name finds
	searched  []string              // every search asked, with its owners
	acts      []github.RepoActivity // what the owner did lately
	actsAsked []string              // the logins whose activity was asked
}

// changed remembers one change and answers as told.
func (f *fakeGitHub) changed(what string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.changeErr != nil {
		return f.changeErr
	}
	f.changes = append(f.changes, what)
	return nil
}

func (f *fakeGitHub) Head(_ context.Context, _ string, p host.Pull) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.head != "" {
		return f.head, nil
	}
	return p.HeadCommit, nil
}

func (f *fakeGitHub) Reply(_ context.Context, _ string, p host.Pull, thread, text string) error {
	return f.changed(fmt.Sprintf("reply on %s in %s: %s", hubID(p.Repo, p.Number), thread, text))
}

func (f *fakeGitHub) Comment(_ context.Context, _ string, p host.Pull, at host.Place, text string) error {
	return f.changed(fmt.Sprintf("comment on %s at %s:%d old=%v on %s: %s", hubID(p.Repo, p.Number), at.File, at.Line, at.Old, p.HeadCommit, text))
}

func (f *fakeGitHub) Review(_ context.Context, _ string, p host.Pull, r host.NewReview) error {
	what := fmt.Sprintf("review of %s on %s: %s %q", hubID(p.Repo, p.Number), p.HeadCommit, r.Verdict, r.Note)
	for _, m := range r.Remarks {
		what += fmt.Sprintf(" [%s:%d %s]", m.File, m.Line, m.Text)
	}
	return f.changed(what)
}

func (f *fakeGitHub) Merge(_ context.Context, _ string, p host.Pull) error {
	return f.changed(fmt.Sprintf("merge %s at %s", hubID(p.Repo, p.Number), p.HeadCommit))
}

func (f *fakeGitHub) AskReviewers(_ context.Context, _ string, p host.Pull, logins []string) error {
	return f.changed(fmt.Sprintf("ask %s on %s", strings.Join(logins, " "), hubID(p.Repo, p.Number)))
}

func (f *fakeGitHub) Close(_ context.Context, _ string, p host.Pull, reason string) error {
	return f.changed("close " + hubID(p.Repo, p.Number) + ": " + reason)
}

func (f *fakeGitHub) RerunChecks(_ context.Context, _ string, p host.Pull) error {
	return f.changed(fmt.Sprintf("rerun checks of %s at %s", hubID(p.Repo, p.Number), p.HeadCommit))
}

func (f *fakeGitHub) Whoami(_ context.Context, t string) (github.Account, error) {
	f.mu.Lock()
	f.asked = append(f.asked, t)
	delay := f.whoDelay
	f.mu.Unlock()
	time.Sleep(delay)
	return f.account, f.err
}

func (f *fakeGitHub) Pulls(_ context.Context, _, _ string, _ time.Time) (github.Pulls, error) {
	f.mu.Lock()
	wait, delay := f.wait, f.delay
	f.mu.Unlock()
	if wait != nil {
		<-wait
	}
	time.Sleep(delay)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readings++
	return f.pulls, f.pullsErr
}

func (f *fakeGitHub) Diff(_ context.Context, _, repo string, number int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.diffs = append(f.diffs, hubID(repo, number))
	return "diff --git a/price.txt b/price.txt\n--- a/price.txt\n+++ b/price.txt\n@@ -1 +1 @@\n-4.999\n+5.00\n", nil
}

// set changes what GitHub will answer next.
func (f *fakeGitHub) set(p github.Pulls, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pulls, f.pullsErr = p, err
}

type fixture struct {
	*Live
	store   *store.Store
	vault   *vault.Vault
	gh      *fakeGitHub
	gl      *fakeGitHub // GitLab answers through the same stand-in
	glMu    sync.Mutex
	glAt    []string // the addresses a GitLab was asked for at
	clock   time.Time
	found   []agents.Found
	changes atomic.Int64 // counted from the agent's goroutines too
}

func newLive(t *testing.T) *fixture {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "slackoff.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	key, _ := vault.NewKey()
	v, _ := vault.New(key)
	f := &fixture{store: s, vault: v, clock: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
	f.gh = &fakeGitHub{account: github.Account{Login: "example-login"}}
	f.found = []agents.Found{
		{ID: "claude-code", Name: "Claude Code", Command: "claude", Installed: true, Version: "2.0.0"},
		{ID: "codex", Name: "Codex", Command: "codex"},
	}
	f.gl = &fakeGitHub{account: github.Account{Login: "example-login"}}
	gitLab := func(address string) host.Client {
		f.glMu.Lock()
		defer f.glMu.Unlock()
		f.glAt = append(f.glAt, address)
		return f.gl
	}
	f.Live, err = New(Options{Store: s, Vault: v, KeyPlace: vault.PlaceFile, GitHub: f.gh, GitLab: gitLab,
		Detect: func() []agents.Found { return f.found }, Now: func() time.Time { return f.clock }, DiskFree: func() int { return 42 },
		Connectors: func(context.Context, string, string) ([]agents.Connector, error) { return nil, nil }, // the agent has none; tracker_test.go gives it some
		SignedIn:   func(context.Context, string, string) string { return agents.SignedUnknown }})
	if err != nil {
		t.Fatal(err)
	}
	f.Subscribe(func() { f.changes.Add(1) })
	return f
}

func (f *fixture) do(t *testing.T, a action.Action) error {
	t.Helper()
	_, err := f.Do(a)
	return err
}

func access(f model.Facts, id string) model.Access {
	for _, a := range f.Accesses {
		if a.ID == id {
			return a
		}
	}
	return model.Access{}
}

func capability(f model.Facts, id string) model.Capability {
	for _, c := range f.Capabilities {
		if c.ID == id {
			return c
		}
	}
	return model.Capability{}
}

func TestAFreshStartShowsNothingItHasNotRead(t *testing.T) {
	f := newLive(t).Facts()
	if len(f.Tasks)+len(f.PullRequests)+len(f.Projects)+len(f.Questions)+len(f.ReviewRequests) != 0 {
		t.Error("work data appeared from nowhere")
	}
	// Lists must be empty, not missing: the pages read them without asking.
	if f.Tasks == nil || f.PullRequests == nil || f.Projects == nil || f.Chat.Items == nil || f.Errors.Groups == nil || f.Assistant.Agents == nil || f.Settings.Favourites == nil {
		t.Error("a list is missing instead of empty")
	}
	if f.Server.FreeDiskGB != 42 || f.Server.Source == "" || f.Settings.Theme != "system" || f.Settings.Tracker != "none" {
		t.Errorf("server = %+v, settings = %+v", f.Server, f.Settings)
	}
	if a := access(f, "claude-code"); a.Status != model.AccessOk || !strings.Contains(a.Note, "2.0.0") {
		t.Errorf("claude = %+v", a)
	}
	// Codex is not installed, but it is not the main agent: nothing to fix.
	if a := access(f, "codex"); a.Status != model.AccessOff || a.Fix != "" || a.Note != "Not found on this machine." {
		t.Errorf("codex = %+v", a)
	}
	if a := access(f, "github"); a.Status != model.AccessMissing || a.SignIn != "token" {
		t.Errorf("github = %+v", a)
	}
	if f.Setup == nil || f.Setup.Engine != "" || len(f.Setup.Engines) != 2 || f.Setup.KeyPlace != vault.PlaceFile {
		t.Errorf("setup = %+v", f.Setup)
	}
}

func TestChoosingTheAgent(t *testing.T) {
	f := newLive(t)
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "something-else"}); err == nil {
		t.Error("an unknown agent was accepted")
	}
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "codex"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("an agent that is not installed was chosen: %v", err)
	}
	if f.Facts().Setup.Engine != "" {
		t.Error("a refused choice was saved")
	}
	// The facts look at the agents' sign-ins in the background; let that end first.
	until(t, "the look at the sign-ins ends", func() bool { return !f.feeding(signFeed) })
	time.Sleep(10 * time.Millisecond) // its last announcement runs on a goroutine of its own
	f.changes.Store(0)
	// Installed a moment ago: the choice looks again instead of trusting the start.
	f.found[1].Installed = true
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "codex"}); err != nil {
		t.Fatal(err)
	}
	if f.changes.Load() != 1 {
		t.Errorf("the change was announced %d times", f.changes.Load())
	}
	if got := f.Facts(); got.Setup.Engine != "codex" || capability(got, "assistant").State != model.CapReady {
		t.Errorf("setup = %+v", got.Setup)
	}
}

func TestConnectingGitHub(t *testing.T) {
	f := newLive(t)
	ends := f.clock.Add(30 * 24 * time.Hour)
	f.gh.account.Expires = &ends
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	facts := f.Facts()
	a := access(facts, "github")
	if a.Status != model.AccessOk || a.Account != "example-login" || !strings.Contains(a.Note, "example-login") || a.Expires == nil {
		t.Errorf("github = %+v", a)
	}
	if facts.Owner.Name != "example-login" {
		t.Errorf("owner = %+v", facts.Owner)
	}
	// connected, GitHub waits for the repositories the owner works on: a quiet step, not an error
	if c := capability(facts, "pulls"); c.State != model.CapOptional || c.Link != "#/settings/scope?at=repos" {
		t.Errorf("pull requests before any pick: %+v", c)
	}
	if err := f.do(t, action.Action{Type: "pick.set", Scope: "repo", ID: "example-org/shop", Mode: model.PickWorking}); err != nil {
		t.Fatal(err)
	}
	if capability(f.Facts(), "pulls").State != model.CapReady {
		t.Error("pull requests still ask for GitHub")
	}

	sealed, ok, _ := f.store.Secret("github")
	if !ok || strings.Contains(string(sealed), token) {
		t.Fatal("the token is not saved, or saved as it is")
	}
	if plain, err := f.vault.Open("github", sealed); err != nil || string(plain) != token {
		t.Errorf("the saved token does not open: %v", err)
	}
	list, _ := f.store.Integrations()
	for _, i := range list {
		if strings.Contains(i.Account+i.Note+i.Status, token) {
			t.Error("the token leaked into the connection record")
		}
	}

	if err := f.do(t, action.Action{Type: "integration.disconnect", ID: "github"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.store.Secret("github"); ok {
		t.Error("the token stayed after disconnecting")
	}
	if a := access(f.Facts(), "github"); a.Status != model.AccessMissing || a.Account != "" {
		t.Errorf("after disconnecting: %+v", a)
	}
}

func TestATokenIsSavedOnlyWhenGitHubAcceptsIt(t *testing.T) {
	cases := []struct {
		name string
		prep func(f *fixture)
		want string
	}{
		{"rejected", func(f *fixture) { f.gh.err = github.ErrRejected }, "did not accept"},
		{"unreachable", func(f *fixture) { f.gh.err = github.ErrUnreachable }, "could not be reached"},
		{"already ended", func(f *fixture) { past := f.clock.Add(-time.Hour); f.gh.account.Expires = &past }, "already ended"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newLive(t)
			c.prep(f)
			err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token})
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "nothing was saved") {
				t.Fatalf("err = %v", err)
			}
			if strings.Contains(err.Error(), token) {
				t.Error("the refusal quotes the token")
			}
			if _, ok, _ := f.store.Secret("github"); ok {
				t.Error("a token GitHub did not accept was saved")
			}
			if access(f.Facts(), "github").Status != model.AccessMissing {
				t.Error("GitHub is shown as connected")
			}
		})
	}
	f := newLive(t)
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "team-chat", Secret: token}); err == nil {
		t.Error("a token was accepted for something the app does not connect itself")
	}
	if len(f.gh.asked) != 0 {
		t.Error("the token was sent to GitHub although it was meant for something else")
	}
}

func TestGitHubStatusFollowsTheTokensEnd(t *testing.T) {
	f := newLive(t)
	ends := f.clock.Add(10 * 24 * time.Hour)
	f.gh.account.Expires = &ends
	f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token})

	status := func() string { return access(f.Facts(), "github").Status }
	if status() != model.AccessOk {
		t.Fatalf("ten days before the end: %s", status())
	}
	f.clock = ends.Add(-ExpiringWithin - time.Second)
	if status() != model.AccessOk {
		t.Errorf("just over three days before the end: %s", status())
	}
	f.clock = ends.Add(-ExpiringWithin)
	if status() != model.AccessExpiring {
		t.Errorf("three days before the end: %s", status())
	}
	f.clock = ends
	if status() != model.AccessExpired {
		t.Errorf("at the end: %s", status())
	}
	if c := capability(f.Facts(), "pulls"); c.State != model.CapNeeds || !strings.Contains(c.Text, "ended") {
		t.Errorf("an ended sign-in still counts as connected, or not as a step: %+v", c)
	}
}

func TestCheckingAgain(t *testing.T) {
	f := newLive(t)
	f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token})

	// No answer is not a refusal: the connection stays as it was.
	f.gh.err = github.ErrUnreachable
	f.do(t, action.Action{Type: "integration.check"})
	if access(f.Facts(), "github").Status != model.AccessOk {
		t.Error("the connection was dropped because GitHub could not be reached")
	}
	if last := f.gh.asked[len(f.gh.asked)-1]; last != token {
		t.Error("the check did not use the saved token")
	}

	f.gh.err = github.ErrRejected
	f.do(t, action.Action{Type: "integration.check"})
	if a := access(f.Facts(), "github"); a.Status != model.AccessExpired || a.Note != "GitHub: token not accepted" {
		t.Errorf("after GitHub refused the saved token: %+v", a)
	}

	f.gh.err = nil
	f.found[1].Installed, f.found[1].Version = true, "0.9.0"
	f.do(t, action.Action{Type: "integration.check"})
	got := f.Facts()
	if access(got, "github").Status != model.AccessOk || access(got, "codex").Status != model.AccessOk {
		t.Errorf("after everything works again: %+v", got.Accesses)
	}
}

func TestSettingsAreKept(t *testing.T) {
	f := newLive(t)
	theme, tracker := "dark", "github"
	sources := []model.AlertSource{{Kind: "chat", Place: "#alerts"}}
	if err := f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Theme: &theme, Tracker: &tracker, AlertSources: &sources}}); err != nil {
		t.Fatal(err)
	}
	again, err := New(f.o)
	if err != nil {
		t.Fatal(err)
	}
	s := again.Facts().Settings
	if s.Theme != "dark" || s.Tracker != "github" || len(s.AlertSources) != 1 || s.AlertSources[0].Place != "#alerts" || s.AlertSources[0].ID == "" || s.PingAfterDays != 2 {
		t.Errorf("settings = %+v", s)
	}
	if err := f.do(t, action.Action{Type: "settings.update"}); err == nil {
		t.Error("an empty change was accepted")
	}
}

func TestWhatIsNotBuiltIsRefusedNotPretended(t *testing.T) {
	f := newLive(t)
	for _, typ := range []string{"task.start", "pr.merge", "task.approve", "thread.publish", "review.submit", "demo.reset", "access.signIn"} {
		if err := f.do(t, action.Action{Type: typ, Task: "T-1", PR: "p", ID: "x"}); err == nil {
			t.Errorf("%s pretended to work", typ)
		}
	}
	if f.changes.Load() != 0 {
		t.Error("a refused action announced a change")
	}
	if _, ok := f.Diff("x"); ok {
		t.Error("a diff appeared from nowhere")
	}
}

// The rule the owner asked for: the app reads only what a connection exists
// for. Without a tracker no tasks are read; without a place for alerts no
// errors are read.
func TestCapabilitiesFollowConnections(t *testing.T) {
	state := func(in Inputs, id string) (string, string) {
		for _, c := range Capabilities(in) {
			if c.ID == id {
				// the line is a few words; the rest is its detail, one click away
				if len(c.Text) > 40 && !strings.Contains(c.Text, " · ") || strings.HasSuffix(c.Text, ".") && c.Waits == "" && c.ID != "assistant" {
					t.Errorf("%s: the line %q is not a short state", id, c.Text)
				}
				return c.State, c.Text + " | " + c.Detail
			}
		}
		t.Fatalf("no capability %q", id)
		return "", ""
	}
	cases := []struct {
		name  string
		in    Inputs
		id    string
		state string
		text  string
	}{
		{"nothing chosen: no assistant", Inputs{}, "assistant", model.CapNeeds, "Choose Claude Code or Codex"},
		{"agent chosen but missing", Inputs{Engine: "Codex"}, "assistant", model.CapNeeds, "Codex not found"},
		{"agent found", Inputs{Engine: "Codex", EngineOK: true}, "assistant", model.CapReady, "Codex answers"},
		{"the app's code is not named", Inputs{Engine: "Codex", EngineOK: true}, "app", model.CapOptional, "-source"},
		{"the app's code is named", Inputs{Engine: "Codex", EngineOK: true, Source: true}, "app", model.CapReady, "never publishes"},
		{"no agent, no changing the app", Inputs{Source: true}, "app", model.CapNeeds, "Choose Claude Code or Codex"},
		{"no code host: no pull requests", Inputs{}, "pulls", model.CapOptional, "Connect GitHub or GitLab"},
		{"a code host whose sign-in ended", Inputs{Ended: []string{"GitHub"}}, "pulls", model.CapNeeds, "The sign-in to GitHub ended"},
		{"two code hosts", Inputs{Hosts: []string{"GitHub", "GitLab"}}, "pulls", model.CapReady, "read from GitHub and GitLab"},
		{"GitHub connected", Inputs{Hosts: []string{"GitHub"}}, "pulls", model.CapReady, "read from GitHub"},
		{"a token that may not read them", Inputs{Hosts: []string{"GitHub"}, PullsRefused: sites[0].noAccess()}, "pulls", model.CapNeeds, "may not read pull requests"},
		{"tasks need an agent", Inputs{ReposNamed: true, Repos: 2}, "tasks", model.CapNeeds, "Choose Claude Code or Codex"},
		{"tasks need the folder of the repositories", Inputs{Engine: "Codex", EngineOK: true}, "tasks", model.CapOptional, "-repos"},
		{"a folder without repositories is not a step", Inputs{Engine: "Codex", EngineOK: true, ReposNamed: true}, "tasks", model.CapOptional, "No git repository"},
		{"GitHub connected, nothing picked: pull requests", Inputs{Hosts: []string{"GitHub"}, GitHub: true}, "pulls", model.CapOptional, "Pick your repositories"},
		{"GitHub and GitLab, nothing picked on GitHub", Inputs{Hosts: []string{"GitHub", "GitLab"}, GitHub: true}, "pulls", model.CapReady, "read from GitHub and GitLab"},
		{"GitHub with repositories picked", Inputs{Hosts: []string{"GitHub"}, GitHub: true, Picked: 2}, "pulls", model.CapReady, "read from GitHub"},
		{"GitHub connected, nothing picked: tasks", Inputs{Engine: "Codex", EngineOK: true, ReposNamed: true, GitHub: true}, "tasks", model.CapOptional, "Pick your repositories"},
		{"GitHub picked, no copy on this machine", Inputs{Engine: "Codex", EngineOK: true, GitHub: true, Picked: 1}, "tasks", model.CapOptional, "Tasks need a copy of the repo | Start the app with -repos"},
		{"GitHub picked, the app can get the copy", Inputs{Engine: "Codex", EngineOK: true, GitHub: true, Picked: 1, CanCopy: true}, "tasks", model.CapOptional, "Getting a copy"},
		{"a copy is being made", Inputs{Engine: "Codex", EngineOK: true, GitHub: true, Picked: 1, CanCopy: true, Copying: true}, "tasks", model.CapOptional, "Getting a copy"},
		{"a copy failed", Inputs{Engine: "Codex", EngineOK: true, GitHub: true, Picked: 1, CanCopy: true, CopyNote: "Could not get a copy of example-org/shop"}, "tasks", model.CapNeeds, "Could not get a copy of example-org/shop"},
		{"GitHub picked and a copy here", Inputs{Engine: "Codex", EngineOK: true, GitHub: true, Picked: 1, ReposNamed: true, Repos: 1}, "tasks", model.CapReady, "a second agent reviews"},
		{"a local folder alone still works", Inputs{Engine: "Codex", EngineOK: true, GitHub: true, ReposNamed: true, Repos: 3}, "tasks", model.CapReady, "a second agent reviews"},
		{"a tracker with nothing picked", Inputs{Tracker: "linear", TrackerName: "Linear", TrackerUnit: "teams", Engine: "Codex", EngineOK: true}, "tracker", model.CapOptional, "Pick your teams | Only the tasks of the teams you pick in Linear"},
		{"tasks the owner writes work", Inputs{Engine: "Codex", EngineOK: true, ReposNamed: true, Repos: 1}, "tasks", model.CapReady, "a second agent reviews"},
		{"a tracker is read through the agent", Inputs{Tracker: "other", TrackerName: "Another tracker", Engine: "Claude Code", EngineOK: true, ReposNamed: true, Repos: 1, ProjectsPicked: 1}, "tracker", model.CapReady, "tracker connected in Claude Code are being read"},
		{"a tracker that was read", Inputs{Tracker: "github", TrackerName: "GitHub Issues", TrackerEvery: "every 30 minutes", Engine: "Codex", EngineOK: true, ReposNamed: true, Repos: 1, TrackerRead: true, ProjectsPicked: 1}, "tracker", model.CapReady, "GitHub Issues, through Codex's connector are read every 30 minutes"},
		{"a tracker read only on refresh", Inputs{Tracker: "jira", TrackerName: "Jira", TrackerEvery: "when you press refresh", Engine: "Codex", EngineOK: true, ReposNamed: true, Repos: 1, TrackerRead: true, ProjectsPicked: 1}, "tracker", model.CapReady, "are read when you press refresh"},
		{"a tracker the agent has no connector for", Inputs{Tracker: "other", Engine: "Codex", EngineOK: true, ReposNamed: true, Repos: 1, TrackerNote: model.Note{Text: "Tracker: not connected", Detail: "No tracker is connected in Codex yet."}}, "tracker", model.CapNeeds, "Tracker: not connected | No tracker is connected in Codex yet."},
		{"a tracker without a connector leaves the tasks as they are", Inputs{Tracker: "linear", TrackerName: "Linear", Engine: "Codex", EngineOK: true, ReposNamed: true, Repos: 1, TrackerNote: model.Note{Text: "Linear isn't connected in Codex yet."}}, "tasks", model.CapReady, "never the default one."},
		{"no repositories and no tracker connector: the repositories alone", Inputs{Tracker: "linear", TrackerName: "Linear", Engine: "Codex", EngineOK: true, TrackerNote: model.Note{Text: "Linear isn't connected in Codex yet."}}, "tasks", model.CapOptional, "-repos"},
		{"no place for alerts: errors are not read", Inputs{Engine: "Codex", EngineOK: true}, "errors", model.CapOptional, "No source set"},
		{"no source for errors", Inputs{Engine: "Codex", EngineOK: true}, "errors", model.CapOptional, "you add in Settings"},
		{"alerts named, no agent", Inputs{Alerts: []sourceState{{Name: "#alerts"}}}, "errors", model.CapNeeds, "#alerts"},
		{"alerts named, agent found", Inputs{Alerts: []sourceState{{Name: "#alerts"}}, Engine: "Codex", EngineOK: true}, "errors", model.CapReady, "#alerts"},
		{"two sources, one read", Inputs{Alerts: []sourceState{{Name: "#alerts", Read: true}, {Name: "Sentry (acme)", Read: true}}, Engine: "Codex", EngineOK: true}, "errors", model.CapReady, "read from #alerts, Sentry (acme) through Codex"},
		{"alerts named, no chat connector", Inputs{Alerts: []sourceState{{Name: "#alerts", Note: model.Note{Text: "Team chat: not connected", Detail: "No team chat is connected in Codex yet."}}, {Name: "Sentry (acme)", Read: true}}, Engine: "Codex", EngineOK: true}, "errors", model.CapNeeds, "#alerts: not connected | Errors are read from #alerts, Sentry (acme) through Codex. #alerts: No team chat is connected in Codex yet."},
		{"chat needs an agent", Inputs{}, "chat", model.CapOptional, "team chat"},
		{"no chat connector", Inputs{Engine: "Codex", EngineOK: true, ChatNote: model.Note{Text: "Team chat: not connected", Detail: "No team chat is connected in Codex yet."}}, "chat", model.CapOptional, "Team chat: not connected | No team chat"},
		{"a chat connector that does not work", Inputs{Engine: "Codex", EngineOK: true, ChatNote: model.Note{Text: "Slack: not answering", Detail: "Slack is in Codex, but it didn't answer.", Broken: true}}, "chat", model.CapNeeds, "Slack: not answering | Slack is in Codex, but it didn't answer."},
		{"no tracker chosen", Inputs{Tracker: "none", Engine: "Codex", EngineOK: true}, "tracker", model.CapOptional, "Choose one in Settings"},
		{"a tracker chosen, no agent", Inputs{Tracker: "linear", TrackerName: "Linear"}, "tracker", model.CapNeeds, "Choose Claude Code or Codex"},
		{"overnight needs an agent", Inputs{Hosts: []string{"GitHub"}, Overnight: true}, "overnight", model.CapNeeds, "Choose"},
		{"overnight work is off", Inputs{Engine: "Codex", EngineOK: true}, "overnight", model.CapOptional, "Switch on Overnight work"},
		{"overnight work is on", Inputs{Engine: "Codex", EngineOK: true, Overnight: true, QuietFrom: "23:00", QuietTo: "07:00"}, "overnight", model.CapReady, "between 23:00 and 07:00"},
		{"the tracker overnight", Inputs{Engine: "Codex", EngineOK: true, Overnight: true, TrackerSync: true, Tracker: "trello"}, "overnight", model.CapReady, "The tracker is read then too"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, text := state(c.in, c.id)
			if got != c.state || !strings.Contains(text, c.text) {
				t.Errorf("state = %s, text = %q; want %s with %q", got, text, c.state, c.text)
			}
		})
	}
	// Only what the app does itself or really reads is ready; nothing else claims to be.
	for _, c := range Capabilities(Inputs{Engine: "Codex", EngineOK: true, Hosts: []string{"GitHub"}, Tracker: "github", Alerts: []sourceState{{Name: "#alerts"}}, ReposNamed: true, Repos: 1}) {
		if c.State == model.CapReady && c.ID != "assistant" && c.ID != "tasks" && c.ID != "pulls" && c.ID != "chat" && c.ID != "errors" && c.ID != "tracker" {
			t.Errorf("%s claims to be ready", c.ID)
		}
	}
}

func TestNewNeedsItsParts(t *testing.T) {
	if _, err := New(Options{}); err == nil || errors.Is(err, context.Canceled) {
		t.Errorf("a source was built from nothing: %v", err)
	}
}

// Only the main agent, and what the owner chose that does not work, is a
// step; what they have not set up is optional, and what waits only for the
// agent is not counted again.
func TestOnlyTheAgentAndWhatWasChosenAreSteps(t *testing.T) {
	steps := func(in Inputs) []string {
		var out []string
		for _, c := range Capabilities(in) {
			if c.State == model.CapNeeds && c.Waits == "" {
				out = append(out, c.ID)
			}
			if c.State == model.CapOptional && c.Waits != "" {
				t.Errorf("%s is optional and waits", c.ID)
			}
		}
		return out
	}
	cases := []struct {
		name string
		in   Inputs
		want []string
	}{
		{"nothing set up: the agent alone", Inputs{Tracker: "none"}, []string{"assistant"}},
		{"chosen parts wait for the agent", Inputs{Tracker: "linear", TrackerName: "Linear", Overnight: true, Source: true, ReposNamed: true, Alerts: []sourceState{{Name: "#alerts"}}}, []string{"assistant"}},
		{"an agent and nothing else: no step", Inputs{Engine: "Claude Code", EngineOK: true, Tracker: "none"}, nil},
		{"a chosen tracker that is not read", Inputs{Engine: "Claude Code", EngineOK: true, Tracker: "linear", TrackerName: "Linear", TrackerNote: model.Note{Text: "Linear isn't connected in Claude Code yet."}}, []string{"tracker"}},
	}
	for _, c := range cases {
		if got := steps(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%s: steps = %v, want %v", c.name, got, c.want)
		}
	}
	for _, c := range Capabilities(Inputs{Engine: "Claude Code", EngineOK: true, Tracker: "none"}) {
		if c.State == model.CapOptional && c.ID != "app" && c.ID != "tasks" && c.ID != "voice" && c.ID != "video" && c.Link == "" {
			t.Errorf("%s is optional with no place to set it up", c.ID)
		}
	}
}
