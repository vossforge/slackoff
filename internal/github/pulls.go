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
	"time"

	"github.com/vossforge/slackoff/internal/host"
)

// Limits of one reading. They are part of the question GitHub is asked, so
// an account with more than this sees the most recently updated ones.
const (
	MaxMine   = 50 // the owner's open pull requests
	MaxAsked  = 30 // open pull requests the owner is asked to review
	MaxMerged = 20 // the owner's pull requests merged lately
	// MaxCommits is how many of an own pull request's first commits are
	// read for the tracker keys their messages name.
	MaxCommits = 20
	// MaxDiff is how much of a pull request's changes is read.
	MaxDiff   = 4 << 20
	maxAnswer = 16 << 20
)

// pullsQuery is the one question; the limits above are written into it.
var pullsQuery = strings.NewReplacer("MAX_MINE", strconv.Itoa(MaxMine), "MAX_MERGED", strconv.Itoa(MaxMerged), "MAX_ASKED", strconv.Itoa(MaxAsked), "MAX_SAID", strconv.Itoa(host.MaxComments), "MAX_COMMITS", strconv.Itoa(MaxCommits), "MAX_HISTORY", strconv.Itoa(host.MaxHistory)).Replace(pullsText)

const pullsText = `query($mine: String!, $merged: String!, $asked: String!) {
  mine: search(query: $mine, type: ISSUE, first: MAX_MINE) { nodes { ...pull ...review } }
  merged: search(query: $merged, type: ISSUE, first: MAX_MERGED) { nodes { ...pull } }
  asked: search(query: $asked, type: ISSUE, first: MAX_ASKED) { nodes { ...pull ...asked } }
}
fragment pull on PullRequest {
  number title url body isDraft merged createdAt updatedAt
  baseRefName headRefName headRefOid mergeable
  author { login }
  repository { nameWithOwner defaultBranchRef { name } }
}
fragment asked on PullRequest {
  timelineItems(last: 30, itemTypes: [REVIEW_REQUESTED_EVENT]) { nodes { ...on ReviewRequestedEvent { createdAt requestedReviewer { ...on User { login } } } } }
  reviewRequests(first: 30) { nodes { requestedReviewer { __typename ...on User { login } ...on Team { name } ...on Bot { login } ...on Mannequin { login } } } }
}
fragment review on PullRequest {
  reviewDecision mergeStateStatus
  repository { viewerPermission }
  ...asked
  latestReviews(first: 30) { nodes { state submittedAt body url author { __typename login } } }
  named: commits(first: MAX_COMMITS) { nodes { commit { messageHeadline } } }
  history: commits(last: MAX_HISTORY) { totalCount nodes { commit { abbreviatedOid messageHeadline committedDate url author { name user { login } } } } }
  commits(last: 1) { nodes { commit { statusCheckRollup { state contexts(first: 60) { nodes {
    __typename
    ...on CheckRun { name status conclusion detailsUrl title }
    ...on StatusContext { context state targetUrl description }
  } } } } } }
  reviewThreads(first: 60) { nodes {
    id isResolved isOutdated path line originalLine diffSide
    opener: comments(first: 1) { nodes { author { __typename login } } }
    latest: comments(last: 1) { nodes { author { __typename login } body createdAt url } }
    said: comments(first: MAX_SAID) { nodes { author { __typename login } body createdAt url diffHunk } }
  } }
}`

type gqlActor struct {
	Type  string `json:"__typename"`
	Login string `json:"login"`
	Name  string `json:"name"`
}

