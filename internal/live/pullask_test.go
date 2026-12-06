// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/runner"
)

// A question about a line of one of the owner's own published pull
// requests needs no task: an agent that only reads answers it in the pull
// request's own conversation, and nothing goes to the code host.
func TestAQuestionAboutALineOfOnesOwnPullRequestIsAnsweredWithoutATask(t *testing.T) {
	f, agent := talking(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	refused(t, f.do(t, action.Action{Type: "pr.ask", PR: "example-org/shop#99", Text: "Why?"}), "no longer among")

	agent.answers = []reply{says(runner.Result{Answer: "It rounds once, at the end.", Session: "s-pr"}, nil)}
	question := "> price.txt, line 1: 4.99\nWhy is it rounded here?"
	if err := f.do(t, action.Action{Type: "pr.ask", PR: prices, Text: question}); err != nil {
		t.Fatal(err)
	}
	c := settled(t, f, "pr:"+prices)
	if said := spoken(c); !strings.Contains(said, "owner: "+question) || !strings.Contains(said, "assistant: It rounds once, at the end.") {
		t.Errorf("the conversation:\n%s", said)
	}
	asked := agent.requests()
	if len(asked) != 1 || asked[0].Access != runner.ReadOnly || !strings.HasSuffix(asked[0].Prompt, question) || !strings.Contains(asked[0].Prompt, prices) {
		t.Errorf("the question went out as %+v", asked)
	}
	if len(f.gh.changes) != 0 {
		t.Errorf("something was posted: %v", f.gh.changes)
	}
}

// A comment the code host refuses is not dropped in silence: the owner
// reads why, in one line.
func TestARefusedCommentOnALineSaysWhyInOneLine(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	f.gh.changeErr = host.Refused{Reason: "Resource not accessible by integration"}
	err := f.do(t, action.Action{Type: "line.comment", PR: prices, File: "price.txt", Line: 1, Side: "new", Text: "Rounded at the end now."})
	refused(t, err, "Resource not accessible by integration")
	if err != nil && strings.Contains(err.Error(), "\n") {
		t.Errorf("a refusal is not one line: %q", err)
	}
	if notes := f.Facts().LineNotes; len(notes) != 0 {
		t.Errorf("a refused comment was kept as a note instead: %+v", notes)
	}
}
