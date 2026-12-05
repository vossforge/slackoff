// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package apply

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMain lets this test program stand in for the app: started with
// FAKE_APP_ADDR it answers at /api/health once and stops.
func TestMain(m *testing.M) {
	if addr := os.Getenv("FAKE_APP_ADDR"); addr != "" {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			os.Exit(2)
		}
		done := make(chan struct{})
		go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			close(done)
		}))
		<-done
		time.Sleep(50 * time.Millisecond)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type fakes struct {
	t      *testing.T
	dir    string // the launcher's folder
	image  string
	log    string
	health string
	addr   string
}

func newFakes(t *testing.T) *fakes {
	t.Helper()
	root := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	f := &fakes{t: t, dir: filepath.Join(root, "bin"), image: filepath.Join(root, "image"), log: filepath.Join(root, "log"), addr: addr,
		health: "http://" + addr + "/api/health"}
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f.program(f.image, "image", "exit 0")
	return f
}

// program writes a fake program that notes its name and then does what
// body says, in sh.
func (f *fakes) program(path, name, body string) {
	f.t.Helper()
	script := fmt.Sprintf("#!/bin/sh\necho %s >> %q\n%s\n", name, f.log, body)
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		f.t.Fatal(err)
	}
}

// healthy is a body that answers the health check once and stops.
func (f *fakes) healthy() string {
	exe, err := os.Executable()
	if err != nil {
		f.t.Fatal(err)
	}
	return fmt.Sprintf("FAKE_APP_ADDR=%s exec %q", f.addr, exe)
}

func (f *fakes) launcher() *Launcher {
	return &Launcher{Dir: f.dir, Image: f.image, Health: f.health, Wait: 3 * time.Second, Log: func(s string) { f.t.Log(s) }}
}

func (f *fakes) ran() string {
	b, _ := os.ReadFile(f.log)
	return strings.Join(strings.Fields(string(b)), " ")
}

func (f *fakes) state(s State) {
	f.t.Helper()
	s.Base = fileSum(f.image)
	if err := saveState(f.dir, s); err != nil {
		f.t.Fatal(err)
	}
}

func TestLauncherRunsTheImageWhenNothingWasApplied(t *testing.T) {
	f := newFakes(t)
	f.program(f.image, "image", "exit 3")
	if code := f.launcher().Run(); code != 3 {
		t.Fatalf("exit code %d, want the program's 3", code)
	}
	if got := f.ran(); got != "image" {
		t.Fatalf("ran %q", got)
	}
}

func TestLauncherRunsTheAppliedProgram(t *testing.T) {
	f := newFakes(t)
	f.program(filepath.Join(f.dir, programName), "built", "exit 0")
	f.state(State{Commit: "c1"})
	f.launcher().Run()
	if got := f.ran(); got != "built" {
		t.Fatalf("ran %q", got)
	}
}

func TestLauncherDropsWhatWasBuiltOnAnotherImage(t *testing.T) {
	f := newFakes(t)
	f.program(filepath.Join(f.dir, programName), "built", "exit 0")
	if err := saveState(f.dir, State{Base: "an older image", Commit: "c1", Seen: "c0"}); err != nil {
		t.Fatal(err)
	}
	f.launcher().Run()
	if got := f.ran(); got != "image" {
		t.Fatalf("ran %q", got)
	}
	if exists(filepath.Join(f.dir, programName)) {
		t.Fatal("the stale program is still there")
	}
	if st := loadState(f.dir); st.Commit != "" || st.Seen != "" || st.Base != fileSum(f.image) {
		t.Fatalf("state %+v", st)
	}
}

func TestLauncherStartsAgainWhenAsked(t *testing.T) {
	f := newFakes(t)
	once := filepath.Join(t.TempDir(), "once")
	f.program(f.image, "image", fmt.Sprintf("if [ ! -e %q ]; then touch %q; exit %d; fi\nexit 0", once, once, RestartCode))
	if code := f.launcher().Run(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if got := f.ran(); got != "image image" {
		t.Fatalf("ran %q", got)
	}
}

func TestLauncherKeepsAnAppliedProgramThatAnswers(t *testing.T) {
	f := newFakes(t)
	f.program(filepath.Join(f.dir, programName), "built", f.healthy())
	f.state(State{Commit: "c2", Trial: true})
	if code := f.launcher().Run(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	st := loadState(f.dir)
	if st.Trial || st.Commit != "c2" || st.RolledBack != "" {
		t.Fatalf("state %+v", st)
	}
}

func TestLauncherGoesBackToTheImageWhenTheNewProgramFails(t *testing.T) {
	f := newFakes(t)
	f.program(filepath.Join(f.dir, programName), "broken", "exit 1")
	f.state(State{Commit: "c2", Trial: true})
	if code := f.launcher().Run(); code != 0 {
		t.Fatalf("exit code %d, want the image's 0", code)
	}
	if got := f.ran(); got != "broken image" {
		t.Fatalf("ran %q", got)
	}
	st := loadState(f.dir)
	if st.Commit != "" || st.Trial || st.RolledBack != "c2" {
		t.Fatalf("state %+v", st)
	}
	if exists(filepath.Join(f.dir, programName)) {
		t.Fatal("the failed program is still there")
	}
}

func TestLauncherGoesBackToThePreviousProgramWhenTheNewOneHangs(t *testing.T) {
	f := newFakes(t)
	f.program(filepath.Join(f.dir, programName), "silent", "sleep 30")
	f.program(filepath.Join(f.dir, prevName), "previous", "exit 0")
	f.state(State{Commit: "c2", Prev: "c1", Trial: true})
	l := f.launcher()
	l.Wait = 500 * time.Millisecond
	start := time.Now()
	if code := l.Run(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("the silent program was not stopped")
	}
	if got := f.ran(); got != "silent previous" {
		t.Fatalf("ran %q", got)
	}
	st := loadState(f.dir)
	if st.Commit != "c1" || st.Prev != "" || st.Trial || st.RolledBack != "c2" {
		t.Fatalf("state %+v", st)
	}
}

func TestLauncherPassesSignalsOn(t *testing.T) {
	f := newFakes(t)
	f.program(f.image, "image", "exec sleep 30")
	signals := make(chan os.Signal, 1)
	l := f.launcher()
	l.Signals = signals
	go func() {
		for f.ran() == "" {
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond)
		signals <- syscall.SIGTERM
	}()
	if code := l.Run(); code != 128+int(syscall.SIGTERM) {
		t.Fatalf("exit code %d, want the one of a stop by SIGTERM", code)
	}
}

func TestHealthAddress(t *testing.T) {
	for addr, want := range map[string]string{
		"0.0.0.0:7878":   "http://127.0.0.1:7878/api/health",
		"127.0.0.1:9000": "http://127.0.0.1:9000/api/health",
		"[::]:7878":      "http://127.0.0.1:7878/api/health",
		"[::1]:7878":     "http://[::1]:7878/api/health",
		"localhost:80":   "http://localhost:80/api/health",
	} {
		if got := HealthAddress(addr); got != want {
			t.Errorf("HealthAddress(%q) = %q, want %q", addr, got, want)
		}
	}
}
