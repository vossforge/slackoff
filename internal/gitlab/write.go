// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/vossforge/slackoff/internal/host"
)

// This file changes things on GitLab. Every function is one change the
// owner asked for with a click, sent under the owner's own token. Nothing
// here runs on anybody else's word, and nothing is tried twice: when no
// answer comes, the caller is told that the outcome is not known.

// MaxReviewers is how many people one request may ask.
const MaxReviewers = 15

// change sends one change. GitLab's yes is read into out when out is given;
// its no comes back as host.ErrNotAllowed or as host.Refused with its words.
func (c Client) change(ctx context.Context, method, path, token string, in, out any) error {
	res, err := c.do(ctx, method, path, token, in)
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
		return host.ErrRejected
	case code == http.StatusTooManyRequests:
		return host.Refused{Reason: "GitLab asks to wait a little before the next change"}
	case code == http.StatusForbidden || code == http.StatusNotFound:
		return host.ErrNotAllowed // GitLab also answers "not found" for what a token may not touch
	case code >= 400 && code < 500:
		return host.Refused{Reason: reason(res.Body)}
	}
	return host.ErrUnreachable
}

// reason reads why GitLab said no. It answers with a sentence, or with a
// list of sentences for each field it did not like.
func reason(body io.Reader) string {
	var answer struct {
		Message json.RawMessage `json:"message"`
		Error   string          `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(body, maxBody)).Decode(&answer)
	var plain string
	var fields map[string][]string
	var lines []string
	switch {
	case json.Unmarshal(answer.Message, &plain) == nil && plain != "":
	case json.Unmarshal(answer.Message, &lines) == nil && len(lines) > 0:
		plain = lines[0]
	case json.Unmarshal(answer.Message, &fields) == nil:
		for name, said := range fields {
			if len(said) > 0 {
				plain = name + " " + said[0]
				break
			}
		}
	}
	if plain == "" {
		plain = answer.Error
	}
	return host.Plain(plain)
}

// ask sends one question or mutation to GitLab's GraphQL API, for the two
// changes its REST API has no word for.
func (c Client) ask(ctx context.Context, token, query string, variables map[string]any, name string) error {
	res, err := c.send(ctx, http.MethodPost, "/api/graphql", token, map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return host.ErrRejected
	case http.StatusForbidden, http.StatusNotFound:
		return host.ErrNotAllowed
	default:
		return host.ErrUnreachable
	}
	var answer struct {
		Data map[string]*struct {
			Errors []string `json:"errors"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&answer); err != nil {
		return host.ErrUnreachable
	}
	switch done := answer.Data[name]; {
	case len(answer.Errors) > 0:
		return host.Refused{Reason: host.Plain(answer.Errors[0].Message)}
	case done == nil:
		return host.ErrNotAllowed // GitLab answers with nothing for what the token may not change
	case len(done.Errors) > 0:
		return host.Refused{Reason: host.Plain(done.Errors[0])}
	}
	return nil
}

// Reply answers in a conversation on the code, under the owner's name.
func (c Client) Reply(ctx context.Context, token string, p host.Pull, thread, text string) error {
	path, ok := mrPath(p.Repo, p.Number)
	if !ok || !validThread(thread) || strings.TrimSpace(text) == "" {
		return host.ErrUnreachable
	}
	return c.change(ctx, http.MethodPost, path+"/discussions/"+thread+"/notes", token, map[string]any{"body": text}, nil)
}

