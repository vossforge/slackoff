// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// Every way to a review opens it, though a review's id is a pull request's
// name with a slash and a #; each pull request has a small way to its code
// host; and a review that went away leaves no dead end. It needs node.
func TestEveryWayToAReviewOpensIt(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/reviews.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
