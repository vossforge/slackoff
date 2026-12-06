// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

const owner = "example-login"

func at(day, hour int) time.Time { return time.Date(2026, 3, day, hour, 0, 0, 0, time.UTC) }

// rounding is a pull request of the owner as GitHub would describe it:
// one reviewer asked for changes, one is asked and silent, a check fails,
// and one comment on the code waits for an answer.
func rounding() github.Pull {
	return github.Pull{Repo: "example-org/shop", Number: 12, Title: "Round prices once", Body: "Rounds at the end.", Link: "https://github.com/example-org/shop/pull/12",
		Author: owner, Head: "round-prices", Base: "main", HeadCommit: "abc123", DefaultBranch: "main", Created: at(1, 9), Updated: at(1, 11),
		CI: github.CheckFail, Checks: []github.Check{{Name: "lint", State: github.CheckOk}, {Name: "unit tests", State: github.CheckFail, Detail: "2 tests failed"}},
		Asked:   []github.Asked{{Login: "rosa-lin", Since: at(1, 10)}},
		Reviews: []github.Review{{Login: "sam-okoro", State: github.ReviewChanges, At: at(1, 11)}, {Login: "lint-helper", Bot: true, State: github.ReviewApproved, At: at(1, 11)}},
		Threads: []github.Thread{
			{ID: "T1", File: "price.txt", Line: 1, Opener: "sam-okoro", Last: "sam-okoro", Text: "Why round here?", At: at(1, 11), Link: "https://github.com/example-org/shop/pull/12#discussion_r1"},
			{ID: "T2", File: "price.txt", Line: 1, Opener: "sam-okoro", Last: owner, Text: "Because of the half cent.", At: at(1, 11)},
			{ID: "T3", Resolved: true, File: "price.txt", Line: 1, Last: "sam-okoro", Text: "Fine."},
			{ID: "T4", Bot: true, File: "price.txt", Line: 1, Last: "lint-helper", Text: "Line too long."},
		}}
}

func giftCards() github.Pull {
	return github.Pull{Repo: "example-org/shop", Number: 30, Title: "Add gift cards", Link: "https://github.com/example-org/shop/pull/30", Author: "rosa-lin",
		Head: "gift-cards", Base: "main", HeadCommit: "fff000", Updated: at(1, 8), Asked: []github.Asked{{Login: owner, Since: at(1, 7)}}}
}

// reading connects GitHub and reads it once.
func reading(t *testing.T, f *fixture, p github.Pulls) model.Facts {
	t.Helper()
	f.gh.set(p, nil)
	if _, ok, _ := f.store.Secret("github"); !ok {
		if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
			t.Fatal(err)
		}
	}
	// the owner works on every repository read here; workedOnTest says what is shown of the others
	for _, list := range [][]github.Pull{p.Mine, p.Asked, p.Merged} {
		for _, pr := range list {
			if err := f.do(t, action.Action{Type: "pick.set", Scope: "repo", ID: pr.Repo, Mode: model.PickWorking}); err != nil {
				t.Fatal(err)
			}
		}
	}
	return again(t, f)
}

// again is the owner's refresh, once the code hosts answered: it returns at
// once, and the pull requests land after.
func again(t *testing.T, f *fixture) model.Facts {
	t.Helper()
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the code hosts are read", func() bool { return !f.readingNow().Code })
	return f.Facts()
}

func hosted(f model.Facts, id string) *model.PullRequest {
	for i := range f.PullRequests {
		if f.PullRequests[i].ID == id {
			return &f.PullRequests[i]
		}
	}
	return nil
}

