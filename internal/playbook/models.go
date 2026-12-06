// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package playbook

import "strings"

// Which model does which job. The names change every few months; the three
// columns stay: the strongest model for hard thinking, the balanced one for
// everyday coding, the small one for simple, repeated work. A second opinion
// comes from the other agent, which has no reason to defend the change.
//
// This table is the one place to edit when the names change. What the owner
// picks next to a message always wins over it.

// Job is a kind of work an agent is asked to do.
type Job string

const (
	// Question is a question in a chat. Nothing is chosen for it: the agent
	// uses its own default, which is usually the balanced model.
	Question Job = "question"
	// Plan is thinking a task through before any code is written.
	Plan Job = "plan"
	// Build is writing the code of a plan the owner agreed to.
	Build Job = "build"
	// Review is the second opinion on a finished change.
	Review Job = "review"
	// Bulk is simple, repeated work: summaries, notes, drafts.
	Bulk Job = "bulk"
	// Change is a change to the running app, made in the background with
	// nobody watching: the background agent must find its own way through
	// the code and leave the product working, so it gets the strongest model.
	Change Job = "change"
	// Words is writing meant for other people: a message, a letter. Nothing
	// is chosen for it either; who writes matters more than which model.
	Words Job = "words"
)

// Choice is the model and the effort for one run. An empty value means the
// agent's own default.
type Choice struct {
	Model  string
	Effort string
}

const (
	claudeCode = "claude-code"
	codex      = "codex"
	gemini     = "gemini"
)

// Writer returns the engine that writes words for other people. Gemini is
// the better talker, so it writes them whenever it is there; otherwise the
// usual agent does.
func Writer(usual string, hasGemini bool) string {
	if hasGemini {
		return gemini
	}
	return usual
}

// Way is how one engine does one job: the usual choice, and the other one
// for the jobs that are not usual (see Choose), said in a few words.
type Way struct {
	Usual Choice
	Other Choice
	When  string // when Other is used, as the owner reads it: "for large changes"
}

var ways = map[string]map[Job]Way{
	claudeCode: {
		Plan:     {Usual: Choice{"fable", "high"}, Other: Choice{"sonnet", "high"}, When: "for small fixes"},
		Build:    {Usual: Choice{"sonnet", "medium"}, Other: Choice{"fable", "high"}, When: "for large changes"},
		Change:   {Usual: Choice{"fable", "high"}},
		Review:   {Usual: Choice{"fable", "high"}},
		Bulk:     {Usual: Choice{"haiku", "low"}, Other: Choice{"sonnet", ""}, When: "for long ones"},
		Question: {Other: Choice{"fable", ""}, When: "for harder ones"},
	},
	// Codex is asked by effort only: its model names are its own to choose.
	codex: {
		Plan:     {Usual: Choice{Effort: "high"}},
		Build:    {Usual: Choice{Effort: "medium"}, Other: Choice{Effort: "high"}, When: "for large changes"},
		Change:   {Usual: Choice{Effort: "high"}},
		Review:   {Usual: Choice{Effort: "high"}},
		Bulk:     {Usual: Choice{Effort: "low"}, Other: Choice{Effort: "medium"}, When: "for long ones"},
		Question: {Other: Choice{Effort: "high"}, When: "for harder ones"},
	},
}

// For returns the model and effort an engine usually uses for a job.
func For(engine string, job Job) Choice {
	return ways[engine][job].Usual
}

// Pick is For with the owner's own choice for this request on top: what
// the owner named wins, field by field.
func Pick(engine string, job Job, model, effort string) Choice {
	c := For(engine, job)
	if model != "" {
		c.Model = model
	}
	if effort != "" {
		c.Effort = effort
	}
	return c
}

// Reviewer returns the engine that reviews what the author wrote: always
// the other one.
func Reviewer(author string) string {
	if author == codex {
		return claudeCode
	}
	return codex
}

// Use is one line of "which model does what", for showing to the owner.
type Use struct {
	Job   Job
	What  string // the job in plain words
	Model string // the model's name, or words for the agent's own choice
}

// Uses lists what an engine uses for each job, in the order work goes.
// hasGemini says whether Gemini is there to write the words for people.
func Uses(engine string, hasGemini bool) []Use {
	line := func(job Job, tier string) string {
		w := ways[engine][job]
		said := func(c Choice) string {
			if c.Model != "" {
				return Name(c.Model)
			}
			if c.Effort != "" {
				return c.Effort + " effort"
			}
			return tier
		}
		out := said(w.Usual)
		if w.When != "" {
			out += ", " + said(w.Other) + " " + w.When
		}
		return out
	}
	other := "Codex"
	if engine == codex {
		other = "Claude Code"
	}
	writer := "the agent's default"
	if hasGemini {
		writer = "Gemini"
	}
	return []Use{
		{Plan, "A plan before any code", line(Plan, "the agent's default")},
		{Build, "Writing the code", line(Build, "the agent's default")},
		{Review, "The second review", other + ", which did not write the change"},
		{Bulk, "Summaries and notes", line(Bulk, "the agent's default")},
		{Words, "Messages and letters for people", writer},
		{Question, "A question in a chat", line(Question, "the agent's default")},
		{Change, "A change to this app", line(Change, "the agent's default")},
	}
}

// Name is a model's name as the owner reads it: "Fable", not "fable".
func Name(model string) string {
	switch model {
	case "fable", "opus", "sonnet", "haiku":
		return strings.ToUpper(model[:1]) + model[1:]
	}
	return model
}
