// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package push tells the owner's phones when something new waits for them.
//
// A phone that asks for notifications is kept here as a device, with a key
// of its own. The key lets the phone ask what waits (package attention) from
// the background, where it has no login, and nothing else; the words it gets
// name only the kind of thing, never its title. Where the developer gave the
// server their own Apple or Firebase key, a device with a push token is also
// told at once (APNs, FCM); without them nothing is sent anywhere and the
// phones ask every so often.
package push

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Platforms a device can be on.
const (
	IOS     = "ios"
	Android = "android"
)

// MaxDevices is how many phones are kept; a new one beyond it pushes out the
// one added longest ago.
const MaxDevices = 20

// MaxToken bounds a push token; Apple's and Google's are far shorter.
const MaxToken = 4096

// Device is one phone that asked for notifications.
type Device struct {
	ID       string `json:"id"`
	Platform string `json:"platform"`
	// Token is the phone's push token; empty where the phone only asks.
	Token string `json:"token,omitempty"`
	// Sandbox marks an iPhone build made for development: Apple sends to it
	// from its development servers only.
	Sandbox bool `json:"sandbox,omitempty"`
	// Signed says the phone was signed in when it asked, or since: only such
	// a phone hears about the owner's own data, as against the demo's.
	Signed bool `json:"signed,omitempty"`
	// KeyHash is the SHA-256 of the device's key; the key itself is kept on
	// the phone only.
	KeyHash string    `json:"keyHash"`
	Added   time.Time `json:"added"`
}

// ErrPlatform refuses a device of a platform this app has no client for.
var ErrPlatform = errors.New("a device is an iPhone (ios) or an Android phone (android)")

// ErrToken refuses a push token that cannot be one.
var ErrToken = errors.New("that push token is too long")

// Devices keeps the phones, in a private file or, without one, in memory.
type Devices struct {
	path string
	now  func() time.Time
	mu   sync.Mutex
	list []Device
}

// OpenDevices reads the devices kept in the file at path; an empty path
// keeps them in memory only.
func OpenDevices(path string) (*Devices, error) {
	ds := &Devices{path: path, now: time.Now}
	if path == "" {
		return ds, nil
	}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return ds, nil
	case err != nil:
		return nil, errors.New("the list of phones for notifications could not be read")
	}
	if err := json.Unmarshal(data, &ds.list); err != nil {
		return nil, errors.New("the list of phones for notifications is damaged; delete devices.json in the data folder and turn notifications on again on the phones")
	}
	return ds, nil
}

// Forget deletes the devices kept in the file at path, as when every login
// is reset: each phone has to ask again.
func Forget(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Add keeps a new device and gives back its key, which the phone keeps.
// signed says whether the phone is signed in.
func (ds *Devices) Add(platform, token string, sandbox, signed bool) (Device, string, error) {
	if platform != IOS && platform != Android {
		return Device{}, "", ErrPlatform
	}
	if len(token) > MaxToken {
		return Device{}, "", ErrToken
	}
	key, err := random(32)
	if err != nil {
		return Device{}, "", err
	}
	id, err := random(9)
	if err != nil {
		return Device{}, "", err
	}
	d := Device{ID: id, Platform: platform, Token: token, Sandbox: sandbox, Signed: signed, KeyHash: hash(key), Added: ds.now().UTC()}
	ds.mu.Lock()
	defer ds.mu.Unlock()
	list := append(append([]Device{}, ds.list...), d)
	sort.SliceStable(list, func(i, j int) bool { return list[i].Added.Before(list[j].Added) })
	if len(list) > MaxDevices {
		list = list[len(list)-MaxDevices:]
	}
	if err := ds.save(list); err != nil {
		return Device{}, "", err
	}
	return d, key, nil
}

// Find gives the device the key belongs to.
func (ds *Devices) Find(key string) (Device, bool) {
	if key == "" {
		return Device{}, false
	}
	h := hash(key)
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for _, d := range ds.list {
		if d.KeyHash == h {
			return d, true
		}
	}
	return Device{}, false
}

// Update gives the device of the key a new push token. A phone that is
// signed in now stays marked so; one that is not loses nothing by it.
func (ds *Devices) Update(key, token string, sandbox, signed bool) (Device, bool, error) {
	if len(token) > MaxToken {
		return Device{}, false, ErrToken
	}
	return ds.change(func(d *Device) bool { return key != "" && d.KeyHash == hash(key) }, func(d *Device) {
		d.Token, d.Sandbox, d.Signed = token, sandbox, d.Signed || signed
	})
}

// Remove forgets the device of the key; an unknown key changes nothing.
func (ds *Devices) Remove(key string) error {
	h := hash(key)
	ds.mu.Lock()
	defer ds.mu.Unlock()
	list := make([]Device, 0, len(ds.list))
	for _, d := range ds.list {
		if d.KeyHash != h {
			list = append(list, d)
		}
	}
	if len(list) == len(ds.list) {
		return nil
	}
	return ds.save(list)
}

// Gone drops the push token of a device whose token Apple or Google no
// longer takes; the phone still asks by itself.
func (ds *Devices) Gone(id, token string) error {
	_, _, err := ds.change(func(d *Device) bool { return d.ID == id && d.Token == token }, func(d *Device) { d.Token = "" })
	return err
}

// All lists the devices.
func (ds *Devices) All() []Device {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	return append([]Device{}, ds.list...)
}

func (ds *Devices) change(which func(*Device) bool, do func(*Device)) (Device, bool, error) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	list := append([]Device{}, ds.list...)
	for i := range list {
		if which(&list[i]) {
			do(&list[i])
			return list[i], true, ds.save(list)
		}
	}
	return Device{}, false, nil
}

// save writes the list and only then takes it; the caller holds mu.
func (ds *Devices) save(list []Device) error {
	if ds.path != "" {
		data, err := json.MarshalIndent(list, "", "  ")
		if err != nil {
			return err
		}
		tmp, err := os.CreateTemp(filepath.Dir(ds.path), ".devices-*")
		if err != nil {
			return errors.New("the list of phones for notifications could not be saved")
		}
		_, werr := tmp.Write(data)
		cerr := tmp.Close()
		if werr != nil || cerr != nil || os.Chmod(tmp.Name(), 0o600) != nil || os.Rename(tmp.Name(), ds.path) != nil {
			_ = os.Remove(tmp.Name())
			return errors.New("the list of phones for notifications could not be saved")
		}
	}
	ds.list = list
	return nil
}

func random(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}
