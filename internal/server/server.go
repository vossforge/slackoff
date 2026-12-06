// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package server serves the client and a JSON API from one origin.
package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/app"
	"github.com/vossforge/slackoff/internal/apply"
	"github.com/vossforge/slackoff/internal/attention"
	"github.com/vossforge/slackoff/internal/auth"
	"github.com/vossforge/slackoff/internal/media"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/push"
	"github.com/vossforge/slackoff/internal/rules"
	"github.com/vossforge/slackoff/internal/source"
)

const (
	// CheckEvery is how often the server looks for changes nobody announced,
	// such as a snooze running out.
	CheckEvery = 10 * time.Second
	// KeepAlive is how often an idle event stream gets a comment line.
	KeepAlive = 25 * time.Second
	// RetryHint tells the browser when to reconnect a broken stream.
	RetryHint = 5 * time.Second
	// maxBodyBytes bounds what is read at all; the limit that matters to
	// the owner is counted in characters by package action.
	maxBodyBytes = 4*action.MaxBody + 1024
	// maxLoginBytes bounds a login or set-up request.
	maxLoginBytes = 4096
	cookieName    = "slackoff_session"
	modeDemo      = "demo"
	modeReal      = "real"
)

// Gate tells the server which data is shown. The owner's own data is
// served only to a signed-in browser.
type Gate interface {
	Mode() string
	Onboarded() bool
}

// Snapshot is the complete state the client renders.
type Snapshot struct {
	model.Facts
	Derived rules.Derived `json:"derived"`
	Stages  [6]string     `json:"stages"`
	App     appInfo       `json:"app"`
}

type appInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Mode is "demo" (invented data) or "real" (the owner's own).
	Mode string `json:"mode"`
	// Apply is set when the app's own code changed, or the last apply of
	// it failed or was taken back. Only with the owner's own data.
	Apply *apply.Status `json:"apply,omitempty"`
}

// Applier applies the assistant's change to the app's own code; see
// package apply.
type Applier interface {
	Status() *apply.Status
	Apply() error
	Dismiss()
}

// Server is the HTTP side of the app.
type Server struct {
	src     source.Source
	static  fs.FS
	started time.Time
	now     func() time.Time

	// auth and gate are set by Protect; without them the server shows one
	// source to everybody on this machine, which is right for the demo.
	auth *auth.Auth
	gate Gate
	// shelf takes what the owner gives the assistant to know; see Knowledge.
	shelf     Shelf
	maxUpload int64
	// box keeps what the owner attaches to a message; see Attachments.
	box Box
	// hosts are the names besides loopback the app answers to; see AllowHosts.
	hosts []allowedHost
	// applier builds the app anew from its own code; see Apply.
	applier Applier

	// pushing lets one snapshot at a time be read and sent, so that an older
	// one never reaches a client after a newer one.
	pushing sync.Mutex
	mu      sync.Mutex
	clients map[chan []byte]bool
	last    [sha256.Size]byte

	// A source's announcement only asks for a push: kick wakes the one
	// pusher goroutine. Asks that come while a push runs are joined into one
	// more push. So reading the facts may announce a change, even on the very
	// goroutine that is pushing, without waiting on itself.
	kick   chan struct{}
	pusher sync.Once

	// devices are the phones that asked to be told what waits; notifier
	// tells them. See Notify.
	devices  *push.Devices
	notifier *push.Notifier
	looking  sync.Mutex
}

// Notify lets phones ask for notifications. Where n can send through Apple
// or Google, new things that wait are told to them at once; otherwise the
// phones ask by themselves.
func (s *Server) Notify(ds *push.Devices, n *push.Notifier) { s.devices, s.notifier = ds, n }

// Shelf takes one uploaded file for the assistant to know. A refusal's text
// is shown to the owner as it is.
type Shelf interface {
	AddKnowledge(name string, body io.Reader) error
}

// Box keeps the pictures, voice messages and videos the owner sends with a
// message. A refusal's text is shown to the owner as it is.
type Box interface {
	AddAttachment(ctx context.Context, scope, name string, body io.Reader) (media.File, error)
	Attachment(id string) (media.Kept, bool)
	RemoveAttachment(id string)
}

