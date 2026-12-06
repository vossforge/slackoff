// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
)

// spend counts what a run cost: in all, by model, and how full the
// agent's plan is now where it said so. It also keeps the names of the
// connector tools the run said the agent has.
func (l *Live) spend(engine string, res runner.Result) {
	l.learnTools(engine, res)
	day := l.today()
	_ = l.o.Store.AddSpent(day, engine, res.Tokens)
	for _, m := range res.Models {
		_ = l.o.Store.AddModelSpent(day, engine, m.Model, m.Input, m.Output, m.Cache)
	}
	if len(res.Limits) > 0 {
		limits := make([]store.Limit, 0, len(res.Limits))
		for _, x := range res.Limits {
			limits = append(limits, store.Limit{Minutes: x.Minutes, Scope: x.Scope, Used: x.Used, Resets: x.Resets})
		}
		_ = l.o.Store.SetLimits(engine, limits, l.o.Now())
	}
}

// usage is the card of what the agents cost and how much of their plans
// is left. It names models and windows only, never an account.
func (l *Live) usage(engines []model.EngineInfo) model.Usage {
	now := l.o.Now()
	today, first := now.Format("2006-01-02"), now.AddDate(0, 0, -6).Format("2006-01-02")
	u := model.Usage{Models: []model.ModelSpent{}, Limits: []model.UsageLimit{}, Quiet: []string{}}
	u.Today, _ = l.o.Store.Spent(today)
	u.Week, _ = l.o.Store.SpentBetween(first, today)

	name := map[string]string{}
	for _, e := range engines {
		name[e.ID] = e.Name
	}
	nameOf := func(id string) string {
		if n := name[id]; n != "" {
			return n
		}
		return id
	}
	spent, _ := l.o.Store.ModelsSpent(first, today)
	for _, m := range spent {
		u.Models = append(u.Models, model.ModelSpent{Engine: nameOf(m.Engine), Model: modelName(m.Model),
			Today: model.Tokens{Input: m.TodayIn, Output: m.TodayOut, Cache: m.TodayCache},
			Week:  model.Tokens{Input: m.Input, Output: m.Output, Cache: m.Cache}})
	}

	said := map[string]bool{}
	limits, _ := l.o.Store.Limits()
	for _, x := range limits {
		said[x.Engine] = true
		ul := model.UsageLimit{Engine: nameOf(x.Engine), Name: windowName(x.Minutes, x.Scope), Used: int(x.Used + 0.5)}
		if ul.Used > 100 {
			ul.Used = 100
		}
		switch {
		case !x.Resets.IsZero() && !x.Resets.After(now):
			ul.Used = 0 // the window started again since the agent last said
		case !x.Resets.IsZero():
			r := x.Resets
			ul.Resets = &r
		}
		u.Limits = append(u.Limits, ul)
	}
	for _, e := range engines {
		if !e.Installed || e.Signed == agents.SignedNone || said[e.ID] {
			continue
		}
		u.Quiet = append(u.Quiet, quietLine(e))
	}
	return u
}

// quietLine says in one line why an agent shows no limits.
func quietLine(e model.EngineInfo) string {
	switch {
	case e.Signed == agents.SignedOther || e.KeySaved:
		return e.Name + ": pay as you go, no plan limit."
	case e.ID == "claude-code" || e.ID == "codex":
		return e.Name + " has not said how full its plan is yet. It does after its next answer."
	}
	return e.Name + " does not report its limits."
}

// windowName names a window of a plan the way the card shows it.
func windowName(minutes int, scope string) string {
	var n string
	switch {
	case minutes == 10080:
		n = "Week"
	case minutes == 1440:
		n = "Day"
	case minutes%60 == 0:
		n = fmt.Sprintf("%d-hour window", minutes/60)
	default:
		n = fmt.Sprintf("%d-minute window", minutes)
	}
	if scope != "" {
		n += ", " + scope
	}
	return n
}

var claudeModel = regexp.MustCompile(`^claude-(fable|opus|sonnet|haiku)-(\d+)(?:-(\d{1,2}))?(?:-\d{8})?(\[1m\])?$`)

// modelName shortens Claude's model names: "claude-opus-4-7" is "Opus 4.7".
// Other agents' names are shown as they give them.
func modelName(m string) string {
	if p := claudeModel.FindStringSubmatch(m); p != nil {
		n := strings.ToUpper(p[1][:1]) + p[1][1:] + " " + p[2]
		if p[3] != "" {
			n += "." + p[3]
		}
		return n
	}
	return m
}
