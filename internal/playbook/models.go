// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package playbook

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

var choices = map[string]map[Job]Choice{
	claudeCode: {
		Plan:   {Model: "fable", Effort: "high"},
		Build:  {Model: "sonnet"},
		Review: {Model: "fable", Effort: "high"},
		Bulk:   {Model: "haiku", Effort: "low"},
	},
	// Codex is asked by effort only: its model names are its own to choose.
	codex: {
		Plan:   {Effort: "high"},
		Build:  {Effort: "medium"},
		Review: {Effort: "high"},
		Bulk:   {Effort: "low"},
	},
}

// For returns the model and effort an engine uses for a job.
func For(engine string, job Job) Choice {
	return choices[engine][job]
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
	name := func(job Job, tier string) string {
		if m := For(engine, job).Model; m != "" {
			return m
		}
		return tier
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
		{Plan, "A plan before any code", name(Plan, "the agent's default, high effort")},
		{Build, "Writing the code", name(Build, "the agent's default, medium effort")},
		{Review, "The second review", other + ", which did not write the change"},
		{Bulk, "Summaries and notes", name(Bulk, "the agent's default, low effort")},
		{Words, "Messages and letters for people", writer},
		{Question, "A question in a chat", "the agent's default"},
	}
}
