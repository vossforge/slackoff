// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// An error's row keeps its links in place however long its state, and the
// opened error offers a reply in the thread and a note of the owner's own.
// The check is in JavaScript; it needs node.
func TestAnErrorsRowKeepsItsLinksAndOffersAReplyAndANote(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/errorwords.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
