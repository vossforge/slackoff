// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/host"
)

const commit = "0123456789abcdef0123456789abcdef01234567"

func prices() host.Pull {
	return host.Pull{Repo: "example-org/shop", Number: 12, HeadCommit: commit}
}

// sent is one request as the stand-in GitHub saw it.
type sent struct {
	method, path string
	body         map[string]any
}

// answering serves the given answers by "METHOD path" and remembers every
// request. A request nobody expected fails the test.
func answering(t *testing.T, answers map[string]func(w http.ResponseWriter)) (Client, *[]sent) {
	t.Helper()
	var seen []sent
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Error("the token was not sent as a bearer token")
		}
		if r.URL.RawQuery != "" {
			t.Error("something was put into the address")
		}
		s := sent{method: r.Method, path: r.URL.Path}
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			if err := json.Unmarshal(raw, &s.body); err != nil {
				t.Errorf("the body is not JSON: %s", raw)
			}
		}
		seen = append(seen, s)
		answer, ok := answers[r.Method+" "+r.URL.Path]
		if !ok {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		answer(w)
	})
	return c, &seen
}

func says(code int, body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(code)
		io.WriteString(w, body)
	}
}

func TestACommentGoesToOneLineOfTheLatestCommit(t *testing.T) {
	c, seen := answering(t, map[string]func(http.ResponseWriter){"POST /repos/example-org/shop/pulls/12/comments": says(201, `{"id":1}`)})
	if err := c.Comment(context.Background(), testToken, prices(), host.Place{File: "price.go", Line: 14}, "Why here?"); err != nil {
		t.Fatal(err)
	}
	b := (*seen)[0].body
	if b["body"] != "Why here?" || b["commit_id"] != commit || b["path"] != "price.go" || b["line"] != float64(14) || b["side"] != "RIGHT" {
		t.Errorf("what was sent: %v", b)
	}
	if err := c.Comment(context.Background(), testToken, prices(), host.Place{File: "price.go", Line: 9, Old: true}, "And this?"); err != nil || (*seen)[1].body["side"] != "LEFT" {
		t.Errorf("a line of the old side: %v, %v", err, (*seen)[1].body)
	}
	if err := c.Comment(context.Background(), testToken, prices(), host.Place{File: "price.go"}, "No line"); err == nil || len(*seen) != 2 {
		t.Errorf("a comment without a line was sent: %v", err)
	}
}

func TestAReviewIsOneRequestForOneCommit(t *testing.T) {
	c, seen := answering(t, map[string]func(http.ResponseWriter){"POST /repos/example-org/shop/pulls/12/reviews": says(200, `{"id":7}`)})
	review := host.NewReview{Verdict: host.ReviewChanges, Note: "Two things.", Remarks: []host.Remark{
		{Place: host.Place{File: "price.go", Line: 14}, Text: "Round later."}, {Place: host.Place{File: "tax.go", Line: 3, Old: true}, Text: "Why removed?"}}}
	if err := c.Review(context.Background(), testToken, prices(), review); err != nil {
		t.Fatal(err)
	}
	if len(*seen) != 1 {
		t.Fatalf("requests: %+v", *seen)
	}
	b := (*seen)[0].body
	comments, _ := b["comments"].([]any)
	if b["event"] != "REQUEST_CHANGES" || b["body"] != "Two things." || b["commit_id"] != commit || len(comments) != 2 {
		t.Fatalf("what was sent: %v", b)
	}
	if second := comments[1].(map[string]any); second["path"] != "tax.go" || second["line"] != float64(3) || second["side"] != "LEFT" || second["body"] != "Why removed?" {
		t.Errorf("the second comment: %v", second)
	}
	for verdict, event := range map[string]string{host.ReviewApproved: "APPROVE", host.ReviewCommented: "COMMENT"} {
		if err := c.Review(context.Background(), testToken, prices(), host.NewReview{Verdict: verdict}); err != nil || (*seen)[len(*seen)-1].body["event"] != event {
			t.Errorf("%s: %v, %v", verdict, err, (*seen)[len(*seen)-1].body)
		}
	}
	if err := c.Review(context.Background(), testToken, prices(), host.NewReview{Verdict: "something"}); err == nil {
		t.Error("an unknown verdict was sent")
	}
}

