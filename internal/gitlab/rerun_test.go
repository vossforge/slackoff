// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package gitlab

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/vossforge/slackoff/internal/host"
)

func TestRunningAPipelineAgain(t *testing.T) {
	retry := "POST /projects/example-org/shop/pipelines/41/retry"
	for status, want := range map[string]string{"failed": retry, "canceled": retry, "success": "POST " + mr + "/pipelines", "skipped": "POST " + mr + "/pipelines"} {
		f, c := serve(t, map[string]string{"GET " + mr + "/pipelines": `[{"id":41,"status":"` + status + `"},{"id":40,"status":"failed"}]`,
			retry: `{"id":41}`, "POST " + mr + "/pipelines": `{"id":42}`})
		if err := c.RerunChecks(context.Background(), token, pull()); err != nil {
			t.Fatalf("%s: %v", status, err)
		}
		if f.did(want) != 1 || f.did(retry)+f.did("POST "+mr+"/pipelines") != 1 {
			t.Errorf("%s: asked %v", status, f.asked)
		}
	}
}

func TestAPipelineThatCannotRunAgainSaysWhy(t *testing.T) {
	f, c := serve(t, map[string]string{"GET " + mr + "/pipelines": `[{"id":41,"status":"running"}]`})
	refusal(t, c.RerunChecks(context.Background(), token, pull()), "running already")
	f.answers["GET "+mr+"/pipelines"] = `[]`
	refusal(t, c.RerunChecks(context.Background(), token, pull()), "no pipeline")
	f.answers["GET "+mr+"/pipelines"] = `[{"id":41,"status":"failed"}]`
	f.status["POST /projects/example-org/shop/pipelines/41/retry"] = http.StatusForbidden
	if err := c.RerunChecks(context.Background(), token, pull()); !errors.Is(err, host.ErrNotAllowed) {
		t.Errorf("a token that may not run it: %v", err)
	}
	f.status["GET "+mr+"/pipelines"] = http.StatusNotFound
	if err := c.RerunChecks(context.Background(), token, pull()); !errors.Is(err, host.ErrNotAllowed) {
		t.Errorf("a pipeline the token may not see: %v", err)
	}
}

func TestACancelledJobIsWorthRunningAgain(t *testing.T) {
	if c := (job{Name: "test", Status: "canceled"}).check(); c.State != host.CheckSkipped || !c.Stale || !c.Again() {
		t.Errorf("cancelled: %+v", c)
	}
	if c := (job{Name: "test", Status: "skipped"}).check(); c.Stale || c.Again() {
		t.Errorf("skipped: %+v", c)
	}
}
