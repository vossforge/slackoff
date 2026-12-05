// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Recorded the way Claude Code 2.1 writes them with --output-format
// stream-json, signed in with a claude.ai plan.
const claudeWithLimits = `{"type":"system","subtype":"init","session_id":"s-2","model":"claude-opus-4-7"}
{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1796473200,"rateLimitType":"five_hour","utilization":0.62,"isUsingOverage":false,"unifiedWindows":{"five_hour":{"utilization":0.62,"resetsAt":1796473200,"status":"allowed"},"seven_day":{"utilization":0.3,"resetsAt":1796904000,"status":"allowed"},"seven_day_opus":{"utilization":0.455,"resetsAt":1796904000}}},"uuid":"u-1","session_id":"s-2"}
{"type":"assistant","message":{"model":"claude-opus-4-7","content":[{"type":"text","text":"Done."}],"usage":{"input_tokens":10,"output_tokens":5}}}
{"type":"result","subtype":"success","is_error":false,"result":"Done.","session_id":"s-2","usage":{"input_tokens":30,"output_tokens":35,"cache_creation_input_tokens":150,"cache_read_input_tokens":4100},"modelUsage":{"claude-opus-4-7":{"inputTokens":30,"outputTokens":35,"cacheReadInputTokens":4100,"cacheCreationInputTokens":150,"webSearchRequests":0,"costUSD":0.12,"contextWindow":200000},"claude-haiku-4-5":{"inputTokens":800,"outputTokens":20,"cacheReadInputTokens":0,"cacheCreationInputTokens":0,"costUSD":0.001}}}
`

// The same run signed in with an API key: no limits are said.
const claudeWithAKey = `{"type":"result","subtype":"success","is_error":false,"result":"Done.","session_id":"s-3","usage":{"input_tokens":30,"output_tokens":35},"modelUsage":{"claude-sonnet-4-6":{"inputTokens":30,"outputTokens":35,"cacheReadInputTokens":0,"cacheCreationInputTokens":0}}}
`

