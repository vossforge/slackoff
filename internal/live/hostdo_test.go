// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

const prices = "example-org/shop#12"
const gifts = "example-org/shop#30"

// approved is the owner's pull request with nothing in its way.
func approved() github.Pull {
	p := rounding()
	p.CI, p.Checks, p.Asked, p.Threads = github.CheckOk, nil, nil, nil
	p.Reviews = []github.Review{{Login: "sam-okoro", State: github.ReviewApproved, At: at(1, 11)}}
	return p
}

func refused(t *testing.T, err error, words string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), words) {
		t.Errorf("err = %v, want it to say %q", err, words)
	}
}

func TestAReplyIsPostedOnceAndTheConversationStopsWaiting(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})

	refused(t, f.do(t, action.Action{Type: "thread.publish", ID: "T1", Text: "  "}), "empty")
	refused(t, f.do(t, action.Action{Type: "thread.publish", ID: "T3", Text: "Thanks."}), "no longer open")
	refused(t, f.do(t, action.Action{Type: "thread.publish", ID: "T9", Text: "Thanks."}), "no longer open")
	if len(f.gh.changes) != 0 {
		t.Fatalf("something was posted: %v", f.gh.changes)
	}

	before := f.gh.readings
	if err := f.do(t, action.Action{Type: "thread.publish", ID: "T1", Text: " Because of the half cent. "}); err != nil {
		t.Fatal(err)
	}
	if len(f.gh.changes) != 1 || f.gh.changes[0] != "reply on "+prices+" in T1: Because of the half cent." {
		t.Errorf("what was posted: %v", f.gh.changes)
	}
	facts := f.Facts()
	if len(facts.ReviewerThreads) != 0 {
		t.Errorf("the conversation still waits: %+v", facts.ReviewerThreads)
	}
	if f.gh.readings != before {
		t.Errorf("GitHub was read again at once, before its lists could catch up")
	}
}

func TestAConversationTheOwnerSkipsComesBackWithANewWord(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	if err := f.do(t, action.Action{Type: "thread.skip", ID: "T1"}); err != nil {
		t.Fatal(err)
	}
	if facts := f.Facts(); len(facts.ReviewerThreads) != 0 || len(f.gh.changes) != 0 {
		t.Errorf("skipped: %+v, posted %v", facts.ReviewerThreads, f.gh.changes)
	}
	p := rounding()
	p.Threads[0].Text, p.Threads[0].At = "Still unclear.", at(2, 9)
	if facts := reading(t, f, github.Pulls{Mine: []github.Pull{p}}); len(facts.ReviewerThreads) != 1 || facts.ReviewerThreads[0].Text != "Still unclear." {
		t.Errorf("a new word there waits for the owner again: %+v", facts.ReviewerThreads)
	}
}

func TestMergingNeedsTheRulesAndThenTheCodeHost(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	refused(t, f.do(t, action.Action{Type: "pr.merge", PR: prices}), "Checks are failing")
	refused(t, f.do(t, action.Action{Type: "pr.merge", PR: "example-org/shop#99"}), "no longer among")

	waiting := approved()
	waiting.Reviews = nil
	reading(t, f, github.Pulls{Mine: []github.Pull{waiting}})
	refused(t, f.do(t, action.Action{Type: "pr.merge", PR: prices}), "not approved")
	if len(f.gh.changes) != 0 {
		t.Fatalf("something was merged: %v", f.gh.changes)
	}

	reading(t, f, github.Pulls{Mine: []github.Pull{approved()}})
	if err := f.do(t, action.Action{Type: "pr.merge", PR: prices}); err != nil {
		t.Fatal(err)
	}
	if len(f.gh.changes) != 1 || f.gh.changes[0] != "merge "+prices+" at abc123" {
		t.Errorf("what was merged: %v", f.gh.changes)
	}
	facts := f.Facts()
	if pr := hosted(facts, prices); pr == nil || pr.State != model.PRMerged {
		t.Errorf("it is not shown as merged at once: %+v", pr)
	}
	refused(t, f.do(t, action.Action{Type: "pr.merge", PR: prices}), "already merged")
	if len(f.gh.changes) != 1 {
		t.Errorf("merged twice: %v", f.gh.changes)
	}
}

