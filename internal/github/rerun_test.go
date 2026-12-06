// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/host"
)

// rerunning serves a list of workflow runs and says yes to every run asked
// again; it returns what was asked again.
func rerunning(t *testing.T, runs string, code int) (Client, *[]string) {
	t.Helper()
	var asked []string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/example-org/shop/actions/runs":
			if r.URL.Query().Get("head_sha") != commit {
				t.Errorf("the runs of another commit were asked: %s", r.URL.RawQuery)
			}
			io.WriteString(w, runs)
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/repos/example-org/shop/actions/runs/"):
			asked = append(asked, strings.TrimPrefix(r.URL.Path, "/repos/example-org/shop/actions/runs/"))
			w.WriteHeader(code)
			io.WriteString(w, `{"message":"This workflow run cannot be rerun"}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusTeapot)
		}
	})
	return c, &asked
}

func TestRunningChecksAgainTakesTheFailedJobsOfTheLatestRuns(t *testing.T) {
	// Newest first, as GitHub lists them: workflow 1 failed now after it
	// passed before, workflow 2 passed, workflow 3 was cancelled.
	runs := `{"workflow_runs":[
		{"id":30,"workflow_id":1,"status":"completed","conclusion":"failure"},
		{"id":31,"workflow_id":2,"status":"completed","conclusion":"success"},
		{"id":32,"workflow_id":3,"status":"completed","conclusion":"cancelled"},
		{"id":20,"workflow_id":1,"status":"completed","conclusion":"success"}]}`
	c, asked := rerunning(t, runs, http.StatusCreated)
	if err := c.RerunChecks(context.Background(), testToken, prices()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"30/rerun-failed-jobs", "32/rerun-failed-jobs"}; !slices.Equal(*asked, want) {
		t.Errorf("asked again: %v, want %v", *asked, want)
	}
}

func TestWhenNothingFailedTheLatestRunsRunAgain(t *testing.T) {
	runs := `{"workflow_runs":[
		{"id":31,"workflow_id":2,"status":"completed","conclusion":"success"},
		{"id":33,"workflow_id":4,"status":"in_progress","conclusion":null},
		{"id":21,"workflow_id":2,"status":"completed","conclusion":"failure"}]}`
	c, asked := rerunning(t, runs, http.StatusCreated)
	if err := c.RerunChecks(context.Background(), testToken, prices()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"31/rerun"}; !slices.Equal(*asked, want) {
		t.Errorf("asked again: %v, want %v", *asked, want)
	}
}

func TestChecksThatCannotRunAgainSayWhy(t *testing.T) {
	c, asked := rerunning(t, `{"workflow_runs":[{"id":33,"workflow_id":4,"status":"queued"}]}`, http.StatusCreated)
	var no host.Refused
	if err := c.RerunChecks(context.Background(), testToken, prices()); !errors.As(err, &no) || !strings.Contains(no.Reason, "running already") || len(*asked) != 0 {
		t.Errorf("all running: %v, asked %v", err, *asked)
	}
	c, _ = rerunning(t, `{"workflow_runs":[]}`, http.StatusCreated)
	if err := c.RerunChecks(context.Background(), testToken, prices()); !errors.As(err, &no) || !strings.Contains(no.Reason, "no workflow runs") {
		t.Errorf("no runs: %v", err)
	}
	c, _ = rerunning(t, `{"workflow_runs":[{"id":30,"workflow_id":1,"status":"completed","conclusion":"failure"}]}`, http.StatusForbidden)
	if err := c.RerunChecks(context.Background(), testToken, prices()); !errors.Is(err, host.ErrNotAllowed) {
		t.Errorf("a token that may not run them: %v", err)
	}
	p := prices()
	p.HeadCommit = "main"
	if err := c.RerunChecks(context.Background(), testToken, p); !errors.Is(err, ErrUnreachable) {
		t.Errorf("not a commit: %v", err)
	}
}

func TestACancelledOrStaleCheckIsWorthRunningAgain(t *testing.T) {
	for conclusion, want := range map[string]Check{
		"CANCELLED": {Name: "build", State: CheckFail, Stale: true},
		"STALE":     {Name: "build", State: CheckSkipped, Stale: true},
		"SKIPPED":   {Name: "build", State: CheckSkipped},
		"FAILURE":   {Name: "build", State: CheckFail},
	} {
		got, _ := check(gqlCheck{Type: "CheckRun", Name: "build", Status: "COMPLETED", Conclusion: conclusion})
		if got != want {
			t.Errorf("%s: %+v, want %+v", conclusion, got, want)
		}
		if again := conclusion != "SKIPPED"; got.Again() != again {
			t.Errorf("%s: worth running again = %v", conclusion, got.Again())
		}
	}
}
