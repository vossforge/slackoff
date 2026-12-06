// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package gitlab

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/host"
)

func pull() host.Pull {
	return host.Pull{Repo: "example-org/shop", Number: 12, HeadCommit: "abc123", BaseCommit: "base00", StartCommit: "start0"}
}

func refusal(t *testing.T, err error, words string) {
	t.Helper()
	var no host.Refused
	if !errors.As(err, &no) || !strings.Contains(no.Reason, words) {
		t.Errorf("err = %v, want a refusal that says %q", err, words)
	}
}

func TestWhereACommentGoes(t *testing.T) {
	files := []fileDiff{{OldPath: "was.txt", NewPath: "price.txt", Diff: "@@ -1,3 +1,4 @@\n one\n-two\n+2\n+2b\n three\n@@ -10,2 +11,2 @@\n ten\n-eleven\n+11\n\\ No newline at end of file\n"}}
	for _, c := range []struct {
		at       host.Place
		old, new any
	}{
		{host.Place{File: "price.txt", Line: 2}, nil, 2},            // added
		{host.Place{File: "price.txt", Line: 3}, nil, 3},            // added
		{host.Place{File: "price.txt", Line: 4}, 3, 4},              // unchanged: both numbers
		{host.Place{File: "was.txt", Line: 2, Old: true}, 2, nil},   // removed
		{host.Place{File: "price.txt", Line: 11}, 10, 11},           // the second piece
		{host.Place{File: "was.txt", Line: 11, Old: true}, 11, nil}, // removed there
		{host.Place{File: "price.txt", Line: 12}, nil, 12},          // added there
	} {
		pos, ok := position(pull(), files, c.at)
		if !ok || pos["old_line"] != c.old || pos["new_line"] != c.new || pos["old_path"] != "was.txt" || pos["new_path"] != "price.txt" ||
			pos["base_sha"] != "base00" || pos["head_sha"] != "abc123" || pos["start_sha"] != "start0" || pos["position_type"] != "text" {
			t.Errorf("%+v -> %v, %v", c.at, pos, ok)
		}
	}
	for _, at := range []host.Place{{File: "price.txt", Line: 7}, {File: "other.txt", Line: 1}, {File: "price.txt", Line: 2, Old: true}, {File: "price.txt"}} {
		if pos, ok := position(pull(), files, at); ok {
			t.Errorf("%+v is not in the changes, yet: %v", at, pos)
		}
	}
}

func TestAReplyAndACommentOnALine(t *testing.T) {
	f, c := serve(t, map[string]string{"GET " + mr + "/diffs": twoFiles, "POST " + mr + "/discussions": `{"id":"e"}`, "POST " + mr + "/discussions/aaaaaaaa11111111/notes": `{"id":1}`})
	if err := c.Reply(context.Background(), token, pull(), "aaaaaaaa11111111", "Because of the half cent."); err != nil {
		t.Fatal(err)
	}
	if got := f.sent(t, "POST "+mr+"/discussions/aaaaaaaa11111111/notes"); got["body"] != "Because of the half cent." {
		t.Errorf("the reply: %v", got)
	}
	if err := c.Reply(context.Background(), token, pull(), "../../merge", "x"); !errors.Is(err, host.ErrUnreachable) {
		t.Errorf("a conversation with a made-up name: %v", err)
	}

	if err := c.Comment(context.Background(), token, pull(), host.Place{File: "price.txt", Line: 4}, "Why three?"); err != nil {
		t.Fatal(err)
	}
	got := f.sent(t, "POST "+mr+"/discussions")
	pos, _ := got["position"].(map[string]any)
	if got["body"] != "Why three?" || pos["new_line"] != 4.0 || pos["old_line"] != 3.0 || pos["head_sha"] != "abc123" {
		t.Errorf("the comment: %v", got)
	}
	refusal(t, c.Comment(context.Background(), token, pull(), host.Place{File: "price.txt", Line: 40}, "Here?"), "no longer part of the changes")
	if f.did("POST "+mr+"/discussions") != 1 {
		t.Error("a comment on a line that is not there was sent")
	}
}

const reviewAnswers = `{"data":{"mergeRequestRequestChanges":{"errors":[]}}}`

func reviewing(t *testing.T) (*fake, Client) {
	return serve(t, map[string]string{"GET " + mr + "/diffs": twoFiles, "POST " + mr + "/draft_notes": `{"id":77}`, "POST " + mr + "/draft_notes/bulk_publish": ``,
		"POST " + mr + "/approve": `{}`, "POST /api/graphql": reviewAnswers, "DELETE " + mr + "/draft_notes/77": ``})
}

