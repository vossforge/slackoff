// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Limits of the list of repositories: GitHub gives at most 100 a page, and
// the app reads at most MaxRepoPages of them.
const (
	repoPage     = 100
	MaxRepoPages = 20
)

// Repo is one repository a token can see.
type Repo struct {
	Name     string    // owner/name, as GitHub writes it
	Private  bool      // only some people can see it
	Archived bool      // it is read-only on GitHub
	Fork     bool      // it is a fork of another repository
	Pushed   time.Time // the last push, zero when none
}

// RepoList is every repository a token can see, and what may hide others.
type RepoList struct {
	Repos []Repo
	// HiddenOrgs is how many organisations hide their repositories from
	// the token until it is authorised for their single sign-on.
	HiddenOrgs int
	// FineGrained says the token is a fine-grained one: an organisation may
	// still have to approve it before its repositories are seen.
	FineGrained bool
	// More says there were more repositories than the app reads.
	More bool
}

// Repos lists every repository the token can see: the owner's own, the ones
// they work on with others, and their organisations' ones, private ones
// too, page by page. A next page is asked only from this client's own
// address, so the token never goes anywhere else.
func (c Client) Repos(ctx context.Context, token string) (RepoList, error) {
	out := RepoList{FineGrained: fineGrained(token)}
	path := "/user/repos?per_page=" + strconv.Itoa(repoPage) + "&sort=full_name&affiliation=owner,collaborator,organization_member"
	seen := map[string]bool{}
	for page := 0; path != ""; page++ {
		if page == MaxRepoPages {
			out.More = true
			break
		}
		res, err := c.send(ctx, http.MethodGet, path, token, "application/vnd.github+json", nil)
		if err != nil {
			return RepoList{}, err
		}
		var body []struct {
			FullName string     `json:"full_name"`
			Private  bool       `json:"private"`
			Archived bool       `json:"archived"`
			Fork     bool       `json:"fork"`
			Pushed   *time.Time `json:"pushed_at"`
		}
		err = json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&body)
		if n := hiddenOrgs(res.Header.Get("X-GitHub-SSO")); n > out.HiddenOrgs {
			out.HiddenOrgs = n
		}
		path = c.nextPage(res.Header.Get("Link"))
		res.Body.Close()
		if err != nil {
			return RepoList{}, ErrUnreachable
		}
		for _, r := range body {
			key := strings.ToLower(r.FullName)
			if !ValidRepo(r.FullName) || seen[key] {
				continue
			}
			seen[key] = true
			repo := Repo{Name: r.FullName, Private: r.Private, Archived: r.Archived, Fork: r.Fork}
			if r.Pushed != nil {
				repo.Pushed = r.Pushed.UTC()
			}
			out.Repos = append(out.Repos, repo)
		}
	}
	return out, nil
}

var nextLink = regexp.MustCompile(`<([^>]+)>\s*;\s*rel="next"`)

// nextPage gives the path of the next page from GitHub's Link header, or
// nothing when there is none or it points to another address than this
// client's own.
func (c Client) nextPage(link string) string {
	m := nextLink.FindStringSubmatch(link)
	if m == nil {
		return ""
	}
	base := c.Base
	if base == "" {
		base = API
	}
	rest, ok := strings.CutPrefix(m[1], strings.TrimRight(base, "/"))
	if !ok || !strings.HasPrefix(rest, "/user/repos?") {
		return ""
	}
	return rest
}

// hiddenOrgs reads how many organisations GitHub left out of an answer
// because the token is not authorised for their single sign-on:
// "partial-results; organizations=21955855,20582480".
func hiddenOrgs(header string) int {
	if !strings.HasPrefix(header, "partial-results") {
		return 0
	}
	_, ids, ok := strings.Cut(header, "organizations=")
	if !ok {
		return 0
	}
	n := 0
	for _, id := range strings.Split(ids, ",") {
		if strings.TrimSpace(id) != "" {
			n++
		}
	}
	return n
}
