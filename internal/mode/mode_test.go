// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mode

import (
	"errors"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/source"
)

// fakeSource is a data source that only knows its name.
type fakeSource struct {
	name string
	subs []func()
	done []string
}

func (f *fakeSource) Name() string { return f.name }
func (f *fakeSource) Facts() model.Facts {
	return model.Facts{Server: model.ServerInfo{Source: f.name}}
}
func (f *fakeSource) Diff(string) ([]model.DiffFile, bool)           { return nil, f.name == "demo" }
func (f *fakeSource) Code(string, model.CodeAsk) (model.Code, error) { return model.Code{}, nil }
func (f *fakeSource) TaskExtras(string) (source.Extras, bool) {
	return source.Extras{}, f.name == "demo"
}
func (f *fakeSource) Conversation(string) (model.Conversation, bool) {
	return model.Conversation{}, f.name == "demo"
}
func (f *fakeSource) Note(string, string) (model.KnowledgeNote, bool) {
	return model.KnowledgeNote{}, f.name == "demo"
}
func (f *fakeSource) Team() (model.Team, bool) { return model.Team{}, false }
func (f *fakeSource) ChatContext(string, bool) (model.ChatContext, error) {
	return model.ChatContext{}, errors.New("no such message")
}
func (f *fakeSource) Subscribe(fn func()) { f.subs = append(f.subs, fn) }
func (f *fakeSource) Do(a action.Action) (source.Result, error) {
	f.done = append(f.done, a.Type)
	return source.Result{}, nil
}
func (f *fakeSource) change() {
	for _, fn := range f.subs {
		fn()
	}
}

type memKeeper struct {
	m    map[string]string
	fail bool
}

func (k *memKeeper) Meta(key string) (string, bool, error) { v, ok := k.m[key]; return v, ok, nil }
func (k *memKeeper) SetMeta(key, value string) error {
	if k.fail {
		return errors.New("disk full")
	}
	k.m[key] = value
	return nil
}

func newSwitch(t *testing.T, keep *memKeeper) (*Switch, *fakeSource, *fakeSource) {
	t.Helper()
	demo, real := &fakeSource{name: "demo"}, &fakeSource{name: "real"}
	s, err := New(demo, real, keep)
	if err != nil {
		t.Fatal(err)
	}
	return s, demo, real
}

func TestTheFirstStartIsTheDemoBeforeTheTour(t *testing.T) {
	s, _, _ := newSwitch(t, &memKeeper{m: map[string]string{}})
	if s.Mode() != Demo || s.Onboarded() {
		t.Errorf("mode = %s, onboarded = %v", s.Mode(), s.Onboarded())
	}
	if s.Facts().Server.Source != "demo" || s.Name() != "demo" {
		t.Error("the demo is not what is shown")
	}
}

func TestSwitchingAndRemembering(t *testing.T) {
	keep := &memKeeper{m: map[string]string{}}
	s, demo, real := newSwitch(t, keep)
	announced := 0
	s.Subscribe(func() { announced++ })

	if _, err := s.Do(action.Action{Type: "mode.set", Mode: Real}); err != nil {
		t.Fatal(err)
	}
	if s.Mode() != Real || s.Facts().Server.Source != "real" || announced != 1 {
		t.Fatalf("mode = %s, announced = %d", s.Mode(), announced)
	}
	if s.Onboarded() {
		t.Error("switching to one's own data ended the tour before the set-up was finished")
	}
	if _, ok := s.Diff("x"); ok {
		t.Error("the demo's data is readable while one's own data is shown")
	}

	// Only the source that is shown may announce changes.
	demo.change()
	if announced != 1 {
		t.Error("a change in the hidden demo was announced")
	}
	real.change()
	if announced != 2 {
		t.Error("a change in the shown source was not announced")
	}

	s.Do(action.Action{Type: "task.start", Task: "T-1"})
	if len(real.done) != 1 || len(demo.done) != 0 {
		t.Errorf("the action went to the wrong source: real %v, demo %v", real.done, demo.done)
	}

	if _, err := s.Do(action.Action{Type: "setup.finish"}); err != nil || !s.Onboarded() {
		t.Fatalf("finishing the set-up: %v", err)
	}

	again, _, _ := newSwitch(t, keep)
	if again.Mode() != Real || !again.Onboarded() {
		t.Errorf("after a restart: mode = %s, onboarded = %v", again.Mode(), again.Onboarded())
	}
}

func TestChoosingTheDemoEndsTheTour(t *testing.T) {
	keep := &memKeeper{m: map[string]string{}}
	s, demo, _ := newSwitch(t, keep)
	if _, err := s.Do(action.Action{Type: "mode.set", Mode: Demo}); err != nil {
		t.Fatal(err)
	}
	if s.Mode() != Demo || !s.Onboarded() {
		t.Errorf("mode = %s, onboarded = %v", s.Mode(), s.Onboarded())
	}
	if len(demo.done) != 0 {
		t.Error("the mode change was passed on to the data source")
	}
}

func TestAModeThatCannotBeSavedIsNotTaken(t *testing.T) {
	keep := &memKeeper{m: map[string]string{}, fail: true}
	s, _, _ := newSwitch(t, keep)
	if _, err := s.Do(action.Action{Type: "mode.set", Mode: Real}); err == nil {
		t.Fatal("the switch reported success")
	}
	if s.Mode() != Demo {
		t.Error("the mode changed although it could not be saved, so a restart would silently undo it")
	}
	if _, err := s.Do(action.Action{Type: "setup.finish"}); err == nil || s.Onboarded() {
		t.Error("the tour was marked as finished although that could not be saved")
	}
}
