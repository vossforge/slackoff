// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package backup

import (
	"errors"
	"sync"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/source"
)

// checkEvery is how often the nightly loop looks whether a backup is due.
const checkEvery = 10 * time.Minute

// Source is the owner's own data source with the backup added: its state
// on the System page, its switch in the settings, and "Back up now".
type Source struct {
	source.Source
	b *Backups

	mu   sync.Mutex
	subs []func()
}

var _ source.Source = (*Source)(nil)

// Wrap adds the backup to a data source.
func Wrap(inner source.Source, b *Backups) *Source {
	return &Source{Source: inner, b: b}
}

// Facts are the inner source's, with the backup's state and switch.
func (s *Source) Facts() model.Facts {
	f := s.Source.Facts()
	st := s.b.Status()
	f.Backup = &st
	f.Settings.Schedule.NoBackup = s.b.Off()
	return f
}

// Subscribe registers fn with the inner source and for the backup's own
// changes.
func (s *Source) Subscribe(fn func()) {
	s.mu.Lock()
	s.subs = append(s.subs, fn)
	s.mu.Unlock()
	s.Source.Subscribe(fn)
}

func (s *Source) changed() {
	s.mu.Lock()
	subs := append([]func(){}, s.subs...)
	s.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

// Do handles "Back up now" and the backup switch; everything else goes to
// the inner source.
func (s *Source) Do(a action.Action) (source.Result, error) {
	switch {
	case a.Type == "backup.run":
		if err := s.start(); err != nil {
			return source.Result{}, err
		}
		return source.Result{}, nil
	case a.Type == "settings.update" && a.Settings != nil && a.Settings.Backup != nil:
		res, err := s.Source.Do(a)
		if err != nil {
			return res, err
		}
		if err := s.b.SetOff(!*a.Settings.Backup); err != nil {
			return res, errors.New("the backup setting could not be saved")
		}
		s.changed()
		return res, nil
	}
	return s.Source.Do(a)
}

// start begins a backup in the background and tells the page twice: when
// it starts and when it is done.
func (s *Source) start() error {
	s.b.mu.Lock()
	busy := s.b.running
	s.b.mu.Unlock()
	if busy {
		return ErrBusy
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.b.Run()
		s.changed()
	}()
	// Let the page see "running" unless the backup was over at once.
	select {
	case <-done:
	case <-time.After(50 * time.Millisecond):
		s.changed()
	}
	return nil
}

// Nightly takes a backup once a night, while the switch is on. It returns
// when stop is closed.
func (s *Source) Nightly(stop <-chan struct{}) {
	t := time.NewTicker(checkEvery)
	defer t.Stop()
	for {
		if !s.b.Off() && Due(s.b.Status().Last, s.b.o.Now()) && s.b.o.Now().Hour() >= 3 {
			_ = s.start()
		}
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}
