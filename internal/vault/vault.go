// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package vault seals the sign-ins the app keeps, so the database alone
// gives nothing away. One key seals everything; where that key is kept is
// the keyring's business (see keyring.go).
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
)

// KeySize is the length of the key in bytes (AES-256).
const KeySize = 32

const version = 1

// ErrDamaged is returned when a sealed value cannot be opened: the key is
// not the one it was sealed with, the value was altered, or it was moved to
// another name.
var ErrDamaged = errors.New("the saved value cannot be opened with this key")

// Vault seals and opens small values.
type Vault struct {
	aead cipher.AEAD
}

// New builds a vault over a key of KeySize bytes.
func New(key []byte) (*Vault, error) {
	if len(key) != KeySize {
		return nil, errors.New("the key has the wrong length")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Vault{aead: aead}, nil
}

// NewKey returns a fresh random key.
func NewKey() ([]byte, error) {
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return key, nil
}

// Seal encrypts a value under a name. The name is bound into the result:
// a sealed value opens only under the name it was sealed with, so one saved
// sign-in cannot be swapped for another.
func (v *Vault) Seal(name string, plain []byte) ([]byte, error) {
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, 1+len(nonce)+len(plain)+v.aead.Overhead())
	out = append(out, version)
	out = append(out, nonce...)
	return v.aead.Seal(out, nonce, plain, bind(name)), nil
}

// Open decrypts a value sealed under the same name.
func (v *Vault) Open(name string, sealed []byte) ([]byte, error) {
	n := v.aead.NonceSize()
	if len(sealed) < 1+n+v.aead.Overhead() || sealed[0] != version {
		return nil, ErrDamaged
	}
	plain, err := v.aead.Open(nil, sealed[1:1+n], sealed[1+n:], bind(name))
	if err != nil {
		return nil, ErrDamaged
	}
	return plain, nil
}

func bind(name string) []byte { return []byte("slackoff/v1/" + name) }
