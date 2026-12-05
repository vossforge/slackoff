// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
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
	// HiddenOrgNames are the logins of those organisations GitHub named
	// when asked; some or all may be missing.
	HiddenOrgNames []string
	// FineGrained says the token is a fine-grained one: an organisation may
	// still have to approve it before its repositories are seen.
	FineGrained bool
	// More says there were more repositories than the app reads; the rest
	// are found by name with SearchRepos.
	More bool
	// Owners are the token's own login and its organisations, read only
	// when there are More: whose repositories a search looks in.
	Owners []string
}

// repoAnswer is one repository as GitHub writes it.
type repoAnswer struct {
	FullName string     `json:"full_name"`
	Private  bool       `json:"private"`
	Archived bool       `json:"archived"`
	Fork     bool       `json:"fork"`
	Pushed   *time.Time `json:"pushed_at"`
}

// keepRepos adds the valid repositories not seen yet.
func keepRepos(out []Repo, body []repoAnswer, seen map[string]bool) []Repo {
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
		out = append(out, repo)
	}
	return out
}

// owners asks GitHub the token's login and its organisations; what GitHub
// does not answer is left out.
func (c Client) owners(ctx context.Context, token string) []string {
	var out []string
	if a, err := c.Whoami(ctx, token); err == nil {
		out = append(out, a.Login)
	}
	res, err := c.send(ctx, http.MethodGet, "/user/orgs?per_page=100", token, "application/vnd.github+json", nil)
	if err != nil {
		return out
	}
	defer res.Body.Close()
	var orgs []struct {
		Login string `json:"login"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&orgs) != nil {
		return out
	}
	for _, o := range orgs {
		if validLogin(o.Login) && !slices.Contains(out, o.Login) {
			out = append(out, o.Login)
		}
	}
	return out
}

// searchWord is what a search may hold: plain words, nothing GitHub would
// read as a qualifier.
var searchWord = regexp.MustCompile(`[A-Za-z0-9._-]+`)

// MaxSearch is the longest search that is asked; GitHub takes 256
// characters with its qualifiers.
const MaxSearch = 60

// SearchTerm is the search as it is asked: its plain words in lower case
// (GitHub reads AND, OR and NOT as operators), joined by spaces, or
// nothing when there is none.
func SearchTerm(s string) string {
	term := strings.ToLower(strings.Join(searchWord.FindAllString(s, 8), " "))
	if len(term) > MaxSearch {
		term = strings.TrimSpace(term[:MaxSearch])
	}
	return term
}

// SearchRepos asks GitHub for the repositories of these owners whose name
// holds the term: the ones a list that stopped early left out. One page of
// at most 100 is read, from this client's own address only.
func (c Client) SearchRepos(ctx context.Context, token, term string, owners []string) ([]Repo, error) {
	term = SearchTerm(term)
	if term == "" || len(owners) == 0 {
		return nil, nil
	}
	q := term + " in:name"
	for _, o := range owners {
		if !validLogin(o) {
			continue
		}
		if len(q)+len(" user:")+len(o) > 256 {
			break
		}
		q += " user:" + o
	}
	res, err := c.send(ctx, http.MethodGet, "/search/repositories?per_page=100&q="+url.QueryEscape(q), token, "application/vnd.github+json", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var body struct {
		Items []repoAnswer `json:"items"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&body) != nil {
		return nil, ErrUnreachable
	}
	return keepRepos(nil, body.Items, map[string]bool{}), nil
}

// Repos lists every repository the token can see: the owner's own, the ones
// they work on with others, and their organisations' ones, private ones
// too, page by page, the most recently pushed first, so that a list that
// stops early keeps the ones worked on now. A next page is asked only from this client's own
// address, so the token never goes anywhere else.
func (c Client) Repos(ctx context.Context, token string) (RepoList, error) {
	out := RepoList{FineGrained: fineGrained(token)}
	path := "/user/repos?per_page=" + strconv.Itoa(repoPage) + "&sort=pushed&direction=desc&affiliation=owner,collaborator,organization_member"
	seen := map[string]bool{}
	var hidden []string
	for page := 0; path != ""; page++ {
		if page == MaxRepoPages {
			out.More = true
			break
		}
		res, err := c.send(ctx, http.MethodGet, path, token, "application/vnd.github+json", nil)
		if err != nil {
			return RepoList{}, err
		}
		var body []repoAnswer
		err = json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&body)
		hidden = addNew(hidden, hiddenOrgs(res.Header.Get("X-GitHub-SSO")))
		path = c.nextPage(res.Header.Get("Link"))
		res.Body.Close()
		if err != nil {
			return RepoList{}, ErrUnreachable
		}
		out.Repos = keepRepos(out.Repos, body, seen)
	}
	if out.More {
		out.Owners = c.owners(ctx, token)
	}
	out.HiddenOrgs = len(hidden)
	for i, id := range hidden {
		if i == maxOrgNames {
			break
		}
		if name := c.orgName(ctx, id, token); name != "" {
			out.HiddenOrgNames = append(out.HiddenOrgNames, name)
		}
	}
	return out, nil
}

// maxOrgNames is how many hidden organisations are asked their name.
const maxOrgNames = 5

// orgName asks GitHub the login of the organisation with this number, or
// says nothing when GitHub does not say. An organisation that hides itself
// from the token still names itself in the address of its sign-on page.
func (c Client) orgName(ctx context.Context, id, token string) string {
	res, err := c.do(ctx, http.MethodGet, "/organizations/"+id, token, "application/vnd.github+json", nil)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if ssoBlocked(res) {
		return ssoOrg(res.Header.Get("X-GitHub-SSO"))
	}
	if res.StatusCode != http.StatusOK {
		return ""
	}
	var body struct {
		Login string `json:"login"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&body) != nil || !validLogin(body.Login) {
		return ""
	}
	return body.Login
}

// addNew adds the ones not in the list yet.
func addNew(list, more []string) []string {
	for _, m := range more {
		if !slices.Contains(list, m) {
			list = append(list, m)
		}
	}
	return list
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

// hiddenOrgs reads the numbers of the organisations GitHub left out of an
// answer because the token is not authorised for their single sign-on:
// "partial-results; organizations=21955855,20582480".
func hiddenOrgs(header string) []string {
	if !strings.HasPrefix(header, "partial-results") {
		return nil
	}
	_, ids, ok := strings.Cut(header, "organizations=")
	if !ok {
		return nil
	}
	var out []string
	for _, id := range strings.Split(ids, ",") {
		id = strings.TrimSpace(id)
		if _, err := strconv.ParseUint(id, 10, 64); err == nil {
			out = append(out, id)
		}
	}
	return out
}
