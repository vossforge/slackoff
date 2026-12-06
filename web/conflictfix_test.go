// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// With one's own data a conflicted pull request has "Fix the conflict", the
// fix is pushed by one button after a confirmation that names only the head
// branch, and a refused push is one line. The check is in JavaScript; it
// needs node.
func TestOwnConflictsHaveAFixAndAPushButton(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/conflictfix.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
