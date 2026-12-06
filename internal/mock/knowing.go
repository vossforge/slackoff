// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"fmt"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// The demo's stand-in for the notes the owner gives the assistant. A file
// that is chosen stays on the owner's disk: the demo is told its name and
// size and shows them. What the assistant "took from it" is invented, like
// the rest.

// ReadDelay is how long the pretend assistant reads the notes.
const ReadDelay = 5 * time.Second

const (
	knowledgeAgent = "knowledge"
	demoMaxUpload  = 256 << 20
)

const demoSummary = "Mostly decisions and meeting notes about the checkout. Three things come up again and again:\n\n" +
	"- Money is counted in whole cents. The one time it was not is still called \"the incident\".\n" +
	"- A declined card is explained in plain words, and the customer is told what to do next.\n" +
	"- Nobody remembers who owns the search synonyms.\n\n" +
	"There are 31 things to do \"later\". The oldest is from last spring."

// demoKnown are the projects the pretend assistant finds in the notes: one
// the tracker has too, by the tickets the notes link to it, and one only
// the notes tell of.
func demoKnown() []model.KnownProject {
	return []model.KnownProject{
		{Name: "The checkout rewrite", Goal: "Pay in fewer steps, with every cent counted.", File: "notes/checkout-decisions.md",
			Tickets: []string{"LAN-211", "LAN-187"}, People: []string{"Mira Okafor"}},
		{Name: "Gift cards", Goal: "Sell gift cards and take them at the checkout, from next quarter.", File: "notes/planning-2027.md",
			Tickets: []string{}, People: []string{"Jonas Weber", "Priya Raman"}},
	}
}

// known returns the notes the demo was given so far.
func (m *Mock) known() *model.Knowledge {
	if m.st.Knowledge == nil {
		m.st.Knowledge = &model.Knowledge{Archives: []model.KnowledgeArchive{}, MaxUpload: demoMaxUpload, MaxFile: 16 << 20, Pretend: true}
	}
	return m.st.Knowledge
}

// tryKnowledge lists a file the owner chose; the file itself was not sent.
func (m *Mock) tryKnowledge(name string, bytes int64) error {
	k := m.known()
	switch {
	case bytes < 0 || bytes > demoMaxUpload:
		return refuse("This file is too large: one upload may be up to %d MB", demoMaxUpload>>20)
	case len(k.Archives) >= 20:
		return refuse("That is enough files for the test data. Remove one first")
	}
	m.st.Seq++
	k.Archives = append(k.Archives, model.KnowledgeArchive{ID: fmt.Sprintf("demo-%d", m.st.Seq), Name: strings.TrimSpace(name), Bytes: bytes, Added: m.now().UTC()})
	k.Stale = k.Summary != ""
	return nil
}

func (m *Mock) removeKnowledge(id string) error {
	k := m.known()
	for i, a := range k.Archives {
		if a.ID == id {
			k.Archives = append(k.Archives[:i], k.Archives[i+1:]...)
			if k.Stale = k.Summary != ""; len(k.Archives) == 0 {
				k.Summary, k.SummaryAt, k.Stale, k.Projects = "", nil, false, nil
			}
			return nil
		}
	}
	return errNotFound
}

// readKnowledge starts the pretend read-through that leaves a summary.
func (m *Mock) readKnowledge() error {
	switch k := m.known(); {
	case len(k.Archives) == 0:
		return refuse("Give the assistant a file first")
	case m.runs(knowledgeAgent):
		return refuse("The assistant is reading already")
	}
	m.startAgent(knowledgeAgent, "", "Reading your notes")
	m.soon(ReadDelay, func() {
		k := m.known()
		if !m.runs(knowledgeAgent) || len(k.Archives) == 0 { // stopped or emptied meanwhile
			return
		}
		at := m.now().UTC()
		k.Summary, k.SummaryAt, k.Stale, k.Projects = demoSummary, &at, false, demoKnown()
		m.stopAgent(knowledgeAgent)
	})
	return nil
}
