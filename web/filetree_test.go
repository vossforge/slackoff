// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// The changed files are grouped by folder, a lone chain of folders is one
// row, a few files stay flat, and a file's name opens its diff. The check is
// in JavaScript; it needs node.
func TestTheChangedFilesAreATreeOfFolders(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/filetree.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
