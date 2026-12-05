// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package backup

import (
	"bytes"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/auth"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/source"
	"github.com/vossforge/slackoff/internal/store"
	"github.com/vossforge/slackoff/internal/vault"
)

const token = "ghp_madeUpTokenForTheBackupTest0123456789"

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Adrian Voss", "GIT_AUTHOR_EMAIL=agent@slackoff.invalid",
		"GIT_COMMITTER_NAME=Adrian Voss", "GIT_COMMITTER_EMAIL=agent@slackoff.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// world is a data folder in use: a database with a connection, a
// passphrase and a session, a key, a knowledge file, a repository with a
// branch no remote has and uncommitted changes, and a task folder.
type world struct {
	data, repos, tasks, dir string
	key                     []byte
	sealed                  []byte
	loginHash               string
	shop                    string
	branchTip, taskTip      string
}

func makeWorld(t *testing.T) world {
	t.Helper()
	root := t.TempDir()
	w := world{
		data:  filepath.Join(root, "data"),
		repos: filepath.Join(root, "repos"),
		dir:   filepath.Join(root, "backups"),
	}
	w.tasks = filepath.Join(w.data, "tasks")
	os.MkdirAll(w.data, 0o700)

	// The repository: main is on its remote, agent/tax is not.
	remote := filepath.Join(root, "remote.git")
	run(t, root, "init", "-q", "--bare", "-b", "main", remote)
	w.shop = filepath.Join(w.repos, "shop")
	os.MkdirAll(w.shop, 0o755)
	run(t, w.shop, "init", "-q", "-b", "main")
	write(t, filepath.Join(w.shop, "tax.txt"), "rate 20\n")
	run(t, w.shop, "add", "tax.txt")
	run(t, w.shop, "commit", "-q", "-m", "start")
	run(t, w.shop, "remote", "add", "origin", remote)
	run(t, w.shop, "push", "-q", "origin", "main")
	run(t, w.shop, "switch", "-q", "-c", "agent/tax")
	write(t, filepath.Join(w.shop, "tax.txt"), "rate 21\n")
	run(t, w.shop, "commit", "-q", "-am", "new rate")
	w.branchTip = run(t, w.shop, "rev-parse", "HEAD")
	run(t, w.shop, "switch", "-q", "main")
	write(t, filepath.Join(w.shop, "notes.txt"), "not committed in the checkout\n")

	// A task folder on a branch of its own, with changes not committed.
	run(t, w.shop, "worktree", "add", "-q", "-b", "agent/t-1", filepath.Join(w.tasks, "T-1"))
	task := filepath.Join(w.tasks, "T-1")
	write(t, filepath.Join(task, "shipping.txt"), "free over 50\n")
	run(t, task, "add", "shipping.txt")
	run(t, task, "commit", "-q", "-m", "shipping")
	w.taskTip = run(t, task, "rev-parse", "HEAD")
	write(t, filepath.Join(task, "tax.txt"), "rate 19\n")
	write(t, filepath.Join(task, "new.txt"), "a new file\n")

	// The key and what it seals.
	var err error
	w.key, err = vault.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(w.data, "master.key"), hex.EncodeToString(w.key))
	v, err := vault.New(w.key)
	if err != nil {
		t.Fatal(err)
	}
	w.sealed, err = v.Seal("github", []byte(token))
	if err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(filepath.Join(w.data, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.SetSecret("github", w.sealed, now))
	must(st.SaveIntegration(store.Integration{ID: "github", Account: "octo-test", Status: model.AccessOk, Note: "fine", Connected: &now}))
	must(st.SetMeta("key_place", "file"))
	a := auth.New(st)
	a.Work = 1000
	must(a.SetPassphrase("correct horse battery"))
	if _, _, err := a.Login("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	w.loginHash, _, _ = st.Meta("login")
	_, err = st.AddTask(store.Task{Key: "T-1", Repo: "shop", Title: "Lower the tax"})
	must(err)
	must(st.SaveConversation(store.Conversation{Name: "main", State: "idle", Handover: "we spoke about taxes", Updated: now}))
	write(t, filepath.Join(w.data, "knowledge", "shop.md"), "The shop sells tea.\n")
	return w
}

func (w world) backups(st Store) *Backups {
	return New(Options{Store: st, DataDir: w.data, ReposDir: w.repos, TasksDir: w.tasks, Dir: w.dir})
}

func TestABackupIsPutBackWithoutAnySecret(t *testing.T) {
	w := makeWorld(t)
	st, err := store.Open(filepath.Join(w.data, dbName))
	if err != nil {
		t.Fatal(err)
	}
	b := w.backups(st)
	folder, err := b.Run()
	if err != nil {
		t.Fatal(err)
	}
	if last := b.Status().Last; last == nil || !last.Ok || last.Bytes == 0 {
		t.Fatalf("the last backup is shown as %+v", last)
	}
	st.Close()

	// The backup and its folder are private.
	for _, p := range []string{w.dir, folder} {
		if info, _ := os.Stat(p); info == nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("%s is not private: %v", p, info)
		}
	}

	// No key, no sealed token, no token, no passphrase hash, in any file.
	needles := map[string][]byte{
		"the key":             w.key,
		"the key as text":     []byte(hex.EncodeToString(w.key)),
		"the sealed token":    w.sealed,
		"the token":           []byte(token),
		"the passphrase hash": []byte(w.loginHash),
	}
	filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if d.Name() == "master.key" {
			t.Errorf("the key is in the backup: %s", path)
		}
		body, _ := os.ReadFile(path)
		for what, needle := range needles {
			if len(needle) > 0 && bytes.Contains(body, needle) {
				t.Errorf("%s is in %s", what, path)
			}
		}
		return nil
	})

	// Wipe: the data folder goes, and so do the branches no remote had.
	os.RemoveAll(w.data)
	run(t, w.shop, "worktree", "prune")
	run(t, w.shop, "branch", "-q", "-D", "agent/tax", "agent/t-1")

	notes, err := Restore(folder, Place{DataDir: w.data, ReposDir: w.repos, TasksDir: w.tasks})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("notes: %q", notes)
	if len(notes) != 1 || !strings.Contains(notes[0], "notes.txt") && !strings.Contains(notes[0], "not committed in shop") {
		t.Errorf("notes: %q", notes)
	}

	// The data is there.
	if got := read(t, filepath.Join(w.data, "knowledge", "shop.md")); got != "The shop sells tea.\n" {
		t.Errorf("knowledge: %q", got)
	}
	if _, err := os.Stat(filepath.Join(w.data, "master.key")); err == nil {
		t.Error("a key was put back")
	}
	st, err = store.Open(filepath.Join(w.data, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if task, ok, _ := st.Task("T-1"); !ok || task.Title != "Lower the tax" {
		t.Errorf("task: %+v %v", task, ok)
	}
	if c, ok, _ := st.Conversation("main"); !ok || c.Handover != "we spoke about taxes" {
		t.Errorf("conversation: %+v %v", c, ok)
	}

	// The connection asks to be made again; nothing secret came back.
	list, _ := st.Integrations()
	if len(list) != 1 || list[0].ID != "github" || list[0].Status != model.AccessExpired || list[0].Account != "octo-test" {
		t.Errorf("connections: %+v", list)
	}
	if _, ok, _ := st.Secret("github"); ok {
		t.Error("the sealed token came back")
	}
	for _, key := range []string{"key_place", "login"} {
		if _, ok, _ := st.Meta(key); ok {
			t.Errorf("%s came back", key)
		}
	}
	if auth.New(st).HasPassphrase() {
		t.Error("the passphrase came back")
	}

	// The branches and the task folder are back, with its changes.
	if got := run(t, w.shop, "rev-parse", "agent/tax"); got != w.branchTip {
		t.Errorf("agent/tax is %s, want %s", got, w.branchTip)
	}
	task := filepath.Join(w.tasks, "T-1")
	if got := run(t, task, "rev-parse", "HEAD"); got != w.taskTip {
		t.Errorf("the task folder is at %s, want %s", got, w.taskTip)
	}
	if got := read(t, filepath.Join(task, "tax.txt")); got != "rate 19\n" {
		t.Errorf("tax.txt: %q", got)
	}
	if got := read(t, filepath.Join(task, "new.txt")); got != "a new file\n" {
		t.Errorf("new.txt: %q", got)
	}
	// The checkout itself is not changed: its patch is only named.
	if got := read(t, filepath.Join(w.shop, "notes.txt")); got != "not committed in the checkout\n" {
		t.Errorf("notes.txt: %q", got)
	}
}

func TestARestoreNeverReplacesData(t *testing.T) {
	w := makeWorld(t)
	st, _ := store.Open(filepath.Join(w.data, dbName))
	folder, err := w.backups(st).Run()
	st.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(folder, Place{DataDir: w.data}); err == nil {
		t.Fatal("a restore replaced a data folder in use")
	}
	if _, err := Restore(t.TempDir(), Place{DataDir: t.TempDir()}); err == nil {
		t.Fatal("a folder that is no backup was restored")
	}
}

func TestOnlyTheLastBackupsAreKept(t *testing.T) {
	w := makeWorld(t)
	st, _ := store.Open(filepath.Join(w.data, dbName))
	defer st.Close()
	clock := time.Date(2026, 3, 1, 4, 0, 0, 0, time.UTC)
	b := New(Options{Store: st, DataDir: w.data, Dir: w.dir, Now: func() time.Time { return clock }})
	os.MkdirAll(filepath.Join(w.dir, partial+"left-over"), 0o700)
	for i := 0; i < Keep+2; i++ {
		if _, err := b.Run(); err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(24 * time.Hour)
	}
	list := List(w.dir)
	if len(list) != Keep {
		t.Fatalf("kept %d: %v", len(list), list)
	}
	if !strings.HasSuffix(list[0], "20260309-040000") {
		t.Errorf("newest first: %v", list)
	}
	if _, err := os.Stat(filepath.Join(w.dir, partial+"left-over")); err == nil {
		t.Error("a half backup was left")
	}
}

func TestABackupIsDueOnceANight(t *testing.T) {
	at := func(day, hour int) time.Time { return time.Date(2026, 3, day, hour, 0, 0, 0, time.Local) }
	cases := []struct {
		last *model.BackupRun
		now  time.Time
		due  bool
	}{
		{nil, at(2, 12), true},
		{&model.BackupRun{Time: at(2, 3), Ok: true}, at(2, 12), false},
		{&model.BackupRun{Time: at(1, 23), Ok: true}, at(2, 2), false},
		{&model.BackupRun{Time: at(1, 23), Ok: true}, at(2, 4), true},
		{&model.BackupRun{Time: at(1, 4), Ok: false}, at(2, 4), true},
		{&model.BackupRun{Time: at(2, 4), Ok: false}, at(2, 4).Add(30 * time.Minute), false},
		{&model.BackupRun{Time: at(2, 4), Ok: false}, at(2, 5), true},
	}
	for i, c := range cases {
		if got := Due(c.last, c.now); got != c.due {
			t.Errorf("%d: due %v, want %v", i, got, c.due)
		}
	}
}

func TestTheSwitchTurnsTheBackupOff(t *testing.T) {
	w := makeWorld(t)
	st, _ := store.Open(filepath.Join(w.data, dbName))
	defer st.Close()
	b := w.backups(st)
	if b.Off() {
		t.Fatal("the backup is off from the start")
	}
	s := Wrap(quiet{}, b)
	no := false
	if _, err := s.Do(action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Backup: &no}}); err != nil {
		t.Fatal(err)
	}
	if f := s.Facts(); !f.Settings.Schedule.NoBackup || f.Backup == nil {
		t.Fatalf("facts after switching off: %+v %+v", f.Settings.Schedule, f.Backup)
	}
	yes := true
	s.Do(action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Backup: &yes}})
	if s.Facts().Settings.Schedule.NoBackup {
		t.Fatal("the backup stays off")
	}
}

// quiet is a data source that does nothing.
type quiet struct{ source.Source }

func (quiet) Facts() model.Facts                      { return model.Facts{} }
func (quiet) Subscribe(func())                        {}
func (quiet) Do(action.Action) (source.Result, error) { return source.Result{}, nil }
