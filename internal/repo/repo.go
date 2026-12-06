// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package repo is what the app itself does with git: it finds the owner's
// repositories, gives every task its own folder and branch (a worktree, so
// the owner's own checkout is never touched), and reads what a branch holds.
// It only reads and creates local things. It fetches only to make a copy
// of a picked repository (copy.go) and to fix a pull request's merge
// conflict (fix.go); it pushes only that fix, when the owner presses for
// it. It deletes a task's own folder and branch, when the owner closes the
// task, and a fix's folder.
package repo

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	// BranchPrefix marks the branches agents work in.
	BranchPrefix = "agent/"
	// MaxDiff is how much of a diff is read; a longer one is cut there.
	MaxDiff = 4 << 20
	// MaxSlug is how long the readable part of a branch name may be.
	MaxSlug = 40

	timeout = 30 * time.Second
)

// Repo is one repository on this machine.
type Repo struct {
	Name          string // the folder's name
	Dir           string
	DefaultBranch string
	GitHub        string // owner/name on GitHub when origin points there
	// OriginHost and OriginPath say where origin points, whatever code host
	// that is: the host name in lower case and the path of the repository
	// there. Both are empty when there is no origin or it is not understood.
	OriginHost, OriginPath string
}

// State is what a branch looks like right now.
type State struct {
	Tip   string // the latest commit
	Ahead int    // commits the base does not have
	Dirty bool   // something is changed but not committed
}

func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	// Never wait for a person, never page, always answer in the same words.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "LC_ALL=C", "GIT_OPTIONAL_LOCKS=0")
	var out, trouble bytes.Buffer
	cmd.Stdout, cmd.Stderr = &limited{max: MaxDiff, to: &out}, &trouble
	if err := cmd.Run(); err != nil {
		return "", errors.New(firstLine(trouble.String()))
	}
	return out.String(), nil
}

