// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// The picker's cards say one short line per thing that hides more, with
// its steps behind a toggle, and what a link lands on fades once instead
// of staying outlined. The check is in JavaScript; it needs node.
func TestThePickersCardsAreCalm(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/calm.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
