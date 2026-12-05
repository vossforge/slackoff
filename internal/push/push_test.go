// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package push

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/attention"
)

func TestDevicesKeepAndForget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	ds, err := OpenDevices(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ds.Add("windows", "", false, true); !errors.Is(err, ErrPlatform) {
		t.Fatalf("platform: %v", err)
	}
	if _, _, err := ds.Add(IOS, strings.Repeat("a", MaxToken+1), false, true); !errors.Is(err, ErrToken) {
		t.Fatalf("token: %v", err)
	}
	d, key, err := ds.Add(IOS, "tok1", true, true)
	if err != nil || key == "" || d.ID == "" {
		t.Fatalf("add: %v %q %+v", err, key, d)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), key) {
		t.Fatal("the key itself is kept on the server")
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
	again, err := OpenDevices(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := again.Find(key)
	if !ok || got.Token != "tok1" || !got.Sandbox || got.Platform != IOS {
		t.Fatalf("find after reopen: %+v %v", got, ok)
	}
	if _, ok := again.Find("other"); ok {
		t.Fatal("an unknown key is found")
	}
	if _, ok, _ := again.Update(key, "tok2", false, false); !ok {
		t.Fatal("update")
	}
	if err := again.Gone(d.ID, "tok1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := again.Find(key); got.Token != "tok2" {
		t.Fatal("an old token's end drops the new one")
	}
	_ = again.Gone(d.ID, "tok2")
	if got, _ := again.Find(key); got.Token != "" {
		t.Fatal("gone keeps the token")
	}
	if err := again.Remove(key); err != nil {
		t.Fatal(err)
	}
	if len(again.All()) != 0 {
		t.Fatal("remove")
	}
	if err := Forget(path); err != nil {
		t.Fatal(err)
	}
	if err := Forget(path); err != nil {
		t.Fatal("forgetting twice", err)
	}
}

func TestDevicesKeepTheNewest(t *testing.T) {
	ds, _ := OpenDevices("")
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ds.now = func() time.Time { clock = clock.Add(time.Second); return clock }
	_, first, _ := ds.Add(Android, "", false, true)
	for i := 0; i < MaxDevices; i++ {
		if _, _, err := ds.Add(Android, "", false, true); err != nil {
			t.Fatal(err)
		}
	}
	if len(ds.All()) != MaxDevices {
		t.Fatalf("%d devices", len(ds.All()))
	}
	if _, ok := ds.Find(first); ok {
		t.Fatal("the oldest is kept")
	}
}

func TestDamagedDevicesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	_ = os.WriteFile(path, []byte("{"), 0o600)
	if _, err := OpenDevices(path); err == nil {
		t.Fatal("a damaged file is taken")
	}
}

type fakeSender struct {
	mu   sync.Mutex
	sent map[string][]Note // by token
	gone map[string]bool
}

func (f *fakeSender) Send(_ context.Context, d Device, n Note) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone[d.Token] {
		return ErrGone
	}
	if f.sent == nil {
		f.sent = map[string][]Note{}
	}
	f.sent[d.Token] = append(f.sent[d.Token], n)
	return nil
}

func items(ids ...string) []attention.Item {
	var out []attention.Item
	for _, id := range ids {
		out = append(out, attention.Item{ID: id, Kind: "plan", Text: "A plan waits for your yes", Open: "task:" + id})
	}
	return out
}

func TestNotifierTellsOnlyWhatIsNew(t *testing.T) {
	ds, _ := OpenDevices("")
	_, _, _ = ds.Add(IOS, "phone", false, true)
	_, _, _ = ds.Add(Android, "pixel", false, true)
	_, _, _ = ds.Add(IOS, "", false, true)          // asks by itself
	_, _, _ = ds.Add(IOS, "stranger", false, false) // never signed in
	apple := &fakeSender{gone: map[string]bool{}}
	n := NewNotifier(ds, map[string]Sender{IOS: apple, Android: nil})
	if !n.Active() || !n.Sends(IOS) || n.Sends(Android) {
		t.Fatal("not active with an iPhone and a sender")
	}
	n.Look("real", items("a"))
	if len(apple.sent) != 0 {
		t.Fatal("the first look tells")
	}
	n.Look("demo", items("p"))
	n.Look("demo", items("p", "q"))
	if len(apple.sent["stranger"]) != 1 || len(apple.sent["phone"]) != 1 {
		t.Fatalf("demo: %+v", apple.sent)
	}
	apple.sent = nil
	n.Look("real", items("a", "b"))
	if got := apple.sent["phone"]; len(got) != 1 || got[0].ID != "b" || got[0].Open != "task:b" || got[0].Title != "Slackoff" {
		t.Fatalf("sent %+v", apple.sent)
	}
	if len(apple.sent) != 1 {
		t.Fatalf("sent to a phone without a token, a sender or a login: %+v", apple.sent)
	}
	n.Look("demo", items("p", "q")) // going back and forth between modes tells nothing
	apple.sent["stranger"] = nil
	n.Look("real", items("a", "b"))
	if len(apple.sent["phone"]) != 1 {
		t.Fatal("told twice")
	}
	n.Look("real", items("c", "d", "e", "f"))
	got := apple.sent["phone"]
	if len(got) != 2 || got[1].ID != "attention" || got[1].Open != "home" || !strings.HasPrefix(got[1].Body, "4 new") {
		t.Fatalf("summary %+v", got)
	}
	apple.gone["phone"] = true
	n.Look("real", items("g"))
	for _, d := range ds.All() {
		if d.Token == "phone" {
			t.Fatal("a gone token is kept")
		}
	}
}