func TestMergingUsesTheFirstWayTheRepositoryAllows(t *testing.T) {
	cases := []struct{ settings, method string }{
		{`{"allow_squash_merge":true,"allow_merge_commit":true,"allow_rebase_merge":true}`, "squash"},
		{`{"allow_squash_merge":false,"allow_merge_commit":true,"allow_rebase_merge":true}`, "merge"},
		{`{"allow_squash_merge":false,"allow_merge_commit":false,"allow_rebase_merge":true}`, "rebase"},
	}
	for _, tc := range cases {
		c, seen := answering(t, map[string]func(http.ResponseWriter){
			"GET /repos/example-org/shop":                says(200, tc.settings),
			"PUT /repos/example-org/shop/pulls/12/merge": says(200, `{"merged":true,"sha":"ffff"}`),
		})
		if err := c.Merge(context.Background(), testToken, prices()); err != nil {
			t.Fatalf("%s: %v", tc.method, err)
		}
		if b := (*seen)[1].body; len(*seen) != 2 || b["merge_method"] != tc.method || b["sha"] != commit {
			t.Errorf("%s: sent %+v", tc.method, *seen)
		}
	}
}

func TestATokenThatMayNotPushDoesNotTryToMerge(t *testing.T) {
	// GitHub shows how a repository merges only to a token that may push to it.
	c, seen := answering(t, map[string]func(http.ResponseWriter){"GET /repos/example-org/shop": says(200, `{"name":"shop"}`)})
	if err := c.Merge(context.Background(), testToken, prices()); !errors.Is(err, host.ErrNotAllowed) || len(*seen) != 1 {
		t.Errorf("err = %v after %d requests", err, len(*seen))
	}
}

func TestGitHubsNoToAMergeIsToldInItsWords(t *testing.T) {
	settings := says(200, `{"allow_squash_merge":true}`)
	cases := []struct {
		name   string
		answer func(http.ResponseWriter)
		want   string
	}{
		{"not mergeable", says(405, `{"message":"Pull Request is not mergeable"}`), "Pull Request is not mergeable"},
		{"something was pushed", says(409, `{"message":"Head branch was modified. Review and try the merge again."}`), "Head branch was modified"},
		{"a detail", says(422, `{"message":"Validation Failed","errors":[{"resource":"PullRequest","message":"At least 1 approving review is required."}]}`), "At least 1 approving review is required."},
		{"a detail in plain words", says(422, `{"message":"Unprocessable Entity","errors":["Can not approve your own pull request"]}`), "Can not approve your own pull request"},
		{"no words at all", says(422, `not json`), "it gave no reason"},
		{"merged: false", says(200, `{"merged":false}`), "did not merge"},
	}
	for _, tc := range cases {
		c, _ := answering(t, map[string]func(http.ResponseWriter){"GET /repos/example-org/shop": settings, "PUT /repos/example-org/shop/pulls/12/merge": tc.answer})
		var no host.Refused
		if err := c.Merge(context.Background(), testToken, prices()); !errors.As(err, &no) || !strings.Contains(no.Reason, tc.want) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
}

func TestWhyAChangeDidNotHappen(t *testing.T) {
	limited := func(w http.ResponseWriter) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusForbidden)
	}
	var no host.Refused
	cases := []struct {
		name   string
		answer func(http.ResponseWriter)
		is     func(error) bool
	}{
		{"the token is not accepted", says(401, `{}`), func(err error) bool { return errors.Is(err, host.ErrRejected) }},
		{"the token may not write", says(403, `{"message":"Resource not accessible by personal access token"}`), func(err error) bool { return errors.Is(err, host.ErrNotAllowed) }},
		{"hidden from the token", says(404, `{"message":"Not Found"}`), func(err error) bool { return errors.Is(err, host.ErrNotAllowed) }},
		{"too many changes", limited, func(err error) bool { return errors.As(err, &no) && strings.Contains(no.Reason, "wait") }},
		{"GitHub is broken", says(502, ``), func(err error) bool { return errors.Is(err, host.ErrUnreachable) }},
		{"a redirect is not followed", func(w http.ResponseWriter) {
			w.Header().Set("Location", "https://elsewhere.example.com/")
			w.WriteHeader(http.StatusTemporaryRedirect)
		}, func(err error) bool { return errors.Is(err, host.ErrUnreachable) }},
	}
	for _, tc := range cases {
		c, seen := answering(t, map[string]func(http.ResponseWriter){"POST /repos/example-org/shop/pulls/12/requested_reviewers": tc.answer})
		err := c.AskReviewers(context.Background(), testToken, prices(), []string{"rosa-lin"})
		if !tc.is(err) || len(*seen) != 1 {
			t.Errorf("%s: err = %v after %d requests", tc.name, err, len(*seen))
		}
		if err != nil && strings.Contains(err.Error(), testToken) {
			t.Errorf("%s: the error quotes the token", tc.name)
		}
	}
	if err := (Client{Base: "http://127.0.0.1:1"}).AskReviewers(context.Background(), testToken, prices(), []string{"rosa-lin"}); !errors.Is(err, host.ErrUnreachable) {
		t.Errorf("nobody answers: %v", err)
	}
}

