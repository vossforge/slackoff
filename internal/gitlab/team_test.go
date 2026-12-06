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

// teamGitLab answers the team question for each project by its path; a
// project it has no answer for comes back as nothing, as GitLab does for
// one the token may not see.
func teamGitLab(t *testing.T, answers map[string]string) (Client, *[]map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var asked []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/graphql" || r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		text, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(text, &body)
		mu.Lock()
		asked = append(asked, body.Variables)
		mu.Unlock()
		if strings.Contains(body.Query, "mutation") {
			t.Errorf("the team view asked GitLab to change something: %s", body.Query)
		}
		path, _ := body.Variables["path"].(string)
		answer, ok := answers[path]
		if !ok {
			answer = `{"data":{"project":null}}`
		}
		io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return Client{Base: srv.URL}, &asked
}

func TestTeamPullsReadsEveryonesMergeRequests(t *testing.T) {
	c, asked := teamGitLab(t, map[string]string{
		"acme/api": `{"data":{"project":{
		  "open":{"pageInfo":{"hasNextPage":false},"nodes":[
		    {"iid":"12","title":"Add the export","webUrl":"https://gitlab.example/acme/api/-/merge_requests/12","draft":false,
		     "createdAt":"2026-12-01T10:00:00Z","approved":false,"author":{"username":"dana"},
		     "reviewers":{"nodes":[
		       {"username":"lee","mergeRequestInteraction":{"reviewState":"UNREVIEWED"}},
		       {"username":"kim","mergeRequestInteraction":{"reviewState":"APPROVED"}}]},
		     "headPipeline":{"status":"FAILED"}},
		    {"iid":"13","title":"Bump the image","webUrl":"https://gitlab.example/acme/api/-/merge_requests/13",
		     "createdAt":"2026-12-02T10:00:00Z","author":{"username":"project_7_bot_ab12"},"reviewers":{"nodes":[]}}]},
		  "merged":{"pageInfo":{"hasNextPage":true},"nodes":[
		    {"iid":"9","mergedAt":"2026-11-30T08:00:00Z","author":{"username":"lee"}},
		    {"iid":"8","mergedAt":null,"author":{"username":"lee"}}]}}}}`,
	})
	since := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	pulls, cut, err := c.TeamPulls(context.Background(), token, []string{"acme/api", "not a path", "acme/hidden"}, since)
	if err != nil {
		t.Fatal(err)
	}
	if !cut {
		t.Error("GitLab had more merged requests, but the read did not say so")
	}
	if len(*asked) != 2 {
		t.Fatalf("asked %d times, want once per valid project: %v", len(*asked), *asked)
	}
	for _, v := range *asked {
		if v["since"] != "2026-11-06T00:00:00Z" {
			t.Errorf("merged since %v", v["since"])
		}
	}
	if len(pulls) != 2 {
		t.Fatalf("got %d pulls, want the person's open one and the merged one: %+v", len(pulls), pulls)
	}
	open := pulls[0]
	if open.Ref != "acme/api!12" || open.Author != "dana" || !open.Open || open.Approved || !open.ChecksFail || open.Link == "" {
		t.Errorf("open: %+v", open)
	}
	if len(open.Asked) != 1 || open.Asked[0].Login != "lee" || !open.Asked[0].Since.Equal(open.Created) {
		t.Errorf("asked: %+v", open.Asked)
	}
	merged := pulls[1]
	if merged.Ref != "acme/api!9" || merged.Open || merged.Merged.IsZero() || merged.Author != "lee" {
		t.Errorf("merged: %+v", merged)
	}
}

func TestTeamPullsSaysWhenNoProjectCanBeSeen(t *testing.T) {
	c, _ := teamGitLab(t, nil)
	if _, _, err := c.TeamPulls(context.Background(), token, []string{"acme/hidden"}, time.Now()); !errors.Is(err, host.ErrRefused) {
		t.Errorf("err = %v, want a refusal", err)
	}
	if _, _, err := c.TeamPulls(context.Background(), "another-token", []string{"acme/api"}, time.Now()); !errors.Is(err, host.ErrRejected) {
		t.Errorf("err = %v, want the token rejected", err)
	}
	pulls, _, err := c.TeamPulls(context.Background(), token, nil, time.Now())
	if err != nil || len(pulls) != 0 {
		t.Errorf("no projects: %v %v", pulls, err)
	}
}

// A merge request only automation accounts approved is not approved on the
// team page: GitLab marks them as bots, or names a project's token so.
func TestOnlyBotsApprovingIsNotApproved(t *testing.T) {
	cases := []struct {
		by   []user
		want bool
	}{
		{nil, false},
		{[]user{{Username: "review-bot", Bot: true}}, true},
		{[]user{{Username: "project_44_bot_a1"}}, true},
		{[]user{{Username: "review-bot", Bot: true}, {Username: "kim-park"}}, false},
	}
	for _, c := range cases {
		if got := botsOnly(c.by); got != c.want {
			t.Errorf("approved by %+v: bots only %v, want %v", c.by, got, c.want)
		}
	}
}