// position says where on the changes a comment goes, the way GitLab wants
// it: an added line by its new number, a removed one by its old number, a
// line that did not change by both.
func position(p host.Pull, files []fileDiff, at host.Place) (map[string]any, bool) {
	if at.File == "" || at.Line <= 0 || p.HeadCommit == "" || p.BaseCommit == "" {
		return nil, false
	}
	start := p.StartCommit
	if start == "" {
		start = p.BaseCommit
	}
	for _, f := range files {
		if !at.Old && f.NewPath != at.File || at.Old && f.OldPath != at.File {
			continue
		}
		pos := map[string]any{"position_type": "text", "base_sha": p.BaseCommit, "start_sha": start, "head_sha": p.HeadCommit, "old_path": f.OldPath, "new_path": f.NewPath}
		before, after := 0, 0
		for _, line := range strings.Split(f.Diff, "\n") {
			switch {
			case strings.HasPrefix(line, "@@"):
				before, after = hunk(line)
				continue
			case line == "" || line[0] == '\\':
				continue
			}
			switch line[0] {
			case '+':
				if !at.Old && after == at.Line {
					pos["new_line"] = after
					return pos, true
				}
				after++
			case '-':
				if at.Old && before == at.Line {
					pos["old_line"] = before
					return pos, true
				}
				before++
			default:
				if !at.Old && after == at.Line || at.Old && before == at.Line {
					pos["old_line"], pos["new_line"] = before, after
					return pos, true
				}
				before++
				after++
			}
		}
	}
	return nil, false
}

// hunk reads where a piece of a diff starts: "@@ -12,6 +14,8 @@".
func hunk(line string) (before, after int) {
	for _, part := range strings.Fields(line) {
		number, _, _ := strings.Cut(strings.TrimLeft(part, "+-"), ",")
		n, err := strconv.Atoi(number)
		switch {
		case err != nil:
		case strings.HasPrefix(part, "-"):
			before = n
		case strings.HasPrefix(part, "+"):
			after = n
		}
	}
	return before, after
}

var notThere = host.Refused{Reason: "this line is no longer part of the changes; read the merge request again"}

// Comment starts a conversation on one line of the merge request's latest
// changes.
func (c Client) Comment(ctx context.Context, token string, p host.Pull, at host.Place, text string) error {
	path, ok := mrPath(p.Repo, p.Number)
	if !ok || strings.TrimSpace(text) == "" {
		return host.ErrUnreachable
	}
	files, err := c.files(ctx, token, p.Repo, p.Number)
	if err != nil {
		return writing(err)
	}
	pos, ok := position(p, files, at)
	if !ok {
		return notThere
	}
	return c.change(ctx, http.MethodPost, path+"/discussions", token, map[string]any{"body": text, "position": pos}, nil)
}

// writing turns what a reading said into what a change says: before a
// change, "may not read" means "may not do this".
func writing(err error) error {
	if errors.Is(err, host.ErrRefused) {
		return host.ErrNotAllowed
	}
	return err
}

const requestChanges = `mutation($project: ID!, $iid: String!) {
  mergeRequestRequestChanges(input: {projectPath: $project, iid: $iid}) { errors }
}`