// Attachments lets the owner send files along with a message.
func (s *Server) Attachments(box Box) { s.box = box }

// MaxUploadName is how long the name of an uploaded file may be.
const MaxUploadName = 200

// Knowledge lets the owner upload files of at most max bytes to the shelf.
func (s *Server) Knowledge(shelf Shelf, max int64) { s.shelf, s.maxUpload = shelf, max }

// Apply lets the owner apply a change to the app's own code.
func (s *Server) Apply(a Applier) { s.applier = a }

// Protect puts the owner's own data behind the login.
func (s *Server) Protect(a *auth.Auth, g Gate) { s.auth, s.gate = a, g }

func (s *Server) mode() string {
	if s.gate != nil && s.gate.Mode() == modeReal {
		return modeReal
	}
	return modeDemo
}

// signedIn says whether the request carries the cookie of a live session.
func (s *Server) signedIn(r *http.Request) bool {
	if s.auth == nil {
		return false
	}
	c, err := r.Cookie(cookieName)
	return err == nil && s.auth.Valid(c.Value)
}

// private wraps a read so that the owner's own data needs a login.
func (s *Server) private(h http.HandlerFunc) http.HandlerFunc {
	return s.get(func(w http.ResponseWriter, r *http.Request) {
		if s.mode() == modeReal && !s.signedIn(r) {
			loginNeeded(w)
			return
		}
		h(w, r)
	})
}

func loginNeeded(w http.ResponseWriter) {
	fail(w, http.StatusUnauthorized, "login_needed", "Sign in to the app first")
}

// New builds a server over a data source and the client's files.
func New(src source.Source, static fs.FS) *Server {
	s := &Server{src: src, static: static, started: time.Now(), now: time.Now, clients: map[chan []byte]bool{},
		kick: make(chan struct{}, 1)}
	src.Subscribe(s.announced)
	return s
}

// announced asks for the snapshot to be sent to the clients. It never waits
// for the push, so it is safe from anywhere, also from inside a push.
func (s *Server) announced() {
	s.pusher.Do(func() { go s.pushes() })
	select {
	case s.kick <- struct{}{}:
	default: // a push is asked for already; it reads the newest facts
	}
}

// pushes is the one goroutine that sends what announced asked for.
func (s *Server) pushes() {
	for range s.kick {
		s.push(true)
		s.look()
	}
}

// Watch pushes a snapshot to the clients whenever something changed without
// an announcement. It returns when stop is closed.
func (s *Server) Watch(stop <-chan struct{}) {
	t := time.NewTicker(CheckEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.push(false)
			s.look()
		}
	}
}

func (s *Server) snapshot() Snapshot {
	f := s.src.Facts()
	model.GatherDocuments(&f) // one list to read per project and task, whatever the source
	info := appInfo{Name: app.Name, Version: app.Version, Mode: s.mode()}
	if s.applier != nil && info.Mode == modeReal {
		info.Apply = s.applier.Status()
	}
	d := rules.Derive(&f, s.now())
	f.Tasks = rules.NewestFirst(f.Tasks, d.Tasks) // newest first, as every page lists them
	return Snapshot{Facts: f, Derived: d, Stages: model.Stages, App: info}
}

// look tells the phones what is new among what waits. It runs aside, one at
// a time, and only while there is a phone to send to; a look that finds
// another still sending is left out, and the next tick looks again.
func (s *Server) look() {
	if !s.notifier.Active() {
		return
	}
	go s.lookNow()
}

func (s *Server) lookNow() {
	if !s.looking.TryLock() {
		return
	}
	defer s.looking.Unlock()
	s.notifier.Look(s.mode(), s.waiting())
}

// waiting is what waits for the owner: what Home counts.
func (s *Server) waiting() []attention.Item {
	f := s.src.Facts()
	return attention.Items(&f, rules.Derive(&f, s.now()))
}

// push sends the snapshot to every connected client; when force is false
// only if it differs from the last one sent.
func (s *Server) push(force bool) {
	s.mu.Lock()
	idle := len(s.clients) == 0
	s.mu.Unlock()
	if idle {
		return
	}
	s.pushing.Lock()
	defer s.pushing.Unlock()
	snap := s.snapshot()
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	snap.FetchedAt = time.Time{}
	comparable, _ := json.Marshal(snap)
	sum := sha256.Sum256(comparable)

	s.mu.Lock()
	defer s.mu.Unlock()
	if !force && sum == s.last {
		return
	}
	s.last = sum
	for c := range s.clients {
		select {
		case c <- data:
		default: // the client is behind: replace what it has not read yet
			select {
			case <-c:
			default:
			}
			select {
			case c <- data:
			default:
			}
		}
	}
}

