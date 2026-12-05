// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package store is the app's own database: one SQLite file that only its
// owner can read. It keeps what must survive a restart and is not somebody
// else's data: sealed sign-ins, the state of each integration, login
// sessions, settings, the conversations with the agents and the tasks they
// work on. Secrets arrive here already sealed (package vault).
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // the database engine, in pure Go
)

// migrations are applied in order, once each. Never edit one that has been
// released: add a new one.
var migrations = []string{
	`CREATE TABLE meta (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	) STRICT;
	CREATE TABLE secrets (
		name    TEXT PRIMARY KEY,
		sealed  BLOB NOT NULL,
		updated INTEGER NOT NULL
	) STRICT;
	CREATE TABLE integrations (
		id        TEXT PRIMARY KEY,
		account   TEXT NOT NULL DEFAULT '',
		status    TEXT NOT NULL,
		note      TEXT NOT NULL DEFAULT '',
		expires   INTEGER,
		checked   INTEGER,
		connected INTEGER
	) STRICT;
	CREATE TABLE sessions (
		hash    BLOB PRIMARY KEY,
		created INTEGER NOT NULL,
		expires INTEGER NOT NULL
	) STRICT;`,
	// Conversations with the agents: what was said, and what is needed to
	// continue each one (file talk.go).
	`CREATE TABLE conversations (
		name     TEXT PRIMARY KEY,
		engine   TEXT NOT NULL DEFAULT '',
		session  TEXT NOT NULL DEFAULT '',
		state    TEXT NOT NULL,
		handover TEXT NOT NULL DEFAULT '',
		answers  INTEGER NOT NULL DEFAULT 0,
		context  INTEGER NOT NULL DEFAULT 0,
		updated  INTEGER NOT NULL
	) STRICT;
	CREATE TABLE turns (
		id           INTEGER PRIMARY KEY,
		conversation TEXT NOT NULL,
		role         TEXT NOT NULL,
		text         TEXT NOT NULL,
		steps        TEXT NOT NULL DEFAULT '[]',
		tokens       INTEGER NOT NULL DEFAULT 0,
		time         INTEGER NOT NULL
	) STRICT;
	CREATE INDEX turns_of_conversation ON turns (conversation, id);
	CREATE TABLE spent (
		day    TEXT NOT NULL,
		engine TEXT NOT NULL,
		tokens INTEGER NOT NULL,
		PRIMARY KEY (day, engine)
	) STRICT;`,
	// Tasks the agents work on, and the dialogues under the lines of their
	// changes (file work.go). What a task has gathered so far (its plan, the
	// second review, the steps) is one JSON text: it is read and written
	// whole, never searched.
	`CREATE TABLE tasks (
		number  INTEGER PRIMARY KEY,
		key     TEXT NOT NULL UNIQUE,
		repo    TEXT NOT NULL,
		title   TEXT NOT NULL,
		text    TEXT NOT NULL DEFAULT '',
		phase   TEXT NOT NULL,
		state   TEXT NOT NULL DEFAULT '{}',
		created INTEGER NOT NULL,
		updated INTEGER NOT NULL
	) STRICT;
	CREATE TABLE notes (
		number   INTEGER PRIMARY KEY,
		task     TEXT NOT NULL,
		file     TEXT NOT NULL,
		line     INTEGER NOT NULL,
		side     TEXT NOT NULL,
		status   TEXT NOT NULL,
		messages TEXT NOT NULL DEFAULT '[]',
		created  INTEGER NOT NULL
	) STRICT;
	CREATE INDEX notes_of_task ON notes (task, number);`,
	// What happened in a conversation since its agent was last asked: the
	// agent is told with the next request (file talk.go).
	`ALTER TABLE conversations ADD COLUMN news TEXT NOT NULL DEFAULT '';`,
	// What the owner attached to a message: a list the app writes and reads
	// as it is (file attached.go of the live package).
	`ALTER TABLE turns ADD COLUMN files TEXT NOT NULL DEFAULT '';`,
	// What each model cost on a day, and how full each agent's plan was
	// when it last said (file talk.go).
	`CREATE TABLE spent_models (
		day    TEXT NOT NULL,
		engine TEXT NOT NULL,
		model  TEXT NOT NULL,
		input  INTEGER NOT NULL,
		output INTEGER NOT NULL,
		cache  INTEGER NOT NULL,
		PRIMARY KEY (day, engine, model)
	) STRICT;
	CREATE TABLE limits (
		engine  TEXT NOT NULL,
		minutes INTEGER NOT NULL,
		scope   TEXT NOT NULL,
		used    REAL NOT NULL,
		resets  INTEGER NOT NULL,
		seen    INTEGER NOT NULL,
		PRIMARY KEY (engine, minutes, scope)
	) STRICT;`,
	// How much a conversation's model can hold, as the agent last said:
	// the conversation is made shorter well before it is full (file talk.go).
	`ALTER TABLE conversations ADD COLUMN window INTEGER NOT NULL DEFAULT 0;`,
}

