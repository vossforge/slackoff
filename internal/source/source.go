// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package source is the seam between the server and where its data comes
// from. A provider returns facts; a handler performs one action. The demo
// source and the real one implement both.
package source

import (
	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
)

// Extras is what a task page reads on demand.
type Extras struct {
	Ticket       *model.Ticket       `json:"ticket"`
	Conversation *model.Conversation `json:"conversation"`
}

// Result is the outcome of an action that succeeded.
type Result struct {
	// Open is a page for the browser to open, used for sign-ins. Only
	// secure web addresses are honoured.
	Open string
}

// Provider returns facts.
type Provider interface {
	// Name is shown as the data source in Settings.
	Name() string
	// Facts returns a private copy of everything known right now.
	Facts() model.Facts
	// Diff returns the changes of a pull request or a review request.
	Diff(id string) ([]model.DiffFile, bool)
	// Code reads the code of a pull request as its latest commit holds it.
	// An error is a sentence for the owner.
	Code(id string, ask model.CodeAsk) (model.Code, error)
	TaskExtras(key string) (Extras, bool)
	Conversation(name string) (model.Conversation, bool)
	Note(project, note string) (model.KnowledgeNote, bool)
	// Team is the team lead's view, read on demand; false while it is off,
	// and then nothing is read for it.
	Team() (model.Team, bool)
	// ChatContext is a waiting chat message as written and the messages
	// around it, read when the owner opens it and kept in memory only; while
	// the read runs it says Reading. An error means there is no such message.
	ChatContext(id string, fresh bool) (model.ChatContext, error)
	// Subscribe registers a function called after every change.
	Subscribe(func())
}

// Handler performs one action. A returned error is a refusal whose text is
// shown to the owner as it is.
type Handler interface {
	Do(a action.Action) (Result, error)
}

// Source is a provider and a handler together.
type Source interface {
	Provider
	Handler
}
