// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package playbook

import (
	"strings"
	"testing"
)

var anyAccount = Account{}

func TestABuildIsChosenByItsSize(t *testing.T) {
	small := Signs{Text: "Fix the date on the invoice page", Plan: "1. Change web/invoice.js to show the local date.\n2. Add a test."}
	if c, note := Choose(claudeCode, Build, small, Choice{}, anyAccount); c != (Choice{"sonnet", "medium"}) || note != "" {
		t.Errorf("a small fix: %+v %q", c, note)
	}
	var plan strings.Builder
	for _, f := range []string{"a.go", "b.go", "c.go", "d.go", "e.go", "f.go", "g.go", "h.go"} {
		plan.WriteString("Change internal/" + f + "\n")
	}
	for name, s := range map[string]Signs{
		"many files":  {Text: "Show the date", Plan: plan.String()},
		"a long plan": {Text: "Show the date", Plan: strings.Repeat("a step\n", longPlan)},
		"a migration": {Text: "Migrate the orders table to the new schema"},
		"auth":        {Text: "Let people sign in with SSO", Plan: "Add an OAuth callback"},
		"told so":     {Text: "Show the date", Files: 12},
	} {
		if c := Adapt(claudeCode, Build, s); c != (Choice{"fable", "high"}) {
			t.Errorf("%s: %+v", name, c)
		}
	}
	// "author" is not "auth"
	if c := Adapt(claudeCode, Build, Signs{Text: "Show the author of a note"}); c.Model != "sonnet" {
		t.Errorf("a word that only starts like a risky one: %+v", c)
	}
	// Codex stays on effort
	if c := Adapt(codex, Build, Signs{Text: "Migrate the database"}); c != (Choice{Effort: "high"}) {
		t.Errorf("a large change on Codex: %+v", c)
	}
	if c := Adapt(codex, Build, small); c != (Choice{Effort: "medium"}) {
		t.Errorf("a small change on Codex: %+v", c)
	}
}

func TestATrivialTaskIsPlannedBySonnet(t *testing.T) {
	if c := Adapt(claudeCode, Plan, Signs{Text: "Fix the typo in the footer"}); c != (Choice{"sonnet", "high"}) {
		t.Errorf("a typo: %+v", c)
	}
	for _, s := range []Signs{
		{Text: "Let people pay with a saved card"},
		{Text: "Fix the typo in the login form"}, // small words, risky place
		{Text: "Fix the typo", Failed: true},
	} {
		if c := Adapt(claudeCode, Plan, s); c != (Choice{"fable", "high"}) {
			t.Errorf("%+v: %+v", s, c)
		}
	}
}

func TestAHardQuestionGetsAStrongerModel(t *testing.T) {
	if c := Adapt(claudeCode, Question, Signs{Text: "Which branch is T-4 on?"}); c != (Choice{}) {
		t.Errorf("a lookup: %+v", c)
	}
	if c := Adapt(claudeCode, Question, Signs{Text: "Why does the sync stop after a restart?"}); c.Model != "fable" {
		t.Errorf("a question that needs reasoning: %+v", c)
	}
	if c := Adapt(codex, Question, Signs{Text: "Explain how the queue works"}); c != (Choice{Effort: "high"}) {
		t.Errorf("on Codex: %+v", c)
	}
}

func TestBulkWorkStaysSmallUnlessLong(t *testing.T) {
	if c := Adapt(claudeCode, Bulk, Signs{}); c != (Choice{"haiku", "low"}) {
		t.Errorf("bulk: %+v", c)
	}
	if c := Adapt(claudeCode, Bulk, Signs{Long: true}); c.Model != "sonnet" {
		t.Errorf("a long summary: %+v", c)
	}
}

func TestAFailedRunIsTriedWithAStrongerModel(t *testing.T) {
	s := Signs{Text: "Fix the date on the invoice page"}
	if c := Adapt(claudeCode, Build, s); c.Model != "sonnet" {
		t.Fatalf("before: %+v", c)
	}
	s.Failed = true
	if c, _ := Choose(claudeCode, Build, s, Choice{}, anyAccount); c != (Choice{"fable", "high"}) {
		t.Errorf("after a failed run: %+v", c)
	}
	if c := Adapt(claudeCode, Bulk, Signs{Failed: true}); c.Model != "sonnet" {
		t.Errorf("bulk after a failed run: %+v", c)
	}
}

func TestAModelNearItsLimitStepsDownOnce(t *testing.T) {
	full := func(m string) float64 {
		if m == "fable" || m == "sonnet" {
			return 95
		}
		return 10
	}
	big := Signs{Text: "Migrate the orders table"}
	c, note := Choose(claudeCode, Build, big, Choice{}, Account{Used: full})
	if c != (Choice{"sonnet", "high"}) { // one tier, even though Sonnet is near its limit too
		t.Errorf("near the limit: %+v", c)
	}
	if note != "Sonnet, as Fable is near its limit" {
		t.Errorf("note %q", note)
	}
	if c, note := Choose(claudeCode, Build, big, Choice{}, Account{Used: func(string) float64 { return 89 }}); c.Model != "fable" || note != "" {
		t.Errorf("not near yet: %+v %q", c, note)
	}
	// the smallest model has nowhere lower to go
	if c, note := Choose(claudeCode, Bulk, Signs{}, Choice{}, Account{Used: func(string) float64 { return 99 }}); c.Model != "haiku" || note != "" {
		t.Errorf("haiku near its limit: %+v %q", c, note)
	}
}

