// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/media"
)

// shelfSpy remembers what was given to it.
type shelfSpy struct {
	name, body string
	err        error
}

func (s *shelfSpy) AddKnowledge(name string, body io.Reader) error {
	data, _ := io.ReadAll(body)
	s.name, s.body = name, string(data)
	return s.err
}

func TestAFileForTheAssistantNeedsTheLoginAndOnesOwnData(t *testing.T) {
	p := newProtected(t)
	spy := &shelfSpy{}
	p.srv.Knowledge(spy, 10)
	file := []string{"Content-Type", "application/octet-stream", "X-File-Name", "Team%20notes.zip"}
	send := func(body string, headers ...string) reply {
		return call(t, p.ts, "POST", "/api/knowledge", body, append(append([]string{}, file...), headers...)...)
	}

	if r := send("notes"); r.status != 409 || spy.body != "" {
		t.Errorf("with the test data on screen: %d %s", r.status, r.raw)
	}
	session := p.signIn(t)
	if r := call(t, p.ts, "POST", "/api/action", `{"type":"mode.set","mode":"real"}`, "Cookie", session); r.status != 200 {
		t.Fatalf("mode: %d %s", r.status, r.raw)
	}
	if r := send("notes"); r.status != 401 || r.text("error") != "login_needed" || spy.body != "" {
		t.Errorf("without the login: %d %s", r.status, r.raw)
	}
	if r := send("notes", "Cookie", session, "Origin", "https://example.org"); r.status != 403 || spy.body != "" {
		t.Errorf("from another site: %d %s", r.status, r.raw)
	}
	if r := send("notes", "Cookie", session, "Content-Type", "text/plain"); r.status != 415 || spy.body != "" {
		t.Errorf("as a form could send it: %d %s", r.status, r.raw)
	}
	if r := call(t, p.ts, "GET", "/api/knowledge", "", "Cookie", session); r.status != 405 {
		t.Errorf("reading the address: %d", r.status)
	}

	r := send("notes", "Cookie", session)
	if r.status != 200 || spy.name != "Team notes.zip" || spy.body != "notes" || r.body["snapshot"] == nil {
		t.Errorf("a good upload: %d %s, the shelf got %q %q", r.status, r.raw, spy.name, spy.body)
	}
	// One byte past the limit reaches the shelf, so it can say how large a file may be; no more does.
	send(strings.Repeat("a", 500), "Cookie", session)
	if len(spy.body) != 11 {
		t.Errorf("%d bytes of a file that is too large reached the shelf, want 11", len(spy.body))
	}
	send("notes", "Cookie", session, "X-File-Name", strings.Repeat("a", MaxUploadName+1))
	if spy.name != "" {
		t.Errorf("an overlong name was passed on: %d letters", len(spy.name))
	}
	spy.err = errors.New("only a .zip archive or a text file can be read")
	if r := send("notes", "Cookie", session); r.status != 409 || r.text("message") != "Only a .zip archive or a text file can be read" {
		t.Errorf("a refusal: %d %s", r.status, r.raw)
	}

	p.srv.Knowledge(nil, 0)
	if r := send("notes", "Cookie", session); r.status != 409 {
		t.Errorf("without a shelf: %d", r.status)
	}
}

// boxSpy keeps one file and remembers what it was asked.
type boxSpy struct {
	scope, name, body string
	kept              media.Kept
	removed           string
	err               error
}

func (b *boxSpy) AddAttachment(_ context.Context, scope, name string, body io.Reader) (media.File, error) {
	data, _ := io.ReadAll(body)
	b.scope, b.name, b.body = scope, name, string(data)
	return b.kept.File, b.err
}

func (b *boxSpy) Attachment(id string) (media.Kept, bool) { return b.kept, id == b.kept.ID }

func (b *boxSpy) RemoveAttachment(id string) { b.removed = id }

