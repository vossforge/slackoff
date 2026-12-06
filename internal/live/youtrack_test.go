// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/youtrack"
	"github.com/vossforge/slackoff/internal/youtrack/youtracktest"
)

const ytToken = "perm:example-user.bWFkZS11cA==.made-up-token"

// fakeYouTrack is a YouTrack on this machine that knows one token, and
// remembers what it was asked.
type fakeYouTrack struct {
	mu      sync.Mutex
	srv     *httptest.Server
	token   string
	auth    []string
	queries []string
	paths   []string
	issues  string // what a search answers, when not the three issues below; "for: me" is then refused
}

func newYouTrack(t *testing.T) *fakeYouTrack {
	t.Helper()
	y := &fakeYouTrack{token: ytToken}
	y.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		y.mu.Lock()
		y.auth = append(y.auth, r.Header.Get("Authorization"))
		y.paths = append(y.paths, r.URL.Path)
		ok := r.Header.Get("Authorization") == "Bearer "+y.token
		if r.URL.Path == "/api/issues" {
			y.queries = append(y.queries, r.URL.Query().Get("query"))
		}
		y.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":"Unauthorized"}`)
			return
		}
		switch r.URL.Path {
		case "/api/users/me":
			fmt.Fprint(w, `{"login":"example-user"}`)
		case "/api/admin/projects":
			fmt.Fprint(w, `[{"shortName":"WEB","name":"Web site"},{"shortName":"APP","name":"The app"}]`)
		case "/api/issues":
			y.mu.Lock()
			issues := y.issues
			y.mu.Unlock()
			if issues != "" && strings.Contains(r.URL.Query().Get("query"), "for: me") {
				// no field is called Assignee in this one
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"bad_request"}`)
				return
			}
			if issues != "" {
				fmt.Fprint(w, issues)
				return
			}
			fmt.Fprint(w, `[{"idReadable":"APP-1","summary":"Pay without the wallet","updated":1764892800000,"project":{"shortName":"APP"},"customFields":[{"name":"State","value":{"name":"In Progress"}}]},`+
				`{"idReadable":"APP-2","summary":"Sort the shelves","project":{"shortName":"APP"},"customFields":[{"name":"State","value":{"name":"Code Review"}}]},`+
				`{"idReadable":"WEB-9","summary":"Not picked","project":{"shortName":"WEB"},"customFields":[{"name":"State","value":{"name":"Open"}}]}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(y.srv.Close)
	return y
}

func (y *fakeYouTrack) asked() (auth, queries, paths []string) {
	y.mu.Lock()
	defer y.mu.Unlock()
	return append([]string{}, y.auth...), append([]string{}, y.queries...), append([]string{}, y.paths...)
}

// withYouTrack chooses YouTrack as the tracker and connects it.
func withYouTrack(t *testing.T) (*fixture, *fakeYouTrack) {
	t.Helper()
	f, y := newLive(t), newYouTrack(t)
	kind, never := "youtrack", -1
	if err := f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Tracker: &kind, TrackerEvery: &never}}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "youtrack", Secret: ytToken, Address: y.srv.URL}); err != nil {
		t.Fatal(err)
	}
	until(t, "the projects are listed", func() bool { return !f.feeding(feedProjects) })
	return f, y
}

