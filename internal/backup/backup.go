// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package backup keeps copies of the app's own data in a folder on this
// machine, so nothing is lost with a broken disk image, a removed container
// volume or a reinstalled machine, and puts them back.
//
// A backup holds no secret at all, not even a sealed one: no key, no sealed
// sign-in, no passphrase hash, no login session and nothing of the agents'
// own sign-ins. After a restore the owner chooses a passphrase, connects
// the code hosts again and signs the agent in again; everything else is
// back.
//
// One backup is one folder:
//
//	manifest.json     what is in it, and where it came from
//	slackoff.db       a consistent copy of the database, without secrets
//	files/            the rest of the data folder: knowledge, attachments, …
//	repos/N.bundle    the branches of repository N that are on no remote
//	repos/N.patch     what is changed but not committed in repository N
//	tasks/KEY.patch   the same for the folder of task KEY
package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/repo"
	"github.com/vossforge/slackoff/internal/store"
)

const (
	// Keep is how many backups are kept; an older one is removed when a new
	// one is complete.
	Keep = 7
	// prefix starts the name of every backup folder; the rest is its time.
	prefix = "slackoff-"
	// partial marks a backup that is still being written, or that broke off.
	partial   = ".partial-"
	stampForm = "20060102-150405"
	manifest  = "manifest.json"
	dbName    = "slackoff.db"
	version   = 1

	metaLast = "backup_last"
	metaOff  = "backup_off"
)

// secretMeta are the small values in the database that are secrets: the
// place of the key (package vault) and the passphrase hash (package auth).
// The test of this package proves that none is left in a backup.
var secretMeta = []string{"key_place", "login"}

// skip are the names at the top of the data folder that are not copied as
// files: the database is copied on its own, the key never, the task folders
// as patches, and the speech models can be downloaded again.
var skip = map[string]bool{
	dbName: true, dbName + "-wal": true, dbName + "-shm": true, dbName + "-journal": true,
	"master.key": true, "tasks": true, "models": true, "backups": true,
}

// Store is the part of the database a backup needs.
type Store interface {
	CopyWithoutSecrets(path string, scrub store.Scrub) error
	Meta(key string) (string, bool, error)
	SetMeta(key, value string) error
}

// Options say what is backed up and where to.
type Options struct {
	Store    Store
	DataDir  string // the app's data folder
	ReposDir string // the owner's repositories; may be empty
	TasksDir string // the task folders
	Dir      string // where backups are kept
	Now      func() time.Time
}

// Backups takes backups and remembers how the last one went.
type Backups struct {
	o       Options
	mu      sync.Mutex
	running bool
}

// New prepares the backups of one data folder.
func New(o Options) *Backups {
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Backups{o: o}
}

// Manifest says what a backup holds.
type Manifest struct {
	Version int        `json:"version"`
	Time    time.Time  `json:"time"`
	Repos   []RepoPart `json:"repos"`
	Tasks   []TaskPart `json:"tasks"`
}

// RepoPart is one repository in a backup.
type RepoPart struct {
	Path     string   `json:"path"` // inside the repositories folder; "." when it is the folder itself
	Branches []string `json:"branches,omitempty"`
	Bundle   string   `json:"bundle,omitempty"`
	Patch    string   `json:"patch,omitempty"`
}

// TaskPart is one task folder in a backup.
type TaskPart struct {
	Key    string `json:"key"`
	Repo   string `json:"repo"` // the RepoPart path it belongs to; empty when unknown
	Branch string `json:"branch"`
	Patch  string `json:"patch,omitempty"`
}

// Off says whether the owner switched the nightly backup off.
func (b *Backups) Off() bool {
	v, _, _ := b.o.Store.Meta(metaOff)
	return v == "yes"
}

// SetOff switches the nightly backup off or on again.
func (b *Backups) SetOff(off bool) error {
	v := "no"
	if off {
		v = "yes"
	}
	return b.o.Store.SetMeta(metaOff, v)
}

// Status is what the System page shows.
func (b *Backups) Status() model.Backup {
	b.mu.Lock()
	running := b.running
	b.mu.Unlock()
	st := model.Backup{Folder: b.o.Dir, Running: running}
	if text, ok, _ := b.o.Store.Meta(metaLast); ok {
		var last model.BackupRun
		if json.Unmarshal([]byte(text), &last) == nil {
			st.Last = &last
		}
	}
	return st
}

