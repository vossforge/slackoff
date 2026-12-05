// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package apply lets a change the assistant made to the app's own code take
// effect without a new image: the owner presses Apply, the app builds and
// tests the new code, and a small launcher starts it in place of the old
// one, going back to the old one by itself when the new one does not start.
//
// Everything lives in one folder of the data volume:
//
//	slackoff       the program built from the source, when there is one
//	slackoff.prev  the one before it, to go back to
//	slackoff.new   a build that is not tested yet
//	state.json     which commit runs, and whether it is on trial
//	apply.log      what the last build or test that failed said
package apply

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// RestartCode is the exit code with which the app asks its launcher to
// start the program again: the newly applied one.
const RestartCode = 75

// SupervisedEnv is set by the launcher for the program it starts.
const SupervisedEnv = "SLACKOFF_SUPERVISED"

const (
	programName = "slackoff"
	prevName    = "slackoff.prev"
	newName     = "slackoff.new"
	stateName   = "state.json"
	logName     = "apply.log"
)

// State is what the launcher and the app tell each other through the data
// volume.
type State struct {
	// Base identifies the image's own program the built ones replace. A
	// new image makes them stale.
	Base string `json:"base,omitempty"`
	// Commit is the source commit of the program in use; empty for the
	// image's own program.
	Commit string `json:"commit,omitempty"`
	// Prev is the commit of slackoff.prev.
	Prev string `json:"prev,omitempty"`
	// Seen is the source commit when the image's own program first ran
	// with it: what it counts as its own code.
	Seen string `json:"seen,omitempty"`
	// Trial is set until a newly applied program has answered once.
	Trial bool `json:"trial,omitempty"`
	// RolledBack is the commit that did not start and was taken back.
	RolledBack string `json:"rolledBack,omitempty"`
}

func loadState(dir string) State {
	var s State
	b, err := os.ReadFile(filepath.Join(dir, stateName))
	if err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

func saveState(dir string, s State) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, stateName+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, stateName))
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