var theReview = host.NewReview{Verdict: host.ReviewChanges, Note: "One case to cover.", Remarks: []host.Remark{{Place: host.Place{File: "price.txt", Line: 2}, Text: "And below zero?"}}}

func TestAReviewIsDraftedThenDecidedThenPosted(t *testing.T) {
	f, c := reviewing(t)
	if err := c.Review(context.Background(), token, pull(), theReview); err != nil {
		t.Fatal(err)
	}
	want := []string{"GET " + mr + "/diffs", "POST " + mr + "/draft_notes", "POST " + mr + "/draft_notes", "POST /api/graphql", "POST " + mr + "/draft_notes/bulk_publish"}
	if strings.Join(f.asked, "\n") != strings.Join(want, "\n") {
		t.Errorf("the steps:\n%s", strings.Join(f.asked, "\n"))
	}
	asked := f.sent(t, "POST /api/graphql")
	if vars, _ := asked["variables"].(map[string]any); vars["project"] != "example-org/shop" || vars["iid"] != "12" || !strings.Contains(asked["query"].(string), "mergeRequestRequestChanges") {
		t.Errorf("how changes were requested: %v", asked)
	}

	f, c = reviewing(t)
	approve := host.NewReview{Verdict: host.ReviewApproved}
	if err := c.Review(context.Background(), token, pull(), approve); err != nil {
		t.Fatal(err)
	}
	if got := f.sent(t, "POST "+mr+"/approve"); got["sha"] != "abc123" || len(f.asked) != 1 {
		t.Errorf("an approval is one request, pinned to the commit: %v, %v", got, f.asked)
	}
}

func TestAReviewThatIsRefusedLeavesNothingBehind(t *testing.T) {
	f, c := reviewing(t)
	f.status["POST "+mr+"/approve"] = http.StatusConflict
	f.answers["POST "+mr+"/approve"] = `{"message":"SHA does not match HEAD of source branch"}`
	review := theReview
	review.Verdict = host.ReviewApproved
	refusal(t, c.Review(context.Background(), token, pull(), review), "SHA does not match")
	if f.did("DELETE "+mr+"/draft_notes/77") != 2 || f.did("POST "+mr+"/draft_notes/bulk_publish") != 0 {
		t.Errorf("the drafts were not taken back: %v", f.asked)
	}

	f, c = reviewing(t)
	f.answers["POST /api/graphql"] = `{"data":{"mergeRequestRequestChanges":{"errors":["You cannot request changes on your own merge request"]}}}`
	refusal(t, c.Review(context.Background(), token, pull(), theReview), "your own merge request")
	if f.did("POST "+mr+"/draft_notes/bulk_publish") != 0 {
		t.Error("the comments were posted although the verdict was refused")
	}

	f, c = reviewing(t)
	bad := theReview
	bad.Remarks = []host.Remark{{Place: host.Place{File: "gone.txt", Line: 1}, Text: "?"}}
	refusal(t, c.Review(context.Background(), token, pull(), bad), "no longer part of the changes")
	if len(f.asked) != 1 {
		t.Errorf("something was written for a line that is not there: %v", f.asked)
	}
}

func TestMerging(t *testing.T) {
	f, c := serve(t, map[string]string{"GET " + mr: single, "PUT " + mr + "/merge": `{"state":"merged"}`})
	if err := c.Merge(context.Background(), token, pull()); err != nil {
		t.Fatal(err)
	}
	if got := f.sent(t, "PUT "+mr+"/merge"); got["sha"] != "abc123" || got["squash"] != true || got["should_remove_source_branch"] != true {
		t.Errorf("the merge: %v", got)
	}
	for code, want := range map[int]string{http.StatusMethodNotAllowed: "cannot be merged right now", http.StatusConflict: "new commits arrived", http.StatusUnprocessableEntity: "Branch cannot be merged"} {
		f.status["PUT "+mr+"/merge"], f.answers["PUT "+mr+"/merge"] = code, `{"message":"Branch cannot be merged"}`
		refusal(t, c.Merge(context.Background(), token, pull()), want)
	}
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		f.status["PUT "+mr+"/merge"] = code
		if err := c.Merge(context.Background(), token, pull()); !errors.Is(err, host.ErrNotAllowed) {
			t.Errorf("%d: %v", code, err)
		}
	}
	f.status["PUT "+mr+"/merge"] = http.StatusBadGateway
	if err := c.Merge(context.Background(), token, pull()); !errors.Is(err, host.ErrUnreachable) {
		t.Errorf("no answer: %v", err)
	}
}

