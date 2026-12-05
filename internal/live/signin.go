// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
)

// This file signs an agent in from the page, through the agent's own
// sign-in:
//
//   - Claude Code: "claude auth login --claudeai", the sign-in with a Claude
//     account, the one that brings the connectors of claude.ai along. It
//     prints a link to claude.ai and waits for the code that page shows;
//     the app shows the link as a button and hands the pasted code to the
//     waiting program. That code goes only there: it is never kept,
//     logged, shown or put into an error text.
//   - Codex: "codex login --device-auth", the sign-in with a ChatGPT
//     account. It prints a link and a one-time code the owner types on
//     that page, then waits until that is done. The page shows both while
//     it waits; nothing of it is kept or logged.
//
// Gemini has no such sign-in that runs without a terminal: it takes a key
// instead (agentkey.go).

// signInWay is how one agent signs in from the page.
type signInWay struct {
	args  []string // the agent's own sign-in command
	hosts []string // the sign-in page is taken only from these
	paste bool     // the owner pastes a code from that page back here
	shown bool     // the agent prints a code the owner types on that page
}

var signInWays = map[string]signInWay{
	"claude-code": {args: []string{"auth", "login", "--claudeai"}, hosts: []string{"claude.ai", "claude.com", "anthropic.com"}, paste: true},
	"codex":       {args: []string{"login", "--device-auth"}, hosts: []string{"openai.com", "chatgpt.com"}, shown: true},
}

// SignInFor is how long a sign-in may wait for the owner before it ends.
var SignInFor = 10 * time.Minute

// signInWaits is how long starting a sign-in waits for its link, and
// sending the code waits for the program's answer, before the page is
// answered anyway.
var signInWaits = 20 * time.Second

// signIn is the one sign-in that runs, or the last one that failed.
type signIn struct {
	engine  string
	way     signInWay
	link    string
	device  string // the one-time code the owner types on the sign-in page (Codex)
	asks    bool   // the program waits for a code
	sent    bool   // a code was given to it
	code    string // the code given, only to take it out of the program's last word; forgotten at the end
	running bool
	noLink  bool // stopped by the app: the program showed no sign-in page in time
	problem string
	out     bytes.Buffer // what the program printed; never shown as it is
	stdin   io.WriteCloser
	cancel  context.CancelFunc
	news    chan struct{} // closed and replaced whenever something changes
	ended   chan struct{} // closed when the program has ended
}

// signInState holds the sign-in, apart from the other locks: the program
// is waited for outside of them.
type signInState struct {
	mu  sync.Mutex
	now *signIn
}

var (
	ansi       = regexp.MustCompile(`\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b\[[0-9;?]*[A-Za-z]`)
	linkLike   = regexp.MustCompile(`https://[^\s"'<>\x07\x1b]+`)
	deviceLike = regexp.MustCompile(`\b[A-Z0-9]{4,6}-[A-Z0-9]{4,6}\b`)
)

// signInLink finds the sign-in page in what the program printed. Only a
// page on one of the hosts is taken: it becomes a button on the page.
func signInLink(out string, hosts []string) string {
	for _, l := range linkLike.FindAllString(ansi.ReplaceAllString(out, ""), -1) {
		u, err := url.Parse(l)
		if err != nil || u.Scheme != "https" {
			continue
		}
		host := strings.ToLower(u.Hostname())
		for _, ok := range hosts {
			if host == ok || strings.HasSuffix(host, "."+ok) {
				return l
			}
		}
	}
	return ""
}

