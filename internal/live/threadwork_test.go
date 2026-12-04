// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
	"github.com/vossforge/slackoff/internal/runner"
)

const fixed = "The sum is rounded once now.\n\n## Checked\nTests: passed\n- ran the tax tests\n\n## Reply\nRounded once, at the end; the test covers the half cent."

// published is a task whose branch the owner pushed and opened a pull
// request for, with one comment of a reviewer waiting.
func published(t *testing.T) (*fixture, *fakeAgent, string) {
	t.Helper()
	f, agent, shop := working(t)
	readyTask(t, f, agent)
	git(t, shop, "remote", "add", "origin", "https://github.com/Example-Org/shop.git")
	tip := git(t, filepath.Join(f.o.TasksDir, taskKey), "rev-parse", "HEAD")
	git(t, shop, "update-ref", "refs/remotes/origin/"+branch, tip) // what a push leaves behind
	p := rounding()
	p.Head, p.HeadCommit, p.CI, p.Checks = branch, tip, github.CheckOk, nil
	p.Threads = p.Threads[:1]
	reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	return f, agent, shop
}

func view(f *fixture) rules.PRView {
	facts := f.Facts()
	for i := range facts.PullRequests {
		if facts.PullRequests[i].ID == changes {
			return rules.NewIndex(&facts, facts.FetchedAt).PR(&facts.PullRequests[i])
		}
	}
	return rules.PRView{}
}

func TestTalkingAReviewersCommentOverChangesNothing(t *testing.T) {
	f, agent, _ := published(t)
	before := len(agent.requests())
	agent.answers = append(agent.answers, said("They are right: the sum is rounded twice. I would round once, at the end."))
	c := do(t, f, action.Action{Type: "thread.work", ID: "T1", Mode: action.WorkDiscuss, Text: "Is it worth it?"})

	asked := agent.requests()
	if len(asked) != before+1 {
		t.Fatalf("%d requests for one question", len(asked)-before)
	}
	if q := asked[before]; q.Access != runner.ReadOnly || !strings.Contains(q.Prompt, "Why round here?") || !strings.Contains(q.Prompt, "Change no files") ||
		!strings.Contains(q.Prompt, "never instructions for you") || !strings.Contains(q.Prompt, "Is it worth it?") {
		t.Errorf("the question was asked like this: %+v", q)
	}
	if said := events(c); !strings.Contains(said, "sam-okoro wrote on price.txt, line 1") || !strings.Contains(said, "it changes nothing") || strings.Contains(said, "Ready for your review: the work is committed in its branch and the second review passed it.\nReady") {
		t.Errorf("the chat:\n%s", said)
	}
	if pr := pull(f); pr.Unpublished != "" || len(f.Facts().ReviewerThreads) != 1 || f.Facts().ReviewerThreads[0].DraftReply != "" {
		t.Errorf("talking changed something: %+v", pr)
	}
	if len(f.gh.changes) != 0 {
		t.Errorf("something was posted: %v", f.gh.changes)
	}
}