func TestNotifierOff(t *testing.T) {
	ds, _ := OpenDevices("")
	_, _, _ = ds.Add(IOS, "phone", false, true)
	n := NewNotifier(ds, nil)
	if n.Active() {
		t.Fatal("active without senders")
	}
	var none *Notifier
	if none.Active() || none.Sends(IOS) {
		t.Fatal("a nil notifier is active")
	}
}

func TestAPNs(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	file := filepath.Join(t.TempDir(), "AuthKey.p8")
	_ = os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600)
	if _, err := LoadAPNs(file, "", "TEAM", "topic"); err == nil {
		t.Fatal("a key without its ID is taken")
	}
	a, err := LoadAPNs(file, "KEY123", "TEAM456", "com.example.app")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var paths, tokens []string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		paths = append(paths, r.URL.Path)
		tokens = append(tokens, r.Header.Get("authorization"))
		if r.Header.Get("apns-topic") != "com.example.app" || r.Header.Get("apns-push-type") != "alert" || r.Header.Get("apns-collapse-id") != "plan:a" {
			t.Errorf("headers %v", r.Header)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.HasSuffix(r.URL.Path, "/dead") {
			w.WriteHeader(http.StatusGone)
			_, _ = io.WriteString(w, `{"reason":"Unregistered"}`)
		}
	}))
	defer srv.Close()
	a.Live, a.Sandbox = srv.URL+"/live", srv.URL+"/sandbox"
	note := Note{Title: "Slackoff", Body: "A plan waits for your yes", Open: "task:a", ID: "plan:a"}
	if err := a.Send(context.Background(), Device{Token: "abc"}, note); err != nil {
		t.Fatal(err)
	}
	if err := a.Send(context.Background(), Device{Token: "abc", Sandbox: true}, note); err != nil {
		t.Fatal(err)
	}
	if err := a.Send(context.Background(), Device{Token: "dead"}, note); !errors.Is(err, ErrGone) {
		t.Fatalf("gone: %v", err)
	}
	if paths[0] != "/live/3/device/abc" || paths[1] != "/sandbox/3/device/abc" {
		t.Fatalf("paths %v", paths)
	}
	if tokens[0] != tokens[1] {
		t.Fatal("the signed token is made anew for each note")
	}
	if body["open"] != "task:a" || body["id"] != "plan:a" {
		t.Fatalf("body %v", body)
	}
	// The token is an ES256 JWT Apple can check with the key.
	parts := strings.Split(strings.TrimPrefix(tokens[0], "bearer "), ".")
	if len(parts) != 3 {
		t.Fatalf("token %q", tokens[0])
	}
	var head, claims map[string]any
	decode(t, parts[0], &head)
	decode(t, parts[1], &claims)
	if head["alg"] != "ES256" || head["kid"] != "KEY123" || claims["iss"] != "TEAM456" {
		t.Fatalf("jwt %v %v", head, claims)
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(&key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("the signature does not verify")
	}
	later := time.Now().Add(time.Hour)
	a.now = func() time.Time { return later }
	_ = a.Send(context.Background(), Device{Token: "abc"}, note)
	if tokens[len(tokens)-1] == tokens[0] {
		t.Fatal("an old token is kept")
	}
}

func TestFCM(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	var mu sync.Mutex
	exchanges := 0
	var sent map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/token":
			exchanges++
			_ = r.ParseForm()
			parts := strings.Split(r.Form.Get("assertion"), ".")
			sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
			sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig) != nil {
				t.Error("the assertion does not verify")
			}
			var claims map[string]any
			decode(t, parts[1], &claims)
			if claims["iss"] != "sender-of-proj-1" || claims["scope"] != fcmScope {
				t.Errorf("claims %v", claims)
			}
			_, _ = io.WriteString(w, `{"access_token":"at1","expires_in":3600}`)
		case r.URL.Path == "/v1/projects/proj-1/messages:send":
			if r.Header.Get("Authorization") != "Bearer at1" {
				t.Errorf("auth %q", r.Header.Get("Authorization"))
			}
			_ = json.NewDecoder(r.Body).Decode(&sent)
			msg := sent["message"].(map[string]any)
			if msg["token"] == "dead" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"error":{"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`)
			}
		default:
			t.Errorf("path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	account, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "proj-1", "client_email": "sender-of-proj-1",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": srv.URL + "/token",
	})
	file := filepath.Join(t.TempDir(), "service-account.json")
	_ = os.WriteFile(file, account, 0o600)
	f, err := LoadFCM(file)
	if err != nil {
		t.Fatal(err)
	}
	f.Base = srv.URL
	note := Note{Title: "Slackoff", Body: "Your review is asked", Open: "review:r1", ID: "review:r1"}
	for i := 0; i < 2; i++ {
		if err := f.Send(context.Background(), Device{Token: "fcmtok"}, note); err != nil {
			t.Fatal(err)
		}
	}
	if exchanges != 1 {
		t.Fatalf("%d token exchanges; the access token is not kept", exchanges)
	}
	data := sent["message"].(map[string]any)["data"].(map[string]any)
	if data["open"] != "review:r1" || data["id"] != "review:r1" || data["body"] != "Your review is asked" {
		t.Fatalf("data %v", data)
	}
	if err := f.Send(context.Background(), Device{Token: "dead"}, note); !errors.Is(err, ErrGone) {
		t.Fatalf("gone: %v", err)
	}
	bad := filepath.Join(t.TempDir(), "google-services.json")
	_ = os.WriteFile(bad, []byte(`{"project_info":{}}`), 0o600)
	if _, err := LoadFCM(bad); err == nil {
		t.Fatal("an app's google-services.json is taken for a service account")
	}
}

func decode(t *testing.T, part string, into any) {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil || json.Unmarshal(raw, into) != nil {
		t.Fatalf("part %q", part)
	}
}
