// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package repo

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// CopyTimeout is how long one copy of a repository may take.
const CopyTimeout = 15 * time.Minute

var gitHubRepo = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)

// ValidGitHub says whether owner/name can be the name of a repository on GitHub.
func ValidGitHub(name string) bool {
	return gitHubRepo.MatchString(name) && !strings.Contains(name, "..") && !strings.HasPrefix(name, ".") && !strings.Contains(name, "/.")
}

// CopyGitHub makes a copy of a GitHub repository in a new folder inside
// dir, for the tasks' own branches, and returns its folder. The copy is
// guarded (guard.go): agents push their own branches from it, never the
// default one. The token goes to git in its environment only: it is not on
// the command line, where every account on the machine could see it, and
// it is not written into the copy; a run that may push is handed it again.
// A half-made copy is never left where Find looks.
func CopyGitHub(ctx context.Context, dir, name, token string) (string, error) {
	if !ValidGitHub(name) {
		return "", errors.New("not the name of a repository on GitHub")
	}
	owner, base, _ := strings.Cut(name, "/")
	to := filepath.Join(dir, base)
	if _, err := os.Stat(to); err == nil {
		to = filepath.Join(dir, owner+"-"+base)
	}
	if _, err := os.Stat(to); err == nil {
		return "", errors.New("a folder named " + filepath.Base(to) + " is in the way")
	}
	part := filepath.Join(dir, "."+filepath.Base(to)+".part")
	_ = os.RemoveAll(part) // a copy that stopped half-way before
	ctx, cancel := context.WithTimeout(ctx, CopyTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "clone", "--quiet", "--", "https://github.com/"+name+".git", part)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "GIT_ASKPASS=", "SSH_ASKPASS=")
	cmd.Env = append(cmd.Env, tokenEnv(token, "https://github.com/")...)
	var trouble bytes.Buffer
	cmd.Stderr = &trouble
	if err := cmd.Run(); err != nil {
		_ = os.RemoveAll(part)
		if ctx.Err() != nil {
			return "", errors.New("the copy took too long")
		}
		return "", errors.New(firstLine(trouble.String()))
	}
	head, err := git(part, "symbolic-ref", "--short", "HEAD")
	if err == nil {
		err = Guard(part, strings.TrimSpace(head))
	}
	if err != nil { // a copy without its guard is not kept
		_ = os.RemoveAll(part)
		return "", errors.New("the copy could not be guarded: " + err.Error())
	}
	if err := os.Rename(part, to); err != nil {
		_ = os.RemoveAll(part)
		return "", err
	}
	return to, nil
}