func TestAskingReviewers(t *testing.T) {
	c, seen := answering(t, map[string]func(http.ResponseWriter){"POST /repos/example-org/shop/pulls/12/requested_reviewers": says(201, `{}`)})
	if err := c.AskReviewers(context.Background(), testToken, prices(), []string{"rosa-lin", "sam-okoro"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := (*seen)[0].body["reviewers"].([]any); len(got) != 2 || got[0] != "rosa-lin" || got[1] != "sam-okoro" {
		t.Errorf("what was sent: %v", (*seen)[0].body)
	}
	for _, bad := range [][]string{nil, {"not a login"}, {"../x"}} {
		if err := c.AskReviewers(context.Background(), testToken, prices(), bad); err == nil {
			t.Errorf("%q was sent", bad)
		}
	}
	if len(*seen) != 1 {
		t.Errorf("requests: %d", len(*seen))
	}
}

func TestAReplyGoesIntoItsConversation(t *testing.T) {
	c, seen := answering(t, map[string]func(http.ResponseWriter){"POST /graphql": says(200, `{"data":{"addPullRequestReviewThreadReply":{"comment":{"id":"C1"}}}}`)})
	if err := c.Reply(context.Background(), testToken, prices(), "T1", "Because of the half cent."); err != nil {
		t.Fatal(err)
	}
	b := (*seen)[0].body
	vars, _ := b["variables"].(map[string]any)
	query, _ := b["query"].(string)
	if vars["thread"] != "T1" || vars["body"] != "Because of the half cent." || !strings.Contains(query, "addPullRequestReviewThreadReply") || strings.Contains(query, "half cent") {
		t.Errorf("what was sent: %v", b)
	}

	var no host.Refused
	cases := []struct {
		name, answer string
		is           func(error) bool
	}{
		{"the token may not write", `{"data":{"addPullRequestReviewThreadReply":null},"errors":[{"type":"FORBIDDEN","message":"Resource not accessible by personal access token"}]}`,
			func(err error) bool { return errors.Is(err, host.ErrNotAllowed) }},
		{"the conversation is gone", `{"data":{"addPullRequestReviewThreadReply":null},"errors":[{"type":"NOT_FOUND","message":"Could not resolve to a node with the global id of 'T1'"}]}`,
			func(err error) bool { return errors.As(err, &no) && strings.Contains(no.Reason, "Could not resolve") }},
		{"an answer that says nothing", `{"data":{}}`, func(err error) bool { return errors.Is(err, host.ErrUnreachable) }},
	}
	for _, tc := range cases {
		c, _ := answering(t, map[string]func(http.ResponseWriter){"POST /graphql": says(200, tc.answer)})
		if err := c.Reply(context.Background(), testToken, prices(), "T1", "Words."); !tc.is(err) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
	if err := c.Reply(context.Background(), testToken, prices(), "T1", "  "); err == nil {
		t.Error("an empty reply was sent")
	}
}

func TestTheCommitAPullRequestStandsOnNow(t *testing.T) {
	c, _ := answering(t, map[string]func(http.ResponseWriter){"GET /repos/example-org/shop/pulls/12": says(200, `{"number":12,"head":{"sha":"`+commit+`"}}`)})
	if head, err := c.Head(context.Background(), testToken, prices()); err != nil || head != commit {
		t.Errorf("head = %q, %v", head, err)
	}
	if _, err := c.Head(context.Background(), testToken, host.Pull{Repo: "../etc", Number: 1}); err == nil {
		t.Error("a repository with an impossible name was asked about")
	}
}

func TestClosingSaysWhyFirst(t *testing.T) {
	comments := "POST /repos/example-org/shop/issues/12/comments"
	answers := map[string]func(http.ResponseWriter){comments: says(201, `{}`), "PATCH /repos/example-org/shop/pulls/12": says(200, `{"state":"closed"}`)}
	c, seen := answering(t, answers)
	if err := c.Close(context.Background(), testToken, prices(), "  "); err == nil {
		t.Error("closed with no reason")
	}
	if len(*seen) != 0 {
		t.Fatalf("a close with no reason asked GitHub: %v", *seen)
	}
	if err := c.Close(context.Background(), testToken, prices(), "Closing: Replaced by #57"); err != nil {
		t.Fatal(err)
	}
	if len(*seen) != 2 || (*seen)[0].method+" "+(*seen)[0].path != comments || (*seen)[0].body["body"] != "Closing: Replaced by #57" {
		t.Fatalf("the comment first: %v", *seen)
	}
	if (*seen)[1].method != "PATCH" || (*seen)[1].body["state"] != "closed" {
		t.Errorf("then the close: %v", (*seen)[1])
	}
	answers[comments] = says(403, `{"message":"Resource not accessible by integration"}`)
	*seen = nil
	if err := c.Close(context.Background(), testToken, prices(), "Closing: Duplicate"); err == nil {
		t.Error("a comment that did not go through was taken for one")
	}
	if len(*seen) != 1 {
		t.Errorf("it closed although the reason was not posted: %v", *seen)
	}
}
