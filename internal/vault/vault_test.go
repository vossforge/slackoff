// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package vault

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newVault(t *testing.T) (*Vault, []byte) {
	t.Helper()
	key, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	v, err := New(key)
	if err != nil {
		t.Fatal(err)
	}
	return v, key
}

func TestSealedValueOpensOnlyWithItsKeyAndName(t *testing.T) {
	v, _ := newVault(t)
	secret := []byte("example-sign-in-value")
	sealed, err := v.Seal("github", secret)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, secret) {
		t.Fatal("the sealed value contains the secret as it is")
	}
	plain, err := v.Open("github", sealed)
	if err != nil || !bytes.Equal(plain, secret) {
		t.Fatalf("the value did not come back: %v", err)
	}

	if _, err := v.Open("tracker", sealed); !errors.Is(err, ErrDamaged) {
		t.Error("a value sealed for one name opened under another")
	}
	other, _ := newVault(t)
	if _, err := other.Open("github", sealed); !errors.Is(err, ErrDamaged) {
		t.Error("a value opened with a different key")
	}
	for i := range sealed {
		broken := append([]byte{}, sealed...)
		broken[i] ^= 1
		if _, err := v.Open("github", broken); !errors.Is(err, ErrDamaged) {
			t.Fatalf("a value altered at byte %d still opened", i)
		}
	}
	if _, err := v.Open("github", sealed[:10]); !errors.Is(err, ErrDamaged) {
		t.Error("a cut-off value opened")
	}
}

func TestSealingTwiceGivesDifferentResults(t *testing.T) {
	v, _ := newVault(t)
	a, _ := v.Seal("github", []byte("same"))
	b, _ := v.Seal("github", []byte("same"))
	if bytes.Equal(a, b) {
		t.Error("the same value sealed twice looks the same, so equal sign-ins could be told apart")
	}
}

func TestKeyMustHaveTheRightLength(t *testing.T) {
	if _, err := New(make([]byte, 16)); err == nil {
		t.Error("a short key was accepted")
	}
}

func TestFileRingKeepsTheKeyPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "master.key")
	ring := FileRing{Path: path}
	key, _ := NewKey()
	if err := ring.Set(key); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the key file is readable by others: %v", info.Mode().Perm())
	}
	if dir, _ := os.Stat(filepath.Dir(path)); dir.Mode().Perm() != 0o700 {
		t.Errorf("the key folder is open to others: %v", dir.Mode().Perm())
	}
	back, err := ring.Get()
	if err != nil || !bytes.Equal(back, key) {
		t.Fatalf("the key did not come back: %v", err)
	}
	other, _ := NewKey()
	if err := ring.Set(other); err == nil {
		t.Error("an existing key file was replaced")
	}
	if back, _ := ring.Get(); !bytes.Equal(back, key) {
		t.Error("the first key was lost")
	}

	os.WriteFile(path, []byte("not a key\n"), 0o600)
	if _, err := ring.Get(); err == nil {
		t.Error("a damaged key file was accepted")
	}
}

// memRing is a keyring in memory that can be made to fail.
type memRing struct {
	place          string
	key            []byte
	failSet, liar  bool
	failGet        bool
	sets, getCalls int
}

func (m *memRing) Place() string { return m.place }
func (m *memRing) Get() ([]byte, error) {
	m.getCalls++
	if m.failGet || m.key == nil {
		return nil, errors.New("locked")
	}
	if m.liar {
		return make([]byte, KeySize), nil
	}
	return m.key, nil
}
func (m *memRing) Set(key []byte) error {
	m.sets++
	if m.failSet {
		return errors.New("locked")
	}
	m.key = append([]byte{}, key...)
	return nil
}

