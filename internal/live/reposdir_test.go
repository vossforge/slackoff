// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"path/filepath"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/repo"
)

// Without a folder of repositories the app says so; the folder named on the
// first start is used at once and kept for the next start. In the container
// it is mounted, never named.
func TestTheFolderOfRepositoriesIsAskedForWhenMissing(t *testing.T) {
	f := newLive(t)
	f.o.Repos = func(string) []repo.Repo { return nil }
	if s := f.Facts().Setup; s == nil || !s.ReposMissing {
		t.Fatalf("no folder and no copies, and the setup says %+v", s)
	}
	for _, bad := range []string{"code", filepath.Join(t.TempDir(), "gone")} {
		if err := f.do(t, action.Action{Type: "setup.repos", Text: bad}); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	dir := t.TempDir()
	if err := f.do(t, action.Action{Type: "setup.repos", Text: " " + dir + "/ "}); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := f.store.Meta(MetaReposDir); got != dir || f.reposDir() != dir || f.copyDir() != dir {
		t.Errorf("the folder is %q, kept as %q, copies go to %q", f.reposDir(), got, f.copyDir())
	}
	if f.Facts().Setup.ReposMissing {
		t.Error("a named folder is still missing")
	}

	f.o.Container = true
	if err := f.do(t, action.Action{Type: "setup.repos", Text: dir}); err == nil {
		t.Error("a folder was named in the container")
	}
}
