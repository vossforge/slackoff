// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

const teamAnswer = `{"data":{
 "open":{"nodes":[
  {"number":4,"title":"Retry uploads","url":"https://github.com/example-org/shop/pull/4","isDraft":false,"createdAt":"2026-03-01T09:00:00Z","reviewDecision":"REVIEW_REQUIRED",
   "author":{"login":"rosa-lin"},"repository":{"nameWithOwner":"example-org/shop"},
   "reviewRequests":{"nodes":[{"requestedReviewer":{"__typename":"User","login":"sam-okoro"}},{"requestedReviewer":{"__typename":"Team"}},{"requestedReviewer":{"__typename":"User","login":"kim-park"}}]},
   "timelineItems":{"nodes":[{"createdAt":"2026-03-02T10:00:00Z","requestedReviewer":{"login":"sam-okoro"}}]},
   "commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE"}}}]}},
  {"number":5,"title":"Approved","isDraft":true,"reviewDecision":"APPROVED","author":{"login":"sam-okoro"},"repository":{"nameWithOwner":"example-org/shop"}},
  {"number":6,"repository":{"nameWithOwner":"../x"}}]},
 "merged":{"nodes":[{"number":3,"mergedAt":"2026-03-05T09:00:00Z","author":{"login":"rosa-lin"},"repository":{"nameWithOwner":"example-org/web"}}]}}}`

func TestTeamPullsReadsEveryonesPullRequests(t *testing.T) {
	var asked []map[string]string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" || r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var q struct {
			Query     string            `json:"query"`
			Variables map[string]string `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		if strings.Contains(q.Query, "mutation") {
			t.Error("the team view changes something")
		}
		asked = append(asked, q.Variables)
		fmt.Fprint(w, teamAnswer)
	})
	since := time.Date(2026, 2, 20, 0, 0, 0, 0, time.UTC)
	pulls, cut, err := c.TeamPulls(context.Background(), testToken, []string{"example-org/shop", "example-org/web", "bad name"}, since)
	if err != nil || cut {
		t.Fatal(err, cut)
	}
	if len(asked) != 1 || asked[0]["open"] != "is:pr is:open archived:false repo:example-org/shop repo:example-org/web" ||
		asked[0]["merged"] != "is:pr is:merged merged:>=2026-02-20 repo:example-org/shop repo:example-org/web" {
		t.Fatalf("asked %v", asked)
	}
	if len(pulls) != 3 {
		t.Fatalf("pulls %+v", pulls)
	}
	p := pulls[0]
	if p.Ref != "example-org/shop#4" || p.Author != "rosa-lin" || !p.Open || !p.ChecksFail || p.Approved || len(p.Asked) != 2 ||
		p.Asked[0].Login != "sam-okoro" || !p.Asked[0].Since.Equal(time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)) ||
		p.Asked[1].Login != "kim-park" || !p.Asked[1].Since.Equal(p.Created) {
		t.Errorf("open: %+v", p)
	}
	if !pulls[1].Approved || !pulls[1].Draft {
		t.Errorf("approved draft: %+v", pulls[1])
	}
	if m := pulls[2]; m.Open || m.Ref != "example-org/web#3" || m.Merged.IsZero() {
		t.Errorf("merged: %+v", m)
	}
}

func TestTeamSearchesStayWithinGitHubsLength(t *testing.T) {
	var repos []string
	for i := range 60 {
		repos = append(repos, fmt.Sprintf("some-organisation/repository-%02d", i))
	}
	parts, n := searchParts(repos), 0
	for _, p := range parts {
		if len(p)+40 > maxSearch {
			t.Errorf("too long: %d", len(p))
		}
		n += strings.Count(p, "repo:")
	}
	if n != MaxTeamRepos || len(parts) < 2 {
		t.Errorf("%d repositories in %d searches", n, len(parts))
	}
}

// A pull request only a bot approved is not approved on the team page, even
// where GitHub's rules count the bot.
func TestOnlyABotsApprovalIsNotApprovedForTheTeam(t *testing.T) {
	review := func(state, kind, who string) struct {
		State  string    `json:"state"`
		Author *gqlActor `json:"author"`
	} {
		return struct {
			State  string    `json:"state"`
			Author *gqlActor `json:"author"`
		}{state, &gqlActor{Type: kind, Login: who}}
	}
	n := gqlTeamPull{Number: 7, Decision: "APPROVED"}
	n.Repository.Name = "example-org/shop"
	n.Reviews.Nodes = append(n.Reviews.Nodes, review("APPROVED", "Bot", "review-bot"))
	if p, ok := teamPull(n, true); !ok || p.Approved {
		t.Errorf("only a bot approved: %+v, want not approved", p)
	}
	n.Reviews.Nodes = append(n.Reviews.Nodes, review("APPROVED", "User", "kim-park"))
	if p, ok := teamPull(n, true); !ok || !p.Approved {
		t.Errorf("a person approved too: %+v, want approved", p)
	}
	n.Reviews.Nodes = n.Reviews.Nodes[:0]
	n.Reviews.Nodes = append(n.Reviews.Nodes, review("APPROVED", "User", "helper[bot]"))
	if p, _ := teamPull(n, true); p.Approved {
		t.Errorf("a login ending in [bot] approved: %+v, want not approved", p)
	}
}
