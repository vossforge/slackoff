// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package agents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

func TestConnectorNamesKeepOnlyTheNames(t *testing.T) {
	claude := "Checking MCP server health…\n\nclaude.ai Slack: https://mcp.example.test/slack - ✓ Connected\nlinear: npx -y linear-mcp --token=abc - ✗ Failed to connect\nlinear: again - ✓ Connected\n"
	got := ConnectorNames("claude-code", claude)
	if strings.Join(got, "|") != "claude.ai Slack|linear" {
		t.Errorf("claude: %q", got)
	}
	for _, n := range got {
		if strings.Contains(n, "token") || strings.Contains(n, "http") {
			t.Errorf("more than a name was kept: %q", n)
		}
	}
	codex := "Name    Command  Args  Env\n----    -------  ----  ---\nslack   npx      -y    TOKEN=*****\njira    uvx      jira  -\n"
	if got := ConnectorNames("codex", codex); strings.Join(got, "|") != "slack|jira" {
		t.Errorf("codex: %q", got)
	}
	for _, none := range []string{"No MCP servers configured. Use `claude mcp add` to add a server.", ""} {
		if got := ConnectorNames("claude-code", none); len(got) != 0 {
			t.Errorf("%q gave %q", none, got)
		}
	}
	if got := ConnectorNames("codex", "No MCP servers configured yet. Try `codex mcp add my-tool`."); len(got) != 0 {
		t.Errorf("codex with none: %q", got)
	}
	if ToolPrefix("claude.ai Slack") != "mcp__claude_ai_Slack" || ToolPrefix("jira-cloud") != "mcp__jira-cloud" {
		t.Errorf("tool prefixes: %s %s", ToolPrefix("claude.ai Slack"), ToolPrefix("jira-cloud"))
	}
}

func TestConnectorStatesAreRead(t *testing.T) {
	out := "Checking MCP server health…\n\nclaude.ai Linear: https://mcp.linear.app/mcp - ✔ Connected\n" +
		"claude.ai Slack: https://mcp.example.test/slack - ! Needs authentication\n" +
		"sentry: npx sentry-mcp --key=abc - ✘ Failed to connect\n" +
		"team: .mcp.json - ⏸ Pending approval (run `claude` to approve)\n" +
		"docs: https://docs.example.test/mcp - ! Connected · tools fetch failed\n"
	got := ConnectorList("claude-code", out)
	want := []Connector{{"claude.ai Linear", PlugReady}, {"claude.ai Slack", PlugSignIn}, {"sentry", PlugFailed}, {"team", PlugOff}, {"docs", PlugFailed}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if !got[0].FromClaudeAI() || got[2].FromClaudeAI() || !got[0].Usable() || got[1].Usable() {
		t.Error("claude.ai or usable is read wrong")
	}
}

func TestHowClaudeCodeIsSignedInIsRead(t *testing.T) {
	for out, want := range map[string]string{
		`{"loggedIn": true, "authMethod": "claude.ai", "apiProvider": "firstParty"}`:     SignedClaudeAI,
		`{"loggedIn": true, "authMethod": "api_key", "apiProvider": "firstParty"}`:       SignedOther,
		`{"loggedIn": true, "authMethod": "oauth_token", "apiProvider": "firstParty"}`:   SignedOther,
		`{"loggedIn": true, "authMethod": "claude.ai", "apiProvider": "bedrock"}`:        SignedOther,
		`{"loggedIn": false, "authMethod": "none", "apiProvider": "firstParty"}`:         SignedNone,
		`{"loggedIn": true, "authMethod": "something new", "apiProvider": "firstParty"}`: SignedUnknown,
		"Not logged in. Run claude auth login to authenticate.":                          SignedUnknown,
	} {
		if got := SignInKind(out); got != want {
			t.Errorf("%s: got %q, want %q", out, got, want)
		}
	}
	d := Detector{Run: func(_ context.Context, _ string, args ...string) (string, error) {
		if strings.Join(args, " ") != "auth status --json" {
			t.Errorf("asked %v", args)
		}
		return `{"loggedIn": true, "authMethod": "claude.ai"}`, nil
	}}
	if d.SignedIn(context.Background(), "claude-code", "/bin/claude") != SignedClaudeAI {
		t.Error("SignedIn")
	}
}

func TestHowCodexIsSignedInIsRead(t *testing.T) {
	for out, want := range map[string]string{
		"Not logged in\n":                                SignedNone,
		"Logged in using ChatGPT\n":                      SignedYes,
		"Logged in using an API key - sk-proj-***ABCD\n": SignedOther, // pays as it goes: no plan limits
		"something else":                                 SignedUnknown,
	} {
		d := Detector{Run: func(_ context.Context, _ string, args ...string) (string, error) {
			if strings.Join(args, " ") != "login status" {
				t.Errorf("asked %v", args)
			}
			return out, errors.New("exit status 1")
		}}
		if got := d.SignedIn(context.Background(), "codex", "/bin/codex"); got != want {
			t.Errorf("%q: got %q, want %q", out, got, want)
		}
	}
}

func TestHowGeminiIsSignedInIsSeen(t *testing.T) {
	for _, k := range GeminiKeys {
		t.Setenv(k, "")
	}
	home := t.TempDir()
	d := Detector{Home: home}
	if got := d.SignedIn(context.Background(), "gemini", "/bin/gemini"); got != SignedNone {
		t.Errorf("nothing there: %q", got)
	}
	if got := d.SignedIn(context.Background(), "gemini", "/bin/agy"); got != SignedUnknown {
		t.Errorf("agy: %q", got)
	}
	if err := os.MkdirAll(filepath.Join(home, ".gemini"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".gemini", "oauth_creds.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := d.SignedIn(context.Background(), "gemini", "/bin/gemini"); got != SignedYes {
		t.Errorf("signed in with Google: %q", got)
	}
	t.Setenv("GEMINI_API_KEY", "example-key")
	if got := (Detector{Home: t.TempDir()}).SignedIn(context.Background(), "gemini", "/bin/gemini"); got != SignedYes {
		t.Errorf("a key in the environment: %q", got)
	}
}

func TestListingConnectorsAsksTheAgent(t *testing.T) {
	d := Detector{Run: func(_ context.Context, path string, args ...string) (string, error) {
		if path != "/bin/claude" || strings.Join(args, " ") != "mcp list" {
			t.Errorf("unexpected call: %s %v", path, args)
		}
		return "slack: https://example.test - ✓ Connected\n", nil
	}}
	if got, err := d.ListConnectors(context.Background(), "claude-code", "/bin/claude"); err != nil || len(got) != 1 || got[0] != (Connector{Name: "slack", State: PlugReady}) {
		t.Errorf("%q %v", got, err)
	}
	broken := Detector{Run: func(context.Context, string, ...string) (string, error) { return "", errors.New("no") }}
	if _, err := broken.ListConnectors(context.Background(), "codex", "/bin/codex"); err == nil {
		t.Error("a failed listing was taken as no connectors")
	}
}
