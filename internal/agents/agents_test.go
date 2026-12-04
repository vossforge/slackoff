// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package agents

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	d := Detector{
		Look: func(command string) (string, bool) {
			if command == "claude" {
				return "/somewhere/claude", true
			}
			return "", false
		},
		Run: func(_ context.Context, path string, args ...string) (string, error) {
			if path != "/somewhere/claude" || len(args) != 1 || args[0] != "--version" {
				t.Errorf("unexpected call: %s %v", path, args)
			}
			return "2.1.0 (Claude Code)\nsecond line\n", nil
		},
	}
	got := d.Detect()
	if len(got) != len(Engines) {
		t.Fatalf("got %d engines", len(got))
	}
	claude, codex := got[0], got[1]
	if claude.ID != "claude-code" || !claude.Installed || claude.Version != "2.1.0" {
		t.Errorf("claude = %+v", claude)
	}
	if codex.ID != "codex" || codex.Installed || codex.Version != "" {
		t.Errorf("an engine that is not installed was reported as found: %+v", codex)
	}
}

func TestAnEngineIsFoundThroughAnyOfItsPrograms(t *testing.T) {
	only := func(have string) Detector {
		return Detector{
			Look: func(command string) (string, bool) { return "/somewhere/" + command, command == have },
			Run:  func(context.Context, string, ...string) (string, error) { return "1.5.7\n", nil },
		}
	}
	for have, want := range map[string]string{"agy": "agy", "gemini": "gemini", "claude": ""} {
		got := only(have).Detect()[2]
		if got.ID != "gemini" || !got.ReadsOnly || got.Installed != (want != "") || (want != "" && got.Command != want) {
			t.Errorf("with only %s: %+v", have, got)
		}
	}
	e, _ := Known("gemini")
	if path, ok := e.Program(func(command string) (string, bool) { return "/both/" + command, true }); !ok || path != "/both/agy" {
		t.Errorf("with both programs the newer one is used: %s", path)
	}
}

func TestAnEngineThatDoesNotAnswerIsStillFound(t *testing.T) {
	d := Detector{
		Look: func(string) (string, bool) { return "/somewhere/tool", true },
		Run:  func(context.Context, string, ...string) (string, error) { return "", errors.New("timed out") },
	}
	for _, f := range d.Detect() {
		if !f.Installed || f.Version != "" {
			t.Errorf("%+v", f)
		}
	}
}

func TestCleanVersion(t *testing.T) {
	cases := map[string]string{
		"1.2.3\n":                    "1.2.3",
		"  codex-cli 0.9.0  \nmore":  "0.9.0",
		"2.1.3 (Some Agent)":         "2.1.3",
		"\x1b[32m1.0\x1b[0m":         "[32m1.0[0m",
		"":                           "",
		strings.Repeat("9", 100):     strings.Repeat("9", maxVersion),
		"tab\there":                  "tabhere",
		"\n\nonly after blank lines": "only after blank lines",
	}
	for in, want := range cases {
		if got := cleanVersion(in); got != want {
			t.Errorf("cleanVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKnown(t *testing.T) {
	if e, ok := Known("codex"); !ok || e.Command != "codex" {
		t.Errorf("codex: %+v %v", e, ok)
	}
	if _, ok := Known("something-else"); ok {
		t.Error("an unknown engine is known")
	}
}
