// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/repo"
)

// A repository picked on GitHub gets its copy here without a step of the
// owner's; one that failed is tried again only when asked.
func TestCopiesOfPickedRepositories(t *testing.T) {
	f := newLive(t)
	f.o.CopiesDir = filepath.Join(t.TempDir(), "repos")
	var mu sync.Mutex
	var asked []string
	fail := true
	f.o.Copy = func(_ context.Context, dir, name, tok string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, name)
		if tok != token {
			t.Errorf("the copy is not read with the saved token")
		}
		if fail {
			return "", errors.New("could not read from remote repository")
		}
		return filepath.Join(dir, "shop"), nil
	}
	found := false
	f.o.Repos = func(string) []repo.Repo {
		mu.Lock()
		defer mu.Unlock()
		if !found {
			return nil
		}
		return []repo.Repo{{Name: "shop", GitHub: "example-org/shop"}}
	}
	if err := f.do(t, action.Action{Type: "setup.engine", ID: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "pick.set", Scope: "repo", ID: "example-org/shop", Mode: model.PickWorking}); err != nil {
		t.Fatal(err)
	}
	settle := func(want model.Capability) model.Capability {
		t.Helper()
		var c model.Capability
		for i := 0; i < 200; i++ {
			if c = capability(f.Facts(), "tasks"); c.State == want.State && c.Text == want.Text {
				return c
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("tasks = %+v; want %s %q", c, want.State, want.Text)
		return c
	}
	c := settle(model.Capability{State: model.CapNeeds, Text: "Could not get a copy of example-org/shop"})
	if c.Act != "repos.get" {
		t.Errorf("a failed copy cannot be tried again: %+v", c)
	}
	mu.Lock()
	if len(asked) != 1 || asked[0] != "example-org/shop" {
		t.Errorf("asked for %v", asked)
	}
	fail, found = false, false
	mu.Unlock()
	// asked again by the owner, it works
	if err := f.do(t, action.Action{Type: "repos.get"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		f.mu.Lock()
		running := f.copies.running != ""
		f.mu.Unlock()
		mu.Lock()
		n := len(asked)
		mu.Unlock()
		if n == 2 && !running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	found = true
	mu.Unlock()
	f.mu.Lock()
	f.reposAt = time.Time{}
	f.mu.Unlock()
	settle(model.Capability{State: model.CapReady, Text: ""})
	if _, err := os.Stat(f.o.CopiesDir); err != nil {
		t.Errorf("the folder for copies is not made: %v", err)
	}
}

func TestCopyNamesAreChecked(t *testing.T) {
	for name, ok := range map[string]bool{"example-org/shop": true, "example-org/shop.web": true, "../shop": false, "example-org/..": false, "example-org/.git": false, "a/b/c": false, "example-org/-x y": false} {
		if repo.ValidGitHub(name) != ok {
			t.Errorf("%q: valid = %v", name, !ok)
		}
	}
	if _, err := repo.CopyGitHub(context.Background(), t.TempDir(), "../shop", ""); err == nil {
		t.Error("a name that leaves the folder is copied")
	}
}