func TestEstablishUsesTheFirstPlaceThatReallyKeepsTheKey(t *testing.T) {
	cases := []struct {
		name      string
		keychain  *memRing
		wantPlace string
	}{
		{"keychain works", &memRing{place: PlaceKeychain}, PlaceKeychain},
		{"keychain refuses", &memRing{place: PlaceKeychain, failSet: true}, PlaceFile},
		{"keychain takes the key but cannot give it back", &memRing{place: PlaceKeychain, failGet: true}, PlaceFile},
		{"keychain gives back something else", &memRing{place: PlaceKeychain, liar: true}, PlaceFile},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := &memRing{place: PlaceFile}
			key, place, err := Establish(c.keychain, file)
			if err != nil {
				t.Fatal(err)
			}
			if place != c.wantPlace || len(key) != KeySize {
				t.Fatalf("place = %q, want %q", place, c.wantPlace)
			}
			back, err := Load(place, c.keychain, file)
			if err != nil || !bytes.Equal(back, key) {
				t.Fatalf("the key could not be loaded from its place: %v", err)
			}
		})
	}
	if _, _, err := Establish(&memRing{place: PlaceKeychain, failSet: true}); err == nil {
		t.Error("a key was established with nowhere to keep it")
	}
	if _, _, err := Establish(); err == nil {
		t.Error("a key was established without any keyring")
	}
}

func TestLoadNeverFallsBackToAnotherPlace(t *testing.T) {
	fileKey, _ := NewKey()
	file := &memRing{place: PlaceFile, key: fileKey}
	locked := &memRing{place: PlaceKeychain, failGet: true}
	if _, err := Load(PlaceKeychain, locked, file); err == nil {
		t.Error("with the keychain locked, the key was taken from the file instead")
	}
	if file.getCalls != 0 {
		t.Error("the other place was even looked at")
	}
	if _, err := Load(PlaceKeychain, file); err == nil {
		t.Error("a missing place did not stop the start")
	}
	short := &memRing{place: PlaceFile, key: []byte("short")}
	if _, err := Load(PlaceFile, short); err == nil {
		t.Error("a key of the wrong length was accepted")
	}
}

// The key must reach the system tools on standard input, never among the
// arguments, which other programs on the machine can list.
func TestSystemRingsNeverPutTheKeyAmongArguments(t *testing.T) {
	key, _ := NewKey()
	secret := hex.EncodeToString(key)

	type call struct {
		stdin string
		args  []string
	}
	record := func(calls *[]call, answer string) runner {
		return func(_ context.Context, stdin string, name string, args ...string) (string, error) {
			*calls = append(*calls, call{stdin, args})
			return answer, nil
		}
	}

	var mac []call
	m := &macRing{tool: "security", run: record(&mac, secret+"\n")}
	if err := m.Set(key); err != nil {
		t.Fatal(err)
	}
	if back, err := m.Get(); err != nil || !bytes.Equal(back, key) {
		t.Fatalf("mac: the key did not come back: %v", err)
	}
	var lin []call
	l := &linuxRing{tool: "secret-tool", run: record(&lin, secret)}
	if err := l.Set(key); err != nil {
		t.Fatal(err)
	}
	if back, err := l.Get(); err != nil || !bytes.Equal(back, key) {
		t.Fatalf("linux: the key did not come back: %v", err)
	}

	for _, c := range append(mac, lin...) {
		if strings.Contains(strings.Join(c.args, " "), secret) {
			t.Errorf("the key is among the arguments: %v", c.args[:1])
		}
	}
	if !strings.Contains(mac[0].stdin, secret) || !strings.Contains(lin[0].stdin, secret) {
		t.Error("the key was not handed over on standard input")
	}
}

func TestSystemRingFailuresSayNothingSecret(t *testing.T) {
	failing := func(_ context.Context, _ string, _ string, _ ...string) (string, error) {
		return "", errors.New("exit status 36")
	}
	key, _ := NewKey()
	for _, r := range []Keyring{&macRing{tool: "security", run: failing}, &linuxRing{tool: "secret-tool", run: failing}} {
		if err := r.Set(key); err == nil || strings.Contains(err.Error(), hex.EncodeToString(key)) {
			t.Errorf("Set: %v", err)
		}
		if _, err := r.Get(); err == nil {
			t.Error("Get succeeded although the tool failed")
		}
	}
	garbage := func(_ context.Context, _ string, _ string, _ ...string) (string, error) { return "zz", nil }
	if _, err := (&macRing{tool: "security", run: garbage}).Get(); err == nil {
		t.Error("something that is not a key was accepted")
	}
}