func TestPullRequestsAndReviewRequestsAreReadFromGitHub(t *testing.T) {
	f := newLive(t)
	facts := reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}, Asked: []github.Pull{giftCards()}})

	pr := hosted(facts, "example-org/shop#12")
	if pr == nil {
		t.Fatalf("the pull request is not shown: %+v", facts.PullRequests)
	}
	if !pr.Yours || pr.Task != "" || pr.Number != 12 || pr.State != model.PRChanges || pr.Tip != "abc123" || pr.Description != "Rounds at the end." || pr.Link == "" {
		t.Errorf("the pull request: %+v", pr)
	}
	if pr.CI.State != model.CIFail || len(pr.CI.Checks) != 2 || pr.CI.Checks[0].Name != "unit tests" || pr.CI.Checks[0].Detail != "2 tests failed" {
		t.Errorf("checks, failing first: %+v", pr.CI)
	}
	if len(pr.Reviewers) != 2 || pr.Reviewers[0] != (model.Reviewer{Person: "rosa-lin", Verdict: "silent", Since: at(1, 10)}) || pr.Reviewers[1].Person != "sam-okoro" || pr.Reviewers[1].Verdict != "changes" {
		t.Errorf("reviewers, without the automation account: %+v", pr.Reviewers)
	}
	if len(facts.ReviewerThreads) != 1 || facts.ReviewerThreads[0].ID != "T1" || facts.ReviewerThreads[0].PR != pr.ID || facts.ReviewerThreads[0].Status != model.ThreadOpen {
		t.Errorf("only the comment that waits for the owner is a thread: %+v", facts.ReviewerThreads)
	}
	if len(facts.ReviewRequests) != 1 {
		t.Fatalf("review requests: %+v", facts.ReviewRequests)
	}
	r := facts.ReviewRequests[0]
	if r.ID != "example-org/shop#30" || r.Author != "rosa-lin" || !r.Time.Equal(at(1, 7)) || r.Status != "new" || r.Verdict != nil || r.Drafts == nil || r.HeadCommit != "fff000" {
		t.Errorf("the review request: %+v", r)
	}
	if facts.CodeHost == nil || facts.CodeHost.ReadAt == nil || !facts.CodeHost.ReadAt.Equal(f.clock) || facts.CodeHost.Problem != "" {
		t.Errorf("how fresh it is: %+v", facts.CodeHost)
	}
	found := false
	for _, r := range facts.Repositories {
		found = found || r.Name == "example-org/shop" && r.DefaultBranch == "main"
	}
	if !found {
		t.Errorf("the repository and its default branch are not known: %+v", facts.Repositories)
	}

	// The rules see it as the owner's: a comment waits, so it is their turn.
	d := rules.Derive(&facts, f.clock)
	if v := d.PRs[pr.ID]; v.Turn != rules.Problem || v.Group != "problem" {
		t.Errorf("with a failing check: %+v", v)
	}
	if len(d.Home.Reviews) != 1 {
		t.Errorf("the review request does not wait on Home: %+v", d.Home)
	}
}

// A review asked of a team the owner is in is shown, marked so, and does
// not wait on Home; reviews GitHub did not let be read are said to be
// missing, not shown as none.
func TestAReviewAskedOfTheOwnersTeamIsQuietAndAMissingReadIsSaid(t *testing.T) {
	f := newLive(t)
	team := giftCards()
	team.Number, team.Asked, team.ForTeam = 31, []github.Asked{{Login: "Shop core"}}, true
	facts := reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}, Asked: []github.Pull{giftCards(), team}, AskedMissing: true})
	if len(facts.ReviewRequests) != 2 || facts.ReviewRequests[0].ForTeam || !facts.ReviewRequests[1].ForTeam {
		t.Fatalf("review requests: %+v", facts.ReviewRequests)
	}
	if d := rules.Derive(&facts, f.clock); len(d.Home.Reviews) != 1 || d.Home.Reviews[0] != facts.ReviewRequests[0].ID {
		t.Errorf("only the one asked in person waits on Home: %+v", d.Home.Reviews)
	}
	if facts.CodeHost == nil || !strings.Contains(facts.CodeHost.Asked, "could not be read from GitHub") || facts.CodeHost.Problem != "" {
		t.Errorf("the reviews not read are said to be missing: %+v", facts.CodeHost)
	}
}

