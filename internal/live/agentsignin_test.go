// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
)

const (
	codexLink   = "https://auth.openai.com/codex/device"
	codexDevice = "ABCD-12345"
)

// fakeCodex is a program that signs in as Codex does with a device code:
// it prints a link and a one-time code, then waits until the owner is done
// on that page, which the test says by making the file "approved".
func fakeCodex(t *testing.T, f *fixture) (approve func(), mark string) {
	t.Helper()
	dir := t.TempDir()
	mark = filepath.Join(dir, "signed")
	approved := filepath.Join(dir, "approved")
	script := `#!/bin/sh
[ "$1 $2" = "login --device-auth" ] || { echo "unexpected: $*"; exit 2; }
echo "Follow these steps to sign in with ChatGPT using device code authorization:"
echo
echo "1. Open this link in your browser and sign in to your account"
printf '   \033[94m` + codexLink + `\033[0m\n'
echo
printf '2. Enter this one-time code \033[90m(expires in 15 minutes)\033[0m\n'
printf '   \033[94m` + codexDevice + `\033[0m\n'
while [ ! -e "` + approved + `" ]; do sleep 0.05; done
: > "` + mark + `"
echo "Successfully logged in"
`
	program := filepath.Join(dir, "codex")
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	look, signed := f.o.Look, f.o.SignedIn
	f.o.Look = func(command string) (string, bool) {
		if command == "codex" {
			return program, true
		}
		return look(command)
	}
	f.o.SignedIn = func(ctx context.Context, engine, path string) string {
		if engine != "codex" {
			return signed(ctx, engine, path)
		}
		if _, err := os.Stat(mark); err == nil {
			return agents.SignedYes
		}
		return agents.SignedNone
	}
	f.mu.Lock()
	f.engines[1].Installed = true
	f.mu.Unlock()
	return func() { _ = os.WriteFile(approved, nil, 0o600) }, mark
}

func engineInfo(f *fixture, id string) model.EngineInfo {
	for _, e := range f.Facts().Setup.Engines {
		if e.ID == id {
			return e
		}
	}
	return model.EngineInfo{}
}

func looksEnd(t *testing.T, f *fixture) {
	t.Helper()
	until(t, "the looks end", func() bool { return !f.feeding(plugFeed) && !f.feeding(signFeed) })
}

func TestCodexSaysItIsNotSignedInAndSignsInFromThePageWithADeviceCode(t *testing.T) {
	f, _ := fakeClaude(t)
	approve, mark := fakeCodex(t, f)
	until(t, "Codex is seen not signed in", func() bool { return engineInfo(f, "codex").Signed == agents.SignedNone })
	looksEnd(t, f)
	if a := access(f.Facts(), "codex"); a.Status != model.AccessOff || a.Note != "Not signed in." || a.Fix != "" {
		t.Errorf("the System page says %+v", a)
	}

	if err := f.do(t, action.Action{Type: "setup.signin", ID: "codex"}); err != nil {
		t.Fatal(err)
	}
	s := signInNow(f)
	if s == nil || !s.Running || s.Engine != "codex" || s.Link != codexLink || s.Device != codexDevice || s.Asks {
		t.Fatalf("after the start: %+v", s)
	}
	if err := f.do(t, action.Action{Type: "setup.signin.code", Secret: goodCode}); err == nil {
		t.Error("a code was pasted into a sign-in that asks for none")
	}
	approve()
	until(t, "the sign-in ends", func() bool { return signInNow(f) == nil })
	if _, err := os.Stat(mark); err != nil {
		t.Fatal("the program did not finish")
	}
	until(t, "the step sees the sign-in", func() bool { return engineInfo(f, "codex").Signed == agents.SignedYes })
	looksEnd(t, f)
	if a := access(f.Facts(), "codex"); a.Status != model.AccessOk {
		t.Errorf("after signing in the System page says %+v", a)
	}
}

func TestACodexSignInCanBeCancelled(t *testing.T) {
	f, _ := fakeClaude(t)
	fakeCodex(t, f)
	if err := f.do(t, action.Action{Type: "setup.signin", ID: "codex"}); err != nil {
		t.Fatal(err)
	}
	if s := signInNow(f); s == nil || s.Device != codexDevice {
		t.Fatalf("after the start: %+v", s)
	}
	if err := f.do(t, action.Action{Type: "setup.signin.cancel"}); err != nil {
		t.Fatal(err)
	}
	if s := signInNow(f); s != nil {
		t.Fatalf("after cancelling: %+v", s)
	}
	looksEnd(t, f)
}

