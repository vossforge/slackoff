// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package web

import (
	"os/exec"
	"testing"
)

// One's own pull requests are shown by ticket on Home and the pull requests
// page, one for two tickets under the first with an "also". The check is
// in JavaScript; it needs node.
func TestMyPullRequestsAreGroupedByTicketOnHomeAndThePullRequestsPage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/byticket.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
