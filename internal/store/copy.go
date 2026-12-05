// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Scrub says what a copy of the database leaves out.
type Scrub struct {
	// Meta names the small values that are secrets of their own, such as
	// the place of the key or the hash of the passphrase.
	Meta []string
	// Status is what every connection says in the copy: its sealed sign-in
	// is not there, so it has to be made again.
	Status string
}

// CopyWithoutSecrets writes a consistent copy of the database to path while
// the app keeps running, then takes every sealed sign-in, every login
// session and the named values out of the copy and rebuilds the file, so
// nothing of them is left in its free space either. path must not exist.
func (s *Store) CopyWithoutSecrets(path string, scrub Scrub) error {
	if _, err := os.Lstat(path); err == nil {
		return errors.New("the copy of the database would replace a file")
	}
	// VACUUM INTO reads one consistent state of the database, as a reader
	// does, and writes it to a new file.
	if _, err := s.db.Exec(`VACUUM INTO ?`, path); err != nil {
		os.Remove(path)
		return errors.New("the database could not be copied")
	}
	if err := scrubCopy(path, scrub); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

func scrubCopy(path string, scrub Scrub) error {
	if err := os.Chmod(path, 0o600); err != nil {
		return errors.New("the copy of the database could not be made private")
	}
	q := url.Values{}
	q.Add("_pragma", "secure_delete(1)")
	q.Add("_pragma", "journal_mode(DELETE)") // one file, no side files that held the secrets
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?"+q.Encode())
	if err != nil {
		return errors.New("the copy of the database could not be opened")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	tx, err := db.Begin()
	if err != nil {
		return errors.New("the copy of the database could not be changed")
	}
	steps := []struct {
		query string
		args  []any
	}{
		{`DELETE FROM secrets`, nil},
		{`DELETE FROM sessions`, nil},
		{`UPDATE integrations SET status = ?, note = ''`, []any{scrub.Status}},
	}
	if len(scrub.Meta) > 0 {
		marks := strings.TrimSuffix(strings.Repeat("?,", len(scrub.Meta)), ",")
		args := make([]any, len(scrub.Meta))
		for i, k := range scrub.Meta {
			args[i] = k
		}
		steps = append(steps, struct {
			query string
			args  []any
		}{`DELETE FROM meta WHERE key IN (` + marks + `)`, args})
	}
	for _, st := range steps {
		if _, err := tx.Exec(st.query, st.args...); err != nil {
			tx.Rollback()
			return errors.New("the secrets could not be taken out of the copy of the database")
		}
	}
	if err := tx.Commit(); err != nil {
		return errors.New("the secrets could not be taken out of the copy of the database")
	}
	if _, err := db.Exec(`VACUUM`); err != nil {
		return errors.New("the copy of the database could not be rebuilt")
	}
	return nil
}
