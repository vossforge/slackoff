// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package auth is the login of the app itself: one passphrase chosen by the
// owner, and sessions that a browser keeps in a cookie.
//
// The passphrase is never kept: only a slow hash of it. A session token is
// never kept either: only its hash, so a copy of the database cannot be
// used to sign in.
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// MinPassphrase and MaxPassphrase bound the passphrase, in characters.
	MinPassphrase = 10
	MaxPassphrase = 200
	// Iterations is the work put into hashing a new passphrase.
	Iterations = 600_000
	// SessionFor is how long a browser stays signed in.
	SessionFor = 30 * 24 * time.Hour
	// After MaxFailures wrong passphrases in a row nothing is checked for
	// LockFor, whatever is typed.
	MaxFailures = 5
	LockFor     = time.Minute

	metaKey  = "login"
	tokenLen = 32
)

var (
	// ErrWrong is a wrong passphrase.
	ErrWrong = errors.New("that is not the passphrase")
	// ErrNoPassphrase means the owner has not chosen one yet.
	ErrNoPassphrase = errors.New("no passphrase has been chosen yet")
	// ErrAlreadySet means a passphrase exists and cannot be chosen again
	// without the old one.
	ErrAlreadySet = errors.New("a passphrase has already been chosen")
)

// LockedError is returned while attempts are not checked.
type LockedError struct{ Wait time.Duration }

func (e LockedError) Error() string {
	return fmt.Sprintf("too many wrong attempts; try again in %d seconds", int(e.Wait.Seconds())+1)
}

// Keeper is the part of the store that auth needs.
type Keeper interface {
	Meta(key string) (string, bool, error)
	SetMeta(key, value string) error
	DeleteMeta(key string) error
	AddSession(hash []byte, created, expires time.Time) error
	SessionValid(hash []byte, now time.Time) (bool, error)
	DeleteSession(hash []byte) error
	DeleteSessions() error
	PruneSessions(now time.Time) error
}

// Auth checks passphrases and sessions.
type Auth struct {
	keep Keeper
	// Now and Work can be replaced in tests: the clock, and the number of
	// hashing rounds for a new passphrase.
	Now  func() time.Time
	Work int

	mu          sync.Mutex
	failures    int
	lockedUntil time.Time
}

// New builds the login over a store.
func New(keep Keeper) *Auth {
	return &Auth{keep: keep, Now: time.Now, Work: Iterations}
}

// record is what is kept about the passphrase.
type record struct {
	Version int    `json:"v"`
	Work    int    `json:"work"`
	Salt    string `json:"salt"`
	Hash    string `json:"hash"`
}

func (a *Auth) load() (*record, error) {
	text, ok, err := a.keep.Meta(metaKey)
	if err != nil {
		return nil, errors.New("the login could not be read")
	}
	if !ok {
		return nil, nil
	}
	var r record
	if json.Unmarshal([]byte(text), &r) != nil || r.Version != 1 || r.Work < 1 {
		return nil, errors.New("the saved login is damaged")
	}
	return &r, nil
}

// HasPassphrase says whether the owner has chosen a passphrase.
func (a *Auth) HasPassphrase() bool {
	r, err := a.load()
	return r != nil || err != nil // a damaged record must not reopen the first-start page
}

func hash(passphrase string, salt []byte, work int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, passphrase, salt, work, sha256.Size)
}

// CheckNew says whether a text can be a passphrase. The error can be shown.
func CheckNew(passphrase string) error {
	n := utf8.RuneCountInString(passphrase)
	switch {
	case strings.TrimSpace(passphrase) == "":
		return errors.New("choose a passphrase")
	case n < MinPassphrase:
		return fmt.Errorf("the passphrase is too short: at least %d characters", MinPassphrase)
	case n > MaxPassphrase:
		return fmt.Errorf("the passphrase is too long: at most %d characters", MaxPassphrase)
	}
	return nil
}

// SetPassphrase saves the first passphrase. It refuses when one exists.
func (a *Auth) SetPassphrase(passphrase string) error {
	if err := CheckNew(passphrase); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.HasPassphrase() {
		return ErrAlreadySet
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	h, err := hash(passphrase, salt, a.Work)
	if err != nil {
		return err
	}
	text, _ := json.Marshal(record{Version: 1, Work: a.Work, Salt: base64.StdEncoding.EncodeToString(salt), Hash: base64.StdEncoding.EncodeToString(h)})
	return a.keep.SetMeta(metaKey, string(text))
}

// Login checks the passphrase and opens a session. The returned token goes
// into the browser's cookie and is not kept here.
func (a *Auth) Login(passphrase string) (token string, expires time.Time, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.Now()
	if now.Before(a.lockedUntil) {
		return "", time.Time{}, LockedError{Wait: a.lockedUntil.Sub(now)}
	}
	r, err := a.load()
	if err != nil {
		return "", time.Time{}, err
	}
	if r == nil {
		return "", time.Time{}, ErrNoPassphrase
	}
	salt, err1 := base64.StdEncoding.DecodeString(r.Salt)
	want, err2 := base64.StdEncoding.DecodeString(r.Hash)
	if err1 != nil || err2 != nil {
		return "", time.Time{}, errors.New("the saved login is damaged")
	}
	got, err := hash(passphrase, salt, r.Work)
	if err != nil || subtle.ConstantTimeCompare(got, want) != 1 {
		a.failures++
		if a.failures >= MaxFailures {
			a.lockedUntil = now.Add(LockFor)
		}
		return "", time.Time{}, ErrWrong
	}
	a.failures = 0

	raw := make([]byte, tokenLen)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	expires = now.Add(SessionFor)
	_ = a.keep.PruneSessions(now)
	if err := a.keep.AddSession(tokenHash(token), now, expires); err != nil {
		return "", time.Time{}, errors.New("the session could not be saved")
	}
	return token, expires, nil
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Valid says whether a token belongs to a session that has not expired.
func (a *Auth) Valid(token string) bool {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenLen) {
		return false
	}
	ok, err := a.keep.SessionValid(tokenHash(token), a.Now())
	return ok && err == nil
}

// Logout ends the session of a token.
func (a *Auth) Logout(token string) {
	if token != "" {
		_ = a.keep.DeleteSession(tokenHash(token))
	}
}

// Reset forgets the passphrase and ends every session. It is for the owner
// at the machine (the command line), never for a request from a browser.
func (a *Auth) Reset() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.keep.DeleteSessions(); err != nil {
		return err
	}
	a.failures, a.lockedUntil = 0, time.Time{}
	return a.keep.DeleteMeta(metaKey)
}
