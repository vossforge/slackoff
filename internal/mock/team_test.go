// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
)

func TestTheDemoShowsATeam(t *testing.T) {
	h := newHarness(t, "")
	if !h.Facts().Settings.Team.On {
		t.Fatal("the demo starts with the team view off")
	}
	tm, ok := h.Team()
	if !ok {
		t.Fatal("the demo has no team view")
	}
	if len(tm.People) < 4 {
		t.Errorf("only %d people in the demo team", len(tm.People))
	}
	var stuck, reviews, blocked, failing, busy int
	for _, p := range tm.People {
		if p.Name == "" {
			t.Errorf("%s has no name", p.Login)
		}
		if len(p.Now) > 0 {
			busy++
		}
		for _, s := range p.Stuck {
			stuck++
			switch {
			case s.Kind == model.TeamReview:
				reviews++
			case strings.HasPrefix(s.Why, "blocked"):
				blocked++
			case s.Why == "checks fail":
				failing++
			}
		}
	}
	if busy < 4 || stuck < 5 || reviews < 2 || blocked == 0 || failing == 0 {
		t.Errorf("the demo team is thin: %d busy, %d stuck, %d reviews waiting, %d blocked, %d failing", busy, stuck, reviews, blocked, failing)
	}
}

func TestTheDemoTeamStaysOffOnceTurnedOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	h := newHarness(t, path)
	off := false
	h.mustDo(action.Action{Type: "settings.update", Settings: &action.SettingsPatch{TeamOn: &off}})
	if _, ok := h.Team(); ok {
		t.Fatal("turned off, the team view is still shown")
	}
	if h = newHarness(t, path); h.Facts().Settings.Team.On {
		t.Fatal("turned off, the team view came back on a restart")
	}
	h.mustDo(action.Action{Type: "demo.reset"})
	if !h.Facts().Settings.Team.On {
		t.Error("a reset demo has the team view off")
	}
}

func TestAnOlderDemoTurnsTheTeamOnOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	h := newHarness(t, path)
	off := false
	h.mustDo(action.Action{Type: "settings.update", Settings: &action.SettingsPatch{TeamOn: &off}})

	// a state saved before the demo showed the team has no mark of it
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if _, ok := saved["teamShown"]; !ok {
		t.Fatal("the saved state does not keep teamShown")
	}
	delete(saved, "teamShown")
	data, _ = json.Marshal(saved)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if h = newHarness(t, path); !h.Facts().Settings.Team.On {
		t.Fatal("an older demo state keeps the team view off")
	}
	h.mustDo(action.Action{Type: "settings.update", Settings: &action.SettingsPatch{TeamOn: &off}})
	if h = newHarness(t, path); h.Facts().Settings.Team.On {
		t.Error("turned off after the upgrade, the team view came back")
	}
}
