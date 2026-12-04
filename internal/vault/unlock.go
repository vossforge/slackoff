// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package vault

import (
	"bytes"
	"errors"
	"time"
)

const (
	metaPlace = "key_place"
	checkName = "key-check"
	checkText = "slackoff"
)

// ErrWrongKey means a key was found, but it is not the one that sealed what
// is saved. Nothing is changed when it is returned.
var ErrWrongKey = errors.New("the key that was found does not open what is saved here")

// Book is where the key's place and the sealed values are remembered.
type Book interface {
	Meta(key string) (string, bool, error)
	SetMeta(key, value string) error
	Secret(name string) ([]byte, bool, error)
	SetSecret(name string, sealed []byte, now time.Time) error
}

// Unlock returns the vault for a database. The first time it makes a key,
// keeps it in the first keyring that works and remembers which one. From
// then on it reads the key from that place only, and it proves with a
// sealed check value that the key is the right one: a new or a wrong key
// would make every saved sign-in unreadable without anybody noticing.
func Unlock(book Book, rings ...Keyring) (*Vault, string, error) {
	place, known, err := book.Meta(metaPlace)
	if err != nil {
		return nil, "", errors.New("the database could not be read")
	}
	var key []byte
	if known {
		if key, err = Load(place, rings...); err != nil {
			return nil, place, err
		}
	} else {
		if _, sealed, _ := book.Secret(checkName); sealed {
			return nil, "", errors.New("the database has saved values but does not say where their key is kept")
		}
		if key, place, err = Establish(rings...); err != nil {
			return nil, "", err
		}
		if err := book.SetMeta(metaPlace, place); err != nil {
			return nil, "", errors.New("the place of the key could not be saved")
		}
	}
	v, err := New(key)
	if err != nil {
		return nil, place, err
	}
	sealed, ok, err := book.Secret(checkName)
	if err != nil {
		return nil, place, errors.New("the database could not be read")
	}
	if ok {
		if plain, err := v.Open(checkName, sealed); err != nil || !bytes.Equal(plain, []byte(checkText)) {
			return nil, place, ErrWrongKey
		}
		return v, place, nil
	}
	if sealed, err = v.Seal(checkName, []byte(checkText)); err != nil {
		return nil, place, err
	}
	if err := book.SetSecret(checkName, sealed, time.Now()); err != nil {
		return nil, place, errors.New("the check value could not be saved")
	}
	return v, place, nil
}
