// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package apply

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// repo makes a small Go module in a git repository, shaped like the app.
func repo(t *testing.T, testBody string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":                    "module example.invalid/app\n\ngo 1.22\n",
		"cmd/slackoff/main.go":      "package main\n\nfunc main() {}\n",
		"cmd/slackoff/main_test.go": "package main\n\nimport \"testing\"\n\nfunc TestIt(t *testing.T) {\n" + testBody + "\n}\n",
		"web/static/index.html":     "page\n",
	}
	for name, body := range files {
		writeFile(t, filepath.Join(dir, name), body)
	}
	git(t, dir, "init", "-q")
	commit(t, dir, "first")
	return dir
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=")
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func commit(t *testing.T, dir, msg string) {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", msg)
}

func head(t *testing.T, dir string) string {
	out := git(t, dir, "rev-parse", "HEAD")
	return out[:len(out)-1]
}

func applier(t *testing.T, src string) (*Applier, *atomic.Int32) {
	restarts := new(atomic.Int32)
	return &Applier{Source: src, Dir: filepath.Join(t.TempDir(), "bin"), Limit: 2 * time.Minute, Restart: func() { restarts.Add(1) }}, restarts
}

func TestCheckSeesNewCodeButNotNewPages(t *testing.T) {
	src := repo(t, "")
	a, _ := applier(t, src)
	ctx := context.Background()
	a.Check(ctx)
	if s := a.Status(); s != nil {
		t.Fatalf("at the start: %+v", s)
	}
	if st := loadState(a.Dir); st.Seen != head(t, src) {
		t.Fatalf("the image's code was not noted: %+v", st)
	}
	writeFile(t, filepath.Join(src, "web/static/index.html"), "new page\n")
	commit(t, src, "page")
	a.Check(ctx)
	if s := a.Status(); s != nil {
		t.Fatalf("a page change, which shows at once, asked for Apply: %+v", s)
	}
	writeFile(t, filepath.Join(src, "cmd/slackoff/main.go"), "package main\n\nfunc main() { println() }\n")
	commit(t, src, "code")
	a.Check(ctx)
	if s := a.Status(); s == nil || s.State != "changed" {
		t.Fatalf("a code change: %+v", s)
	}
}

func TestApplyRefusesWhenTheTestsFail(t *testing.T) {
	src := repo(t, `t.Fatal("broken")`)
	a, restarts := applier(t, src)
	if err := a.Apply(); err != nil {
		t.Fatal(err)
	}
	a.wait()
	if s := a.Status(); s == nil || s.State != "failed" || s.Step != "tests" {
		t.Fatalf("status %+v", s)
	}
	if restarts.Load() != 0 {
		t.Fatal("the app was restarted")
	}
	for _, name := range []string{programName, newName} {
		if exists(filepath.Join(a.Dir, name)) {
			t.Fatalf("%s is there", name)
		}
	}
	if st := loadState(a.Dir); st.Commit != "" || st.Trial {
		t.Fatalf("state %+v", st)
	}
	if b, _ := os.ReadFile(filepath.Join(a.Dir, logName)); len(b) == 0 {
		t.Fatal("the failure was not written down")
	}
	a.Dismiss()
	if s := a.Status(); s != nil {
		t.Fatalf("after dismiss: %+v", s)
	}
}

func TestApplyRefusesWhatDoesNotBuild(t *testing.T) {
	src := repo(t, "")
	writeFile(t, filepath.Join(src, "cmd/slackoff/main.go"), "package main\n\nfunc main() { nope() }\n")
	commit(t, src, "broken")
	a, restarts := applier(t, src)
	_ = a.Apply()
	a.wait()
	if s := a.Status(); s == nil || s.State != "failed" || s.Step != "build" || restarts.Load() != 0 {
		t.Fatalf("status %+v, restarts %d", s, restarts.Load())
	}
}

func TestApplyBuildsTheCommitAndHandsItOver(t *testing.T) {
	src := repo(t, "")
	a, restarts := applier(t, src)
	// Not committed: not applied.
	writeFile(t, filepath.Join(src, "cmd/slackoff/main.go"), "package main\n\nfunc main() { nope() }\n")
	if err := a.Apply(); err != nil {
		t.Fatal(err)
	}
	if err := a.Apply(); err != ErrBusy {
		t.Fatalf("a second apply: %v", err)
	}
	deadline := time.Now().Add(2 * time.Minute)
	for restarts.Load() == 0 && time.Now().Before(deadline) {
		if s := a.Status(); s != nil && s.State == "failed" {
			b, _ := os.ReadFile(filepath.Join(a.Dir, logName))
			t.Fatalf("failed at %s:\n%s", s.Step, b)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if restarts.Load() != 1 {
		t.Fatal("the app was not restarted")
	}
	st := loadState(a.Dir)
	if st.Commit != head(t, src) || !st.Trial || st.Prev != "" {
		t.Fatalf("state %+v", st)
	}
	if !exists(filepath.Join(a.Dir, programName)) || exists(filepath.Join(a.Dir, "src")) {
		t.Fatal("the program is not in place, or the build folder was left")
	}
}
