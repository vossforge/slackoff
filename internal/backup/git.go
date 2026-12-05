// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package backup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// gitTimeout is long: a first bundle of a large repository takes a while.
const gitTimeout = 10 * time.Minute

// git runs git in dir and returns what it printed. It never asks anybody
// anything and never reaches another machine: every command here reads or
// writes local files only.
func git(dir string, env []string, args ...string) (string, error) {
	var out bytes.Buffer
	err := gitTo(&out, dir, env, args...)
	return out.String(), err
}

func gitTo(w io.Writer, dir string, env []string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "LC_ALL=C"), env...)
	var trouble bytes.Buffer
	cmd.Stdout, cmd.Stderr = w, &trouble
	if err := cmd.Run(); err != nil {
		line := strings.TrimSpace(trouble.String())
		if i := strings.IndexByte(line, '\n'); i >= 0 {
			line = line[:i]
		}
		if line == "" {
			line = "git did not answer"
		}
		return errors.New(line)
	}
	return nil
}

// unpublished returns the local branches that hold a commit no remote has.
func unpublished(dir string) ([]string, error) {
	text, err := git(dir, nil, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, b := range strings.Fields(text) {
		ahead, err := git(dir, nil, "rev-list", "-n", "1", "refs/heads/"+b, "--not", "--remotes")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(ahead) != "" {
			out = append(out, b)
		}
	}
	return out, nil
}

// bundle writes the named branches to a git bundle, without the commits a
// remote has already: those are where they were.
func bundle(dir, file string, branches []string) error {
	args := []string{"bundle", "create", "--quiet", file}
	for _, b := range branches {
		args = append(args, "refs/heads/"+b)
	}
	args = append(args, "--not", "--remotes")
	if err := gitTo(io.Discard, dir, nil, args...); err != nil {
		os.Remove(file)
		return err
	}
	return os.Chmod(file, 0o600)
}

// patch writes what is changed in dir and not committed, new files
// included, as one patch git can apply. It uses an index of its own, so the
// owner's staged changes stay as they are. It says whether there was
// anything to write.
func patch(dir, file string) (bool, error) {
	if _, err := git(dir, nil, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return false, nil // no commit yet: nothing to compare with
	}
	index := file + ".index"
	defer os.Remove(index)
	env := []string{"GIT_INDEX_FILE=" + index}
	if _, err := git(dir, env, "read-tree", "HEAD"); err != nil {
		return false, err
	}
	if _, err := git(dir, env, "add", "--all"); err != nil {
		return false, err
	}
	out, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false, errors.New("the patch could not be written")
	}
	err = gitTo(out, dir, env, "diff", "--cached", "--binary", "--no-color", "--no-ext-diff", "HEAD")
	info, serr := out.Stat()
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil || serr != nil || info.Size() == 0 {
		os.Remove(file)
		return false, err
	}
	return true, nil
}
