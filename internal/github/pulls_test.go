// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/host"
)

// An invented answer in the form GitHub gives: one pull request of the
// owner with everything on it, one merged, one the owner is asked about.
const pullsAnswer = `{"data":{
 "mine":{"nodes":[
  {"number":12,"title":"Round prices once","url":"https://github.com/example-org/shop/pull/12","body":"Rounds at the end.","isDraft":false,"merged":false,
   "createdAt":"2026-03-01T09:00:00Z","updatedAt":"2026-03-03T10:00:00Z","baseRefName":"main","headRefName":"agent/t-1-round-prices","headRefOid":"abc123","mergeable":"CONFLICTING",
   "author":{"login":"example-login"},"repository":{"nameWithOwner":"example-org/shop","defaultBranchRef":{"name":"main"}},
   "reviewDecision":"CHANGES_REQUESTED",
   "named":{"nodes":[{"commit":{"messageHeadline":"KITE-12 round once"}},{"commit":{"messageHeadline":"tidy"}}]},
   "history":{"totalCount":42,"nodes":[
     {"commit":{"abbreviatedOid":"0123abc","messageHeadline":"KITE-12 round once","committedDate":"2026-03-01T09:00:00Z","url":"https://github.com/example-org/shop/commit/0123abcdef","author":{"name":"Example Owner","user":null}}},
     {"commit":{"abbreviatedOid":"zz","messageHeadline":"broken"}},
     {"commit":{"abbreviatedOid":"4567def","messageHeadline":"tidy","committedDate":"2026-03-01T10:00:00Z","url":"https://github.com/example-org/shop/commit/4567defabc","author":{"name":"Someone","user":{"login":"example-login"}}}}]},
   "timelineItems":{"nodes":[
     {"createdAt":"2026-03-01T10:00:00Z","requestedReviewer":{"login":"rosa-lin"}},
     {"createdAt":"2026-03-02T10:00:00Z","requestedReviewer":{"login":"rosa-lin"}},
     {"createdAt":"2026-03-01T11:00:00Z","requestedReviewer":{"login":"sam-okoro"}},
     {"createdAt":"2026-03-01T12:00:00Z","requestedReviewer":null}]},
   "reviewRequests":{"nodes":[
     {"requestedReviewer":{"__typename":"User","login":"rosa-lin"}},
     {"requestedReviewer":{"__typename":"Team","name":"Payments"}},
     {"requestedReviewer":null}]},
   "latestReviews":{"nodes":[
     {"state":"CHANGES_REQUESTED","submittedAt":"2026-03-02T08:00:00Z","body":"Two things first.","url":"https://github.com/example-org/shop/pull/12#pullrequestreview-1","author":{"__typename":"User","login":"sam-okoro"}},
     {"state":"COMMENTED","submittedAt":"2026-03-02T09:00:00Z","author":{"__typename":"Bot","login":"lint-helper"}},
     {"state":"DISMISSED","submittedAt":"2026-03-02T09:30:00Z","author":{"__typename":"User","login":"kim-park"}}]},
   "commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE","contexts":{"nodes":[
     {"__typename":"CheckRun","name":"unit tests","status":"COMPLETED","conclusion":"FAILURE","detailsUrl":"https://ci.example.com/runs/1","title":"2 tests failed"},
     {"__typename":"CheckRun","name":"lint","status":"IN_PROGRESS","conclusion":null,"detailsUrl":"javascript:alert(1)"},
     {"__typename":"CheckRun","name":"docs","status":"COMPLETED","conclusion":"SKIPPED"},
     {"__typename":"StatusContext","context":"coverage","state":"SUCCESS","targetUrl":"https://ci.example.com/coverage"},
     {"__typename":"Something"}]}}}}]},
   "reviewThreads":{"nodes":[
     {"id":"T1","isResolved":false,"isOutdated":false,"path":"price.go","line":14,"originalLine":14,"diffSide":"RIGHT",
      "opener":{"nodes":[{"author":{"__typename":"User","login":"sam-okoro"}}]},
      "said":{"nodes":[{"author":{"__typename":"User","login":"sam-okoro"},"body":"Round it once?","createdAt":"2026-03-02T07:00:00Z","url":"https://github.com/example-org/shop/pull/12#discussion_r0",
        "diffHunk":"@@ -10,4 +10,5 @@ func total()\n \tsum := 0\n-\tsum = round(sum)\n+\tfor _, x := range xs {\n+\t\tsum += round(x)   \n+\t}"},
       {"author":{"__typename":"Bot","login":"lint-helper"},"body":"noise","createdAt":"2026-03-02T07:30:00Z","url":"https://github.com/example-org/shop/pull/12#discussion_r9"}]},
      "latest":{"nodes":[{"author":{"__typename":"User","login":"sam-okoro"},"body":"Why round here?","createdAt":"2026-03-02T08:00:00Z","url":"https://github.com/example-org/shop/pull/12#discussion_r1"}]}},
     {"id":"T2","isResolved":true,"isOutdated":true,"path":"price.go","line":null,"originalLine":9,"diffSide":"LEFT",
      "opener":{"nodes":[{"author":{"__typename":"Bot","login":"lint-helper"}}]},
      "latest":{"nodes":[{"author":{"__typename":"User","login":"example-login"},"body":"Done.","createdAt":"2026-03-02T09:00:00Z","url":"http://insecure.example.com/x"}]}},
     {"id":"T3","isResolved":false,"latest":{"nodes":[]}}]}},
  {},
  {"number":13,"title":"No repository","repository":{"nameWithOwner":"../../etc"}}]},
 "merged":{"nodes":[
  {"number":9,"title":"Fix a typo","url":"https://github.com/example-org/shop/pull/9","isDraft":false,"merged":true,"baseRefName":"main","headRefName":"typo","headRefOid":"def456","mergeable":"UNKNOWN",
   "author":{"login":"example-login"},"repository":{"nameWithOwner":"example-org/shop","defaultBranchRef":null}}]},
 "asked":{"nodes":[
  {"number":30,"title":"Add gift cards","url":"https://github.com/example-org/shop/pull/30","isDraft":false,"merged":false,"baseRefName":"main","headRefName":"gift-cards","headRefOid":"fff000","mergeable":"MERGEABLE",
   "author":{"login":"rosa-lin"},"repository":{"nameWithOwner":"example-org/shop","defaultBranchRef":{"name":"main"}},
   "timelineItems":{"nodes":[{"createdAt":"2026-03-03T07:00:00Z","requestedReviewer":{"login":"example-login"}}]},
   "reviewRequests":{"nodes":[{"requestedReviewer":{"__typename":"User","login":"example-login"}}]}},
  {"number":31,"title":"Rename the cart","url":"https://github.com/example-org/shop/pull/31","isDraft":false,"merged":false,"baseRefName":"main","headRefName":"rename-cart","headRefOid":"fff001","mergeable":"MERGEABLE",
   "author":{"login":"sam-okoro"},"repository":{"nameWithOwner":"example-org/shop","defaultBranchRef":{"name":"main"}},
   "reviewRequests":{"nodes":[{"requestedReviewer":{"__typename":"Team","name":"Shop core"}},{"requestedReviewer":{"__typename":"User","login":"kim-park"}}]}}]}
},"errors":[{"type":"FORBIDDEN","path":["mine","nodes",0,"commits"],"message":"Resource not accessible"}]}`

