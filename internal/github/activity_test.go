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

const activityAnswer = `{"data":{
 "pulls":{"nodes":[
  {"title":"Pay in two steps","headRefName":"shop-12-two-steps","updatedAt":"2026-03-09T10:00:00Z","repository":{"nameWithOwner":"example-org/shop"}},
  {"title":"SHOP-14 Retry","headRefName":"retry","updatedAt":"2026-03-01T10:00:00Z","repository":{"nameWithOwner":"example-org/shop"}},
  {"title":"Bad","repository":{"nameWithOwner":"../x"}}]},
 "reviews":{"nodes":[{"title":"Docs","updatedAt":"2026-02-20T10:00:00Z","repository":{"nameWithOwner":"example-org/docs"}}]},
 "asked":{"nodes":[{"title":"Look","updatedAt":"2026-03-08T10:00:00Z","repository":{"nameWithOwner":"example-org/Shop"}}]},
 "viewer":{"contributionsCollection":{"commitContributionsByRepository":[
  {"repository":{"nameWithOwner":"example-user/notes"},"contributions":{"totalCount":7}}]}}}}`

func TestActivityCountsWhatTheOwnerDidByRepository(t *testing.T) {
	var asked map[string]string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Query     string            `json:"query"`
			Variables map[string]string `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		if strings.Contains(q.Query, "mutation") {
			t.Error("reading the activity changes something")
		}
		asked = q.Variables
		fmt.Fprint(w, activityAnswer)
	})
	since := time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC)
	got, err := c.Activity(context.Background(), testToken, "example-user", since)
	if err != nil {
		t.Fatal(err)
	}
	if asked["pulls"] != "is:pr sort:updated-desc author:example-user updated:>=2026-02-10" ||
		asked["reviews"] != "is:pr sort:updated-desc reviewed-by:example-user -author:example-user updated:>=2026-02-10" ||
		asked["asked"] != "is:pr is:open archived:false sort:updated-desc user-review-requested:example-user" ||
		asked["from"] != "2026-02-10T00:00:00Z" {
		t.Errorf("asked %v", asked)
	}
	by := map[string]RepoActivity{}
	for _, a := range got {
		by[strings.ToLower(a.Name)] = a
	}
	shop := by["example-org/shop"]
	if len(got) != 3 || shop.Pulls != 2 || shop.Asked != 1 || !shop.Last.Equal(time.Date(2026, 3, 9, 10, 0, 0, 0, time.UTC)) ||
		strings.Join(shop.Keys, " ") != "SHOP-12 SHOP-14" {
		t.Errorf("shop: %+v of %+v", shop, got)
	}
	if d := by["example-org/docs"]; d.Reviews != 1 || d.Pulls != 0 {
		t.Errorf("docs: %+v", d)
	}
	if n := by["example-user/notes"]; n.Commits != 7 || !n.Last.IsZero() {
		t.Errorf("notes: %+v", n)
	}
	if _, err := c.Activity(context.Background(), testToken, "not a login!", since); err == nil {
		t.Error("a login that is not one was asked about")
	}
}