// Handler returns the routes behind the security checks.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.get(s.health))
	mux.HandleFunc("/api/session", s.get(s.session))
	mux.HandleFunc("/api/setup", s.setup)
	mux.HandleFunc("/api/login", s.login)
	mux.HandleFunc("/api/logout", s.logout)
	mux.HandleFunc("/api/snapshot", s.private(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, s.snapshot()) }))
	mux.HandleFunc("/api/events", s.private(s.events))
	mux.HandleFunc("/api/diff", s.private(s.diff))
	mux.HandleFunc("/api/code", s.private(s.code))
	mux.HandleFunc("/api/task", s.private(s.task))
	mux.HandleFunc("/api/conversation", s.private(s.conversation))
	mux.HandleFunc("/api/note", s.private(s.note))
	mux.HandleFunc("/api/team", s.private(s.team))
	mux.HandleFunc("/api/chat", s.private(s.chat))
	mux.HandleFunc("/api/action", s.action)
	mux.HandleFunc("/api/devices", s.device)
	mux.HandleFunc("/api/attention", s.attention)
	mux.HandleFunc("/api/knowledge", s.upload)
	mux.HandleFunc("/api/attachment", s.attachment)
	mux.HandleFunc("/api/apply", s.applyCode)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "not_found", "There is no such address")
	})
	mux.Handle("/", http.FileServerFS(s.static))
	return guard(mux, s.hosts)
}

// allowedHost is one name the app answers to besides loopback, at any port
// or, when port is set, at that port only.
type allowedHost struct{ name, port string }

// AllowHosts lets the app answer to these names as well as to loopback, for
// a private proxy such as tailscale serve that keeps the name a browser asked
// for. Each is a plain DNS name, NAME or NAME:PORT, matched exactly and
// without regard to case: no wildcards, no suffixes. Call it before Handler.
func (s *Server) AllowHosts(names []string) error {
	var hosts []allowedHost
	for _, n := range names {
		h, err := parseAllowedHost(n)
		if err != nil {
			return err
		}
		hosts = append(hosts, h)
	}
	s.hosts = hosts
	return nil
}

func parseAllowedHost(s string) (allowedHost, error) {
	name, port := strings.ToLower(strings.TrimSpace(s)), ""
	bad := func(why string) (allowedHost, error) {
		return allowedHost{}, fmt.Errorf("the host name %q %s; give a plain name, such as home-server.example-tailnet.ts.net, or a name and a port, such as home-server.example-tailnet.ts.net:8449", s, why)
	}
	if i := strings.LastIndex(name, ":"); i >= 0 {
		name, port = name[:i], name[i+1:]
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || port != strconv.Itoa(n) {
			return bad("has no valid port")
		}
	}
	name = strings.TrimSuffix(name, ".")
	if name == "" || len(name) > 253 {
		return bad("is empty or too long")
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return bad("is not a DNS name")
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return bad("is not a DNS name")
			}
		}
	}
	return allowedHost{name: name, port: port}, nil
}