func TestYouTrackIsReadWithItsTokenAndNoAgent(t *testing.T) {
	f, y := withYouTrack(t)
	got := f.Facts()
	if s := got.Setup.TrackerSite; s == nil || !s.Connected || s.Account != "example-user" || s.Address != y.srv.URL {
		t.Fatalf("the tracker's site = %+v", s)
	}
	for _, k := range got.Setup.Trackers {
		if k.ID == "youtrack" && (!k.Token || len(k.Help) != 0) {
			t.Errorf("YouTrack still asks for a connector: %+v", k)
		}
	}
	// the picker lists the projects the token can see, by name
	if p := got.Setup.Picks.Projects; p == nil || !p.Listed || len(p.Items) != 2 || p.Items[0].ID != "APP" || p.Problem != "" {
		t.Fatalf("projects = %+v", p)
	}
	if got.Setup.Engine != "" {
		t.Fatal("an agent was chosen; the test must show none is needed")
	}
	// before a project is picked only what the owner has in each is counted,
	// to propose them (a comment older than 30 days counts for nothing): no
	// project's tasks are read, and none is picked
	_, before, _ := y.asked()
	for _, q := range before {
		if q != "for: me #Unresolved sort by: updated desc" && q != "#Unresolved sort by: updated desc" && q != "commenter: me sort by: updated desc" {
			t.Errorf("read before a project was picked: %q", q)
		}
	}
	if p := got.Setup.Picks.Projects; len(p.Proposals) != 2 || p.Proposals[0].ID != "APP" || p.Proposals[0].Why != "2 of your tasks" ||
		p.Proposals[1].ID != "WEB" || p.Proposals[1].Why != "1 of your tasks" || p.Items[0].State != model.PickOther || len(got.Tasks) != 0 {
		t.Errorf("proposed %+v; items %+v; tasks %d", p.Proposals, p.Items, len(got.Tasks))
	}
	pick(t, f, "project", "APP", model.PickWorking)
	until(t, "the issues are read", func() bool { _, q, _ := y.asked(); return len(q) > len(before) && !f.feeding(feedTracker) })
	got = f.Facts()
	auth, queries, _ := y.asked()
	for _, a := range auth {
		if a != "Bearer "+ytToken {
			t.Errorf("Authorization = %q", a)
		}
	}
	if q := queries[len(before)]; !strings.HasPrefix(q, "project: APP for: me #Unresolved") {
		t.Errorf("the search was %q", q)
	}
	one, two := task(got, "APP-1"), task(got, "APP-2")
	if one == nil || two == nil || task(got, "WEB-9") != nil {
		t.Fatalf("tasks = %+v", got.Tasks)
	}
	if one.Title != "Pay without the wallet" || one.TrackerState != "In Progress" || one.Stage != 1 || two.Stage != 3 {
		t.Errorf("tasks = %+v, %+v", one, two)
	}
	if c := capability(got, "tracker"); c.State != model.CapReady || !strings.Contains(c.Detail, "YouTrack itself") {
		t.Errorf("tracker = %+v", c)
	}
	if got.Setup.TrackerNote != nil {
		t.Errorf("a note while all is well: %+v", got.Setup.TrackerNote)
	}
	// the token is in the vault only, never in what the pages are given
	data, _ := json.Marshal(got)
	if strings.Contains(string(data), ytToken) || strings.Contains(string(data), "made-up-token") {
		t.Error("the token is in the facts")
	}
}

func TestARefusedYouTrackTokenIsOneShortLineAndNothingIsSaved(t *testing.T) {
	f, y := newLive(t), newYouTrack(t)
	refused(t, f.do(t, action.Action{Type: "integration.connect", ID: "youtrack", Secret: "perm:wrong-made-up-token", Address: y.srv.URL}), "did not accept")
	if _, kept, _ := f.store.Secret("youtrack"); kept {
		t.Fatal("a refused token was saved")
	}
	refused(t, f.do(t, action.Action{Type: "integration.connect", ID: "youtrack", Secret: ytToken, Address: "http://example.youtrack.cloud"}), "https://")
	if _, _, paths := y.asked(); len(paths) != 1 {
		t.Fatalf("YouTrack was asked %d times; want once, for the refused token", len(paths))
	}

	// a token YouTrack stops accepting later
	f, y = withYouTrack(t)
	pick(t, f, "project", "APP", model.PickWorking)
	until(t, "the issues are read", func() bool { _, q, _ := y.asked(); return len(q) > 0 && !f.feeding(feedTracker) })
	y.mu.Lock()
	y.token = "perm:another-made-up-token"
	y.mu.Unlock()
	f.clock = f.clock.Add(FreshFor) // the issues read a moment ago are not read again
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the read ends", func() bool { return !f.feeding(feedTracker) })
	got := f.Facts()
	n := got.Setup.TrackerNote
	if n == nil || n.Text != "YouTrack: token refused" || n.Label != "Fix" || n.Link != trackerPage || !n.Broken || n.Detail == "" {
		t.Fatalf("note = %+v", n)
	}
	if s := got.Setup.TrackerSite; s == nil || !s.Refused {
		t.Errorf("site = %+v", s)
	}
	// what was read before stays, and the token is said nowhere
	if task(got, "APP-1") == nil {
		t.Error("the tasks read before are gone")
	}
	data, _ := json.Marshal(got)
	if strings.Contains(string(data), "made-up-token") {
		t.Error("a token is in the facts")
	}
	if c := capability(got, "tracker"); c.State != model.CapNeeds || c.Text != "YouTrack: token refused" || c.Link != trackerPage {
		t.Errorf("tracker = %+v", c)
	}
}

