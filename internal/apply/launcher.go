// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package apply

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// Launcher starts the app and starts it again when it asks to. It runs the
// program built from the source when there is one for this image, and the
// image's own program otherwise. A newly applied program that does not
// answer at Health within Wait is stopped and the one before it comes back.
type Launcher struct {
	Dir    string   // the folder of built programs, on the data volume
	Image  string   // the image's own program
	Args   []string // the arguments for the program
	Health string   // the address that answers when the program is up
	Wait   time.Duration
	// Signals are passed on to the running program; the launcher stops
	// after the program stopped.
	Signals        <-chan os.Signal
	Stdout, Stderr io.Writer
	// Log says what the launcher did, in one line each.
	Log func(string)

	mu       sync.Mutex
	current  *os.Process
	stopping bool
}

// Run starts the program until it stops other than to be started again,
// and returns its exit code.
func (l *Launcher) Run() int {
	if l.Wait <= 0 {
		l.Wait = 60 * time.Second
	}
	if l.Log == nil {
		l.Log = func(string) {}
	}
	go l.forward()
	for {
		path, trial := l.choose()
		cmd := exec.Command(path, l.Args...)
		cmd.Stdout, cmd.Stderr = l.Stdout, l.Stderr
		cmd.Env = append(os.Environ(), SupervisedEnv+"=1")
		if err := cmd.Start(); err != nil {
			if path == l.Image {
				l.Log("the app could not be started: " + err.Error())
				return 1
			}
			l.Log("the applied program could not be started; going back")
			l.rollback()
			continue
		}
		l.mu.Lock()
		l.current = cmd.Process
		stopping := l.stopping
		l.mu.Unlock()
		if stopping {
			_ = cmd.Process.Signal(os.Interrupt)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()

		if trial {
			switch ok, e, ended := l.healthy(done); {
			case ok:
				l.confirm()
				l.Log("the applied program is up")
			case l.isStopping():
				if !ended {
					e = <-done
				}
				return exitCode(e)
			default:
				l.Log("the applied program did not start in time; going back")
				if !ended {
					_ = cmd.Process.Kill()
					<-done
				}
				l.rollback()
				continue
			}
		}
		code := exitCode(<-done)
		if code == RestartCode && !l.isStopping() {
			continue
		}
		return code
	}
}

// choose picks the program to start and says whether it is on trial.
func (l *Launcher) choose() (string, bool) {
	st := loadState(l.Dir)
	base := fileSum(l.Image)
	if st.Base != base {
		// Another image: what was built on the old one is stale, and the
		// new image's program is the code to compare with.
		for _, name := range []string{programName, prevName, newName} {
			_ = removeIfThere(filepath.Join(l.Dir, name))
		}
		st = State{Base: base}
		if err := saveState(l.Dir, st); err != nil {
			l.Log("the launcher's state could not be saved: " + err.Error())
		}
	}
	built := filepath.Join(l.Dir, programName)
	if st.Commit != "" && exists(built) {
		return built, st.Trial
	}
	return l.Image, false
}

// healthy waits for the program to answer. ended says the program stopped.
func (l *Launcher) healthy(done <-chan error) (ok bool, err error, ended bool) {
	deadline := time.Now().Add(l.Wait)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) && !l.isStopping() {
		select {
		case err := <-done:
			return false, err, true
		case <-time.After(250 * time.Millisecond):
		}
		res, err := client.Get(l.Health)
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return true, nil, false
			}
		}
	}
	return false, nil, false
}

func (l *Launcher) confirm() {
	st := loadState(l.Dir)
	st.Trial = false
	if err := saveState(l.Dir, st); err != nil {
		l.Log("the launcher's state could not be saved: " + err.Error())
	}
}

// rollback puts back the program that ran before the failed one: the one
// built before it, or the image's own.
func (l *Launcher) rollback() {
	st := loadState(l.Dir)
	failed := st.Commit
	built, prev := filepath.Join(l.Dir, programName), filepath.Join(l.Dir, prevName)
	if st.Prev != "" && exists(prev) {
		if err := os.Rename(prev, built); err != nil {
			_ = removeIfThere(built)
			st.Prev = ""
		}
		st.Commit, st.Prev = st.Prev, ""
	} else {
		_ = removeIfThere(built)
		st.Commit, st.Prev = "", ""
	}
	st.Trial, st.RolledBack = false, failed
	if err := saveState(l.Dir, st); err != nil {
		l.Log("the launcher's state could not be saved: " + err.Error())
	}
}

// forward passes the signals on to the running program.
func (l *Launcher) forward() {
	for sig := range l.Signals {
		l.mu.Lock()
		l.stopping = true
		p := l.current
		l.mu.Unlock()
		if p != nil {
			_ = p.Signal(sig)
		}
	}
}

func (l *Launcher) isStopping() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stopping
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code >= 0 {
			return code
		}
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()) // as a shell says it
		}
		return 1
	}
	return 1
}

// fileSum identifies a program by its content.
func fileSum(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// HealthAddress is where the app answers on this machine when it listens
// at addr.
func HealthAddress(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host, port = "", "7878"
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/api/health"
}
