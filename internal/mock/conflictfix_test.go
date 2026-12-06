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
	h.refused(action.Action{Type: "pr.close", PR: "lantern/web#9999"}, "")
	h.mustDo(action.Action{Type: "pr.close", PR: ownConflicted})
	f, _ := h.derived()
	for _, p := range f.PullRequests {
		if p.ID == ownConflicted {
			t.Fatalf("still shown after the close: %+v", p)
		}
	}
	for _, p := range f.PullRequests {
		if p.State == model.PRMerged {
			h.refused(action.Action{Type: "pr.close", PR: p.ID}, "already merged")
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
	if p := fixOf(h, id); p.Fix != nil {
		t.Fatalf("a task's pull request got a fix of its own: %+v", p.Fix)
	}
}