// ownHost says whether a request's Host is the app's own: loopback, or one
// of the allowed names at its port.
func ownHost(hostport string, allowed []allowedHost) bool {
	if loopbackHost(hostport) {
		return true
	}
	host, port := hostport, ""
	if h, p, err := net.SplitHostPort(hostport); err == nil {
		host, port = h, p
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, a := range allowed {
		if host == a.name && (a.port == "" || port == a.port) {
			return true
		}
	}
	return false
}

// guard sets the headers every answer carries and turns away requests that
// did not come from the app's own page: a wrong Host (a rebound DNS name)
// or a foreign Origin. The Host is loopback or one of the allowed names.
func guard(next http.Handler, allowed []allowedHost) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		api := strings.HasPrefix(r.URL.Path, "/api/")
		if api {
			h.Set("Cache-Control", "no-store")
		} else {
			// The client is checked against the server on every load, so a
			// new version of the app never runs with an old page.
			h.Set("Cache-Control", "no-cache")
		}
		if !ownHost(r.Host, allowed) {
			fail(w, http.StatusForbidden, "invalid", "This address is not the app's own")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			if u, err := url.Parse(origin); err != nil || u.Host != r.Host {
				fail(w, http.StatusForbidden, "invalid", "This request came from another site")
				return
			}
		}
		if site := r.Header.Get("Sec-Fetch-Site"); api && site != "" && site != "same-origin" && site != "none" {
			fail(w, http.StatusForbidden, "invalid", "This request came from another site")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) get(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET")
			fail(w, http.StatusMethodNotAllowed, "method", "This address only answers to reading")
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "uptimeSeconds": int(time.Since(s.started).Seconds())})
}

