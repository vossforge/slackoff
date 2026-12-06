// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/playbook"
)

// The owner's standing rules go along with every kind of work, next to the
// answer style and never in its place; a read of the tracker or the chat
// answers data for the app and goes without them.
func TestTheOwnersRulesGoWithEveryKindOfWork(t *testing.T) {
	f, agent := talking(t)
	const mine = "Never touch the generated files in api/gen."
	if rules, _, _ := f.rulesFor(playbook.Task, ""); strings.Contains(rules, "# The owner's rules") {
		t.Error("rules the owner never wrote went along")
	}
	patch, err := action.ParseSettings([]byte(`{"settings":{"answerStyle":"Short.","myRules":"  ` + mine + `\n"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.do(t, action.Action{Type: "settings.update", Settings: patch}); err != nil {
		t.Fatal(err)
	}
	if got := f.Facts().Settings.MyRules; got != mine {
		t.Errorf("the rules were kept as %q", got)
	}
	for _, kind := range playbook.Kinds() {
		rules, _, err := f.rulesFor(kind, "")
		if err != nil {
			t.Fatal(err)
		}
		has := strings.Count(rules, mine) == 1 && strings.Contains(rules, "# The owner's rules")
		if has != (kind != playbook.Connector) {
			t.Errorf("%s: the owner's rules went along: %v", kind, has)
		}
	}
	ask(t, f, action.Action{Text: "What changed?"})
	req := agent.requests()[0]
	if !strings.Contains(req.Rules, mine) || !strings.Contains(req.Rules, "Short.") || strings.Index(req.Rules, "Never push") > strings.Index(req.Rules, mine) {
		t.Errorf("a question's rules: %q", req.Rules)
	}
	if _, err := action.ParseSettings([]byte(`{"settings":{"myRules":"` + strings.Repeat("x", action.MaxMyRules+1) + `"}}`)); err == nil {
		t.Error("rules over the limit were taken")
	}
}