func TestAttachmentsNeedTheLoginAndOnesOwnData(t *testing.T) {
	p := newProtected(t)
	path := filepath.Join(t.TempDir(), "kept.png")
	if err := os.WriteFile(path, []byte("the picture itself"), 0o600); err != nil {
		t.Fatal(err)
	}
	spy := &boxSpy{kept: media.Kept{File: media.File{ID: "abc-def", Kind: media.Picture, Type: "image/png", Name: "shot.png"}, Path: path}}
	p.srv.Attachments(spy)
	file := []string{"Content-Type", "application/octet-stream", "X-File-Name", "My%20shot.png", "X-Conversation", "task%3AT-1"}
	send := func(body string, headers ...string) reply {
		return call(t, p.ts, "POST", "/api/attachment", body, append(append([]string{}, file...), headers...)...)
	}

	if r := send("bytes"); r.status != 409 || spy.body != "" {
		t.Errorf("with the test data on screen: %d %s", r.status, r.raw)
	}
	session := p.signIn(t)
	if r := call(t, p.ts, "POST", "/api/action", `{"type":"mode.set","mode":"real"}`, "Cookie", session); r.status != 200 {
		t.Fatalf("mode: %d %s", r.status, r.raw)
	}
	for _, method := range []string{"POST", "GET", "DELETE"} {
		if r := call(t, p.ts, method, "/api/attachment?id=abc-def", "bytes", file...); r.status != 401 || spy.body != "" || spy.removed != "" {
			t.Errorf("%s without the login: %d %s", method, r.status, r.raw)
		}
	}
	if r := send("bytes", "Cookie", session, "Origin", "https://example.org"); r.status != 403 || spy.body != "" {
		t.Errorf("from another site: %d %s", r.status, r.raw)
	}
	if r := call(t, p.ts, "DELETE", "/api/attachment?id=abc-def", "", "Cookie", session, "Origin", "https://example.org"); r.status != 403 || spy.removed != "" {
		t.Errorf("removed from another site: %d %s", r.status, r.raw)
	}
	if r := send("bytes", "Cookie", session, "Content-Type", "text/plain"); r.status != 415 || spy.body != "" {
		t.Errorf("as a form could send it: %d %s", r.status, r.raw)
	}
	if r := send("bytes", "Cookie", session, "X-Conversation", ""); r.status != 400 || spy.body != "" {
		t.Errorf("for no conversation: %d %s", r.status, r.raw)
	}

	r := send("bytes", "Cookie", session)
	if r.status != 200 || spy.scope != "task:T-1" || spy.name != "My shot.png" || spy.body != "bytes" || !strings.Contains(string(r.body["file"]), `"id":"abc-def"`) {
		t.Errorf("a good upload: %d %s, the box got %q %q %q", r.status, r.raw, spy.scope, spy.name, spy.body)
	}
	spy.err = errors.New("only pictures, voice recordings and videos can be attached")
	if r := send("bytes", "Cookie", session); r.status != 409 || r.text("message") != "Only pictures, voice recordings and videos can be attached" {
		t.Errorf("a refusal: %d %s", r.status, r.raw)
	}

	// The file is shown again as the kind the app decided, and as nothing a browser could run.
	r = call(t, p.ts, "GET", "/api/attachment?id=abc-def", "", "Cookie", session)
	if r.status != 200 || r.raw != "the picture itself" || r.header.Get("Content-Type") != "image/png" || r.header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(r.header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("reading it back: %d %q %v", r.status, r.raw, r.header)
	}
	if r := call(t, p.ts, "GET", "/api/attachment?id=abc-def", "", "Cookie", session, "Range", "bytes=4-10"); r.status != 206 || r.raw != "picture" {
		t.Errorf("a part of it, as a player asks: %d %q", r.status, r.raw)
	}
	if r := call(t, p.ts, "GET", "/api/attachment?id=other", "", "Cookie", session); r.status != 404 {
		t.Errorf("an unknown file: %d", r.status)
	}
	if r := call(t, p.ts, "DELETE", "/api/attachment?id=abc-def", "", "Cookie", session); r.status != 200 || spy.removed != "abc-def" {
		t.Errorf("removing: %d, removed %q", r.status, spy.removed)
	}
	if r := call(t, p.ts, "PUT", "/api/attachment", "", "Cookie", session); r.status != 405 {
		t.Errorf("another method: %d", r.status)
	}
}