func (s *Server) diff(w http.ResponseWriter, r *http.Request) {
	files, ok := s.src.Diff(r.URL.Query().Get("id"))
	if !ok {
		fail(w, http.StatusNotFound, "not_found", "These changes no longer exist")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

// code answers with the files of a pull request, one of them, or the lines
// on which a name stands. It only reads.
func (s *Server) code(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	found, err := s.src.Code(q.Get("id"), model.CodeAsk{File: q.Get("file"), Word: q.Get("word")})
	if err != nil {
		fail(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, found)
}

func (s *Server) task(w http.ResponseWriter, r *http.Request) {
	x, ok := s.src.TaskExtras(r.URL.Query().Get("key"))
	if !ok {
		fail(w, http.StatusNotFound, "not_found", "This task no longer exists")
		return
	}
	writeJSON(w, http.StatusOK, x)
}

func (s *Server) conversation(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")
	okScope := scope == "general" || scope == "app" || strings.HasPrefix(scope, "project:") || strings.HasPrefix(scope, "review:") || strings.HasPrefix(scope, "pr:")
	if !okScope || len(scope) > action.MaxName {
		fail(w, http.StatusBadRequest, "invalid", "Unknown conversation")
		return
	}
	c, ok := s.src.Conversation(scope)
	if !ok {
		fail(w, http.StatusNotFound, "not_found", "This conversation no longer exists")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) note(w http.ResponseWriter, r *http.Request) {
	n, ok := s.src.Note(r.URL.Query().Get("project"), r.URL.Query().Get("note"))
	if !ok {
		fail(w, http.StatusNotFound, "not_found", "This note could not be read")
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// team is the team lead's view, read when it is opened. Off, it does not
// exist: nothing is read and nothing is said about anyone.
func (s *Server) team(w http.ResponseWriter, r *http.Request) {
	t, ok := s.src.Team()
	if !ok {
		fail(w, http.StatusNotFound, "not_found", "The team view is off")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// chat is a waiting chat message as written and the messages around it,
// read when the owner opens it. fresh=1 reads it again.
func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, err := s.src.ChatContext(q.Get("id"), q.Get("fresh") == "1")
	if err != nil {
		fail(w, http.StatusNotFound, "not_found", "This message is not there anymore")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		fail(w, http.StatusMethodNotAllowed, "method", "An action must be posted")
		return
	}
	// A form or plain-text post can be sent by any web page without asking;
	// JSON cannot, so anything else is turned away.
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		fail(w, http.StatusBadRequest, "not_json", "An action must be sent as JSON")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "too_large", "The request is too large")
			return
		}
		fail(w, http.StatusBadRequest, "invalid", "The request could not be read")
		return
	}
	a, err := action.Parse(body)
	if err != nil {
		code, status := "invalid", http.StatusBadRequest
		switch {
		case strings.Contains(err.Error(), "too large"):
			code, status = "too_large", http.StatusRequestEntityTooLarge
		case strings.Contains(err.Error(), "not valid JSON"), !bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")):
			code = "not_json"
		}
		fail(w, status, code, sentence(err))
		return
	}
	// One's own data, and everything that leads to it, needs the login.
	guarded := s.mode() == modeReal || a.Type == "mode.set" && a.Mode == modeReal ||
		strings.HasPrefix(a.Type, "setup.") || strings.HasPrefix(a.Type, "integration.")
	if guarded && (s.gate == nil || !s.signedIn(r)) {
		if s.gate == nil {
			fail(w, http.StatusConflict, "refused", "This run of the app keeps nothing, so it shows the demo only")
			return
		}
		loginNeeded(w)
		return
	}
	res, err := s.src.Do(a)
	if err != nil {
		fail(w, http.StatusConflict, "refused", sentence(err))
		return
	}
	out := map[string]any{"snapshot": s.snapshot()}
	if strings.HasPrefix(res.Open, "https://") {
		out["open"] = res.Open
	}
	writeJSON(w, http.StatusOK, out)
}

// applyCode builds, tests and starts the app's own newest code
// ({"do":"apply"}), or forgets that the last try failed ({"do":"dismiss"}).
// Only the signed-in owner may.
func (s *Server) applyCode(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method != http.MethodPost:
		w.Header().Set("Allow", "POST")
		fail(w, http.StatusMethodNotAllowed, "method", "This address only takes a post")
		return
	case s.applier == nil || s.gate == nil || s.mode() != modeReal:
		fail(w, http.StatusConflict, "refused", "This app has no code of its own to apply")
		return
	case !s.signedIn(r):
		loginNeeded(w)
		return
	case !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json"):
		fail(w, http.StatusBadRequest, "not_json", "An action must be sent as JSON")
		return
	}
	var body struct {
		Do string `json:"do"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBytes)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "invalid", "The request could not be read")
		return
	}
	switch body.Do {
	case "apply":
		if err := s.applier.Apply(); err != nil {
			fail(w, http.StatusConflict, "refused", sentence(err))
			return
		}
	case "dismiss":
		s.applier.Dismiss()
	default:
		fail(w, http.StatusBadRequest, "invalid", "Unknown request")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshot": s.snapshot()})
}

// upload takes one file for the assistant to know. It belongs to the
// owner's own data, so it always needs the login. The body is the file
// itself, with a content type no form on another site can send.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method != http.MethodPost:
		w.Header().Set("Allow", "POST")
		fail(w, http.StatusMethodNotAllowed, "method", "This address only takes a file")
		return
	case s.shelf == nil || s.gate == nil || s.mode() != modeReal:
		fail(w, http.StatusConflict, "refused", "Files for the assistant are kept with your own data only")
		return
	case !s.signedIn(r):
		loginNeeded(w)
		return
	case r.Header.Get("Content-Type") != "application/octet-stream":
		fail(w, http.StatusUnsupportedMediaType, "invalid", "The file must be sent as it is")
		return
	}
	name, err := url.PathUnescape(r.Header.Get("X-File-Name")) // a header, so the name is in no address and no log
	if err != nil || len(name) > MaxUploadName {
		name = ""
	}
	// One byte more than allowed may arrive, so the shelf itself can say how large a file may be.
	if err := s.shelf.AddKnowledge(name, http.MaxBytesReader(w, r.Body, s.maxUpload+1)); err != nil {
		fail(w, http.StatusConflict, "refused", sentence(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshot": s.snapshot()})
}

// attachment takes a picture, a voice message or a video for a message the
// owner is writing (POST), shows one again (GET), or forgets one that will
// not be sent (DELETE). The files stay on this machine.
func (s *Server) attachment(w http.ResponseWriter, r *http.Request) {
	switch {
	case s.box == nil || s.gate == nil || s.mode() != modeReal:
		fail(w, http.StatusConflict, "refused", "Files are sent to the assistant with your own data only")
		return
	case !s.signedIn(r):
		loginNeeded(w)
		return
	}
	id := r.URL.Query().Get("id")
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		kept, ok := s.box.Attachment(id)
		file, err := os.Open(kept.Path)
		if !ok || err != nil {
			fail(w, http.StatusNotFound, "not_found", "This file no longer exists")
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			fail(w, http.StatusNotFound, "not_found", "This file no longer exists")
			return
		}
		h := w.Header()
		h.Set("Content-Type", kept.Type) // one of the few kinds the app keeps, decided from the file itself
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		http.ServeContent(w, r, "", info.ModTime(), file) // a player asks for parts of a recording
	case http.MethodDelete:
		s.box.RemoveAttachment(id)
		writeJSON(w, http.StatusOK, map[string]any{})
	case http.MethodPost:
		if r.Header.Get("Content-Type") != "application/octet-stream" {
			fail(w, http.StatusUnsupportedMediaType, "invalid", "The file must be sent as it is")
			return
		}
		// Headers, so neither the name nor the conversation is in an address or a log.
		name, err := url.PathUnescape(r.Header.Get("X-File-Name"))
		if err != nil || len(name) > MaxUploadName {
			name = ""
		}
		scope, err := url.PathUnescape(r.Header.Get("X-Conversation"))
		if err != nil || scope == "" || len(scope) > MaxUploadName*2 {
			fail(w, http.StatusBadRequest, "invalid", "Unknown conversation")
			return
		}
		f, err := s.box.AddAttachment(r.Context(), scope, name, http.MaxBytesReader(w, r.Body, media.MaxVideo+1))
		if err != nil {
			fail(w, http.StatusConflict, "refused", sentence(err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"file": f})
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		fail(w, http.StatusMethodNotAllowed, "method", "This address takes, shows or forgets a file")
	}
}

// sentence makes an error readable: a capital letter, no trailing dot.
func sentence(err error) string {
	msg := strings.TrimSuffix(err.Error(), ".")
	if msg == "" {
		return "Something went wrong"
	}
	return strings.ToUpper(msg[:1]) + msg[1:]
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, http.StatusInternalServerError, "server", "Live updates are not possible on this connection")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no") // proxies must not hold the stream back
	w.WriteHeader(http.StatusOK)

	c := make(chan []byte, 1)
	s.mu.Lock()
	s.clients[c] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.clients, c)
		s.mu.Unlock()
	}()

	first, _ := json.Marshal(s.snapshot())
	fmt.Fprintf(w, "retry: %d\n\n", RetryHint.Milliseconds())
	writeEvent(w, first)
	flusher.Flush()

	keep := time.NewTicker(KeepAlive)
	defer keep.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case data := <-c:
			// The mode may have changed since this stream was opened, and a
			// session may have ended: check again before every delivery.
			if s.mode() == modeReal && !s.signedIn(r) {
				return
			}
			writeEvent(w, data)
		case <-keep.C:
			fmt.Fprint(w, ": still here\n\n")
		}
		flusher.Flush()
	}
}

func writeEvent(w io.Writer, data []byte) {
	fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", data)
}

// --- the app's own login ---

// session tells the client where it stands; it gives nothing else away.
func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"mode": s.mode(), "onboarded": true, "canConnect": false, "passphraseSet": false, "signedIn": false}
	if s.gate != nil && s.auth != nil {
		out["onboarded"] = s.gate.Onboarded()
		out["canConnect"] = true
		out["passphraseSet"] = s.auth.HasPassphrase()
		out["signedIn"] = s.signedIn(r)
	}
	writeJSON(w, http.StatusOK, out)
}

// passphrase reads the one field a login or set-up request has.
func (s *Server) passphrase(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		fail(w, http.StatusMethodNotAllowed, "method", "This must be posted")
		return "", false
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		fail(w, http.StatusBadRequest, "not_json", "This must be sent as JSON")
		return "", false
	}
	if s.auth == nil {
		fail(w, http.StatusConflict, "refused", "This run of the app keeps nothing, so it has no login")
		return "", false
	}
	var body struct {
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBytes)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "invalid", "The request could not be read")
		return "", false
	}
	return body.Passphrase, true
}

func (s *Server) open(w http.ResponseWriter, r *http.Request, passphrase string) {
	token, expires, err := s.auth.Login(passphrase)
	var locked auth.LockedError
	switch {
	case errors.As(err, &locked):
		fail(w, http.StatusTooManyRequests, "locked", sentence(err))
		return
	case errors.Is(err, auth.ErrWrong):
		fail(w, http.StatusUnauthorized, "wrong", "That is not the passphrase")
		return
	case err != nil:
		fail(w, http.StatusConflict, "refused", sentence(err))
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// setup saves the first passphrase and signs the browser in. Once a
// passphrase exists this address refuses: changing it needs the machine.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	p, ok := s.passphrase(w, r)
	if !ok {
		return
	}
	if err := s.auth.SetPassphrase(p); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, auth.ErrAlreadySet) {
			status = http.StatusConflict
		}
		fail(w, status, "refused", sentence(err))
		return
	}
	s.open(w, r, p)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	p, ok := s.passphrase(w, r)
	if !ok {
		return
	}
	s.open(w, r, p)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		fail(w, http.StatusMethodNotAllowed, "method", "This must be posted")
		return
	}
	if c, err := r.Cookie(cookieName); err == nil && s.auth != nil {
		s.auth.Logout(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- notifications ---

// maxDeviceBytes bounds a device's request; push tokens are far shorter.
const maxDeviceBytes = 2 * push.MaxToken

// deviceKey is the key a phone sends as "Authorization: Bearer <key>".
func deviceKey(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func deviceUnknown(w http.ResponseWriter) {
	fail(w, http.StatusUnauthorized, "device_unknown", "This phone is not known for notifications; turn them on again")
}

// device keeps a phone that asks for notifications (POST) or forgets it
// (DELETE). A new phone needs the login wherever there is one; it gets a key
// of its own, with which it later changes its push token or leaves.
func (s *Server) device(w http.ResponseWriter, r *http.Request) {
	if s.devices == nil {
		fail(w, http.StatusConflict, "refused", "This run of the app sends no notifications")
		return
	}
	key := deviceKey(r)
	switch r.Method {
	case http.MethodDelete:
		if err := s.devices.Remove(key); err != nil {
			fail(w, http.StatusInternalServerError, "refused", sentence(err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	case http.MethodPost:
	default:
		w.Header().Set("Allow", "POST, DELETE")
		fail(w, http.StatusMethodNotAllowed, "method", "A phone is added by a post and taken away by a delete")
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		fail(w, http.StatusBadRequest, "not_json", "This must be sent as JSON")
		return
	}
	var body struct {
		Platform string `json:"platform"`
		Token    string `json:"token"`
		Sandbox  bool   `json:"sandbox"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxDeviceBytes)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "invalid", "The request could not be read")
		return
	}
	signed := s.signedIn(r)
	if key != "" {
		d, ok, err := s.devices.Update(key, body.Token, body.Sandbox, signed)
		switch {
		case errors.Is(err, push.ErrToken):
			fail(w, http.StatusBadRequest, "invalid", sentence(err))
		case err != nil:
			fail(w, http.StatusInternalServerError, "refused", sentence(err))
		case !ok:
			deviceUnknown(w)
		default:
			writeJSON(w, http.StatusOK, map[string]any{"id": d.ID, "push": s.notifier.Sends(d.Platform)})
		}
		return
	}
	if s.auth != nil && s.auth.HasPassphrase() && !signed {
		loginNeeded(w)
		return
	}
	d, newKey, err := s.devices.Add(body.Platform, body.Token, body.Sandbox, signed)
	switch {
	case errors.Is(err, push.ErrPlatform), errors.Is(err, push.ErrToken):
		fail(w, http.StatusBadRequest, "invalid", sentence(err))
		return
	case err != nil:
		fail(w, http.StatusInternalServerError, "refused", sentence(err))
		return
	}
	s.look() // the first look only notes what waits now
	// push says whether the server tells this phone at once; where it does
	// not, the phone asks by itself every so often.
	writeJSON(w, http.StatusOK, map[string]any{"id": d.ID, "key": newKey, "push": s.notifier.Sends(d.Platform)})
}

// attention tells a phone what waits, by kind and never by title, so it can
// tell its owner from the background. A phone shows it with its device key;
// the owner's own data needs a phone that was signed in when it asked.
func (s *Server) attention(w http.ResponseWriter, r *http.Request) {
	s.get(func(w http.ResponseWriter, r *http.Request) {
		allowed := s.mode() != modeReal || s.signedIn(r)
		if key := deviceKey(r); key != "" {
			d, ok := push.Device{}, false
			if s.devices != nil {
				d, ok = s.devices.Find(key)
			}
			if !ok {
				deviceUnknown(w)
				return
			}
			allowed = allowed || d.Signed
		}
		if !allowed {
			loginNeeded(w)
			return
		}
		items := s.waiting()
		if items == nil {
			items = []attention.Item{}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"mode": s.mode(), "items": items})
	})(w, r)
}