// Store is an open database.
type Store struct {
	db *sql.DB
}

// Open opens the database file, creating it (and its folder) for the owner
// only, and brings its tables up to date.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, errors.New("the data folder could not be created")
	}
	// Create the file ourselves so it is private from its first byte; the
	// engine gives its side files the same permissions.
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, errors.New("the database file could not be opened")
	}
	file.Close()
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, errors.New("the database file could not be made private")
	}

	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", "foreign_keys(1)")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?"+q.Encode())
	if err != nil {
		return nil, errors.New("the database could not be opened")
	}
	db.SetMaxOpenConns(1) // one person, one writer: no surprises
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the file.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	var have int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&have); err != nil {
		return errors.New("the database could not be read; is it a database of this app?")
	}
	if have > len(migrations) {
		return fmt.Errorf("the database was made by a newer version of the app (step %d, this version knows %d)", have, len(migrations))
	}
	for i := have; i < len(migrations); i++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("the database could not be brought up to date (step %d)", i+1)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// --- meta: small named values ---

// Meta returns a named value and whether it exists.
func (s *Store) Meta(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// SetMeta saves a named value.
func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// DeleteMeta forgets a named value.
func (s *Store) DeleteMeta(key string) error {
	_, err := s.db.Exec(`DELETE FROM meta WHERE key = ?`, key)
	return err
}

// --- secrets: sealed sign-ins ---

// Secret returns a sealed value and whether it exists.
func (s *Store) Secret(name string) ([]byte, bool, error) {
	var sealed []byte
	err := s.db.QueryRow(`SELECT sealed FROM secrets WHERE name = ?`, name).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return sealed, err == nil, err
}

// SetSecret saves a sealed value under a name, replacing an earlier one.
func (s *Store) SetSecret(name string, sealed []byte, now time.Time) error {
	_, err := s.db.Exec(`INSERT INTO secrets (name, sealed, updated) VALUES (?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET sealed = excluded.sealed, updated = excluded.updated`, name, sealed, now.Unix())
	return err
}

// DeleteSecret forgets a sealed value.
func (s *Store) DeleteSecret(name string) error {
	_, err := s.db.Exec(`DELETE FROM secrets WHERE name = ?`, name)
	return err
}

// --- integrations ---

// Integration is what the app remembers about one connection.
type Integration struct {
	ID        string
	Account   string // the login it is connected as, when known
	Status    string
	Note      string
	Expires   *time.Time
	Checked   *time.Time
	Connected *time.Time
}

func unix(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

func fromUnix(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0).UTC()
	return &t
}

// Integrations returns every remembered connection, by id.
func (s *Store) Integrations() ([]Integration, error) {
	rows, err := s.db.Query(`SELECT id, account, status, note, expires, checked, connected FROM integrations ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Integration
	for rows.Next() {
		var i Integration
		var expires, checked, connected sql.NullInt64
		if err := rows.Scan(&i.ID, &i.Account, &i.Status, &i.Note, &expires, &checked, &connected); err != nil {
			return nil, err
		}
		i.Expires, i.Checked, i.Connected = fromUnix(expires), fromUnix(checked), fromUnix(connected)
		out = append(out, i)
	}
	return out, rows.Err()
}

// SaveIntegration saves one connection, replacing an earlier record.
func (s *Store) SaveIntegration(i Integration) error {
	_, err := s.db.Exec(`INSERT INTO integrations (id, account, status, note, expires, checked, connected) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET account = excluded.account, status = excluded.status, note = excluded.note,
		expires = excluded.expires, checked = excluded.checked, connected = excluded.connected`,
		i.ID, i.Account, i.Status, i.Note, unix(i.Expires), unix(i.Checked), unix(i.Connected))
	return err
}

// Disconnect forgets a connection together with its sealed sign-in, in one
// step, so neither can be left behind without the other.
func (s *Store) Disconnect(id, secret string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM integrations WHERE id = ?`, id); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM secrets WHERE name = ?`, secret); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// --- login sessions ---

// AddSession remembers the hash of a session token until it expires.
func (s *Store) AddSession(hash []byte, created, expires time.Time) error {
	_, err := s.db.Exec(`INSERT INTO sessions (hash, created, expires) VALUES (?, ?, ?)`, hash, created.Unix(), expires.Unix())
	return err
}

// SessionValid says whether a session with this hash exists and has not
// expired.
func (s *Store) SessionValid(hash []byte, now time.Time) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE hash = ? AND expires > ?`, hash, now.Unix()).Scan(&n)
	return n > 0, err
}

// DeleteSession ends one session.
func (s *Store) DeleteSession(hash []byte) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE hash = ?`, hash)
	return err
}

// DeleteSessions ends every session.
func (s *Store) DeleteSessions() error {
	_, err := s.db.Exec(`DELETE FROM sessions`)
	return err
}

// PruneSessions removes the sessions that have expired.
func (s *Store) PruneSessions(now time.Time) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE expires <= ?`, now.Unix())
	return err
}
