// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package model

import (
	"slices"
	"strings"
	"testing"
)

func TestAProjectOfTheDocumentsIsTheTrackersWhereItIsTheSame(t *testing.T) {
	f := Facts{
		Projects: []Project{
			{ID: "BIKE", Name: "Bike shop", From: []string{FromTracker}},
			{ID: "home-1", Name: "Move to the new flat", Focus: "Be out by March", From: []string{FromTracker}},
			{ID: "gift-cards", Name: "Something else", From: []string{FromTracker}},
		},
		Tasks: []Task{{Key: "HOME-2", Project: "home-1"}, {Key: "HOME-3", Project: "home-1"}, {Key: "BIKE-1", Project: "BIKE"}},
	}
	MergeKnown(&f, []KnownProject{
		{Name: "bike  shop", Goal: "Fix bikes for the street"},                                         // by its name
		{Name: "Moving", Goal: "A bigger flat", Tickets: []string{"home-2", "HOME-3", "BIKE-1"}},       // by most of its tickets
		{Name: "Gift cards", Goal: "Sell gift cards"},                                                  // its address is taken
		{Name: "Ремонт кухни", Goal: "Новая кухня", People: []string{"Nell Hart"}, File: "kitchen.md"}, // in other letters
		{Name: "Bike Shop", Goal: "Told twice"},                                                        // once more
		{Name: "  "},                                                                                   // no name
	})
	if len(f.Projects) != 4 {
		t.Fatalf("%d projects: %+v", len(f.Projects), f.Projects)
	}
	bike, home := f.Projects[0], f.Projects[1]
	if bike.Name != "Bike shop" || bike.Focus != "Fix bikes for the street" || !slices.Equal(bike.From, []string{FromTracker, FromDocument}) || bike.Known.Goal != "Fix bikes for the street" {
		t.Errorf("by name: %+v", bike)
	}
	if home.Name != "Move to the new flat" || home.Focus != "Be out by March" || home.Known == nil || home.Known.Name != "Moving" || len(home.From) != 2 {
		t.Errorf("by tickets: %+v", home)
	}
	if g := f.Projects[2]; g.Name != "Something else" || g.Focus != "Sell gift cards" || len(g.From) != 2 {
		t.Errorf("by key: %+v", g)
	}
	if k := f.Projects[3]; k.DecisionsThisWeek == nil || k.Notes == nil || !slices.Equal(k.From, []string{FromDocument}) || !strings.HasPrefix(k.ID, "doc-") || len(k.ID) != 12 || k.Name != "Ремонт кухни" || k.Known.Tickets == nil || k.Known.People[0] != "Nell Hart" {
		t.Errorf("in other letters: %+v", k)
	}
	// the same again changes nothing
	before := len(f.Projects)
	MergeKnown(&f, []KnownProject{{Name: "Ремонт кухни"}, {Name: "Gift cards"}})
	if len(f.Projects) != before {
		t.Errorf("merged twice: %+v", f.Projects)
	}
	// a name whose address another project has gets one of its own
	f.Projects = append(f.Projects, Project{ID: "caf", Name: "Canteen"})
	MergeKnown(&f, []KnownProject{{Name: "Café"}})
	if c := f.Projects[len(f.Projects)-1]; c.ID != "doc-caf" || c.Name != "Café" {
		t.Errorf("an address taken: %+v", c)
	}
	if len(f.Projects) != before+2 {
		t.Errorf("after an address taken: %+v", f.Projects)
	}
}
