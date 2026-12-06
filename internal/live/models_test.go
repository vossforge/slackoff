// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
)

const hardQuestion = "Why does the cart lose a cent across the codebase?"

// nearLimit has the account say Claude's window is almost used up.
func nearLimit(t *testing.T, f *fixture) {
	t.Helper()
	if err := f.o.Store.SetLimits("claude-code", []store.Limit{{Minutes: 300, Used: 95, Resets: f.clock.Add(time.Hour)}}, f.clock); err != nil {
		t.Fatal(err)
	}
}

// stepsSeen is an agent that reports a step and remembers what the owner
// was shown while it ran.
func stepsSeen(f *fixture, seen *[]string) answer {
	return func(_ context.Context, _ runner.Request, step func(string)) (runner.Result, error) {
		step("Reading cart.go")
		for _, a := range f.Facts().Assistant.Agents {
			*seen = append(*seen, a.Text)
		}
		return runner.Result{Answer: "Rounding.", Session: "s-1", Tokens: 100, Context: 1000}, nil
	}
}

func TestALookupKeepsTheDefaultAndAHardQuestionGetsFable(t *testing.T) {
	f, agent := talking(t)
	ask(t, f, action.Action{Text: "Where is the menu?"})
	ask(t, f, action.Action{Text: hardQuestion})
	got := agent.requests()
	if got[0].Model != "" || got[1].Model != "fable" {
		t.Errorf("a lookup got %q, a hard question %q", got[0].Model, got[1].Model)
	}
}

func TestAQuestionAskedAgainAfterAFailureGetsAStrongerModel(t *testing.T) {
	f, agent := talking(t)
	agent.answers = append(agent.answers, says(runner.Result{}, errors.New("the agent stopped")))
	if c := ask(t, f, action.Action{Text: "Where is the menu?"}); c.State != model.ConvError {
		t.Fatalf("the failed answer left %s", c.State)
	}
	ask(t, f, action.Action{Text: "Where is the menu?"})
	if got := agent.requests(); got[len(got)-1].Model != "fable" {
		t.Errorf("asked again after a failure with %q", got[len(got)-1].Model)
	}
}

func TestNearItsLimitAModelStepsDownOnceAndTheStepSaysSo(t *testing.T) {
	f, agent := talking(t)
	nearLimit(t, f)
	var seen []string
	agent.answers = append(agent.answers, stepsSeen(f, &seen))
	ask(t, f, action.Action{Text: hardQuestion})
	if got := agent.requests()[0]; got.Model != "sonnet" {
		t.Errorf("near the limit the question went to %q", got.Model)
	}
	if !contains(seen, "Reading cart.go · Sonnet, as Fable is near its limit") {
		t.Errorf("the step line: %q", seen)
	}
}

func TestTheOwnersModelIsKeptNearTheLimitAndWhenTheAccountLacksIt(t *testing.T) {
	f, agent := talking(t)
	nearLimit(t, f)
	var seen []string
	agent.answers = append(agent.answers, stepsSeen(f, &seen))
	ask(t, f, action.Action{Text: hardQuestion, Model: "fable"})
	if got := agent.requests()[0]; got.Model != "fable" {
		t.Errorf("the owner's model became %q", got.Model)
	}
	if !contains(seen, "Reading cart.go") {
		t.Errorf("the owner's choice was explained: %q", seen)
	}

	// A model the owner named is not swapped for another behind their back.
	agent.answers = append(agent.answers, says(runner.Result{}, fmt.Errorf("%w: opus", runner.ErrNoModel)))
	ask(t, f, action.Action{Text: "Two.", Model: "opus"})
	for _, r := range agent.requests()[1:] {
		if r.Model != "opus" {
			t.Errorf("after the account turned the owner's model down: %q", models(agent.requests()))
		}
	}
}

func TestAModelTheAccountLacksIsTriedOneTierLowerAndNotAgain(t *testing.T) {
	f, agent := talking(t)
	agent.answers = append(agent.answers, says(runner.Result{}, fmt.Errorf("%w: fable", runner.ErrNoModel)))
	if c := ask(t, f, action.Action{Text: hardQuestion}); c.State != model.ConvDone {
		t.Errorf("the answer after the lower model: %s", c.State)
	}
	ask(t, f, action.Action{Text: "Explain the rounding once more."})
	got := agent.requests()
	if len(got) != 3 || got[0].Model != "fable" || got[1].Model != "sonnet" || got[2].Model != "sonnet" {
		t.Errorf("the models asked for: %+v", models(got))
	}
}

