// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package vault

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Places a key can be kept.
const (
	PlaceKeychain = "keychain" // the operating system's own store of secrets
	PlaceFile     = "file"     // a file next to the database
)

const (
	service = "slackoff"
	account = "master-key"
	// commandTimeout bounds one call to the system's secret tool, so a
	// prompt nobody can answer does not hang the start.
	commandTimeout = 10 * time.Second
)

// Keyring keeps one key.
type Keyring interface {
	// Place is PlaceKeychain or PlaceFile.
	Place() string
	Get() ([]byte, error)
	Set(key []byte) error
}

// Establish is the first start: it makes a key and keeps it in the first
// keyring that really gives it back. It returns the key and that keyring's
// place, which the caller must remember and pass to Load from then on.
func Establish(rings ...Keyring) (key []byte, place string, err error) {
	key, err = NewKey()
	if err != nil {
		return nil, "", err
	}
	var last error
	for _, r := range rings {
		if err := r.Set(key); err != nil {
			last = err
			continue
		}
		back, err := r.Get()
		if err != nil || !bytes.Equal(back, key) {
			last = errors.New("the key was not kept")
			continue
		}
		return key, r.Place(), nil
	}
	if last == nil {
		last = errors.New("there is nowhere to keep the key")
	}
	return nil, "", last
}

// Load reads the key from the place remembered at the first start. It
// never falls back to another place: a new key would silently make every
// saved sign-in unreadable.
func Load(place string, rings ...Keyring) ([]byte, error) {
	for _, r := range rings {
		if r.Place() != place {
			continue
		}
		key, err := r.Get()
		if err != nil {
			return nil, err
		}
		if len(key) != KeySize {
			return nil, errors.New("the key has the wrong length")
		}
		return key, nil
	}
	return nil, fmt.Errorf("the key is kept in the %s, which is not available here", place)
}

// FileRing keeps the key in a file only its owner can read.
type FileRing struct{ Path string }

func (f FileRing) Place() string { return PlaceFile }

func (f FileRing) Get() ([]byte, error) {
	text, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, errors.New("the key file could not be read")
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(text)))
	if err != nil || len(key) != KeySize {
		return nil, errors.New("the key file is damaged")
	}
	return key, nil
}

// Set writes the key to a new file. It refuses to replace an existing one.
func (f FileRing) Set(key []byte) error {
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return errors.New("the folder for the key file could not be created")
	}
	file, err := os.OpenFile(f.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.New("the key file could not be created")
	}
	_, err = file.WriteString(hex.EncodeToString(key) + "\n")
	if cerr := file.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Path)
		return errors.New("the key file could not be written")
	}
	return nil
}

// runner runs a program with text on its standard input and returns what
// it printed. Tests replace it.
type runner func(ctx context.Context, stdin string, name string, args ...string) (string, error)

func run(ctx context.Context, stdin string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		// Neither the arguments nor the output may reach an error text.
		return "", fmt.Errorf("%s did not succeed", filepath.Base(name))
	}
	return string(out), nil
}

// SystemRing returns the operating system's store of secrets: the Keychain
// on macOS, the Secret Service on Linux. It is nil where neither exists.
func SystemRing() Keyring {
	switch runtime.GOOS {
	case "darwin":
		if path, err := exec.LookPath("security"); err == nil {
			return &macRing{tool: path, run: run}
		}
	case "linux":
		if path, err := exec.LookPath("secret-tool"); err == nil {
			return &linuxRing{tool: path, run: run}
		}
	}
	return nil
}

func decode(out string) ([]byte, error) {
	key, err := hex.DecodeString(strings.TrimSpace(out))
	if err != nil || len(key) != KeySize {
		return nil, errors.New("the system's secret store did not return the key")
	}
	return key, nil
}

// macRing talks to the macOS Keychain through the system's own tool.
type macRing struct {
	tool string
	run  runner
}

func (m *macRing) Place() string { return PlaceKeychain }

func (m *macRing) Get() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	out, err := m.run(ctx, "", m.tool, "find-generic-password", "-s", service, "-a", account, "-w")
	if err != nil {
		return nil, errors.New("the Keychain did not give the key (it may be locked)")
	}
	return decode(out)
}

// Set hands the key over on standard input, in the tool's interactive
// mode, so it never appears among the arguments other programs can list.
func (m *macRing) Set(key []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	line := fmt.Sprintf("add-generic-password -U -s %s -a %s -l %s -w %s\n", service, account, "Slackoff", hex.EncodeToString(key))
	if _, err := m.run(ctx, line, m.tool, "-i"); err != nil {
		return errors.New("the Keychain did not take the key (it may be locked)")
	}
	return nil
}

// linuxRing talks to the Secret Service through secret-tool, which reads
// the secret from standard input.
type linuxRing struct {
	tool string
	run  runner
}

func (l *linuxRing) Place() string { return PlaceKeychain }

func (l *linuxRing) Get() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	out, err := l.run(ctx, "", l.tool, "lookup", "service", service, "account", account)
	if err != nil {
		return nil, errors.New("the secret service did not give the key")
	}
	return decode(out)
}

func (l *linuxRing) Set(key []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	if _, err := l.run(ctx, hex.EncodeToString(key), l.tool, "store", "--label=Slackoff", "service", service, "account", account); err != nil {
		return errors.New("the secret service did not take the key")
	}
	return nil
}
