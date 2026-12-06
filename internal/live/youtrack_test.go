// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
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
		if q != "for: me #Unresolved sort by: updated desc" && q != "commenter: me sort by: updated desc" {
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
