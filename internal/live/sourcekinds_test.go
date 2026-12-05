// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"testing"

	"github.com/vossforge/slackoff/internal/model"
)

// The form for a new source gives advice on a connector only when the
// agent has none that fits and answers.
func TestASourceKindKnowsWhenItsConnectorIsThere(t *testing.T) {
	kinds := func(p *model.AgentPlugs) map[string]model.AlertKind {
		s := &model.Setup{Plugs: p}
		setupKinds(s, "claude-code")
		out := map[string]model.AlertKind{}
		for _, k := range s.AlertKinds {
			out[k.ID] = k
		}
		return out
	}
	k := kinds(&model.AgentPlugs{List: []model.Plug{{Name: "claude.ai Slack", State: "connected", ClaudeAI: true}, {Name: "sentry", State: "sign-in"}}})
	if !k["chat"].Connected || k["chat"].Service != "Slack" {
		t.Errorf("chat with Slack connected: %+v", k["chat"])
	}
	if k["sentry"].Connected {
		t.Error("a Sentry connector that waits for a sign-in counts as there")
	}
	if k["datadog"].Connected || k["other"].Connected || k["other"].Service != "" {
		t.Errorf("datadog %+v, other %+v", k["datadog"], k["other"])
	}
	if k := kinds(nil); k["chat"].Connected {
		t.Error("connectors not listed yet count as there")
	}
}
