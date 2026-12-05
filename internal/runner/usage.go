// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ModelUse is what one model cost in a run. Input is what was sent new,
// Cache what was read again from the agent's cache, Output what came back.
type ModelUse struct {
	Model  string // as the agent names it; empty when it does not say
	Input  int
	Output int
	Cache  int
}

// Limit is how full one window of a plan's limit is, as the agent last
// heard it from its service.
type Limit struct {
	Minutes int     // how long the window is: 300 for five hours, 10080 for a week
	Scope   string  // what it counts when not everything: "Opus", "Sonnet"
	Used    float64 // percent, 0 to 100; more when a window ran past its cap
	Resets  time.Time
}

// addUse counts a model's tokens in the reading, once per model.
func (r *reading) addUse(u ModelUse) {
	if u.Input <= 0 && u.Output <= 0 && u.Cache <= 0 {
		return
	}
	for i := range r.Models {
		if r.Models[i].Model == u.Model {
			r.Models[i].Input += u.Input
			r.Models[i].Output += u.Output
			r.Models[i].Cache += u.Cache
			return
		}
	}
	r.Models = append(r.Models, u)
}

// setLimit keeps the newest word on a window.
func (r *reading) setLimit(l Limit) {
	if l.Minutes <= 0 || l.Used < 0 {
		return
	}
	for i := range r.Limits {
		if r.Limits[i].Minutes == l.Minutes && r.Limits[i].Scope == l.Scope {
			r.Limits[i] = l
			return
		}
	}
	r.Limits = append(r.Limits, l)
	sort.SliceStable(r.Limits, func(i, j int) bool {
		if r.Limits[i].Minutes != r.Limits[j].Minutes {
			return r.Limits[i].Minutes < r.Limits[j].Minutes
		}
		return r.Limits[i].Scope < r.Limits[j].Scope
	})
}

