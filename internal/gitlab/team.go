// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/team"
)

// The team lead's view reads every merge request of the projects worked on,
// whoever wrote it: the open ones and the ones merged since a date. One
// small GraphQL question per project asks only for what the view shows. It
// only reads.

const (
	// MaxTeamProjects is how many projects the team view reads.
	MaxTeamProjects = 40
	// teamReads is how many projects are read at once.
	teamReads = 4
)

const teamQuery = `query($path: ID!, $since: Time) {
  project(fullPath: $path) {
    open: mergeRequests(state: opened, first: 100, sort: UPDATED_DESC) {
      pageInfo { hasNextPage }
      nodes { iid title webUrl draft createdAt approved
        approvedBy { nodes { username bot } }
        author { username }
        reviewers { nodes { username mergeRequestInteraction { reviewState } } }
        headPipeline { status } }
    }
    merged: mergeRequests(state: merged, mergedAfter: $since, first: 100, sort: MERGED_AT_DESC) {
      pageInfo { hasNextPage }
      nodes { iid mergedAt author { username } }
    }
  }
}`

type gqlUser struct {
	Username string `json:"username"`
}

type gqlTeamMR struct {
	IID      string    `json:"iid"`
	Title    string    `json:"title"`
	WebURL   string    `json:"webUrl"`
	Draft    bool      `json:"draft"`
	Created  time.Time `json:"createdAt"`
	Merged   time.Time `json:"mergedAt"`
	Approved bool      `json:"approved"`
	By       struct {
		Nodes []user `json:"nodes"`
	} `json:"approvedBy"`
	Author   *gqlUser `json:"author"`
	Reviewer struct {
		Nodes []struct {
			Username    string `json:"username"`
			Interaction *struct {
				State string `json:"reviewState"`
			} `json:"mergeRequestInteraction"`
		} `json:"nodes"`
	} `json:"reviewers"`
	Pipeline *struct {
		Status string `json:"status"`
	} `json:"headPipeline"`
}

type gqlTeamList struct {
	Page struct {
		More bool `json:"hasNextPage"`
	} `json:"pageInfo"`
	Nodes []gqlTeamMR `json:"nodes"`
}

// TeamPulls reads the open merge requests of the projects, and those merged
// since mergedSince. It says when GitLab had more than was read. A project
// the token may not see is left out; when it may see none, the refusal is
// returned.
func (c Client) TeamPulls(ctx context.Context, token string, projects []string, mergedSince time.Time) ([]team.Pull, bool, error) {
	var valid []string
	for _, p := range projects {
		if ValidProject(p) && len(valid) < MaxTeamProjects {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		return nil, false, nil
	}
	type result struct {
		pulls []team.Pull
		cut   bool
		err   error
	}
	results := make([]result, len(valid))
	slots := make(chan struct{}, teamReads)
	var wg sync.WaitGroup
	for i, p := range valid {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			pulls, cut, err := c.teamProject(ctx, token, p, mergedSince)
			results[i] = result{pulls, cut, err}
		}()
	}
	wg.Wait()

	var all []team.Pull
	cut, refused := false, 0
	var first error
	for _, r := range results {
		switch {
		case errors.Is(r.err, host.ErrRefused):
			refused++
		case r.err != nil:
			if first == nil {
				first = r.err
			}
		default:
			all = append(all, r.pulls...)
			cut = cut || r.cut
		}
	}
	switch {
	case first != nil:
		return nil, false, first
	case refused == len(valid):
		return nil, false, host.ErrRefused
	}
	return all, cut, nil
}

// teamProject reads one project.
func (c Client) teamProject(ctx context.Context, token, project string, mergedSince time.Time) ([]team.Pull, bool, error) {
	res, err := c.send(ctx, http.MethodPost, "/api/graphql", token, map[string]any{"query": teamQuery,
		"variables": map[string]any{"path": project, "since": mergedSince.UTC().Format(time.RFC3339)}})
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		return nil, false, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, false, host.ErrRejected
	case http.StatusForbidden, http.StatusNotFound:
		return nil, false, host.ErrRefused
	default:
		return nil, false, host.ErrUnreachable
	}
	var answer struct {
		Data struct {
			Project *struct {
				Open   gqlTeamList `json:"open"`
				Merged gqlTeamList `json:"merged"`
			} `json:"project"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&answer); err != nil {
		return nil, false, host.ErrUnreachable
	}
	p := answer.Data.Project
	switch {
	case p == nil && len(answer.Errors) > 0:
		return nil, false, host.ErrUnreachable
	case p == nil: // GitLab answers with nothing for a project the token may not see
		return nil, false, host.ErrRefused
	}
	var out []team.Pull
	for _, m := range p.Open.Nodes {
		pull, ok := teamPull(project, m)
		if !ok {
			continue
		}
		pull.Open = true
		pull.Approved = m.Approved && !botsOnly(m.By.Nodes)
		pull.ChecksFail = m.Pipeline != nil && m.Pipeline.Status == "FAILED"
		for _, r := range m.Reviewer.Nodes {
			if !ValidLogin(r.Username) || r.Interaction == nil {
				continue
			}
			if s := r.Interaction.State; s == "UNREVIEWED" || s == "REVIEW_STARTED" {
				// GitLab does not say here when the review was asked: the
				// merge request's own age stands for it
				pull.Asked = append(pull.Asked, team.Ask{Login: r.Username, Since: m.Created})
			}
		}
		out = append(out, pull)
	}
	for _, m := range p.Merged.Nodes {
		if m.Merged.IsZero() {
			continue
		}
		if pull, ok := teamPull(project, m); ok {
			pull.Merged = m.Merged
			out = append(out, pull)
		}
	}
	return out, p.Open.Page.More || p.Merged.Page.More, nil
}

// teamPull is what every merge request read for the view has.
func teamPull(project string, m gqlTeamMR) (team.Pull, bool) {
	n, err := strconv.Atoi(m.IID)
	if err != nil || n <= 0 || m.Author == nil || !ValidLogin(m.Author.Username) {
		return team.Pull{}, false
	}
	user := user{Username: m.Author.Username}
	if user.automation() {
		return team.Pull{}, false
	}
	return team.Pull{Ref: project + "!" + m.IID, Title: host.Clip(m.Title, 200), Link: host.WebLink(m.WebURL),
		Author: m.Author.Username, Draft: m.Draft, Created: m.Created}, true
}

// botsOnly says whether only automation accounts approved a merge request:
// the rules may count them, but no person approved it.
func botsOnly(by []user) bool {
	if len(by) == 0 {
		return false
	}
	for _, u := range by {
		if !u.automation() {
			return false
		}
	}
	return true
}