// Review posts the owner's review of somebody else's merge request. The
// comments are first written as drafts only the owner sees, then the
// verdict is given for the commit the reading saw, and only then the drafts
// are posted together. When something fails before the verdict, the drafts
// are taken back and nothing has happened.
func (c Client) Review(ctx context.Context, token string, p host.Pull, r host.NewReview) error {
	path, ok := mrPath(p.Repo, p.Number)
	if !ok || p.HeadCommit == "" || r.Verdict != host.ReviewApproved && r.Verdict != host.ReviewChanges && r.Verdict != host.ReviewCommented {
		return host.ErrUnreachable
	}
	var drafts []map[string]any
	if len(r.Remarks) > 0 {
		files, err := c.files(ctx, token, p.Repo, p.Number)
		if err != nil {
			return writing(err)
		}
		for _, m := range r.Remarks {
			pos, ok := position(p, files, m.Place)
			if !ok {
				return notThere
			}
			drafts = append(drafts, map[string]any{"note": m.Text, "position": pos})
		}
	}
	if note := strings.TrimSpace(r.Note); note != "" {
		drafts = append(drafts, map[string]any{"note": note})
	}
	var written []int64
	back := func(err error) error { // best effort: a draft left behind is seen by the owner alone
		for _, id := range written {
			_ = c.change(ctx, http.MethodDelete, path+"/draft_notes/"+strconv.FormatInt(id, 10), token, nil, nil)
		}
		return err
	}
	for _, d := range drafts {
		var made struct {
			ID int64 `json:"id"`
		}
		if err := c.change(ctx, http.MethodPost, path+"/draft_notes", token, d, &made); err != nil {
			return back(err)
		}
		written = append(written, made.ID)
	}
	switch r.Verdict {
	case host.ReviewApproved:
		if err := c.change(ctx, http.MethodPost, path+"/approve", token, map[string]any{"sha": p.HeadCommit}, nil); err != nil {
			return back(err)
		}
	case host.ReviewChanges:
		if err := c.ask(ctx, token, requestChanges, map[string]any{"project": p.Repo, "iid": strconv.Itoa(p.Number)}, "mergeRequestRequestChanges"); err != nil {
			return back(err)
		}
	}
	if len(drafts) == 0 {
		return nil
	}
	err := c.change(ctx, http.MethodPost, path+"/draft_notes/bulk_publish", token, map[string]any{}, nil)
	var no host.Refused
	if r.Verdict != host.ReviewCommented && (errors.As(err, &no) || errors.Is(err, host.ErrNotAllowed)) {
		return host.Refused{Reason: "your verdict is given, but the comments were not posted. They wait on GitLab as your pending review; submit them there"}
	}
	return err
}

// Merge merges a merge request the way its project is set up: GitLab knows
// the method, and whether the commits are squashed is what the merge
// request says. The merge is pinned to the commit the reading saw, so
// GitLab refuses when something was pushed since.
func (c Client) Merge(ctx context.Context, token string, p host.Pull) error {
	path, ok := mrPath(p.Repo, p.Number)
	if !ok || p.HeadCommit == "" {
		return host.ErrUnreachable
	}
	var now mergeRequest
	if _, err := c.get(ctx, path, token, &now); err != nil {
		return writing(err)
	}
	in := map[string]any{"sha": p.HeadCommit, "squash": now.SquashOnMerge}
	if now.RemoveSource != nil {
		in["should_remove_source_branch"] = *now.RemoveSource
	}
	var done struct {
		State string `json:"state"`
	}
	res, err := c.do(ctx, http.MethodPut, path+"/merge", token, in)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK, http.StatusCreated:
		_ = json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&done)
		if done.State != "" && done.State != "merged" {
			return host.Refused{Reason: "GitLab answered that it did not merge"}
		}
		return nil
	case http.StatusUnauthorized: // GitLab's word for "you may not merge this" too; the reading just before proved the token
		return host.ErrNotAllowed
	case http.StatusForbidden, http.StatusNotFound:
		return host.ErrNotAllowed
	case http.StatusMethodNotAllowed:
		return host.Refused{Reason: "it cannot be merged right now: its checks, approvals or open conversations are in the way"}
	case http.StatusConflict:
		return host.Refused{Reason: "new commits arrived since you looked"}
	case http.StatusTooManyRequests:
		return host.Refused{Reason: "GitLab asks to wait a little before the next change"}
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return host.Refused{Reason: reason(res.Body)}
	}
	return host.ErrUnreachable
}

const askAgain = `mutation($project: ID!, $iid: String!, $user: UserID!) {
  mergeRequestReviewerRereview(input: {projectPath: $project, iid: $iid, userId: $user}) { errors }
}`

