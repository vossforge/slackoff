// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package store

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "private", "slackoff.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func TestTheDatabaseIsPrivate(t *testing.T) {
	s, path := open(t)
	if err := s.SetMeta("mode", "real"); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if dir.Mode().Perm() != 0o700 {
		t.Errorf("the data folder is open to others: %v", dir.Mode().Perm())
	}
	files, _ := os.ReadDir(filepath.Dir(path))
	if len(files) == 0 {
		t.Fatal("no database file was written")
	}
	for _, f := range files {
		info, _ := f.Info()
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s is readable by others: %v", f.Name(), info.Mode().Perm())
		}
	}
}

func TestAnOpenFileIsMadePrivateAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slackoff.db")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("a database that was readable by others stayed so: %v", info.Mode().Perm())
	}
}

func TestMeta(t *testing.T) {
	s, _ := open(t)
	if _, ok, err := s.Meta("mode"); ok || err != nil {
		t.Fatalf("a value exists before it was saved: %v", err)
	}
	s.SetMeta("mode", "demo")
	s.SetMeta("mode", "real")
	if v, ok, _ := s.Meta("mode"); !ok || v != "real" {
		t.Errorf("mode = %q", v)
	}
	s.DeleteMeta("mode")
	if _, ok, _ := s.Meta("mode"); ok {
		t.Error("a deleted value is still there")
	}
}

func TestEverythingSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slackoff.db")
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	later := now.Add(48 * time.Hour)

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.SetMeta("mode", "real")
	s.SetSecret("github", []byte{1, 2, 3}, now)
	s.SaveIntegration(Integration{ID: "github", Account: "example-login", Status: "ok", Note: "Connected", Expires: &later, Checked: &now, Connected: &now})
	s.AddSession([]byte("hash-one"), now, later)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _, _ := s.Meta("mode"); v != "real" {
		t.Error("the mode was forgotten")
	}
	if sealed, ok, _ := s.Secret("github"); !ok || !bytes.Equal(sealed, []byte{1, 2, 3}) {
		t.Error("the sealed sign-in was forgotten")
	}
	list, err := s.Integrations()
	if err != nil || len(list) != 1 {
		t.Fatalf("integrations: %v %v", list, err)
	}
	got := list[0]
	if got.Account != "example-login" || got.Status != "ok" || got.Expires == nil || !got.Expires.Equal(later) || got.Connected == nil || !got.Connected.Equal(now) {
		t.Errorf("the integration came back changed: %+v", got)
	}
	if ok, _ := s.SessionValid([]byte("hash-one"), now); !ok {
		t.Error("the session was forgotten")
	}
}

func TestSecretsAndIntegrations(t *testing.T) {
	s, _ := open(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	if _, ok, _ := s.Secret("github"); ok {
		t.Fatal("a secret exists before it was saved")
	}
	s.SetSecret("github", []byte("first"), now)
	s.SetSecret("github", []byte("second"), now)
	if sealed, _, _ := s.Secret("github"); string(sealed) != "second" {
		t.Error("saving again did not replace the earlier value")
	}

	s.SaveIntegration(Integration{ID: "github", Status: "ok"})
	s.SaveIntegration(Integration{ID: "github", Status: "expired", Note: "Sign in again"})
	list, _ := s.Integrations()
	if len(list) != 1 || list[0].Status != "expired" || list[0].Expires != nil {
		t.Errorf("integrations = %+v", list)
	}

	s.SetSecret("other", []byte("keep"), now)
	if err := s.Disconnect("github", "github"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Secret("github"); ok {
		t.Error("the sign-in stayed after disconnecting")
	}
	if list, _ := s.Integrations(); len(list) != 0 {
		t.Error("the integration stayed after disconnecting")
	}
	if _, ok, _ := s.Secret("other"); !ok {
		t.Error("disconnecting one thing removed another's sign-in")
	}
}

func TestSessionsExpire(t *testing.T) {
	s, _ := open(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	s.AddSession([]byte("short"), now, now.Add(time.Hour))
	s.AddSession([]byte("long"), now, now.Add(48*time.Hour))

	valid := func(hash string, at time.Time) bool {
		ok, err := s.SessionValid([]byte(hash), at)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !valid("short", now) || !valid("long", now) {
		t.Fatal("fresh sessions are not valid")
	}
	if valid("unknown", now) {
		t.Error("an unknown session is valid")
	}
	at := now.Add(time.Hour)
	if valid("short", at) {
		t.Error("a session is valid at the moment it expires")
	}
	s.PruneSessions(at)
	if !valid("long", at) {
		t.Error("pruning removed a session that has not expired")
	}
	s.DeleteSession([]byte("long"))
	if valid("long", at) {
		t.Error("an ended session is still valid")
	}
	s.AddSession([]byte("a"), now, now.Add(time.Hour))
	s.AddSession([]byte("b"), now, now.Add(time.Hour))
	s.DeleteSessions()
	if valid("a", now) || valid("b", now) {
		t.Error("ending every session left one behind")
	}
}

func TestADatabaseFromANewerVersionIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slackoff.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.SetMeta("mode", "real")
	s.Close()

	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA user_version = 999`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "newer version") {
		t.Errorf("a database from a newer version was opened: %v", err)
	}
}

func TestAFileThatIsNotADatabaseIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slackoff.db")
	os.WriteFile(path, []byte(strings.Repeat("this is not a database. ", 200)), 0o600)
	if _, err := Open(path); err == nil {
		t.Error("a file that is not a database was opened")
	}
}
