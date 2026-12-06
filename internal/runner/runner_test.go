// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fake writes a stand-in for an agent's program: it records how it was
// called and what it was told, prints the given lines and ends with code.
type fake struct{ path string }

func newFake(t *testing.T, name, output string, code int, sleep bool) fake {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$0.args\"\ncat > \"$0.in\"\ncat \"$0.out\"\n"
	if sleep {
		script += "sleep 30\n"
	}
	if code != 0 {
		script += "echo 'something broke --token=hidden' >&2\necho 'the last line' >&2\n"
	}
	script += "exit " + strconv.Itoa(code) + "\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".out", []byte(output), 0o600); err != nil {
		t.Fatal(err)
	}
	return fake{path}
}

func (f fake) read(t *testing.T, suffix string) string {
	t.Helper()
	b, err := os.ReadFile(f.path + suffix)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const claudeAnswer = `{"type":"system","subtype":"init","session_id":"s-1","tools":["Read"]}
{"type":"assistant","message":{"content":[{"type":"text","text":"Let me look."},{"type":"tool_use","name":"Read","input":{"file_path":"/work/app/main.go"}}],"usage":{"input_tokens":10,"output_tokens":5,"cache_creation_input_tokens":100,"cache_read_input_tokens":2000}}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"package main"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"go test ./... -token=secret","description":"Run the tests"}},{"type":"tool_use","name":"TodoWrite","input":{}},{"type":"tool_use","name":"mcp__team_chat__search","input":{}}],"usage":{"input_tokens":20,"output_tokens":30,"cache_creation_input_tokens":50,"cache_read_input_tokens":2100}}}
not json at all
{"type":"result","subtype":"success","is_error":false,"result":"  The tests pass.  ","session_id":"s-1","usage":{"input_tokens":30,"output_tokens":35,"cache_creation_input_tokens":150,"cache_read_input_tokens":4100}}
`

func TestClaudeCodeAnswerStepsAndHowItIsAsked(t *testing.T) {
	f := newFake(t, "claude", claudeAnswer, 0, false)
	var live []string
	res, err := Run(context.Background(), Request{
		Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Session: "s-0", Prompt: "Do the tests pass? my-secret-words",
		Rules: "Never push.", Model: "opus", Effort: "high", Access: ReadOnly,
	}, func(s string) { live = append(live, s) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Answer != "The tests pass." || res.Session != "s-1" {
		t.Errorf("answer %q, session %q", res.Answer, res.Session)
	}
	want := []string{"Read main.go", "Run the tests", "Used team chat"}
	if strings.Join(res.Steps, "|") != strings.Join(want, "|") || strings.Join(live, "|") != strings.Join(want, "|") {
		t.Errorf("steps %q, shown while working %q, want %q", res.Steps, live, want)
	}
	if res.Tokens != 30+35+150 || res.Context != 20+30+50+2100 {
		t.Errorf("tokens %d, context %d", res.Tokens, res.Context)
	}
	args := f.read(t, ".args")
	for _, must := range []string{"-p\n", "stream-json", "--resume\ns-0\n", "--model\nopus\n", "--effort\nhigh\n", "--append-system-prompt\nNever push.\n", "dontAsk", "Bash(git push:*)"} {
		if !strings.Contains(args, must) {
			t.Errorf("the program was not started with %q:\n%s", must, args)
		}
	}
	if strings.Contains(args, "my-secret-words") || strings.Contains(args, "acceptEdits") {
		t.Errorf("the request showed in the arguments, or a read-only run could edit:\n%s", args)
	}
	if got := f.read(t, ".in"); got != "Do the tests pass? my-secret-words" {
		t.Errorf("the request on standard input was %q", got)
	}
}

func TestMoreFoldersAnAgentMayRead(t *testing.T) {
	notes := t.TempDir()
	claude := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: claude.path, Dir: t.TempDir(), Prompt: "Who decides?", Also: []string{notes}}, nil); err != nil {
		t.Fatal(err)
	}
	if args := claude.read(t, ".args"); !strings.Contains(args, "--add-dir\n"+notes+"\n--disallowedTools") || strings.Contains(args, "acceptEdits") {
		t.Errorf("the folder was not named, or the run could edit:\n%s", args)
	}
	// Codex reads any folder in its read-only sandbox, so nothing is added and nothing becomes writable.
	cx := newFake(t, "codex", codexAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "codex", Program: cx.path, Dir: t.TempDir(), Prompt: "Who decides?", Also: []string{notes}}, nil); err != nil {
		t.Fatal(err)
	}
	if args := cx.read(t, ".args"); strings.Contains(args, "add-dir") || !strings.Contains(args, "read-only") {
		t.Errorf("codex was started with:\n%s", args)
	}
}

