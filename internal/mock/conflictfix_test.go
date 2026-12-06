// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
)

const ownConflicted = "lantern/web#391"

func fixOf(h *harness, id string) *model.PullRequest {
	f, _ := h.derived()
	for i := range f.PullRequests {
		if f.PullRequests[i].ID == id {
			return &f.PullRequests[i]
		}
	}
	h.t.Fatalf("no pull request %s", id)
	return nil
}

func TestTheDemoFixesTheConflictOfAnOwnPullRequestAndPushesItWhenAsked(t *testing.T) {
	h := newHarness(t, "")
	if p := fixOf(h, ownConflicted); p.Task != "" || !p.Yours || !p.Conflict || p.Fix != nil {
		t.Fatalf("the seed's own conflicted pull request: %+v", p)
	}
	h.refused(action.Action{Type: "pr.pushFix", PR: ownConflicted}, "no fix to push")

	h.mustDo(action.Action{Type: "pr.fixConflicts", PR: ownConflicted, Model: "opus"})
	if p := fixOf(h, ownConflicted); p.Fix == nil || !p.Fix.Running || !p.Fix.Asked.Equal(h.clock) {
		t.Fatalf("while it runs: %+v", p.Fix)
	}
	h.refused(action.Action{Type: "pr.fixConflicts", PR: ownConflicted}, "fixing it already")
	h.refused(action.Action{Type: "pr.pushFix", PR: ownConflicted}, "no fix to push")

	h.elapse()
	p := fixOf(h, ownConflicted)
	if p.Fix == nil || p.Fix.Running || !p.Fix.Ready || p.Fix.Tests != "passed" || len(p.Fix.Files) == 0 || p.Fix.Diff == "" || !p.Conflict {
		t.Fatalf("the fix: %+v", p.Fix)
	}

	h.mustDo(action.Action{Type: "pr.pushFix", PR: ownConflicted})
	if p := fixOf(h, ownConflicted); p.Conflict || p.Fix != nil {
		t.Fatalf("after the push: conflict %v, fix %+v", p.Conflict, p.Fix)
	}
	h.refused(action.Action{Type: "pr.fixConflicts", PR: ownConflicted}, "no longer conflicts")
}

// A question about a line of one's own published pull request goes to its
// own conversation, task or not, and the demo's assistant answers there.
func TestTheDemoAnswersAQuestionAboutALineOfOnesOwnPullRequest(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "pr.ask", PR: "lantern/web#9999", Text: "Why?"}, "")
	h.mustDo(action.Action{Type: "pr.ask", PR: ownConflicted, Text: "> a.go, line 3: x\nWhy?"})
	c, _ := h.Conversation("pr:" + ownConflicted)
	if len(c.Turns) != 1 || c.Turns[0].Role != "owner" || c.Turns[0].Text != "> a.go, line 3: x\nWhy?" || c.State != model.ConvWorking {
		t.Fatalf("the conversation: %+v", c)
	}
}

// The demo closes one of the owner's own open pull requests and keeps nothing else
// of it; a merged one is refused.
func TestTheDemoClosesAnOwnPullRequest(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "pr.close", PR: "lantern/web#9999", Text: "Duplicate"}, "")
	h.refused(action.Action{Type: "pr.close", PR: ownConflicted}, "")
	h.mustDo(action.Action{Type: "pr.close", PR: ownConflicted, Text: "Replaced by #57"})
	f, _ := h.derived()
	for _, p := range f.PullRequests {
		if p.ID == ownConflicted {
			t.Fatalf("still shown after the close: %+v", p)
		}
	}
	if len(f.ClosedPulls) != 1 || f.ClosedPulls[0].ID != ownConflicted || f.ClosedPulls[0].State != model.PRClosed ||
		f.ClosedPulls[0].CloseReason != "Replaced by #57" || f.ClosedPulls[0].ClosedAt == nil {
		t.Fatalf("the closed one keeps its reason: %+v", f.ClosedPulls)
	}
	for _, p := range f.PullRequests {
		if p.State == model.PRMerged {
			h.refused(action.Action{Type: "pr.close", PR: p.ID, Text: "No longer needed"}, "already merged")
			break
		}
	}
}

func TestTheDemoFixOfATasksPullRequestIsTheTasksFix(t *testing.T) {
	h := newHarness(t, "")
	const id = "lantern/api#412"
	h.mu.Lock()
	h.pr(id).Conflict = true
	h.mu.Unlock()
	h.mustDo(action.Action{Type: "pr.fixConflicts", PR: id})
	if task := findTask(func() model.Facts { f, _ := h.derived(); return f }(), "LAN-228"); task.ConflictAskedAt == nil {
		t.Fatal("the task was not asked to fix its conflict")
	}
	// what the pull request shows is the task's run, stopped with the task's Stop, never a push of its own
	if p := fixOf(h, id); p.Fix == nil || !p.Fix.Running || p.Fix.Stop != "task:LAN-228" || p.Fix.Ready {
		t.Fatalf("a task's pull request does not show its task's run: %+v", p.Fix)
	}
	h.mustDo(action.Action{Type: "assistant.stop", ID: "task:LAN-228"})
	if p := fixOf(h, id); p.Fix == nil || p.Fix.Running || p.Fix.Problem == "" {
		t.Fatalf("a stopped fix does not say so: %+v", p.Fix)
	}
}

// The demo runs the failed checks of an own pull request again: asked,
// then running, then passed.
func TestTheDemoRunsFailedChecksAgain(t *testing.T) {
	const failing = "lantern/api#398"
	h := newHarness(t, "")
	if p := fixOf(h, failing); p.CI.State != model.CIFail || !p.CI.Again {
		t.Fatalf("the seed's failing pull request: %+v", p.CI)
	}
	h.refused(action.Action{Type: "pr.rerunChecks", PR: "lantern/web#388"}, "No check failed")
	h.mustDo(action.Action{Type: "pr.rerunChecks", PR: failing})
	if p := fixOf(h, failing); !p.CI.Rerunning || p.CI.Again {
		t.Fatalf("once asked: %+v", p.CI)
	}
	h.refused(action.Action{Type: "pr.rerunChecks", PR: failing}, "running already")
	h.elapse()
	if p := fixOf(h, failing); p.CI.State != model.CIOk || p.CI.Rerunning || p.CI.Again {
		t.Fatalf("afterwards: %+v", p.CI)
	}
}

// The demo tests an own pull request and one under review, and reports in
// each one's conversation.
func TestTheDemoTestsAPullRequest(t *testing.T) {
	h := newHarness(t, "")
	h.refused(action.Action{Type: "pr.test", PR: "lantern/web#9999"}, "")
	h.mustDo(action.Action{Type: "pr.test", PR: ownConflicted})
	if p := fixOf(h, ownConflicted); !p.Testing {
		t.Fatal("the run does not show")
	}
	h.refused(action.Action{Type: "pr.test", PR: ownConflicted}, "testing it already")
	h.mustDo(action.Action{Type: "pr.test", PR: "rr2"})
	h.elapse()
	if p := fixOf(h, ownConflicted); p.Testing || p.Tested == nil || p.Tested.Text == "" {
		t.Fatalf("the run never ends, or has no report: %+v", p.Tested)
	}
	for _, conv := range []string{"pr:" + ownConflicted, "review:rr2"} {
		c, _ := h.Conversation(conv)
		if n := len(c.Turns); n < 2 || c.Turns[n-2].Role != "owner" || c.Turns[n-1].Role != "assistant" || c.State != model.ConvDone {
			t.Errorf("%s: %+v", conv, c)
		}
	}
}