func TestPullsAsksOnceAndReadsTheAnswer(t *testing.T) {
	asked := 0
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.Method != http.MethodPost || r.URL.Path != "/graphql" || r.URL.RawQuery != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Error("the token was not sent as a bearer token")
		}
		var q struct {
			Query     string            `json:"query"`
			Variables map[string]string `json:"variables"`
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &q); err != nil {
			t.Fatalf("the question is not JSON: %v", err)
		}
		if strings.Contains(string(body), testToken) {
			t.Error("the token is in the question itself")
		}
		if strings.Contains(q.Query, "mutation") || strings.Contains(q.Query, "MAX_") {
			t.Errorf("the question must only read, with its limits filled in: %s", q.Query)
		}
		if q.Variables["mine"] != "is:pr is:open archived:false sort:updated-desc author:example-login" ||
			q.Variables["asked"] != "is:pr is:open archived:false sort:updated-desc review-requested:example-login" ||
			q.Variables["merged"] != "is:pr is:merged sort:updated-desc author:example-login merged:>=2026-02-20" {
			t.Errorf("asked for %v", q.Variables)
		}
		w.Write([]byte(pullsAnswer))
	})
	got, err := c.Pulls(context.Background(), testToken, "example-login", time.Date(2026, 2, 20, 15, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if asked != 1 {
		t.Errorf("GitHub was asked %d times", asked)
	}
	if len(got.Mine) != 1 || len(got.Merged) != 1 || len(got.Asked) != 2 || got.AskedMissing {
		t.Fatalf("read %d of the owner's, %d merged, %d asked", len(got.Mine), len(got.Merged), len(got.Asked))
	}

	p := got.Mine[0]
	if p.Repo != "example-org/shop" || p.Number != 12 || p.Author != "example-login" || p.Head != "agent/t-1-round-prices" || p.Base != "main" || p.DefaultBranch != "main" || p.HeadCommit != "abc123" {
		t.Errorf("the pull request: %+v", p)
	}
	if h := p.History; p.HistoryCount != 42 || len(h) != 2 || h[0].Hash != "4567def" || h[0].Author != "example-login" || h[1].Author != "Example Owner" ||
		h[0].Link != "https://github.com/example-org/shop/commit/4567defabc" || h[1].Title != "KITE-12 round once" || h[1].Time.IsZero() {
		t.Errorf("the latest commits, newest first: %d %+v", p.HistoryCount, h)
	}
	if !slices.Equal(p.Commits, []string{"KITE-12 round once", "tidy"}) {
		t.Errorf("its commit messages, where a ticket may be named: %q", p.Commits)
	}
	if !p.Conflict || p.Decision != ReviewChanges || p.CI != CheckFail || p.Draft || p.Merged {
		t.Errorf("its state: conflict %v, decision %q, checks %q", p.Conflict, p.Decision, p.CI)
	}
	wantAsked := []Asked{{Login: "rosa-lin", Since: time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)}, {Login: "Payments"}}
	if len(p.Asked) != 2 || p.Asked[0] != wantAsked[0] || p.Asked[1] != wantAsked[1] {
		t.Errorf("who is asked: %+v", p.Asked)
	}
	if len(p.Reviews) != 2 || p.Reviews[0].Login != "sam-okoro" || p.Reviews[0].State != ReviewChanges || p.Reviews[0].Bot || !p.Reviews[1].Bot {
		t.Errorf("reviews (a dismissed one is none): %+v", p.Reviews)
	}
	wantChecks := []Check{
		{Name: "unit tests", State: CheckFail, Link: "https://ci.example.com/runs/1", Detail: "2 tests failed"},
		{Name: "lint", State: CheckRunning}, // an address that is not a web address is dropped
		{Name: "docs", State: CheckSkipped},
		{Name: "coverage", State: CheckOk, Link: "https://ci.example.com/coverage"},
	}
	if len(p.Checks) != len(wantChecks) {
		t.Fatalf("checks: %+v", p.Checks)
	}
	for i, want := range wantChecks {
		if p.Checks[i] != want {
			t.Errorf("check %d = %+v, want %+v", i, p.Checks[i], want)
		}
	}
	if len(p.Threads) != 2 {
		t.Fatalf("threads (one without a comment is none): %+v", p.Threads)
	}
	open, closed := p.Threads[0], p.Threads[1]
	if open.ID != "T1" || open.Resolved || open.File != "price.go" || open.Line != 14 || open.Old || open.Last != "sam-okoro" || open.Bot || open.Text != "Why round here?" || !strings.HasPrefix(open.Link, "https://github.com/") {
		t.Errorf("the open thread: %+v", open)
	}
	if open.Code != "-\tsum = round(sum)\n+\tfor _, x := range xs {\n+\t\tsum += round(x)\n+\t}" {
		t.Errorf("the code above the thread: %q", open.Code)
	}
	if len(open.Said) != 2 || open.Said[0].Login != "sam-okoro" || open.Said[0].Text != "Round it once?" || !strings.HasSuffix(open.Said[0].Link, "#discussion_r0") || !open.Said[1].Bot {
		t.Errorf("what was said in the thread: %+v", open.Said)
	}
	if r := p.Reviews[0]; r.Text != "Two things first." || !strings.HasSuffix(r.Link, "#pullrequestreview-1") {
		t.Errorf("the review's words: %+v", r)
	}
	if !closed.Resolved || !closed.Outdated || closed.Line != 9 || !closed.Old || !closed.Bot || closed.Last != "example-login" || closed.Link != "" {
		t.Errorf("the closed thread: %+v", closed)
	}

	if p.ChecksHidden {
		t.Error("checks whose overall result arrived are called hidden")
	}

	if m := got.Merged[0]; !m.Merged || m.Number != 9 || m.DefaultBranch != "" {
		t.Errorf("the merged one: %+v", m)
	}
	a := got.Asked[0]
	if a.Author != "rosa-lin" || a.Number != 30 || len(a.Asked) != 1 || a.Asked[0].Login != "example-login" || !a.Asked[0].Since.Equal(time.Date(2026, 3, 3, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("the one the owner is asked about: %+v", a)
	}
	if a.ForTeam || !got.Asked[1].ForTeam || got.Asked[1].Number != 31 {
		t.Errorf("asked in person, then asked of a team the owner is in: %+v", got.Asked)
	}
}

// The reviews asked of the owner that GitHub refused to read are said to be
// missing, not shown as none.
func TestReviewsAskedThatWereNotReadAreSaidToBeMissing(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{"mine":{"nodes":[]},"merged":{"nodes":[]},"asked":null},"errors":[{"path":["asked"],"message":"Something went wrong"}]}`))
	})
	got, err := c.Pulls(context.Background(), testToken, "example-login", time.Now())
	if err != nil || !got.AskedMissing || len(got.Asked) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestChecksTheTokenMayNotReadAreNotCalledNone(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{"mine":{"nodes":[
		 {"number":1,"title":"One","repository":{"nameWithOwner":"example-org/shop"},"commits":{"nodes":[null]}},
		 {"number":2,"title":"Two","repository":{"nameWithOwner":"example-org/shop"},"commits":{"nodes":[{"commit":{"statusCheckRollup":null}}]}},
		 {"number":3,"title":"Three","repository":{"nameWithOwner":"example-org/shop"},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE","contexts":{"nodes":[null,null]}}}}]}}]},
		 "merged":{"nodes":[]},"asked":{"nodes":[]}},
		 "errors":[{"type":"FORBIDDEN","path":["mine","nodes",0,"commits","nodes",0,"commit","statusCheckRollup"],"message":"Resource not accessible by personal access token"},
		           {"type":"FORBIDDEN","path":["mine","nodes",2,"commits","nodes",0,"commit","statusCheckRollup","contexts","nodes",0]},
		           {"type":"FORBIDDEN","path":["mine","nodes",9,"commits"]},{"path":["asked"]},{}]}`))
	})
	got, err := c.Pulls(context.Background(), testToken, "example-login", time.Now())
	if err != nil || len(got.Mine) != 3 {
		t.Fatalf("read %d, %v", len(got.Mine), err)
	}
	if one := got.Mine[0]; !one.ChecksHidden || one.CI != "" {
		t.Errorf("refused checks: %+v", one)
	}
	if two := got.Mine[1]; two.ChecksHidden || two.CI != "" {
		t.Errorf("no checks at all: %+v", two)
	}
	if three := got.Mine[2]; three.ChecksHidden || three.CI != CheckFail || len(three.Checks) != 0 {
		t.Errorf("only the overall result arrived: %+v", three)
	}
}

