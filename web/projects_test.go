// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// Projects with nothing in them are quiet, the hidden ones come back with Show,
// and a project page hides it and asks for its overview. It needs node.
func TestTheProjectsPageFoldsTheQuietAndTheHidden(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/projects.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