func TestAskingForReviewers(t *testing.T) {
	f, c := serve(t, map[string]string{"GET " + mr: single, "GET /users?username=rosa-lin": `[{"id":8,"username":"rosa-lin"}]`, "GET /users?username=sam-okoro": `[{"id":7,"username":"Sam-Okoro"}]`,
		"GET /users?username=nobody-here": `[]`, "PUT " + mr: `{"reviewers":[{"id":7},{"id":8}]}`, "POST /api/graphql": `{"data":{"mergeRequestReviewerRereview":{"errors":[]}}}`})
	refusal(t, c.AskReviewers(context.Background(), token, pull(), []string{"rosa-lin", "nobody-here"}), "nobody called nobody-here")
	if f.did("PUT "+mr) != 0 {
		t.Fatal("somebody was asked although one name is unknown")
	}
	if err := c.AskReviewers(context.Background(), token, pull(), []string{"rosa-lin", "sam-okoro"}); err != nil {
		t.Fatal(err)
	}
	if ids, _ := f.sent(t, "PUT "+mr)["reviewer_ids"].([]any); len(ids) != 2 || ids[0] != 7.0 || ids[1] != 8.0 {
		t.Errorf("the reviewers after the change keep the ones before: %v", ids)
	}
	if vars, _ := f.sent(t, "POST /api/graphql")["variables"].(map[string]any); vars["user"] != "gid://gitlab/User/7" {
		t.Errorf("who was asked to look again: %v", vars)
	}
	f.answers["PUT "+mr] = `{"reviewers":[{"id":7}]}`
	refusal(t, c.AskReviewers(context.Background(), token, pull(), []string{"rosa-lin"}), "one reviewer")
}

func TestWhatGitLabSaysWhenItRefuses(t *testing.T) {
	f, c := serve(t, map[string]string{})
	path := "POST " + mr + "/discussions/aaaaaaaa11111111/notes"
	for body, want := range map[string]string{`{"message":"400 Bad request - Note {:line_code=>[\"can't be blank\"]}"}`: "can't be blank", `{"message":{"body":["is too long"]}}`: "body is too long",
		`{"error":"body is missing"}`: "body is missing", `<html>`: "it gave no reason"} {
		f.status[path], f.answers[path] = http.StatusBadRequest, body
		refusal(t, c.Reply(context.Background(), token, pull(), "aaaaaaaa11111111", "x"), want)
	}
	for code, want := range map[int]error{http.StatusUnauthorized: host.ErrRejected, http.StatusForbidden: host.ErrNotAllowed, http.StatusNotFound: host.ErrNotAllowed, http.StatusBadGateway: host.ErrUnreachable} {
		f.status[path] = code
		if err := c.Reply(context.Background(), token, pull(), "aaaaaaaa11111111", "x"); !errors.Is(err, want) {
			t.Errorf("%d: %v", code, err)
		}
	}
	f.status[path] = http.StatusTooManyRequests
	refusal(t, c.Reply(context.Background(), token, pull(), "aaaaaaaa11111111", "x"), "wait a little")
}

func TestClosingSaysWhyFirst(t *testing.T) {
	f, c := serve(t, map[string]string{"POST " + mr + "/notes": `{"id":1}`, "PUT " + mr: `{"state":"closed"}`})
	if err := c.Close(context.Background(), token, pull(), ""); err == nil || f.did("POST "+mr+"/notes")+f.did("PUT "+mr) != 0 {
		t.Fatalf("closed with no reason: %v", err)
	}
	if err := c.Close(context.Background(), token, pull(), "Closing: Done another way"); err != nil {
		t.Fatal(err)
	}
	if got := f.sent(t, "POST "+mr+"/notes"); got["body"] != "Closing: Done another way" {
		t.Errorf("the note: %v", got)
	}
	if got := f.sent(t, "PUT "+mr); got["state_event"] != "close" {
		t.Errorf("the close: %v", got)
	}
	f.status["POST "+mr+"/notes"] = http.StatusForbidden
	if err := c.Close(context.Background(), token, pull(), "Closing: Duplicate"); err == nil || f.did("PUT "+mr) != 1 {
		t.Errorf("it closed although the reason was not posted: %v", err)
	}
}
