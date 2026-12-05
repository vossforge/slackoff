// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/vossforge/slackoff/internal/attention"
	"github.com/vossforge/slackoff/internal/push"
)

type noteSpy struct {
	mu   sync.Mutex
	sent []push.Note
}

func (n *noteSpy) Send(_ context.Context, _ push.Device, note push.Note) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sent = append(n.sent, note)
	return nil
}

func attentionItems(t *testing.T, r reply) []attention.Item {
	t.Helper()
	var items []attention.Item
	if err := json.Unmarshal(r.body["items"], &items); err != nil {
		t.Fatalf("items: %v %s", err, r.raw)
	}
	return items
}

func TestAPhoneAsksForNotifications(t *testing.T) {
	p := newProtected(t)
	ds, _ := push.OpenDevices("")
	p.srv.Notify(ds, push.NewNotifier(ds, nil))

	// Before a passphrase exists the demo is all there is, so any phone may ask.
	r := call(t, p.ts, "POST", "/api/devices", `{"platform":"android"}`)
	if r.status != 200 || r.text("key") == "" || r.text("id") == "" {
		t.Fatalf("a phone before the passphrase: %d %s", r.status, r.raw)
	}
	early := r.text("key")
	r = call(t, p.ts, "GET", "/api/attention", "", "Authorization", "Bearer "+early)
	if r.status != 200 || r.text("mode") != "demo" || len(attentionItems(t, r)) == 0 {
		t.Fatalf("what waits in the demo: %d %s", r.status, r.raw)
	}

	c := p.signIn(t)
	if r := call(t, p.ts, "POST", "/api/devices", `{"platform":"ios","token":"abc"}`); r.status != 401 || r.text("error") != "login_needed" {
		t.Fatalf("a new phone without the login: %d %s", r.status, r.raw)
	}
	for _, body := range []string{`{"platform":"windows"}`, `{"platform":"ios","token":"` + strings.Repeat("a", push.MaxToken+1) + `"}`} {
		if r := call(t, p.ts, "POST", "/api/devices", body, "Cookie", c); r.status != 400 {
			t.Errorf("%.40s: %d", body, r.status)
		}
	}
	if r := call(t, p.ts, "POST", "/api/devices", `platform=ios`, "Cookie", c, "Content-Type", "application/x-www-form-urlencoded"); r.status != 400 || r.text("error") != "not_json" {
		t.Errorf("a form: %d %s", r.status, r.raw)
	}
	r = call(t, p.ts, "POST", "/api/devices", `{"platform":"ios","token":"abc","sandbox":true}`, "Cookie", c)
	if r.status != 200 || r.text("key") == "" || string(r.body["push"]) != "false" {
		t.Fatalf("a phone with the login: %d %s", r.status, r.raw)
	}
	key := r.text("key")
	if d, ok := ds.Find(key); !ok || d.Token != "abc" || !d.Sandbox || !d.Signed {
		t.Fatalf("kept as %+v", d)
	}
	if strings.Contains(r.raw, "abc") {
		t.Error("the push token comes back")
	}

	// The owner's own data: only a phone that signed in hears of it.
	if r := call(t, p.ts, "POST", "/api/action", `{"type":"mode.set","mode":"real"}`, "Cookie", c); r.status != 200 {
		t.Fatalf("real: %d", r.status)
	}
	if r := call(t, p.ts, "GET", "/api/attention", ""); r.status != 401 {
		t.Errorf("what waits, to anybody: %d", r.status)
	}
	if r := call(t, p.ts, "GET", "/api/attention", "", "Authorization", "Bearer "+early); r.status != 401 || r.text("error") != "login_needed" {
		t.Errorf("what waits, to a phone that never signed in: %d %s", r.status, r.raw)
	}
	if r := call(t, p.ts, "GET", "/api/attention", "", "Authorization", "Bearer nope"); r.status != 401 || r.text("error") != "device_unknown" {
		t.Errorf("an unknown key: %d %s", r.status, r.raw)
	}
	r = call(t, p.ts, "GET", "/api/attention", "", "Authorization", "Bearer "+key)
	if r.status != 200 || r.text("mode") != "real" || r.header.Get("Cache-Control") != "no-store" {
		t.Errorf("what waits, to the owner's phone: %d %s", r.status, r.raw)
	}
	if r := call(t, p.ts, "GET", "/api/attention", "", "Cookie", c); r.status != 200 {
		t.Errorf("what waits, to the signed-in app: %d", r.status)
	}

	// Signing in later lets the early phone hear of it too.
	if r := call(t, p.ts, "POST", "/api/devices", `{"platform":"android","token":"fcm1"}`, "Authorization", "Bearer "+early, "Cookie", c); r.status != 200 || r.text("key") != "" {
		t.Fatalf("a new token: %d %s", r.status, r.raw)
	}
	if r := call(t, p.ts, "GET", "/api/attention", "", "Authorization", "Bearer "+early); r.status != 200 {
		t.Errorf("after signing in: %d", r.status)
	}
	if r := call(t, p.ts, "POST", "/api/devices", `{"platform":"android","token":"x"}`, "Authorization", "Bearer nope"); r.status != 401 || r.text("error") != "device_unknown" {
		t.Errorf("a new token for an unknown key: %d %s", r.status, r.raw)
	}

	// Leaving.
	for i := 0; i < 2; i++ {
		if r := call(t, p.ts, "DELETE", "/api/devices", "", "Authorization", "Bearer "+key); r.status != 200 {
			t.Fatalf("leaving: %d", r.status)
		}
	}
	if _, ok := ds.Find(key); ok {
		t.Fatal("kept after leaving")
	}
	if r := call(t, p.ts, "GET", "/api/devices", ""); r.status != 405 {
		t.Errorf("a read of the devices: %d", r.status)
	}
}

func TestWithoutNotificationsTheAddressRefuses(t *testing.T) {
	ts, _ := newServer(t)
	if r := call(t, ts, "POST", "/api/devices", `{"platform":"ios"}`); r.status != 409 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if r := call(t, ts, "GET", "/api/attention", ""); r.status != 200 {
		t.Fatalf("the demo's attention: %d", r.status)
	}
	if r := call(t, ts, "GET", "/api/attention", "", "Authorization", "Bearer x"); r.status != 401 {
		t.Fatalf("a key where nothing is kept: %d", r.status)
	}
}

func TestTheServerTellsAPhoneWithAToken(t *testing.T) {
	src := mustMock(t)
	s := New(src, nil)
	ds, _ := push.OpenDevices("")
	spy := &noteSpy{}
	s.Notify(ds, push.NewNotifier(ds, map[string]push.Sender{push.IOS: spy}))
	s.look() // nobody to tell: nothing runs
	if _, _, err := ds.Add(push.IOS, "tok", false, false); err != nil {
		t.Fatal(err)
	}
	s.notifier.Look(s.mode(), s.waiting()[1:]) // as though one thing came since
	s.lookNow()
	spy.mu.Lock()
	defer spy.mu.Unlock()
	if len(spy.sent) != 1 || spy.sent[0].Title != "Slackoff" || spy.sent[0].ID == "" {
		t.Fatalf("sent %+v", spy.sent)
	}
}
