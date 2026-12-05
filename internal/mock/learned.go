// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"fmt"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// The demo pretends to study two repositories and the reviews in them, and
// then how the owner writes. What it "finds" is invented, like the rest.

// StudyDelay is how long the pretend assistant studies one thing.
const StudyDelay = 4 * time.Second

const (
	learningAgent = "learning"
	voiceNote     = "voice"
	chatNote      = "chat"
)

var demoLearned = map[string]string{
	"repo:lantern/api": "## What it is\nThe shop's back end: orders, payments and receipts, written in Go, with one database and a payment provider that has moods.\n\n" +
		"## How the code is written here\n- One package for each thing the shop does; nothing is called utils (payments/cards.go).\n" +
		"- An error has a name and is returned before the provider is called (payments/cards.go).\n" +
		"- Money is whole cents in an integer, everywhere (orders/total.go).\n- Tests sit next to the code and are written as tables (payments/cards_test.go).\n\n" +
		"## What reviewers ask for\n- A test that fails first for every bug fix, because the one-cent bug came back once.\n" +
		"- An error says what the customer can do, not how the code feels.\n- No new dependency for what twenty lines can do.\n\n" +
		"## Do not copy\n- Prices as floating-point numbers in the old reports (reports/legacy.go): the one-cent bug lived there.\n" +
		"- Tests that sleep while they wait for the provider (payments/retry_old_test.go).",
	"repo:lantern/web": "## What it is\nThe shop people see: catalogue, checkout and the account pages, in TypeScript, with no framework younger than the team.\n\n" +
		"## How the code is written here\n- One folder for each page, with its test beside it (checkout/address.ts).\n" +
		"- A form field explains itself under the field, not in a pop-up (checkout/fields.ts).\n- Words for people live in one file per page, never inside the code (checkout/words.ts).\n\n" +
		"## What reviewers ask for\n- Every new field works with the keyboard alone: asked three times.\n- A loading state for anything slower than a blink.\n\n" +
		"## Do not copy\n- The spinner that covers the whole page (shared/spinner_old.ts): new pages show placeholders.\n- Styles written inside the markup of the old account pages.",
	voiceNote: "One or two sentences, rarely three. The point comes first; no greeting and no closing line.\n" +
		"Agrees in a word: \"Yes.\" or \"Agreed.\" Disagrees with a reason and a question.\n" +
		"Asks straight out, and says what the answer decides.\nNames from the code go in backticks. No exclamation marks, no emoji, no \"please note\".\n\n" +
		"Examples:\n\"Why does the brand get its own type? Is it special?\"\n\"A card expires at the end of its month, not on the 1st. Let it live.\"\n\"Agreed. Ship it.\"",
	chatNote: "Short messages, one line, often without a capital letter.\nEnglish in team channels; the language of the other person in direct messages.\n" +
		"No greeting in threads; a plain \"hi\" in a new direct message. No sign-off.\nAsks with one question and what it is for. Declines with a reason and another time.\n" +
		"One emoji at most, usually 👍 or 🙏, as a reply of its own.",
}

// learned returns what the demo has written down, with an empty note for
// every repository it pretends to know.
func (m *Mock) learned() *model.Learned {
	if m.st.Learned == nil {
		m.st.Learned = &model.Learned{Voice: model.LearnedNote{ID: voiceNote, Name: "How you write"}, Chat: &model.LearnedNote{ID: chatNote, Name: "How you write in the chat"}, Repos: []model.LearnedNote{
			{ID: "repo:lantern/api", Name: "lantern/api"}, {ID: "repo:lantern/web", Name: "lantern/web"}}}
	}
	return m.st.Learned
}

func (m *Mock) learnedNote(id string) *model.LearnedNote {
	le := m.learned()
	if id == voiceNote {
		return &le.Voice
	}
	if id == chatNote {
		return le.Chat
	}
	for i := range le.Repos {
		if le.Repos[i].ID == id {
			return &le.Repos[i]
		}
	}
	return nil
}

func (m *Mock) runs(agent string) bool {
	for _, a := range m.st.Assistant.Agents {
		if a.ID == agent {
			return true
		}
	}
	return false
}

// study starts the pretend study: of everything the owner has not
// corrected by hand, or of the one note that is named.
func (m *Mock) study(id string) error {
	if m.runs(learningAgent) {
		return refuse("The assistant is studying already")
	}
	if id != "" && m.learnedNote(id) == nil {
		return errNotFound
	}
	var todo []string
	le := m.learned()
	for _, n := range append(append([]model.LearnedNote{}, le.Repos...), le.Voice, *le.Chat) {
		if id == n.ID || (id == "" && !n.Edited) {
			todo = append(todo, n.ID)
		}
	}
	if len(todo) == 0 {
		return refuse("You corrected every note yourself. Study one of them again to replace it")
	}
	m.studyNext(todo, 0)
	return nil
}

func (m *Mock) studyNext(todo []string, i int) {
	if i == len(todo) {
		m.stopAgent(learningAgent)
		return
	}
	text := "Learning how you write"
	if todo[i] == chatNote {
		text = "Learning how you write in the chat"
	}
	if name, ok := strings.CutPrefix(todo[i], "repo:"); ok {
		text = fmt.Sprintf("Studying %s, %d of %d", name, i+1, len(todo))
	}
	m.startAgent(learningAgent, "", text)
	m.soon(StudyDelay, func() {
		n := m.learnedNote(todo[i])
		if !m.runs(learningAgent) || n == nil { // stopped meanwhile: what was written before stays
			return
		}
		now := m.now().UTC()
		n.Text, n.At, n.Edited, n.Problem = demoLearned[todo[i]], &now, false, ""
		m.studyNext(todo, i+1)
	})
}

// editLearned keeps the owner's own wording of a note; an empty text
// removes the note.
func (m *Mock) editLearned(id, text string) error {
	n := m.learnedNote(id)
	switch {
	case n == nil:
		return errNotFound
	case m.runs(learningAgent):
		return refuse("The assistant is studying right now; stop it first")
	}
	if text = strings.TrimSpace(text); text == "" {
		n.Text, n.At, n.Edited = "", nil, false
		return nil
	}
	now := m.now().UTC()
	n.Text, n.At, n.Edited, n.Problem = text, &now, true, ""
	return nil
}