// Closing asks the code host under the owner's name and nothing else: the
// branch is not touched. It takes a reason, which goes to the pull request
// as the owner's comment and stays with the closed one in the app. Until
// the next reading the pull request is no longer among the owner's open
// ones; a refusal is one line.
func TestClosingAPullRequestAsksTheCodeHostAndKeepsTheBranch(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	refused(t, f.do(t, action.Action{Type: "pr.close", PR: "example-org/shop#99", Text: "No longer needed"}), "no longer among")
	refused(t, f.do(t, action.Action{Type: "pr.close", PR: prices, Text: "  "}), "Say why")
	if len(f.gh.changes) != 0 {
		t.Errorf("closed without a reason: %v", f.gh.changes)
	}

	f.gh.changeErr = host.Refused{Reason: "Resource not accessible by integration"}
	err := f.do(t, action.Action{Type: "pr.close", PR: prices, Text: "No longer needed"})
	refused(t, err, "Resource not accessible by integration")
	if err != nil && strings.Contains(err.Error(), "\n") {
		t.Errorf("a refusal is not one line: %q", err)
	}
	if hosted(f.Facts(), prices) == nil {
		t.Errorf("a refused close took it off the list")
	}

	f.gh.changeErr = nil
	if len(f.Facts().ClosedPulls) != 0 {
		t.Errorf("a refused close is kept as closed: %+v", f.Facts().ClosedPulls)
	}
	if err := f.do(t, action.Action{Type: "pr.close", PR: prices, Text: "Replaced by #57"}); err != nil {
		t.Fatal(err)
	}
	if len(f.gh.changes) != 1 || f.gh.changes[0] != "close "+prices+": Closing: Replaced by #57" {
		t.Errorf("what was asked of GitHub: %v", f.gh.changes)
	}
	facts := f.Facts()
	if pr := hosted(facts, prices); pr != nil {
		t.Errorf("a closed pull request is still shown as open: %+v", pr)
	}
	if c := facts.ClosedPulls; len(c) != 1 || c[0].ID != prices || c[0].State != model.PRClosed || c[0].CloseReason != "Replaced by #57" || c[0].ClosedAt == nil {
		t.Errorf("the closed one and its reason are not kept: %+v", c)
	}
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	if c := f.Facts().ClosedPulls; len(c) != 0 {
		t.Errorf("one reopened on the code host is open, not closed: %+v", c)
	}

	someone := rounding()
	someone.Author = "sam-okoro"
	reading(t, f, github.Pulls{Mine: []github.Pull{someone}})
	refused(t, f.do(t, action.Action{Type: "pr.close", PR: prices, Text: "Duplicate"}), "Only its author")
	if len(f.gh.changes) != 1 {
		t.Errorf("closed what she did not open: %v", f.gh.changes)
	}
}

func TestATasksPullRequestIsMergedByItsTaskName(t *testing.T) {
	f, agent, shop := working(t)
	readyTask(t, f, agent)
	git(t, shop, "remote", "add", "origin", "https://github.com/Example-Org/shop.git")
	p := approved()
	p.Head = branch
	reading(t, f, github.Pulls{Mine: []github.Pull{p}})
	if err := f.do(t, action.Action{Type: "pr.merge", PR: changes}); err != nil {
		t.Fatal(err)
	}
	if len(f.gh.changes) != 1 || f.gh.changes[0] != "merge "+prices+" at abc123" {
		t.Errorf("what was merged: %v", f.gh.changes)
	}
	f.Facts()
	if task := theTask(f); task.Stage != 5 || !task.Closed {
		t.Errorf("the task after the merge: stage %d, closed %v", task.Stage, task.Closed)
	}
}

