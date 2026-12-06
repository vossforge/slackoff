// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package youtrack

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vossforge/slackoff/internal/host"
)

const token = "perm:example-user.c2xhY2tvZmY=.made-up-token"

// fake is a YouTrack that knows one token, three pages of issues and two
// projects, and remembers what it was asked.
type fake struct {
	queries []string
	auth    []string
}

func (f *fake) server(t *testing.T) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":"Unauthorized"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json;charset=UTF-8")
		switch r.URL.Path {
		case "/api/users/me":
			fmt.Fprint(w, `{"login":"example-user","$type":"Me"}`)
		case "/api/admin/projects":
			fmt.Fprint(w, `[{"shortName":"APP","name":"The app"},{"shortName":"OLD","name":"Old","archived":true},{"shortName":"WEB","name":"Web site"}]`)
		case "/api/issues":
			f.queries = append(f.queries, r.URL.Query().Get("query"))
			skip, _ := strconv.Atoi(r.URL.Query().Get("$skip"))
			top, _ := strconv.Atoi(r.URL.Query().Get("$top"))
			n := 250 - skip // 250 issues in all: two full pages and half of one
			if n > top {
				n = top
			}
			var items []string
			for i := 0; i < n; i++ {
				items = append(items, fmt.Sprintf(`{"idReadable":"APP-%d","summary":"Issue %d","updated":1764892800000,"project":{"shortName":"APP"},`+
					`"customFields":[{"name":"Priority","value":{"name":"Normal"}},{"name":"State","value":{"name":"In Progress"}},{"name":"Estimation","value":null}]}`, skip+i+1, skip+i+1))
			}
			fmt.Fprint(w, "["+strings.Join(items, ",")+"]")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestTheTokenGoesInTheHeaderAndTheSearchNamesThePickedProjects(t *testing.T) {
	f := &fake{}
	c := Client{Base: f.server(t).URL}
	got, more, err := c.Issues(context.Background(), token, "", []string{"APP", "WEB"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 250 || more {
		t.Fatalf("read %d issues (more: %v); want all 250 over three pages", len(got), more)
	}
	if len(f.queries) != 3 {
		t.Errorf("asked %d pages; want 3: without the owner's login only the assigned ones are searched", len(f.queries))
	}
	for _, a := range f.auth {
		if a != "Bearer "+token {
			t.Errorf("Authorization = %q", a)
		}
	}
	q := f.queries[0]
	for _, want := range []string{"project: APP, WEB", "for: me", "#Unresolved"} {
		if !strings.Contains(q, want) {
			t.Errorf("the search %q lacks %q", q, want)
		}
	}
	i := got[0]
	if i.ID != "APP-1" || i.Summary != "Issue 1" || i.State != "In Progress" || i.Project != "APP" || i.Updated.Year() != 2025 {
		t.Errorf("the first issue is %+v", i)
	}
}

func TestNoProjectPickedAsksNothing(t *testing.T) {
	f := &fake{}
	c := Client{Base: f.server(t).URL}
	got, _, err := c.Issues(context.Background(), token, "example-user", []string{"", "not a name!"})
	if err != nil || len(got) != 0 || len(f.queries) != 0 {
		t.Errorf("got %d issues, %v, after %d questions; want nothing asked", len(got), err, len(f.queries))
	}
}

func TestReadingStopsAtThePageLimit(t *testing.T) {
	var pages atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := pages.Add(1)
		w.Header().Set("Content-Type", "application/json")
		var items []string
		for i := 0; i < perPage; i++ {
			items = append(items, fmt.Sprintf(`{"idReadable":"APP-%d","summary":"Again"}`, int(page)*perPage+i))
		}
		fmt.Fprint(w, "["+strings.Join(items, ",")+"]")
	}))
	defer s.Close()
	got, more, err := Client{Base: s.URL}.Issues(context.Background(), token, "", []string{"APP"})
	if err != nil || !more || len(got) != MaxPages*perPage || pages.Load() != MaxPages {
		t.Errorf("read %d issues in %d pages, more %v, %v; want %d pages and more", len(got), pages.Load(), more, err, MaxPages)
	}
}

func TestProjectsLeaveTheArchivedOut(t *testing.T) {
	f := &fake{}
	got, _, err := Client{Base: f.server(t).URL}.Projects(context.Background(), token)
	if err != nil || len(got) != 2 || got[0].ShortName != "APP" || got[1].Name != "Web site" {
		t.Errorf("projects = %+v, %v", got, err)
	}
}

func TestARefusedTokenIsSaidAndNeverShown(t *testing.T) {
	f := &fake{}
	c := Client{Base: f.server(t).URL}
	_, err := c.Me(context.Background(), "perm:wrong-made-up-token")
	if !errors.Is(err, host.ErrRejected) {
		t.Fatalf("err = %v; want the token refused", err)
	}
	_, _, err = c.Issues(context.Background(), "perm:wrong-made-up-token", "example-user", []string{"APP"})
	if !errors.Is(err, host.ErrRejected) || strings.Contains(err.Error(), "made-up") {
		t.Errorf("err = %v", err)
	}
	if login, err := c.Me(context.Background(), token); err != nil || login != "example-user" {
		t.Errorf("Me = %q, %v", login, err)
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"login":"someone"}`)
	}))
	defer other.Close()
	moved := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	defer moved.Close()
	// also with a client of one's own, which would follow redirects
	for _, c := range []Client{{Base: moved.URL}, {Base: moved.URL, HTTP: &http.Client{}}} {
		if _, err := c.Me(context.Background(), token); !errors.Is(err, ErrAddress) {
			t.Errorf("err = %v; want a wrong address", err)
		}
	}
	if elsewhere.Load() != 0 {
		t.Errorf("the token went to another host %d times", elsewhere.Load())
	}
}

func TestAPageForPeopleIsAWrongAddress(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html>Sign in</html>")
	}))
	defer s.Close()
	if _, err := (Client{Base: s.URL}).Me(context.Background(), token); !errors.Is(err, ErrAddress) {
		t.Errorf("err = %v", err)
	}
}

func TestTheAddressOfAYouTrack(t *testing.T) {
	for typed, want := range map[string]string{
		"example.youtrack.cloud":                "https://example.youtrack.cloud",
		"https://Example.YouTrack.cloud/":       "https://example.youtrack.cloud",
		"https://example.youtrack.cloud/api":    "https://example.youtrack.cloud",
		"https://tracker.example.com/youtrack/": "https://tracker.example.com/youtrack",
		"http://localhost:8080":                 "http://localhost:8080",
		"http://127.0.0.1:8080":                 "http://127.0.0.1:8080",
	} {
		if got, err := CleanAddress(typed); err != nil || got != want {
			t.Errorf("CleanAddress(%q) = %q, %v; want %q", typed, got, err, want)
		}
	}
	for _, typed := range []string{"", "http://example.youtrack.cloud", "ftp://example.youtrack.cloud", "https://name:pw@" + "example.youtrack.cloud", "https://example.youtrack.cloud/?a=b"} {
		if got, err := CleanAddress(typed); err == nil {
			t.Errorf("CleanAddress(%q) = %q; want a refusal", typed, got)
		}
	}
	if h := Host("https://tracker.example.com/youtrack"); h != "tracker.example.com/youtrack" {
		t.Errorf("Host = %q", h)
	}
}
