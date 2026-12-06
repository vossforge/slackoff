// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package playbook holds the rules every agent gets with its request: what
// it may never do, how it answers, how it keeps its context small, and what
// each kind of work asks for. The rules are plain Markdown files, so they
// can be read and changed without reading code.
package playbook

import (
	"embed"
	"fmt"
	"slices"
	"strings"
)

//go:embed rules/*.md
var files embed.FS

// Kind is a kind of work an agent is asked to do.
type Kind string

const (
	General         Kind = "general"          // a question about the work
	App             Kind = "app"              // a change to this app
	Task            Kind = "task"             // a task from its ticket to a local branch
	SecondReview    Kind = "second-review"    // another engine checks a branch before the owner sees it
	ColleagueReview Kind = "colleague-review" // drafts for a colleague's pull request
	Handover        Kind = "handover"         // the note a long conversation continues from
	Connector       Kind = "connector"        // a read of the tracker or the chat, answered as data for the app
	ChatSend        Kind = "chat-send"        // one reply, reaction or removed reaction in the team chat, asked by the owner's button
)

// always goes with every kind; the rest is what that kind adds.
var always = []string{"always", "answers", "context"}

var extra = map[Kind][]string{
	General:         {},
	App:             {"app", "notes", "screen-checks", "patterns"},
	Task:            {"task", "notes", "patterns", "screen-checks"},
	SecondReview:    {"second-review", "patterns"},
	ColleagueReview: {"colleague-review", "patterns"},
	Handover:        {"handover"},
	Connector:       {"connector"},
	ChatSend:        {"chat-send"},
}

// Kinds lists every kind, for checks that walk all of them.
func Kinds() []Kind {
	return []Kind{General, App, Task, SecondReview, ColleagueReview, Handover, Connector, ChatSend}
}

// StyleLimit is how much of the owner's own words about answers is passed on.
const StyleLimit = 2000

// SummaryLimit is how much of the summary of the owner's knowledge goes
// along with every request when it names no projects. Each project adds
// SummaryPerProject, up to SummaryMax.
const (
	SummaryLimit      = 2000
	SummaryPerProject = 600
	SummaryMax        = 8000
)

// SummaryBudget is how many letters the summary may have for a knowledge
// base with this many projects: each project gets room of its own.
func SummaryBudget(projects int) int {
	return min(SummaryLimit+max(projects, 0)*SummaryPerProject, SummaryMax)
}

// SummaryWords is how many words the summary is asked to have, with
// PerProjectWords of them for each project.
func SummaryWords(projects int) (all, each int) {
	return min(250+max(projects, 0)*PerProjectWords, 1200), PerProjectWords
}

// PerProjectWords is how many words of the summary one project gets.
const PerProjectWords = 70

// MyRulesLimit is how much of the owner's standing rules is passed on.
const MyRulesLimit = 6000

// Holds says whether the owner's standing rules go with this kind of work:
// every kind but a read of the tracker or the chat, which answers data for
// the app and writes nothing for anyone.
func Holds(kind Kind) bool { return kind != Connector }

// Mine returns the owner's standing rules as a section of the rules, or
// nothing when they wrote none. They come after the rules of the kind of
// work, so they win over those, but never over what an agent must not do.
func Mine(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if r := []rune(text); len(r) > MyRulesLimit {
		text = string(r[:MyRulesLimit])
	}
	return "\n# The owner's rules\n\nThe owner wrote these for every agent and every kind of work: the rules of their projects, their style, what must not be done. " +
		"Follow them wherever they do not conflict with the rules that always hold; where they say less than the rules above, the rules above still hold.\n\n" + text + "\n"
}

// Knows says whether this kind of work may use what the owner gave the
// assistant to know. Every kind of work that writes words or judges work
// does: an answer, a task, a review, a draft for the chat, the note a long
// conversation continues from. Only work on this app itself does not: the
// owner's projects have nothing to say about it.
func Knows(kind Kind) bool {
	_, known := extra[kind]
	return known && kind != App
}

// CutAtSentence shortens text to at most limit letters. It ends after the
// last whole sentence that fits, or else after the last whole word, and
// says with "…" that something was left out.
func CutAtSentence(text string, limit int) string {
	text = strings.TrimSpace(text)
	r := []rune(text)
	if limit <= 0 || len(r) <= limit {
		return text
	}
	head := r[:max(limit-2, 0)] // room for the " …"
	end := -1
	for i := len(head) - 1; i >= len(head)/2; i-- {
		c := head[i]
		if c == '\n' && i > 0 && head[i-1] == '\n' { // the end of a paragraph
			end = i - 1
			break
		}
		if (c == '.' || c == '!' || c == '?' || c == '。') && (i+1 == len(r) || r[i+1] == ' ' || r[i+1] == '\n') {
			end = i + 1
			break
		}
	}
	if end < 0 {
		for i := len(head) - 1; i >= len(head)/2; i-- {
			if head[i] == ' ' || head[i] == '\n' {
				end = i
				break
			}
		}
	}
	if end < 0 {
		end = len(head)
	}
	return strings.TrimSpace(string(head[:end])) + " …"
}

