// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package runner sends one request to a coding agent on this machine and
// reads back what it did and what it answered. It starts the agent's own
// command-line program, never signs in for it, and passes the request on
// standard input, so the owner's words do not show in the process list.
package runner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/vossforge/slackoff/internal/agents"
)

// Access is how much an agent may do in one run.
type Access int

const (
	// ReadOnly lets the agent look at the files of its folder and nothing else.
	ReadOnly Access = iota
	// Write lets it edit files and run the project's commands. It pushes
	// only the one branch its request names (Request.Push); opening pull
	// requests stays refused.
	Write
)

const (
	// DefaultTimeout ends a run nobody stopped.
	DefaultTimeout = 30 * time.Minute
	// MaxSteps is how many steps of one answer are kept.
	MaxSteps = 60
	// MaxStep is how long the description of one step may be.
	MaxStep = 160
	// maxLine is the longest line of an agent's output that is read; a
	// longer one (a big file echoed back) is skipped, not an error.
	maxLine = 8 << 20
)

// ErrSignIn means the agent is not signed in on this machine. Only the
// owner can fix that, in the agent itself.
var ErrSignIn = errors.New("the agent is not signed in on this machine")

// Request is one message to an agent.
type Request struct {
	Engine  string // claude-code, codex or gemini
	Program string // path of the agent's program
	Dir     string // the folder the agent works in
	// Also lists more folders the agent may read, for example what the owner
	// gave it to know. It never writes there.
	Also    []string
	Session string // the agent's own conversation to continue; empty starts a new one
	Prompt  string
	Rules   string // what the agent must follow, see package playbook
	Model   string // empty: the agent's own default
	Effort  string // empty: the agent's own default
	// Language is the one the owner writes in, when it is known: the
	// app's own follow-up prompts ask the agent to answer in it.
	Language string
	Access   Access
	// Connectors names the agent's own connections (MCP servers, by the
	// names the agent lists them under) a read-only run may use, such as the
	// team chat. Other runs use none of them.
	Connectors []string
	// Tools are the connector tools the agent is known to have, by their
	// full names ("mcp__claude_ai_Google_Drive__search_files"), as an
	// earlier run listed them. A read-only run may use the ones whose names
	// say they only read; the rest are refused.
	Tools []string
	// Commands are the commands a read-only run may also run, by how they
	// begin, such as "gcloud logging read", or GitReads. Only Claude Code
	// is held to them: Codex runs commands in its read-only sandbox anyway,
	// and Gemini's read-only runs get none.
	Commands []string
	// Send are connector tools that change something which this read-only
	// run may use all the same: the one tool for the one thing the owner
	// asked for by pressing a button, such as sending their reply. Each
	// must also be among Tools; any other is ignored.
	Send    []string
	Timeout time.Duration // zero: DefaultTimeout
	// Push is the one branch a writing run may push to origin; empty, it
	// pushes nothing. Protected is the repository's default branch, which
	// is never pushed to. The copy's own hook holds the same line (see
	// repo.Guard); what Claude Code refuses here is the sign in front of it.
	Push, Protected string
	// Env adds to the program's environment, such as a key the app keeps
	// for the agent ("NAME=value"). It is never printed or logged.
	Env []string
	// Wrap, when set, changes how the program is started, for example
	// inside a container. It gets the folder and the full command.
	Wrap func(dir string, argv []string) []string
}

// Result is what one run produced.
type Result struct {
	Answer  string
	Session string     // the agent's conversation, to continue it next time
	Steps   []string   // what the agent said it was doing, in order
	Tokens  int        // new tokens this answer cost, where the agent says so
	Context int        // how full the agent's conversation is now, in tokens
	Window  int        // how much the agent's conversation can hold, in tokens, where the agent says so
	Models  []ModelUse // what each model cost, where the agent says so
	Limits  []Limit    // how full the plan's limits are, where the agent says so
	// Tools are the connector tools the agent said it has, for the next
	// runs; Blocked the ones it tried and the app did not let it use.
	Tools   []string
	Blocked []string
	// Servers are the agent's connectors as the run saw them at its start,
	// with their state there; Claude Code says it, Codex does not.
	Servers []Server
	// Listed says the run named its connectors, even none: Claude Code does.
	Listed bool
}

