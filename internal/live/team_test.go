// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/team"
)

// teamGitHub is the stand-in GitHub that can also read everyone's pull
// requests, and counts how often it was asked.
type teamGitHub struct {
	*fakeGitHub
	asked [][]string
	pulls []team.Pull
}

func (g *teamGitHub) TeamPulls(_ context.Context, _ string, repos []string, _ time.Time) ([]team.Pull, bool, error) {
	g.asked = append(g.asked, repos)
	return g.pulls, false, nil
}

func TestTheTeamViewReadsNothingWhileItIsOff(t *testing.T) {
	f := newLive(t)
	gh := &teamGitHub{fakeGitHub: f.gh, pulls: []team.Pull{
		{Ref: "example-org/shop#7", Title: "Faster cart", Author: "rosa-lin", Open: true, Created: f.clock.Add(-5 * 24 * time.Hour)},
		{Ref: "example-org/shop#6", Author: "rosa-lin", Merged: f.clock.Add(-2 * 24 * time.Hour)},
	}}
	f.Live.o.GitHub = gh
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "pick.set", Scope: "repo", ID: "example-org/shop", Mode: model.PickWorking}); err != nil {
		t.Fatal(err)
	}

	if f.Facts().Settings.Team.On {
		t.Fatal("the team view is on in a new app")
	}
	if _, ok := f.Team(); ok || len(gh.asked) != 0 {
		t.Fatalf("off, the team view answered or read GitHub %d times", len(gh.asked))
	}

	on := true
	if err := f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{TeamOn: &on}}); err != nil {
		t.Fatal(err)
	}
	got, ok := f.Team()
	if !ok || len(gh.asked) != 1 || !slices.Equal(gh.asked[0], []string{"example-org/shop"}) {
		t.Fatalf("on: %v, asked %v", ok, gh.asked)
	}
	if len(got.People) != 1 || got.People[0].Login != "rosa-lin" || got.People[0].Merged7 != 1 || len(got.People[0].Stuck) != 1 ||
		!slices.Equal(got.From, []string{"GitHub"}) {
		t.Errorf("%+v", got)
	}
	f.Team() // what was read a moment ago is shown again, not read again
	if len(gh.asked) != 1 {
		t.Errorf("read %d times", len(gh.asked))
	}
}
