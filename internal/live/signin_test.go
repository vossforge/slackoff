// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
)

const (
	fakeLink = "https://claude.ai/oauth/authorize?code=true&state=example"
	goodCode = "example-good-code-123"
)

// fakeClaude is a program that signs in as Claude Code does: it prints a
// link, waits for the code and accepts one code only. Signed in, it
// leaves a mark that the fake "auth status" reads.
func fakeClaude(t *testing.T) (*fixture, string) {
	t.Helper()
	dir := t.TempDir()
	mark := filepath.Join(dir, "signed")
	script := `#!/bin/sh
[ "$1 $2 $3" = "auth login --claudeai" ] || { echo "unexpected: $*"; exit 2; }
echo "Opening browser to sign in…"
echo "If the browser didn't open, visit:"
printf '\033]8;;` + fakeLink + `\a` + fakeLink + `\033]8;;\a\n'
printf 'Paste code here if prompted > '
read code || exit 3
if [ "$code" = "` + goodCode + `" ]; then : > "` + mark + `"; echo "Login successful."; exit 0; fi
echo "Couldn't log in: That code wasn't accepted ($code)."
exit 1
`
	program := filepath.Join(dir, "claude")
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	f := newLive(t)
	f.o.Look = func(command string) (string, bool) { return program, command == "claude" }
	f.o.SignedIn = func(_ context.Context, engine, _ string) string {
		if engine != "claude-code" {
			return agents.SignedUnknown
		}
		if _, err := os.Stat(mark); err == nil {
			return agents.SignedClaudeAI
		}
		return agents.SignedNone
	}
	return f, mark
}

func signInNow(f *fixture) *model.AgentSignIn { return f.Facts().Setup.SignIn }

func TestClaudeCodeSignsInFromThePageWithTheCodeThePageShows(t *testing.T) {
	f, mark := fakeClaude(t)
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	s := signInNow(f)
	if s == nil || !s.Running || s.Link != fakeLink {
		t.Fatalf("after the start: %+v", s)
	}
	until(t, "the program asks for the code", func() bool { s := signInNow(f); return s != nil && s.Asks })

	// A second start while one runs keeps the one that runs.
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "claude-code"}); err != nil || signInNow(f).Link != fakeLink {
		t.Fatalf("a second start: %v, %+v", err, signInNow(f))
	}

	// A wrong code: the program's own word is shown, without the code.
	wrong := "example-wrong-code-456"
	if err := f.do(t, action.Action{Type: "setup.signin.code", Secret: wrong}); err != nil {
		t.Fatal(err)
	}
	until(t, "the wrong code is answered", func() bool { s := signInNow(f); return s != nil && !s.Running })
	s = signInNow(f)
	if !strings.Contains(s.Problem, "wasn't accepted") || strings.Contains(s.Problem, wrong) || s.Link != "" {
		t.Fatalf("after a wrong code: %+v", s)
	}
	if err := f.do(t, action.Action{Type: "setup.signin.code", Secret: goodCode}); err == nil {
		t.Error("a code was taken while no sign-in waited for one")
	}

	// Again, with the right code: signed in, and the step says so.
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "setup.signin.code", Secret: goodCode}); err != nil {
		t.Fatal(err)
	}
	until(t, "the sign-in ends", func() bool { return signInNow(f) == nil })
	if _, err := os.Stat(mark); err != nil {
		t.Fatal("the program was not given the code")
	}
	until(t, "the step sees the sign-in", func() bool {
		for _, e := range f.Facts().Setup.Engines {
			if e.ID == "claude-code" {
				return e.Signed == agents.SignedClaudeAI
			}
		}
		return false
	})
	until(t, "the looks end", func() bool { return !f.feeding(plugFeed) && !f.feeding(signFeed) })
}

func TestASignInCanBeCancelledAndEndsByItself(t *testing.T) {
	f, _ := fakeClaude(t)
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the link is there", func() bool { s := signInNow(f); return s != nil && s.Link != "" })
	if err := f.do(t, action.Action{Type: "setup.signin.cancel"}); err != nil {
		t.Fatal(err)
	}
	if s := signInNow(f); s != nil {
		t.Fatalf("after cancelling: %+v", s)
	}

	old := SignInFor
	SignInFor = 300 * time.Millisecond
	t.Cleanup(func() { SignInFor = old })
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the sign-in ends by itself", func() bool { s := signInNow(f); return s != nil && !s.Running })
	if s := signInNow(f); !strings.Contains(s.Problem, "too long") {
		t.Fatalf("after waiting too long: %+v", s)
	}
	until(t, "the looks end", func() bool { return !f.feeding(plugFeed) && !f.feeding(signFeed) })
}

func TestGeminiDoesNotSignInFromThePageButTakesAKey(t *testing.T) {
	f, _ := fakeClaude(t)
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "gemini"}); err == nil {
		t.Error("Gemini was started signing in from the page")
	}
}

func TestTheSignInPageIsTakenOnlyFromClaudeOrAnthropic(t *testing.T) {
	for out, want := range map[string]string{
		"visit:\n" + fakeLink + "\nPaste code here if prompted > ": fakeLink,
		"\x1b]8;;" + fakeLink + "\x07" + fakeLink + "\x1b]8;;\x07": fakeLink,
		"visit https://example.com/oauth?x=1":                      "",
		"visit https://claude.ai.example.com/oauth":                "",
		"https://console.anthropic.com/oauth/authorize?x=1 then":   "https://console.anthropic.com/oauth/authorize?x=1",
	} {
		if got := signInLink(out, signInWays["claude-code"].hosts); got != want {
			t.Errorf("signInLink(%q) = %q, want %q", out, got, want)
		}
	}
	if got := signInLink("visit https://chatgpt.com.example.net/device", signInWays["codex"].hosts); got != "" {
		t.Errorf("a look-alike page was taken: %q", got)
	}
	if got := signInProblem("Paste code here if prompted > Couldn't log in: bad secret-123.\n", "secret-123"); got != "Couldn't log in: bad ….\n"[:len("Couldn't log in: bad ….")] {
		t.Errorf("problem = %q", got)
	}
}
