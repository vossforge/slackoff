// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// Home lays its cards into as many columns as fit: an empty group gives
// its room away and a long one flows on into the free columns, in order.
// The check is in JavaScript; it needs node.
func TestHomeSpreadsOverTheFreeColumns(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/columns.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