// AskReviewers asks people for a review: new ones are added to the
// reviewers, and somebody who reviewed before is asked to look again.
// Nobody is guessed: a name GitLab does not know is refused before anything
// changes.
func (c Client) AskReviewers(ctx context.Context, token string, p host.Pull, logins []string) error {
	path, ok := mrPath(p.Repo, p.Number)
	if !ok || len(logins) == 0 || len(logins) > MaxReviewers {
		return host.ErrUnreachable
	}
	var ids []int64
	for _, l := range logins {
		if !ValidLogin(l) {
			return host.ErrUnreachable
		}
		var found []user
		if _, err := c.get(ctx, "/users?username="+url.QueryEscape(l), token, &found); err != nil {
			return writing(err)
		}
		if len(found) != 1 || !strings.EqualFold(found[0].Username, l) {
			return host.Refused{Reason: "GitLab knows nobody called " + l}
		}
		ids = append(ids, found[0].ID)
	}
	var now mergeRequest
	if _, err := c.get(ctx, path, token, &now); err != nil {
		return writing(err)
	}
	have := map[int64]bool{}
	all := []int64{}
	for _, u := range now.Reviewers {
		have[u.ID] = true
		all = append(all, u.ID)
	}
	var again, fresh []int64
	for _, id := range ids {
		if have[id] {
			again = append(again, id)
		} else {
			fresh = append(fresh, id)
			all = append(all, id)
		}
	}
	if len(fresh) > 0 {
		var after mergeRequest
		if err := c.change(ctx, http.MethodPut, path, token, map[string]any{"reviewer_ids": all}, &after); err != nil {
			return err
		}
		kept := map[int64]bool{}
		for _, u := range after.Reviewers {
			kept[u.ID] = true
		}
		for _, id := range fresh {
			if len(after.Reviewers) > 0 && !kept[id] {
				return host.Refused{Reason: "GitLab did not add everybody: this GitLab may allow one reviewer for a merge request only"}
			}
		}
	}
	for _, id := range again {
		if err := c.ask(ctx, token, askAgain, map[string]any{"project": p.Repo, "iid": strconv.Itoa(p.Number), "user": "gid://gitlab/User/" + strconv.FormatInt(id, 10)}, "mergeRequestReviewerRereview"); err != nil {
			return err
		}
	}
	return nil
}

// Close says why in a comment on the merge request, then closes it. Its
// source branch stays: nothing is deleted, and the merge request can be
// reopened on GitLab. When the comment does not go through, nothing is
// closed.
func (c Client) Close(ctx context.Context, token string, p host.Pull, reason string) error {
	path, ok := mrPath(p.Repo, p.Number)
	if !ok || strings.TrimSpace(reason) == "" {
		return host.ErrUnreachable
	}
	if err := c.change(ctx, http.MethodPost, path+"/notes", token, map[string]any{"body": host.Clip(reason, host.MaxText)}, nil); err != nil {
		return err
	}
	return c.change(ctx, http.MethodPut, path, token, map[string]any{"state_event": "close"}, nil)
}

// RerunChecks runs a merge request's pipeline again: the latest one is
// retried when it failed or was cancelled, which runs its failed and
// cancelled jobs again, and a new one is started for the merge request when
// it finished otherwise.
func (c Client) RerunChecks(ctx context.Context, token string, p host.Pull) error {
	path, ok := mrPath(p.Repo, p.Number)
	if !ok {
		return host.ErrUnreachable
	}
	var pipelines []struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if _, err := c.get(ctx, path+"/pipelines?per_page=1", token, &pipelines); err != nil {
		if errors.Is(err, host.ErrRefused) {
			err = host.ErrNotAllowed
		}
		return err
	}
	if len(pipelines) == 0 || pipelines[0].ID <= 0 {
		return host.Refused{Reason: "GitLab has no pipeline for this merge request to run again"}
	}
	last := pipelines[0]
	switch last.Status {
	case "failed", "canceled":
		return c.change(ctx, http.MethodPost, "/projects/"+url.PathEscape(p.Repo)+"/pipelines/"+strconv.FormatInt(last.ID, 10)+"/retry", token, map[string]any{}, nil)
	case "success", "skipped", "manual":
		return c.change(ctx, http.MethodPost, path+"/pipelines", token, map[string]any{}, nil)
	}
	return host.Refused{Reason: "its pipeline is running already"}
}
