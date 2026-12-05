// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
)

// A sign-in never ends in silence: whatever the program does, the page
// either gets the sign-in page or a reason with the next step.

// oddClaude puts a program in place of Claude Code that does not sign in
// the way the app expects.
func oddClaude(t *testing.T, f *fixture, script string) {
	t.Helper()
	program := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	f.o.Look = func(command string) (string, bool) { return program, command == "claude" }
}

func TestASignInThatShowsNoPageIsStoppedAndSaysWhy(t *testing.T) {
	f, _ := fakeClaude(t)
	oddClaude(t, f, "echo 'Waiting for the browser'\nsleep 30\n")
	old := signInWaits
	signInWaits = 300 * time.Millisecond
	t.Cleanup(func() { signInWaits = old })
	start := time.Now()
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("the start waited %v for a program that shows nothing", time.Since(start))
	}
	s := signInNow(f)
	if s == nil || s.Running || !strings.Contains(s.Problem, "Claude Code did not show its sign-in page") || !strings.Contains(s.Problem, "Waiting for the browser") {
		t.Fatalf("after a start without a page: %+v", s)
	}
	looksEnd(t, f)
}

func TestASignInProgramThatEndsAtOnceSaysWhatItSaid(t *testing.T) {
	f, _ := fakeClaude(t)
	oddClaude(t, f, "echo 'Error: device code login is not enabled for this account' >&2\nexit 1\n")
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the end is seen", func() bool { s := signInNow(f); return s != nil && !s.Running })
	s := signInNow(f)
	if want := "Claude Code stopped before it showed a sign-in page. It said: Error: device code login is not enabled for this account"; s.Problem != want {
		t.Fatalf("problem = %q", s.Problem)
	}
	looksEnd(t, f)
}

func TestASignInProgramThatEndsAtOnceWithoutAWordStillHasAReason(t *testing.T) {
	f, _ := fakeClaude(t)
	oddClaude(t, f, "exit 1\n")
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the end is seen", func() bool { s := signInNow(f); return s != nil && !s.Running })
	if s := signInNow(f); !strings.Contains(s.Problem, "stopped before it showed a sign-in page, without saying why") {
		t.Fatalf("problem = %q", s.Problem)
	}
	looksEnd(t, f)
}

// The bug seen in the container: a Claude Code sign-in left waiting for
// its code made the Codex button answer "done" and do nothing.
func TestAnotherAgentsWaitingSignInGivesWayToTheOneAskedFor(t *testing.T) {
	f, _ := fakeClaude(t)
	fakeCodex(t, f)
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	if s := signInNow(f); s == nil || s.Engine != "claude-code" || s.Link == "" {
		t.Fatalf("Claude Code's sign-in: %+v", s)
	}
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "codex"}); err != nil {
		t.Fatal(err)
	}
	if s := signInNow(f); s == nil || s.Engine != "codex" || !s.Running || s.Link != codexLink || s.Device != codexDevice {
		t.Fatalf("after pressing Codex's button: %+v", s)
	}
	if err := f.do(t, action.Action{Type: "setup.signin.cancel"}); err != nil {
		t.Fatal(err)
	}
	looksEnd(t, f)
}