// signInProblem says in a line why a sign-in ended without success. The
// line is the program's own last word, with the code taken out if it was
// repeated there.
func signInProblem(out, code string) string {
	if code == "" {
		code = "\x00" // nothing to take out
	}
	lines := strings.Split(strings.ReplaceAll(ansi.ReplaceAllString(out, ""), "\r", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if j := strings.LastIndex(l, ">"); j >= 0 && strings.Contains(l[:j], "Paste code") {
			l = strings.TrimSpace(l[j+1:])
		}
		if l == "" || strings.Contains(l, "https://") || strings.HasPrefix(l, "If the browser") || strings.HasPrefix(l, "Opening browser") || deviceLike.MatchString(l) {
			continue
		}
		l = strings.ReplaceAll(l, code, "…")
		if len(l) > 240 {
			l = l[:240] + "…"
		}
		return l
	}
	return ""
}

// startSignIn starts an agent's sign-in and waits a little for its link.
func (l *Live) startSignIn(id string) error {
	way, ok := signInWays[id]
	if !ok {
		return refuse("this agent does not sign in from here")
	}
	e, _ := agents.Known(id)
	program, ok := e.Program(l.o.Look)
	if !ok {
		return refuse("%s was not found on this machine", e.Name)
	}
	l.login.mu.Lock()
	if s := l.login.now; s != nil && s.running {
		if s.engine == id {
			l.login.mu.Unlock()
			return nil // the one that runs goes on: its link is on the page
		}
		// Another agent's sign-in still waits, perhaps forgotten on another
		// page: the owner asked for this one now, so that one ends.
		l.login.mu.Unlock()
		l.cancelSignIn()
		l.login.mu.Lock()
	}
	ctx, cancel := context.WithTimeout(context.Background(), SignInFor)
	cmd := exec.CommandContext(ctx, program, way.args...)
	cmd.WaitDelay = 2 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		l.login.mu.Unlock()
		return refuse("the sign-in could not be started")
	}
	s := &signIn{engine: id, way: way, running: true, stdin: stdin, cancel: cancel, news: make(chan struct{}), ended: make(chan struct{})}
	cmd.Stdout = signInWriter{l, s}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		cancel()
		l.login.mu.Unlock()
		return refuse("the sign-in could not be started: %s did not start", e.Name)
	}
	l.login.now = s
	l.login.mu.Unlock()
	go l.signInEnds(ctx, cmd, s, program)
	ready := func() bool { return s.link != "" && (!way.shown || s.device != "") }
	l.waitSignIn(s, func() bool { return ready() || !s.running })
	l.login.mu.Lock()
	stuck := s.running && !ready()
	if stuck {
		s.noLink = true
	}
	l.login.mu.Unlock()
	if stuck {
		// A sign-in that shows no page cannot be finished from here: it is
		// stopped, and the page says why instead of waiting in silence.
		s.cancel()
		<-s.ended
	}
	l.changed()
	return nil
}

// signInWriter takes what the program prints.
type signInWriter struct {
	l *Live
	s *signIn
}

func (w signInWriter) Write(p []byte) (int, error) {
	w.l.login.mu.Lock()
	defer w.l.login.mu.Unlock()
	s := w.s
	if s.out.Len() < 64<<10 {
		s.out.Write(p)
	}
	link, asks, device := s.link, s.asks, s.device
	if s.link == "" {
		s.link = signInLink(s.out.String(), s.way.hosts)
	}
	if s.way.paste && !s.asks && strings.Contains(s.out.String(), "Paste code") {
		s.asks = true
	}
	if s.way.shown && s.link != "" && s.device == "" {
		plain := ansi.ReplaceAllString(s.out.String(), "")
		if at := strings.Index(plain, s.link); at >= 0 {
			s.device = deviceLike.FindString(plain[at+len(s.link):])
		}
	}
	if link != s.link || asks != s.asks || device != s.device {
		s.tell()
		go w.l.changed()
	}
	return len(p), nil
}

// tell wakes those waiting for a change; the lock is held.
func (s *signIn) tell() {
	close(s.news)
	s.news = make(chan struct{})
}

// waitSignIn waits, for signInWaits at most, until done says so.
func (l *Live) waitSignIn(s *signIn, done func() bool) {
	stop := time.After(signInWaits)
	for {
		l.login.mu.Lock()
		if done() {
			l.login.mu.Unlock()
			return
		}
		news := s.news
		l.login.mu.Unlock()
		select {
		case <-news:
		case <-stop:
			return
		}
	}
}