// runEnv is the environment of a run, or nil for the app's own. Claude
// Code starts the connectors of claude.ai in the background when it runs
// without a terminal, so the first turn of a run could go without their
// tools: it is asked to wait for them, unless whoever started the app set
// MCP_CONNECTION_NONBLOCKING themself.
//
// The "gemini" program refuses to run in a folder nobody marked as trusted,
// and a run here has no person to say yes: the app picked the folder, so it
// says the folder is trusted, unless whoever started the app said otherwise.
func runEnv(req Request) []string {
	wait := req.Engine == "claude-code" && !setIn(req.Env, "MCP_CONNECTION_NONBLOCKING")
	if _, set := os.LookupEnv("MCP_CONNECTION_NONBLOCKING"); set {
		wait = false
	}
	trust := req.Engine == "gemini" && !setIn(req.Env, geminiTrust)
	if _, set := os.LookupEnv(geminiTrust); set {
		trust = false
	}
	if len(req.Env) == 0 && !wait && !trust {
		return nil
	}
	env := append(os.Environ(), req.Env...)
	if wait {
		env = append(env, "MCP_CONNECTION_NONBLOCKING=false")
	}
	if trust {
		env = append(env, geminiTrust+"=true")
	}
	return env
}

// geminiTrust tells the "gemini" program that the folder of a run is trusted.
const geminiTrust = "GEMINI_CLI_TRUST_WORKSPACE"

// setIn says whether env names the variable.
func setIn(env []string, name string) bool {
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); k == name {
			return true
		}
	}
	return false
}

// Server is one connector as a run saw it: "connected", "pending",
// "failed", "needs-auth" or "disabled".
type Server struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// dialect is how one engine is asked and how its output is read.
type dialect interface {
	args(Request) []string
	stdin(Request) string
	// read takes one line of output and updates the reading.
	read(line []byte, r *reading)
}

// reading collects what a run's output says.
type reading struct {
	Result
	failed string            // the agent's own words about why it failed
	errs   []string          // what else it said went wrong, for what the plan keeps it from
	uses   map[string]string // the connector tools called, by the call's id
	signIn bool
	step   func(string)
}

// block notes a tool the agent was kept from, once, and says so in one
// step.
func (r *reading) block(name string) {
	if name == "" || slices.Contains(r.Blocked, name) || len(r.Blocked) >= 20 {
		return
	}
	r.Blocked = append(r.Blocked, name)
	r.addStep("Not allowed: " + ToolLabel(name))
}

func (r *reading) addStep(text string) {
	text = oneLine(text, MaxStep)
	if text == "" || (len(r.Steps) > 0 && r.Steps[len(r.Steps)-1] == text) {
		return
	}
	if len(r.Steps) < MaxSteps {
		r.Steps = append(r.Steps, text)
	}
	if r.step != nil {
		r.step(text)
	}
}

// dialectOf returns how the request's engine is spoken to.
func dialectOf(req Request) (dialect, bool) {
	switch req.Engine {
	case "claude-code":
		return claudeCode{}, true
	case "codex":
		return codex{}, true
	case "gemini":
		return geminiDialect(req), true
	}
	return nil, false
}

// ErrReadsOnly means a run that changes files was asked of an agent that
// only reads here.
var ErrReadsOnly = errors.New("this agent only answers and reviews here: work that changes files goes to Claude Code or Codex")

// Run sends the request and waits for the answer. onStep, when given, is
// called for every step while the agent works. Cancelling ctx stops the
// agent and everything it started.
func Run(ctx context.Context, req Request, onStep func(string)) (Result, error) {
	d, ok := dialectOf(req)
	if !ok {
		return Result{}, fmt.Errorf("unknown agent: %s", req.Engine)
	}
	if reader, is := d.(interface{ readsOnly() bool }); is && reader.readsOnly() && req.Access == Write {
		return Result{}, ErrReadsOnly
	}
	if req.Program == "" || req.Dir == "" || strings.TrimSpace(req.Prompt) == "" {
		return Result{}, errors.New("a run needs a program, a folder and a request")
	}
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, err := runOnce(ctx, d, req, timeout, onStep)
	res.Tools = withRefused(req, res)
	if late := lateReads(req, res); err == nil && len(late) > 0 && res.Session != "" {
		// The agent was refused a tool that only reads, because the app did
		// not know it before this run listed it: it is asked once more, in
		// the same conversation, with those tools allowed.
		labels := make([]string, 0, len(late))
		for _, t := range late {
			labels = append(labels, ToolLabel(t))
		}
		if onStep != nil {
			onStep(oneLine("Asked again with "+strings.Join(labels, ", ")+" allowed", MaxStep))
		}
		// The run listed every tool of those connectors: the ones that only
		// read are allowed now, the ones that change something refused by name.
		again := req
		again.Session, again.Tools = res.Session, slices.Clone(req.Tools)
		for _, t := range res.Tools {
			if !slices.Contains(again.Tools, t) && slices.ContainsFunc(late, func(l string) bool { return ToolServer(l) == ToolServer(t) }) {
				again.Tools = append(again.Tools, t)
			}
		}
		again.Prompt = "The app now allows " + strings.Join(late, ", ") + " and the other tools of the same connectors that only read: they were refused before only because the app did not know them yet. Carry on with the last request." + AnswerIn(req.Language)
		if more, err := runOnce(ctx, d, again, timeout, onStep); err == nil {
			more.Tools = withRefused(again, more)
			return merged(res, more, late), nil
		}
	}
	return res, err
}

