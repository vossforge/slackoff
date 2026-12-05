// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package youtrack reads the owner's issues and the list of projects from
// one YouTrack through its REST API, with a permanent token the owner made
// there. No agent and no connector stand in between. It is the only place
// that sends the YouTrack token anywhere, and it sends it to the address the
// owner named and nowhere else: a redirect is never followed.
package youtrack

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/host"
)

const (
	timeout = 30 * time.Second
	maxBody = 4 << 20
	// perPage is how many items one page of a list holds, and MaxPages how
	// many pages of one list are read.
	perPage  = 100
	MaxPages = 10
)

// ErrAddress means something answered at the address, but not YouTrack's
// API: a wrong address, a page that asks to sign in, or a redirect.
var ErrAddress = errors.New("no YouTrack answers at this address")

// Client talks to one YouTrack.
type Client struct {
	Base string       // the address CleanAddress gave
	HTTP *http.Client // a client with a timeout that follows no redirect when nil
}

// CleanAddress turns what the owner typed into the address of a YouTrack,
// or says in plain words why it cannot be one. The token travels only over
// https; plain http is accepted for this machine alone. A YouTrack may live
// under a path (https://example.com/youtrack), which is kept.
func CleanAddress(typed string) (string, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return "", errors.New("give the address of your YouTrack, such as example.youtrack.cloud")
	}
	if !strings.Contains(typed, "://") {
		typed = "https://" + typed
	}
	u, err := url.Parse(typed)
	switch {
	case err != nil || u.Host == "" || len(typed) > 200:
		return "", errors.New("this is not the address of a YouTrack")
	case u.User != nil || u.RawQuery != "" || u.Fragment != "":
		return "", errors.New("give the plain address of the YouTrack, without a name, a password or a question mark")
	case u.Scheme == "http" && !local(u.Hostname()):
		return "", errors.New("the address must begin with https://, so the token travels encrypted")
	case u.Scheme != "https" && u.Scheme != "http":
		return "", errors.New("the address must begin with https://")
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	path = strings.TrimSuffix(path, "/api") // the address of the API is taken for the YouTrack's own
	return u.Scheme + "://" + strings.ToLower(u.Host) + path, nil
}

func local(name string) bool {
	if name == "localhost" {
		return true
	}
	ip := net.ParseIP(name)
	return ip != nil && ip.IsLoopback()
}

// Host returns the host name in a YouTrack's address, with its path when
// it has one, for links to its issues: example.youtrack.cloud.
func Host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host) + strings.TrimRight(u.EscapedPath(), "/")
}

// --- one request ---

// get reads one thing from the REST API. YouTrack's no comes back as
// host.ErrRejected (the token is not accepted) or host.ErrRefused (it may
// not read this); an answer that is not YouTrack's as ErrAddress.
func (c Client) get(ctx context.Context, path string, query url.Values, token string, out any) error {
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	// whatever client is given, a redirect is never followed: the token goes
	// to the address the owner named and nowhere else
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Base, "/")+path+"?"+query.Encode(), nil)
	if err != nil || c.Base == "" {
		return host.ErrUnreachable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "slackoff")
	res, err := noRedirect.Do(req)
	if err != nil {
		return host.ErrUnreachable // the original error may quote the request
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusOK:
	case res.StatusCode == http.StatusUnauthorized:
		return host.ErrRejected
	case res.StatusCode == http.StatusForbidden:
		return host.ErrRefused
	case res.StatusCode >= 300 && res.StatusCode < 500:
		return ErrAddress
	default:
		return host.ErrUnreachable
	}
	if !strings.Contains(res.Header.Get("Content-Type"), "json") {
		return ErrAddress // a page for people, not the API
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(out); err != nil {
		return ErrAddress
	}
	return nil
}

// list reads every page of a list, up to MaxPages; more says that there
// were more pages than were read.
func list[T any](ctx context.Context, c Client, path string, query url.Values, token string) (all []T, more bool, err error) {
	for page := 0; page < MaxPages; page++ {
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		q.Set("$top", strconv.Itoa(perPage))
		q.Set("$skip", strconv.Itoa(page*perPage))
		var some []T
		if err := c.get(ctx, path, q, token, &some); err != nil {
			return nil, false, err
		}
		all = append(all, some...)
		if len(some) < perPage {
			return all, false, nil
		}
	}
	return all, true, nil
}

// --- who the token belongs to ---

// Me returns the login of the account behind a token.
func (c Client) Me(ctx context.Context, token string) (string, error) {
	var me struct {
		Login string `json:"login"`
	}
	if err := c.get(ctx, "/api/users/me", url.Values{"fields": {"login"}}, token, &me); err != nil {
		return "", err
	}
	if me.Login == "" {
		return "", ErrAddress
	}
	return me.Login, nil
}