func TestWhoseTurnAPullRequestOfTheOwnerIs(t *testing.T) {
	cases := []struct {
		name   string
		change func(*github.Pull)
		state  string
		turn   rules.Turn
		group  string
	}{
		{"a comment waits for an answer", func(p *github.Pull) { p.CI, p.Checks = github.CheckOk, nil }, model.PRChanges, rules.Mine, "mine"},
		{"changes are asked for", func(p *github.Pull) { p.CI, p.Checks, p.Threads = "", nil, nil }, model.PRChanges, rules.Mine, "mine"},
		{"reviewers are silent", func(p *github.Pull) { p.CI, p.Threads, p.Reviews = "", nil, nil }, model.PRPublished, rules.Colleagues, "waiting"},
		{"one approval is enough", func(p *github.Pull) {
			p.CI, p.Threads, p.Asked = github.CheckOk, nil, nil
			p.Reviews = []github.Review{{Login: "sam-okoro", State: github.ReviewApproved}}
		}, model.PRApproved, rules.Mine, "merge"},
		{"approved, checks still run", func(p *github.Pull) {
			p.CI, p.Threads, p.Reviews, p.Decision = github.CheckRunning, nil, nil, github.ReviewApproved
		}, model.PRApproved, rules.Colleagues, "waiting"},
		{"the owner's own review counts for nothing", func(p *github.Pull) {
			p.CI, p.Threads = "", nil
			p.Reviews = []github.Review{{Login: owner, State: github.ReviewApproved}}
		}, model.PRPublished, rules.Colleagues, "waiting"},
		{"approved, checks the token may not read", func(p *github.Pull) {
			p.CI, p.Checks, p.ChecksHidden, p.Threads, p.Reviews, p.Decision = "", nil, true, nil, nil, github.ReviewApproved
		}, model.PRApproved, rules.Mine, "merge"},
		{"a draft", func(p *github.Pull) { p.Draft, p.CI, p.Threads, p.Reviews = true, "", nil, nil }, model.PRDraft, rules.Idle, "draft"},
		{"a conflict", func(p *github.Pull) { p.Conflict, p.CI, p.Threads = true, "", nil }, model.PRChanges, rules.Problem, "problem"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newLive(t)
			p := rounding()
			c.change(&p)
			facts := reading(t, f, github.Pulls{Mine: []github.Pull{p}})
			pr := hosted(facts, "example-org/shop#12")
			if pr == nil || pr.State != c.state {
				t.Fatalf("state: %+v, want %s", pr, c.state)
			}
			if v := rules.Derive(&facts, f.clock).PRs[pr.ID]; v.Turn != c.turn || v.Group != c.group {
				t.Errorf("turn %s in group %q (%s); want %s in %q", v.Turn, v.Group, v.Text, c.turn, c.group)
			}
		})
	}
}

func TestATasksPullRequestIsShownOnTheTask(t *testing.T) {
	f, agent, shop := working(t)
	readyTask(t, f, agent)
	git(t, shop, "remote", "add", "origin", "https://github.com/Example-Org/shop.git")

	p := rounding()
	p.Head, p.CI, p.Checks, p.Threads = branch, "", nil, nil
	facts := reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	pr := hosted(facts, changes)
	if pr == nil || hosted(facts, "example-org/shop#12") != nil {
		t.Fatalf("the pull request is not the task's own: %+v", facts.PullRequests)
	}
	if pr.Task != taskKey || pr.Repo != "shop" || pr.Number != 12 || !pr.Yours || pr.State != model.PRChanges || pr.Tip == "abc123" || pr.Approved {
		t.Errorf("the task's pull request: %+v", pr)
	}
	if task := theTask(f); task.Stage != 3 || task.Closed {
		t.Errorf("the task: stage %d, closed %v", task.Stage, task.Closed)
	}
	d := rules.Derive(&facts, f.clock)
	if v := d.Tasks[taskKey]; v.Turn != rules.Mine || len(v.Actions) != 1 || v.Actions[0].Kind != "changes" {
		t.Errorf("changes were asked for, so the task waits for the owner: %+v", v)
	}
	if files, ok := f.Diff(changes); !ok || len(files) != 1 || len(f.gh.diffs) != 0 {
		t.Errorf("its changes are read in the task's folder, not from GitHub: %v, asked GitHub for %v", ok, f.gh.diffs)
	}

	// Merged: the task is done, also when the pull request is only among the merged ones.
	p.Merged = true
	facts = reading(t, f, github.Pulls{Merged: []github.Pull{p, {Repo: "example-org/shop", Number: 3, Head: "something-else", Merged: true}}})
	if pr := hosted(facts, changes); pr == nil || pr.State != model.PRMerged || len(facts.PullRequests) != 1 {
		t.Errorf("after the merge: %+v", facts.PullRequests)
	}
	if task := theTask(f); task.Stage != 5 || !task.Closed {
		t.Errorf("the task after the merge: stage %d, closed %v", task.Stage, task.Closed)
	}
}