// limited keeps the first max bytes and quietly drops the rest.
type limited struct {
	max int
	to  *bytes.Buffer
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.to.Len(); room > 0 {
		l.to.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	if text == "" {
		return "git did not answer"
	}
	return text
}

func isRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// Find returns the repositories in a folder: the folder itself when it is
// one, otherwise the folders directly inside it, by name.
func Find(dir string) []Repo {
	if dir == "" {
		return nil
	}
	var dirs []string
	if isRepo(dir) {
		dirs = []string{dir}
	} else {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if sub := filepath.Join(dir, e.Name()); e.IsDir() && !strings.HasPrefix(e.Name(), ".") && isRepo(sub) {
				dirs = append(dirs, sub)
			}
		}
	}
	var out []Repo
	for _, d := range dirs {
		r := Repo{Name: filepath.Base(d), Dir: d, DefaultBranch: defaultBranch(d)}
		if address, err := git(d, "config", "--get", "remote.origin.url"); err == nil { // reading the address sends nothing anywhere
			r.GitHub = GitHubName(strings.TrimSpace(address))
			r.OriginHost, r.OriginPath = Origin(strings.TrimSpace(address))
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Origin reads the host and the path of a repository out of the address
// git has for it, in any of the forms git writes: https, ssh, or the short
// form with a colon. A name or password in the address is left out.
func Origin(address string) (host, path string) {
	rest := address
	switch {
	case strings.Contains(address, "://"):
		_, rest, _ = strings.Cut(address, "://")
		if i := strings.Index(rest, "/"); i >= 0 {
			host, path = rest[:i], rest[i+1:]
		}
	case strings.Contains(address, ":") && !strings.HasPrefix(address, "/"):
		host, path, _ = strings.Cut(rest, ":")
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	if name, port, ok := strings.Cut(host, ":"); ok && strings.Trim(port, "0123456789") == "" {
		host = name
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if host == "" || path == "" || strings.ContainsAny(host+path, " ?#@\\") || !strings.Contains(path, "/") {
		return "", ""
	}
	return strings.ToLower(host), path
}

// GitHubName reads owner/name out of the address of a repository on
// GitHub, or returns "" for any other address.
func GitHubName(address string) string {
	const host = "github.com"
	for _, start := range []string{"https://" + host + "/", "git@" + host + ":", "ssh://git@" + host + "/", "git://" + host + "/"} {
		if rest, ok := strings.CutPrefix(address, start); ok {
			rest = strings.TrimSuffix(strings.TrimSuffix(rest, "/"), ".git")
			if owner, name, ok := strings.Cut(rest, "/"); ok && owner != "" && name != "" && !strings.ContainsAny(rest, " ?#@:") && !strings.Contains(name, "/") {
				return rest
			}
		}
	}
	return ""
}

// defaultBranch is the branch work starts from: the one the code host
// calls the default when that is known here, else the one checked out.
func defaultBranch(dir string) string {
	if ref, err := git(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if name := strings.TrimPrefix(strings.TrimSpace(ref), "origin/"); name != "" && exists(dir, "refs/heads/"+name) {
			return name
		}
	}
	if name, err := git(dir, "branch", "--show-current"); err == nil && strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name)
	}
	return "main"
}

func exists(dir, ref string) bool {
	_, err := git(dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return err == nil
}

// Slug turns a title into the readable part of a branch name: lower-case
// letters, digits and dashes, cut at a whole word.
func Slug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		} else {
			dash = true
		}
	}
	slug := b.String()
	if len(slug) > MaxSlug {
		slug = slug[:MaxSlug]
		if i := strings.LastIndexByte(slug, '-'); i > 0 {
			slug = slug[:i]
		}
	}
	return slug
}

// Branch names the branch of a task.
func Branch(key, title string) string {
	name := BranchPrefix + strings.ToLower(key)
	if slug := Slug(title); slug != "" {
		name += "-" + slug
	}
	return name
}

// Worktree gives a task its own folder with its own branch, started from
// base. A folder that already holds that branch is kept as it is, so a task
// can be continued after a restart.
func (r Repo) Worktree(path, branch, base string) error {
	if !strings.HasPrefix(branch, BranchPrefix) || strings.ContainsAny(branch, " ~^:?*[\\") || strings.Contains(branch, "..") {
		return errors.New("the branch name is not one an agent may use")
	}
	if !filepath.IsAbs(path) { // git would read it from inside the repository
		return errors.New("the task's folder needs a full path")
	}
	if isRepo(path) {
		if now, err := git(path, "branch", "--show-current"); err == nil && strings.TrimSpace(now) == branch {
			return nil
		}
		return errors.New("the task's folder holds something else")
	}
	if !exists(r.Dir, "refs/heads/"+base) {
		return errors.New("the branch " + base + " was not found in " + r.Name)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return errors.New("the folder for the task could not be created")
	}
	args := []string{"worktree", "add", "-b", branch, path, base}
	if exists(r.Dir, "refs/heads/"+branch) { // started before, its folder was removed
		args = []string{"worktree", "add", path, branch}
	}
	if _, err := git(r.Dir, args...); err != nil {
		return errors.New("git could not make the task's folder: " + err.Error())
	}
	return nil
}

// Remove takes a task's folder and its branch away again. It touches only
// what Worktree made: a branch agents work in, and a folder that holds
// exactly that branch. Whether anything would be lost is the caller's
// question to the owner; here it is removed.
func (r Repo) Remove(path, branch string) error {
	if !strings.HasPrefix(branch, BranchPrefix) || strings.ContainsAny(branch, " ~^:?*[\\") || strings.Contains(branch, "..") {
		return errors.New("the branch name is not one an agent may use")
	}
	if !filepath.IsAbs(path) {
		return errors.New("the task's folder needs a full path")
	}
	if isRepo(path) {
		if now, err := git(path, "branch", "--show-current"); err != nil || strings.TrimSpace(now) != branch {
			return errors.New("the task's folder holds something else")
		}
		if _, err := git(r.Dir, "worktree", "remove", "--force", path); err != nil {
			return errors.New("git could not remove the task's folder: " + err.Error())
		}
	} else if _, err := git(r.Dir, "worktree", "prune"); err != nil { // the folder is gone already: git forgets it
		return errors.New("git could not forget the task's folder: " + err.Error())
	}
	if exists(r.Dir, "refs/heads/"+branch) {
		if _, err := git(r.Dir, "branch", "-D", branch); err != nil {
			return errors.New("git could not remove the task's branch: " + err.Error())
		}
	}
	return nil
}

// Look says what the branch checked out in dir holds compared with base.
func Look(dir, base string) (State, error) {
	tip, err := git(dir, "rev-parse", "HEAD")
	if err != nil {
		return State{}, err
	}
	s := State{Tip: strings.TrimSpace(tip)}
	if count, err := git(dir, "rev-list", "--count", base+"..HEAD"); err == nil {
		s.Ahead, _ = strconv.Atoi(strings.TrimSpace(count))
	}
	changed, err := git(dir, "status", "--porcelain")
	if err != nil {
		return s, err
	}
	s.Dirty = strings.TrimSpace(changed) != ""
	return s, nil
}

// Diff returns what the branch checked out in dir changes compared with
// the point where it left base.
func Diff(dir, base string) (string, error) {
	return git(dir, "diff", "--no-color", "--no-ext-diff", base+"...HEAD")
}

// Commit is one commit of a branch, as a page lists it.
type Commit struct {
	Hash   string // shortened
	Title  string // its first line
	Time   time.Time
	Pushed bool // the code host has it
}

// MaxCommits is how many commits of a branch are listed at most.
const MaxCommits = 50

// Commits lists what branch holds that base does not: first the commits
// not pushed yet, then the pushed ones, newest first within each. What is
// pushed is what the branch's upstream holds; with no upstream, the branch
// of the same name on origin; with neither, nothing is.
func Commits(dir, branch, base string) ([]Commit, error) {
	if !ValidBranch(branch) || base == "" || strings.HasPrefix(base, "-") {
		return nil, errors.New("not a branch the app reads")
	}
	head := "refs/heads/" + branch
	out, err := git(dir, "log", "--no-color", "--format=%H%x1f%h%x1f%ct%x1f%s", "-n", strconv.Itoa(MaxCommits), base+".."+head, "--")
	if err != nil {
		return nil, err
	}
	// with an upstream, what it does not hold is not pushed; without one, nothing is
	var ahead map[string]bool // the commits the upstream lacks
	if up := upstream(dir, branch); up != "" {
		if on, err := git(dir, "rev-list", up+".."+head, "--"); err == nil {
			ahead = map[string]bool{}
			for _, h := range strings.Fields(on) {
				ahead[h] = true
			}
		}
	}
	var fresh, old []Commit
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.SplitN(line, "\x1f", 4)
		if len(f) != 4 {
			continue
		}
		sec, _ := strconv.ParseInt(f[2], 10, 64)
		c := Commit{Hash: f[1], Title: f[3], Time: time.Unix(sec, 0).UTC(), Pushed: ahead != nil && !ahead[f[0]]}
		if c.Pushed {
			old = append(old, c)
		} else {
			fresh = append(fresh, c)
		}
	}
	return append(fresh, old...), nil
}

