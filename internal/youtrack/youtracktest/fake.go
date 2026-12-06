// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package youtracktest is a made-up YouTrack for tests: projects, their
// issues and the issues' subtasks, kept as a plain structure, answered as
// YouTrack answers its REST API. Every name in it is invented.
package youtracktest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Project is one YouTrack project.
type Project struct {
	Short, Name string
}

// Issue is one issue. Parent is the key of the issue it is a subtask of.
// Assignee is a login, empty when nobody; Reporter wrote it.
type Issue struct {
	ID, Summary, State string
	Resolved           bool
	Reporter, Assignee string
	Parent             string
	Updated            int64 // milliseconds since 1970; later ones come first
}

// Server is the fake. Me is the login the token belongs to; Token the one
// it takes.
type Server struct {
	Me, Token string
	Projects  []Project
	Issues    []Issue
	// NoAssignee makes it a YouTrack with no field called Assignee: "for:
	// me" is a search it does not take.
	NoAssignee bool

	URL   string
	mu    sync.Mutex
	asked []string
}

// Start serves the fake until the test ends.
func (s *Server) Start(t *testing.T) *Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

// Asked is every search the fake was asked, in order.
func (s *Server) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "Bearer "+s.Token {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"Unauthorized"}`))
		return
	}
	var out any
	switch r.URL.Path {
	case "/api/users/me":
		out = map[string]string{"login": s.Me}
	case "/api/admin/projects":
		list := []map[string]any{}
		for _, p := range s.Projects {
			list = append(list, map[string]any{"shortName": p.Short, "name": p.Name, "archived": false})
		}
		out = list
	case "/api/issues":
		q := r.URL.Query().Get("query")
		s.mu.Lock()
		s.asked = append(s.asked, q)
		s.mu.Unlock()
		if s.NoAssignee && strings.Contains(q, "for: me") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"bad_request","error_description":"Unknown field: Assignee"}`))
			return
		}
		if r.URL.Query().Get("$skip") != "" && r.URL.Query().Get("$skip") != "0" {
			out = []any{} // one page holds all
			break
		}
		list := []map[string]any{}
		for _, i := range s.found(q) {
			list = append(list, s.full(i))
		}
		out = list
	default:
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}

// inProjects is the start of a search kept to some projects: "project: A, B ".
var inProjects = regexp.MustCompile(`^project: ((?:[A-Za-z0-9_]+, )*[A-Za-z0-9_]+) `)

// found is what a search finds, the most recently changed first.
func (s *Server) found(q string) []Issue {
	var in []string
	if m := inProjects.FindStringSubmatch(q); m != nil {
		in = strings.Split(m[1], ", ")
	}
	var out []Issue
	for _, i := range s.Issues {
		project, _, _ := strings.Cut(i.ID, "-")
		switch {
		case len(in) > 0 && !slices.Contains(in, project),
			strings.Contains(q, "#Unresolved") && i.Resolved,
			strings.Contains(q, "for: me") && i.Assignee != s.Me,
			strings.Contains(q, "commenter: me"):
			continue
		}
		out = append(out, i)
	}
	slices.SortStableFunc(out, func(a, b Issue) int { return int(b.Updated - a.Updated) })
	return out
}

func (s *Server) byID(id string) (Issue, bool) {
	for _, i := range s.Issues {
		if i.ID == id {
			return i, true
		}
	}
	return Issue{}, false
}

// brief is an issue as a parent or a subtask names it.
func (s *Server) brief(i Issue) map[string]any {
	project, _, _ := strings.Cut(i.ID, "-")
	m := map[string]any{"idReadable": i.ID, "summary": i.Summary, "updated": i.Updated, "project": map[string]any{"shortName": project}}
	if i.Resolved {
		m["resolved"] = i.Updated
	}
	if i.Reporter != "" {
		m["reporter"] = map[string]any{"login": i.Reporter}
	}
	var assignee any
	if i.Assignee != "" {
		assignee = map[string]any{"$type": "User", "login": i.Assignee, "fullName": i.Assignee}
	}
	m["customFields"] = []map[string]any{
		{"name": "State", "$type": "StateIssueCustomField", "value": map[string]any{"$type": "StateBundleElement", "name": i.State, "isResolved": i.Resolved}},
		{"name": "Assignee", "$type": "SingleUserIssueCustomField", "value": assignee},
	}
	return m
}