func TestOnePullRequestComesAfterAnother(t *testing.T) {
	f := newLive(t)
	first, second := rounding(), rounding()
	second.Number, second.Head, second.Base = 13, "round-prices-docs", "round-prices"
	facts := reading(t, f, github.Pulls{Mine: []github.Pull{second, first}})
	if pr := hosted(facts, "example-org/shop#13"); pr == nil || pr.After != "example-org/shop#12" {
		t.Errorf("the second one: %+v", pr)
	}
	if pr := hosted(facts, "example-org/shop#12"); pr == nil || pr.After != "" {
		t.Errorf("the first one: %+v", pr)
	}
}

func TestWhenGitHubDoesNotAnswerTheLastReadingStays(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	read := f.clock
	f.clock = f.clock.Add(time.Hour)

	f.gh.set(github.Pulls{}, github.ErrUnreachable)
	facts := again(t, f)
	if hosted(facts, "example-org/shop#12") == nil || facts.CodeHost.Problem == "" || !facts.CodeHost.ReadAt.Equal(read) {
		t.Errorf("no answer: %d pull requests, %+v", len(facts.PullRequests), facts.CodeHost)
	}
	if a := access(facts, "github"); a.Status != model.AccessOk {
		t.Errorf("no answer is not a refusal: %+v", a)
	}

	f.gh.set(github.Pulls{}, github.ErrRefused)
	facts = again(t, f)
	if len(facts.PullRequests) != 0 || capability(facts, "pulls").State != model.CapNeeds || facts.CodeHost.Problem == "" {
		t.Errorf("a token that may not read them: %d pull requests, %+v, %+v", len(facts.PullRequests), capability(facts, "pulls"), facts.CodeHost)
	}

	f.gh.set(github.Pulls{Mine: []github.Pull{rounding()}}, nil)
	if facts = again(t, f); hosted(facts, "example-org/shop#12") == nil || facts.CodeHost.Problem != "" || capability(facts, "pulls").State != model.CapReady {
		t.Errorf("after GitHub answers again: %+v", facts.CodeHost)
	}

	f.gh.set(github.Pulls{}, github.ErrRejected)
	f.gh.err = nil // asked who the token belongs to, GitHub still answers; asked for pull requests, it refuses the token
	facts = again(t, f)
	if len(facts.PullRequests) != 0 || access(facts, "github").Status != model.AccessExpired || facts.CodeHost != nil {
		t.Errorf("a token GitHub no longer accepts: %d pull requests, %+v", len(facts.PullRequests), access(facts, "github"))
	}
}

