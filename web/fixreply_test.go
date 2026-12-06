// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// A drafted reply whose fix is not pushed goes out only with the push of
// that fix, on one click the owner confirms. The check is in JavaScript; it
// needs node.
func TestAReplyGoesOutWithItsFix(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/fixreply.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
