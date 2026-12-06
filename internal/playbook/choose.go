// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package playbook

import (
	"regexp"
	"slices"
	"strings"
)

// The model is chosen by the size and the risk of the job, not only by its
// kind: a small fix does not need the strongest model, and a migration
// should not get the everyday one. The signs are few and plain, so a choice
// can be explained and tested: how long the plan is, how many files it
// names, a few words (in English and in Russian, the languages the owner
// writes in), and whether the last run failed. Then the account has
// its say: a model near its plan's limit steps down one tier, and a model
// the account cannot use is not asked for.

// Signs are what is known about a job before it runs.
type Signs struct {
	Text   string // the task's title and words, its labels; or the question
	Plan   string // the plan agreed for the work, when there is one
	Files  int    // the files the change touches, when known; else those the plan names
	Failed bool   // the last run of this work failed or was refused
	Long   bool   // a long or important text to sum up
}

// Account is what the agent's account says about its models.
type Account struct {
	// Used is how full a model's plan limit is, in percent; 0 when unknown.
	Used func(model string) float64
	// Lacks says the account cannot use a model.
	Lacks func(model string) bool
}

const (
	// NearLimit is how full a limit may be, in percent, before a run
	// takes the model one tier lower.
	NearLimit = 90
	// manyFiles and longPlan make a change large.
	manyFiles = 8
	longPlan  = 40 // lines
	// shortAsk is how many words a simple task or a lookup may have.
	shortAsk = 25
)

// tiers are Claude's models from the smallest to the strongest.
var tiers = []string{"haiku", "sonnet", "fable"}

// Choose is the model and effort for one run: by the job and its signs,
// then fitted to the account. The owner's own choice for the message wins
// over all of it, and is never stepped down or up. Note says, for the step
// line, why the model is not the one the job would get; empty when it is.
func Choose(engine string, job Job, s Signs, owner Choice, a Account) (c Choice, note string) {
	c = Adapt(engine, job, s)
	if owner.Effort != "" {
		c.Effort = owner.Effort
	}
	if owner.Model != "" {
		c.Model = owner.Model
		return c, ""
	}
	if c.Model == "" {
		return c, ""
	}
	wanted := c.Model
	if a.Used != nil && a.Used(c.Model) >= NearLimit {
		if lower := Below(c.Model); lower != "" {
			c.Model = lower
			note = Name(lower) + ", as " + Name(wanted) + " is near its limit"
		}
	}
	for a.Lacks != nil && c.Model != "" && a.Lacks(c.Model) {
		gone := c.Model
		c.Model = Below(gone)
		note = Instead(c.Model, gone)
	}
	return c, note
}

// Adapt is the choice for a job by its signs alone.
func Adapt(engine string, job Job, s Signs) Choice {
	w := ways[engine][job]
	other := false
	switch job {
	case Plan:
		other = simple(s)
	case Build:
		other = large(s)
	case Question:
		other = hard(s)
	case Bulk:
		other = s.Long || s.Failed
	}
	if other && w.When != "" {
		return w.Other
	}
	return w.Usual
}

// Instead says, for the step line, which model runs because the account
// cannot use the one chosen. An empty model is the agent's default.
func Instead(model, gone string) string {
	if model == "" {
		model = "The agent's default model"
	}
	return Name(model) + ", as " + Name(gone) + " is not on this account"
}

// Below is the model one tier lower; empty when there is none, or the
// model is not one of the tiers.
func Below(model string) string {
	if i := slices.Index(tiers, model); i > 0 {
		return tiers[i-1]
	}
	return ""
}

// large says a change is large, risky or cuts across the code: many files,
// a long plan, words for risky work, or a run that already failed.
func large(s Signs) bool {
	files := s.Files
	if files == 0 {
		files = namedFiles(s.Plan)
	}
	return s.Failed || files >= manyFiles || lines(s.Plan) >= longPlan || risky(s.Text+"\n"+s.Plan)
}

// simple says a task is trivial: short, in words for small fixes, and
// nothing about it is large.
func simple(s Signs) bool {
	return !large(s) && len(strings.Fields(s.Text)) <= shortAsk && has(s.Text, smallWords, smallStems)
}

// hard says a question needs reasoning across the code, not a lookup.
func hard(s Signs) bool {
	return s.Failed || len(strings.Fields(s.Text)) > 2*shortAsk || risky(s.Text) || has(s.Text, thinkWords, thinkStems)
}

func risky(text string) bool { return has(text, riskyWords, riskyStems) }

