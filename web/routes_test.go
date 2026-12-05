// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// Settings has four tabs with addresses of their own, and the old System
// page, the picker and Settings without a tab lead to the right one. The
// check is in JavaScript; it needs node.
func TestOldAddressesLeadToTheTabsOfSettings(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/routes.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