func TestAWritingRunMayEditButNeverPush(t *testing.T) {
	f := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Fix it", Access: Write}, nil); err != nil {
		t.Fatal(err)
	}
	args := f.read(t, ".args")
	if !strings.Contains(args, "acceptEdits") || !strings.Contains(args, "Bash(git push:*)") || strings.Contains(args, "--resume") {
		t.Errorf("wrong arguments for a new writing run:\n%s", args)
	}
}

// denied reads Claude Code's rules as it does: "x:*" is every command that
// begins with x, a "*" elsewhere stands for anything, and the rest is the
// whole command.
func denied(rules []string, cmd string) bool {
	for _, r := range rules {
		p, ok := strings.CutPrefix(r, "Bash(")
		if !ok {
			continue
		}
		p = strings.TrimSuffix(p, ")")
		if pre, ok := strings.CutSuffix(p, ":*"); ok {
			if strings.HasPrefix(cmd, pre) {
				return true
			}
			continue
		}
		parts := strings.Split(p, "*")
		for i := range parts {
			parts[i] = regexp.QuoteMeta(parts[i])
		}
		if regexp.MustCompile("^" + strings.Join(parts, ".*") + "$").MatchString(cmd) {
			return true
		}
	}
	return false
}

// A run that builds a task may push its own branch, and nothing else: not
// the default branch by any name, not with force, not by deleting.
func TestAWritingRunPushesItsOwnBranchOnly(t *testing.T) {
	f := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Build it", Access: Write, Push: "agent/a-1-cart", Protected: "trunk"}, nil); err != nil {
		t.Fatal(err)
	}
	args := f.read(t, ".args")
	if strings.Contains(args, "Bash(git push:*)") || !strings.Contains(args, "Bash(gh pr create:*)") || !strings.Contains(args, "Bash(gh pr merge:*)") || !strings.Contains(args, "Bash(gh api:*)") {
		t.Fatalf("wrong refusals for a run that may push:\n%s", args)
	}
	rules := pushRefused(Request{Access: Write, Push: "agent/a-1-cart", Protected: "trunk"})
	for _, cmd := range []string{
		"git push origin main", "git push origin master", "git push -u origin main", "git push origin HEAD:main", "git push origin agent/a-1-cart:main",
		"git push origin trunk", "git push origin HEAD:trunk", "git push origin HEAD:refs/heads/trunk", "git push upstream trunk",
		"git push --force origin agent/a-1-cart", "git push -f origin agent/a-1-cart", "git push origin agent/a-1-cart --force", "git push origin +agent/a-1-cart",
		"git push --force-with-lease origin agent/a-1-cart", "git push origin --delete agent/a-1-cart", "git push origin :agent/a-1-cart",
		"git push --no-verify origin agent/a-1-cart", "git push origin agent/a-1-cart --no-verify", "git push", "git push --mirror origin", "git push --tags origin",
		"git -c core.hooksPath=/dev/null push origin agent/a-1-cart", "git config core.hooksPath /dev/null", "git config slackoff.protected nothing",
	} {
		if !denied(rules, cmd) {
			t.Errorf("not refused: %s", cmd)
		}
	}
	for _, cmd := range []string{"git push origin agent/a-1-cart", "git push -u origin agent/a-1-cart", "git push origin HEAD:agent/a-1-cart", "git status", "git commit -m fix"} {
		if denied(rules, cmd) {
			t.Errorf("refused: %s", cmd)
		}
	}
	// without a branch of its own, or reading only, nothing is pushed at all
	for _, req := range []Request{{Access: Write}, {Push: "agent/a-1-cart"}} {
		if r := pushRefused(req); !denied(r, "git push origin agent/a-1-cart") {
			t.Errorf("%+v may push", req)
		}
	}
}