func TestWhatTheOwnerIsToldWhenAChangeDoesNotGoThrough(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		words string
	}{
		{"the token may only read", host.ErrNotAllowed, "needs write access to Pull requests"},
		{"the token is not accepted", host.ErrRejected, "no longer accepts the saved token"},
		{"GitHub says no", host.Refused{Reason: "Pull Request is not mergeable"}, "GitHub refused: Pull Request is not mergeable"},
		{"no answer", host.ErrUnreachable, "not known whether this went through"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newLive(t)
			reading(t, f, github.Pulls{Mine: []github.Pull{approved()}})
			f.gh.changeErr = tc.err
			err := f.do(t, action.Action{Type: "pr.merge", PR: prices})
			refused(t, err, tc.words)
			if err != nil && strings.Contains(err.Error(), token) {
				t.Error("the refusal quotes the token")
			}
			if pr := hosted(f.Facts(), prices); pr != nil && pr.State == model.PRMerged {
				t.Error("it is shown as merged although nothing confirmed it")
			}
		})
	}
}

func TestAskingForReviewers(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	ask := func(text string) error {
		return f.do(t, action.Action{Type: "pr.addReviewers", PR: prices, Text: text})
	}

	refused(t, ask("kim park?"), "is not a login")
	refused(t, ask(owner), "yourself")
	refused(t, ask("rosa-lin"), "asked already")
	refused(t, ask(" , "), "Write the logins")
	if len(f.gh.changes) != 0 {
		t.Fatalf("somebody was asked: %v", f.gh.changes)
	}
	if err := ask("@kim-park, rosa-lin  Kim-Park lee.wong"); err != nil {
		t.Fatal(err)
	}
	if len(f.gh.changes) != 1 || f.gh.changes[0] != "ask kim-park lee.wong on "+prices {
		t.Errorf("who was asked: %v", f.gh.changes)
	}
	pr := hosted(f.Facts(), prices)
	silent := 0
	for _, r := range pr.Reviewers {
		if r.Verdict == "silent" {
			silent++
		}
	}
	if silent != 3 {
		t.Errorf("the people asked are not shown as waiting: %+v", pr.Reviewers)
	}

	draft := rounding()
	draft.Draft = true
	reading(t, f, github.Pulls{Mine: []github.Pull{draft}})
	refused(t, ask("kim-park"), "draft")
}

func TestACommentOnALineOfAPublishedPullRequestGoesToThePeopleThere(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}})
	refused(t, f.do(t, action.Action{Type: "line.comment", PR: prices, File: "price.txt", Text: "No line."}), "choose a line")
	if err := f.do(t, action.Action{Type: "line.comment", PR: prices, File: "price.txt", Line: 1, Side: "new", Text: "Rounded at the end now."}); err != nil {
		t.Fatal(err)
	}
	if len(f.gh.changes) != 1 || f.gh.changes[0] != "comment on "+prices+" at price.txt:1 old=false on abc123: Rounded at the end now." {
		t.Errorf("what was posted: %v", f.gh.changes)
	}
	if notes := f.Facts().LineNotes; len(notes) != 0 {
		t.Errorf("a posted comment is not a note for the assistant: %+v", notes)
	}
}

func review(f model.Facts, id string) *model.ReviewRequest {
	for i := range f.ReviewRequests {
		if f.ReviewRequests[i].ID == id {
			return &f.ReviewRequests[i]
		}
	}
	return nil
}

