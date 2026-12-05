// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// One's own Home is the test data's Home once something is read, with at
// most one short line when the owner must act; what works and what does not
// is listed in Settings. The check is in JavaScript; it needs node.
func TestOwnHomeIsTheDashboard(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/own.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