func TestAModelTheAccountLacksIsNotAskedFor(t *testing.T) {
	lacks := func(m string) bool { return m == "fable" }
	c, note := Choose(claudeCode, Plan, Signs{Text: "Let people pay with a saved card"}, Choice{}, Account{Lacks: lacks})
	if c.Model != "sonnet" || note != "Sonnet, as Fable is not on this account" {
		t.Errorf("without Fable: %+v %q", c, note)
	}
	none := func(string) bool { return true }
	if c, _ := Choose(claudeCode, Plan, Signs{}, Choice{}, Account{Lacks: none}); c.Model != "" || c.Effort != "high" {
		t.Errorf("with none of the tiers: %+v", c)
	}
}

func TestTheOwnersChoiceIsNeverChanged(t *testing.T) {
	full := Account{Used: func(string) float64 { return 100 }, Lacks: func(m string) bool { return m == "opus" }}
	c, note := Choose(claudeCode, Build, Signs{Text: "Migrate the database"}, Choice{Model: "fable"}, full)
	if c.Model != "fable" || note != "" {
		t.Errorf("near the limit, the owner's Fable: %+v %q", c, note)
	}
	if c, _ := Choose(claudeCode, Build, Signs{Text: "Migrate the database"}, Choice{Model: "haiku"}, anyAccount); c.Model != "haiku" {
		t.Errorf("the owner's smaller model was raised: %+v", c)
	}
	if c, _ := Choose(claudeCode, Build, Signs{}, Choice{Effort: "low"}, anyAccount); c != (Choice{"sonnet", "low"}) {
		t.Errorf("the owner's effort: %+v", c)
	}
}

func TestTheModelsAreShownCalmly(t *testing.T) {
	want := map[Job]string{
		Plan:     "Fable, Sonnet for small fixes",
		Build:    "Sonnet, Fable for large changes",
		Review:   "Codex, which did not write the change",
		Bulk:     "Haiku, Sonnet for long ones",
		Words:    "the agent's default",
		Question: "the agent's default, Fable for harder ones",
		Change:   "Fable",
	}
	for _, u := range Uses(claudeCode, false) {
		if u.Model != want[u.Job] {
			t.Errorf("%s: %q, want %q", u.Job, u.Model, want[u.Job])
		}
	}
	for _, u := range Uses(codex, false) {
		if strings.ContainsAny(u.Model, "FSH") && u.Job != Review {
			t.Errorf("Codex names a Claude model for %s: %q", u.Job, u.Model)
		}
	}
	if u := Uses(codex, false)[1]; u.Model != "medium effort, high effort for large changes" {
		t.Errorf("Codex build: %q", u.Model)
	}
}

func TestRussianSignsChooseTheModel(t *testing.T) {
	for _, text := range []string{
		"Сделай миграцию таблицы заказов на новую схему",
		"Добавь вход через гугл с авторизацией по токену",
		"Перепиши модуль оплаты",
	} {
		if c := Adapt(claudeCode, Build, Signs{Text: text}); c != (Choice{"fable", "high"}) {
			t.Errorf("%q: %+v", text, c)
		}
	}
	if c := Adapt(claudeCode, Build, Signs{Text: "Покажи дату на странице счёта"}); c != (Choice{"sonnet", "medium"}) {
		t.Errorf("a small change in Russian: %+v", c)
	}
	if c := Adapt(claudeCode, Plan, Signs{Text: "Исправь опечатку в подвале"}); c != (Choice{"sonnet", "high"}) {
		t.Errorf("a typo in Russian: %+v", c)
	}
	if c := Adapt(claudeCode, Question, Signs{Text: "Почему вкладка не загружает таблицу?"}); c.Model != "fable" {
		t.Errorf("a hard question in Russian: %+v", c)
	}
	if c := Adapt(claudeCode, Question, Signs{Text: "Какая версия стоит?"}); c.Model != "" {
		t.Errorf("a lookup in Russian: %+v", c)
	}
}

func TestAChangeToTheAppGetsTheStrongestModel(t *testing.T) {
	if c := Adapt(claudeCode, Change, Signs{Text: "Добавь парсинг гугл-таблиц во вкладку"}); c != (Choice{"fable", "high"}) {
		t.Errorf("Claude Code: %+v", c)
	}
	if c := Adapt(codex, Change, Signs{Text: "Add a column"}); c != (Choice{Effort: "high"}) {
		t.Errorf("Codex: %+v", c)
	}
}

func TestAskingAgainCountsAsAFailure(t *testing.T) {
	first := "Добавь во вкладку Финансы парсинг гугл таблицы по ссылке"
	if AskedAgain(first, nil, "") {
		t.Error("the first message of a conversation")
	}
	if !AskedAgain("Я же просила: добавь парсинг гугл таблиц во вкладку финансы", []string{first}, "Started in the background.") {
		t.Error("the same request again, in other endings")
	}
	if AskedAgain("Теперь поменяй цвет кнопки на синий", []string{first}, "Готово: вкладка читает таблицу. Press Apply.") {
		t.Error("a new request after a result")
	}
	for _, since := range []string{
		"Sign-in needed: the app's settings endpoint only accepts the change from a signed-in owner.",
		"Not done in the background: Google Sheets. The assistant could not finish: exit 1.",
		"К сожалению, не удалось подключиться к таблице.",
	} {
		if !AskedAgain("ну и?", []string{first}, since) {
			t.Errorf("after %q", since)
		}
	}
	if c := Adapt(claudeCode, Build, Signs{Text: "ну и?", Failed: AskedAgain("ну и?", []string{first}, "Не получилось.")}); c.Model != "fable" {
		t.Errorf("a failed run is not escalated: %+v", c)
	}
}
