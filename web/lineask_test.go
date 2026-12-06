// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// The box under a line offers a comment for the code host and a question for
// the assistant, both with one's own data, and the answer stands under the
// line. The check is in JavaScript; it needs node.
func TestALineOffersAHostCommentAndAQuestionForTheAssistant(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/lineask.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