func TestYouTrackNotConnectedSaysSoAndAsksNoAgent(t *testing.T) {
	f := newLive(t)
	kind := "youtrack"
	if err := f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Tracker: &kind}}); err != nil {
		t.Fatal(err)
	}
	got := f.Facts()
	n := got.Setup.TrackerNote
	if n == nil || n.Text != "YouTrack: not connected" || n.Label != "Connect" || strings.Contains(n.Detail+n.Link, "claude") {
		t.Errorf("note = %+v", n)
	}
	if c := capability(got, "tracker"); c.State != model.CapNeeds || c.Text != "YouTrack: not connected" || c.Waits != "" {
		t.Errorf("tracker = %+v", c)
	}
	if s := got.Setup.TrackerSite; s == nil || s.Connected {
		t.Errorf("site = %+v", s)
	}
}

func TestDisconnectingYouTrackForgetsTheTokenAndWhatWasRead(t *testing.T) {
	f, y := withYouTrack(t)
	pick(t, f, "project", "APP", model.PickWorking)
	until(t, "the issues are read", func() bool { _, q, _ := y.asked(); return len(q) > 0 && !f.feeding(feedTracker) })
	if err := f.do(t, action.Action{Type: "integration.disconnect", ID: "youtrack"}); err != nil {
		t.Fatal(err)
	}
	if _, kept, _ := f.store.Secret("youtrack"); kept {
		t.Error("the token is still saved")
	}
	got := f.Facts()
	if task(got, "APP-1") != nil || got.Setup.TrackerSite.Connected || got.Setup.TrackerSite.Address != "" {
		t.Errorf("after disconnecting: tasks %+v, site %+v", got.Tasks, got.Setup.TrackerSite)
	}
}

// A made-up YouTrack where the owner's work is issues with subtasks, the
// state field is called "Stage" and the owner is the "Developer": no field
// is called Assignee.
const ytSubtasks = `[` +
	`{"idReadable":"APP-10","summary":"Sign up with a phone number","updated":1764979200000,"project":{"shortName":"APP"},"customFields":[` +
	`{"name":"Stage","$type":"StateIssueCustomField","value":{"name":"In Progress","isResolved":false}},` +
	`{"name":"Developer","$type":"SingleUserIssueCustomField","value":{"login":"example-user","fullName":"Example User"}}],` +
	`"links":[{"direction":"OUTWARD","linkType":{"name":"Subtask","sourceToTarget":"parent for","targetToSource":"subtask of"},"issues":[` +
	`{"idReadable":"APP-11","summary":"Draw the form","project":{"shortName":"APP"},"customFields":[{"name":"Stage","$type":"StateIssueCustomField","value":{"name":"Open"}},` +
	`{"name":"Developer","$type":"SingleUserIssueCustomField","value":{"login":"someone-else","fullName":"A Colleague"}}]},` +
	`{"idReadable":"APP-12","summary":"Agree on the fields","resolved":1764892800000,"project":{"shortName":"APP"},"customFields":[{"name":"Stage","$type":"StateIssueCustomField","value":{"name":"Done","isResolved":true}}]}]}]},` +
	`{"idReadable":"APP-20","summary":"Check the backups","updated":1764806400000,"project":{"shortName":"APP"},"customFields":[` +
	`{"name":"Developer","$type":"SingleUserIssueCustomField","value":{"login":"example-user","fullName":"Example User"}}],` +
	`"links":[{"direction":"INWARD","linkType":{"name":"Subtask","sourceToTarget":"parent for","targetToSource":"subtask of"},"issues":[{"idReadable":"APP-5","summary":"Move the servers"}]}]},` +
	`{"idReadable":"APP-30","summary":"Not the owner's","project":{"shortName":"APP"},"customFields":[{"name":"Developer","$type":"SingleUserIssueCustomField","value":null}]}]`