// upstream names what branch is pushed to, or nothing when it has never
// been pushed from here.
func upstream(dir, branch string) string {
	if up, err := git(dir, "rev-parse", "--verify", "--quiet", "--symbolic-full-name", branch+"@{upstream}"); err == nil && strings.TrimSpace(up) != "" {
		return strings.TrimSpace(up)
	}
	if exists(dir, "refs/remotes/origin/"+branch) {
		return "refs/remotes/origin/" + branch
	}
	return ""
}

// Has says whether the repository holds ref.
func (r Repo) Has(ref string) bool { return exists(r.Dir, ref) }

// Published says whether the owner has pushed this commit as this branch:
// git remembers what it last sent to the code host.
func (r Repo) Published(branch, tip string) bool {
	return tip != "" && r.Sent(branch) == tip
}

// Sent returns the commit the owner last pushed as this branch, or nothing
// when it was never pushed from here.
func (r Repo) Sent(branch string) string {
	sent, err := git(r.Dir, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(sent)
}

// MarkSent records that branch was pushed to the code host at commit, as a
// push from this folder would have.
func (r Repo) MarkSent(branch, commit string) error {
	if !ValidBranch(branch) {
		return errors.New("not a branch the app pushes")
	}
	_, err := git(r.Dir, "update-ref", "refs/remotes/origin/"+branch, commit)
	return err
}

// Contains says whether commit is tip or one of its ancestors in dir.
func Contains(dir, tip, commit string) bool {
	if tip == "" || commit == "" {
		return false
	}
	_, err := git(dir, "merge-base", "--is-ancestor", commit, tip)
	return err == nil
}

// Active is when the newest commit of any branch the folder knows was made,
// its own or one fetched from the code host; zero when it has none.
func (r Repo) Active() time.Time {
	out, err := git(r.Dir, "for-each-ref", "--sort=-committerdate", "--count=1", "--format=%(committerdate:unix)", "refs/heads", "refs/remotes")
	if err != nil {
		return time.Time{}
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil || sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}
