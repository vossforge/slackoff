// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// Files are grouped by folder, closed until opened, a lone chain of folders
// is one row, a search opens the folders of what it finds, the keys move,
// open and close, and a file's name opens it. The check is in JavaScript;
// it needs node.
func TestFilesAreATreeOfFolders(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/filetree.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