func TestALargeTaskIsBuiltByFable(t *testing.T) {
	f, agent, _ := working(t)
	agent.answers = append(agent.answers, said(thePlan))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})
	var plan strings.Builder
	for i := range 10 {
		fmt.Fprintf(&plan, "%d. Round in internal/tax/part%d.go\n", i+1, i)
	}
	do(t, f, action.Action{Type: "task.plan", Task: taskKey, Text: plan.String()})
	agent.answers = append(agent.answers, commits(t, "round half up", built), said(minor), said(describe))
	do(t, f, action.Action{Type: "task.build", Task: taskKey})
	if build := agent.requests()[1]; build.Access != runner.Write || build.Model != "fable" || build.Effort != "high" {
		t.Errorf("a plan over ten files was built with %q at %q", build.Model, build.Effort)
	}
}

func contains(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}

func models(rs []runner.Request) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Model)
	}
	return out
}

const answerInRussian = "Answer the owner in Russian.)"

func TestEveryAgentIsToldToKeepTheOwnersLanguage(t *testing.T) {
	f, agent := talking(t)
	f.found[1].Installed = true
	ask(t, f, action.Action{Text: "Где меню?"})
	ask(t, f, action.Action{Text: "А цены?", Model: "codex"})
	f.mu.Lock()
	f.engines = append(f.engines, agents.Found{ID: "gemini", Name: "Gemini", Command: "gemini", Installed: true, ReadsOnly: true})
	f.mu.Unlock()
	ask(t, f, action.Action{Text: "А скидки?", Model: "gemini"})
	got := agent.requests()
	if len(got) != 3 || got[1].Engine != "codex" || got[2].Engine != "gemini" {
		t.Fatalf("the requests: %d", len(got))
	}
	for _, r := range got {
		if !strings.Contains(r.Rules, "the language of the owner's latest own message") {
			t.Errorf("%s was not given the language rule", r.Engine)
		}
		if !strings.HasSuffix(r.Prompt, answerInRussian) || r.Language != "Russian" {
			t.Errorf("%s was asked: %q (%q)", r.Engine, r.Prompt, r.Language)
		}
	}

	// In English, nothing is added: the rule alone holds.
	ask(t, f, action.Action{Text: "Where is the menu?"})
	if r := agent.requests()[3]; strings.Contains(r.Prompt, "Answer the owner in") || r.Language != "" {
		t.Errorf("an English question: %q", r.Prompt)
	}
}

func TestTheAppsOwnFollowUpCarriesTheOwnersLanguage(t *testing.T) {
	f, agent, _ := working(t)
	agent.answers = append(agent.answers, said(thePlan), said("Да, и возвраты тоже."))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})
	if r := agent.requests()[0]; strings.Contains(r.Prompt, "Answer the owner in") {
		t.Errorf("an English task was asked for another language: %q", r.Prompt)
	}
	do(t, f, action.Action{Type: "task.message", Task: taskKey, Text: "А возвраты?"})
	agent.answers = append(agent.answers, commits(t, "round half up", built), said(minor), said(describe))
	do(t, f, action.Action{Type: "task.build", Task: taskKey})
	build := agent.requests()[2]
	if build.Access != runner.Write || !strings.Contains(build.Prompt, "The owner agreed with this plan") || !strings.HasSuffix(build.Prompt, answerInRussian) {
		t.Errorf("the build after a Russian message: %q", build.Prompt)
	}
}

func TestAQuestionAboutARepositoryMayReadItsHistory(t *testing.T) {
	f, agent, _ := working(t)
	ask(t, f, action.Action{Scope: "project:shop", Text: "Why did Home become a list?"})
	ask(t, f, action.Action{Text: "Where is the menu?"}) // the general chat's folder is no repository
	got := agent.requests()
	if !slices.Equal(got[0].Commands, runner.GitReads) || got[0].Access != runner.ReadOnly {
		t.Errorf("a question about the repository may run %q", got[0].Commands)
	}
	if len(got[1].Commands) != 0 {
		t.Errorf("a question outside a repository may run %q", got[1].Commands)
	}
	if !strings.Contains(got[0].Rules, "check first and then answer") {
		t.Error("the agent is not told to look before it answers")
	}
}
