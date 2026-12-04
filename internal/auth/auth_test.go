// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package auth

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/store"
)

const good = "correct horse battery"

type fixture struct {
	*Auth
	store *store.Store
	clock time.Time
}

func newAuth(t *testing.T) *fixture {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "slackoff.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	f := &fixture{Auth: New(s), store: s, clock: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
	f.Work = 1000 // fast enough for tests
	f.Now = func() time.Time { return f.clock }
	return f
}

func TestChoosingAPassphrase(t *testing.T) {
	a := newAuth(t)
	if a.HasPassphrase() {
		t.Fatal("a passphrase exists before one was chosen")
	}
	if _, _, err := a.Login(good); !errors.Is(err, ErrNoPassphrase) {
		t.Errorf("login without a passphrase: %v", err)
	}
	for _, bad := range []string{"", "          ", "short", strings.Repeat("x", MaxPassphrase+1)} {
		if err := a.SetPassphrase(bad); err == nil {
			t.Errorf("%q was accepted as a passphrase", bad[:min(len(bad), 12)])
		}
	}
	if a.HasPassphrase() {
		t.Fatal("a refused passphrase was saved")
	}
	if err := a.SetPassphrase(good); err != nil {
		t.Fatal(err)
	}
	if !a.HasPassphrase() {
		t.Fatal("the passphrase was not saved")
	}
	if err := a.SetPassphrase("another passphrase"); !errors.Is(err, ErrAlreadySet) {
		t.Errorf("a second passphrase replaced the first without the first being known: %v", err)
	}
	if _, _, err := a.Login("another passphrase"); !errors.Is(err, ErrWrong) {
		t.Error("the refused second passphrase works")
	}
}

func TestThePassphraseIsNotKept(t *testing.T) {
	a := newAuth(t)
	a.SetPassphrase(good)
	text, _, _ := a.store.Meta(metaKey)
	if text == "" || strings.Contains(text, good) {
		t.Errorf("the passphrase is kept as it is")
	}
	token, _, err := a.Login(good)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := a.store.SessionValid([]byte(token), a.clock); ok {
		t.Error("the session token is kept as it is; a copy of the database could sign in")
	}
}

func TestLoginAndSessions(t *testing.T) {
	a := newAuth(t)
	a.SetPassphrase(good)

	if _, _, err := a.Login("wrong passphrase"); !errors.Is(err, ErrWrong) {
		t.Fatalf("a wrong passphrase: %v", err)
	}
	token, expires, err := a.Login(good)
	if err != nil {
		t.Fatal(err)
	}
	if !expires.Equal(a.clock.Add(SessionFor)) {
		t.Errorf("the session ends at %v", expires)
	}
	other, _, _ := a.Login(good)
	if other == token {
		t.Fatal("two logins got the same token")
	}
	for _, bad := range []string{"", "x", token[:len(token)-1] + "A", token + "A", strings.Repeat("A", len(token))} {
		if bad != token && a.Valid(bad) {
			t.Errorf("a made-up token of length %d is valid", len(bad))
		}
	}
	if !a.Valid(token) || !a.Valid(other) {
		t.Fatal("a fresh session is not valid")
	}

	a.Logout(token)
	if a.Valid(token) {
		t.Error("the session is valid after signing out")
	}
	if !a.Valid(other) {
		t.Error("signing out one browser signed out another")
	}

	a.clock = a.clock.Add(SessionFor)
	if a.Valid(other) {
		t.Error("the session is valid after it expired")
	}
}

func TestWrongAttemptsLockTheLogin(t *testing.T) {
	a := newAuth(t)
	a.SetPassphrase(good)
	for i := 0; i < MaxFailures; i++ {
		if _, _, err := a.Login("wrong passphrase"); !errors.Is(err, ErrWrong) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	var locked LockedError
	if _, _, err := a.Login(good); !errors.As(err, &locked) {
		t.Fatalf("after %d wrong attempts the right passphrase was still checked: %v", MaxFailures, err)
	}
	if locked.Wait != LockFor {
		t.Errorf("wait = %v", locked.Wait)
	}

	a.clock = a.clock.Add(LockFor - time.Second)
	if _, _, err := a.Login(good); !errors.As(err, &locked) {
		t.Error("the lock ended early")
	}
	a.clock = a.clock.Add(time.Second)
	if _, _, err := a.Login("wrong passphrase"); !errors.Is(err, ErrWrong) {
		t.Fatalf("after the lock: %v", err)
	}
	if _, _, err := a.Login(good); !errors.As(err, &locked) {
		t.Error("one more wrong attempt after a lock did not lock again")
	}
	a.clock = a.clock.Add(LockFor)
	if _, _, err := a.Login(good); err != nil {
		t.Fatalf("the right passphrase after the lock: %v", err)
	}
	for i := 0; i < MaxFailures-1; i++ {
		a.Login("wrong passphrase")
	}
	if _, _, err := a.Login(good); err != nil {
		t.Errorf("a successful login did not clear the earlier wrong attempts: %v", err)
	}
}

func TestResetForgetsEverything(t *testing.T) {
	a := newAuth(t)
	a.SetPassphrase(good)
	token, _, _ := a.Login(good)
	if err := a.Reset(); err != nil {
		t.Fatal(err)
	}
	if a.HasPassphrase() || a.Valid(token) {
		t.Error("something survived the reset")
	}
	if err := a.SetPassphrase("a brand new passphrase"); err != nil {
		t.Errorf("a new passphrase after the reset: %v", err)
	}
}

func TestADamagedLoginDoesNotReopenTheFirstStart(t *testing.T) {
	a := newAuth(t)
	a.store.SetMeta(metaKey, "{not json")
	if !a.HasPassphrase() {
		t.Error("with a damaged record anyone could choose a new passphrase")
	}
	if err := a.SetPassphrase(good); !errors.Is(err, ErrAlreadySet) {
		t.Errorf("SetPassphrase: %v", err)
	}
	if _, _, err := a.Login(good); err == nil {
		t.Error("login succeeded with a damaged record")
	}
}

func TestTheSavedWorkIsUsedForChecking(t *testing.T) {
	a := newAuth(t)
	a.SetPassphrase(good)
	a.Work = 5000 // a later version asks for more work on new passphrases
	if _, _, err := a.Login(good); err != nil {
		t.Errorf("a passphrase saved with the earlier amount of work no longer opens: %v", err)
	}
}
