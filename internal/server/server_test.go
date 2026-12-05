// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/mock"
	"github.com/vossforge/slackoff/internal/model"
)

func newServer(t *testing.T) (*httptest.Server, *mock.Mock) {
	t.Helper()
	src, err := mock.New(mock.Options{Later: func(time.Duration, func()) {}})
	if err != nil {
		t.Fatal(err)
	}
	static := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>app</title>")}, "app.js": {Data: []byte("export {}")}}
	ts := httptest.NewServer(New(src, static).Handler())
	t.Cleanup(ts.Close)
	return ts, src
}

type reply struct {
	status int
	header http.Header
	body   map[string]json.RawMessage
	raw    string
}

func call(t *testing.T, ts *httptest.Server, method, path, body string, headers ...string) reply {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i] == "Host" {
			req.Host = headers[i+1]
		} else {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	r := reply{status: res.StatusCode, header: res.Header, raw: string(raw)}
	_ = json.Unmarshal(raw, &r.body)
	return r
}

func (r reply) text(key string) string {
	var s string
	_ = json.Unmarshal(r.body[key], &s)
	return s
}

func TestHealthIsOpenAndSaysHowLong(t *testing.T) {
	ts, _ := newServer(t)
	r := call(t, ts, "GET", "/api/health", "")
	if r.status != 200 || string(r.body["ok"]) != "true" || r.body["uptimeSeconds"] == nil {
		t.Fatalf("health = %d %s", r.status, r.raw)
	}
}

func TestSnapshotCarriesFactsAndTheirMeaning(t *testing.T) {
	ts, _ := newServer(t)
	r := call(t, ts, "GET", "/api/snapshot", "")
	for _, key := range []string{"fetchedAt", "tasks", "pullRequests", "derived", "stages", "settings", "accesses", "app"} {
		if r.body[key] == nil {
			t.Errorf("snapshot has no %q", key)
		}
	}
	var d struct {
		Tasks map[string]struct{ Turn string } `json:"tasks"`
		Home  struct{ Count int }              `json:"home"`
	}
	if err := json.Unmarshal(r.body["derived"], &d); err != nil || d.Tasks["LAN-204"].Turn != "mine" || d.Home.Count == 0 {
		t.Fatalf("derived = %s (%v)", r.body["derived"], err)
	}
	if strings.Contains(r.raw, `"markdown":"#`) {
		t.Error("knowledge note texts travel with the snapshot")
	}
}

func TestEveryAnswerCarriesTheSecurityHeaders(t *testing.T) {
	ts, _ := newServer(t)
	for _, path := range []string{"/", "/app.js", "/api/snapshot", "/api/health", "/api/nothing", "/missing.css"} {
		r := call(t, ts, "GET", path, "")
		if r.header.Get("X-Content-Type-Options") != "nosniff" || r.header.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: sniffing or referrer header is missing", path)
		}
		if !strings.Contains(r.header.Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("%s: the page may load things from other origins", path)
		}
		if strings.HasPrefix(path, "/api/") && r.header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: an API answer is cacheable", path)
		}
		if !strings.HasPrefix(path, "/api/") && r.status == http.StatusOK && r.header.Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: a browser may keep running an old copy of the client", path)
		}
	}
}

func TestErrors(t *testing.T) {
	ts, _ := newServer(t)
	huge := `{"type":"task.message","task":"LAN-204","text":"` + strings.Repeat("a", action.MaxBody+10) + `"}`
	cases := []struct {
		name, method, path, body string
		status                   int
		code, message            string
	}{
		{"unknown address", "GET", "/api/nothing", "", 404, "not_found", ""},
		{"wrong method on a read", "POST", "/api/snapshot", "{}", 405, "method", ""},
		{"wrong method on an action", "GET", "/api/action", "", 405, "method", ""},
		{"not JSON", "POST", "/api/action", "hello", 400, "not_json", ""},
		{"broken JSON", "POST", "/api/action", `{"type":`, 400, "not_json", ""},
		{"unknown action", "POST", "/api/action", `{"type":"format.disk"}`, 400, "invalid", "Unknown action"},
		{"missing field", "POST", "/api/action", `{"type":"pr.merge"}`, 400, "invalid", `"pr" is missing`},
		{"unknown model", "POST", "/api/action", `{"type":"task.start","task":"LAN-215","model":"x"}`, 400, "invalid", "Unknown model"},
		{"unknown setting", "POST", "/api/action", `{"type":"settings.update","settings":{"x":1}}`, 400, "invalid", "Unknown setting"},
		{"body over a million characters", "POST", "/api/action", huge, 413, "too_large", ""},
		{"refused with the reason", "POST", "/api/action", `{"type":"pr.merge","pr":"lantern/api#398"}`, 409, "refused", "Checks are failing; it cannot be merged"},
		{"unknown task", "GET", "/api/task?key=NOPE-1", "", 404, "not_found", ""},
		{"unknown diff", "GET", "/api/diff?id=nope", "", 404, "not_found", ""},
		{"code of an unknown pull request", "GET", "/api/code?id=nope", "", 404, "not_found", ""},
		{"unknown note", "GET", "/api/note?project=checkout&note=nope", "", 404, "not_found", ""},
		{"unknown conversation scope", "GET", "/api/conversation?scope=task:LAN-1", "", 400, "invalid", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := call(t, ts, c.method, c.path, c.body)
			if r.status != c.status || r.text("error") != c.code {
				t.Fatalf("got %d %q (%s), want %d %q", r.status, r.text("error"), r.text("message"), c.status, c.code)
			}
			if !strings.Contains(r.text("message"), c.message) || r.text("message") == "" {
				t.Fatalf("message = %q, want it to contain %q", r.text("message"), c.message)
			}
		})
	}
}