func TestClaudeCodeSaysWhatEachModelCostAndHowFullThePlanIs(t *testing.T) {
	f := newFake(t, "claude", claudeWithLimits, 0, false)
	res, err := Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Go", Model: "opus"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []ModelUse{{"claude-haiku-4-5", 800, 20, 0}, {"claude-opus-4-7", 180, 35, 4100}}
	if fmt.Sprint(res.Models) != fmt.Sprint(want) {
		t.Errorf("models %+v, want %+v", res.Models, want)
	}
	if res.Window != 200_000 { // the model that held the conversation, not the helper
		t.Errorf("window %d", res.Window)
	}
	week := time.Unix(1796904000, 0).UTC()
	wantLimits := []Limit{{300, "", 62, time.Unix(1796473200, 0).UTC()}, {10080, "", 30, week}, {10080, "Opus", 45.5, week}}
	if fmt.Sprint(res.Limits) != fmt.Sprint(wantLimits) {
		t.Errorf("limits %+v, want %+v", res.Limits, wantLimits)
	}

	f = newFake(t, "claude", claudeWithAKey, 0, false)
	res, err = Run(context.Background(), Request{Engine: "claude-code", Program: f.path, Dir: t.TempDir(), Prompt: "Go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Limits) != 0 || len(res.Models) != 1 || res.Models[0].Model != "claude-sonnet-4-6" || res.Window != 0 {
		t.Errorf("with a key: models %+v, limits %+v", res.Models, res.Limits)
	}
}

// Recorded from a Codex 0.17x session log: what was said is left out.
const codexSession = `{"timestamp":"2026-12-05T10:00:00.000Z","type":"session_meta","payload":{"id":"t-9","cwd":"/work"}}
{"timestamp":"2026-12-05T10:00:00.100Z","type":"turn_context","payload":{"cwd":"/work","approval_policy":"never","model":"gpt-5.5-codex","effort":"low"}}
{"timestamp":"2026-12-05T10:00:01.000Z","type":"event_msg","payload":{"type":"token_count","info":null,"rate_limits":{"primary":{"used_percent":10.0,"window_minutes":300,"resets_in_seconds":3600},"secondary":null}}}
{"timestamp":"2026-12-05T10:00:09.000Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":900,"cached_input_tokens":600,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":940},"model_context_window":272000},"rate_limits":{"limit_id":"codex","primary":{"used_percent":12.5,"window_minutes":300,"resets_at":1796473200},"secondary":{"used_percent":31.0,"window_minutes":10080,"resets_at":1796904000},"credits":null,"plan_type":"plus"}}}
`

func TestCodexNamesItsModelAndLimitsFromItsSessionLog(t *testing.T) {
	home := t.TempDir()
	day := filepath.Join(home, "sessions", "2026", "12", "05")
	if err := os.MkdirAll(day, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(day, "rollout-2026-12-05T10-00-00-t-9.jsonl"), []byte(codexSession), 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFake(t, "codex", codexAnswer, 0, false)
	res, err := Run(context.Background(), Request{Engine: "codex", Program: f.path, Dir: t.TempDir(), Prompt: "Change it", Env: []string{"CODEX_HOME=" + home}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []ModelUse{{"gpt-5.5-codex", 300, 40, 600}}; fmt.Sprint(res.Models) != fmt.Sprint(want) {
		t.Errorf("models %+v, want %+v", res.Models, want)
	}
	want := []Limit{{300, "", 12.5, time.Unix(1796473200, 0).UTC()}, {10080, "", 31, time.Unix(1796904000, 0).UTC()}}
	if fmt.Sprint(res.Limits) != fmt.Sprint(want) {
		t.Errorf("limits %+v, want %+v", res.Limits, want)
	}

	// Without its log, the run still counts, under the model it was asked for.
	res, err = Run(context.Background(), Request{Engine: "codex", Program: f.path, Dir: t.TempDir(), Prompt: "Change it", Model: "gpt-5.5", Env: []string{"CODEX_HOME=" + t.TempDir()}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Limits) != 0 || fmt.Sprint(res.Models) != fmt.Sprint([]ModelUse{{"gpt-5.5", 300, 40, 600}}) {
		t.Errorf("without a log: models %+v, limits %+v", res.Models, res.Limits)
	}
}

func TestOlderCodexLogsSayWhenALimitResetsInSeconds(t *testing.T) {
	var r reading
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	r.readCodexLimits(&codexLimits{Primary: &codexWindow{Used: 10, Minutes: 300, ResetsIn: 3600}}, at)
	if len(r.Limits) != 1 || !r.Limits[0].Resets.Equal(at.Add(time.Hour)) {
		t.Errorf("limits %+v", r.Limits)
	}
}

// Recorded from gemini 0.7x with --output-format stream-json.
const geminiWithModels = `{"type":"init","timestamp":"2026-12-05T10:00:00Z","session_id":"g-1","model":"auto"}
{"type":"message","timestamp":"2026-12-05T10:00:01Z","role":"assistant","content":"Done.","delta":true}
{"type":"result","timestamp":"2026-12-05T10:00:03Z","status":"success","stats":{"total_tokens":1450,"input_tokens":1200,"output_tokens":250,"cached":600,"input":600,"duration_ms":3000,"tool_calls":0,"models":{"gemini-2.5-pro":{"total_tokens":1200,"input_tokens":1000,"output_tokens":200,"cached":600,"input":400},"gemini-2.5-flash":{"total_tokens":250,"input_tokens":200,"output_tokens":50,"cached":0,"input":200}}}}
`

func TestGeminiSaysWhatEachModelCost(t *testing.T) {
	f := newFake(t, "gemini", geminiWithModels, 0, false)
	res, err := Run(context.Background(), Request{Engine: "gemini", Program: f.path, Dir: t.TempDir(), Prompt: "Go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []ModelUse{{"gemini-2.5-flash", 200, 50, 0}, {"gemini-2.5-pro", 400, 200, 600}}; fmt.Sprint(res.Models) != fmt.Sprint(want) {
		t.Errorf("models %+v, want %+v", res.Models, want)
	}
}