const codexAnswer = `{"type":"thread.started","thread_id":"t-9"}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"i1","type":"reasoning","text":"thinking"}}
{"type":"item.completed","item":{"id":"i2","type":"command_execution","command":"bash -lc 'git status --short'","exit_code":0}}
{"type":"item.completed","item":{"id":"i3","type":"file_change"}}
{"type":"item.completed","item":{"id":"i4","type":"agent_message","text":"Working on it."}}
{"type":"item.completed","item":{"id":"i5","type":"agent_message","text":"Done: one file changed."}}
{"type":"turn.completed","usage":{"input_tokens":900,"cached_input_tokens":600,"output_tokens":40}}
`

func TestCodexAnswerAndRulesOnlyInANewConversation(t *testing.T) {
	f := newFake(t, "codex", codexAnswer, 0, false)
	res, err := Run(context.Background(), Request{Engine: "codex", Program: f.path, Dir: t.TempDir(), Prompt: "Change it", Rules: "Never push.", Access: Write, Effort: "low"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Answer != "Done: one file changed." || res.Session != "t-9" || strings.Join(res.Steps, "|") != "Ran git|Edited files" {
		t.Errorf("answer %q, session %q, steps %q", res.Answer, res.Session, res.Steps)
	}
	if res.Tokens != 340 || res.Context != 940 {
		t.Errorf("tokens %d, context %d", res.Tokens, res.Context)
	}
	if args := f.read(t, ".args"); !strings.Contains(args, "exec\n--json\n") || !strings.Contains(args, "workspace-write") || !strings.Contains(args, `model_reasoning_effort="low"`) || strings.Contains(args, "resume") {
		t.Errorf("wrong arguments for a new conversation:\n%s", args)
	}
	if in := f.read(t, ".in"); !strings.HasPrefix(in, "Never push.") || !strings.HasSuffix(in, "Change it") {
		t.Errorf("a new conversation did not start with the rules: %q", in)
	}

	if _, err := Run(context.Background(), Request{Engine: "codex", Program: f.path, Dir: t.TempDir(), Session: "t-9", Prompt: "And now?", Rules: "Never push."}, nil); err != nil {
		t.Fatal(err)
	}
	if args := f.read(t, ".args"); !strings.Contains(args, "exec\nresume\n") || !strings.Contains(args, "\nt-9\n-\n") || !strings.Contains(args, "read-only") {
		t.Errorf("wrong arguments for a continued conversation:\n%s", args)
	}
	if in := f.read(t, ".in"); in != "And now?" {
		t.Errorf("a continued conversation got the rules again: %q", in)
	}
}

func TestAnAgentThatIsNotSignedIn(t *testing.T) {
	claude := newFake(t, "claude", `{"type":"system","subtype":"init","session_id":"s-1"}`+"\n"+`{"type":"result","subtype":"success","is_error":true,"result":"Not logged in · Please run /login"}`+"\n", 1, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: claude.path, Dir: t.TempDir(), Prompt: "Hi"}, nil); !errors.Is(err, ErrSignIn) {
		t.Errorf("Claude Code: got %v", err)
	}
	cdx := newFake(t, "codex", `{"type":"thread.started","thread_id":"t"}`+"\n"+`{"type":"error","message":"unexpected status 401 Unauthorized: Missing bearer"}`+"\n"+`{"type":"turn.failed","error":{"message":"unexpected status 401 Unauthorized"}}`+"\n", 1, false)
	if _, err := Run(context.Background(), Request{Engine: "codex", Program: cdx.path, Dir: t.TempDir(), Prompt: "Hi"}, nil); !errors.Is(err, ErrSignIn) {
		t.Errorf("Codex: got %v", err)
	}
}

func TestAModelTheAccountCannotUseIsSaidApart(t *testing.T) {
	lacks := `{"type":"system","subtype":"init","session_id":"s-1"}` + "\n" + `{"type":"result","subtype":"success","is_error":true,"result":"There's an issue with the selected model (fable). It may not exist or you may not have access to it."}` + "\n"
	claude := newFake(t, "claude", lacks, 1, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: claude.path, Dir: t.TempDir(), Prompt: "Hi", Model: "fable"}, nil); !errors.Is(err, ErrNoModel) {
		t.Errorf("a model the account lacks: got %v", err)
	}
	// With no model named, the agent's own default failed: nothing lower to try.
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: claude.path, Dir: t.TempDir(), Prompt: "Hi"}, nil); err == nil || errors.Is(err, ErrNoModel) {
		t.Errorf("no model named: got %v", err)
	}
	other := newFake(t, "claude", `{"type":"system","subtype":"init","session_id":"s-1"}`+"\n"+`{"type":"result","subtype":"success","is_error":true,"result":"The tool failed"}`+"\n", 1, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: other.path, Dir: t.TempDir(), Prompt: "Hi", Model: "fable"}, nil); err == nil || errors.Is(err, ErrNoModel) {
		t.Errorf("another failure: got %v", err)
	}
}