func TestDisconnectingForgetsWhatWasRead(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}, Asked: []github.Pull{giftCards()}})

	// A reading that is still under way when the owner disconnects belongs to nobody.
	hold := make(chan struct{})
	f.gh.mu.Lock()
	f.gh.wait = hold
	f.gh.mu.Unlock()
	done := make(chan struct{})
	go func() { f.readHub(githubID); close(done) }()
	for range 200 {
		f.mu.Lock()
		busy := f.hubs[githubID].loading
		f.mu.Unlock()
		if busy {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := f.do(t, action.Action{Type: "integration.disconnect", ID: "github"}); err != nil {
		t.Fatal(err)
	}
	close(hold)
	<-done

	facts := f.Facts()
	if len(facts.PullRequests)+len(facts.ReviewRequests)+len(facts.ReviewerThreads) != 0 || facts.CodeHost != nil {
		t.Errorf("after disconnecting: %+v, %+v", facts.PullRequests, facts.ReviewRequests)
	}
	if _, ok := f.Diff("example-org/shop#12"); ok {
		t.Error("changes are still served after disconnecting")
	}
	f.mu.Lock()
	kept := len(f.hubs[githubID].pulls.Mine) + len(f.hubs[githubID].pulls.Asked)
	f.mu.Unlock()
	if kept != 0 {
		t.Error("a late answer was kept after disconnecting")
	}
}

func TestChangesAreReadFromGitHubOncePerCommit(t *testing.T) {
	f := newLive(t)
	p := rounding()
	reading(t, f, github.Pulls{Mine: []github.Pull{p}, Asked: []github.Pull{giftCards()}})
	for range 2 {
		files, ok := f.Diff("example-org/shop#12")
		if !ok || len(files) != 1 || files[0].Name != "price.txt" || files[0].Added != 1 || files[0].Removed != 1 {
			t.Fatalf("the changes: %+v, %v", files, ok)
		}
	}
	if _, ok := f.Diff("example-org/shop#30"); !ok {
		t.Error("the changes of a pull request the owner is asked about are not served")
	}
	if len(f.gh.diffs) != 2 {
		t.Errorf("GitHub was asked for %v", f.gh.diffs)
	}
	p.HeadCommit = "abc124"
	reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	f.Diff("example-org/shop#12")
	if len(f.gh.diffs) != 3 {
		t.Errorf("after a new commit GitHub was asked for %v", f.gh.diffs)
	}
	if _, ok := f.Diff("example-org/shop#999"); ok {
		t.Error("a pull request nobody read has changes")
	}
	if _, ok := f.Diff("example-org/shop#30"); ok {
		t.Error("a pull request that is no longer listed has changes")
	}
}

func TestAnOldReadingIsRenewedInTheBackground(t *testing.T) {
	f := newLive(t)
	f.gh.set(github.Pulls{Mine: []github.Pull{rounding()}}, nil)
	if err := f.do(t, action.Action{Type: "pick.set", Scope: "repo", ID: rounding().Repo, Mode: model.PickWorking}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	if facts := f.Facts(); len(facts.PullRequests) != 0 || facts.CodeHost == nil || !facts.CodeHost.Reading {
		t.Fatalf("the first look does not wait for GitHub: %+v", facts.CodeHost)
	}
	// Waits for the reading itself: other background looks also tell of
	// changes, and may do so before the reading lands.
	until(t, "the reading lands", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		h := f.hubs[githubID]
		return !h.loading && len(h.pulls.Mine) > 0
	})
	facts := f.Facts()
	if hosted(facts, "example-org/shop#12") == nil || facts.CodeHost.Reading {
		t.Fatalf("the reading did not arrive: %+v", facts.CodeHost)
	}
	f.Facts()
	f.gh.mu.Lock()
	n := f.gh.readings
	f.gh.mu.Unlock()
	if n != 1 {
		t.Errorf("a fresh reading was asked for again: GitHub was asked %d times", n)
	}
}

func TestAPullRequestCarriesItsCommitsNewestFirstWithLinks(t *testing.T) {
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	p := host.Pull{Repo: "example-org/shop", Number: 12, Title: "Round prices once", HistoryCount: 42,
		History: []host.Commit{{Hash: "4567def", Title: "tidy", Author: "example-login", Time: at, Link: "https://github.com/example-org/shop/commit/4567def"},
			{Hash: "0123abc", Title: "KITE-12 round once", Author: "Example Owner", Time: at.Add(-time.Hour)}}}
	pr := hostedPull(sites[0], p, "example-login")
	if pr.HistoryCount != 42 || len(pr.History) != 2 || pr.History[0].Hash != "4567def" || pr.History[0].Link == "" || pr.History[0].Author != "example-login" {
		t.Fatalf("the commits: %d %+v", pr.HistoryCount, pr.History)
	}
	local := linked([]model.Commit{{Hash: "beef001", Title: "not pushed", Unpushed: true}, {Hash: "4567d", Title: "tidy"}}, pr.History)
	if local[0].Link != "" || local[1].Link != pr.History[0].Link || local[1].Author != "example-login" {
		t.Errorf("the folder's commits get the code host's links: %+v", local)
	}
}
