// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package agents knows the coding agents the app can run its work on and
// finds out whether one is installed on this machine, and whether it is
// signed in. It never reads an agent's sign-in: each agent keeps its own.
package agents

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Engine is one coding agent.
type Engine struct {
	ID      string
	Name    string
	Command string
	// Also lists other programs the same agent is reached through, tried
	// when Command is not found.
	Also []string
	// ReadsOnly marks an agent that answers and reviews but is never given
	// work that changes files.
	ReadsOnly bool
}

// Commands lists the programs of an engine, the preferred one first.
func (e Engine) Commands() []string { return append([]string{e.Command}, e.Also...) }

// Engines lists the agents the app can work with, in the order shown.
var Engines = []Engine{
	{ID: "claude-code", Name: "Claude Code", Command: "claude"},
	{ID: "codex", Name: "Codex", Command: "codex"},
	{ID: "gemini", Name: "Gemini", Command: "agy", Also: []string{"gemini"}, ReadsOnly: true},
}

// Known returns the engine with this id.
func Known(id string) (Engine, bool) {
	for _, e := range Engines {
		if e.ID == id {
			return e, true
		}
	}
	return Engine{}, false
}

// Found is the result of looking for one engine.
type Found struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Command   string `json:"command"`
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	ReadsOnly bool   `json:"readsOnly,omitempty"`
}

const (
	versionTimeout = 5 * time.Second
	maxVersion     = 40
)

// Detector looks for engines. The zero value uses this machine; tests
// replace the two functions.
type Detector struct {
	Look func(command string) (path string, ok bool)
	Run  func(ctx context.Context, path string, args ...string) (string, error)
	// Home is where an agent keeps its files; empty: this user's home.
	Home string
}

// Detect looks for every engine.
func (d Detector) Detect() []Found {
	out := make([]Found, 0, len(Engines))
	for _, e := range Engines {
		out = append(out, d.detect(e))
	}
	return out
}

func (d Detector) detect(e Engine) Found {
	look, run := d.Look, d.Run
	if look == nil {
		look = Look
	}
	if run == nil {
		run = runCommand
	}
	f := Found{ID: e.ID, Name: e.Name, Command: e.Command, ReadsOnly: e.ReadsOnly}
	path, ok := e.Program(look)
	if !ok {
		return f
	}
	f.Installed, f.Command = true, filepath.Base(path)
	ctx, cancel := context.WithTimeout(context.Background(), versionTimeout)
	defer cancel()
	if out, err := run(ctx, path, "--version"); err == nil {
		f.Version = cleanVersion(out)
	}
	return f
}

// Program finds the program an engine is reached through, with the given
// way of looking for a command.
func (e Engine) Program(look func(command string) (string, bool)) (string, bool) {
	for _, command := range e.Commands() {
		if path, ok := look(command); ok {
			return path, true
		}
	}
	return "", false
}

// Look finds a command on the PATH and, because a program started in the
// background often has a shorter PATH than a terminal, in the folders where
// these tools are usually installed.
func Look(command string) (string, bool) {
	if path, err := exec.LookPath(command); err == nil {
		return path, true
	}
	dirs := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append([]string{filepath.Join(home, ".local", "bin"), filepath.Join(home, "bin"), filepath.Join(home, ".npm-global", "bin")}, dirs...)
	}
	for _, dir := range dirs {
		path := filepath.Join(dir, command)
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return path, true
		}
	}
	return "", false
}

func runCommand(ctx context.Context, path string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = nil
	out, err := cmd.Output()
	return string(out), err
}

// runBoth runs a program and gives what it printed on both outputs.
func runBoth(ctx context.Context, path string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = nil
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// cleanVersion keeps the first line of what the program printed, without
// anything that is not plain text, and not longer than a label can be. When
// a word of that line is a version number, only that word is kept.
func cleanVersion(out string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	line = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, line)
	line = strings.TrimSpace(line)
	for _, word := range strings.Fields(line) {
		if word[0] >= '0' && word[0] <= '9' && strings.Contains(word, ".") {
			line = word
			break
		}
	}
	if r := []rune(line); len(r) > maxVersion {
		line = string(r[:maxVersion])
	}
	return line
}
