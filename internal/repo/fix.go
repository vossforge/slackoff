// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package repo

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The merge conflict of a pull request is fixed in a folder of its own, on
// no branch: the pull request's head as the code host has it, with the
// fresh base merged in. Both branches are fetched under refs/slackoff/,
// where the owner's own branches and remotes never see them. Only PushFix
// sends anything, and only when the owner presses for it: the merge, as the
// pull request's own head branch, never forced and never the base.

const (
	fixRefs      = "refs/slackoff/fix/"
	fetchTimeout = 3 * time.Minute
	pushTimeout  = 2 * time.Minute
)

// Remote is where a fix's branches are fetched from and pushed to: the
// repository's address on the code host, and the token for it, as git's
// environment only.
type Remote struct {
	URL string
	Env []string
}

// HostEnv hands git a token for one address, in its environment; user is
// the name the code host wants with a token (x-access-token on GitHub,
// oauth2 on GitLab).
func HostEnv(user, token, url string) []string {
	if token == "" {
		return nil
	}
	header := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+token))
	return []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http." + url + ".extraHeader", "GIT_CONFIG_VALUE_0=" + header}
}

var refName = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,200}$`)

// ValidBranch says whether name can be pushed to as it is: no option, no
// range, nothing git reads as more than a branch.
func ValidBranch(name string) bool {
	return refName.MatchString(name) && !strings.HasPrefix(name, "-") && !strings.HasPrefix(name, "/") && !strings.HasSuffix(name, "/") &&
		!strings.HasSuffix(name, ".lock") && !strings.Contains(name, "..") && !strings.Contains(name, "//") && !strings.Contains(name, "/.") && !strings.HasPrefix(name, ".")
}

// gitWith runs git with more in its environment and its own time limit;
// it answers with what git wrote to its error output when it fails.
func gitWith(limit time.Duration, dir string, env []string, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "LC_ALL=C", "GIT_ASKPASS=", "SSH_ASKPASS=")
	cmd.Env = append(cmd.Env, env...)
	var out, trouble bytes.Buffer
	cmd.Stdout, cmd.Stderr = &limited{max: MaxDiff, to: &out}, &limited{max: 64 << 10, to: &trouble}
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", trouble.String(), errors.New("git took too long")
	}
	if err != nil {
		return "", trouble.String(), errors.New(telling(trouble.String()))
	}
	return out.String(), trouble.String(), nil
}

// telling is the one line of git's error output that says what went wrong:
// git starts with where it pushed to, the code host's refusal comes after.
func telling(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "remote:"))
		low := strings.ToLower(line)
		for _, w := range []string{"denied", "rejected", "forbidden", "not allowed", "permission", "protected", "slackoff:", "fatal:", "error:", "403", "401"} {
			if strings.Contains(low, w) {
				return strings.TrimPrefix(strings.TrimPrefix(line, "fatal: "), "error: ")
			}
		}
	}
	return firstLine(text)
}

// fixPrefix is where one pull request's branches are fetched to.
func fixPrefix(id string) string {
	return fixRefs + strings.Trim(regexp.MustCompile(`[^A-Za-z0-9]+`).ReplaceAllString(id, "-"), "-") + "/"
}

// FetchFix fetches a pull request's head and base branches from the code
// host and returns the commits they stand on.
func (r Repo) FetchFix(id string, at Remote, head, base string) (headTip, baseTip string, err error) {
	if !ValidBranch(head) || !ValidBranch(base) {
		return "", "", errors.New("the branch names are not ones the app pushes to")
	}
	p := fixPrefix(id)
	if _, _, err := gitWith(fetchTimeout, r.Dir, at.Env, "fetch", "--no-tags", "--quiet", "--", at.URL,
		"+refs/heads/"+head+":"+p+"head", "+refs/heads/"+base+":"+p+"base"); err != nil {
		return "", "", errors.New("the branches could not be fetched: " + err.Error())
	}
	h, err1 := git(r.Dir, "rev-parse", "--verify", "--quiet", p+"head^{commit}")
	b, err2 := git(r.Dir, "rev-parse", "--verify", "--quiet", p+"base^{commit}")
	if err1 != nil || err2 != nil {
		return "", "", errors.New("the fetched branches were not found")
	}
	return strings.TrimSpace(h), strings.TrimSpace(b), nil
}

// PullRef is where a code host keeps the head of a pull request, also one
// opened from a fork: GitHub under refs/pull/, GitLab under
// refs/merge-requests/.
func PullRef(gitlab bool, number int) string {
	if gitlab {
		return "refs/merge-requests/" + strconv.Itoa(number) + "/head"
	}
	return "refs/pull/" + strconv.Itoa(number) + "/head"
}

// FetchPull fetches the head of a pull request, as PullRef names it, for a
// folder to test it in, and returns the commit it stands on.
func (r Repo) FetchPull(id string, at Remote, ref string) (string, error) {
	if !pullRef.MatchString(ref) {
		return "", errors.New("the pull request's head cannot be fetched")
	}
	p := fixPrefix(id)
	if _, _, err := gitWith(fetchTimeout, r.Dir, at.Env, "fetch", "--no-tags", "--quiet", "--", at.URL, "+"+ref+":"+p+"test"); err != nil {
		return "", errors.New("the pull request's head could not be fetched: " + err.Error())
	}
	h, err := git(r.Dir, "rev-parse", "--verify", "--quiet", p+"test^{commit}")
	if err != nil {
		return "", errors.New("the fetched head was not found")
	}
	return strings.TrimSpace(h), nil
}

var pullRef = regexp.MustCompile(`^refs/(pull|merge-requests)/[1-9][0-9]*/head$`)

// FixFolder makes path a folder that holds commit on no branch. What an
// earlier fix left there is taken away first; anything else in the way is
// left alone, and refused.
func (r Repo) FixFolder(path, commit string) error {
	if !filepath.IsAbs(path) {
		return errors.New("the fix's folder needs a full path")
	}
	if err := r.RemoveFix(path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return errors.New("the folder for the fix could not be created")
	}
	if _, err := git(r.Dir, "worktree", "add", "--detach", "--quiet", path, commit); err != nil {
		return errors.New("git could not make the fix's folder: " + err.Error())
	}
	return nil
}

// RemoveFix takes a fix's folder away: only one that holds no branch,
// made from this repository.
func (r Repo) RemoveFix(path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		_, _ = git(r.Dir, "worktree", "prune")
		return nil
	}
	if !isRepo(path) {
		return errors.New("something else is in the way of the fix's folder")
	}
	if now, err := git(path, "branch", "--show-current"); err != nil || strings.TrimSpace(now) != "" {
		return errors.New("the fix's folder holds a branch")
	}
	if _, err := git(r.Dir, "worktree", "remove", "--force", path); err != nil {
		return errors.New("git could not remove the fix's folder: " + err.Error())
	}
	return nil
}

// StartMerge merges base into the folder's commit and leaves the merge
// uncommitted; it returns the files left in conflict. With none, the merge
// is committed at once, with message.
func StartMerge(dir, base, message string) ([]string, error) {
	_, _, mergeErr := gitWith(timeout, dir, nil, "merge", "--no-ff", "--no-commit", base)
	out, err := git(dir, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	files := strings.Fields(out)
	switch {
	case len(files) > 0:
		return files, nil
	case mergeErr != nil:
		return nil, errors.New("git could not merge: " + mergeErr.Error())
	}
	args := []string{"commit", "--quiet", "--no-verify", "-m", message}
	if who, _ := git(dir, "config", "user.email"); strings.TrimSpace(who) == "" { // a machine where git was never told who commits
		args = append([]string{"-c", "user.name=SlackOff", "-c", "user.email=slackoff@localhost"}, args...)
	}
	if _, err := git(dir, args...); err != nil {
		return nil, errors.New("git could not commit the merge: " + err.Error())
	}
	return nil, nil
}

// Merged returns the folder's merge of head and base: a commit whose two
// parents are exactly those, with nothing left in conflict or uncommitted.
func Merged(dir, head, base string) (string, error) {
	out, err := git(dir, "rev-list", "--parents", "-n", "1", "HEAD")
	if err != nil {
		return "", err
	}
	f := strings.Fields(out)
	if len(f) != 3 || f[1] != head || f[2] != base {
		return "", errors.New("the merge was not committed")
	}
	if left, _ := git(dir, "diff", "--name-only", "--diff-filter=U"); strings.TrimSpace(left) != "" {
		return "", errors.New("some files are still in conflict")
	}
	if changed, _ := git(dir, "status", "--porcelain", "--untracked-files=no"); strings.TrimSpace(changed) != "" {
		return "", errors.New("some changes are not committed")
	}
	return f[0], nil
}

// FixDiff is what the merge changes in files, compared with the pull
// request's head: how the conflicts were resolved.
func FixDiff(dir, head string, files []string) (string, error) {
	if len(files) == 0 {
		return "", nil
	}
	return git(dir, append([]string{"diff", "--no-color", "--no-ext-diff", head, "HEAD", "--"}, files...)...)
}

// PushFix pushes commit as branch, and nothing else: no other branch, no
// tag, never with force. The code host refuses what is not a fast-forward.
func PushFix(dir string, at Remote, commit, branch string) error {
	if !ValidBranch(branch) || len(commit) < 7 || strings.Trim(commit, "0123456789abcdef") != "" {
		return errors.New("only the pull request's own branch is pushed")
	}
	env := append([]string{PushVar + "=" + branch}, at.Env...)
	_, _, err := gitWith(pushTimeout, dir, env, "push", "--quiet", "--", at.URL, commit+":refs/heads/"+branch)
	return err
}
