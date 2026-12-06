// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/vossforge/slackoff/internal/host"
)

// This file changes things on GitHub. Every function is one change the
// owner asked for with a click, sent under the owner's own token. Nothing
// here runs on anybody else's word, and nothing is tried twice: when no
// answer comes, the caller is told that the outcome is not known.

// MaxReviewers is how many people one request may ask.
const MaxReviewers = 15

const json2 = "application/vnd.github+json"

func pullPath(p host.Pull) (string, bool) {
	if !ValidRepo(p.Repo) || p.Number <= 0 {
		return "", false
	}
	return "/repos/" + p.Repo + "/pulls/" + strconv.Itoa(p.Number), true
}

// change sends one change. GitHub's yes is read into out when out is given;
// its no comes back as host.ErrNotAllowed or as host.Refused with its words.
func (c Client) change(ctx context.Context, method, path, token string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return ErrUnreachable
	}
	res, err := c.do(ctx, method, path, token, json2, bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch code := res.StatusCode; {
	case code >= 200 && code < 300:
		if out != nil {
			_ = json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(out) // the change is made whatever the answer looks like
		}
		return nil
	case code == http.StatusUnauthorized:
		return ErrRejected
	case ssoBlocked(res):
		return host.Refused{Reason: SSONote}
	case code == http.StatusTooManyRequests || code == http.StatusForbidden && (res.Header.Get("Retry-After") != "" || res.Header.Get("X-RateLimit-Remaining") == "0"):
		return host.Refused{Reason: "GitHub asks to wait a little before the next change"}
	case code == http.StatusForbidden || code == http.StatusNotFound:
		return host.ErrNotAllowed // GitHub also answers "not found" for what a token may not touch
	case code >= 400 && code < 500:
		return host.Refused{Reason: reason(res.Body)}
	}
	return ErrUnreachable
}

// reason reads why GitHub said no: the detail when it gives one, its
// headline otherwise.
func reason(body io.Reader) string {
	var answer struct {
		Message string            `json:"message"`
		Errors  []json.RawMessage `json:"errors"`
	}
	_ = json.NewDecoder(io.LimitReader(body, maxBody)).Decode(&answer)
	text := answer.Message
	for _, raw := range answer.Errors {
		var plain string
		var detail struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &plain) == nil && plain != "" {
			text = plain
			break
		}
		if json.Unmarshal(raw, &detail) == nil && detail.Message != "" {
			text = detail.Message
			break
		}
	}
	return host.Plain(text)
}

// Head returns the commit a pull request stands on this moment.
func (c Client) Head(ctx context.Context, token string, p host.Pull) (string, error) {
	path, ok := pullPath(p)
	if !ok {
		return "", ErrUnreachable
	}
	res, err := c.send(ctx, http.MethodGet, path, token, json2, nil)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var answer struct {
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&answer); err != nil || answer.Head.SHA == "" {
		return "", ErrUnreachable
	}
	return answer.Head.SHA, nil
}

const replyQuery = `mutation($thread: ID!, $body: String!) {
  addPullRequestReviewThreadReply(input: {pullRequestReviewThreadId: $thread, body: $body}) { comment { id } }
}`