// The words are English and Russian. Russian changes its word endings, so
// its signs are mostly stems.
var (
	riskyWords = []string{"auth", "oauth", "authentication", "authorization", "authorisation", "login", "sso", "token", "tokens",
		"secret", "secrets", "crypto", "rewrite", "cross-cutting", "breaking"}
	riskyStems = []string{"migrat", "secur", "encrypt", "concurren", "refactor", "permission", "credential", "password",
		"payment", "billing", "deadlock", "schema", "vulnerab",
		"миграц", "мигрир", "безопасн", "шифр", "авториз", "аутентиф", "логин", "парол", "токен", "секрет",
		"рефактор", "переписа", "перепиш", "платеж", "платёж", "оплат", "биллинг", "схем", "уязвим", "учетн", "учётн",
		"разрешени", "взаимоблок", "многопоточ"}
	smallWords = []string{"typo", "typos", "rename", "wording", "copy", "label", "readme", "comment", "comments", "docs", "bump",
		"spacing", "colour", "color", "spelling", "link"}
	smallStems = []string{"опечат", "переимен", "формулировк", "надпис", "подпис", "цвет", "отступ", "ссылк", "коммент",
		"ридми", "орфограф"}
	thinkWords = []string{"why", "explain", "how does", "how do", "how would", "how should", "design", "architecture", "debug",
		"trace", "investigate", "root cause", "compare", "trade-off", "tradeoff", "what would happen", "across the code", "codebase",
		"почему", "зачем", "как работает", "как устроен", "как устроено", "как лучше", "в чём причина", "в чем причина",
		"что будет если", "по всему коду"}
	thinkStems = []string{"объясн", "спроектир", "архитектур", "отлад", "расследу", "сравн"}
)

// word is a word in any language: Russian as well as English.
var word = regexp.MustCompile(`[\p{L}\p{N}][\p{L}\p{N}'-]*`)

// has says whether a text has one of the words or phrases, or a word that
// starts with one of the stems.
func has(text string, words, stems []string) bool {
	t := strings.ToLower(text)
	ws := word.FindAllString(t, -1)
	joined := " " + strings.Join(ws, " ") + " "
	for _, w := range words {
		if strings.Contains(joined, " "+w+" ") {
			return true
		}
	}
	for _, w := range ws {
		for _, s := range stems {
			if strings.HasPrefix(w, s) {
				return true
			}
		}
	}
	return false
}

func lines(text string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return n
}

var fileName = regexp.MustCompile(`[\w./-]+\.(?:go|js|mjs|ts|tsx|jsx|py|rb|rs|java|kt|kts|swift|css|scss|html|sql|json|ya?ml|toml|sh|c|h|cc|cpp|cs|php|vue|svelte|proto|tf)\b`)

// namedFiles counts the different files a plan names.
func namedFiles(plan string) int {
	seen := map[string]bool{}
	for _, f := range fileName.FindAllString(plan, -1) {
		seen[strings.TrimLeft(f, "./")] = true
	}
	return len(seen)
}

// AskedAgain says the owner asks again for something that did not come:
// the request repeats one of the earlier ones of the conversation, or what
// was said since the owner's last message says the work was not done. Both
// count as a failed run, so the next one gets a stronger model. Repeats are
// found without knowing the language: by the beginnings of the words.
func AskedAgain(text string, earlier []string, since string) bool {
	if len(earlier) == 0 {
		return false
	}
	if notDone(since) {
		return true
	}
	if len(earlier) > recentAsks {
		earlier = earlier[len(earlier)-recentAsks:]
	}
	for _, e := range earlier {
		if repeats(text, e) {
			return true
		}
	}
	return false
}

const (
	// recentAsks is how many of the owner's earlier messages a request is
	// compared with.
	recentAsks = 5
	// stemRunes is how much of a word counts when requests are compared,
	// so that "таблицу" and "таблицы" are the same word.
	stemRunes = 5
)

// repeats says two requests ask for much the same: at least half of the
// longer words of the shorter one are in the other.
func repeats(a, b string) bool {
	x, y := stems(a), stems(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(x) < 3 {
		return false
	}
	same := 0
	for s := range x {
		if y[s] {
			same++
		}
	}
	return 2*same >= len(x)
}

func stems(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range word.FindAllString(strings.ToLower(text), -1) {
		r := []rune(w)
		if len(r) < 4 {
			continue // "the", "и", "в": nothing to compare
		}
		if len(r) > stemRunes {
			r = r[:stemRunes]
		}
		out[string(r)] = true
	}
	return out
}

// notDone says an answer or a report tells that the work was not done.
func notDone(text string) bool {
	t := " " + strings.Join(strings.Fields(strings.ToLower(text)), " ")
	for _, p := range notDonePhrases {
		if strings.Contains(t, " "+p) {
			return true
		}
	}
	return false
}

var notDonePhrases = []string{
	"could not", "couldn't", "cannot", "can't", "unable to", "was not able", "wasn't able", "not done", "did not finish",
	"didn't finish", "sign-in needed", "needs a signed-in", "is not possible", "isn't possible",
	"не удалось", "не смог", "не могу", "не получилось", "не вышло", "не сделан", "не готов", "невозможно", "нужен вход",
}
