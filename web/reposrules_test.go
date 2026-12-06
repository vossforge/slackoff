// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// Without a folder of repositories the pages that need one say so calmly,
// and the first start asks for it; My rules sit next to the answer style.
// The check is in JavaScript; it needs node.
func TestAMissingFolderOfRepositoriesIsSaidWhereItIsNeeded(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/reposrules.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
