// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/host"
)

// What GitHub says keeps one of the owner's pull requests from merging is
// read with it: the token's rights in the repository and the merge state.
func TestGitHubSaysWhatKeepsAPullRequestFromMerging(t *testing.T) {
	for _, field := range []string{"mergeStateStatus", "viewerPermission", "mergeable"} {
		if !strings.Contains(pullsQuery, field) {
			t.Fatalf("the query does not ask for %s", field)
		}
	}
	pull := func(perm, state, mergeable, decision string) gqlPull {
		var n gqlPull
		n.Repository.Permission, n.MergeState, n.Mergeable, n.Decision = perm, state, mergeable, decision
		return n
	}
	cases := []struct {
		name string
		n    gqlPull
		ci   string
		want string
	}{
		{"clean", pull("WRITE", "CLEAN", "MERGEABLE", "APPROVED"), CheckOk, ""},
		{"failing checks no rule requires", pull("WRITE", "UNSTABLE", "MERGEABLE", "APPROVED"), CheckFail, ""},
		{"read only", pull("READ", "CLEAN", "MERGEABLE", "APPROVED"), CheckOk, host.HoldRights},
		{"triage only", pull("TRIAGE", "BLOCKED", "MERGEABLE", "APPROVED"), CheckOk, host.HoldRights},
		{"required checks still run", pull("ADMIN", "BLOCKED", "MERGEABLE", "APPROVED"), CheckRunning, host.HoldChecks},
		{"a review is missing: the decision says it", pull("WRITE", "BLOCKED", "MERGEABLE", "REVIEW_REQUIRED"), CheckOk, ""},
		{"another rule", pull("MAINTAIN", "BLOCKED", "MERGEABLE", "APPROVED"), CheckOk, host.HoldBlocked},
		{"behind", pull("WRITE", "BEHIND", "MERGEABLE", "APPROVED"), CheckOk, host.HoldBehind},
		{"not worked out yet", pull("WRITE", "UNKNOWN", "UNKNOWN", "APPROVED"), CheckOk, host.HoldPending},
		{"a conflict is said elsewhere", pull("WRITE", "DIRTY", "CONFLICTING", "APPROVED"), CheckOk, ""},
		{"a pull request of someone else's says nothing", pull("", "", "MERGEABLE", ""), CheckOk, ""},
	}
	for _, c := range cases {
		if got := hold(c.n, c.ci); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