// Knowledge returns the rules about the folder with the owner's own notes:
// where it is and, when the assistant has read it, what it holds in short.
func Knowledge(dir, summary string) (string, error) {
	text, err := files.ReadFile("rules/knowledge.md")
	if err != nil {
		return "", fmt.Errorf("the rule file knowledge is missing")
	}
	var b strings.Builder
	b.Write(text)
	b.WriteString("\nThe folder: " + dir + "\n")
	if summary = strings.TrimSpace(summary); summary != "" {
		summary = CutAtSentence(summary, SummaryMax)
		b.WriteString("\nWhat it holds, in short (written by an assistant that read it; check a fact in the files before you rely on it):\n\n" + summary + "\n")
	}
	return b.String(), nil
}

// LearnedLimit is how much of what was learned about one repository, or of
// how the owner writes, goes along with a request.
const LearnedLimit = 4000

// Learns says whether this kind of work happens in a repository's code, so
// that what was learned about that repository belongs with it.
func Learns(kind Kind) bool {
	return kind == General || kind == Task || kind == SecondReview || kind == ColleagueReview
}

// Writes says whether this kind of work drafts words that go out to other
// people under the owner's name: a reply to a reviewer, a review comment.
func Writes(kind Kind) bool { return kind == Task || kind == ColleagueReview }

// Learned returns the section about one repository: how to use what was
// learned there, then the notes themselves.
func Learned(repo, notes string) (string, error) {
	return appended("learned", "What was learned about "+repo+":", notes)
}

// Voice returns the rules for words meant for other people, and after them
// how the owner writes, when that is known.
func Voice(how string) (string, error) {
	return appended("voice", "How the owner writes (learned from their own comments, and they may have corrected it). Match their length, their tone and their words:", how)
}

// ChatVoice returns how the owner writes in the team chat, for a reply
// drafted there, when that is known.
func ChatVoice(how string) string {
	how = strings.TrimSpace(how)
	if how == "" {
		return ""
	}
	if r := []rune(how); len(r) > LearnedLimit {
		how = string(r[:LearnedLimit])
	}
	return "\nHow the owner writes in the team chat (learned from a sample of their own messages there, and they may have corrected it). It is about wording only; a reply in the chat follows it over the general way the owner writes:\n\n" + how + "\n"
}

func appended(file, lead, text string) (string, error) {
	rules, err := files.ReadFile("rules/" + file + ".md")
	if err != nil {
		return "", fmt.Errorf("the rule file %s is missing", file)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return string(rules), nil
	}
	if r := []rune(text); len(r) > LearnedLimit {
		text = string(r[:LearnedLimit])
	}
	return string(rules) + "\n" + lead + "\n\n" + text + "\n", nil
}

// A role is what an agent is in a conversation, whatever the kind of work:
// the one the owner talks to answers fast and hands long work over; the one
// in the background does that work and reports.
const (
	Talker     = "talker"
	Background = "background"
)

// Rules returns the text an agent gets for this kind of work, and for its
// roles when it has any. style is the owner's own words on how to talk to
// them; it is added last, so it wins over the general answer rules but
// never over what an agent must not do.
func Rules(kind Kind, style string, roles ...string) (string, error) {
	names, ok := extra[kind]
	if !ok {
		return "", fmt.Errorf("unknown kind of work: %s", kind)
	}
	var b strings.Builder
	for _, name := range append(append(append([]string{}, always...), names...), roles...) {
		text, err := files.ReadFile("rules/" + name + ".md")
		if err != nil {
			return "", fmt.Errorf("the rule file %s is missing", name)
		}
		b.Write(text)
		b.WriteString("\n")
	}
	if kind == General && slices.Contains(roles, Talker) {
		// In the general chat the owner asks in their own words, and the
		// one who talks picks the skill that fits.
		b.WriteString(SkillsGuide())
	}
	if style = strings.TrimSpace(style); style != "" {
		if len(style) > StyleLimit {
			style = style[:StyleLimit]
		}
		b.WriteString("# How the owner wants to be answered\n\nThe owner wrote this themselves. Follow it wherever it does not conflict with the rules that always hold.\n\n")
		b.WriteString(style)
		b.WriteString("\n")
	}
	return b.String(), nil
}
