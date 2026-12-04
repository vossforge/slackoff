// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testToken = "test-token-0123456789abcdef"

func serve(t *testing.T, h http.HandlerFunc) Client {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return Client{Base: ts.URL}
}

func TestWhoami(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" || r.Method != http.MethodGet {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Error("the token was not sent as a bearer token")
		}
		if r.URL.RawQuery != "" {
			t.Error("something was put into the address")
		}
		if ua := r.Header.Get("User-Agent"); ua != "slackoff" {
			t.Errorf("the request names its sender as %q", ua)
		}
		w.Header().Set("GitHub-Authentication-Token-Expiration", "2026-06-30 10:00:00 UTC")
		w.Write([]byte(`{"login":"example-login","name":"Somebody","email":null}`))
	})
	acc, err := c.Whoami(context.Background(), testToken)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 6, 30, 10, 0, 0, 0, time.UTC)
	if acc.Login != "example-login" || acc.Expires == nil || !acc.Expires.Equal(want) {
		t.Errorf("account = %+v", acc)
	}
}

func TestATokenThatNeverEnds(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"login":"example-login"}`)) })
	acc, err := c.Whoami(context.Background(), testToken)
	if err != nil || acc.Expires != nil {
		t.Errorf("account = %+v, %v", acc, err)
	}
}

func TestRefusalsAndFailures(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"wrong token", 401, `{"message":"Bad credentials"}`, ErrRejected},
		{"forbidden", 403, `{}`, ErrRejected},
		{"server trouble", 502, `oops`, ErrUnreachable},
		{"not JSON", 200, `<html>`, ErrUnreachable},
		{"no login", 200, `{}`, ErrUnreachable},
		{"a login that cannot be one", 200, `{"login":"<script>alert(1)</script>"}`, ErrUnreachable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := serve(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.status)
				w.Write([]byte(c.body))
			})
			_, err := client.Whoami(context.Background(), testToken)
			if !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}
}

func TestNoErrorQuotesTheToken(t *testing.T) {
	// Nothing listens here, so the request fails in the network layer,
	// whose own errors like to quote addresses and headers.
	c := Client{Base: "http://127.0.0.1:1"}
	_, err := c.Whoami(context.Background(), testToken)
	if !errors.Is(err, ErrUnreachable) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Error("the error text contains the token")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Whoami(ctx, testToken); err == nil || strings.Contains(err.Error(), testToken) {
		t.Errorf("a cancelled request: %v", err)
	}
}

func TestParseExpiry(t *testing.T) {
	if parseExpiry("") != nil || parseExpiry("soon") != nil {
		t.Error("an unreadable expiry became a time")
	}
	for _, v := range []string{"2026-06-30 10:00:00 UTC", "2026-06-30 12:00:00 +0200", "2026-06-30T10:00:00Z"} {
		got := parseExpiry(v)
		if got == nil || !got.Equal(time.Date(2026, 6, 30, 10, 0, 0, 0, time.UTC)) {
			t.Errorf("parseExpiry(%q) = %v", v, got)
		}
	}
}
