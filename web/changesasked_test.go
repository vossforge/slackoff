// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// A reviewer who asked for changes: Home quotes what, short, and the pull
// request page shows all of it as plain text. The check is
// in JavaScript; it needs node.
func TestWhatAReviewerAskedIsShownAsText(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/changesasked.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