func unix(sec int64) time.Time {
	if sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

// --- Claude Code ---

// claudeModelUse is one model's line in a result's modelUsage.
type claudeModelUse struct {
	Input      int `json:"inputTokens"`
	Output     int `json:"outputTokens"`
	CacheRead  int `json:"cacheReadInputTokens"`
	CacheWrite int `json:"cacheCreationInputTokens"`
	Window     int `json:"contextWindow"`
}

// claudeWindow is one window of a claude.ai plan.
type claudeWindow struct {
	Utilization *float64 `json:"utilization"` // a fraction: 0.62 is 62%
	ResetsAt    int64    `json:"resetsAt"`    // unix seconds
}

type claudeRateLimit struct {
	claudeWindow
	Type    string                  `json:"rateLimitType"`
	Windows map[string]claudeWindow `json:"unifiedWindows"`
}

// claudeWindows are the windows Claude Code names, and how they are shown.
var claudeWindows = map[string]Limit{
	"five_hour":        {Minutes: 300},
	"seven_day":        {Minutes: 10080},
	"seven_day_opus":   {Minutes: 10080, Scope: "Opus"},
	"seven_day_sonnet": {Minutes: 10080, Scope: "Sonnet"},
}

// readClaudeLimits reads a rate_limit_event. It names one window, or every
// window the account has; an API key gets none.
func (r *reading) readClaudeLimits(info *claudeRateLimit) {
	if info == nil {
		return
	}
	put := func(kind string, w claudeWindow) {
		l, known := claudeWindows[kind]
		if !known || w.Utilization == nil {
			return
		}
		l.Used, l.Resets = *w.Utilization*100, unix(w.ResetsAt)
		r.setLimit(l)
	}
	put(info.Type, info.claudeWindow)
	for kind, w := range info.Windows {
		put(kind, w)
	}
}

// readClaudeModels reads a result's modelUsage: what each model cost in
// this run.
func (r *reading) readClaudeModels(models map[string]claudeModelUse) {
	names := make([]string, 0, len(models))
	for name := range models {
		names = append(names, name)
	}
	sort.Strings(names)
	most := 0
	for _, name := range names {
		m := models[name]
		r.addUse(ModelUse{Model: name, Input: m.Input + m.CacheWrite, Output: m.Output, Cache: m.CacheRead})
		// The conversation is held by the model that did most of the
		// work; a helper model on the side may hold less.
		if m.Window > 0 && m.Input+m.CacheRead+m.CacheWrite > most {
			most, r.Window = m.Input+m.CacheRead+m.CacheWrite, m.Window
		}
	}
}

// --- Codex ---

// codexLimits is how Codex says how full a ChatGPT plan is.
type codexLimits struct {
	Primary   *codexWindow `json:"primary"`
	Secondary *codexWindow `json:"secondary"`
}

type codexWindow struct {
	Used     float64 `json:"used_percent"`
	Minutes  int     `json:"window_minutes"`
	ResetsAt int64   `json:"resets_at"`         // unix seconds, in newer versions
	ResetsIn int64   `json:"resets_in_seconds"` // in older ones
}

func (r *reading) readCodexLimits(l *codexLimits, at time.Time) {
	if l == nil {
		return
	}
	for _, w := range []*codexWindow{l.Primary, l.Secondary} {
		if w == nil || w.Minutes <= 0 {
			continue
		}
		resets := unix(w.ResetsAt)
		if resets.IsZero() && w.ResetsIn > 0 && !at.IsZero() {
			resets = at.Add(time.Duration(w.ResetsIn) * time.Second).UTC()
		}
		r.setLimit(Limit{Minutes: w.Minutes, Used: w.Used, Resets: resets})
	}
}

// codexHome is where Codex keeps its sessions for this run.
func codexHome(req Request) string {
	for i := len(req.Env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(req.Env[i], "CODEX_HOME="); ok && v != "" {
			return v
		}
	}
	if v := os.Getenv("CODEX_HOME"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex")
}

// codexSessionLine is the part of a line of Codex's own session log that
// says which model answered and how full the plan is. The rest of the
// log, what was said, is never kept.
type codexSessionLine struct {
	Time    time.Time `json:"timestamp"`
	Type    string    `json:"type"`
	Payload struct {
		Type   string       `json:"type"`
		Model  string       `json:"model"`
		Limits *codexLimits `json:"rate_limits"`
	} `json:"payload"`
}

// readCodexSession finishes a Codex run from the session log Codex wrote
// for the thread: its answer on the screen names neither the model nor
// the plan's limits. A log that is not there leaves the reading as it is.
func (r *reading) readCodexSession(home string) {
	if home == "" || r.Session == "" || strings.ContainsAny(r.Session, `/\*?[`) {
		return
	}
	files, _ := filepath.Glob(filepath.Join(home, "sessions", "*", "*", "*", "rollout-*"+r.Session+".jsonl"))
	if len(files) == 0 {
		return
	}
	sort.Strings(files)
	f, err := os.Open(files[len(files)-1])
	if err != nil {
		return
	}
	defer f.Close()
	var model string
	var limits *codexLimits
	var at time.Time
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	for sc.Scan() {
		line := sc.Bytes()
		if !bytes.Contains(line, []byte(`"turn_context"`)) && !bytes.Contains(line, []byte(`"rate_limits"`)) {
			continue
		}
		var l codexSessionLine
		if json.Unmarshal(line, &l) != nil {
			continue
		}
		switch {
		case l.Type == "turn_context" && l.Payload.Model != "":
			model = l.Payload.Model
		case l.Payload.Type == "token_count" && l.Payload.Limits != nil:
			limits, at = l.Payload.Limits, l.Time
		}
	}
	if model != "" {
		for i := range r.Models {
			if r.Models[i].Model == "" {
				r.Models[i].Model = model
			}
		}
	}
	r.readCodexLimits(limits, at)
}

// settleModels names what the agent left unnamed by the model it was asked
// for, and counts a run that named no model at all under that one.
func (r *reading) settleModels(asked string) {
	if len(r.Models) == 0 && r.Tokens > 0 {
		r.Models = []ModelUse{{Model: asked, Input: r.Tokens}}
		return
	}
	for i := range r.Models {
		if r.Models[i].Model == "" {
			r.Models[i].Model = asked
		}
	}
}
