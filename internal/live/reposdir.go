// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// MetaReposDir keeps the folder with the owner's repositories named on the
// first start, for a run of the app started without -repos.
const MetaReposDir = "repos.dir"

// reposDir is the folder with the owner's repositories: the one the app was
// started with, or the one the owner named since.
func (l *Live) reposDir() string {
	if p := l.namedRepos.Load(); p != nil {
		return *p
	}
	return l.o.ReposDir
}

// reposMissing says that the agents have no repositories to work in: no
// folder was given and the app made no copies. Tasks, conflict fixes and
// the study of the repositories need one.
func (l *Live) reposMissing() bool {
	return l.reposDir() == "" && len(l.repositories()) == 0
}

// nameRepos takes the folder with the owner's repositories, named on the
// first start or later, and uses it at once and on every later start. In
// the container the folder is mounted in compose.yaml, not named here.
func (l *Live) nameRepos(dir string) error {
	if l.o.Container {
		return refuse("in the container the folder is mounted in compose.yaml: add the line shown, then run docker compose up -d")
	}
	dir = strings.TrimSpace(dir)
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return refuse("give the folder's full path")
		}
		dir = filepath.Join(home, dir[1:])
	}
	if !filepath.IsAbs(dir) {
		return refuse("give the folder's full path, for example ~/code")
	}
	dir = filepath.Clean(dir)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return refuse("there is no folder %s on this machine", dir)
	}
	if err := l.o.Store.SetMeta(MetaReposDir, dir); err != nil {
		return err
	}
	l.namedRepos.Store(&dir)
	l.mu.Lock()
	l.reposAt = time.Time{} // look in the new folder at once
	l.mu.Unlock()
	l.changed()
	return nil
}
