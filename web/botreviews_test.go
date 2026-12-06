// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// A bot's approval is shown apart and quietly, never as a person's verdict.
func TestABotsApprovalShowsApartAndQuietly(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/botreviews.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
