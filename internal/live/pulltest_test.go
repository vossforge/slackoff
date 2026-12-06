// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

func TestRunningTheChecksAgainAsksTheCodeHostAndShowsItWasAsked(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	pr := hosted(f.Facts(), prices)
	if pr == nil || !pr.CI.Again || pr.CI.Rerunning {
		t.Fatalf("a failed check offers no run again: %+v", pr)
	}
	if err := f.do(t, action.Action{Type: "pr.rerunChecks", PR: prices}); err != nil {
		t.Fatal(err)
	}
	if want := "rerun checks of " + prices + " at abc123"; len(f.gh.changes) != 1 || f.gh.changes[0] != want {
		t.Errorf("the code host was asked: %v", f.gh.changes)
	}
	if pr := hosted(f.Facts(), prices); !pr.CI.Rerunning || pr.CI.Again {
		t.Errorf("being asked does not show: %+v", pr.CI)
	}

	// Once the code host says they run, its own state shows.
	p := rounding()
	p.CI, p.Checks = github.CheckRunning, []github.Check{{Name: "unit tests", State: github.CheckRunning}}
	reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	if pr := hosted(f.Facts(), prices); pr.CI.Rerunning || pr.CI.Again || pr.CI.State != model.CIRunning {
		t.Errorf("while they run: %+v", pr.CI)
	}
	refused(t, f.do(t, action.Action{Type: "pr.rerunChecks", PR: prices}), "running already")
}

func TestChecksThatPassedAreNotRunAgainAndARefusalIsOneLine(t *testing.T) {
	f := newLive(t)
	p := rounding()
	p.CI, p.Checks = github.CheckOk, []github.Check{{Name: "lint", State: github.CheckOk}}
	reading(t, f, github.Pulls{Mine: []github.Pull{p}, Asked: []github.Pull{giftCards()}})
	if pr := hosted(f.Facts(), prices); pr.CI.Again {
		t.Errorf("passed checks offer a run again: %+v", pr.CI)
	}
	refused(t, f.do(t, action.Action{Type: "pr.rerunChecks", PR: prices}), "No check failed")
	refused(t, f.do(t, action.Action{Type: "pr.rerunChecks", PR: gifts}), "")

	p.Checks = []github.Check{{Name: "deploy", State: github.CheckSkipped, Stale: true}}
	reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	if pr := hosted(f.Facts(), prices); !pr.CI.Again {
		t.Errorf("a stale check offers no run again: %+v", pr.CI)
	}
	f.gh.changeErr = host.Refused{Reason: "Resource not accessible by integration"}
	err := f.do(t, action.Action{Type: "pr.rerunChecks", PR: prices})
	refused(t, err, "Resource not accessible by integration")
	if err != nil && strings.Contains(err.Error(), "\n") {
		t.Errorf("a refusal is not one line: %q", err)
	}
	if pr := hosted(f.Facts(), prices); pr.CI.Rerunning {
		t.Error("a refused run again shows as asked")
	}
}

// testable is the owner's pull request of mia/footer and a colleague's
// one of main, both on a code host whose repository has their heads under
// the code host's own refs.
func testable(t *testing.T) (*fixture, *fakeAgent) {
	t.Helper()
	f, agent, remote, p := ownConflict(t)
	git(t, remote, "update-ref", "refs/pull/12/head", p.HeadCommit)
	g := giftCards()
	g.HeadCommit = git(t, remote, "rev-parse", "main")
	git(t, remote, "update-ref", "refs/pull/30/head", g.HeadCommit)
	reading(t, f, github.Pulls{Mine: []github.Pull{p}, Asked: []github.Pull{g}})
	return f, agent
}

// tests is an agent that reads the file it was given and reports.
func tests(t *testing.T, seen *runner.Request, footer *string) answer {
	return func(_ context.Context, req runner.Request, _ func(string)) (runner.Result, error) {
		*seen = req
		b, err := os.ReadFile(filepath.Join(req.Dir, "footer.txt"))
		if err != nil {
			t.Error(err)
		}
		*footer = string(b)
		return runner.Result{Answer: "All pass: make test and make lint.", Tokens: 5}, nil
	}
}

