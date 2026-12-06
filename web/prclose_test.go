// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// One's own open pull request has a quiet Close that asks first, and the
// pull request page has its actions in one row under the title. The check is
// in JavaScript; it needs node.
func TestClosingAsksFirstAndThePullRequestActionsSitInOneRow(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/prclose.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