func TestAFailureNamesTheProgramAndNeverItsArguments(t *testing.T) {
	f := newFake(t, "claude", "", 3, false)
	_, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Hi", Rules: "private rules"}, nil)
	if err == nil || !strings.Contains(err.Error(), "claude stopped with code 3") || !strings.Contains(err.Error(), "the last line") {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), "private rules") || strings.Contains(err.Error(), "stream-json") {
		t.Errorf("the arguments leaked into the error: %v", err)
	}

	said := newFake(t, "claude", `{"type":"result","subtype":"error_max_turns","is_error":true,"result":""}`+"\n", 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: said.path, Dir: t.TempDir(), Prompt: "Hi"}, nil); err == nil || !strings.Contains(err.Error(), "error max turns") {
		t.Errorf("the agent's own reason was lost: %v", err)
	}
	silent := newFake(t, "claude", `{"type":"system","subtype":"init","session_id":"s"}`+"\n", 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: silent.path, Dir: t.TempDir(), Prompt: "Hi"}, nil); err == nil {
		t.Error("a run without an answer counted as a success")
	}
}

func TestStoppingARunStopsTheAgent(t *testing.T) {
	f := newFake(t, "claude", `{"type":"system","subtype":"init","session_id":"s-1"}`+"\n", 0, true)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := Run(ctx, Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Hi"}, nil)
		done <- err
	}()
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the run did not stop")
	}

	slow := newFake(t, "claude", "", 0, true)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: slow.path, Dir: t.TempDir(), Prompt: "Hi", Timeout: 300 * time.Millisecond}, nil); err == nil || !strings.Contains(err.Error(), "did not finish") {
		t.Errorf("a run past its time: got %v", err)
	}
}

