// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// A chat message opens to the conversation around it, shown as text, with
// a quiet line while it is read and Try again when the read fails. The check
// is in JavaScript; it needs node.
func TestAChatMessageOpensToItsConversation(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/chatcontext.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
