// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/model"
)

// "Ready to merge" is said only when the app can merge it: what the code host
// says holds it back is said instead, in a few words, and Mergeable, which
// the Merge button and the merge itself go by, agrees with the line.
func TestReadyToMergeIsSaidOnlyWhenTheAppCanMergeIt(t *testing.T) {
	hold := func(h string) func(*model.PullRequest) {
		return func(p *model.PullRequest) { p.Hold = h; p.Host = "GitHub"; p.Yours = true }
	}
	free := func(p *model.PullRequest) { p.Review = "none" }
	cases := []struct {
		name string
		pr   model.PullRequest
		turn Turn
		text string
	}{
		{"nothing holds it", pr("a", model.PRApproved, hold("")), Mine, "Approved; ready to merge"},
		{"the token may not merge", pr("a", model.PRApproved, hold("rights")), Mine, "Approved; your token can't merge here"},
		{"required checks", pr("a", model.PRApproved, hold("checks"), ci(model.CIRunning)), Colleagues, "Approved; waiting for required checks"},
		{"behind its base", pr("a", model.PRApproved, hold("behind")), Mine, "Approved; it must be brought up to date with main first"},
		{"the branch's rules", pr("a", model.PRApproved, hold("blocked")), Mine, "Approved; the branch's rules block merging it"},
		{"not worked out yet", pr("a", model.PRApproved, hold("pending")), Colleagues, "Approved; waiting for GitHub to check whether it can merge"},
		{"no review needed, the token may not merge", pr("a", model.PRPublished, hold("rights"), free), Mine, "No review is needed; your token can't merge here"},
		{"no review needed, nothing holds it", pr("a", model.PRPublished, hold(""), free), Mine, "No review is needed; ready to merge"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.pr.Number, c.pr.Base = 7, "main"
			f := &model.Facts{People: people(), PullRequests: []model.PullRequest{c.pr}}
			v := NewIndex(f, now).PR(&f.PullRequests[0])
			if v.Turn != c.turn || v.Text != c.text {
				t.Fatalf("%q %q, want %q %q", v.Turn, v.Text, c.turn, c.text)
			}
			ready := strings.Contains(v.Text, "ready to merge")
			if v.Mergeable != ready {
				t.Fatalf("mergeable %v, but the line says %q", v.Mergeable, v.Text)
			}
			if !ready && (v.MergeBlock == "" || v.Group == "merge") {
				t.Fatalf("held: block %q, group %q", v.MergeBlock, v.Group)
			}
			d := Derive(f, now)
			if held := len(d.Home.Merges) == 0 && !ready; ready && d.PRs["a"].Group != "merge" || held && d.PRs["a"].Group == "merge" {
				t.Fatalf("group %q", d.PRs["a"].Group)
			}
		})
	}
}
