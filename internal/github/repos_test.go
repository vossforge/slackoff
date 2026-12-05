// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Every page of repositories is read, by the Link GitHub sends, and an
// organisation that hides its repositories behind single sign-on is counted.
func TestReposReadsEveryPage(t *testing.T) {
	var ts *httptest.Server
	pages := 0
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// the hidden organisations are asked their names: one answers, one
		// names itself only in the address of its sign-on page
		switch r.URL.Path {
		case "/organizations/101":
			w.Write([]byte(`{"login":"example-org"}`))
			return
		case "/organizations/202":
			w.Header().Set("X-GitHub-SSO", "required; url=https://github.com/orgs/example-two/sso?authorization_request=x")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path != "/user/repos" || r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("unexpected request %s", r.URL)
		}
		if r.URL.Query().Get("page") == "" && (r.URL.Query().Get("per_page") != "100" || !strings.Contains(r.URL.Query().Get("affiliation"), "organization_member")) {
			t.Errorf("the question asks %s", r.URL.RawQuery)
		}
		pages++
		switch r.URL.Query().Get("page") {
		case "":
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?per_page=100&page=2>; rel="next", <%s/user/repos?per_page=100&page=3>; rel="last"`, ts.URL, ts.URL))
			w.Write([]byte(`[{"full_name":"example-org/alpha","private":true,"pushed_at":"2026-05-01T10:00:00Z"},{"full_name":"not a repo"}]`))
		case "2":
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?per_page=100&page=3>; rel="next"`, ts.URL))
			w.Header().Set("X-GitHub-SSO", "partial-results; organizations=101,202")
			w.Write([]byte(`[{"full_name":"example-user/beta","fork":true},{"full_name":"example-org/alpha"}]`))
		case "3":
			w.Write([]byte(`[{"full_name":"example-org/gamma","archived":true}]`))
		}
	}))
	t.Cleanup(ts.Close)
	list, err := Client{Base: ts.URL}.Repos(context.Background(), testToken)
	if err != nil {
		t.Fatal(err)
	}
	if pages != 3 {
		t.Errorf("%d pages were read", pages)
	}
	var names []string
	for _, r := range list.Repos {
		names = append(names, r.Name)
	}
	if strings.Join(names, " ") != "example-org/alpha example-user/beta example-org/gamma" {
		t.Errorf("repositories = %v", names)
	}
	if !list.Repos[0].Private || list.Repos[0].Pushed.IsZero() || !list.Repos[1].Fork || !list.Repos[2].Archived {
		t.Errorf("details = %+v", list.Repos)
	}
	if list.HiddenOrgs != 2 || strings.Join(list.HiddenOrgNames, " ") != "example-org example-two" || list.More || list.FineGrained {
		t.Errorf("list = %+v", list)
	}
}

// A next page that points to another address is not asked: the token
// goes only where the client was made for.
func TestReposFollowsNoLinkElsewhere(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the token was sent to another address")
	}))
	t.Cleanup(elsewhere.Close)
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<`+elsewhere.URL+`/user/repos?page=2>; rel="next"`)
		w.Write([]byte(`[{"full_name":"example-org/alpha"}]`))
	})
	list, err := c.Repos(context.Background(), testToken)
	if err != nil || len(list.Repos) != 1 {
		t.Errorf("list = %+v, %v", list, err)
	}
	if got := c.nextPage(`<` + c.Base + `/repos/x/y>; rel="next"`); got != "" {
		t.Errorf("a link to another question was followed: %q", got)
	}
}

// The list stops after MaxRepoPages and says there were more.
func TestReposStopsAtTheLimit(t *testing.T) {
	var ts *httptest.Server
	n := 0
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// a list that stops early asks whose repositories a search looks in
		switch r.URL.Path {
		case "/user":
			w.Write([]byte(`{"login":"example-user"}`))
			return
		case "/user/orgs":
			w.Write([]byte(`[{"login":"example-org"},{"login":"not a login"},{"login":"example-user"}]`))
			return
		}
		// the most recently pushed come first, so the cap keeps the ones worked on now
		if n == 0 && (r.URL.Query().Get("sort") != "pushed" || r.URL.Query().Get("direction") != "desc") {
			t.Errorf("the list is not asked most recent first: %s", r.URL.RawQuery)
		}
		n++
		w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?page=%d>; rel="next"`, ts.URL, n+1))
		fmt.Fprintf(w, `[{"full_name":"example-org/repo-%d"}]`, n)
	}))
	t.Cleanup(ts.Close)
	list, err := Client{Base: ts.URL}.Repos(context.Background(), "github_pat_"+testToken)
	if err != nil || n != MaxRepoPages || len(list.Repos) != MaxRepoPages || !list.More || !list.FineGrained {
		t.Errorf("%d pages, list = %+v, %v", n, list, err)
	}
	if strings.Join(list.Owners, " ") != "example-user example-org" {
		t.Errorf("owners = %v", list.Owners)
	}
}

// A search asks GitHub for names among the owner's and their organisations'
// repositories, with plain words only, at this client's own address.
func TestSearchReposAsksByName(t *testing.T) {
	var asked string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/repositories" || r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("unexpected request %s", r.URL)
		}
		asked = r.URL.Query().Get("q")
		w.Write([]byte(`{"total_count":2,"items":[{"full_name":"example-org/ios-app","private":true},{"full_name":"example-org/ios-app"},{"full_name":"bad name"}]}`))
	}))
	t.Cleanup(ts.Close)
	got, err := Client{Base: ts.URL}.SearchRepos(context.Background(), testToken, `ios user:someone-else" OR`, []string{"example-user", "example-org", "bad login!"})
	if err != nil || len(got) != 1 || got[0].Name != "example-org/ios-app" || !got[0].Private {
		t.Errorf("found %+v, %v", got, err)
	}
	if asked != "ios user someone-else or in:name user:example-user user:example-org" {
		t.Errorf("asked %q", asked)
	}
	if got, err := (Client{Base: ts.URL}).SearchRepos(context.Background(), testToken, ":: !!", []string{"example-user"}); got != nil || err != nil {
		t.Errorf("an empty search was asked: %v, %v", got, err)
	}
}

// A token GitHub does not accept, and one SSO blocks, say so; neither
// error holds the token.
func TestReposRefusals(t *testing.T) {
	for _, tc := range []struct {
		status int
		sso    string
		want   error
	}{{http.StatusUnauthorized, "", ErrRejected}, {http.StatusForbidden, "", ErrRefused}, {http.StatusInternalServerError, "", ErrUnreachable}} {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status) })
		_, err := c.Repos(context.Background(), testToken)
		if !errors.Is(err, tc.want) || strings.Contains(fmt.Sprint(err), testToken) {
			t.Errorf("%d: %v", tc.status, err)
		}
	}
}
