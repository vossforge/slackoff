// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package server

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/auth"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host/hosttest"
	"github.com/vossforge/slackoff/internal/live"
	"github.com/vossforge/slackoff/internal/mock"
	"github.com/vossforge/slackoff/internal/mode"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
	"github.com/vossforge/slackoff/internal/vault"
)

const passphrase = "correct horse battery"

type okGitHub struct{ hosttest.Silent }

func (okGitHub) Whoami(context.Context, string) (github.Account, error) {
	return github.Account{Login: "example-login"}, nil
}

func (okGitHub) Pulls(context.Context, string, string, time.Time) (github.Pulls, error) {
	return github.Pulls{}, nil
}

func (okGitHub) Diff(context.Context, string, string, int) (string, error) { return "", nil }

// protected is a server with both data sources behind the login, as the
// real program builds it.
type protected struct {
	ts   *httptest.Server
	auth *auth.Auth
	sw   *mode.Switch
	srv  *Server
}

func newProtected(t *testing.T) *protected {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "slackoff.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	demo, err := mock.New(mock.Options{Later: func(time.Duration, func()) {}})
	if err != nil {
		t.Fatal(err)
	}
	key, _ := vault.NewKey()
	v, _ := vault.New(key)
	real, err := live.New(live.Options{Store: st, Vault: v, KeyPlace: vault.PlaceFile, GitHub: okGitHub{},
		Detect: func() []agents.Found {
			return []agents.Found{{ID: "claude-code", Name: "Claude Code", Command: "claude", Installed: true}}
		},
		// No agent is started from the tests; a read the app begins fails.
		Run: func(context.Context, runner.Request, func(string)) (runner.Result, error) {
			return runner.Result{}, errors.New("no agent in the tests")
		}})
	if err != nil {
		t.Fatal(err)
	}
	sw, err := mode.New(demo, real, st)
	if err != nil {
		t.Fatal(err)
	}
	a := auth.New(st)
	a.Work = 1000
	srv := New(sw, fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>app</title>")}})
	srv.Protect(a, sw)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &protected{ts: ts, auth: a, sw: sw, srv: srv}
}

// cookie returns the session cookie of an answer as a request header value.
func cookie(t *testing.T, r reply) string {
	t.Helper()
	set := r.header.Get("Set-Cookie")
	if !strings.HasPrefix(set, cookieName+"=") {
		t.Fatalf("no session cookie in the answer: %q (%d %s)", set, r.status, r.raw)
	}
	return strings.SplitN(set, ";", 2)[0]
}

// signIn chooses the passphrase and returns the session cookie.
func (p *protected) signIn(t *testing.T) string {
	t.Helper()
	r := call(t, p.ts, "POST", "/api/setup", `{"passphrase":"`+passphrase+`"}`)
	if r.status != 200 {
		t.Fatalf("setup: %d %s", r.status, r.raw)
	}
	return cookie(t, r)
}

func TestSessionSaysWhereTheBrowserStands(t *testing.T) {
	p := newProtected(t)
	r := call(t, p.ts, "GET", "/api/session", "")
	if r.status != 200 || r.text("mode") != "demo" || string(r.body["onboarded"]) != "false" || string(r.body["canConnect"]) != "true" ||
		string(r.body["passphraseSet"]) != "false" || string(r.body["signedIn"]) != "false" {
		t.Fatalf("a fresh start: %s", r.raw)
	}
	c := p.signIn(t)
	r = call(t, p.ts, "GET", "/api/session", "", "Cookie", c)
	if string(r.body["passphraseSet"]) != "true" || string(r.body["signedIn"]) != "true" {
		t.Errorf("after choosing a passphrase: %s", r.raw)
	}
	if r := call(t, p.ts, "GET", "/api/session", ""); string(r.body["signedIn"]) != "false" {
		t.Errorf("another browser is signed in too: %s", r.raw)
	}

	// Without a database there is nothing to connect and no login.
	plain, _ := newServer(t)
	r = call(t, plain, "GET", "/api/session", "")
	if string(r.body["canConnect"]) != "false" || string(r.body["onboarded"]) != "true" || r.text("mode") != "demo" {
		t.Errorf("a run that keeps nothing: %s", r.raw)
	}
	if r := call(t, plain, "POST", "/api/action", `{"type":"mode.set","mode":"real"}`); r.status != 409 {
		t.Errorf("a run that keeps nothing switched to real data: %d", r.status)
	}
	if r := call(t, plain, "POST", "/api/setup", `{"passphrase":"`+passphrase+`"}`); r.status != 409 {
		t.Errorf("a run that keeps nothing took a passphrase: %d", r.status)
	}
}

func TestChoosingThePassphrase(t *testing.T) {
	p := newProtected(t)
	if r := call(t, p.ts, "POST", "/api/setup", `{"passphrase":"short"}`); r.status != 400 || r.header.Get("Set-Cookie") != "" {
		t.Errorf("a short passphrase: %d %s", r.status, r.raw)
	}
	if r := call(t, p.ts, "GET", "/api/setup", ""); r.status != 405 {
		t.Errorf("reading the set-up address: %d", r.status)
	}
	r := call(t, p.ts, "POST", "/api/setup", `{"passphrase":"`+passphrase+`"}`)
	set := r.header.Get("Set-Cookie")
	if r.status != 200 || !strings.Contains(set, "HttpOnly") || !strings.Contains(set, "SameSite=Strict") || !strings.Contains(set, "Path=/") {
		t.Fatalf("the session cookie is not protected: %q", set)
	}
	if strings.Contains(r.raw, strings.SplitN(strings.TrimPrefix(set, cookieName+"="), ";", 2)[0]) {
		t.Error("the session token is also in the answer's text, where a script could read it")
	}
	// Once chosen, the passphrase cannot be replaced from a browser.
	if r := call(t, p.ts, "POST", "/api/setup", `{"passphrase":"another passphrase here"}`); r.status != 409 || r.header.Get("Set-Cookie") != "" {
		t.Errorf("a second passphrase was accepted: %d", r.status)
	}
	if r := call(t, p.ts, "POST", "/api/login", `{"passphrase":"another passphrase here"}`); r.status != 401 {
		t.Errorf("the refused passphrase signs in: %d", r.status)
	}
}

func TestLogin(t *testing.T) {
	p := newProtected(t)
	p.signIn(t)
	if r := call(t, p.ts, "POST", "/api/login", `{"passphrase":"`+passphrase+`"}`); r.status != 200 || cookie(t, r) == "" {
		t.Fatalf("the right passphrase: %d", r.status)
	}
	if r := call(t, p.ts, "POST", "/api/login", `passphrase=`+passphrase, "Content-Type", "application/x-www-form-urlencoded"); r.status != 400 || r.text("error") != "not_json" {
		t.Errorf("a form post, which any page can send, was read: %d", r.status)
	}
	if r := call(t, p.ts, "POST", "/api/login", `{"passphrase":"`+passphrase+`"}`, "Origin", "https://elsewhere.example"); r.status != 403 {
		t.Errorf("a login sent from another site: %d", r.status)
	}
	if r := call(t, p.ts, "POST", "/api/login", `{"passphrase":"`+strings.Repeat("x", maxLoginBytes)+`"}`); r.status != 400 {
		t.Errorf("an oversized login: %d", r.status)
	}
	for i := 0; i < auth.MaxFailures; i++ {
		if r := call(t, p.ts, "POST", "/api/login", `{"passphrase":"not the passphrase"}`); r.status != 401 || r.text("error") != "wrong" || r.header.Get("Set-Cookie") != "" {
			t.Fatalf("wrong attempt %d: %d %s", i+1, r.status, r.raw)
		}
	}
	if r := call(t, p.ts, "POST", "/api/login", `{"passphrase":"`+passphrase+`"}`); r.status != 429 || r.text("error") != "locked" || r.header.Get("Set-Cookie") != "" {
		t.Errorf("after too many wrong attempts: %d %s", r.status, r.raw)
	}
}

func TestOnesOwnDataNeedsTheLogin(t *testing.T) {
	p := newProtected(t)

	// Everything that leads to one's own data needs the login already.
	for _, body := range []string{
		`{"type":"mode.set","mode":"real"}`,
		`{"type":"setup.engine","id":"claude-code"}`,
		`{"type":"setup.finish"}`,
		`{"type":"integration.connect","id":"github","secret":"` + strings.Repeat("a", 40) + `"}`,
		`{"type":"integration.disconnect","id":"github"}`,
		`{"type":"integration.check"}`,
	} {
		if r := call(t, p.ts, "POST", "/api/action", body); r.status != 401 || r.text("error") != "login_needed" {
			t.Errorf("without a login: %d for %.50s", r.status, body)
		}
	}
	if p.sw.Mode() != mode.Demo {
		t.Fatal("the mode changed without a login")
	}
	// The demo itself stays open.
	if r := call(t, p.ts, "GET", "/api/snapshot", ""); r.status != 200 {
		t.Fatalf("the demo needs a login: %d", r.status)
	}

	c := p.signIn(t)
	r := call(t, p.ts, "POST", "/api/action", `{"type":"mode.set","mode":"real"}`, "Cookie", c)
	if r.status != 200 || !strings.Contains(string(r.body["snapshot"]), `"mode":"real"`) {
		t.Fatalf("switching with a login: %d %.200s", r.status, r.raw)
	}

	for _, path := range []string{"/api/snapshot", "/api/events", "/api/diff?id=x", "/api/code?id=x", "/api/task?key=x", "/api/conversation?scope=general", "/api/note?project=a&note=b", "/api/chat?id=c4"} {
		if r := call(t, p.ts, "GET", path, ""); r.status != 401 || r.text("error") != "login_needed" {
			t.Errorf("%s without a login: %d", path, r.status)
		}
		if r := call(t, p.ts, "GET", path, "", "Cookie", cookieName+"="+strings.Repeat("A", 43)); r.status != 401 {
			t.Errorf("%s with a made-up cookie: %d", path, r.status)
		}
	}
	for _, body := range []string{`{"type":"settings.update","settings":{"theme":"dark"}}`, `{"type":"mode.set","mode":"demo"}`, `{"type":"context.refresh"}`} {
		if r := call(t, p.ts, "POST", "/api/action", body); r.status != 401 {
			t.Errorf("an action on one's own data without a login: %d for %s", r.status, body)
		}
	}
	// What must stay reachable so the browser can sign in at all.
	for _, path := range []string{"/api/health", "/api/session", "/"} {
		if r := call(t, p.ts, "GET", path, ""); r.status != 200 {
			t.Errorf("%s is closed: %d", path, r.status)
		}
	}

	r = call(t, p.ts, "GET", "/api/snapshot", "", "Cookie", c)
	if r.status != 200 || !strings.Contains(r.raw, `"capabilities"`) || strings.Contains(r.raw, "LAN-204") {
		t.Errorf("one's own data with a login: %d (demo data inside: %v)", r.status, strings.Contains(r.raw, "LAN-204"))
	}

	// Connecting GitHub: the token goes in and never comes back.
	token := strings.Repeat("t0k3n", 8)
	r = call(t, p.ts, "POST", "/api/action", `{"type":"integration.connect","id":"github","secret":"`+token+`"}`, "Cookie", c)
	if r.status != 200 || !strings.Contains(r.raw, "example-login") {
		t.Fatalf("connecting GitHub: %d %.200s", r.status, r.raw)
	}
	if strings.Contains(r.raw, token) || strings.Contains(call(t, p.ts, "GET", "/api/snapshot", "", "Cookie", c).raw, token) {
		t.Error("the token comes back to the browser")
	}

	// Signing out closes it again.
	if r := call(t, p.ts, "POST", "/api/logout", "", "Cookie", c); r.status != 200 || !strings.Contains(r.header.Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("signing out: %d %q", r.status, r.header.Get("Set-Cookie"))
	}
	if r := call(t, p.ts, "GET", "/api/snapshot", "", "Cookie", c); r.status != 401 {
		t.Errorf("the old cookie still works after signing out: %d", r.status)
	}
}

// A browser that watched the demo without a login must not receive the
// owner's own data when somebody else switches the mode.
func TestAnOpenDemoStreamNeverReceivesOnesOwnData(t *testing.T) {
	p := newProtected(t)
	res, err := http.Get(p.ts.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := make(chan string, 200)
	go func() {
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 0, 1<<20), 8<<20)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	first := ""
	for first == "" {
		select {
		case l := <-lines:
			if strings.HasPrefix(l, "data: ") {
				first = l
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the demo stream did not start")
		}
	}
	if !strings.Contains(first, `"mode":"demo"`) {
		t.Fatalf("the first event is not the demo: %.120s", first)
	}

	c := p.signIn(t)
	if r := call(t, p.ts, "POST", "/api/action", `{"type":"mode.set","mode":"real"}`, "Cookie", c); r.status != 200 {
		t.Fatalf("switching: %d", r.status)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case l, open := <-lines:
			if !open {
				return // the stream was closed: nothing was handed over
			}
			if strings.Contains(l, `"mode":"real"`) || strings.Contains(l, "capabilities") {
				t.Fatal("the owner's own data was sent to a stream without a login")
			}
		case <-deadline:
			t.Fatal("the stream without a login stayed open after the switch")
		}
	}
}

// On the first start the owner picks the agent while the page listens for
// events. Reading the facts for that push starts the first read of the chat,
// which announces a change at once; that must not wait on the push in
// progress. It once did, and the button never answered.
func TestChoosingTheAgentAnswersWhileTheEventsStreamIsOpen(t *testing.T) {
	p := newProtected(t)
	c := p.signIn(t)
	if r := call(t, p.ts, "POST", "/api/action", `{"type":"mode.set","mode":"real"}`, "Cookie", c); r.status != 200 {
		t.Fatalf("switching: %d", r.status)
	}
	req, _ := http.NewRequest("GET", p.ts.URL+"/api/events", nil)
	req.Header.Set("Cookie", c)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	events := make(chan string, 200)
	go func() {
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 0, 1<<20), 8<<20)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "data: ") {
				events <- sc.Text()
			}
		}
	}()
	select {
	case <-events:
	case <-time.After(5 * time.Second):
		t.Fatal("the events stream did not start")
	}

	answered := make(chan reply, 1)
	go func() {
		answered <- call(t, p.ts, "POST", "/api/action", `{"type":"setup.engine","id":"claude-code"}`, "Cookie", c)
	}()
	select {
	case r := <-answered:
		if r.status != 200 {
			t.Fatalf("choosing the agent: %d %.200s", r.status, r.raw)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("choosing the agent never answered")
	}
	// And the pages are still told about changes afterwards.
	for {
		select {
		case e := <-events:
			if strings.Contains(e, `"engine":"claude-code"`) {
				return
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no event with the chosen agent reached the page")
		}
	}
}
