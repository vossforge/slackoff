// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// The mark of a choice moves to the option picked, by a click or by the
// arrow keys, and the focus goes with it. The check is in JavaScript, with
// the whole app drawn on a stand-in for the page; it needs node.
func TestTheMarkOfAChoiceMovesToTheOptionPicked(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/choices.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// A chosen pill is filled with the brand's colour, as every chosen tab is.
// The colour of a card would hide it in the Ask window, which is a card:
// the pill not chosen would then look like the chosen one.
func TestAChosenPillDoesNotLookLikeTheCardItIsOn(t *testing.T) {
	css, err := os.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := regexp.MustCompile(`(?m)^\.segments \.tab\.on \{[^}]*\}`).Find(css)
	if rule == nil || !strings.Contains(string(rule), "background: var(--accent-soft)") {
		t.Errorf("the chosen pill: %s", rule)
	}
}

// A start button and its model picker are one split button: the picker is
// not a filled orange half glued to an outlined button, each look has its
// own picker, and a card on the board breaks a long word instead of running
// past its edge.
func TestASplitButtonHasOneLookAndBoardCardsBreakLongWords(t *testing.T) {
	css, err := os.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := func(sel string) string {
		return string(regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(sel) + ` \{[^}]*\}`).Find(css))
	}
	if r := rule(".pick-button.joined, .pick-button.joined.chosen"); !strings.Contains(r, "background: var(--surface)") || strings.Contains(r, "var(--clay)") {
		t.Errorf("the picker beside an outlined button: %s", r)
	}
	if r := rule(".joined > button"); !strings.Contains(r, "border-radius: 8px 0 0 8px") {
		t.Errorf("every joined button shares the border: %s", r)
	}
	for _, sel := range []string{".pick-button.joined.primary", ".pick-button.joined.quiet"} {
		if rule(sel) == "" {
			t.Errorf("no picker for %s", sel)
		}
	}
	if r := rule(".small-card .title, .small-card .key, .small-card .task-pulls"); !strings.Contains(r, "overflow-wrap: anywhere") {
		t.Errorf("a board card's long words: %s", r)
	}
	if r := rule(".column, .small-card .card-top > *, .small-card .task-pulls"); !strings.Contains(r, "min-width: 0") {
		t.Errorf("a board card's flex children: %s", r)
	}
}

// When the assistant changed the app's code, the chat that changes the app
// offers to apply it in one line above its input, and says how it went;
// the top of the page stays as it is. It needs node.
func TestTheChatThatChangesTheAppOffersToApplyIt(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/applying.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// The refresh button spins the moment it is pressed, and stops when the
// reading is over or the server refuses. It needs node.
func TestTheRefreshButtonSpinsAtOnce(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/refreshing.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
