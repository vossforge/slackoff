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
