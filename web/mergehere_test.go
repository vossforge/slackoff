// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// Every pull request the server calls mergeable has the Merge button on
// Home, in the lists and on the task page, and no other has it. The check is
// in JavaScript; it needs node.
func TestEveryReadyPullRequestHasTheMergeButtonWhereItIsShown(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/mergehere.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
