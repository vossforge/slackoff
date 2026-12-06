// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/host"
)

const token = "a-token-for-the-tests"

// fake is a GitLab that answers from a table: "METHOD /path?query" or
// "METHOD /path" -> status and body. Every request is written down.
type fake struct {
	mu      sync.Mutex
	answers map[string]string
	status  map[string]int
	asked   []string
	bodies  map[string]string
}

func serve(t *testing.T, answers map[string]string) (*fake, Client) {
	t.Helper()
	f := &fake{answers: answers, status: map[string]int{}, bodies: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v4")
		graph := r.URL.Path == "/api/graphql"
		if !graph && r.Header.Get("PRIVATE-TOKEN") != token || graph && r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		key := r.Method + " " + path
		f.mu.Lock()
		f.asked = append(f.asked, key)
		f.bodies[key] = string(body)
		query := r.URL.Query()
		query.Del("per_page")
		query.Del("page")
		query.Del("order_by")
		answer, ok := f.answers[key+"?"+query.Encode()]
		if !ok {
			answer, ok = f.answers[key]
		}
		code := f.status[key]
		f.mu.Unlock()
		switch {
		case code != 0:
			w.WriteHeader(code)
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		}
		io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return f, Client{Base: srv.URL}
}

func (f *fake) did(what string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, a := range f.asked {
		if a == what {
			n++
		}
	}
	return n
}

func (f *fake) sent(t *testing.T, what string) map[string]any {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var out map[string]any
	if err := json.Unmarshal([]byte(f.bodies[what]), &out); err != nil {
		t.Fatalf("%s sent %q", what, f.bodies[what])
	}
	return out
}

const mr = "/projects/example-org/shop/merge_requests/12"

func listed(iid int, state, author string) string {
	return `{"iid":` + itoa(iid) + `,"title":"Round prices once","description":"Rounds at the end.","web_url":"https://gitlab.example.com/example-org/shop/-/merge_requests/` + itoa(iid) + `",
"state":"` + state + `","author":{"id":1,"username":"` + author + `"},"draft":false,"source_branch":"round-prices","target_branch":"main","sha":"abc123","has_conflicts":false,
"created_at":"2026-03-01T09:00:00.000Z","updated_at":"2026-03-01T11:00:00.000Z","references":{"full":"example-org/shop!` + itoa(iid) + `"},"reviewers":[{"id":7,"username":"sam-okoro"}]}`
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

const single = `{"iid":12,"sha":"abc123","web_url":"https://gitlab.example.com/example-org/shop/-/merge_requests/12","has_conflicts":true,"squash_on_merge":true,"force_remove_source_branch":true,
"diff_refs":{"base_sha":"base00","head_sha":"abc123","start_sha":"start0"},"head_pipeline":{"id":900,"project_id":44,"status":"failed"},"reviewers":[{"id":7,"username":"sam-okoro"}]}`

func reading(t *testing.T) (*fake, Client) { return readingWith(t, nil) }

// readingWith is reading, with some answers of the code host changed.
func readingWith(t *testing.T, changed map[string]string) (*fake, Client) {
	answers := map[string]string{
		"GET /merge_requests?scope=created_by_me&state=opened":                                        "[" + listed(12, "opened", "example-login") + "]",
		"GET /merge_requests?scope=created_by_me&state=merged&updated_after=2026-02-15T00%3A00%3A00Z": "[" + listed(9, "merged", "example-login") + "]",
		"GET /merge_requests?reviewer_username=example-login&scope=all&state=opened":                  "[" + listed(30, "opened", "rosa-lin") + "," + listed(31, "opened", "rosa-lin") + "]",
		"GET " + mr:                      single,
		"GET /projects/example-org/shop": `{"default_branch":"trunk"}`,
		"GET " + mr + "/reviewers": `[{"user":{"id":7,"username":"sam-okoro"},"state":"requested_changes","created_at":"2026-03-01T10:00:00.000Z"},
			{"user":{"id":8,"username":"rosa-lin"},"state":"unreviewed","created_at":"2026-03-01T10:30:00.000Z"},
			{"user":{"id":9,"username":"project_44_bot_a1"},"state":"approved","created_at":"2026-03-01T10:30:00.000Z"}]`,
		"GET " + mr + "/approvals": `{"approved":false,"approved_by":[{"user":{"id":10,"username":"kim-park"},"approved_at":"2026-03-01T10:40:00.000Z"}]}`,
		"GET /projects/44/pipelines/900/jobs": `[{"name":"lint","status":"success","web_url":"https://gitlab.example.com/example-org/shop/-/jobs/1"},
			{"name":"unit tests","status":"failed","failure_reason":"script_failure","web_url":"https://gitlab.example.com/example-org/shop/-/jobs/2"},
			{"name":"flaky","status":"failed","allow_failure":true},{"name":"deploy","status":"manual"}]`,
		"GET " + mr + "/discussions": `[
			{"id":"aaaaaaaa11111111","individual_note":false,"notes":[
				{"id":501,"type":"DiffNote","body":"Why round here?","author":{"username":"sam-okoro"},"created_at":"2026-03-01T10:00:00.000Z","resolvable":true,"resolved":false,
				 "position":{"head_sha":"abc123","old_path":"price.txt","new_path":"price.txt","old_line":null,"new_line":3}},
				{"id":502,"type":"DiffNote","body":"Still wondering.","author":{"username":"sam-okoro"},"created_at":"2026-03-01T10:20:00.000Z","resolvable":true,"resolved":false}]},
			{"id":"bbbbbbbb22222222","individual_note":false,"notes":[
				{"id":503,"type":"DiffNote","body":"Fine.","author":{"username":"sam-okoro"},"created_at":"2026-03-01T10:00:00.000Z","resolvable":true,"resolved":true,
				 "position":{"head_sha":"older0","old_path":"old.txt","new_path":"new.txt","old_line":8,"new_line":null}}]},
			{"id":"cccccccc33333333","individual_note":true,"notes":[{"id":504,"type":null,"body":"Thanks!","author":{"username":"kim-park"}}]},
			{"id":"dddddddd44444444","individual_note":false,"notes":[{"id":505,"type":"DiscussionNote","body":"In general…","author":{"username":"kim-park"},"resolvable":true}]}]`,
		"GET " + mr + "/commits": `[{"short_id":"abc12345","title":"Round prices once","author_name":"Example Owner","committed_date":"2026-03-01T10:50:00.000Z","web_url":"https://gitlab.example.com/example-org/shop/-/commit/abc12345"},
			{"short_id":"not a hash","title":"Odd"},
			{"short_id":"0123abcd","title":"Start\tthe rounding","author_name":"Example Owner","committed_date":"2026-03-01T09:10:00.000Z","web_url":"javascript:alert(1)"}]`,
		"GET /projects/example-org/shop/merge_requests/30":           `{"iid":30,"sha":"fff000"}`,
		"GET /projects/example-org/shop/merge_requests/30/reviewers": `[{"user":{"id":1,"username":"example-login"},"state":"unreviewed","created_at":"2026-03-01T07:00:00.000Z"}]`,
		"GET /projects/example-org/shop/merge_requests/30/approvals": `{}`,
		"GET /projects/example-org/shop/merge_requests/31":           `{"iid":31,"sha":"fff111"}`,
		"GET /projects/example-org/shop/merge_requests/31/reviewers": `[{"user":{"id":1,"username":"example-login"},"state":"reviewed","created_at":"2026-03-01T07:00:00.000Z"}]`,
		"GET /projects/example-org/shop/merge_requests/31/approvals": `{}`,
	}
	for k, v := range changed {
		answers[k] = v
	}
	return serve(t, answers)
}

// A merge request only an automation account approved is not approved, even
// when the rules count that approval; one a person approved too is.
func TestABotsApprovalIsNoPersonsApproval(t *testing.T) {
	const at = `"approved_at":"2026-03-01T10:40:00.000Z"`
	for _, c := range []struct {
		by   string
		want string
	}{
		{`[{"user":{"id":20,"username":"review-bot","bot":true},` + at + `}]`, ""},
		{`[{"user":{"id":21,"username":"project_44_bot_a1"},` + at + `}]`, ""},
		{`[{"user":{"id":20,"username":"review-bot","bot":true},` + at + `},{"user":{"id":10,"username":"kim-park"},` + at + `}]`, host.ReviewApproved},
	} {
		_, cl := readingWith(t, map[string]string{"GET /projects/example-org/shop/merge_requests/30/approvals": `{"approved":true,"approvals_left":0,"approved_by":` + c.by + `}`})
		got, err := cl.Pulls(context.Background(), token, "example-login", time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Asked) == 0 || got.Asked[0].Number != 30 {
			t.Fatalf("asked %+v", got.Asked)
		}
		p := got.Asked[0]
		if p.Decision != c.want {
			t.Errorf("approved by %s: decision %q, want %q", c.by, p.Decision, c.want)
		}
		bots := 0
		for _, r := range p.Reviews {
			if r.Bot && r.State == host.ReviewApproved {
				bots++
			}
		}
		if bots != 1 {
			t.Errorf("approved by %s: the bot's approval is kept as a bot's: %+v", c.by, p.Reviews)
		}
	}
}

func TestOneReadingTellsEverythingAboutAMergeRequest(t *testing.T) {
	f, c := reading(t)
	got, err := c.Pulls(context.Background(), token, "example-login", time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Mine) != 1 || len(got.Merged) != 1 || !got.Merged[0].Merged || got.Merged[0].Number != 9 {
		t.Fatalf("mine %d, merged %+v", len(got.Mine), got.Merged)
	}
	p := got.Mine[0]
	if p.Repo != "example-org/shop" || p.Number != 12 || p.Head != "round-prices" || p.Base != "main" || p.DefaultBranch != "trunk" ||
		p.HeadCommit != "abc123" || p.BaseCommit != "base00" || p.StartCommit != "start0" || !p.Conflict || p.Link == "" {
		t.Errorf("the merge request: %+v", p)
	}
	if p.Decision != host.ReviewChanges || len(p.Asked) != 1 || p.Asked[0].Login != "rosa-lin" || len(p.Reviews) != 3 {
		t.Errorf("who said what: decision %q, asked %+v, reviews %+v", p.Decision, p.Asked, p.Reviews)
	}
	for _, r := range p.Reviews {
		if r.Bot != (r.Login == "project_44_bot_a1") || r.Login == "kim-park" && r.State != host.ReviewApproved {
			t.Errorf("a review: %+v", r)
		}
	}
	if p.CI != host.CheckFail || len(p.Checks) != 4 || p.Checks[1].State != host.CheckFail || p.Checks[1].Detail != "script failure" ||
		p.Checks[2].State != host.CheckSkipped || p.Checks[3].State != host.CheckSkipped {
		t.Errorf("the pipeline: %q %+v", p.CI, p.Checks)
	}
	if len(p.Threads) != 2 {
		t.Fatalf("only conversations on the code count: %+v", p.Threads)
	}
	if th := p.Threads[0]; th.ID != "aaaaaaaa11111111" || th.Resolved || th.File != "price.txt" || th.Line != 3 || th.Old || th.Last != "sam-okoro" ||
		th.Text != "Still wondering." || !strings.HasSuffix(th.Link, "#note_502") || th.Outdated {
		t.Errorf("the open conversation: %+v", th)
	}
	if s := p.Threads[0].Said; len(s) != 2 || s[0].Text != "Why round here?" || s[1].Text != "Still wondering." || s[0].Login != "sam-okoro" || !strings.HasSuffix(s[0].Link, "#note_501") || s[0].At.IsZero() {
		t.Errorf("what was said in the open conversation: %+v", s)
	}
	if th := p.Threads[1]; !th.Resolved || !th.Old || th.File != "old.txt" || th.Line != 8 || !th.Outdated {
		t.Errorf("the settled conversation: %+v", th)
	}
	if h := p.History; p.HistoryCount != 2 || len(h) != 2 || h[0].Hash != "abc12345" || h[0].Author != "Example Owner" || h[0].Time.IsZero() ||
		!strings.HasSuffix(h[0].Link, "/commit/abc12345") || h[1].Title != "Start the rounding" || h[1].Link != "" {
		t.Errorf("the commits, newest first: %d %+v", p.HistoryCount, h)
	}
	if f.did("GET /projects/example-org/shop/merge_requests/30/commits") != 0 {
		t.Error("the commits of somebody else's merge request were read")
	}
	if len(got.Asked) != 1 || got.Asked[0].Number != 30 || got.Asked[0].Asked[0].Since.IsZero() {
		t.Errorf("a review already given is still asked for: %+v", got.Asked)
	}
	if f.did("GET /projects/example-org/shop/merge_requests/30/discussions") != 0 {
		t.Error("the conversations of somebody else's merge request were read")
	}
}

func TestAReadingFailsAsAWholeAndSaysWhy(t *testing.T) {
	f, c := reading(t)
	f.status["GET "+mr+"/discussions"] = http.StatusBadGateway
	if _, err := c.Pulls(context.Background(), token, "example-login", time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)); !errors.Is(err, host.ErrUnreachable) {
		t.Errorf("half a reading was returned: %v", err)
	}
	f.status["GET /merge_requests"] = http.StatusForbidden
	if _, err := c.Pulls(context.Background(), token, "example-login", time.Now()); !errors.Is(err, host.ErrRefused) {
		t.Errorf("a token that may not read: %v", err)
	}
	if _, err := c.Pulls(context.Background(), "another", "example-login", time.Now()); !errors.Is(err, host.ErrRejected) {
		t.Errorf("a token GitLab does not know: %v", err)
	}
}

func TestWhoATokenBelongsTo(t *testing.T) {
	_, c := serve(t, map[string]string{"GET /user": `{"id":1,"username":"example-login"}`, "GET /personal_access_tokens/self": `{"expires_at":"2027-01-31","scopes":["api"]}`})
	got, err := c.Whoami(context.Background(), token)
	if err != nil || got.Login != "example-login" || got.Expires == nil || got.Expires.Format("2006-01-02") != "2027-01-31" {
		t.Errorf("%+v, %v", got, err)
	}
	if _, err := c.Whoami(context.Background(), "wrong"); !errors.Is(err, host.ErrRejected) {
		t.Errorf("a wrong token: %v", err)
	}
	_, c = serve(t, map[string]string{"GET /user": `{"id":1,"username":"example-login"}`})
	if got, err := c.Whoami(context.Background(), token); err != nil || got.Expires != nil {
		t.Errorf("a token that does not say when it ends: %+v, %v", got, err)
	}
}

func TestTheAddressOfAGitLab(t *testing.T) {
	for typed, want := range map[string]string{"": Address, " gitlab.example.com/ ": "https://gitlab.example.com", "https://GitLab.Example.com/git/": "https://gitlab.example.com/git",
		"http://localhost:8080": "http://localhost:8080", "http://127.0.0.1:8080": "http://127.0.0.1:8080"} {
		if got, err := CleanAddress(typed); err != nil || got != want {
			t.Errorf("%q -> %q, %v; want %q", typed, got, err, want)
		}
	}
	for _, typed := range []string{"http://gitlab.example.com", "https://name:word@" + "gitlab.example.com", "ftp://gitlab.example.com", "https://gitlab.example.com/?next=x", "https://"} {
		if got, err := CleanAddress(typed); err == nil {
			t.Errorf("%q was accepted as %q", typed, got)
		}
	}
	if Host("https://GitLab.Example.com:8443/git") != "gitlab.example.com" || Host("") != "gitlab.com" {
		t.Error("the host of an address")
	}
}

const twoFiles = `[{"old_path":"price.txt","new_path":"price.txt","a_mode":"100644","b_mode":"100644","diff":"@@ -1,3 +1,4 @@\n one\n-two\n+2\n+2b\n three\n","new_file":false,"renamed_file":false,"deleted_file":false},
{"old_path":"note.txt","new_path":"note.txt","a_mode":"0","b_mode":"100644","diff":"@@ -0,0 +1 @@\n+hello","new_file":true,"renamed_file":false,"deleted_file":false},
{"old_path":"a.png","new_path":"b.png","diff":"","new_file":false,"renamed_file":true,"deleted_file":false}]`

func TestTheChangesBecomeOneDiff(t *testing.T) {
	_, c := serve(t, map[string]string{"GET " + mr + "/diffs": twoFiles})
	got, err := c.Diff(context.Background(), token, "example-org/shop", 12)
	want := "diff --git a/price.txt b/price.txt\n--- a/price.txt\n+++ b/price.txt\n@@ -1,3 +1,4 @@\n one\n-two\n+2\n+2b\n three\n" +
		"diff --git a/note.txt b/note.txt\nnew file mode 100644\n--- /dev/null\n+++ b/note.txt\n@@ -0,0 +1 @@\n+hello\n" +
		"diff --git a/a.png b/b.png\nrename from a.png\nrename to b.png\n"
	if err != nil || got != want {
		t.Errorf("%v\n%s", err, got)
	}
}