// Reply answers in a conversation on the code, under the owner's name.
func (c Client) Reply(ctx context.Context, token string, _ host.Pull, thread, text string) error {
	if thread == "" || len(thread) > 200 || strings.TrimSpace(text) == "" {
		return ErrUnreachable
	}
	question, err := json.Marshal(map[string]any{"query": replyQuery, "variables": map[string]string{"thread": thread, "body": text}})
	if err != nil {
		return ErrUnreachable
	}
	res, err := c.do(ctx, http.MethodPost, "/graphql", token, "application/json", bytes.NewReader(question))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusOK:
	case res.StatusCode == http.StatusUnauthorized:
		return ErrRejected
	case ssoBlocked(res):
		return host.Refused{Reason: SSONote}
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusNotFound:
		return host.ErrNotAllowed
	default:
		return ErrUnreachable
	}
	var answer struct {
		Data struct {
			Reply *struct {
				Comment *struct {
					ID string `json:"id"`
				} `json:"comment"`
			} `json:"addPullRequestReviewThreadReply"`
		} `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&answer); err != nil {
		return ErrUnreachable
	}
	switch {
	case len(answer.Errors) > 0 && answer.Errors[0].Type == "FORBIDDEN":
		return host.ErrNotAllowed
	case len(answer.Errors) > 0:
		return host.Refused{Reason: host.Plain(answer.Errors[0].Message)}
	case answer.Data.Reply == nil || answer.Data.Reply.Comment == nil:
		return ErrUnreachable
	}
	return nil
}

func side(old bool) string {
	if old {
		return "LEFT"
	}
	return "RIGHT"
}

// Comment starts a conversation on one line of the pull request's latest
// commit.
func (c Client) Comment(ctx context.Context, token string, p host.Pull, at host.Place, text string) error {
	path, ok := pullPath(p)
	if !ok || at.File == "" || at.Line <= 0 || p.HeadCommit == "" {
		return ErrUnreachable
	}
	return c.change(ctx, http.MethodPost, path+"/comments", token,
		map[string]any{"body": text, "commit_id": p.HeadCommit, "path": at.File, "line": at.Line, "side": side(at.Old)}, nil)
}

var events = map[string]string{host.ReviewApproved: "APPROVE", host.ReviewChanges: "REQUEST_CHANGES", host.ReviewCommented: "COMMENT"}

// Review posts one review of the commit the reading saw: the verdict, the
// words for the author and the comments on lines, all at once.
func (c Client) Review(ctx context.Context, token string, p host.Pull, r host.NewReview) error {
	path, ok := pullPath(p)
	event := events[r.Verdict]
	if !ok || event == "" || p.HeadCommit == "" {
		return ErrUnreachable
	}
	comments := []map[string]any{}
	for _, m := range r.Remarks {
		if m.File == "" || m.Line <= 0 {
			return ErrUnreachable
		}
		comments = append(comments, map[string]any{"path": m.File, "line": m.Line, "side": side(m.Old), "body": m.Text})
	}
	return c.change(ctx, http.MethodPost, path+"/reviews", token,
		map[string]any{"commit_id": p.HeadCommit, "event": event, "body": r.Note, "comments": comments}, nil)
}

// Merge merges a pull request the way its repository allows: squash when it
// may, then a merge commit, then a rebase. The merge is pinned to the
// commit the reading saw, so GitHub refuses when something was pushed since.
func (c Client) Merge(ctx context.Context, token string, p host.Pull) error {
	path, ok := pullPath(p)
	if !ok || p.HeadCommit == "" {
		return ErrUnreachable
	}
	var repo struct {
		Squash *bool `json:"allow_squash_merge"`
		Commit *bool `json:"allow_merge_commit"`
		Rebase *bool `json:"allow_rebase_merge"`
	}
	res, err := c.send(ctx, http.MethodGet, "/repos/"+p.Repo, token, json2, nil)
	if err != nil {
		if err == ErrRefused {
			err = host.ErrNotAllowed
		}
		return err
	}
	err = json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&repo)
	res.Body.Close()
	if err != nil {
		return ErrUnreachable
	}
	method := ""
	for _, m := range []struct {
		name string
		ok   *bool
	}{{"squash", repo.Squash}, {"merge", repo.Commit}, {"rebase", repo.Rebase}} {
		if m.ok != nil && *m.ok {
			method = m.name
			break
		}
	}
	if method == "" { // GitHub shows these settings only to a token that may push
		return host.ErrNotAllowed
	}
	var done struct {
		Merged bool `json:"merged"`
	}
	done.Merged = true
	if err := c.change(ctx, http.MethodPut, path+"/merge", token, map[string]any{"merge_method": method, "sha": p.HeadCommit}, &done); err != nil {
		return err
	}
	if !done.Merged {
		return host.Refused{Reason: "GitHub answered that it did not merge"}
	}
	return nil
}

// AskReviewers asks people for a review. GitHub refuses the whole request
// when one of them cannot review in this repository.
func (c Client) AskReviewers(ctx context.Context, token string, p host.Pull, logins []string) error {
	path, ok := pullPath(p)
	if !ok || len(logins) == 0 || len(logins) > MaxReviewers {
		return ErrUnreachable
	}
	for _, l := range logins {
		if !validLogin(l) {
			return ErrUnreachable
		}
	}
	return c.change(ctx, http.MethodPost, path+"/requested_reviewers", token, map[string]any{"reviewers": logins}, nil)
}

// Close says why in a comment on the pull request's conversation, then
// closes it. Its branch stays: nothing is deleted, and the pull request can
// be reopened on GitHub. When the comment does not go through, nothing is
// closed.
func (c Client) Close(ctx context.Context, token string, p host.Pull, reason string) error {
	path, ok := pullPath(p)
	if !ok || strings.TrimSpace(reason) == "" {
		return ErrUnreachable
	}
	// a pull request is an issue too: its conversation is the issue's
	said := "/repos/" + p.Repo + "/issues/" + strconv.Itoa(p.Number) + "/comments"
	if err := c.change(ctx, http.MethodPost, said, token, map[string]any{"body": host.Clip(reason, host.MaxText)}, nil); err != nil {
		return err
	}
	return c.change(ctx, http.MethodPatch, path, token, map[string]any{"state": "closed"}, nil)
}

// maxRuns is how many workflow runs of one commit are looked at.
const maxRuns = 100

// rerunWhen are the ways a finished run ended that make running it again
// worth it.
var rerunWhen = map[string]bool{"failure": true, "cancelled": true, "timed_out": true, "startup_failure": true, "stale": true}

// RerunChecks runs the GitHub Actions of a pull request's head commit again.
// For each workflow it takes the latest run on that commit; when some of
// them failed or were cancelled, it runs their failed jobs again, and when
// none did, it runs the finished ones again. Checks that other services
// report are theirs to run; GitHub cannot ask them.
func (c Client) RerunChecks(ctx context.Context, token string, p host.Pull) error {
	if !ValidRepo(p.Repo) || !validCommit(p.HeadCommit) {
		return ErrUnreachable
	}
	res, err := c.send(ctx, http.MethodGet, "/repos/"+p.Repo+"/actions/runs?per_page="+strconv.Itoa(maxRuns)+"&head_sha="+p.HeadCommit, token, json2, nil)
	if err != nil {
		if err == ErrRefused {
			err = host.ErrNotAllowed
		}
		return err
	}
	var answer struct {
		Runs []struct {
			ID         int64  `json:"id"`
			Workflow   int64  `json:"workflow_id"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"workflow_runs"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&answer)
	res.Body.Close()
	if err != nil {
		return ErrUnreachable
	}
	seen := map[int64]bool{}
	var failed, finished []int64
	running := false
	for _, r := range answer.Runs { // newest first
		if r.ID <= 0 || seen[r.Workflow] {
			continue
		}
		seen[r.Workflow] = true
		switch {
		case r.Status != "completed":
			running = true
		case rerunWhen[r.Conclusion]:
			failed = append(failed, r.ID)
			finished = append(finished, r.ID)
		default:
			finished = append(finished, r.ID)
		}
	}
	path, ask := "/rerun", finished
	if len(failed) > 0 {
		path, ask = "/rerun-failed-jobs", failed
	}
	switch {
	case len(ask) == 0 && running:
		return host.Refused{Reason: "its checks are running already"}
	case len(ask) == 0:
		return host.Refused{Reason: "GitHub has no workflow runs on its latest commit to run again"}
	}
	for _, id := range ask {
		if err := c.change(ctx, http.MethodPost, "/repos/"+p.Repo+"/actions/runs/"+strconv.FormatInt(id, 10)+path, token, map[string]any{}, nil); err != nil {
			return err
		}
	}
	return nil
}

// validCommit says whether a text can be a full commit id.
func validCommit(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