// ErrBusy means a backup is already being taken.
var ErrBusy = errors.New("a backup is being taken already")

// Run takes one backup now, keeps the last ones and remembers the outcome.
// It returns the folder of the new backup.
func (b *Backups) Run() (string, error) {
	b.mu.Lock()
	if b.running {
		b.mu.Unlock()
		return "", ErrBusy
	}
	b.running = true
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.running = false
		b.mu.Unlock()
	}()

	start := b.o.Now()
	dir, m, size, err := b.take(start)
	run := model.BackupRun{Time: start.UTC(), Ok: err == nil, Bytes: size}
	if err != nil {
		run.Text = err.Error()
	} else {
		run.Text = fmt.Sprintf("%d repositories, %d task folders", len(m.Repos), len(m.Tasks))
		b.prune()
	}
	if text, jerr := json.Marshal(run); jerr == nil {
		_ = b.o.Store.SetMeta(metaLast, string(text))
	}
	return dir, err
}

func (b *Backups) take(now time.Time) (string, Manifest, int64, error) {
	m := Manifest{Version: version, Time: now.UTC()}
	if err := os.MkdirAll(b.o.Dir, 0o700); err != nil {
		return "", m, 0, errors.New("the backup folder could not be created")
	}
	// A folder mounted from the host may refuse a change of its mode; every
	// backup inside it is private all the same.
	_ = os.Chmod(b.o.Dir, 0o700)
	name := prefix + now.UTC().Format(stampForm)
	final := filepath.Join(b.o.Dir, name)
	if _, err := os.Lstat(final); err == nil {
		return "", m, 0, errors.New("a backup of this second exists already")
	}
	work := filepath.Join(b.o.Dir, partial+name)
	os.RemoveAll(work)
	if err := os.Mkdir(work, 0o700); err != nil {
		return "", m, 0, errors.New("the backup folder could not be written")
	}
	fail := func(err error) (string, Manifest, int64, error) {
		os.RemoveAll(work)
		return "", m, 0, err
	}

	if err := b.o.Store.CopyWithoutSecrets(filepath.Join(work, dbName), store.Scrub{Meta: secretMeta, Status: model.AccessExpired}); err != nil {
		return fail(err)
	}
	if err := b.copyFiles(filepath.Join(work, "files")); err != nil {
		return fail(err)
	}
	var err error
	if m.Repos, err = b.repos(work); err != nil {
		return fail(err)
	}
	if m.Tasks, err = b.tasks(work, m.Repos); err != nil {
		return fail(err)
	}
	text, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(work, manifest), text, 0o600); err != nil {
		return fail(errors.New("the backup could not be written"))
	}
	size := sizeOf(work)
	if err := os.Rename(work, final); err != nil {
		return fail(errors.New("the backup could not be completed"))
	}
	return final, m, size, nil
}

// copyFiles copies the data folder's own files, except what skip names and
// the backup folder itself when it lies inside.
func (b *Backups) copyFiles(to string) error {
	data, _ := filepath.Abs(b.o.DataDir)
	own, _ := filepath.Abs(b.o.Dir)
	return filepath.WalkDir(data, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == data {
				return errors.New("the data folder could not be read")
			}
			return nil // a file that went away meanwhile
		}
		rel, _ := filepath.Rel(data, path)
		if rel == "." {
			return nil
		}
		top := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
		if skip[top] || path == own || strings.HasPrefix(path, own+string(filepath.Separator)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(to, rel)
		switch {
		case d.IsDir():
			return mkdir(target)
		case d.Type().IsRegular():
			return copyFile(path, target)
		}
		return nil // links and the like are not the app's own files
	})
}

