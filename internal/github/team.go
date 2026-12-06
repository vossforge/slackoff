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
	"github.com/vossforge/slackoff/internal/team"
)

// The team lead's view reads every pull request of the repositories worked
// on, whoever wrote it: the open ones and the ones merged since a date. It
// only reads.

const (
	// MaxTeamRepos is how many repositories the team view reads.
	MaxTeamRepos = 40
	// teamPage is how many pull requests one search brings, the most a
	// search gives at once.
	teamPage = 100
	// maxSearch is how long GitHub lets a search be.
	maxSearch = 256
)

const teamQuery = `query($open: String!, $merged: String!) {
  open: search(query: $open, type: ISSUE, first: 100) { nodes { ...on PullRequest {
    number title url isDraft createdAt reviewDecision
    author { login }
    repository { nameWithOwner }
    reviewRequests(first: 20) { nodes { requestedReviewer { __typename ...on User { login } } } }
    latestReviews(first: 20) { nodes { state author { __typename login } } }
    timelineItems(last: 30, itemTypes: [REVIEW_REQUESTED_EVENT]) { nodes { ...on ReviewRequestedEvent { createdAt requestedReviewer { ...on User { login } } } } }
    commits(last: 1) { nodes { commit { statusCheckRollup { state } } } }
  } } }
  merged: search(query: $merged, type: ISSUE, first: 100) { nodes { ...on PullRequest {
    number mergedAt author { login } repository { nameWithOwner }
  } } }
}`

type gqlTeamPull struct {
	Number     int       `json:"number"`
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	IsDraft    bool      `json:"isDraft"`
	CreatedAt  time.Time `json:"createdAt"`
	MergedAt   time.Time `json:"mergedAt"`
	Decision   string    `json:"reviewDecision"`
	Author     *gqlActor `json:"author"`
	Repository struct {
		Name string `json:"nameWithOwner"`
	} `json:"repository"`
	Requests struct {
		Nodes []struct {
			Reviewer *gqlActor `json:"requestedReviewer"`
		} `json:"nodes"`
	} `json:"reviewRequests"`
	Reviews struct {
		Nodes []struct {
			State  string    `json:"state"`
			Author *gqlActor `json:"author"`
		} `json:"nodes"`
	} `json:"latestReviews"`
	Timeline struct {
		Nodes []struct {
			CreatedAt time.Time `json:"createdAt"`
			Reviewer  *gqlActor `json:"requestedReviewer"`
		} `json:"nodes"`
	} `json:"timelineItems"`
	Commits struct {
		Nodes []struct {
			Commit struct {
				Rollup *struct {
					State string `json:"state"`
				} `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

// TeamPulls reads the pull requests of these repositories for the team
// view: every open one, and the ones merged since a date. cut says that a
// search found more than it could bring. No error it returns contains the
// token.
func (c Client) TeamPulls(ctx context.Context, token string, repos []string, mergedSince time.Time) (pulls []team.Pull, cut bool, err error) {
	pulls = []team.Pull{}
	for _, part := range searchParts(repos) {
		got, more, err := c.teamPart(ctx, token, part, mergedSince)
		if err != nil {
			return nil, false, err
		}
		pulls, cut = append(pulls, got...), cut || more
	}
	return pulls, cut, nil
}

// searchParts splits the repositories into searches GitHub accepts: each
// within its length.
func searchParts(repos []string) []string {
	var parts []string
	part, n := "", 0
	for _, r := range repos {
		if !ValidRepo(r) || n >= MaxTeamRepos {
			continue
		}
		n++
		add := "repo:" + r
		// the longest search adds "is:pr is:merged merged:>=2006-01-02 " to it
		if part != "" && len(part)+1+len(add)+40 > maxSearch {
			parts, part = append(parts, part), ""
		}
		if part != "" {
			part += " "
		}
		part += add
	}
	if part != "" {
		parts = append(parts, part)
	}
	return parts
}

func (c Client) teamPart(ctx context.Context, token, repos string, mergedSince time.Time) ([]team.Pull, bool, error) {
	question, err := json.Marshal(map[string]any{"query": teamQuery, "variables": map[string]string{
		"open":   "is:pr is:open archived:false " + repos,
		"merged": "is:pr is:merged merged:>=" + mergedSince.UTC().Format("2006-01-02") + " " + repos,
	}})
	if err != nil {
		return nil, false, ErrUnreachable
	}
	res, err := c.send(ctx, http.MethodPost, "/graphql", token, "application/json", bytes.NewReader(question))
	if err != nil {
		return nil, false, err
	}
	defer res.Body.Close()
	var answer struct {
		Data *struct {
			Open   *struct{ Nodes []gqlTeamPull } `json:"open"`
			Merged *struct{ Nodes []gqlTeamPull } `json:"merged"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&answer); err != nil {
		return nil, false, ErrUnreachable
	}
	if answer.Data == nil || answer.Data.Open == nil {
		return nil, false, ErrRefused
	}
	out := []team.Pull{}
	for _, n := range answer.Data.Open.Nodes {
		if p, ok := teamPull(n, true); ok {
			out = append(out, p)
		}
	}
	cut := len(answer.Data.Open.Nodes) >= teamPage
	if answer.Data.Merged != nil {
		for _, n := range answer.Data.Merged.Nodes {
			if p, ok := teamPull(n, false); ok {
				out = append(out, p)
			}
		}
		cut = cut || len(answer.Data.Merged.Nodes) >= teamPage
	}
	return out, cut, nil
}

func teamPull(n gqlTeamPull, open bool) (team.Pull, bool) {
	if n.Number <= 0 || !ValidRepo(n.Repository.Name) {
		return team.Pull{}, false
	}
	p := team.Pull{
		Ref: n.Repository.Name + "#" + strconv.Itoa(n.Number), Title: host.Clip(n.Title, 300), Link: host.WebLink(n.URL), Author: login(n.Author),
		Draft: n.IsDraft, Open: open, Created: n.CreatedAt, Approved: n.Decision == "APPROVED" && !botsOnly(n), Asked: []team.Ask{},
	}
	if !open {
		p.Merged = n.MergedAt
	}
	asked := map[string]time.Time{}
	for _, e := range n.Timeline.Nodes {
		if who := login(e.Reviewer); who != "" && e.CreatedAt.After(asked[who]) {
			asked[who] = e.CreatedAt
		}
	}
	for _, r := range n.Requests.Nodes {
		if r.Reviewer != nil && r.Reviewer.Type == "User" {
			if who := login(r.Reviewer); who != "" {
				since := asked[who]
				if since.IsZero() { // asked long ago, before the events read
					since = n.CreatedAt
				}
				p.Asked = append(p.Asked, team.Ask{Login: who, Since: since})
			}
		}
	}
	if len(n.Commits.Nodes) > 0 && n.Commits.Nodes[0].Commit.Rollup != nil {
		s := strings.ToUpper(n.Commits.Nodes[0].Commit.Rollup.State)
		p.ChecksFail = s == "FAILURE" || s == "ERROR"
	}
	return p, true
}

// botsOnly says whether only automation accounts approved a pull request:
// GitHub may count them by the branch's rules, but no person approved it.
func botsOnly(n gqlTeamPull) bool {
	bots, people := false, false
	for _, r := range n.Reviews.Nodes {
		if r.State == "APPROVED" {
			bots, people = bots || bot(r.Author), people || !bot(r.Author)
		}
	}
	return bots && !people
}