func TestTheAssistantTestsTheHeadOfAnOwnPullRequestAndReportsInItsConversation(t *testing.T) {
	f, agent := testable(t)
	started, release := make(chan struct{}), make(chan struct{})
	var req runner.Request
	var footer string
	report := tests(t, &req, &footer)
	agent.answers = append(agent.answers, func(ctx context.Context, r runner.Request, step func(string)) (runner.Result, error) {
		close(started)
		<-release
		return report(ctx, r, step)
	})
	if err := f.do(t, action.Action{Type: "pr.test", PR: prices}); err != nil {
		t.Fatal(err)
	}
	<-started
	if pr := hosted(f.Facts(), prices); !pr.Testing {
		t.Error("the run does not show")
	}
	refused(t, f.do(t, action.Action{Type: "pr.test", PR: prices}), "testing it already")
	close(release)

	c := settled(t, f, "pr:"+prices)
	until(t, "the run ends", func() bool { return !hosted(f.Facts(), prices).Testing })
	if said := spoken(c); !strings.Contains(said, "owner: "+testAsked) || !strings.Contains(said, "assistant: All pass: make test and make lint.") {
		t.Errorf("the conversation:\n%s", said)
	}
	if r := hosted(f.Facts(), prices).Tested; r == nil || r.Problem || r.Text != "All pass: make test and make lint." || r.Commit == "" {
		t.Errorf("the report does not show: %+v", r)
	}
	if footer != "links: home, about\n" {
		t.Errorf("it tested another commit: %q", footer)
	}
	if req.Access != runner.Write || req.Push != "" || strings.Contains(strings.Join(req.Env, " "), token) {
		t.Errorf("the run may push, or has the token: %+v", req)
	}
	if !strings.Contains(req.Prompt, "do not push") || !strings.Contains(req.Prompt, "language the owner writes") {
		t.Errorf("the assistant was asked: %s", req.Prompt)
	}
	if _, err := os.Stat(req.Dir); !os.IsNotExist(err) {
		t.Errorf("the folder is left behind: %v", err)
	}
	if len(f.gh.changes) != 0 {
		t.Errorf("something was posted: %v", f.gh.changes)
	}
}

func TestTheAssistantTestsAPullRequestTheOwnerReviews(t *testing.T) {
	f, agent := testable(t)
	var req runner.Request
	var footer string
	agent.answers = append(agent.answers, tests(t, &req, &footer))
	if err := f.do(t, action.Action{Type: "pr.test", PR: gifts}); err != nil {
		t.Fatal(err)
	}
	until(t, "the run ends", func() bool {
		for _, r := range f.Facts().ReviewRequests {
			if r.ID == gifts {
				return !r.Testing
			}
		}
		return false
	})
	for _, r := range f.Facts().ReviewRequests {
		if r.ID == gifts && (r.Tested == nil || r.Tested.Problem) {
			t.Errorf("the review's report does not show: %+v", r.Tested)
		}
	}
	c := settled(t, f, reviewPrefix+gifts)
	if said := spoken(c); !strings.Contains(said, "assistant: All pass") {
		t.Errorf("the review's conversation:\n%s", said)
	}
	if footer != "links: home, help\n" {
		t.Errorf("it tested another commit: %q", footer)
	}
	if c, _ := f.Conversation("pr:" + prices); len(c.Turns) != 0 {
		t.Errorf("the report went elsewhere too: %+v", c.Turns)
	}
	if len(f.gh.changes) != 0 {
		t.Errorf("something was posted: %v", f.gh.changes)
	}
}

func TestATestRunThatCannotFetchSaysWhy(t *testing.T) {
	f, agent := testable(t)
	refused(t, f.do(t, action.Action{Type: "pr.test", PR: "example-org/shop#77"}), "no longer among")
	// The code host has no ref for it: the fetch fails, the agent never runs.
	p := rounding()
	p.Number, p.Link = 13, "https://github.com/example-org/shop/pull/13"
	reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	if err := f.do(t, action.Action{Type: "pr.test", PR: "example-org/shop#13"}); err != nil {
		t.Fatal(err)
	}
	c := settled(t, f, "pr:example-org/shop#13")
	until(t, "the run ends", func() bool { return !hosted(f.Facts(), "example-org/shop#13").Testing })
	c, _ = f.Conversation("pr:example-org/shop#13")
	if said := spoken(c); !strings.Contains(said, "event: ") {
		t.Errorf("no reason was given:\n%s", said)
	}
	if r := hosted(f.Facts(), "example-org/shop#13").Tested; r == nil || !r.Problem || r.Text == "" {
		t.Errorf("the reason does not show: %+v", r)
	}
	if len(agent.requests()) != 0 {
		t.Errorf("the assistant ran: %+v", agent.requests())
	}
}

func TestATestRunAfterAFailedOneGetsAStrongerModel(t *testing.T) {
	f, agent := testable(t)
	ended := func() bool {
		for _, r := range f.Facts().ReviewRequests {
			if r.ID == gifts {
				return !r.Testing && r.Tested != nil
			}
		}
		return false
	}
	agent.answers = append(agent.answers, says(runner.Result{}, errors.New("the agent stopped")))
	if err := f.do(t, action.Action{Type: "pr.test", PR: gifts}); err != nil {
		t.Fatal(err)
	}
	until(t, "the failed run ends", ended)
	var req runner.Request
	var footer string
	agent.answers = append(agent.answers, tests(t, &req, &footer))
	until(t, "a second run is possible", func() bool { return f.do(t, action.Action{Type: "pr.test", PR: gifts}) == nil })
	until(t, "the second run ends", func() bool { return req.Prompt != "" })
	if got := models(agent.requests()); len(got) != 2 || got[0] != "sonnet" || got[1] != "fable" {
		t.Errorf("the runs were made with %q", got)
	}
}
