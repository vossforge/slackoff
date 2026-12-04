// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

const antigravityAnswer = `{"event":"init","conversation_id":"c-7","init":{"cwd":"/work","tools":["run_command"],"permission_mode":"plan"}}
{"event":"step_update","step_update":{"conversation_id":"c-7","step_index":0,"state":"DONE","step_type":"user_input"}}
{"event":"step_update","step_update":{"conversation_id":"c-7","step_index":1,"state":"ACTIVE","step_type":"tool","tool_name":"view_file"}}
{"event":"step_update","step_update":{"conversation_id":"c-7","step_index":1,"state":"DONE","step_type":"tool","tool_name":"view_file"}}
{"event":"step_update","step_update":{"conversation_id":"c-7","step_index":2,"state":"DONE","step_type":"tool","tool_name":"team_chat"}}
{"event":"step_update","step_update":{"conversation_id":"c-7","step_index":3,"state":"ACTIVE","step_type":"agent_response","text_delta":"It rounds "}}
{"event":"result","result":{"conversation_id":"c-7","status":"SUCCESS","response":" It rounds half up. ","duration_seconds":6.9,"num_turns":1,"usage":{"input_tokens":900,"output_tokens":40,"thinking_tokens":60,"cache_read_tokens":700,"total_tokens":1000}}}
`