// full is an issue as a search gives it, with its parent and subtasks.
func (s *Server) full(i Issue) map[string]any {
	m := s.brief(i)
	parents, subtasks := []map[string]any{}, []map[string]any{}
	if p, ok := s.byID(i.Parent); ok {
		parents = append(parents, s.brief(p))
	}
	for _, c := range s.Issues {
		if c.Parent == i.ID {
			subtasks = append(subtasks, s.brief(c))
		}
	}
	m["parent"] = map[string]any{"issues": parents}
	m["subtasks"] = map[string]any{"issues": subtasks}
	m["links"] = []any{}
	return m
}

// Home is an owner's YouTrack kept the way many keep one alone: a project
// is an issue with subtasks, the owner writes the issues and assigns most
// to nobody. Every name is invented.
//
//	HOME  "Home"
//	  HOME-1  Move to the new flat           In Progress  the owner wrote it, nobody's
//	    HOME-2  Pack the books                Open         nobody's
//	    HOME-3  Book the movers               In Progress  assigned to the owner
//	      HOME-7  Check the movers' insurance  To Verify   nobody's
//	    HOME-4  Measure the rooms             Fixed        resolved
//	    HOME-5  Choose the sofa               In Review    nobody's
//	    HOME-6  Ask about the parking spot    Submitted    nobody's
//	  HOME-8  Renew the passport              Open         the owner wrote it, nobody's
//	  HOME-9  Fix the bike                    Open         the owner wrote it, a friend's
//	  HOME-10 Plan the garden                 Open         a friend wrote it, nobody's
//	  HOME-12 Clear the attic                 Open         a friend's
//	    HOME-11 Sell the old desk             Open         assigned to the owner
//	WORK  "Side work"
//	  WORK-1  Write the talk                  In Progress  assigned to the owner
//	OLD   "Old things": nothing of the owner's
func Home(me string) *Server {
	friend := "a-friend"
	return &Server{Me: me, Token: "fake-token",
		Projects: []Project{{"HOME", "Home"}, {"WORK", "Side work"}, {"OLD", "Old things"}},
		Issues: []Issue{
			{ID: "HOME-1", Summary: "Move to the new flat", State: "In Progress", Reporter: me, Updated: 1764979200000},
			{ID: "HOME-2", Summary: "Pack the books", State: "Open", Reporter: me, Parent: "HOME-1", Updated: 1764892800000},
			{ID: "HOME-3", Summary: "Book the movers", State: "In Progress", Reporter: me, Assignee: me, Parent: "HOME-1", Updated: 1764892700000},
			{ID: "HOME-7", Summary: "Check the movers' insurance", State: "To Verify", Reporter: me, Parent: "HOME-3", Updated: 1764892600000},
			{ID: "HOME-4", Summary: "Measure the rooms", State: "Fixed", Resolved: true, Reporter: me, Parent: "HOME-1", Updated: 1764892500000},
			{ID: "HOME-5", Summary: "Choose the sofa", State: "In Review", Reporter: me, Parent: "HOME-1", Updated: 1764892400000},
			{ID: "HOME-6", Summary: "Ask about the parking spot", State: "Submitted", Reporter: me, Parent: "HOME-1", Updated: 1764892300000},
			{ID: "HOME-8", Summary: "Renew the passport", State: "Open", Reporter: me, Updated: 1764892200000},
			{ID: "HOME-9", Summary: "Fix the bike", State: "Open", Reporter: me, Assignee: friend, Updated: 1764892100000},
			{ID: "HOME-10", Summary: "Plan the garden", State: "Open", Reporter: friend, Updated: 1764892000000},
			{ID: "HOME-12", Summary: "Clear the attic", State: "Open", Reporter: friend, Assignee: friend, Updated: 1764891800000},
			{ID: "HOME-11", Summary: "Sell the old desk", State: "Open", Reporter: friend, Assignee: me, Parent: "HOME-12", Updated: 1764891900000},
			{ID: "WORK-1", Summary: "Write the talk", State: "In Progress", Reporter: friend, Assignee: me, Updated: 1764891700000},
			{ID: "OLD-1", Summary: "Not the owner's", State: "Open", Reporter: friend, Assignee: friend, Updated: 1764891600000},
		}}
}