func TestWhatARunNeeds(t *testing.T) {
	if _, err := Run(context.Background(), Request{Engine: "abacus", Program: "/bin/true", Dir: "/", Prompt: "Hi"}, nil); err == nil {
		t.Error("an unknown agent was started")
	}
	if _, err := Run(context.Background(), Request{Engine: "codex", Program: "/bin/true", Dir: "/", Prompt: "  "}, nil); err == nil {
		t.Error("an empty request was sent")
	}
	wrapped := newFake(t, "codex", codexAnswer, 0, false)
	var got []string
	_, err := Run(context.Background(), Request{Engine: "codex", Program: "codex", Dir: t.TempDir(), Prompt: "Hi", Wrap: func(dir string, argv []string) []string {
		got = argv
		return append([]string{wrapped.path}, argv[1:]...)
	}}, nil)
	if err != nil || len(got) == 0 || got[0] != "codex" {
		t.Errorf("the wrapper was not used: %v, %v", got, err)
	}
}

func TestAReadMayUseOnlyTheNamedConnectors(t *testing.T) {
	f := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Who waits?", Connectors: []string{"claude.ai Slack"}}, nil); err != nil {
		t.Fatal(err)
	}
	// Its tools are not known yet: none is allowed, not the whole connector,
	// which could change things. The run lists them; see TestARefusedReadIsAskedAgain.
	if args := f.read(t, ".args"); !strings.Contains(args, "--allowedTools\nRead Grep Glob ToolSearch\n") || !strings.Contains(args, "dontAsk") {
		t.Errorf("more than reading was allowed:\n%s", args)
	}
	known := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: known.path, Dir: t.TempDir(), Prompt: "Who waits?", Connectors: []string{"claude.ai Slack"},
		Tools: []string{"mcp__claude_ai_Slack__slack_read_channel", "mcp__claude_ai_Slack__slack_send_message"}}, nil); err != nil {
		t.Fatal(err)
	}
	if args := known.read(t, ".args"); !strings.Contains(args, "--allowedTools\nRead Grep Glob ToolSearch mcp__claude_ai_Slack__slack_read_channel\n") || !strings.Contains(args, "slack_send_message") {
		t.Errorf("the reading tool was not allowed, or the sending one not refused:\n%s", args)
	}
	plain := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: plain.path, Dir: t.TempDir(), Prompt: "Who waits?"}, nil); err != nil {
		t.Fatal(err)
	}
	if args := plain.read(t, ".args"); strings.Contains(args, "mcp__") {
		t.Errorf("a run without connectors may use one:\n%s", args)
	}
}

func TestAReadMayRunOnlyTheNamedCommand(t *testing.T) {
	f := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Which errors?", Commands: []string{"gcloud logging read"}}, nil); err != nil {
		t.Fatal(err)
	}
	args := f.read(t, ".args")
	if !strings.Contains(args, "--tools\nRead,Grep,Glob,ToolSearch,Bash\n") || !strings.Contains(args, "--allowedTools\nRead Grep Glob ToolSearch Bash(gcloud logging read:*)\n") || !strings.Contains(args, "dontAsk") {
		t.Errorf("the command was not allowed, or more was:\n%s", args)
	}
	plain := newFake(t, "claude", claudeAnswer, 0, false)
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: plain.path, Dir: t.TempDir(), Prompt: "Which errors?"}, nil); err != nil {
		t.Fatal(err)
	}
	if args := plain.read(t, ".args"); strings.Contains(args, "Bash") && !strings.Contains(args, "Bash(git push:*)") {
		t.Errorf("a read without commands may run one:\n%s", args)
	}
	if args := plain.read(t, ".args"); !strings.Contains(args, "--tools\nRead,Grep,Glob,ToolSearch\n") {
		t.Errorf("a read without commands has more tools:\n%s", args)
	}
}

