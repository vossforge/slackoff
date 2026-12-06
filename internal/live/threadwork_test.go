// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/repo"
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

func threadOf(f *fixture) model.ReviewerThread {
	if threads := f.Facts().ReviewerThreads; len(threads) == 1 {
		return threads[0]
	}
	return model.ReviewerThread{}
}

func TestAFixThatLeavesNothingCommittedDraftsNoReply(t *testing.T) {
	for name, answer := range map[string]func(t *testing.T) answer{
		"no commit": func(*testing.T) answer { return said(fixed) },
		"not committed": func(t *testing.T) answer {
			return func(_ context.Context, req runner.Request, _ func(string)) (runner.Result, error) {
				os.WriteFile(filepath.Join(req.Dir, "tax.txt"), []byte("rate 20, rounded once\n"), 0o644)
				return runner.Result{Answer: fixed, Session: "s-1"}, nil
			}
		},
	} {
		for _, mode := range []string{action.WorkQuick, action.WorkFull} {
			t.Run(name+" "+mode, func(t *testing.T) {
				f, agent, _ := published(t)
				before := len(agent.requests())
				agent.answers = append(agent.answers, answer(t))
				c := do(t, f, action.Action{Type: "thread.work", ID: "T1", Mode: mode})
				if n := len(agent.requests()) - before; n != 1 {
					t.Errorf("%d requests: nothing committed is reviewed or described", n)
				}
				if th := threadOf(f); th.DraftReply != "" || th.FixPending {
					t.Errorf("a reply that claims a fix the code does not have: %+v", th)
				}
				if task := theTask(f); !strings.Contains(task.Problem, "not committed") {
					t.Errorf("the task does not say the change is not committed: %q", task.Problem)
				}
				if said := events(c); !strings.Contains(said, "not committed") || strings.Contains(said, "Fixed without the second review") {
					t.Errorf("the chat:\n%s", said)
				}
				refused(t, f.do(t, action.Action{Type: "thread.pushReply", ID: "T1", Text: "Fixed."}), "no fix to push")
			})
		}
	}
}

func TestTalkingItOverSuggestsNoReply(t *testing.T) {
	f, agent, _ := published(t)
	before := len(agent.requests())
	agent.answers = append(agent.answers, said("They are right.\n\n## Reply\nFixed: rounded once."))
	do(t, f, action.Action{Type: "thread.work", ID: "T1", Mode: action.WorkDiscuss})
	if q := agent.requests()[before]; strings.Contains(q.Prompt, replyHeading) {
		t.Errorf("talking it over asks for a reply to post: %s", q.Prompt)
	}
	if th := threadOf(f); th.DraftReply != "" || th.FixPending {
		t.Errorf("talking it over drafted a reply: %+v", th)
	}
	refused(t, f.do(t, action.Action{Type: "thread.pushReply", ID: "T1", Text: "Fixed."}), "no fix to push")
}

func TestTheOwnerPushesTheFixAndPostsTheReplyWithOneClick(t *testing.T) {
	f, agent, _ := published(t)
	folder := filepath.Join(f.o.TasksDir, taskKey)
	there := t.TempDir()
	remote := filepath.Join(there, "shop.git")
	git(t, there, "init", "-q", "--bare", "-b", "main", remote)
	git(t, folder, "push", "-q", remote, "HEAD:refs/heads/"+branch)
	was := fixRemote
	fixRemote = func(siteID, _, _, tok string) repo.Remote {
		if siteID != githubID || tok != token {
			t.Errorf("pushed to %s with another token", siteID)
		}
		return repo.Remote{URL: remote}
	}
	t.Cleanup(func() { fixRemote = was })
	head := git(t, remote, "rev-parse", branch)

	agent.answers = append(agent.answers, commits(t, "round once", fixed))
	do(t, f, action.Action{Type: "thread.work", ID: "T1", Mode: action.WorkQuick})
	th := threadOf(f)
	if th.DraftReply == "" || !th.FixPending {
		t.Fatalf("the drafted reply does not wait for its fix: %+v", th)
	}
	if git(t, remote, "rev-parse", branch) != head || len(f.gh.changes) != 0 {
		t.Fatal("something was pushed or posted before the owner pressed")
	}

	if err := f.do(t, action.Action{Type: "thread.pushReply", ID: "T1", Text: th.DraftReply}); err != nil {
		t.Fatal(err)
	}
	if tip := git(t, folder, "rev-parse", "HEAD"); git(t, remote, "rev-parse", branch) != tip {
		t.Error("the fix was not pushed")
	}
	if refs := git(t, remote, "for-each-ref", "--format=%(refname)"); refs != "refs/heads/"+branch {
		t.Errorf("other refs were pushed: %s", refs)
	}
	if len(f.gh.changes) != 1 || !strings.HasPrefix(f.gh.changes[0], "reply on "+prices+" in T1") {
		t.Errorf("what was posted: %v", f.gh.changes)
	}
	if pr := pull(f); pr.Unpublished != "" {
		t.Errorf("after the push: %+v", pr)
	}
	if _, kept := f.suggestedReplies()["T1"]; kept {
		t.Error("the suggested reply outlived the owner's answer")
	}
}

func TestTheReplyWaitsWhenThePushIsRefused(t *testing.T) {
	f, agent, _ := published(t)
	was := fixRemote
	fixRemote = func(_, _, _, _ string) repo.Remote { return repo.Remote{URL: filepath.Join(t.TempDir(), "none.git")} }
	t.Cleanup(func() { fixRemote = was })
	agent.answers = append(agent.answers, commits(t, "round once", fixed))
	do(t, f, action.Action{Type: "thread.work", ID: "T1", Mode: action.WorkQuick})

	refused(t, f.do(t, action.Action{Type: "thread.pushReply", ID: "T1", Text: "Rounded once."}), "the reply was not posted")
	if len(f.gh.changes) != 0 {
		t.Errorf("the reply was posted without its fix: %v", f.gh.changes)
	}
	if th := threadOf(f); th.DraftReply == "" || !th.FixPending {
		t.Errorf("the reply and its state are gone: %+v", th)
	}
}
