// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package youtrack_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/youtrack"
	"github.com/vossforge/slackoff/internal/youtrack/youtracktest"
)

// In a YouTrack kept alone the owner writes the issues and assigns most to
// nobody: an issue the owner wrote that no user field gives to anyone else
// is the owner's, with its parent and its subtasks.
func TestTheIssuesTheOwnerWroteForNobodyAreTheOwners(t *testing.T) {
	y := youtracktest.Home("example-user").Start(t)
	got, _, err := youtrack.Client{Base: y.URL}.Issues(context.Background(), y.Token, "example-user", []string{"HOME", "WORK"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	byID := map[string]youtrack.Issue{}
	for _, i := range got {
		ids = append(ids, i.ID)
		byID[i.ID] = i
	}
	slices.Sort(ids)
	want := []string{"HOME-1", "HOME-11", "HOME-2", "HOME-3", "HOME-5", "HOME-6", "HOME-7", "HOME-8", "WORK-1"}
	if !slices.Equal(ids, want) {
		t.Fatalf("read %v; want %v (a friend's, one a friend wrote and the resolved ones left out)", ids, want)
	}
	if p := byID["HOME-1"]; len(p.Subtasks) != 5 || p.State != "In Progress" || p.Assignee != "" || p.Parent != nil {
		t.Errorf("the parent = %+v", p)
	}
	if s := byID["HOME-7"]; s.Parent == nil || s.Parent.ID != "HOME-3" || s.State != "To Verify" {
		t.Errorf("the subtask of a subtask = %+v", s)
	}
	if s := byID["HOME-11"]; s.Parent == nil || s.Parent.Summary != "Clear the attic" {
		t.Errorf("the owner's subtask of a friend's issue = %+v", s)
	}
	// the owner's own projects are proposed in the picker, the one with
	// nothing of the owner's is not
	in, err := youtrack.Client{Base: y.URL}.Involvement(context.Background(), y.Token, "example-user", time.UnixMilli(0))
	if err != nil {
		t.Fatal(err)
	}
	if in["HOME"].Tasks != 8 || in["WORK"].Tasks != 1 || in["OLD"].Tasks != 0 {
		t.Errorf("involvement = %+v", in)
	}
}
