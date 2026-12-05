// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package youtrack

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTeamIssuesReadsEveryonesOpenAndResolvedIssues(t *testing.T) {
	var asked []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer "+token {
			t.Errorf("unexpected request: %s", r.Method)
		}
		q := r.URL.Query().Get("query")
		asked = append(asked, q)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(q, "#Unresolved") {
			fmt.Fprint(w, `[{"idReadable":"APP-1","summary":"Open","updated":1764892800000,"project":{"shortName":"APP"},
			  "customFields":[{"name":"State","value":{"name":"In Progress"}},{"name":"Assignee","value":{"login":"rosa-lin","name":"Rosa Lin"}},{"name":"Tags","value":[{"name":"x"}]}]}]`)
			return
		}
		fmt.Fprint(w, `[{"idReadable":"APP-2","summary":"Done","updated":1764892800000,"resolved":1764806400000,"project":{"shortName":"APP"},
		  "customFields":[{"name":"State","value":{"name":"Fixed"}},{"name":"Assignee","value":null}]}]`)
	}))
	defer s.Close()
	since := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	got, cut, err := Client{Base: s.URL}.TeamIssues(context.Background(), token, []string{"APP", "bad name!"}, since)
	if err != nil || cut {
		t.Fatal(err, cut)
	}
	if len(asked) != 2 || asked[0] != "project: APP #Unresolved sort by: updated desc" ||
		asked[1] != "project: APP resolved date: 2026-11-05 .. Today sort by: resolved desc" {
		t.Fatalf("asked %q", asked)
	}
	if len(got) != 2 || got[0].Assignee != "rosa-lin" || got[0].State != "In Progress" || !got[0].Resolved.IsZero() ||
		got[1].Assignee != "" || got[1].Resolved.IsZero() {
		t.Errorf("%+v", got)
	}
}