func TestYouTrackParentIssuesAreProjectsAndAPickedProjectStaysEvenEmpty(t *testing.T) {
	f, y := withYouTrack(t)
	y.mu.Lock()
	y.issues = ytSubtasks
	y.mu.Unlock()
	pick(t, f, "project", "APP", model.PickWorking)
	pick(t, f, "project", "WEB", model.PickWorking)
	until(t, "the issues are read", func() bool { return task(f.Facts(), "APP-11") != nil && !f.feeding(feedTracker) })
	got := f.Facts()
	open, mine := task(got, "APP-11"), task(got, "APP-20")
	// the parent is the project, not a task in it; a resolved subtask and
	// one of nobody's are not shown
	if open == nil || mine == nil || task(got, "APP-10") != nil || task(got, "APP-12") != nil || task(got, "APP-30") != nil {
		t.Fatalf("tasks = %+v", got.Tasks)
	}
	// a parent's open subtask shows in it, whoever does it
	if open.Parent != "APP-10" || open.ParentTitle != "Sign up with a phone number" || open.Assignee != "A Colleague" || open.Project != "app-10" {
		t.Errorf("its subtask = %+v", open)
	}
	// the owner's subtask of someone else's parent shows in that parent
	if mine.Parent != "APP-5" || mine.ParentTitle != "Move the servers" || mine.Project != "app-5" || task(got, "APP-5") != nil {
		t.Errorf("the owner's subtask = %+v", mine)
	}
	// each parent is a project by its title; the YouTrack project all of
	// whose issues went to their parents is not one more, the picked one
	// with nothing of the owner's is there, empty, by its YouTrack name
	names := map[string]string{}
	for _, p := range got.Projects {
		names[p.ID] = p.Name
	}
	if names["app-10"] != "Sign up with a phone number" || names["app-5"] != "Move the servers" || names["WEB"] != "Web site" || names["APP"] != "" {
		t.Fatalf("projects = %+v", got.Projects)
	}
	for _, mt := range got.Tasks {
		if mt.Project == "WEB" {
			t.Errorf("a task in the empty project: %+v", mt)
		}
	}
}

func TestASearchYouTrackDoesNotTakeIsSaidAsSuch(t *testing.T) {
	if p := youtrackProblem(youtrack.ErrQuery); p != ytQuery {
		t.Errorf("problem = %q", p)
	}
}

// The owner's YouTrack as many keep one alone: a project is an issue with
// subtasks, written by the owner and assigned to nobody. Each parent is a
// project with its open subtasks in it, by state; the issues of none are
// in their YouTrack project; the picked project with nothing is empty.
func TestAYouTrackKeptAloneShowsItsParentsAsProjects(t *testing.T) {
	f, y := newLive(t), youtracktest.Home("example-user")
	y.Start(t)
	kind, never := "youtrack", -1
	if err := f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Tracker: &kind, TrackerEvery: &never}}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "youtrack", Secret: y.Token, Address: y.URL}); err != nil {
		t.Fatal(err)
	}
	until(t, "the projects are listed", func() bool { return !f.feeding(feedProjects) })
	for _, p := range []string{"HOME", "WORK", "OLD"} {
		pick(t, f, "project", p, model.PickWorking) // one after the other, while the first is read
	}
	until(t, "the issues are read", func() bool { return task(f.Facts(), "WORK-1") != nil && !f.feeding(feedTracker) })
	got := f.Facts()
	in := map[string][]string{}
	for _, mt := range got.Tasks {
		in[mt.Project] = append(in[mt.Project], mt.Key)
	}
	for _, ks := range in {
		slices.Sort(ks)
	}
	want := map[string][]string{"home-1": {"HOME-2", "HOME-3", "HOME-5", "HOME-6", "HOME-7"}, "home-12": {"HOME-11"}, "HOME": {"HOME-8"}, "WORK": {"WORK-1"}}
	if !reflect.DeepEqual(in, want) {
		t.Fatalf("tasks by project = %v; want %v", in, want)
	}
	names := map[string]string{}
	for _, p := range got.Projects {
		names[p.ID] = p.Name
	}
	if len(names) != 5 || names["home-1"] != "Move to the new flat" || names["home-12"] != "Clear the attic" || names["HOME"] != "Home" || names["WORK"] != "Side work" || names["OLD"] != "Old things" {
		t.Errorf("projects = %v", names)
	}
	// each by the kind of its state
	for key, begun := range map[string]bool{"HOME-2": false, "HOME-6": false, "HOME-3": true, "HOME-5": true, "HOME-7": true, "WORK-1": true} {
		if mt := task(got, key); mt.Started != begun {
			t.Errorf("%s (%s) begun: %v", key, mt.TrackerState, mt.Started)
		}
	}
	if mt := task(got, "HOME-7"); mt.Parent != "HOME-3" {
		t.Errorf("the subtask of a subtask = %+v", mt)
	}
}