// withRefused is the list of tools a run said the agent has, with the ones
// this run refused by name put back: Claude Code leaves a refused tool out
// of the list it starts with, though the agent still has it. Without them,
// what the app learns from a read-only run would lose the tools that send a
// reply or a reaction, and their buttons would go. Only tools of a connector
// the run listed any tool of are put back.
func withRefused(req Request, res Result) []string {
	if req.Engine != "claude-code" || req.Access != ReadOnly || len(res.Tools) == 0 {
		return res.Tools
	}
	_, changes, _ := toolsFor(req.Tools)
	send := sendable(req)
	out := res.Tools
	for _, t := range changes {
		if slices.Contains(send, t) || slices.Contains(out, t) || !slices.ContainsFunc(res.Tools, func(x string) bool { return ToolServer(x) == ToolServer(t) }) {
			continue
		}
		if len(out) == len(res.Tools) {
			out = slices.Clone(res.Tools)
		}
		out = append(out, t)
	}
	return out
}

// lateReads are the connector tools a read-only Claude Code run was
// refused although they only read: the app did not know them when the run
// began. A run for named connectors only counts theirs.
func lateReads(req Request, res Result) []string {
	if req.Engine != "claude-code" || req.Access != ReadOnly {
		return nil
	}
	known, _, _ := toolsFor(req.Tools)
	var late []string
	for _, t := range res.Blocked {
		if ToolKind(t) != ToolReads || !plainTool(t) || slices.Contains(known, t) || !slices.Contains(res.Tools, t) {
			continue
		}
		if len(req.Connectors) > 0 && !slices.ContainsFunc(req.Connectors, func(n string) bool { return agents.ToolPrefix(n) == ToolServer(t) }) {
			continue
		}
		late = append(late, t)
	}
	return late
}

// merged is what two runs of one request produced together: the second
// answers, both cost.
func merged(first, second Result, allowed []string) Result {
	out := second
	out.Steps = append(slices.Clone(first.Steps), second.Steps...)
	out.Steps = out.Steps[:min(len(out.Steps), MaxSteps)]
	out.Tokens += first.Tokens
	out.Models = slices.Clone(second.Models)
	for _, u := range first.Models {
		if i := slices.IndexFunc(out.Models, func(m ModelUse) bool { return m.Model == u.Model }); i >= 0 {
			out.Models[i].Input += u.Input
			out.Models[i].Output += u.Output
			out.Models[i].Cache += u.Cache
		} else {
			out.Models = append(out.Models, u)
		}
	}
	if len(out.Tools) == 0 {
		out.Tools = first.Tools
	}
	if !out.Listed {
		out.Servers, out.Listed = first.Servers, first.Listed
	}
	if len(out.Limits) == 0 {
		out.Limits = first.Limits
	}
	if out.Window == 0 {
		out.Window = first.Window
	}
	out.Blocked = nil
	for _, t := range append(slices.Clone(first.Blocked), second.Blocked...) {
		if !slices.Contains(allowed, t) && !slices.Contains(out.Blocked, t) {
			out.Blocked = append(out.Blocked, t)
		}
	}
	return out
}

