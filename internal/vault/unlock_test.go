// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package vault

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type book struct {
	meta    map[string]string
	secrets map[string][]byte
}

func newBook() *book { return &book{meta: map[string]string{}, secrets: map[string][]byte{}} }

func (b *book) Meta(k string) (string, bool, error) { v, ok := b.meta[k]; return v, ok, nil }
func (b *book) SetMeta(k, v string) error           { b.meta[k] = v; return nil }
func (b *book) Secret(n string) ([]byte, bool, error) {
	v, ok := b.secrets[n]
	return v, ok, nil
}
func (b *book) SetSecret(n string, s []byte, _ time.Time) error { b.secrets[n] = s; return nil }

func TestUnlockMakesAKeyOnceAndFindsItAgain(t *testing.T) {
	b := newBook()
	chain := &memRing{place: PlaceKeychain}
	file := FileRing{Path: filepath.Join(t.TempDir(), "master.key")}
	v, place, err := Unlock(b, chain, file)
	if err != nil || place != PlaceKeychain {
		t.Fatalf("first start: %q %v", place, err)
	}
	sealed, _ := v.Seal("github", []byte("a sign-in"))
	first := append([]byte{}, chain.key...)

	again, place, err := Unlock(b, chain, file)
	if err != nil || place != PlaceKeychain || string(chain.key) != string(first) {
		t.Fatalf("second start: %q %v (key replaced: %v)", place, err, string(chain.key) != string(first))
	}
	if plain, err := again.Open("github", sealed); err != nil || string(plain) != "a sign-in" {
		t.Errorf("what was sealed before cannot be opened after a restart: %v", err)
	}
}

func TestUnlockFallsBackToTheFileOnlyAtTheFirstStart(t *testing.T) {
	b := newBook()
	chain := &memRing{place: PlaceKeychain, failSet: true, failGet: true}
	file := FileRing{Path: filepath.Join(t.TempDir(), "master.key")}
	if _, place, err := Unlock(b, chain, file); err != nil || place != PlaceFile {
		t.Fatalf("no keychain at the first start: %q %v", place, err)
	}

	// Later the keychain holds the key, but it stops answering: no new key
	// is made anywhere, the start fails instead.
	b = newBook()
	chain = &memRing{place: PlaceKeychain}
	file = FileRing{Path: filepath.Join(t.TempDir(), "master.key")}
	if _, _, err := Unlock(b, chain, file); err != nil {
		t.Fatal(err)
	}
	chain.failSet, chain.failGet = true, true
	if _, _, err := Unlock(b, chain, file); err == nil {
		t.Fatal("a start without the remembered keychain succeeded")
	}
	if _, err := file.Get(); err == nil {
		t.Error("a new key was written to a file behind the owner's back")
	}
}

func TestUnlockRefusesAnotherKey(t *testing.T) {
	b := newBook()
	chain := &memRing{place: PlaceKeychain}
	if _, _, err := Unlock(b, chain); err != nil {
		t.Fatal(err)
	}
	other, _ := NewKey()
	chain.key = other
	if _, _, err := Unlock(b, chain); !errors.Is(err, ErrWrongKey) {
		t.Errorf("a different key was accepted: %v", err)
	}

	// A database whose key place was lost is not given a fresh key either.
	delete(b.meta, metaPlace)
	if _, _, err := Unlock(b, &memRing{place: PlaceKeychain}); err == nil {
		t.Error("a database with saved values got a new key")
	}
	if _, _, err := Unlock(newBook()); err == nil {
		t.Error("a start with nowhere to keep the key succeeded")
	}
}
