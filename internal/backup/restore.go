// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Place says where a backup is put back.
type Place struct {
	DataDir  string
	ReposDir string // may be empty: then branches and task folders are not put back
	TasksDir string
}

// Restore puts a backup back into a data folder that has no database and
// no key yet: a new one, or one that was emptied. It never replaces what
// is there. Branches go back into the repositories they came from when
// those are there and lack them; task folders are made again with their
// uncommitted changes. It returns one line for every part that needs the
// owner's attention. The connections come back without their sign-ins.
func Restore(from string, to Place) ([]string, error) {
	if abs, err := filepath.Abs(from); err == nil {
		from = abs // git is started in other folders
	}
	text, err := os.ReadFile(filepath.Join(from, manifest))
	if err != nil {
		return nil, errors.New("this is not a backup of the app: " + manifest + " is missing")
	}
	var m Manifest
	if err := json.Unmarshal(text, &m); err != nil || m.Version < 1 {
		return nil, errors.New("the backup's " + manifest + " is damaged")
	}
	if m.Version > version {
		return nil, errors.New("the backup was made by a newer version of the app")
	}
	for _, name := range []string{dbName, "master.key"} {
		if _, err := os.Lstat(filepath.Join(to.DataDir, name)); err == nil {
			return nil, fmt.Errorf("the data folder holds a %s already; restore into a new or emptied data folder, so nothing is replaced", name)
		}
	}
	if err := mkdir(to.DataDir); err != nil {
		return nil, err
	}

	files := filepath.Join(from, "files")
	err = filepath.WalkDir(files, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && path == files {
				return nil
			}
			return errors.New("the files of the backup could not be read")
		}
		rel, _ := filepath.Rel(files, path)
		target := filepath.Join(to.DataDir, rel)
		switch {
		case d.IsDir():
			return mkdir(target)
		case d.Type().IsRegular():
			if _, err := os.Lstat(target); err == nil {
				return fmt.Errorf("the data folder holds %s already; restore into a new or emptied data folder", filepath.ToSlash(rel))
			}
			return copyFile(path, target)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// The database last: without it the app does not start with half a restore.
	if err := copyFile(filepath.Join(from, dbName), filepath.Join(to.DataDir, dbName)); err != nil {
		return nil, errors.New("the database of the backup could not be put back")
	}

	var notes []string
	note := func(format string, args ...any) { notes = append(notes, fmt.Sprintf(format, args...)) }
	repoDir := func(path string) string {
		if to.ReposDir == "" || path == "" {
			return ""
		}
		dir := filepath.Join(to.ReposDir, filepath.FromSlash(path))
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			return ""
		}
		return dir
	}
	for _, r := range m.Repos {
		dir := repoDir(r.Path)
		if r.Bundle != "" {
			if dir == "" {
				note("The repository %s was not found; its branches %s are in %s.", r.Path, strings.Join(r.Branches, ", "), filepath.Join(from, r.Bundle))
			} else {
				for _, line := range fetchMissing(dir, filepath.Join(from, r.Bundle), r) {
					note("%s", line)
				}
			}
		}
		if r.Patch != "" {
			note("What was not committed in %s is in %s; your own checkout is not changed (git apply puts it back).", r.Path, filepath.Join(from, r.Patch))
		}
	}
	for _, t := range m.Tasks {
		if line := remakeTask(from, to, repoDir(t.Repo), t); line != "" {
			note("%s", line)
		}
	}
	return notes, nil
}

// fetchMissing takes the branches of a bundle that the repository lacks.
// A branch it has already is left as it is.
func fetchMissing(dir, file string, r RepoPart) []string {
	var notes []string
	heads, err := git(dir, nil, "bundle", "list-heads", file)
	if err != nil {
		return []string{fmt.Sprintf("The branches of %s could not be read from %s: %v", r.Path, file, err)}
	}
	for _, line := range strings.Split(strings.TrimSpace(heads), "\n") {
		tip, ref, ok := strings.Cut(line, " ")
		if !ok || !strings.HasPrefix(ref, "refs/heads/") {
			continue
		}
		branch := strings.TrimPrefix(ref, "refs/heads/")
		if have, err := git(dir, nil, "rev-parse", "--verify", "--quiet", ref); err == nil {
			if strings.TrimSpace(have) != tip {
				notes = append(notes, fmt.Sprintf("The branch %s of %s is not the one in the backup and is kept as it is; the backup's is in %s.", branch, r.Path, file))
			}
			continue
		}
		if _, err := git(dir, nil, "fetch", "--quiet", "--no-tags", file, ref+":"+ref); err != nil {
			notes = append(notes, fmt.Sprintf("The branch %s of %s could not be put back: %v", branch, r.Path, err))
		}
	}
	return notes
}

// remakeTask makes a task's folder again on its branch and puts its
// uncommitted changes back. It returns a line when that was not possible.
func remakeTask(from string, to Place, repoDir string, t TaskPart) string {
	folder := filepath.Join(to.TasksDir, t.Key)
	if _, err := os.Lstat(folder); err == nil {
		return "" // there already: left as it is
	}
	lost := ""
	if t.Patch != "" {
		lost = "; its uncommitted changes are in " + filepath.Join(from, t.Patch)
	}
	if repoDir == "" {
		return fmt.Sprintf("The folder of task %s was not made again: its repository was not found%s.", t.Key, lost)
	}
	if t.Branch == "" {
		return fmt.Sprintf("The folder of task %s was not made again: it was on no branch%s.", t.Key, lost)
	}
	if _, err := git(repoDir, nil, "rev-parse", "--verify", "--quiet", "refs/heads/"+t.Branch); err != nil {
		return fmt.Sprintf("The folder of task %s was not made again: the branch %s is missing%s.", t.Key, t.Branch, lost)
	}
	if err := mkdir(to.TasksDir); err != nil {
		return err.Error()
	}
	git(repoDir, nil, "worktree", "prune") // the folder it had is gone with the old data folder
	if _, err := git(repoDir, nil, "worktree", "add", "--quiet", folder, t.Branch); err != nil {
		return fmt.Sprintf("The folder of task %s was not made again: %v%s.", t.Key, err, lost)
	}
	if t.Patch != "" {
		if _, err := git(folder, nil, "apply", "--binary", "--whitespace=nowarn", filepath.Join(from, t.Patch)); err != nil {
			return fmt.Sprintf("The folder of task %s is back, but its uncommitted changes could not be applied: %v%s.", t.Key, err, lost)
		}
	}
	return ""
}