// runOnce starts the agent once and reads what it says.
func runOnce(ctx context.Context, d dialect, req Request, timeout time.Duration, onStep func(string)) (Result, error) {
	argv := append([]string{req.Program}, d.args(req)...)
	if req.Wrap != nil {
		argv = req.Wrap(req.Dir, argv)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = req.Dir
	if env := runEnv(req); env != nil {
		cmd.Env = env
	}
	cmd.Stdin = strings.NewReader(d.stdin(req))
	// The agent and what it starts form one group, so stopping it stops all of it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	var lastErr lastLine
	cmd.Stderr = &lastErr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, errors.New("the agent could not be started")
	}
	if err := cmd.Start(); err != nil {
		return Result{}, fmt.Errorf("%s could not be started", filepath.Base(req.Program))
	}

	r := &reading{step: onStep}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	for sc.Scan() {
		if line := sc.Bytes(); len(line) > 0 && line[0] == '{' {
			d.read(line, r)
		}
	}
	waitErr := cmd.Wait()
	if f, is := d.(interface{ finish(Request, *reading) }); is {
		f.finish(req, r)
	}
	r.settleModels(req.Model)
	var exit *exec.ExitError
	if coded, is := d.(interface{ signInCode() int }); is && errors.As(waitErr, &exit) && exit.ExitCode() == coded.signInCode() {
		r.signIn = true
	}

	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return r.Result, context.Canceled
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return r.Result, TimedOut(timeout)
	case r.signIn || signInTrouble(r.failed) || signInTrouble(lastErr.text):
		return r.Result, ErrSignIn
	case waitErr != nil || r.failed != "":
		for _, said := range append([]string{r.failed, lastErr.text}, r.errs...) {
			if p := planTrouble(said, r.Limits, time.Now()); p != nil {
				return r.Result, p
			}
		}
	}
	switch {
	case req.Model != "" && (modelTrouble(r.failed) || modelTrouble(lastErr.text)):
		return r.Result, fmt.Errorf("%w: %s", ErrNoModel, req.Model)
	case r.failed != "":
		return r.Result, errors.New(oneLine(r.failed, 300))
	case waitErr != nil:
		// The program name, how it ended and its last line; never its arguments.
		reason := fmt.Sprintf("%s stopped with an error", filepath.Base(req.Program))
		if errors.As(waitErr, &exit) {
			reason = fmt.Sprintf("%s stopped with code %d", filepath.Base(req.Program), exit.ExitCode())
		}
		if lastErr.text != "" {
			reason += ": " + oneLine(lastErr.text, 200)
		}
		return r.Result, errors.New(reason)
	case strings.TrimSpace(r.Answer) == "":
		return r.Result, errors.New("the agent finished without an answer")
	}
	r.Answer = strings.TrimSpace(r.Answer)
	return r.Result, nil
}

// ErrTimeout is a run that did not finish in its time and was stopped.
var ErrTimeout = errors.New("the agent did not finish in time")

// timedOut is ErrTimeout with the time the run had.
type timedOut struct{ after time.Duration }

func (e timedOut) Error() string {
	return fmt.Sprintf("the agent did not finish in %s and was stopped", e.after.Round(time.Minute))
}

func (e timedOut) Is(target error) bool { return target == ErrTimeout }

// TimedOut is the error of a run stopped after the time it had.
func TimedOut(after time.Duration) error { return timedOut{after} }

// ErrNoModel means the account cannot use the model the run asked for.
var ErrNoModel = errors.New("the agent's account cannot use this model")

// modelTrouble recognises the ways the agents say a model is not there for
// the account.
func modelTrouble(text string) bool {
	t := strings.ToLower(text)
	if !strings.Contains(t, "model") {
		return false
	}
	for _, mark := range []string{"may not exist", "not have access", "no access", "not_found_error", "not found", "not available", "does not exist", "not supported", "unsupported model", "invalid model"} {
		if strings.Contains(t, mark) {
			return true
		}
	}
	return false
}

// signInTrouble recognises the ways the agents say they are not signed in.
func signInTrouble(text string) bool {
	t := strings.ToLower(text)
	for _, mark := range []string{"not logged in", "please run /login", "401 unauthorized", "missing bearer", "invalid api key", "authentication_error", "oauth token has expired", "not authenticated", "authentication required"} {
		if strings.Contains(t, mark) {
			return true
		}
	}
	return false
}

// erred keeps what the agent said went wrong, a few lines at most.
func (r *reading) erred(text string) {
	if text = oneLine(text, 300); text != "" && len(r.errs) < 8 {
		r.errs = append(r.errs, text)
	}
}

// lastLine keeps the last non-empty line written to it.
type lastLine struct{ text string }

func (l *lastLine) Write(p []byte) (int, error) {
	for _, line := range strings.Split(string(p), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			l.text = line
		}
	}
	return len(p), nil
}

// oneLine makes a text fit one line of at most max characters.
func oneLine(text string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > max {
		text = string(r[:max-1]) + "…"
	}
	return text
}

// base is a file's name without its folders, for a step like "Read main.go".
func base(path string) string {
	if path == "" {
		return "a file"
	}
	return filepath.Base(path)
}

// Home returns the folder an agent works in for requests that belong to no
// repository, creating it inside the app's own data folder.
func Home(dataDir string) (string, error) {
	dir := filepath.Join(dataDir, "work")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", errors.New("the agent's work folder could not be created")
	}
	return dir, nil
}