// signInEnds waits for the program, then looks again at how the agent is
// signed in and at its connectors.
func (l *Live) signInEnds(ctx context.Context, cmd *exec.Cmd, s *signIn, program string) {
	err := cmd.Wait()
	stopped := ctx.Err() // read before the cancel below, which always sets it
	s.cancel()
	signed := agents.SignedUnknown
	if err == nil {
		signed = l.signedIn(context.Background(), s.engine, program)
		l.mu.Lock()
		l.signs[s.engine] = signLook{signed: signed, at: l.o.Now()}
		l.mu.Unlock()
	}
	l.login.mu.Lock()
	shown := s.link != ""
	s.running, s.link, s.asks, s.device, s.stdin = false, "", false, "", nil
	switch {
	case s.noLink:
		s.problem = agentName(s.engine) + " did not show its sign-in page within " + fmt.Sprint(int(signInWaits.Seconds())) + " seconds, so the sign-in was stopped."
		if last := signInProblem(s.out.String(), s.code); last != "" {
			s.problem += " It said: " + last
		}
	case errors.Is(stopped, context.Canceled) && err != nil:
		s.problem = ""
	case errors.Is(stopped, context.DeadlineExceeded):
		s.problem = "The sign-in waited too long and was stopped. Start it again."
	case err != nil:
		last := signInProblem(s.out.String(), s.code)
		switch {
		case !shown && !s.sent && last != "":
			s.problem = agentName(s.engine) + " stopped before it showed a sign-in page. It said: " + last
		case !shown && !s.sent:
			s.problem = agentName(s.engine) + " stopped before it showed a sign-in page, without saying why."
		case last != "":
			s.problem = last
		default:
			s.problem = "The sign-in did not finish."
		}
	case signed == agents.SignedNone, s.engine == "claude-code" && signed == agents.SignedOther:
		s.problem = "The sign-in ended, but the agent still does not say it is signed in."
	}
	s.out.Reset()
	s.code = ""
	if l.login.now == s && s.problem == "" {
		l.login.now = nil
	}
	s.tell()
	close(s.ended)
	l.login.mu.Unlock()
	l.lookPlugs(true)
	l.changed()
}

// sendSignInCode hands the pasted code to the waiting program and waits a
// little for its answer.
func (l *Live) sendSignInCode(code string) error {
	l.login.mu.Lock()
	s := l.login.now
	if s == nil || !s.running || s.stdin == nil || !s.way.paste {
		l.login.mu.Unlock()
		return refuse("no sign-in waits for a code now; start it again")
	}
	_, err := io.WriteString(s.stdin, code+"\n")
	s.sent, s.code = true, code
	s.tell()
	l.login.mu.Unlock()
	if err != nil {
		return refuse("the code could not be handed to Claude Code; start the sign-in again")
	}
	l.changed()
	l.waitSignIn(s, func() bool { return !s.running })
	return nil
}

// cancelSignIn stops the sign-in that runs, and forgets a failed one.
func (l *Live) cancelSignIn() {
	l.login.mu.Lock()
	s := l.login.now
	l.login.now = nil
	l.login.mu.Unlock()
	if s == nil {
		return
	}
	s.cancel()
	<-s.ended
}

// signInFacts says for the pages how the sign-in stands.
func (l *Live) signInFacts() *model.AgentSignIn {
	l.login.mu.Lock()
	defer l.login.mu.Unlock()
	s := l.login.now
	if s == nil {
		return nil
	}
	return &model.AgentSignIn{Engine: s.engine, Running: s.running, Link: s.link, Asks: s.asks, Device: s.device, Sent: s.sent && s.running, Problem: s.problem}
}

// agentName names an agent for a sentence.
func agentName(id string) string {
	if a, ok := agents.Known(id); ok {
		return a.Name
	}
	return "The agent"
}
