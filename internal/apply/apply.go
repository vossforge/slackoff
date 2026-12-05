// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package apply

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Status is what the owner is shown about the app's own code. The client
// turns it into one line.
type Status struct {
	// State is "changed" (new commits wait to be applied), "applying",
	// "failed" (the build or the tests did not pass; nothing changed) or
	// "rolledBack" (the new program did not start; the old one runs).
	State string `json:"state"`
	// Step is what failed: "build", "vet" or "tests".
	Step string `json:"step,omitempty"`
}

// Applier builds and tests the source's newest commit and hands it to the
// launcher. Only one apply runs at a time.
type Applier struct {
	Source string // the app's own repository
	Dir    string // the launcher's folder
	Cache  string // the Go build and module caches
	// Limit bounds the whole apply: export, build, vet and tests.
	Limit time.Duration
	// Notify is called when the status changed.
	Notify func()
	// Restart stops the app so that the launcher starts the applied one.
	Restart func()

	mu       sync.Mutex
	applying bool
	failed   string // the step that failed in the last apply
	changed  bool
	head     string
}

// ErrBusy refuses a second apply while one runs.
var ErrBusy = errors.New("The app's code is being applied already")

// Status says what the owner sees, or nil when there is nothing to show.
func (a *Applier) Status() *Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.applying:
		return &Status{State: "applying"}
	case a.failed != "":
		return &Status{State: "failed", Step: a.failed}
	}
	if loadState(a.Dir).RolledBack != "" {
		return &Status{State: "rolledBack"}
	}
	if a.changed {
		return &Status{State: "changed"}
	}
	return nil
}

// Check looks whether the source has commits the running program was not
// built from that change more than the pages, which show at once anyway.
func (a *Applier) Check(ctx context.Context) {
	head, err := a.git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return
	}
	st := loadState(a.Dir)
	running := st.Commit
	if running == "" {
		if st.Seen == "" {
			// The image's own program: its code is what the source
			// holds the first time they meet.
			st.Seen = head
			_ = saveState(a.Dir, st)
		}
		running = st.Seen
	}
	changed := false
	if head != running {
		names, err := a.git(ctx, "diff", "--name-only", running, head, "--", ".", ":(exclude)web/static")
		changed = err != nil || names != ""
	}
	a.mu.Lock()
	was := a.changed
	a.changed, a.head = changed, head
	a.mu.Unlock()
	if was != changed && a.Notify != nil {
		a.Notify()
	}
}

// Watch checks the source every so often until stop is closed.
func (a *Applier) Watch(stop <-chan struct{}, every time.Duration) {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		a.Check(ctx)
		cancel()
		select {
		case <-stop:
			return
		case <-time.After(every):
		}
	}
}

// Dismiss forgets that the last apply failed or was rolled back.
func (a *Applier) Dismiss() {
	a.mu.Lock()
	a.failed = ""
	a.mu.Unlock()
	if st := loadState(a.Dir); st.RolledBack != "" {
		st.RolledBack = ""
		_ = saveState(a.Dir, st)
	}
	a.notify()
}

// Apply starts building and testing the newest commit. It returns at once;
// on success the app is restarted with the new program.
func (a *Applier) Apply() error {
	a.mu.Lock()
	if a.applying {
		a.mu.Unlock()
		return ErrBusy
	}
	a.applying, a.failed = true, ""
	a.mu.Unlock()
	if st := loadState(a.Dir); st.RolledBack != "" {
		st.RolledBack = ""
		_ = saveState(a.Dir, st)
	}
	a.notify()
	go func() {
		ok := a.run()
		if ok && a.Restart != nil {
			a.Restart()
			return // the app stops; "applying" stays until it does
		}
		a.mu.Lock()
		a.applying = false
		a.mu.Unlock()
		a.notify()
	}()
	return nil
}