func TestPullsRefusalsAndFailures(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"wrong token", 401, `{"message":"Bad credentials"}`, ErrRejected},
		{"may not read", 403, `{}`, ErrRefused},
		{"server trouble", 502, `oops`, ErrUnreachable},
		{"not JSON", 200, `<html>`, ErrUnreachable},
		{"no data at all", 200, `{"data":null,"errors":[{"type":"FORBIDDEN"}]}`, ErrRefused},
		{"no list of the owner's", 200, `{"data":{"mine":null,"merged":{"nodes":[]},"asked":{"nodes":[]}}}`, ErrRefused},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := serve(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.status)
				w.Write([]byte(c.body))
			})
			_, err := client.Pulls(context.Background(), testToken, "example-login", time.Now())
			if !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("a login that cannot be one asks nothing", func(t *testing.T) {
		client := serve(t, func(w http.ResponseWriter, r *http.Request) { t.Error("GitHub was asked") })
		if _, err := client.Pulls(context.Background(), testToken, "a b\" OR 1", time.Now()); err == nil {
			t.Error("no error")
		}
	})
}

func TestDiff(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/repos/example-org/shop/pulls/12" || r.URL.RawQuery != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		if got := r.Header.Get("Accept"); got != "application/vnd.github.diff" {
			t.Errorf("asked for %q", got)
		}
		w.Write([]byte("diff --git a/price.go b/price.go\n"))
	})
	text, err := c.Diff(context.Background(), testToken, "example-org/shop", 12)
	if err != nil || !strings.HasPrefix(text, "diff --git") {
		t.Errorf("diff = %q, %v", text, err)
	}

	never := serve(t, func(w http.ResponseWriter, r *http.Request) { t.Errorf("GitHub was asked for %s", r.URL) })
	for _, repo := range []string{"", "shop", "example-org/../other", "example-org/shop/pulls/1?x=", "example org/shop", "example-org/.."} {
		if _, err := never.Diff(context.Background(), testToken, repo, 12); err == nil {
			t.Errorf("%q was taken for a repository", repo)
		}
	}
	if _, err := never.Diff(context.Background(), testToken, "example-org/shop", 0); err == nil {
		t.Error("a pull request without a number was asked for")
	}
}