// --- projects ---

// Project is one project the token can see.
type Project struct {
	ShortName string `json:"shortName"`
	Name      string `json:"name"`
	Archived  bool   `json:"archived"`
}

// Projects lists the projects the token can see, archived ones left out.
func (c Client) Projects(ctx context.Context, token string) ([]Project, bool, error) {
	all, more, err := list[Project](ctx, c, "/api/admin/projects", url.Values{"fields": {"shortName,name,archived"}}, token)
	if err != nil {
		return nil, false, err
	}
	out := all[:0]
	for _, p := range all {
		if !p.Archived && p.ShortName != "" {
			out = append(out, p)
		}
	}
	return out, more, nil
}

// --- issues ---

// Issue is one issue as the app keeps it.
type Issue struct {
	ID      string    // APP-12
	Summary string    // its title
	State   string    // the value of its State field, empty when it has none
	Project string    // the short name of its project
	Updated time.Time // when it last changed
}

type rawIssue struct {
	IDReadable string `json:"idReadable"`
	Summary    string `json:"summary"`
	Updated    int64  `json:"updated"`  // milliseconds since 1970
	Resolved   int64  `json:"resolved"` // milliseconds since 1970; 0 while open
	Project    struct {
		ShortName string `json:"shortName"`
	} `json:"project"`
	CustomFields []struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	} `json:"customFields"`
}

// shortName is what a project's short name may be.
func shortName(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	for i, r := range s {
		letter := r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z'
		if !letter && (i == 0 || !(r >= '0' && r <= '9' || r == '_')) {
			return false
		}
	}
	return true
}

// Query is the search that finds the owner's open issues in the projects
// named: assigned to the owner, not resolved, in these projects only.
func Query(projects []string) string {
	var in []string
	for _, p := range projects {
		if shortName(p) {
			in = append(in, p)
		}
	}
	return "project: " + strings.Join(in, ", ") + " for: me #Unresolved sort by: updated desc"
}

// Issues reads the owner's open issues in the projects named, the most
// recently changed first. Nothing is asked when no project is named.
func (c Client) Issues(ctx context.Context, token string, projects []string) ([]Issue, bool, error) {
	ok := false
	for _, p := range projects {
		ok = ok || shortName(p)
	}
	if !ok {
		return []Issue{}, false, nil
	}
	q := url.Values{
		"query":  {Query(projects)},
		"fields": {"idReadable,summary,updated,project(shortName),customFields(name,value(name))"},
	}
	all, more, err := list[rawIssue](ctx, c, "/api/issues", q, token)
	if err != nil {
		return nil, false, err
	}
	out := make([]Issue, 0, len(all))
	for _, r := range all {
		i := Issue{ID: r.IDReadable, Summary: r.Summary, Project: r.Project.ShortName, Updated: time.UnixMilli(r.Updated).UTC()}
		for _, f := range r.CustomFields {
			if !strings.EqualFold(f.Name, "State") {
				continue
			}
			var v struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(f.Value, &v) == nil {
				i.State = v.Name
			}
		}
		out = append(out, i)
	}
	return out, more, nil
}

// --- what the owner does, by project ---

// Involved is what the owner has in one project: open issues assigned to
// the owner, and issues the owner commented on lately.
type Involved struct {
	Tasks     int
	Commented int
}

// Involvement reads, by project short name, the owner's open issues and the
// issues the owner commented on since a day: one page of each, which is
// enough to tell the projects apart.
func (c Client) Involvement(ctx context.Context, token string, since time.Time) (map[string]Involved, error) {
	out := map[string]Involved{}
	// lately: only what changed since the day counts
	read := func(query string, lately bool, add func(*Involved)) error {
		q := url.Values{"query": {query}, "fields": {"updated,project(shortName)"}, "$top": {strconv.Itoa(perPage)}}
		var some []rawIssue
		if err := c.get(ctx, "/api/issues", q, token, &some); err != nil {
			return err
		}
		for _, r := range some {
			p := r.Project.ShortName
			if !shortName(p) || lately && time.UnixMilli(r.Updated).Before(since) {
				continue
			}
			i := out[p]
			add(&i)
			out[p] = i
		}
		return nil
	}
	if err := read("for: me #Unresolved sort by: updated desc", false, func(i *Involved) { i.Tasks++ }); err != nil {
		return nil, err
	}
	if err := read("commenter: me sort by: updated desc", true, func(i *Involved) { i.Commented++ }); err != nil {
		return nil, err
	}
	return out, nil
}