func TestActionAnswersWithTheNewSnapshot(t *testing.T) {
	ts, _ := newServer(t)
	r := call(t, ts, "POST", "/api/action", `{"type":"settings.update","settings":{"theme":"dark"}}`)
	if r.status != 200 || !strings.Contains(string(r.body["snapshot"]), `"theme":"dark"`) {
		t.Fatalf("%d %.200s", r.status, r.raw)
	}
	if r.body["open"] != nil {
		t.Fatal("no page should be opened for this action")
	}
}

func TestOnDemandReads(t *testing.T) {
	ts, _ := newServer(t)
	if r := call(t, ts, "GET", "/api/diff?id=lantern/api%23405", ""); r.status != 200 || !strings.Contains(r.raw, "pricing/tax.go") {
		t.Fatalf("diff: %d %.200s", r.status, r.raw)
	}
	if r := call(t, ts, "GET", "/api/code?id=lantern/api%23405", ""); r.status != 200 || !strings.Contains(r.raw, "pricing/tax.go") || r.text("note") == "" {
		t.Fatalf("the files: %d %.200s", r.status, r.raw)
	}
	if r := call(t, ts, "GET", "/api/code?id=lantern/api%23405&file=pricing/tax.go", ""); r.status != 200 || r.text("text") == "" {
		t.Fatalf("a file: %d %.200s", r.status, r.raw)
	}
	if r := call(t, ts, "GET", "/api/task?key=LAN-204", ""); r.status != 200 || r.body["ticket"] == nil || r.body["conversation"] == nil {
		t.Fatalf("task extras: %d %.200s", r.status, r.raw)
	}
	if r := call(t, ts, "GET", "/api/conversation?scope=general", ""); r.status != 200 || r.body["turns"] == nil {
		t.Fatalf("conversation: %d %.200s", r.status, r.raw)
	}
	if r := call(t, ts, "GET", "/api/note?project=checkout&note=guest-checkout-rules", ""); r.status != 200 || !strings.Contains(r.raw, "Guest checkout rules") {
		t.Fatalf("note: %d %.200s", r.status, r.raw)
	}
}

// A page on another site must not be able to read work data or act for the
// owner, even though the server listens without a login on this machine.
func TestRequestsFromOtherSitesAreTurnedAway(t *testing.T) {
	ts, src := newServer(t)
	merge := `{"type":"pr.merge","pr":"lantern/api#405"}`
	cases := []struct {
		name    string
		headers []string
		status  int
	}{
		{"a rebound host name", []string{"Host", "evil.example.test"}, 403},
		{"a foreign origin", []string{"Origin", "https://evil.example.test"}, 403},
		{"a cross-site fetch", []string{"Sec-Fetch-Site", "cross-site"}, 403},
		{"a form post", []string{"Content-Type", "application/x-www-form-urlencoded"}, 400},
		{"a plain-text post", []string{"Content-Type", "text/plain"}, 400},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if r := call(t, ts, "POST", "/api/action", merge, c.headers...); r.status != c.status {
				t.Fatalf("status = %d, want %d", r.status, c.status)
			}
		})
	}
	if r := call(t, ts, "GET", "/api/snapshot", "", "Host", "evil.example.test"); r.status != 403 || strings.Contains(r.raw, "LAN-204") {
		t.Fatalf("a rebound host read the snapshot: %d", r.status)
	}
	for _, p := range src.Facts().PullRequests {
		if p.ID == "lantern/api#405" && p.State != "approved" {
			t.Fatal("a turned-away request still merged the pull request")
		}
	}
	own := strings.TrimPrefix(ts.URL, "http://")
	if r := call(t, ts, "POST", "/api/action", merge, "Origin", "http://"+own, "Sec-Fetch-Site", "same-origin"); r.status != 200 {
		t.Fatalf("the app's own page was turned away: %d %s", r.status, r.raw)
	}
}

