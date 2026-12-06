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
	"sort"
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

// ErrQuery means YouTrack's API answered but did not take the request: a
// search that names a field this YouTrack does not have, such as "for:"
// where no field is called Assignee, or a field older versions lack.
var ErrQuery = errors.New("YouTrack did not take the search")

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
	case res.StatusCode == http.StatusBadRequest && strings.Contains(res.Header.Get("Content-Type"), "json"):
		return ErrQuery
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
	return listUpTo[T](ctx, c, path, query, token, MaxPages)
}

// listUpTo reads every page of a list, up to pages of them.
func listUpTo[T any](ctx context.Context, c Client, path string, query url.Values, token string, pages int) (all []T, more bool, err error) {
	for page := 0; page < pages; page++ {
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
	ID       string    // APP-12
	Summary  string    // its title
	State    string    // the value of its state field, empty when it has none
	Project  string    // the short name of its project
	Updated  time.Time // when it last changed
	Resolved time.Time // when it was resolved; zero while open
	Assignee string    // the name of whom it is assigned to, empty when nobody
	// Parent is the issue this one is a subtask of, when it is one.
	Parent *Linked
	// Subtasks are the issues this one is the parent of, open or resolved.
	Subtasks []Issue
}

// Linked is an issue another one names, with its title as context.
type Linked struct {
	ID      string
	Summary string
}

// Open says whether the issue is not resolved.
func (i Issue) Open() bool { return i.Resolved.IsZero() }

// rawValue is one value of a custom field. A YouTrack names its fields as
// its admins like ("State", "Stage", "Assignee", "Developer", or the same
// in another language), so a field is known by its type, not its name.
type rawValue struct {
	Type       string `json:"$type"`
	Name       string `json:"name"`
	Login      string `json:"login"`
	FullName   string `json:"fullName"`
	IsResolved bool   `json:"isResolved"`
}

type rawField struct {
	Name  string          `json:"name"`
	Type  string          `json:"$type"`
	Value json.RawMessage `json:"value"`
	// projectCustomField(field(fieldType(id))) says the type where $type
	// does not: "state[1]", "user[1]", "user[*]"
	ProjectField struct {
		Field struct {
			FieldType struct {
				ID string `json:"id"`
			} `json:"fieldType"`
		} `json:"field"`
	} `json:"projectCustomField"`
}

// values reads a field's value, one or many; null reads as none.
func (f rawField) values() []rawValue {
	var one rawValue
	if json.Unmarshal(f.Value, &one) == nil && (one.Name != "" || one.Login != "" || one.Type != "") {
		return []rawValue{one}
	}
	var many []rawValue
	_ = json.Unmarshal(f.Value, &many)
	return many
}

func (f rawField) isState() bool {
	t := strings.ToLower(f.Type + " " + f.ProjectField.Field.FieldType.ID)
	return strings.Contains(t, "state") || f.Type == "" && f.ProjectField.Field.FieldType.ID == "" && strings.EqualFold(f.Name, "State")
}

func (f rawField) isUser() bool {
	t := strings.ToLower(f.Type + " " + f.ProjectField.Field.FieldType.ID)
	if strings.Contains(t, "user") {
		return true
	}
	for _, v := range f.values() {
		if v.Login != "" || v.Type == "User" {
			return true
		}
	}
	return false
}

type rawLink struct {
	Direction string `json:"direction"` // OUTWARD, INWARD or BOTH
	LinkType  struct {
		Name           string `json:"name"`
		SourceToTarget string `json:"sourceToTarget"`
		TargetToSource string `json:"targetToSource"`
	} `json:"linkType"`
	Issues []rawIssue `json:"issues"`
}

// subtaskLink says whether a link is YouTrack's own parent and subtask one.
func (l rawLink) subtaskLink() bool {
	t := l.LinkType
	return strings.EqualFold(t.Name, "Subtask") || strings.EqualFold(t.SourceToTarget, "parent for") || strings.EqualFold(t.TargetToSource, "subtask of")
}

type rawIssue struct {
	IDReadable string `json:"idReadable"`
	Summary    string `json:"summary"`
	Updated    int64  `json:"updated"`  // milliseconds since 1970
	Resolved   int64  `json:"resolved"` // milliseconds since 1970; 0 or null while open
	Project    struct {
		ShortName string `json:"shortName"`
	} `json:"project"`
	CustomFields []rawField `json:"customFields"`
	// Parent and Subtasks are the newer fields for the Subtask link; Links
	// hold the same in every version, among the other links.
	Parent *struct {
		Issues []rawIssue `json:"issues"`
	} `json:"parent"`
	Subtasks *struct {
		Issues []rawIssue `json:"issues"`
	} `json:"subtasks"`
	Links []rawLink `json:"links"`
	// Reporter is who wrote the issue: in a YouTrack kept alone, the owner
	// writes the issues and assigns them to nobody.
	Reporter *struct {
		Login string `json:"login"`
	} `json:"reporter"`
}

// users are the logins in the issue's user fields: whom it is assigned to,
// who develops, reviews or tests it, by whatever names the fields have.
func (r rawIssue) users() (logins []string, assignee string) {
	for _, f := range r.CustomFields {
		if !f.isUser() {
			continue
		}
		for _, v := range f.values() {
			if v.Login == "" {
				continue
			}
			logins = append(logins, v.Login)
			name := v.FullName
			if name == "" {
				name = v.Name
			}
			if name == "" {
				name = v.Login
			}
			// the field called Assignee says it; else the first user field
			if strings.EqualFold(f.Name, "Assignee") || assignee == "" {
				assignee = name
			}
		}
	}
	return logins, assignee
}

// holds says whether one of the issue's user fields names the login.
func (r rawIssue) holds(login string) bool {
	if login == "" {
		return false
	}
	logins, _ := r.users()
	for _, l := range logins {
		if strings.EqualFold(l, login) {
			return true
		}
	}
	return false
}

// mine says whether the issue is the owner's: a user field names the
// owner, or the owner wrote it and no user field names anyone else.
func (r rawIssue) mine(login string) bool {
	if r.holds(login) {
		return true
	}
	if login == "" || r.Reporter == nil || !strings.EqualFold(r.Reporter.Login, login) {
		return false
	}
	logins, _ := r.users()
	return len(logins) == 0
}

// issue turns what YouTrack said into an Issue, its parent and subtasks
// read from the newer fields or else from the Subtask links.
func (r rawIssue) issue() Issue {
	i := Issue{ID: r.IDReadable, Summary: r.Summary, Project: r.Project.ShortName, Updated: time.UnixMilli(r.Updated).UTC()}
	if i.Project == "" {
		i.Project, _, _ = strings.Cut(i.ID, "-")
	}
	if r.Resolved > 0 {
		i.Resolved = time.UnixMilli(r.Resolved).UTC()
	}
	for _, f := range r.CustomFields {
		if !f.isState() {
			continue
		}
		for _, v := range f.values() {
			i.State = v.Name
			if v.IsResolved && i.Resolved.IsZero() {
				i.Resolved = i.Updated
			}
		}
		break
	}
	_, i.Assignee = r.users()
	var parents, subtasks []rawIssue
	if r.Parent != nil {
		parents = r.Parent.Issues
	}
	if r.Subtasks != nil {
		subtasks = r.Subtasks.Issues
	}
	if len(parents) == 0 && len(subtasks) == 0 {
		for _, l := range r.Links {
			if !l.subtaskLink() {
				continue
			}
			switch strings.ToUpper(l.Direction) {
			case "OUTWARD": // this one is the parent for these
				subtasks = append(subtasks, l.Issues...)
			case "INWARD": // this one is a subtask of these
				parents = append(parents, l.Issues...)
			}
		}
	}
	for _, p := range parents {
		if p.IDReadable != "" {
			i.Parent = &Linked{ID: p.IDReadable, Summary: p.Summary}
			break
		}
	}
	for _, c := range subtasks {
		if c.IDReadable == "" {
			continue
		}
		sub := c.issue()
		sub.Parent, sub.Subtasks = &Linked{ID: i.ID, Summary: i.Summary}, nil
		i.Subtasks = append(i.Subtasks, sub)
	}
	return i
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

// inProjects is the part of a search that keeps to the projects named.
func inProjects(projects []string) string {
	var in []string
	for _, p := range projects {
		if shortName(p) {
			in = append(in, p)
		}
	}
	return "project: " + strings.Join(in, ", ")
}

// Query is the search that finds the owner's open issues in the projects
// named: assigned to the owner, not resolved, in these projects only.
func Query(projects []string) string {
	return inProjects(projects) + " for: me #Unresolved sort by: updated desc"
}

// openQuery is the search for every open issue in the projects named, of
// which the ones whose user fields name the owner are kept.
func openQuery(projects []string) string {
	return inProjects(projects) + " #Unresolved sort by: updated desc"
}

const (
	valueFields = "$type,name,login,fullName,isResolved"
	fieldFields = "name,$type,value(" + valueFields + "),projectCustomField(field(fieldType(id)))"
	// linkedFields are what is read of a parent or a subtask
	linkedFields = "idReadable,summary,updated,resolved,project(shortName),reporter(login),customFields(" + fieldFields + ")"
	linkFields   = "links(direction,linkType(name,sourceToTarget,targetToSource),issues(" + linkedFields + "))"
	issueFields  = linkedFields + "," + linkFields
	// newerFields read the parent and the subtasks as newer versions name them
	newerFields = issueFields + ",parent(issues(" + linkedFields + ")),subtasks(issues(" + linkedFields + "))"
)

// OpenPages is how many pages of every open issue in the picked projects
// are read to find the ones a user field other than Assignee names the
// owner in: the most recently changed.
const OpenPages = 3

// search reads the issues a query finds, with their parents and subtasks.
// A YouTrack too old for the parent and subtasks fields is asked again
// for the links alone.
func (c Client) search(ctx context.Context, token, query string, pages int) ([]rawIssue, bool, error) {
	read := func(fields string) ([]rawIssue, bool, error) {
		return listUpTo[rawIssue](ctx, c, "/api/issues", url.Values{"query": {query}, "fields": {fields}}, token, pages)
	}
	all, more, err := read(newerFields)
	if errors.Is(err, ErrQuery) {
		all, more, err = read(issueFields)
	}
	return all, more, err
}

// Issues reads the owner's open issues in the projects named, the most
// recently changed first: the ones assigned to the owner ("for: me"), and
// the ones any user field names the owner in (me is the owner's login),
// for a YouTrack whose fields are named otherwise. Each comes with its
// parent and its subtasks. Nothing is asked when no project is named.
func (c Client) Issues(ctx context.Context, token, me string, projects []string) ([]Issue, bool, error) {
	ok := false
	for _, p := range projects {
		ok = ok || shortName(p)
	}
	if !ok {
		return []Issue{}, false, nil
	}
	assigned, more, errAssigned := c.search(ctx, token, Query(projects), MaxPages)
	if errAssigned != nil && !errors.Is(errAssigned, ErrQuery) {
		return nil, false, errAssigned
	}
	var open []rawIssue
	if me != "" {
		var err error
		open, _, err = c.search(ctx, token, openQuery(projects), OpenPages)
		if err != nil && (errAssigned != nil || !errors.Is(err, ErrQuery)) {
			return nil, false, err
		}
	} else if errAssigned != nil {
		return nil, false, errAssigned
	}
	seen := map[string]bool{}
	var raws []rawIssue
	for _, r := range assigned {
		if !seen[r.IDReadable] {
			seen[r.IDReadable] = true
			raws = append(raws, r)
		}
	}
	for _, r := range open {
		if !seen[r.IDReadable] && r.mine(me) {
			seen[r.IDReadable] = true
			raws = append(raws, r)
		}
	}
	sort.SliceStable(raws, func(i, j int) bool { return raws[i].Updated > raws[j].Updated })
	out := make([]Issue, 0, len(raws))
	for _, r := range raws {
		out = append(out, r.issue())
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
// enough to tell the projects apart. The owner's issues are the ones
// assigned to them and the ones any user field names them in (me is the
// owner's login), for a YouTrack whose fields are named otherwise.
func (c Client) Involvement(ctx context.Context, token, me string, since time.Time) (map[string]Involved, error) {
	out := map[string]Involved{}
	counted := map[string]bool{} // what was counted, by what and issue
	// lately: only what changed since the day counts
	read := func(what, query, fields string, lately bool, keep func(rawIssue) bool, add func(*Involved)) error {
		q := url.Values{"query": {query}, "fields": {fields}, "$top": {strconv.Itoa(perPage)}}
		var some []rawIssue
		if err := c.get(ctx, "/api/issues", q, token, &some); err != nil {
			return err
		}
		for _, r := range some {
			p := r.Project.ShortName
			if !shortName(p) || lately && time.UnixMilli(r.Updated).Before(since) || !keep(r) {
				continue
			}
			if id := what + " " + r.IDReadable; r.IDReadable != "" {
				if counted[id] {
					continue
				}
				counted[id] = true
			}
			i := out[p]
			add(&i)
			out[p] = i
		}
		return nil
	}
	all := func(rawIssue) bool { return true }
	mine := func(i *Involved) { i.Tasks++ }
	errFor := read("mine", "for: me #Unresolved sort by: updated desc", "idReadable,updated,project(shortName)", false, all, mine)
	if errFor != nil && !errors.Is(errFor, ErrQuery) {
		return nil, errFor
	}
	if me != "" {
		named := func(r rawIssue) bool { return r.mine(me) }
		if err := read("mine", "#Unresolved sort by: updated desc", "idReadable,updated,project(shortName),reporter(login),customFields("+fieldFields+")", false, named, mine); err != nil {
			return nil, err
		}
	} else if errFor != nil {
		return nil, errFor
	}
	if err := read("commented", "commenter: me sort by: updated desc", "idReadable,updated,project(shortName)", true, all, func(i *Involved) { i.Commented++ }); err != nil {
		return nil, err
	}
	return out, nil
}