// repos writes a bundle of the branches no remote has, and a patch of what
// is not committed, for every repository in the repositories folder.
func (b *Backups) repos(work string) ([]RepoPart, error) {
	var out []RepoPart
	for i, r := range repo.Find(b.o.ReposDir) {
		rel, err := filepath.Rel(b.o.ReposDir, r.Dir)
		if err != nil {
			continue
		}
		part := RepoPart{Path: filepath.ToSlash(rel)}
		base := filepath.Join("repos", fmt.Sprint(i+1))
		if err := mkdir(filepath.Join(work, "repos")); err != nil {
			return nil, err
		}
		part.Branches, err = unpublished(r.Dir)
		if err != nil {
			return nil, fmt.Errorf("the branches of %s could not be read: %w", r.Name, err)
		}
		if len(part.Branches) > 0 {
			part.Bundle = base + ".bundle"
			if err := bundle(r.Dir, filepath.Join(work, part.Bundle), part.Branches); err != nil {
				return nil, fmt.Errorf("the branches of %s could not be saved: %w", r.Name, err)
			}
		}
		if ok, err := patch(r.Dir, filepath.Join(work, base+".patch")); err != nil {
			return nil, fmt.Errorf("the changes in %s could not be saved: %w", r.Name, err)
		} else if ok {
			part.Patch = base + ".patch"
		}
		out = append(out, part)
	}
	return out, nil
}

// tasks writes a patch of what is not committed in every task folder.
func (b *Backups) tasks(work string, repos []RepoPart) ([]TaskPart, error) {
	entries, err := os.ReadDir(b.o.TasksDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("the task folders could not be read")
	}
	var out []TaskPart
	for _, e := range entries {
		dir := filepath.Join(b.o.TasksDir, e.Name())
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			continue
		}
		branch, err := git(dir, nil, "branch", "--show-current")
		if err != nil {
			return nil, fmt.Errorf("the task folder %s could not be read: %w", e.Name(), err)
		}
		part := TaskPart{Key: e.Name(), Branch: strings.TrimSpace(branch), Repo: b.repoOf(dir, repos)}
		if err := mkdir(filepath.Join(work, "tasks")); err != nil {
			return nil, err
		}
		file := filepath.Join("tasks", e.Name()+".patch")
		if ok, err := patch(dir, filepath.Join(work, file)); err != nil {
			return nil, fmt.Errorf("the changes in task %s could not be saved: %w", e.Name(), err)
		} else if ok {
			part.Patch = file
		}
		out = append(out, part)
	}
	return out, nil
}

// repoOf names the repository a task folder belongs to, as the manifest
// names it.
func (b *Backups) repoOf(dir string, repos []RepoPart) string {
	common, err := git(dir, nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || b.o.ReposDir == "" {
		return ""
	}
	root := filepath.Dir(strings.TrimSpace(common))
	for _, r := range repos {
		if same(filepath.Join(b.o.ReposDir, filepath.FromSlash(r.Path)), root) {
			return r.Path
		}
	}
	return ""
}

// prune removes the oldest backups beyond Keep, and backups that broke off.
func (b *Backups) prune() {
	entries, err := os.ReadDir(b.o.Dir)
	if err != nil {
		return
	}
	var done []string
	for _, e := range entries {
		switch {
		case !e.IsDir():
		case strings.HasPrefix(e.Name(), partial):
			os.RemoveAll(filepath.Join(b.o.Dir, e.Name()))
		case strings.HasPrefix(e.Name(), prefix):
			done = append(done, e.Name())
		}
	}
	sort.Strings(done) // the names are times: oldest first
	for len(done) > Keep {
		os.RemoveAll(filepath.Join(b.o.Dir, done[0]))
		done = done[1:]
	}
}

// List returns the complete backups in a folder, newest first.
func List(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			out = append(out, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

// retryAfter is how long a failed backup waits before it is tried again.
const retryAfter = time.Hour

// Due says whether the nightly backup should run now: none has been tried
// since the last 3 o'clock in the morning, local time, or the last one
// failed an hour ago or longer.
func Due(last *model.BackupRun, now time.Time) bool {
	night := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, now.Location())
	if now.Before(night) {
		night = night.AddDate(0, 0, -1)
	}
	return last == nil || last.Time.Before(night) || !last.Ok && now.Sub(last.Time) >= retryAfter
}

func mkdir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("a folder of the backup could not be created")
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return nil // a file that went away meanwhile
	}
	defer in.Close()
	if err := mkdir(filepath.Dir(to)); err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("the file %s could not be written", filepath.Base(to))
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("the file %s could not be copied", filepath.Base(to))
	}
	return nil
}

func sizeOf(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func same(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}
