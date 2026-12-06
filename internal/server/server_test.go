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

func TestSnapshotListsTheTasksNewestFirst(t *testing.T) {
	ts, _ := newServer(t)
	r := call(t, ts, "GET", "/api/snapshot", "")
	var tasks []struct{ Key string }
	var d struct {
		Tasks map[string]struct{ Latest *time.Time } `json:"tasks"`
	}
	if json.Unmarshal(r.body["tasks"], &tasks) != nil || json.Unmarshal(r.body["derived"], &d) != nil || len(tasks) < 2 {
		t.Fatalf("snapshot = %.300s", r.raw)
	}
	for i := 1; i < len(tasks); i++ {
		a, b := d.Tasks[tasks[i-1].Key].Latest, d.Tasks[tasks[i].Key].Latest
		if a == nil || b == nil {
			t.Fatalf("every demo task has a time, %s or %s has none", tasks[i-1].Key, tasks[i].Key)
		}
		if b.After(*a) || b.Equal(*a) && tasks[i].Key < tasks[i-1].Key {
			t.Fatalf("%s (%v) comes before %s (%v)", tasks[i-1].Key, a, tasks[i].Key, b)
		}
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

// A private proxy such as tailscale serve keeps the name the browser asked
// for: the app answers to it only when it is on the list, and only at its port
// when the list names one. The Origin and Sec-Fetch-Site checks still apply.
func TestAllowedHosts(t *testing.T) {
	src, err := mock.New(mock.Options{Later: func(time.Duration, func()) {}})
	if err != nil {
		t.Fatal(err)
	}
	static := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>app</title>")}}
	srv := New(src, static)
	if err := srv.AllowHosts([]string{"home-server.example-tailnet.ts.net:8449", "Other-Box.example.test"}); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	const name = "home-server.example-tailnet.ts.net"
	cases := []struct {
		why     string
		headers []string
		status  int
	}{
		{"the allowed name at its port, from its own page", []string{"Host", name + ":8449", "Origin", "https://" + name + ":8449", "Sec-Fetch-Site", "same-origin"}, 200},
		{"the allowed name in another case", []string{"Host", "Home-Server.Example-Tailnet.ts.net:8449"}, 200},
		{"the allowed name from a foreign page", []string{"Host", name + ":8449", "Origin", "https://evil.example"}, 403},
		{"the allowed name, cross-site", []string{"Host", name + ":8449", "Sec-Fetch-Site", "cross-site"}, 403},
		{"the allowed name at another port", []string{"Host", name + ":8448"}, 403},
		{"the allowed name with no port", []string{"Host", name}, 403},
		{"a name at any port", []string{"Host", "other-box.example.test:8048"}, 200},
		{"a name with no port", []string{"Host", "other-box.example.test"}, 200},
		{"a name not on the list", []string{"Host", "another.example-tailnet.ts.net:8449"}, 403},
		{"a longer name ending in an allowed one", []string{"Host", "evil." + name + ":8449"}, 403},
		{"an allowed name inside a longer one", []string{"Host", name + ".evil.example:8449"}, 403},
		{"loopback, still", []string{"Host", "127.0.0.1:7878"}, 200},
	}
	for _, c := range cases {
		t.Run(c.why, func(t *testing.T) {
			if r := call(t, ts, "GET", "/api/health", "", c.headers...); r.status != c.status {
				t.Fatalf("status = %d, want %d: %s", r.status, c.status, r.raw)
			}
		})
	}
}

func TestOnlyLoopbackWithoutAllowedHosts(t *testing.T) {
	ts, _ := newServer(t)
	if r := call(t, ts, "GET", "/api/health", "", "Host", "localhost:7878"); r.status != 200 {
		t.Fatalf("loopback was turned away: %d", r.status)
	}
	if r := call(t, ts, "GET", "/api/health", "", "Host", "home-server.example-tailnet.ts.net:8449"); r.status != 403 {
		t.Fatalf("a name nobody allowed was let in: %d", r.status)
	}
}

func TestAllowHostsTurnsAwayWhatIsNotAName(t *testing.T) {
	for _, bad := range []string{"", "*.ts.net", ".ts.net", "https://home-server.example-tailnet.ts.net", "home-server.example-tailnet.ts.net/", "name:0", "name:65536", "name:08449", "name:", "-name.example", "na me.example", "name..example"} {
		if err := New(mustMock(t), fstest.MapFS{}).AllowHosts([]string{bad}); err == nil {
			t.Errorf("AllowHosts(%q) took it", bad)
		}
	}
}

func mustMock(t *testing.T) *mock.Mock {
	t.Helper()
	src, err := mock.New(mock.Options{Later: func(time.Duration, func()) {}})
	if err != nil {
		t.Fatal(err)
	}
	return src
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

// The demo shows the team lead's view from the start, and the snapshot says
// so; turned off, it is not there until turned on again. With the owner's
// own data it starts off (the live tests).
func TestTheDemoShowsTheTeamViewUntilTurnedOff(t *testing.T) {
	ts, _ := newServer(t)
	if r := call(t, ts, "GET", "/api/snapshot", ""); !strings.Contains(r.raw, `"team":{"on":true`) {
		t.Fatalf("the snapshot does not say it is on: %.300s", r.raw)
	}
	if r := call(t, ts, "GET", "/api/team", ""); r.status != 200 || !strings.Contains(r.raw, `"login":"tomas-lind"`) {
		t.Fatalf("demo: %d %.200s", r.status, r.raw)
	}
	call(t, ts, "POST", "/api/action", `{"type":"settings.update","settings":{"teamOn":false}}`)
	if r := call(t, ts, "GET", "/api/team", ""); r.status != 404 || r.text("error") != "not_found" {
		t.Fatalf("off: %d %.200s", r.status, r.raw)
	}
	if r := call(t, ts, "POST", "/api/action", `{"type":"settings.update","settings":{"teamOn":true,"teamStuckDays":4}}`); r.status != 200 {
		t.Fatalf("turning it on: %d %.200s", r.status, r.raw)
	}
	r := call(t, ts, "GET", "/api/team", "")
	if r.status != 200 || !strings.Contains(r.raw, `"login":"tomas-lind"`) || !strings.Contains(r.raw, `"stuckDays":4`) ||
		strings.Contains(r.raw, "score") || strings.Contains(r.raw, "rank") {
		t.Fatalf("on: %d %.300s", r.status, r.raw)
	}
}

// A document the overview names that is also one of the project's notes is
// listed once, as the note.
func TestTheSnapshotListsEachDocumentOnce(t *testing.T) {
	ts, _ := newServer(t)
	var snap struct {
		Projects []struct {
			Notes []struct{ Title string } `json:"notes"`
			Brief *struct {
				Documents []struct{ Label string } `json:"documents"`
			} `json:"brief"`
		} `json:"projects"`
	}
	if err := json.Unmarshal([]byte(call(t, ts, "GET", "/api/snapshot", "").raw), &snap); err != nil {
		t.Fatal(err)
	}
	notes := 0
	for _, p := range snap.Projects {
		if p.Brief == nil {
			continue
		}
		for _, n := range p.Notes {
			notes++
			for _, d := range p.Brief.Documents {
				if strings.EqualFold(d.Label, n.Title) {
					t.Errorf("%q is listed twice", n.Title)
				}
			}
		}
	}
	if notes == 0 {
		t.Fatal("the demo has no notes to check")
	}
}

func TestAChatMessageIsOpenedWithTheMessagesAroundIt(t *testing.T) {
	ts, _ := newServer(t)
	r := call(t, ts, "GET", "/api/chat?id=c4", "")
	if r.status != 200 || !strings.Contains(r.raw, `"this":true`) || !strings.Contains(r.raw, "Rotating it now") {
		t.Fatalf("opened: %d %.300s", r.status, r.raw)
	}
	if r := call(t, ts, "GET", "/api/chat?id=nope&fresh=1", ""); r.status != 404 || r.text("error") != "not_found" {
		t.Errorf("an unknown message: %d %.200s", r.status, r.raw)
	}
}