type gqlPull struct {
	checksHidden bool // GitHub named this pull request's checks among what it refused

	Number     int       `json:"number"`
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	Body       string    `json:"body"`
	IsDraft    bool      `json:"isDraft"`
	Merged     bool      `json:"merged"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Base       string    `json:"baseRefName"`
	Head       string    `json:"headRefName"`
	HeadOid    string    `json:"headRefOid"`
	Mergeable  string    `json:"mergeable"`
	Decision   string    `json:"reviewDecision"`
	MergeState string    `json:"mergeStateStatus"`
	Author     *gqlActor `json:"author"`
	Repository struct {
		Name       string `json:"nameWithOwner"`
		Permission string `json:"viewerPermission"`
		Default    *struct {
			Name string `json:"name"`
		} `json:"defaultBranchRef"`
	} `json:"repository"`
	Timeline struct {
		Nodes []struct {
			CreatedAt time.Time `json:"createdAt"`
			Reviewer  *gqlActor `json:"requestedReviewer"`
		} `json:"nodes"`
	} `json:"timelineItems"`
	Requests struct {
		Nodes []struct {
			Reviewer *gqlActor `json:"requestedReviewer"`
		} `json:"nodes"`
	} `json:"reviewRequests"`
	Reviews struct {
		Nodes []struct {
			State     string    `json:"state"`
			Submitted time.Time `json:"submittedAt"`
			Body      string    `json:"body"`
			URL       string    `json:"url"`
			Author    *gqlActor `json:"author"`
		} `json:"nodes"`
	} `json:"latestReviews"`
	Commits struct {
		Nodes []struct {
			Commit struct {
				Rollup *struct {
					State    string `json:"state"`
					Contexts struct {
						Nodes []gqlCheck `json:"nodes"`
					} `json:"contexts"`
				} `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
	Threads struct {
		Nodes []gqlThread `json:"nodes"`
	} `json:"reviewThreads"`
	Named struct {
		Nodes []struct {
			Commit struct {
				Headline string `json:"messageHeadline"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"named"`
	History struct {
		Total int `json:"totalCount"`
		Nodes []struct {
			Commit struct {
				Hash     string    `json:"abbreviatedOid"`
				Headline string    `json:"messageHeadline"`
				Time     time.Time `json:"committedDate"`
				URL      string    `json:"url"`
				Author   *struct {
					Name string    `json:"name"`
					User *gqlActor `json:"user"`
				} `json:"author"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"history"`
}

type gqlCheck struct {
	Type        string `json:"__typename"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Conclusion  string `json:"conclusion"`
	DetailsURL  string `json:"detailsUrl"`
	Title       string `json:"title"`
	Context     string `json:"context"`
	State       string `json:"state"`
	TargetURL   string `json:"targetUrl"`
	Description string `json:"description"`
}

type gqlThread struct {
	ID       string `json:"id"`
	Resolved bool   `json:"isResolved"`
	Outdated bool   `json:"isOutdated"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Original int    `json:"originalLine"`
	Side     string `json:"diffSide"`
	Opener   struct {
		Nodes []struct {
			Author *gqlActor `json:"author"`
		} `json:"nodes"`
	} `json:"opener"`
	Latest struct {
		Nodes []struct {
			Author    *gqlActor `json:"author"`
			Body      string    `json:"body"`
			CreatedAt time.Time `json:"createdAt"`
			URL       string    `json:"url"`
		} `json:"nodes"`
	} `json:"latest"`
	Said struct {
		Nodes []struct {
			Author    *gqlActor `json:"author"`
			Body      string    `json:"body"`
			CreatedAt time.Time `json:"createdAt"`
			URL       string    `json:"url"`
			Hunk      string    `json:"diffHunk"`
		} `json:"nodes"`
	} `json:"said"`
}

// Pulls reads the owner's open pull requests, the ones merged since a day,
// and the open ones whose review is asked of the owner or of a team the
// owner is in; the ones asked only of a team say so. It is one question to
// GitHub. No error it returns contains the token.
func (c Client) Pulls(ctx context.Context, token, login string, mergedSince time.Time) (Pulls, error) {
	if !validLogin(login) {
		return Pulls{}, ErrUnreachable
	}
	question, err := json.Marshal(map[string]any{"query": pullsQuery, "variables": map[string]string{
		"mine":   "is:pr is:open archived:false sort:updated-desc author:" + login,
		"merged": "is:pr is:merged sort:updated-desc author:" + login + " merged:>=" + mergedSince.UTC().Format("2006-01-02"),
		"asked":  "is:pr is:open archived:false sort:updated-desc review-requested:" + login, // the owner, or a team of the owner's
	}})
	if err != nil {
		return Pulls{}, ErrUnreachable
	}
	// mergeStateStatus was a preview once: servers that still want it read the header, the rest ignore it
	res, err := c.send(ctx, http.MethodPost, "/graphql", token, "application/vnd.github.merge-info-preview+json, application/json", bytes.NewReader(question))
	if err != nil {
		return Pulls{}, err
	}
	defer res.Body.Close()
	var answer struct {
		Data *struct {
			Mine   *struct{ Nodes []gqlPull } `json:"mine"`
			Merged *struct{ Nodes []gqlPull } `json:"merged"`
			Asked  *struct{ Nodes []gqlPull } `json:"asked"`
		} `json:"data"`
		Errors []struct {
			Path []any `json:"path"` // where in the answer something was refused, e.g. mine, nodes, 0, commits, …
		} `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&answer); err != nil {
		return Pulls{}, ErrUnreachable
	}
	// GitHub answers with what the token may read and leaves the rest out;
	// only an answer without any list at all is no answer.
	if answer.Data == nil || answer.Data.Mine == nil {
		return Pulls{}, ErrRefused
	}
	for _, e := range answer.Errors { // remember whose checks were refused, so "none" is not claimed for them
		if len(e.Path) < 4 || e.Path[0] != "mine" || e.Path[3] != "commits" {
			continue
		}
		if i, ok := e.Path[2].(float64); ok && i >= 0 && int(i) < len(answer.Data.Mine.Nodes) {
			answer.Data.Mine.Nodes[int(i)].checksHidden = true
		}
	}
	out := Pulls{Mine: pulls(answer.Data.Mine.Nodes, false), Merged: []Pull{}, Asked: []Pull{}}
	for i := range out.Mine { // their review decision was asked for: GitHub leaves it empty when no rule wants a review
		out.Mine[i].Ruled = true
	}
	if answer.Data.Merged != nil {
		out.Merged = pulls(answer.Data.Merged.Nodes, false)
	}
	if answer.Data.Asked != nil {
		for _, n := range answer.Data.Asked.Nodes {
			if p, ok := pull(n, true); ok {
				p.ForTeam = !askedInPerson(n, login)
				out.Asked = append(out.Asked, p)
			}
		}
	} else { // the rest was read: the reviews asked of the owner were not, and the page says so
		out.AskedMissing = true
	}
	switch {
	case res.Header.Get("X-GitHub-SSO") != "": // GitHub left out what single sign-on hides
		out.Note = SSONote
	case fineGrained(token) && len(out.Mine)+len(out.Merged)+len(out.Asked) == 0:
		out.Note = "No pull requests were found. " + PendingNote
	}
	return out, nil
}

// askedInPerson says whether an open review request of the pull request
// names the owner's login; GitHub also finds the ones asked only of a team
// the owner is in, and a team named like the owner is still a team.
func askedInPerson(n gqlPull, login string) bool {
	for _, r := range n.Requests.Nodes {
		if r.Reviewer != nil && r.Reviewer.Type == "User" && strings.EqualFold(r.Reviewer.Login, login) {
			return true
		}
	}
	return false
}

func pulls(nodes []gqlPull, asked bool) []Pull {
	out := []Pull{}
	for _, n := range nodes {
		if p, ok := pull(n, asked); ok {
			out = append(out, p)
		}
	}
	return out
}

// pull turns GitHub's answer about one pull request into ours. Anything
// that does not look like a pull request of a repository is left out. For a
// pull request somebody else wrote only the times people were asked are
// known, not who still owes a review.
func pull(n gqlPull, others bool) (Pull, bool) {
	if n.Number <= 0 || !ValidRepo(n.Repository.Name) {
		return Pull{}, false
	}
	p := Pull{
		Repo: n.Repository.Name, Number: n.Number, Title: host.Clip(n.Title, 300), Body: host.Clip(n.Body, MaxText), Link: host.WebLink(n.URL),
		Author: login(n.Author), Draft: n.IsDraft, Merged: n.Merged, Head: n.Head, Base: n.Base, HeadCommit: n.HeadOid,
		Conflict: n.Mergeable == "CONFLICTING", Created: n.CreatedAt, Updated: n.UpdatedAt,
		Checks: []Check{}, Asked: []Asked{}, Reviews: []Review{}, Threads: []Thread{},
	}
	if n.Repository.Default != nil {
		p.DefaultBranch = n.Repository.Default.Name
	}
	switch n.Decision {
	case "APPROVED":
		p.Decision = ReviewApproved
	case "CHANGES_REQUESTED":
		p.Decision = ReviewChanges
	case "REVIEW_REQUIRED":
		p.Decision = host.ReviewRequired
	}

	asked := map[string]time.Time{} // the latest time each person was asked
	for _, e := range n.Timeline.Nodes {
		if who := login(e.Reviewer); who != "" && e.CreatedAt.After(asked[who]) {
			asked[who] = e.CreatedAt
		}
	}
	for _, r := range n.Requests.Nodes {
		switch {
		case r.Reviewer == nil:
		case r.Reviewer.Type == "Team":
			if r.Reviewer.Name != "" {
				p.Asked = append(p.Asked, Asked{Login: host.Clip(r.Reviewer.Name, 80)})
			}
		case r.Reviewer.Type == "User" || r.Reviewer.Type == "Mannequin":
			if who := login(r.Reviewer); who != "" {
				p.Asked = append(p.Asked, Asked{Login: who, Since: asked[who]})
			}
		}
	}
	if others {
		for _, a := range p.Asked { // asked now and named already
			delete(asked, a.Login)
		}
		for who, since := range asked {
			p.Asked = append(p.Asked, Asked{Login: who, Since: since})
		}
	}
	for _, r := range n.Reviews.Nodes {
		state := ""
		switch r.State {
		case "APPROVED":
			state = ReviewApproved
		case "CHANGES_REQUESTED":
			state = ReviewChanges
		case "COMMENTED":
			state = ReviewCommented
		}
		if who := login(r.Author); who != "" && state != "" {
			p.Reviews = append(p.Reviews, Review{Login: who, Bot: bot(r.Author), State: state, At: r.Submitted, Text: host.Clip(r.Body, MaxText), Link: host.WebLink(r.URL)})
		}
	}
	if len(n.Commits.Nodes) > 0 && n.Commits.Nodes[0].Commit.Rollup != nil {
		roll := n.Commits.Nodes[0].Commit.Rollup
		switch roll.State {
		case "SUCCESS":
			p.CI = CheckOk
		case "FAILURE", "ERROR":
			p.CI = CheckFail
		case "PENDING", "EXPECTED":
			p.CI = CheckRunning
		}
		for _, c := range roll.Contexts.Nodes {
			if ch, ok := check(c); ok {
				p.Checks = append(p.Checks, ch)
			}
		}
	}
	for _, c := range n.Named.Nodes {
		if c.Commit.Headline != "" {
			p.Commits = append(p.Commits, host.Clip(c.Commit.Headline, 200))
		}
	}
	for i := len(n.History.Nodes) - 1; i >= 0; i-- { // GitHub gives the last ones oldest first
		c := n.History.Nodes[i].Commit
		hash := host.ShortHash(c.Hash)
		if hash == "" {
			continue
		}
		who := ""
		if a := c.Author; a != nil {
			if who = a.Name; a.User != nil && a.User.Login != "" {
				who = a.User.Login
			}
		}
		p.History = append(p.History, host.Commit{Hash: hash, Title: host.Clip(host.Plain(c.Headline), 200), Author: host.Clip(host.Plain(who), 80), Time: c.Time, Link: host.WebLink(c.URL)})
	}
	p.HistoryCount = max(n.History.Total, len(p.History))
	p.ChecksHidden = n.checksHidden && p.CI == "" // an overall result that did arrive is enough to go by
	p.Hold = hold(n, p.CI)
	for _, t := range n.Threads.Nodes {
		if th, ok := thread(t); ok {
			p.Threads = append(p.Threads, th)
		}
	}
	return p, true
}

// hold says what GitHub says keeps one of the owner's pull requests from
// merging: the token's rights in the repository, then its merge state.
// BLOCKED is the branch's rules: required checks while some still run, a
// review it lacks (the review decision says that one), or another rule.
func hold(n gqlPull, ci string) string {
	switch n.Repository.Permission {
	case "READ", "TRIAGE":
		return host.HoldRights
	}
	switch n.MergeState {
	case "BLOCKED":
		switch {
		case ci == CheckRunning:
			return host.HoldChecks
		case n.Decision == "REVIEW_REQUIRED" || n.Decision == "CHANGES_REQUESTED":
			return "" // the review state says it
		}
		return host.HoldBlocked
	case "BEHIND":
		return host.HoldBehind
	case "UNKNOWN":
		if n.Mergeable == "UNKNOWN" {
			return host.HoldPending
		}
	}
	return ""
}

func check(c gqlCheck) (Check, bool) {
	switch c.Type {
	case "CheckRun":
		out := Check{Name: host.Clip(c.Name, 120), Link: host.WebLink(c.DetailsURL), State: CheckRunning}
		if c.Status == "COMPLETED" {
			switch c.Conclusion {
			case "SUCCESS":
				out.State = CheckOk
			case "NEUTRAL", "SKIPPED":
				out.State = CheckSkipped
			case "STALE":
				out.State, out.Stale = CheckSkipped, true
			case "CANCELLED":
				out.State, out.Detail, out.Stale = CheckFail, host.Clip(c.Title, 300), true
			default:
				out.State, out.Detail = CheckFail, host.Clip(c.Title, 300)
			}
		}
		return out, out.Name != ""
	case "StatusContext":
		out := Check{Name: host.Clip(c.Context, 120), Link: host.WebLink(c.TargetURL), State: CheckRunning}
		switch c.State {
		case "SUCCESS":
			out.State = CheckOk
		case "FAILURE", "ERROR":
			out.State, out.Detail = CheckFail, host.Clip(c.Description, 300)
		}
		return out, out.Name != ""
	}
	return Check{}, false
}

func thread(t gqlThread) (Thread, bool) {
	if t.ID == "" || len(t.Latest.Nodes) == 0 {
		return Thread{}, false
	}
	last := t.Latest.Nodes[0]
	out := Thread{ID: t.ID, Resolved: t.Resolved, Outdated: t.Outdated, File: host.Clip(t.Path, 500), Line: t.Line, Old: t.Side == "LEFT",
		Last: login(last.Author), Bot: bot(last.Author), Text: host.Clip(last.Body, MaxText), At: last.CreatedAt, Link: host.WebLink(last.URL)}
	if out.Line == 0 {
		out.Line = t.Original
	}
	if len(t.Opener.Nodes) > 0 {
		out.Opener = login(t.Opener.Nodes[0].Author)
		out.Bot = out.Bot || bot(t.Opener.Nodes[0].Author)
	}
	for i, c := range t.Said.Nodes {
		if i == 0 {
			out.Code = host.CodeAbove(c.Hunk)
		}
		if i < host.MaxComments {
			out.Said = append(out.Said, host.Comment{Login: login(c.Author), Bot: bot(c.Author), Text: host.Clip(c.Body, MaxText), At: c.CreatedAt, Link: host.WebLink(c.URL)})
		}
	}
	return out, true
}

func login(a *gqlActor) string {
	if a == nil || !validLogin(a.Login) {
		return ""
	}
	return a.Login
}

func bot(a *gqlActor) bool {
	return a != nil && (a.Type == "Bot" || strings.HasSuffix(a.Login, "[bot]"))
}

// ValidRepo says whether a name is what GitHub calls a repository:
// owner/name, in the characters GitHub allows.
func ValidRepo(name string) bool {
	owner, repo, ok := strings.Cut(name, "/")
	if !ok || !validLogin(owner) || repo == "" || len(repo) > 100 || repo == "." || repo == ".." {
		return false
	}
	for _, r := range repo {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

// Diff returns what a pull request changes, as a unified diff cut at
// MaxDiff.
func (c Client) Diff(ctx context.Context, token, repo string, number int) (string, error) {
	if !ValidRepo(repo) || number <= 0 {
		return "", ErrUnreachable
	}
	res, err := c.send(ctx, http.MethodGet, "/repos/"+repo+"/pulls/"+strconv.Itoa(number), token, "application/vnd.github.diff", nil)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	text, err := io.ReadAll(io.LimitReader(res.Body, MaxDiff))
	if err != nil {
		return "", ErrUnreachable
	}
	return string(text), nil
}

var _ host.Remarker = Client{}

// maxRemarks is how many review comments one question may bring.
const maxRemarks = 100

// Remarks returns the latest comments written on lines in the reviews of
// one repository, newest first. Comments of automations are left out.
func (c Client) Remarks(ctx context.Context, token, repo string, limit int) ([]host.Said, error) {
	if !ValidRepo(repo) || limit <= 0 {
		return nil, ErrUnreachable
	}
	limit = min(limit, maxRemarks)
	res, err := c.send(ctx, http.MethodGet, "/repos/"+repo+"/pulls/comments?sort=created&direction=desc&per_page="+strconv.Itoa(limit), token, "application/vnd.github+json", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var body []struct {
		Body string    `json:"body"`
		Path string    `json:"path"`
		At   time.Time `json:"created_at"`
		User *struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"user"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&body); err != nil {
		return nil, ErrUnreachable
	}
	out := []host.Said{}
	for _, b := range body {
		if b.User == nil || b.User.Type == "Bot" || !validLogin(b.User.Login) || strings.HasSuffix(b.User.Login, "[bot]") || strings.TrimSpace(b.Body) == "" {
			continue
		}
		out = append(out, host.Said{Login: b.User.Login, File: b.Path, Text: b.Body, At: b.At.UTC()})
	}
	return out, nil
}