func TestGeminiIsSignedInWithAKeyKeptSealed(t *testing.T) {
	const good = "example-gemini-0123456789-abcdef"
	f, _ := fakeClaude(t)
	signed := f.o.SignedIn
	f.o.SignedIn = func(ctx context.Context, engine, path string) string {
		if engine == "gemini" {
			return agents.SignedNone
		}
		return signed(ctx, engine, path)
	}
	look := f.o.Look
	f.o.Look = func(command string) (string, bool) {
		if command == "gemini" {
			return "/bin/gemini", true
		}
		return look(command)
	}
	var asked []string
	f.o.CheckGeminiKey = func(_ context.Context, k string) error {
		asked = append(asked, k)
		if k != good {
			return errKeyRefused
		}
		return nil
	}
	f.mu.Lock()
	f.engines = append(f.engines, agents.Found{ID: "gemini", Name: "Gemini", Command: "gemini", Installed: true, ReadsOnly: true})
	f.mu.Unlock()

	until(t, "Gemini is seen not signed in", func() bool { return engineInfo(f, "gemini").Signed == agents.SignedNone })
	looksEnd(t, f)
	if a := access(f.Facts(), "gemini"); a.Status != model.AccessOff || a.Note != "Not signed in." || a.Fix != "" {
		t.Errorf("the System page says %+v", a)
	}

	wrong := "example-wrong-0123456789-abcdef"
	err := f.do(t, action.Action{Type: "setup.agentkey", ID: "gemini", Secret: wrong})
	if err == nil || strings.Contains(err.Error(), wrong) || f.keySaved("gemini") {
		t.Fatalf("a wrong key: %v, saved %v", err, f.keySaved("gemini"))
	}
	if err := f.do(t, action.Action{Type: "setup.agentkey", ID: "codex", Secret: good}); err == nil {
		t.Error("Codex took a key here")
	}
	if err := f.do(t, action.Action{Type: "setup.agentkey", ID: "gemini", Secret: "  " + good + "\n"}); err != nil {
		t.Fatal(err)
	}
	if asked[len(asked)-1] != good {
		t.Error("the key was not checked as it was given")
	}
	until(t, "the step sees the key", func() bool { e := engineInfo(f, "gemini"); return e.KeySaved && e.Signed == agents.SignedYes })
	looksEnd(t, f)
	if env := f.agentEnv("gemini"); len(env) != 1 || env[0] != agents.GeminiKeys[0]+"="+good {
		t.Error("Gemini is not started with its key")
	}
	if len(f.agentEnv("claude-code")) != 0 {
		t.Error("another agent is given Gemini's key")
	}
	sealed, _, _ := f.store.Secret(geminiKeyName)
	facts, _ := json.Marshal(f.Facts())
	if strings.Contains(string(sealed), good) || strings.Contains(string(facts), good) {
		t.Error("the key is kept or shown in the open")
	}

	if err := f.do(t, action.Action{Type: "setup.agentkey.remove", ID: "gemini"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the key is gone", func() bool { e := engineInfo(f, "gemini"); return !e.KeySaved && e.Signed == agents.SignedNone })
	looksEnd(t, f)
}

// problems are the accesses the sidebar badge counts and the banners name.
func problems(f model.Facts) []model.Access {
	var out []model.Access
	for _, a := range f.Accesses {
		if a.Status == model.AccessExpired {
			out = append(out, a)
		}
	}
	return out
}

func TestAnAgentThatIsNotTheMainOneIsNeverAProblem(t *testing.T) {
	f, claudeSigned := fakeClaude(t)
	if err := os.WriteFile(claudeSigned, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fakeCodex(t, f)
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	until(t, "Codex is seen not signed in", func() bool { return engineInfo(f, "codex").Signed == agents.SignedNone })
	looksEnd(t, f)
	facts := f.Facts()
	if p := problems(facts); len(p) != 0 {
		t.Errorf("with Claude Code as the main agent, these are problems: %+v", p)
	}
	if a := access(facts, "codex"); a.Status != model.AccessOff || a.Note != "Not signed in." || a.Fix != "" {
		t.Errorf("Codex, not the main agent, says %+v", a)
	}
}

func TestTheMainAgentNotSignedInIsAProblem(t *testing.T) {
	f, _ := fakeClaude(t)
	fakeCodex(t, f)
	until(t, "Codex is seen not signed in", func() bool { return engineInfo(f, "codex").Signed == agents.SignedNone })
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "codex"}); err != nil {
		t.Fatal(err)
	}
	looksEnd(t, f)
	a := access(f.Facts(), "codex")
	if a.Status != model.AccessExpired || a.Note != "Installed, but not signed in." || a.Fix == "" {
		t.Errorf("Codex, the main agent, says %+v", a)
	}
	if p := problems(f.Facts()); len(p) != 1 || p[0].ID != "codex" {
		t.Errorf("the problems are %+v", p)
	}
}
