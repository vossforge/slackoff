// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// "Run checks again" shows only where checks failed, were cancelled or went
// stale; "Test it" asks the assistant to test a pull request and shows its
// report. The check is in JavaScript; it needs node.
func TestRunChecksAgainAndTestItOnThePage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/pulltest.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
