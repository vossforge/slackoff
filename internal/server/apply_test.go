// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package server

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/apply"
	"github.com/vossforge/slackoff/web"
)

type applySpy struct {
	status    *apply.Status
	applied   int
	dismissed int
}

func (a *applySpy) Status() *apply.Status { return a.status }
func (a *applySpy) Apply() error {
	a.applied++
	a.status = &apply.Status{State: "applying"}
	return nil
}
func (a *applySpy) Dismiss() { a.dismissed++; a.status = nil }

func TestOnlyTheOwnerMayApplyTheAppsCode(t *testing.T) {
	p := newProtected(t)
	spy := &applySpy{status: &apply.Status{State: "changed"}}
	p.srv.Apply(spy)
	press := func(headers ...string) reply {
		return call(t, p.ts, "POST", "/api/apply", `{"do":"apply"}`, headers...)
	}

	if r := press(); r.status != 409 || spy.applied != 0 {
		t.Errorf("with the test data on screen: %d %s", r.status, r.raw)
	}
	if strings.Contains(call(t, p.ts, "GET", "/api/snapshot", "").raw, `"apply"`) {
		t.Error("the test data's snapshot tells about the app's code")
	}
	session := p.signIn(t)
	if r := call(t, p.ts, "POST", "/api/action", `{"type":"mode.set","mode":"real"}`, "Cookie", session); r.status != 200 {
		t.Fatalf("mode: %d %s", r.status, r.raw)
	}
	if r := press(); r.status != 401 || spy.applied != 0 {
		t.Errorf("without the login: %d %s", r.status, r.raw)
	}
	if r := press("Cookie", session, "Origin", "https://example.org"); r.status != 403 || spy.applied != 0 {
		t.Errorf("from another site: %d %s", r.status, r.raw)
	}
	if r := press("Cookie", session, "Content-Type", "text/plain"); r.status != 400 || spy.applied != 0 {
		t.Errorf("as a form could send it: %d %s", r.status, r.raw)
	}
	if r := call(t, p.ts, "GET", "/api/apply", "", "Cookie", session); r.status != 405 {
		t.Errorf("reading the address: %d", r.status)
	}
	if r := call(t, p.ts, "GET", "/api/snapshot", "", "Cookie", session); !strings.Contains(r.raw, `"apply":{"state":"changed"}`) {
		t.Errorf("the snapshot does not say the code changed: %.300s", r.raw)
	}

	r := press("Cookie", session)
	if r.status != 200 || spy.applied != 1 || !strings.Contains(r.raw, `"state":"applying"`) {
		t.Errorf("the owner's apply: %d %s", r.status, r.raw)
	}
	if r := call(t, p.ts, "POST", "/api/apply", `{"do":"dismiss"}`, "Cookie", session); r.status != 200 || spy.dismissed != 1 || strings.Contains(r.raw, `"apply"`) {
		t.Errorf("dismiss: %d %s", r.status, r.raw)
	}
	if r := call(t, p.ts, "POST", "/api/apply", `{"do":"rm -rf"}`, "Cookie", session); r.status != 400 {
		t.Errorf("an unknown request: %d %s", r.status, r.raw)
	}
}

func TestPagesFromTheSourceKeepTheirHeadersAndFolder(t *testing.T) {
	src := t.TempDir()
	static := filepath.Join(src, "web", "static")
	if err := os.MkdirAll(static, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(static, "index.html"), []byte("<!doctype html><title>app</title>changed by the agent"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(New(mustMock(t), web.FromSource(src)).Handler())
	t.Cleanup(ts.Close)

	r := call(t, ts, "GET", "/", "")
	if r.status != 200 || !strings.Contains(r.raw, "changed by the agent") {
		t.Fatalf("index: %d %.80s", r.status, r.raw)
	}
	if csp := r.header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || r.header.Get("Cache-Control") != "no-cache" {
		t.Errorf("headers: %v", r.header)
	}
	if r := call(t, ts, "GET", "/app.css", ""); r.status != 200 || r.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("a file only in the built-in copy: %d", r.status)
	}
	for _, path := range []string{"/../go.mod", "/..%2fgo.mod", "/%2e%2e/go.mod", "/../../go.mod", "/web/../go.mod"} {
		if r := call(t, ts, "GET", path, ""); strings.Contains(r.raw, "module secret") {
			t.Errorf("%s answered with a file from outside web/static", path)
		}
	}
}