func TestTheTokenDoesNotFollowARedirect(t *testing.T) {
	elsewhere := serve(t, func(w http.ResponseWriter, r *http.Request) { t.Error("the request went on to another address") })
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.Base+"/user", http.StatusFound)
	})
	if _, err := c.Whoami(context.Background(), testToken); !errors.Is(err, ErrUnreachable) {
		t.Errorf("err = %v", err)
	}
}

func TestRemarks(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/repos/example-org/shop/pulls/comments" || r.URL.RawQuery != "sort=created&direction=desc&per_page=100" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		w.Write([]byte(`[
			{"body":"Why a float here?","path":"price.go","created_at":"2026-03-01T10:00:00Z","user":{"login":"example-login","type":"User"}},
			{"body":"Coverage went down.","path":"price.go","created_at":"2026-03-01T09:00:00Z","user":{"login":"coverage[bot]","type":"Bot"}},
			{"body":"  ","path":"price.go","created_at":"2026-03-01T08:00:00Z","user":{"login":"somebody","type":"User"}},
			{"body":"A test first.","path":"price_test.go","created_at":"2026-03-01T07:00:00Z","user":null},
			{"body":"A test first.","path":"price_test.go","created_at":"2026-03-01T06:00:00Z","user":{"login":"somebody","type":"User"}}]`))
	})
	// More than one question may bring is not asked for.
	said, err := c.Remarks(context.Background(), testToken, "example-org/shop", 500)
	if err != nil || len(said) != 2 {
		t.Fatalf("remarks = %+v, %v; want the two that people wrote", said, err)
	}
	if s := said[0]; s.Login != "example-login" || s.File != "price.go" || s.Text != "Why a float here?" || s.At.Hour() != 10 {
		t.Errorf("the first remark: %+v", s)
	}
	never := serve(t, func(w http.ResponseWriter, r *http.Request) { t.Errorf("GitHub was asked for %s", r.URL) })
	if _, err := never.Remarks(context.Background(), testToken, "example-org/../other", 10); err == nil {
		t.Error("a path was taken for a repository")
	}
	if _, err := never.Remarks(context.Background(), testToken, "example-org/shop", 0); err == nil {
		t.Error("nothing was asked for, and GitHub was asked")
	}
}

func TestAnOrganisationsSingleSignOnAndApprovalAreNamed(t *testing.T) {
	empty := `{"data":{"mine":{"nodes":[]},"merged":{"nodes":[]},"asked":{"nodes":[]}}}`
	answer := func(code int, sso, body string) Client {
		return serve(t, func(w http.ResponseWriter, r *http.Request) {
			if sso != "" {
				w.Header().Set("X-GitHub-SSO", sso)
			}
			w.WriteHeader(code)
			w.Write([]byte(body))
		})
	}
	ctx := context.Background()

	// A classic token not authorised for single sign-on: refused, and told why.
	_, err := answer(403, "required; url=https://github.com/orgs/example-org/sso?authorization_request=x", `{"message":"Resource protected by organization SAML enforcement."}`).Pulls(ctx, testToken, "example-login", time.Now())
	var no host.Refused
	if !errors.As(err, &no) || no.Reason != SSONote || !strings.Contains(no.Reason, "Configure SSO") {
		t.Errorf("a refusal by single sign-on: %v", err)
	}
	if sso := (SSORequired{}); !errors.As(err, &sso) || sso.Org != "example-org" {
		t.Errorf("the organisation GitHub named: %+v", sso)
	}
	if err := (answer(403, "required; url=https://github.com/orgs/example-org/sso", `{}`)).Comment(ctx, testToken, prices(), host.Place{File: "price.go", Line: 1}, "Why?"); !errors.As(err, &no) || no.Reason != SSONote {
		t.Errorf("a change refused by single sign-on: %v", err)
	}
	// GraphQL answers with what it may show, and says single sign-on hid the rest.
	got, err := answer(200, "partial-results; organizations=1234", empty).Pulls(ctx, testToken, "example-login", time.Now())
	if err != nil || got.Note != SSONote {
		t.Errorf("a partial answer: %q, %v", got.Note, err)
	}
	// A fine-grained token that sees nothing may still wait for the organisation's approval.
	got, err = answer(200, "", empty).Pulls(ctx, "github_pat_example", "example-login", time.Now())
	if err != nil || !strings.Contains(got.Note, "may still need to approve this token") {
		t.Errorf("a fine-grained token that sees nothing: %q, %v", got.Note, err)
	}
	if got, _ := answer(200, "", empty).Pulls(ctx, "ghp_example", "example-login", time.Now()); got.Note != "" {
		t.Errorf("a classic token that sees nothing: %q", got.Note)
	}
	if got, _ := answer(200, "", pullsAnswer).Pulls(ctx, "github_pat_example", "example-login", time.Now()); got.Note != "" {
		t.Errorf("a fine-grained token that sees pull requests: %q", got.Note)
	}
}

func TestAReviewAskedOnlyOfTheOwnersTeamIsMarkedSo(t *testing.T) {
	ask := func(typ, who string) struct {
		Reviewer *gqlActor `json:"requestedReviewer"`
	} {
		a := &gqlActor{Type: typ, Login: who}
		if typ == "Team" {
			a = &gqlActor{Type: typ, Name: who}
		}
		return struct {
			Reviewer *gqlActor `json:"requestedReviewer"`
		}{a}
	}
	var team, person, someoneElse gqlPull
	team.Requests.Nodes = append(team.Requests.Nodes, ask("Team", "example-login")) // a team named like the owner is still a team
	person.Requests.Nodes = append(person.Requests.Nodes, ask("Team", "Shop core"), ask("User", "Example-Login"))
	someoneElse.Requests.Nodes = append(someoneElse.Requests.Nodes, ask("User", "kim-park"))
	if askedInPerson(team, "example-login") || !askedInPerson(person, "example-login") || askedInPerson(someoneElse, "example-login") || askedInPerson(gqlPull{}, "example-login") {
		t.Error("only a request naming the owner's login asks the owner in person")
	}
}