// wait waits for an apply to end, for tests.
func (a *Applier) wait() {
	for {
		a.mu.Lock()
		busy := a.applying
		a.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// run builds, vets and tests the newest commit and swaps it in. It says
// whether the new program is ready to be started.
func (a *Applier) run() bool {
	limit := a.Limit
	if limit <= 0 {
		limit = 15 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	fail := func(step string, out []byte) bool {
		_ = os.WriteFile(filepath.Join(a.Dir, logName), out, 0o600)
		a.mu.Lock()
		a.failed = step
		a.mu.Unlock()
		return false
	}
	if err := os.MkdirAll(a.Dir, 0o700); err != nil {
		return fail("build", []byte(err.Error()))
	}
	head, err := a.git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return fail("build", []byte(err.Error()))
	}
	version, err := a.git(ctx, "describe", "--tags", "--always", head)
	if err != nil {
		version = head[:12]
	}

	// The commit, not the folder: what the agent has not committed yet is
	// not applied.
	work := filepath.Join(a.Dir, "src")
	_ = os.RemoveAll(work)
	defer os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o700); err != nil {
		return fail("build", []byte(err.Error()))
	}
	archive := filepath.Join(a.Dir, "src.tar")
	defer os.Remove(archive)
	if _, err := a.git(ctx, "archive", "--format=tar", "-o", archive, head); err != nil {
		return fail("build", []byte(err.Error()))
	}
	if out, err := a.cmd(ctx, work, "tar", "-xf", archive); err != nil {
		return fail("build", out)
	}

	next := filepath.Join(a.Dir, newName)
	_ = os.Remove(next)
	ldflags := "-s -w -X github.com/vossforge/slackoff/internal/app.Version=" + version
	if out, err := a.cmd(ctx, work, "go", "build", "-trimpath", "-ldflags", ldflags, "-o", next, "./cmd/slackoff"); err != nil {
		return fail("build", out)
	}
	if out, err := a.cmd(ctx, work, "go", "vet", "./..."); err != nil {
		_ = os.Remove(next)
		return fail("vet", out)
	}
	if out, err := a.cmd(ctx, work, "go", "test", "./..."); err != nil {
		_ = os.Remove(next)
		return fail("tests", out)
	}
	if err := a.swap(head); err != nil {
		_ = os.Remove(next)
		return fail("build", []byte(err.Error()))
	}
	_ = os.Remove(filepath.Join(a.Dir, logName))
	return true
}

// swap makes the new program the one the launcher starts next, on trial,
// and keeps the one in use to go back to.
func (a *Applier) swap(commit string) error {
	st := loadState(a.Dir)
	built, prev := filepath.Join(a.Dir, programName), filepath.Join(a.Dir, prevName)
	if st.Commit != "" && exists(built) {
		if err := os.Rename(built, prev); err != nil {
			return err
		}
		st.Prev = st.Commit
	} else {
		_ = removeIfThere(prev)
		st.Prev = ""
	}
	if err := os.Rename(filepath.Join(a.Dir, newName), built); err != nil {
		return err
	}
	st.Commit, st.Trial, st.RolledBack = commit, true, ""
	return saveState(a.Dir, st)
}

func (a *Applier) git(ctx context.Context, args ...string) (string, error) {
	out, err := a.cmd(ctx, a.Source, "git", args...)
	if err != nil {
		return "", errors.New(strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func (a *Applier) cmd(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	c := exec.CommandContext(ctx, name, args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOFLAGS=-buildvcs=false")
	if a.Cache != "" {
		c.Env = append(c.Env, "GOCACHE="+filepath.Join(a.Cache, "build"), "GOMODCACHE="+filepath.Join(a.Cache, "mod"))
	}
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	c.WaitDelay = 5 * time.Second
	err := c.Run()
	if ctx.Err() != nil {
		out.WriteString("\nstopped: it took longer than allowed\n")
		err = ctx.Err()
	}
	return out.Bytes(), err
}

func (a *Applier) notify() {
	if a.Notify != nil {
		a.Notify()
	}
}
