// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package gitlab

import (
	"encoding/json"
	"testing"

	"github.com/vossforge/slackoff/internal/host"
)

// What GitLab says keeps a merge request from merging: the token's rights,
// then its detailed merge status, or the older merge status alone.
func TestGitLabSaysWhatKeepsAMergeRequestFromMerging(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"mergeable", `{"detailed_merge_status":"mergeable","user":{"can_merge":true}}`, ""},
		{"the token may not merge", `{"detailed_merge_status":"mergeable","user":{"can_merge":false}}`, host.HoldRights},
		{"the pipeline must pass", `{"detailed_merge_status":"ci_still_running"}`, host.HoldChecks},
		{"a rebase first", `{"detailed_merge_status":"need_rebase"}`, host.HoldBehind},
		{"unresolved threads", `{"detailed_merge_status":"discussions_not_resolved"}`, host.HoldBlocked},
		{"still checking", `{"detailed_merge_status":"checking"}`, host.HoldPending},
		{"an older GitLab still checking", `{"merge_status":"unchecked"}`, host.HoldPending},
		{"not approved: the review state says it", `{"detailed_merge_status":"not_approved"}`, ""},
		{"a conflict is said elsewhere", `{"detailed_merge_status":"conflict"}`, ""},
	}
	for _, c := range cases {
		var m mergeRequest
		if err := json.Unmarshal([]byte(c.body), &m); err != nil {
			t.Fatal(err)
		}
		if got := m.pull().Hold; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