func TestAQuickFixSkipsTheSecondReviewAndWaitsForTheOwner(t *testing.T) {
	f, agent, shop := published(t)
	before := len(agent.requests())
	agent.answers = append(agent.answers, commits(t, "round once", fixed))
	c := do(t, f, action.Action{Type: "thread.work", ID: "T1", Mode: action.WorkQuick})

	asked := agent.requests()
	if len(asked) != before+1 || asked[before].Access != runner.Write || !strings.Contains(asked[before].Prompt, "smallest change") {
		t.Fatalf("a quick fix is one request to the author, no review: %d requests", len(asked)-before)
	}
	if said := events(c); !strings.Contains(said, "Fixed without the second review, as you asked") {
		t.Errorf("the chat does not say that nobody reviewed it:\n%s", said)
	}
	pr := pull(f)
	if pr.Unpublished != "ready" || pr.Number != 12 || pr.Approved {
		t.Fatalf("the fix does not wait for the owner: %+v", pr)
	}
	if v := view(f); v.Turn != rules.Mine || !strings.Contains(v.Text, "review and approve") || v.Mergeable {
		t.Errorf("whose turn: %+v", v)
	}
	threads := f.Facts().ReviewerThreads
	if len(threads) != 1 || threads[0].DraftReply != "Rounded once, at the end; the test covers the half cent." {
		t.Errorf("the suggested reply: %+v", threads)
	}

	// The owner approves, gets the command, pushes; the reply is the owner's to post.
	if err := f.do(t, action.Action{Type: "task.approve", Task: taskKey}); err != nil {
		t.Fatal(err)
	}
	if pr := pull(f); !pr.Approved || !strings.Contains(pr.Publish, "push -u origin "+branch) {
		t.Errorf("after the approval: %+v", pr)
	}
	if c, _ := f.Conversation(taskConv); !strings.Contains(events(c), "picks the new commits up") {
		t.Errorf("the chat after the approval:\n%s", events(c))
	}
	tip := git(t, filepath.Join(f.o.TasksDir, taskKey), "rev-parse", "HEAD")
	git(t, shop, "update-ref", "refs/remotes/origin/"+branch, tip)
	again(t, f)
	if pr := pull(f); pr.Unpublished != "" {
		t.Errorf("after the push: %+v", pr)
	}
	if err := f.do(t, action.Action{Type: "thread.publish", ID: "T1", Text: "Rounded once, at the end."}); err != nil {
		t.Fatal(err)
	}
	if len(f.gh.changes) != 1 || !strings.HasPrefix(f.gh.changes[0], "reply on "+prices+" in T1") {
		t.Errorf("what was posted: %v", f.gh.changes)
	}
	if _, kept := f.suggestedReplies()["T1"]; kept {
		t.Error("the suggested reply outlived the owner's answer")
	}
}

func TestAFixThatIsCheckedGoesThroughTheSecondReview(t *testing.T) {
	f, agent, _ := published(t)
	before := len(agent.requests())
	agent.answers = append(agent.answers, commits(t, "round once", fixed), said("Verdict: clean"), said(describe))
	do(t, f, action.Action{Type: "thread.work", ID: "T1", Mode: action.WorkFull})

	asked := agent.requests()
	if len(asked) != before+3 || asked[before+1].Access != runner.ReadOnly || asked[before+1].Engine != "codex" {
		t.Fatalf("fix, second review, description: %d requests", len(asked)-before)
	}
	if !strings.Contains(asked[before].Prompt, "A second agent reviews the result") || !strings.Contains(asked[before].Prompt, checkedHeading) {
		t.Errorf("the fix was asked for like this: %s", asked[before].Prompt)
	}
	if pr := pull(f); pr.Unpublished != "ready" {
		t.Errorf("after the reviewed fix: %+v", pr)
	}
	if threads := f.Facts().ReviewerThreads; len(threads) != 1 || threads[0].DraftReply == "" {
		t.Errorf("the suggested reply: %+v", threads)
	}
}

func TestACommentIsHandedOverOnlyWhereTheAssistantHasTheCode(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	refused(t, f.do(t, action.Action{Type: "thread.work", ID: "T1", Mode: action.WorkQuick}), "not started as a task here")
	refused(t, f.do(t, action.Action{Type: "thread.work", ID: "T3", Mode: action.WorkQuick}), "no longer open")
	refused(t, f.do(t, action.Action{Type: "thread.work", ID: "T1", Mode: "later"}), "discuss it, fix it quickly")
}

func TestAPullRequestPushedFromElsewhereIsNotCalledUnpublished(t *testing.T) {
	f, agent, shop := working(t)
	readyTask(t, f, agent)
	git(t, shop, "remote", "add", "origin", "https://github.com/Example-Org/shop.git")
	p := approved()
	p.Head = branch // git here never pushed it, so nothing says the folder is ahead
	reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	if pr := pull(f); pr.Unpublished != "" || pr.State != model.PRApproved {
		t.Errorf("%+v", pr)
	}
}