func TestTheOwnersReviewOfAColleaguesPullRequest(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Asked: []github.Pull{giftCards()}})

	// Comments are kept here until the review is sent.
	for _, a := range []action.Action{
		{Type: "review.comment", ID: gifts, File: "price.txt", Line: 1, Side: "new", Text: "Use the shared helper."},
		{Type: "review.comment", ID: gifts, File: "gone.txt", Line: 7, Side: "new", Text: "This file moved."},
		{Type: "review.comment", ID: gifts, File: "price.txt", Line: 1, Side: "old", Text: "Dropped again."},
	} {
		if err := f.do(t, a); err != nil {
			t.Fatal(err)
		}
	}
	r := review(f.Facts(), gifts)
	if r == nil || len(r.Drafts) != 3 || !r.Drafts[0].Mine || r.Drafts[0].ID == r.Drafts[1].ID {
		t.Fatalf("the comments: %+v", r)
	}
	if err := f.do(t, action.Action{Type: "review.editDraft", ID: gifts, Draft: r.Drafts[0].ID, Text: "Use the shared rounding helper."}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "review.dropDraft", ID: gifts, Draft: r.Drafts[2].ID}); err != nil {
		t.Fatal(err)
	}
	refused(t, f.do(t, action.Action{Type: "review.dropDraft", ID: gifts, Draft: "d99"}), "no longer exists")
	if len(f.gh.changes) != 0 {
		t.Fatalf("something was posted: %v", f.gh.changes)
	}

	refused(t, f.do(t, action.Action{Type: "review.submit", ID: gifts, Verdict: "changes"}), "needs a note")
	refused(t, f.do(t, action.Action{Type: "review.submit", ID: "example-org/shop#31", Verdict: "approve"}), "no longer asked")

	// Something was pushed since the owner looked: nothing is posted.
	f.gh.head = "0000001"
	refused(t, f.do(t, action.Action{Type: "review.submit", ID: gifts, Verdict: "changes", IncludeDrafts: true}), "New commits arrived")
	if len(f.gh.changes) != 0 {
		t.Fatalf("a review of another commit was posted: %v", f.gh.changes)
	}
	f.gh.head = ""

	if err := f.do(t, action.Action{Type: "review.submit", ID: gifts, Verdict: "changes", Text: "Two things.", IncludeDrafts: true}); err != nil {
		t.Fatal(err)
	}
	want := `review of ` + gifts + ` on fff000: changes "Two things.\n\ngone.txt, line 7: This file moved." [price.txt:1 Use the shared rounding helper.]`
	if len(f.gh.changes) != 1 || f.gh.changes[0] != want {
		t.Errorf("the review:\n got %v\nwant %s", f.gh.changes, want)
	}
	facts := f.Facts()
	r = review(facts, gifts)
	if r == nil || r.Verdict == nil || r.Verdict.Kind != "changes" || len(r.Drafts) != 0 {
		t.Fatalf("after the review: %+v", r)
	}
	if d := rules.Derive(&facts, f.clock); len(d.Home.Reviews) != 0 {
		t.Errorf("a review the owner gave still waits on Home: %+v", d.Home.Reviews)
	}
	refused(t, f.do(t, action.Action{Type: "review.submit", ID: gifts, Verdict: "approve"}), "already reviewed")
	refused(t, f.do(t, action.Action{Type: "review.comment", ID: gifts, File: "price.txt", Line: 1, Text: "One more."}), "already reviewed")

	// New commits ask for a new review.
	p := giftCards()
	p.HeadCommit = "fff111"
	facts = reading(t, f, github.Pulls{Asked: []github.Pull{p}})
	if r = review(facts, gifts); r == nil || r.Verdict != nil {
		t.Fatalf("a verdict counts only for its commit: %+v", r)
	}
	if err := f.do(t, action.Action{Type: "review.submit", ID: gifts, Verdict: "approve"}); err != nil {
		t.Fatal(err)
	}
	if len(f.gh.changes) != 2 || f.gh.changes[1] != `review of `+gifts+` on fff111: approved ""` {
		t.Errorf("the second review: %v", f.gh.changes)
	}
}

func TestCommentsOnlyLeaveTheReviewOpen(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Asked: []github.Pull{giftCards()}})
	refused(t, f.do(t, action.Action{Type: "review.submit", ID: gifts, Verdict: "comment"}), "nothing to post")
	if err := f.do(t, action.Action{Type: "review.comment", ID: gifts, File: "price.txt", Line: 1, Side: "new", Text: "Why five?"}); err != nil {
		t.Fatal(err)
	}
	// The owner sends the review without its comments: they stay for later.
	if err := f.do(t, action.Action{Type: "review.submit", ID: gifts, Verdict: "comment", Text: "A first look."}); err != nil {
		t.Fatal(err)
	}
	if r := review(f.Facts(), gifts); r == nil || r.Verdict != nil || len(r.Drafts) != 1 {
		t.Errorf("after comments only: %+v", r)
	}
	if len(f.gh.changes) != 1 || f.gh.changes[0] != `review of `+gifts+` on fff000: commented "A first look."` {
		t.Errorf("what was posted: %v", f.gh.changes)
	}
}
