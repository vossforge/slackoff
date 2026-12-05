// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// What the owner did lately, by repository: the pull requests written,
// reviewed and asked of the owner, and the commits. It is what proposes the
// repositories to work on; a repository only being there proposes nothing.

// MaxActivity is how many pull requests of each kind one reading sees.
const MaxActivity = 100

// RepoActivity is what the owner did in one repository since a day.
type RepoActivity struct {
	Name    string    // owner/name
	Pulls   int       // pull requests the owner wrote
	Reviews int       // pull requests of others the owner reviewed
	Asked   int       // open pull requests whose review is asked of the owner personally
	Commits int       // commits the owner made
	Last    time.Time // the latest change among those pull requests; zero when only commits are known
	// Keys are the tracker keys named in the branches and titles of the
	// owner's pull requests here, such as SHOP-12, each once.
	Keys []string
}

const activityText = `query($pulls: String!, $reviews: String!, $asked: String!, $from: DateTime!) {
  pulls: search(query: $pulls, type: ISSUE, first: MAX) { nodes { ...seen } }
  reviews: search(query: $reviews, type: ISSUE, first: MAX) { nodes { ...seen } }
  asked: search(query: $asked, type: ISSUE, first: MAX) { nodes { ...seen } }
  viewer { contributionsCollection(from: $from) { commitContributionsByRepository(maxRepositories: 25) {
    repository { nameWithOwner } contributions { totalCount }
  } } }
}
fragment seen on PullRequest { title headRefName updatedAt repository { nameWithOwner } }`

var activityQuery = strings.ReplaceAll(activityText, "MAX", strconv.Itoa(MaxActivity))

// keyPattern is a tracker key as Jira, Linear and YouTrack write them.
var keyPattern = regexp.MustCompile(`\b[A-Z][A-Z0-9_]{1,9}-[0-9]{1,6}\b`)

type seenPull struct {
	Title      string    `json:"title"`
	Head       string    `json:"headRefName"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Repository struct {
		Name string `json:"nameWithOwner"`
	} `json:"repository"`
}

// Activity reads what the owner did since a day, in one question to GitHub,
// by repository name; ranking them is the caller's. No error it returns contains the token.
func (c Client) Activity(ctx context.Context, token, login string, since time.Time) ([]RepoActivity, error) {
	if !validLogin(login) {
		return nil, ErrUnreachable
	}
	day := since.UTC().Format("2006-01-02")
	question, err := json.Marshal(map[string]any{"query": activityQuery, "variables": map[string]string{
		"pulls":   "is:pr sort:updated-desc author:" + login + " updated:>=" + day,
		"reviews": "is:pr sort:updated-desc reviewed-by:" + login + " -author:" + login + " updated:>=" + day,
		"asked":   "is:pr is:open archived:false sort:updated-desc user-review-requested:" + login,
		"from":    since.UTC().Format(time.RFC3339),
	}})
	if err != nil {
		return nil, ErrUnreachable
	}
	res, err := c.send(ctx, http.MethodPost, "/graphql", token, "application/json", bytes.NewReader(question))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	type list = *struct{ Nodes []seenPull }
	var answer struct {
		Data *struct {
			Pulls   list `json:"pulls"`
			Reviews list `json:"reviews"`
			Asked   list `json:"asked"`
			Viewer  *struct {
				Made struct {
					ByRepo []struct {
						Repository struct {
							Name string `json:"nameWithOwner"`
						} `json:"repository"`
						Contributions struct {
							Total int `json:"totalCount"`
						} `json:"contributions"`
					} `json:"commitContributionsByRepository"`
				} `json:"contributionsCollection"`
			} `json:"viewer"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&answer); err != nil {
		return nil, ErrUnreachable
	}
	if answer.Data == nil {
		return nil, ErrRefused
	}
	by := map[string]*RepoActivity{}
	at := func(name string) *RepoActivity {
		if !ValidRepo(name) {
			return nil
		}
		id := strings.ToLower(name)
		if by[id] == nil {
			by[id] = &RepoActivity{Name: name}
		}
		return by[id]
	}
	count := func(l list, add func(*RepoActivity, seenPull)) {
		if l == nil {
			return
		}
		for _, n := range l.Nodes {
			if r := at(n.Repository.Name); r != nil {
				add(r, n)
				if n.UpdatedAt.After(r.Last) {
					r.Last = n.UpdatedAt.UTC()
				}
			}
		}
	}
	count(answer.Data.Pulls, func(r *RepoActivity, n seenPull) {
		r.Pulls++
		for _, k := range keyPattern.FindAllString(strings.ToUpper(n.Head)+" "+n.Title, -1) {
			if !contains(r.Keys, k) {
				r.Keys = append(r.Keys, k)
			}
		}
	})
	count(answer.Data.Reviews, func(r *RepoActivity, _ seenPull) { r.Reviews++ })
	count(answer.Data.Asked, func(r *RepoActivity, _ seenPull) { r.Asked++ })
	if v := answer.Data.Viewer; v != nil {
		for _, c := range v.Made.ByRepo {
			if r := at(c.Repository.Name); r != nil {
				r.Commits += c.Contributions.Total
			}
		}
	}
	out := make([]RepoActivity, 0, len(by))
	for _, r := range by {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
