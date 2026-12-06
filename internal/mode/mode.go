// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package mode switches the app between the demo and the owner's own data,
// and remembers whether the first-start tour has been seen.
package mode

import (
	"errors"
	"sync"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/source"
)

// The two modes.
const (
	Demo = "demo"
	Real = "real"
)

const (
	metaMode      = "mode"
	metaOnboarded = "onboarded"
)

// Keeper is the part of the store the switch needs.
type Keeper interface {
	Meta(key string) (string, bool, error)
	SetMeta(key, value string) error
}

// Switch is a data source that hands every call to the source of the
// current mode.
type Switch struct {
	demo, real source.Source
	keep       Keeper

	mu        sync.Mutex
	mode      string
	onboarded bool
	subs      []func()
}

var _ source.Source = (*Switch)(nil)

// New builds the switch and restores the mode of the last run. The first
// run starts in the demo, not yet onboarded.
func New(demo, real source.Source, keep Keeper) (*Switch, error) {
	s := &Switch{demo: demo, real: real, keep: keep, mode: Demo}
	m, _, err := keep.Meta(metaMode)
	if err != nil {
		return nil, errors.New("the saved mode could not be read")
	}
	if m == Real {
		s.mode = Real
	}
	_, s.onboarded, err = keep.Meta(metaOnboarded)
	if err != nil {
		return nil, errors.New("the saved mode could not be read")
	}
	demo.Subscribe(func() { s.announce(Demo) })
	real.Subscribe(func() { s.announce(Real) })
	return s, nil
}

// Mode returns the current mode.
func (s *Switch) Mode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

// Onboarded says whether the first-start tour is behind the owner.
func (s *Switch) Onboarded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.onboarded
}

func (s *Switch) current() source.Source {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mode == Real {
		return s.real
	}
	return s.demo
}

// announce passes on a change, but only from the source that is shown.
func (s *Switch) announce(from string) {
	s.mu.Lock()
	if from != "" && from != s.mode {
		s.mu.Unlock()
		return
	}
	subs := append([]func(){}, s.subs...)
	s.mu.Unlock()
	for _, f := range subs {
		f()
	}
}

func (s *Switch) Subscribe(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subs = append(s.subs, f)
}

func (s *Switch) Name() string       { return s.current().Name() }
func (s *Switch) Facts() model.Facts { return s.current().Facts() }
func (s *Switch) Diff(id string) ([]model.DiffFile, bool) {
	return s.current().Diff(id)
}
func (s *Switch) Code(id string, ask model.CodeAsk) (model.Code, error) {
	return s.current().Code(id, ask)
}
func (s *Switch) TaskExtras(key string) (source.Extras, bool) {
	return s.current().TaskExtras(key)
}
func (s *Switch) Conversation(name string) (model.Conversation, bool) {
	return s.current().Conversation(name)
}
func (s *Switch) Note(project, note string) (model.KnowledgeNote, bool) {
	return s.current().Note(project, note)
}
func (s *Switch) Team() (model.Team, bool) { return s.current().Team() }
func (s *Switch) ChatContext(id string, fresh bool) (model.ChatContext, error) {
	return s.current().ChatContext(id, fresh)
}

// Do handles the actions about the mode itself and hands the rest on.
func (s *Switch) Do(a action.Action) (source.Result, error) {
	switch a.Type {
	case "mode.set":
		if err := s.keep.SetMeta(metaMode, a.Mode); err != nil {
			return source.Result{}, errors.New("the mode could not be saved")
		}
		s.mu.Lock()
		s.mode = a.Mode
		demo := a.Mode == Demo
		s.mu.Unlock()
		if demo { // looking at the demo is a complete answer to the tour
			if err := s.finish(); err != nil {
				return source.Result{}, err
			}
		}
		s.announce("")
		return source.Result{}, nil
	case "setup.finish":
		if err := s.finish(); err != nil {
			return source.Result{}, err
		}
		s.announce("")
		return source.Result{}, nil
	}
	return s.current().Do(a)
}

func (s *Switch) finish() error {
	if err := s.keep.SetMeta(metaOnboarded, "yes"); err != nil {
		return errors.New("the choice could not be saved")
	}
	s.mu.Lock()
	s.onboarded = true
	s.mu.Unlock()
	return nil
}
