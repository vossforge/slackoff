// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package knowledge

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A folder of notes on this machine, such as the owner's notes app keeps,
// can be the knowledge instead of an upload. It is only ever read: its text
// files are copied onto the shelf, with the limits of an upload, and the
// copy is made again when the folder is read again. Nothing is written,
// moved or removed in the folder itself, and links in it are not followed.

const replacing = ".old-"

// Link makes the folder at path the shelf's folder source and reads it. A
// folder linked before is let go first: its copy is removed, the folder
// itself is left alone.
func (s *Shelf) Link(path string, now time.Time) (Archive, error) {
	dir, err := s.checkFolder(path)
	if err != nil {
		return Archive{}, err
	}
	s.mu.Lock()
	list := s.list()
	var keep []Archive
	for _, a := range list {
		if a.Folder != "" {
			os.RemoveAll(filepath.Join(s.dir, a.ID))
			continue
		}
		keep = append(keep, a)
	}
	a := Archive{ID: free(slug(filepath.Base(dir)), keep), Name: filepath.Base(dir), Folder: dir, Added: now.UTC()}
	if err := os.MkdirAll(filepath.Join(s.dir, a.ID), 0o700); err != nil {
		s.mu.Unlock()
		return Archive{}, errors.New("the copy of the folder could not be made on this machine")
	}
	err = s.save(append(keep, a))
	s.mu.Unlock()
	if err != nil {
		return Archive{}, err
	}
	a, _, err = s.Sync(now)
	return a, err
}

// Linked returns the folder source, when there is one.
func (s *Shelf) Linked() (Archive, bool) {
	for _, a := range s.List() {
		if a.Folder != "" {
			return a, true
		}
	}
	return Archive{}, false
}

// checkFolder says whether path can be a folder source: a folder that is
// there, given in full, and not the shelf or inside it.
func (s *Shelf) checkFolder(path string) (string, error) {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("give the folder's full path, starting with /")
	}
	dir, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", errors.New("there is no such folder on this machine")
	}
	info, err := os.Stat(dir)
	switch {
	case err != nil:
		return "", errors.New("there is no such folder on this machine")
	case !info.IsDir():
		return "", errors.New("this is a file, not a folder")
	}
	shelf, _ := filepath.EvalSymlinks(s.dir)
	if inside(dir, shelf) || inside(shelf, dir) {
		return "", errors.New("this folder holds the app's own copy; choose the folder with your notes")
	}
	if f, err := os.Open(dir); err != nil {
		return "", errors.New("this folder cannot be read")
	} else {
		f.Close()
	}
	return dir, nil
}

// inside says whether path is dir or lies in it.
func inside(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Sync reads the folder source again. The copy is replaced only when what
// the folder holds changed; changed says so.
func (s *Shelf) Sync(now time.Time) (Archive, bool, error) {
	a, ok := s.Linked()
	if !ok {
		return Archive{}, false, errors.New("no folder is connected")
	}
	if _, err := s.checkFolder(a.Folder); err != nil {
		return a, false, errors.New("the folder " + a.Folder + " could not be read: " + err.Error())
	}
	work, err := os.MkdirTemp(s.dir, unpacking)
	if err != nil {
		return a, false, errors.New("the copy of the folder could not be made on this machine")
	}
	defer os.RemoveAll(work)
	fresh := Archive{ID: a.ID, Name: a.Name, Folder: a.Folder, Added: a.Added, Read: now.UTC()}
	sum := s.copyFolder(a.Folder, work, &fresh)

	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.list()
	at := -1
	for i, b := range list {
		if b.ID == a.ID && b.Folder == a.Folder {
			at = i
		}
	}
	if at < 0 { // let go of while it was read
		return a, false, errors.New("no folder is connected")
	}
	changed := sum != list[at].Sum
	fresh.Sum = sum
	if changed {
		place := filepath.Join(s.dir, a.ID)
		old := filepath.Join(s.dir, replacing+a.ID)
		os.RemoveAll(old)
		if err := os.Rename(place, old); err != nil && !os.IsNotExist(err) {
			return a, false, errors.New("the copy of the folder could not be put in place")
		}
		if err := os.Rename(work, place); err != nil {
			os.Rename(old, place)
			return a, false, errors.New("the copy of the folder could not be put in place")
		}
		os.RemoveAll(old)
	}
	list[at] = fresh
	return fresh, changed, s.save(list)
}

// copyFolder copies the text files of the folder at from into dir, with
// the limits of an upload, and returns what they hold, in short.
func (s *Shelf) copyFolder(from, dir string, a *Archive) string {
	h := sha256.New()
	read := int64(0)
	filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if path == from {
			return nil
		}
		rel, rerr := filepath.Rel(from, path)
		if err != nil || rerr != nil {
			return nil
		}
		name := filepath.ToSlash(rel)
		if d.IsDir() {
			if _, ok := safePart(d.Name()); !ok || strings.Count(name, "/")+1 >= maxDepth {
				return filepath.SkipDir // a hidden folder is the notes app's own settings
			}
			return nil
		}
		safe, ok := safePath(name)
		switch {
		case !ok:
			return nil // hidden files are not counted as left out: they are not notes
		case d.Type()&fs.ModeSymlink != 0:
			a.leave(name, "a link, not a file")
			return nil
		case !d.Type().IsRegular():
			return nil
		case a.Files >= s.lim.Files || a.Bytes >= s.lim.Total || read >= s.lim.Read:
			a.leave(name, "the folder's limit was reached")
			return nil
		}
		info, err := d.Info()
		if err != nil {
			a.leave(name, "could not be read")
			return nil
		}
		if info.Size() > s.lim.File {
			a.leave(name, "larger than "+Size(s.lim.File))
			return nil
		}
		data, err := readOnly(path, s.lim.File)
		read += int64(len(data))
		if err != nil {
			a.leave(name, "could not be read")
			return nil
		}
		switch ext := strings.ToLower(filepath.Ext(safe)); ext {
		case ".xlsx", ".xlsm", ".ods":
			zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				a.leave(name, "not a spreadsheet that can be read")
				return nil
			}
			before := a.Files
			if err := s.keepSheets(zr, dir, safe, a); err != nil {
				a.leave(name, err.Error())
			}
			if a.Files > before {
				io.WriteString(h, name+"\x00")
				h.Write(data)
			}
			return nil
		case ".xls":
			a.leave(name, "an old Excel file; save it as .xlsx or .csv")
			return nil
		}
		if !isText(data) {
			if len(data) > 0 {
				a.leave(name, "not a text file")
			}
			return nil
		}
		out := filepath.Join(dir, safe)
		if os.MkdirAll(filepath.Dir(out), 0o700) != nil {
			a.leave(name, "could not be saved")
			return nil
		}
		f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			a.leave(name, "another file has the same name")
			return nil
		}
		_, werr := f.Write(data)
		if cerr := f.Close(); werr != nil || cerr != nil {
			os.Remove(out)
			a.leave(name, "could not be saved")
			return nil
		}
		a.Files++
		a.Bytes += int64(len(data))
		io.WriteString(h, name+"\x00")
		h.Write(data)
		io.WriteString(h, "\x00")
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

// readOnly reads a file of the owner's folder, opened for reading only.
func readOnly(path string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, errors.New("too large")
	}
	return data, err
}
