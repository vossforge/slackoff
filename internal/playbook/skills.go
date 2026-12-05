// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package playbook

import (
	"embed"
	"strings"
	"unicode"
)

//go:embed skills/*.md
var skillFiles embed.FS

// Skill is one thing the assistant does on the owner's request by rules of
// its own. The rules are a Markdown file named after the skill.
type Skill struct {
	ID    string
	Name  string // the words on its button
	About string // what the owner gives and gets, in a sentence
	Takes string // the kinds of file it reads, as a file chooser names them
	Needs string // what it works on: NeedsFile, NeedsText or NeedsWork
	Asks  string // what the owner is asked to write, for a skill that needs text
	// Writes marks a skill whose result is words for other people.
	Writes bool
}

const (
	NeedsFile = "file" // a file the owner gives
	NeedsText = "text" // words the owner writes or pastes
	NeedsWork = "work" // what the app shows the owner: tasks, pull requests, reviews
)

var skills = []Skill{
	{ID: "next", Name: "What to do next", Needs: NeedsWork,
		About: "Looks at your tasks, pull requests, the reviews asked of you and what you wait for, and says what to do first and why."},
	{ID: "pulls", Name: "Pull request status", Needs: NeedsWork,
		About: "What waits for you, what can be merged, whom to remind, and what is broken."},
	{ID: "waiting", Name: "Waiting for others", Needs: NeedsWork,
		About: "Who owes you something and for how long, with a reminder you can send yourself."},
	{ID: "day", Name: "Sum up the day", Needs: NeedsWork,
		About: "What moved today and this week, what is still open, and what comes first tomorrow."},
	{ID: "meeting", Name: "Read a meeting record", Needs: NeedsFile, Takes: ".vtt,.srt,.txt,.md,text/*",
		About: "Give it the transcript of a meeting. It writes what was decided, what you do, what others do and what stayed open, each with its place in the record."},
	{ID: "message", Name: "Write a message", Needs: NeedsText, Asks: "To whom and what about. Paste the message you are answering, if there is one.",
		About: "Drafts a short chat message in your words. It sends nothing.", Writes: true},
	{ID: "letter", Name: "Answer a letter", Needs: NeedsText, Asks: "Paste the letter, and say what you want to answer.",
		About: "Drafts the answer to a letter in the letter's language and form. It sends nothing.", Writes: true},
	{ID: "proofread", Name: "Proofread", Needs: NeedsText, Asks: "Paste your text.",
		About: "Corrects your text, keeps your voice, and lists what it changed.", Writes: true},
}

// Skills lists what the assistant can do by rules of its own.
func Skills() []Skill { return append([]Skill{}, skills...) }

// SkillRules returns the rules of one skill; they go along with the request
// after the rules of the kind of work.
func SkillRules(id string) (string, bool) {
	_, rules, ok := SkillOf(id)
	return rules, ok
}

// SkillOf returns one skill and its rules.
func SkillOf(id string) (Skill, string, bool) {
	for _, s := range skills {
		if s.ID == id {
			text, err := skillFiles.ReadFile("skills/" + id + ".md")
			return s, string(text), err == nil
		}
	}
	return Skill{}, "", false
}

// SkillsGuide is every skill's rules for the one the owner talks to in the
// general chat. The owner asks in their own words, and the agent picks the
// skill that fits, or none.
func SkillsGuide() string {
	var b strings.Builder
	b.WriteString("# Skills\n\nSome requests have rules of their own, below. When the owner asks for one of these in their own words, in any language (\"sum up my day\", \"what should I do first\", \"proofread this\"), follow that skill's rules for the answer. When a request fits none of them, answer as usual and ignore this section.\n")
	for _, s := range skills {
		text, err := skillFiles.ReadFile("skills/" + s.ID + ".md")
		if err != nil {
			continue
		}
		rules := strings.TrimSpace(string(text))
		if title, rest, ok := strings.Cut(rules, "\n"); ok && strings.HasPrefix(title, "# ") {
			rules = "## Skill: " + strings.TrimPrefix(title, "# ") + "\n" + rest
		}
		b.WriteString("\n" + rules + "\n")
	}
	return b.String()
}

// workWords are words a request about the owner's own work uses, in English
// and Russian: what a skill on what the app shows is asked with.
var workWords = []string{
	"day", "today", "week", "tomorrow", "next", "first", "priorit", "pull", "pr", "prs", "merge", "review", "wait", "owe", "remind", "task", "todo", "work", "status", "plan",
	"день", "дня", "сегодня", "недел", "завтра", "дальше", "сначала", "первым", "приоритет", "пулл", "пул", "мерж", "ревью", "ревьюв", "жду", "ждёт", "ждет", "должен", "должны", "напомн", "задач", "работ", "статус", "план",
}

// AboutWork says whether a request in the owner's words is about their own
// work, so that what the app shows goes along for the skills on it.
func AboutWork(text string) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		for _, k := range workWords {
			if w == k || (len([]rune(k)) >= 4 && strings.HasPrefix(w, k)) {
				return true
			}
		}
	}
	return false
}