func TestLoopbackHost(t *testing.T) {
	for host, want := range map[string]bool{
		"127.0.0.1:7878": true, "localhost:7878": true, "[::1]:7878": true, "localhost": true, "app.localhost:1": true,
		"example.test": false, "127.0.0.1.example.test:80": false, "192.0.2.7:7878": false, "": false, "localhost.example.test": false,
	} {
		if got := loopbackHost(host); got != want {
			t.Errorf("loopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestStaticFilesCannotEscapeTheirFolder(t *testing.T) {
	ts, _ := newServer(t)
	for _, path := range []string{"/../go.mod", "/..%2f..%2fgo.mod", "/%2e%2e/%2e%2e/etc/hosts", "/static/../../go.mod"} {
		r := call(t, ts, "GET", path, "")
		if r.status == 200 && !strings.Contains(r.raw, "<title>app</title>") {
			t.Fatalf("%s answered with a file from outside: %.80s", path, r.raw)
		}
	}
	if r := call(t, ts, "GET", "/", ""); r.status != 200 || !strings.Contains(r.raw, "<title>app</title>") {
		t.Fatalf("index: %d", r.status)
	}
}

func TestEventStream(t *testing.T) {
	ts, src := newServer(t)
	res, err := http.Get(ts.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type = %q", ct)
	}
	if res.Header.Get("X-Accel-Buffering") != "no" || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("a proxy may buffer or cache the stream")
	}
	lines := make(chan string, 64)
	go func() {
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 1<<20), 8<<20)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	next := func(prefix string) string {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					t.Fatalf("the stream ended while waiting for %q", prefix)
				}
				if strings.HasPrefix(l, prefix) {
					return l
				}
			case <-deadline:
				t.Fatalf("nothing starting with %q arrived", prefix)
			}
		}
	}
	if got := next("retry:"); got != "retry: 5000" {
		t.Fatalf("retry hint = %q, want 5 seconds", got)
	}
	if first := next("data:"); !strings.Contains(first, `"theme":"system"`) {
		t.Fatal("the full snapshot should arrive on connect")
	}
	theme := "light"
	if _, err := src.Do(action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Theme: &theme}}); err != nil {
		t.Fatal(err)
	}
	if second := next("data:"); !strings.Contains(second, `"theme":"light"`) {
		t.Fatal("a change should reach a connected client without a request")
	}
}

// slowFirst is a source whose first reading takes until it is let go.
type slowFirst struct {
	*mock.Mock
	mu      sync.Mutex
	asked   int
	started chan struct{}
	release chan struct{}
}

func (s *slowFirst) Facts() model.Facts {
	s.mu.Lock()
	s.asked++
	n := s.asked
	s.mu.Unlock()
	if n == 1 {
		close(s.started)
		<-s.release
	}
	f := s.Mock.Facts()
	f.Settings.TrackerAbout = fmt.Sprintf("reading %d", n)
	return f
}

func TestAnOlderSnapshotNeverFollowsANewerOne(t *testing.T) {
	inner, err := mock.New(mock.Options{Later: func(time.Duration, func()) {}})
	if err != nil {
		t.Fatal(err)
	}
	src := &slowFirst{Mock: inner, started: make(chan struct{}), release: make(chan struct{})}
	s := New(src, fstest.MapFS{})
	c := make(chan []byte, 1)
	s.clients[c] = true

	done := make(chan struct{}, 2)
	go func() { s.push(true); done <- struct{}{} }()
	<-src.started
	go func() { s.push(true); done <- struct{}{} }()
	time.Sleep(50 * time.Millisecond) // the second push has every chance to overtake the first
	close(src.release)
	<-done
	<-done
	if last := string(<-c); !strings.Contains(last, `"trackerAbout":"reading 2"`) {
		t.Fatal("the client was left with the older snapshot")
	}
}

func TestTimingsOfTheSpecification(t *testing.T) {
	if CheckEvery != 10*time.Second || KeepAlive != 25*time.Second || RetryHint != 5*time.Second {
		t.Fatalf("check %v, keep-alive %v, retry %v", CheckEvery, KeepAlive, RetryHint)
	}
}