func TestARunKeepsHowItsConnectorsStarted(t *testing.T) {
	out := `{"type":"system","subtype":"init","session_id":"s-1","tools":["Read","mcp__claude_ai_Slack__search"],"mcp_servers":[{"name":"claude.ai Slack","status":"connected"},{"name":"claude.ai Linear","status":"pending"}]}
{"type":"result","subtype":"success","is_error":false,"result":"{\"connected\": false}","session_id":"s-1"}
`
	f := newFake(t, "claude", out, 0, false)
	res, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Which tasks?", Access: ReadOnly, Connectors: []string{"claude.ai Linear"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []Server{{Name: "claude.ai Slack", Status: "connected"}, {Name: "claude.ai Linear", Status: "pending"}}
	if !reflect.DeepEqual(res.Servers, want) {
		t.Errorf("servers = %+v, want %+v", res.Servers, want)
	}
}

func TestGeminiTrustsTheFolderOfARun(t *testing.T) {
	has := func(env []string, want string) bool {
		for _, kv := range env {
			if kv == want {
				return true
			}
		}
		return false
	}
	t.Setenv(geminiTrust, "")
	os.Unsetenv(geminiTrust)
	if env := runEnv(Request{Engine: "gemini"}); !has(env, geminiTrust+"=true") {
		t.Errorf("gemini is not told the folder is trusted: %v", env)
	}
	if env := runEnv(Request{Engine: "gemini", Env: []string{geminiTrust + "=false"}}); has(env, geminiTrust+"=true") {
		t.Errorf("a run that names it was overruled")
	}
	t.Setenv(geminiTrust, "false")
	if env := runEnv(Request{Engine: "gemini"}); env != nil {
		t.Errorf("what the app was started with was not kept: %v", env)
	}
}

func TestClaudeCodeWaitsForItsConnectors(t *testing.T) {
	const name = "MCP_CONNECTION_NONBLOCKING"
	value := func(env []string) (string, bool) {
		v, ok := "", false
		for _, kv := range env { // the last one counts
			if k, x, _ := strings.Cut(kv, "="); k == name {
				v, ok = x, true
			}
		}
		return v, ok
	}
	t.Setenv(name, "") // put back as it was afterwards
	os.Unsetenv(name)
	if v, ok := value(runEnv(Request{Engine: "claude-code"})); !ok || v != "false" {
		t.Errorf("by default = %q, %v; want false", v, ok)
	}
	if env := runEnv(Request{Engine: "codex"}); env != nil {
		t.Errorf("codex is given %v", env)
	}
	if v, _ := value(runEnv(Request{Engine: "claude-code", Env: []string{name + "=true"}})); v != "true" {
		t.Errorf("a run that names it = %q", v)
	}
	t.Setenv(name, "true")
	if env := runEnv(Request{Engine: "claude-code"}); env != nil {
		t.Errorf("what the app was started with was not kept: %v", env)
	}

	// and the agent gets it
	os.Unsetenv(name)
	dir := t.TempDir()
	path := filepath.Join(dir, "claude")
	script := "#!/bin/sh\necho \"$" + name + "\" > \"$0.seen\"\ncat > /dev/null\ncat \"$0.out\"\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".out", []byte(claudeAnswer), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), Request{Engine: "claude-code", Program: path, Dir: dir, Prompt: "Hi"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := (fake{path}).read(t, ".seen"); got != "false\n" {
		t.Errorf("the agent saw %q", got)
	}
}

func TestARunWithNoConnectorsSaysSo(t *testing.T) {
	f := newFake(t, "claude", `{"type":"system","subtype":"init","session_id":"s-1","tools":["Read"],"mcp_servers":[]}`+"\n"+`{"type":"result","subtype":"success","result":"{}","session_id":"s-1"}`+"\n", 0, false)
	res, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Hi"}, nil)
	if err != nil || !res.Listed || len(res.Servers) != 0 {
		t.Errorf("listed = %v, servers = %v, err = %v", res.Listed, res.Servers, err)
	}
	c := newFake(t, "codex", codexAnswer, 0, false)
	if res, _ := Run(context.Background(), Request{Engine: "codex", Program: c.path, Dir: t.TempDir(), Prompt: "Hi"}, nil); res.Listed {
		t.Error("codex said which connectors it started")
	}
}