func TestTheNewerGeminiProgramIsAskedOnStandardInputAndOnlyReads(t *testing.T) {
	f := newFake(t, "agy", antigravityAnswer, 0, false)
	req := Request{Engine: "gemini", Program: f.path, Dir: t.TempDir(), Prompt: "How does \"it\" round?", Rules: "Never push.", Effort: "high", Also: []string{"/known"}}
	res, err := Run(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Answer != "It rounds half up." || res.Session != "c-7" || strings.Join(res.Steps, "|") != "Read a file|Used team chat" || res.Tokens != 300 || res.Context != 1000 {
		t.Errorf("the result: %+v", res)
	}
	args := f.read(t, ".args")
	for _, want := range []string{"--input-format\nstream-json\n", "--output-format\nstream-json\n", "--mode\nplan\n", "--effort\nhigh\n", "--add-dir\n/known\n"} {
		if !strings.Contains(args, want) {
			t.Errorf("the arguments lack %q:\n%s", want, args)
		}
	}
	if strings.Contains(args, "round") || strings.Contains(args, "--conversation") {
		t.Errorf("the request or an old conversation is among the arguments:\n%s", args)
	}
	if in := f.read(t, ".in"); in != `{"event":"user","message":{"content":"Never push.\n---\n\nThe owner's request:\n\nHow does \"it\" round?"}}`+"\n" {
		t.Errorf("what it was told: %s", in)
	}

	// A continued conversation is named, and its rules are not said twice.
	req.Session = "c-7"
	if _, err := Run(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	if args, in := f.read(t, ".args"), f.read(t, ".in"); !strings.Contains(args, "--conversation\nc-7\n") || strings.Contains(in, "Never push") {
		t.Errorf("continued with %s and %s", args, in)
	}

	// Work that changes files is not given to it at all: the program is not even started.
	req.Access = Write
	other := newFake(t, "agy", antigravityAnswer, 0, false)
	req.Program = other.path
	if _, err := Run(context.Background(), req, nil); !errors.Is(err, ErrReadsOnly) {
		t.Errorf("a writing run: %v", err)
	}
	if _, err := os.ReadFile(other.path + ".args"); err == nil {
		t.Error("the program was started for a writing run")
	}
}

func TestTheNewerGeminiProgramSaysWhyItFailed(t *testing.T) {
	for out, want := range map[string]string{
		`{"event":"result","result":{"status":"ERROR","error":"the model is not known"}}`:               "the model is not known",
		`{"event":"result","result":{"status":"ERROR","error":{"type":"x","message":"quota is used"}}}`: "quota is used",
		`{"event":"result","result":{"status":"CANCELED"}}`:                                             "ended with canceled",
	} {
		f := newFake(t, "agy", out+"\n", 0, false)
		_, err := Run(context.Background(), Request{Engine: "gemini", Program: f.path, Dir: t.TempDir(), Prompt: "Hi"}, nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", out, err)
		}
	}
}

const geminiAnswer = `{"type":"init","timestamp":"2026-03-01T12:00:00Z","session_id":"g-3","model":"auto"}
{"type":"message","timestamp":"2026-03-01T12:00:00Z","role":"user","content":"How does it round?"}
{"type":"tool_use","timestamp":"2026-03-01T12:00:01Z","tool_name":"read_file","tool_id":"t1","parameters":{"file_path":"tax.txt"}}
{"type":"tool_result","timestamp":"2026-03-01T12:00:01Z","tool_id":"t1","status":"success","output":"rate 20"}
{"type":"message","timestamp":"2026-03-01T12:00:02Z","role":"assistant","content":"It rounds ","delta":true}
{"type":"message","timestamp":"2026-03-01T12:00:02Z","role":"assistant","content":"half up.","delta":true}
{"type":"error","timestamp":"2026-03-01T12:00:02Z","severity":"warning","message":"Loop detected, stopping execution"}
{"type":"result","timestamp":"2026-03-01T12:00:03Z","status":"success","stats":{"total_tokens":1200,"input_tokens":1000,"output_tokens":200,"cached":600,"input":400,"duration_ms":3000,"tool_calls":1,"models":{}}}
`

func TestTheOlderGeminiProgramIsChosenByItsName(t *testing.T) {
	f := newFake(t, "gemini", geminiAnswer, 0, false)
	req := Request{Engine: "gemini", Program: f.path, Dir: t.TempDir(), Prompt: "How does it round?", Rules: "Never push.", Model: "pro", Effort: "high", Also: []string{"/known", "/more"}}
	res, err := Run(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Answer != "It rounds half up." || res.Session != "g-3" || strings.Join(res.Steps, "|") != "Read a file" || res.Tokens != 600 || res.Context != 1200 {
		t.Errorf("the result: %+v", res)
	}
	args := f.read(t, ".args")
	for _, want := range []string{"--output-format\nstream-json\n", "--approval-mode\ndefault\n", "--model\npro\n", "--include-directories\n/known,/more\n"} {
		if !strings.Contains(args, want) {
			t.Errorf("the arguments lack %q:\n%s", want, args)
		}
	}
	if strings.Contains(args, "effort") || strings.Contains(args, "round") || strings.Contains(args, "yolo") {
		t.Errorf("the arguments:\n%s", args)
	}
	if in := f.read(t, ".in"); !strings.HasPrefix(in, "Never push.") || !strings.HasSuffix(in, "How does it round?") {
		t.Errorf("what it was told: %q", in)
	}
	req.Session = "g-3"
	if _, err := Run(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	if args := f.read(t, ".args"); !strings.Contains(args, "--resume\ng-3\n") {
		t.Errorf("continued with:\n%s", args)
	}
	req.Access = Write
	if _, err := Run(context.Background(), req, nil); !errors.Is(err, ErrReadsOnly) {
		t.Errorf("a writing run: %v", err)
	}
}

func TestGeminiThatIsNotSignedIn(t *testing.T) {
	// The older program ends with its own code for it; the newer one says so in words.
	old := newFake(t, "gemini", "", 41, false)
	if _, err := Run(context.Background(), Request{Engine: "gemini", Program: old.path, Dir: t.TempDir(), Prompt: "Hi"}, nil); !errors.Is(err, ErrSignIn) {
		t.Errorf("the older program: %v", err)
	}
	if !signInTrouble("Error: authentication required") {
		t.Error("the newer program's words are not understood")
	}
	failed := newFake(t, "gemini", `{"type":"result","status":"error","error":{"type":"x","message":"the quota is used up"}}`+"\n", 1, false)
	if _, err := Run(context.Background(), Request{Engine: "gemini", Program: failed.path, Dir: t.TempDir(), Prompt: "Hi"}, nil); err == nil || !strings.Contains(err.Error(), "quota is used up") {
		t.Errorf("a failure: %v", err)
	}
}
