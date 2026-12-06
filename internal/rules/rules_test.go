// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

var now = time.Date(2030, 5, 14, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) time.Time { return now.Add(-d) }

func pr(id, state string, mut ...func(*model.PullRequest)) model.PullRequest {
	p := model.PullRequest{ID: id, Task: "T-1", Number: 7, Kind: "code", Title: id, Repo: "acme/app", State: state, Base: "main", CI: model.CI{State: model.CINone}}
	if state == model.PRDraft || state == model.PRReady {
		p.Number = 0
	}
	for _, m := range mut {
		m(&p)
	}
	return p
}

func ci(state string) func(*model.PullRequest) {
	return func(p *model.PullRequest) { p.CI.State = state }
}
func conflict(p *model.PullRequest) { p.Conflict = true }
func kind(k string) func(*model.PullRequest) {
	return func(p *model.PullRequest) { p.Kind = k }
}
func after(id string) func(*model.PullRequest) {
	return func(p *model.PullRequest) { p.After = id }
}
func task(key string) func(*model.PullRequest) {
	return func(p *model.PullRequest) { p.Task = key }
}
func reviewers(rs ...model.Reviewer) func(*model.PullRequest) {
	return func(p *model.PullRequest) { p.Reviewers = rs }
}

func newNote(prID string) model.LineNote {
	return model.LineNote{ID: "n-" + prID, PR: prID, Status: model.NoteNew}
}
func draftThread(prID string) model.ReviewerThread {
	return model.ReviewerThread{ID: "t-" + prID, PR: prID, Person: "rosa", Status: model.ThreadOpen, DraftReply: "Sure.", Time: ago(time.Hour)}
}

func people() []model.Person {
	return []model.Person{{ID: "rosa", Name: "Rosa Lin"}, {ID: "ben", Name: "Ben Ode"}, {ID: "kai", Name: "Kai Mur"}}
}

func startedTask(mut ...func(*model.Task)) model.Task {
	t := model.Task{Key: "T-1", Project: "p", Title: "Task", Started: true, Stage: 1}
	for _, m := range mut {
		m(&t)
	}
	return t
}

func stage(n int) func(*model.Task) { return func(t *model.Task) { t.Stage = n } }

func agentOn(key string) model.Assistant {
	return model.Assistant{Agents: []model.Agent{{ID: "task:" + key, Task: key, Text: "Writing tests", Since: ago(5 * time.Minute)}}}
}

// --- per pull request: the first matching rule wins ---

func TestPRTurnFirstMatchWins(t *testing.T) {
	cases := []struct {
		name    string
		pr      model.PullRequest
		notes   []model.LineNote
		threads []model.ReviewerThread
		others  []model.PullRequest
		want    Turn
		text    string
	}{
		{name: "merged is done even with a failed check", pr: pr("a", model.PRMerged, ci(model.CIFail)), want: Done},
		{name: "failed checks are a problem", pr: pr("a", model.PRPublished, ci(model.CIFail)), want: Problem, text: "Checks are failing"},
		{name: "a conflict is a problem", pr: pr("a", model.PRPublished, conflict), want: Problem, text: "conflicts with main"},
		{name: "a failed check wins over a new note", pr: pr("a", model.PRReady, ci(model.CIFail)), notes: []model.LineNote{newNote("a")}, want: Problem},
		{name: "a new note sends a ready branch back to the assistant", pr: pr("a", model.PRReady), notes: []model.LineNote{newNote("a")}, want: Assistant, text: "fixing your note"},
		{name: "a new note wins over a drafted reply", pr: pr("a", model.PRPublished), notes: []model.LineNote{newNote("a")}, threads: []model.ReviewerThread{draftThread("a")}, want: Assistant},
		{name: "a fixed note does not count", pr: pr("a", model.PRReady), notes: []model.LineNote{{ID: "n", PR: "a", Status: model.NoteFixed}}, want: Mine},
		{name: "an answered note does not count", pr: pr("a", model.PRReady), notes: []model.LineNote{{ID: "n", PR: "a", Status: model.NoteAnswered}}, want: Mine},
		{name: "a draft is the assistant's", pr: pr("a", model.PRDraft), want: Assistant},
		{name: "a ready branch is mine to review", pr: pr("a", model.PRReady), want: Mine, text: "Review and approve"},
		{name: "a drafted reply is mine to publish", pr: pr("a", model.PRPublished), threads: []model.ReviewerThread{draftThread("a")}, want: Mine, text: "Reply to Rosa Lin"},
		{name: "a drafted reply wins over requested changes", pr: pr("a", model.PRChanges), threads: []model.ReviewerThread{draftThread("a")}, want: Mine},
		{name: "a drafted reply wins over an approval", pr: pr("a", model.PRApproved), threads: []model.ReviewerThread{draftThread("a")}, want: Mine, text: "Reply to"},
		{name: "a thread without a draft is not mine", pr: pr("a", model.PRPublished), threads: []model.ReviewerThread{{ID: "t", PR: "a", Status: model.ThreadOpen}}, want: Colleagues},
		{name: "a skipped thread is not mine", pr: pr("a", model.PRPublished), threads: []model.ReviewerThread{{ID: "t", PR: "a", Status: model.ThreadSkipped, DraftReply: "x"}}, want: Colleagues},
		{name: "requested changes go to the assistant", pr: pr("a", model.PRChanges, reviewers(model.Reviewer{Person: "ben", Verdict: "changes"})), want: Assistant, text: "Ben Ode asked for changes"},
		{name: "published waits for colleagues", pr: pr("a", model.PRPublished), want: Colleagues, text: "No reviewers yet"},
		{name: "one's own pull request with nobody asked is mine", pr: pr("a", model.PRPublished, func(p *model.PullRequest) { p.Yours = true }), want: Mine, text: "ask someone"},
		{name: "a pushed branch without a pull request is mine to open", pr: pr("a", model.PRPublished, func(p *model.PullRequest) { p.Number = 0 }), want: Mine, text: "open the pull request"},
		{name: "approved and clean is mine to merge", pr: pr("a", model.PRApproved, ci(model.CIOk)), want: Mine, text: "ready to merge"},
		{name: "approved without checks is mine to merge", pr: pr("a", model.PRApproved), want: Mine},
		{name: "approved with running checks waits", pr: pr("a", model.PRApproved, ci(model.CIRunning)), want: Colleagues, text: "checks are still running"},
		{name: "approved behind an unmerged one waits", pr: pr("b", model.PRApproved, after("a")), others: []model.PullRequest{pr("a", model.PRPublished)}, want: Colleagues, text: "must merge first"},
		{name: "approved behind a merged one is mine", pr: pr("b", model.PRApproved, after("a")), others: []model.PullRequest{pr("a", model.PRMerged)}, want: Mine},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &model.Facts{People: people(), PullRequests: append([]model.PullRequest{c.pr}, c.others...), LineNotes: c.notes, ReviewerThreads: c.threads}
			got := NewIndex(f, now).PR(&f.PullRequests[0])
			if got.Turn != c.want {
				t.Fatalf("turn = %q (%s), want %q", got.Turn, got.Text, c.want)
			}
			if c.text != "" && !strings.Contains(got.Text, c.text) {
				t.Fatalf("text = %q, want it to contain %q", got.Text, c.text)
			}
		})
	}
}

func TestPublishedNamesTheFirstSilentReviewerAndCountsTheRest(t *testing.T) {
	since := ago(48 * time.Hour)
	p := pr("a", model.PRPublished, reviewers(
		model.Reviewer{Person: "rosa", Verdict: "commented", Since: ago(time.Hour)},
		model.Reviewer{Person: "ben", Verdict: "silent", Since: since},
		model.Reviewer{Person: "kai", Verdict: "silent", Since: ago(time.Hour)},
	))
	f := &model.Facts{People: people(), PullRequests: []model.PullRequest{p}}
	got := NewIndex(f, now).PR(&f.PullRequests[0])
	if got.Text != "Waiting for Ben Ode and 1 more" {
		t.Fatalf("text = %q", got.Text)
	}
	if got.Since == nil || !got.Since.Equal(since) {
		t.Fatalf("since = %v, want the first silent reviewer's time", got.Since)
	}
}

// --- must merge first, mergeable ---

func TestMergeFirstFollowsTheWholeChainAndSkipsMerged(t *testing.T) {
	f := &model.Facts{PullRequests: []model.PullRequest{
		pr("a", model.PRPublished),
		pr("b", model.PRMerged, after("a")),
		pr("c", model.PRApproved, after("b")),
		pr("d", model.PRApproved, after("c")),
	}}
	got := NewIndex(f, now).MergeFirst(&f.PullRequests[3])
	if len(got) != 2 || got[0] != "c" || got[1] != "a" {
		t.Fatalf("merge first = %v, want [c a]", got)
	}
}

func TestMergeFirstSurvivesAChainLoop(t *testing.T) {
	f := &model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRApproved, after("b")), pr("b", model.PRApproved, after("a"))}}
	if got := NewIndex(f, now).MergeFirst(&f.PullRequests[0]); len(got) != 1 || got[0] != "b" {
		t.Fatalf("merge first = %v, want [b]", got)
	}
}

func TestNonCodeWaitsForTheTasksCodeButCodeDoesNotWaitForDocs(t *testing.T) {
	f := &model.Facts{PullRequests: []model.PullRequest{
		pr("code", model.PRApproved),
		pr("docs", model.PRApproved, kind("docs")),
		pr("qa", model.PRApproved, kind("qa")),
		pr("other-task-code", model.PRPublished, task("T-2")),
	}}
	ix := NewIndex(f, now)
	if got := ix.MergeFirst(&f.PullRequests[0]); len(got) != 0 {
		t.Fatalf("code waits for %v, want nothing", got)
	}
	for _, i := range []int{1, 2} {
		got := ix.MergeFirst(&f.PullRequests[i])
		if len(got) != 1 || got[0] != "code" {
			t.Fatalf("%s waits for %v, want [code]", f.PullRequests[i].ID, got)
		}
	}
	if v := ix.PR(&f.PullRequests[1]); v.Mergeable || v.Turn != Colleagues {
		t.Fatalf("docs: mergeable=%v turn=%q, want blocked and waiting", v.Mergeable, v.Turn)
	}
}

func TestMergeable(t *testing.T) {
	cases := []struct {
		name string
		pr   model.PullRequest
		want bool
	}{
		{"approved, checks green", pr("a", model.PRApproved, ci(model.CIOk)), true},
		{"approved, no checks", pr("a", model.PRApproved, ci(model.CINone)), true},
		{"approved, checks running", pr("a", model.PRApproved, ci(model.CIRunning)), false},
		{"approved, checks failing", pr("a", model.PRApproved, ci(model.CIFail)), false},
		{"approved, conflict", pr("a", model.PRApproved, conflict), false},
		{"published, checks green", pr("a", model.PRPublished, ci(model.CIOk)), false},
		{"changes requested", pr("a", model.PRChanges, ci(model.CIOk)), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &model.Facts{PullRequests: []model.PullRequest{c.pr}}
			v := NewIndex(f, now).PR(&f.PullRequests[0])
			if v.Mergeable != c.want {
				t.Fatalf("mergeable = %v, want %v", v.Mergeable, c.want)
			}
			if c.pr.State == model.PRApproved && !c.want && v.MergeBlock == "" {
				t.Fatal("a blocked approved pull request must say why")
			}
		})
	}
}

// --- per task ---

func TestTaskTurnOrder(t *testing.T) {
	asked := func(asks bool, age time.Duration) func(*model.Task) {
		return func(t *model.Task) { t.LastAnswer = &model.LastAnswer{Time: ago(age), Asks: asks} }
	}
	awaiting := func(t *model.Task) {
		t.Awaiting = &model.Awaiting{Who: "rosa", About: "the launch date", Since: ago(72 * time.Hour)}
	}
	snoozed := func(until time.Time) model.Question {
		return model.Question{ID: "q", Task: "T-1", Status: model.QuestionSnoozed, SnoozedUntil: &until}
	}
	cases := []struct {
		name  string
		task  model.Task
		facts model.Facts
		want  Turn
		text  string
		kinds string // action kinds in order
	}{
		{name: "closed is done", task: startedTask(func(t *model.Task) { t.Closed = true }), want: Done},
		{name: "not started", task: model.Task{Key: "T-1"}, want: NotStarted},
		{name: "a ready branch is mine", task: startedTask(), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRReady)}}, want: Mine, kinds: "review"},
		{name: "an approved branch is mine to publish", task: startedTask(stage(2)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRReady, func(p *model.PullRequest) { p.Approved = true })}}, want: Mine, text: "with the command on its page", kinds: "publish"},
		{name: "a ready branch with an unfixed note is not mine", task: startedTask(stage(2)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRReady)}, LineNotes: []model.LineNote{newNote("a")}}, want: Idle},
		{name: "a mergeable pull request is mine", task: startedTask(stage(4)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRApproved)}}, want: Mine, kinds: "merge"},
		{name: "an open question is mine", task: startedTask(), facts: model.Facts{Questions: []model.Question{{ID: "q", Task: "T-1", Status: model.QuestionOpen, Text: "Ship it?"}}}, want: Mine, kinds: "answer"},
		{name: "a snoozed question is not mine before its time", task: startedTask(), facts: model.Facts{Questions: []model.Question{snoozed(now.Add(time.Hour))}}, want: Idle},
		{name: "a snoozed question is mine after its time", task: startedTask(), facts: model.Facts{Questions: []model.Question{snoozed(ago(time.Minute))}}, want: Mine, kinds: "answer"},
		{name: "an answered question is not mine", task: startedTask(), facts: model.Facts{Questions: []model.Question{{ID: "q", Task: "T-1", Status: model.QuestionAnswered}}}, want: Idle},
		{name: "a drafted reply is mine", task: startedTask(stage(3)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRPublished)}, ReviewerThreads: []model.ReviewerThread{draftThread("a")}}, want: Mine, kinds: "reply"},
		{name: "a message ready to send is mine", task: startedTask(), facts: model.Facts{OutgoingMessages: []model.OutgoingMessage{{ID: "m", Task: "T-1", Person: "ben", Status: "ready"}}}, want: Mine, kinds: "send"},
		{name: "a sent message is not mine", task: startedTask(), facts: model.Facts{OutgoingMessages: []model.OutgoingMessage{{ID: "m", Task: "T-1", Status: "sent"}}}, want: Idle},
		{name: "the assistant asked in the chat and nothing runs", task: startedTask(asked(true, time.Hour)), want: Mine, kinds: "chat"},
		{name: "the assistant asked but is still running", task: startedTask(asked(true, time.Hour)), facts: model.Facts{Assistant: agentOn("T-1")}, want: Assistant},
		{name: "a question older than 48 hours no longer holds the turn", task: startedTask(asked(true, 49*time.Hour)), want: Idle},
		{name: "a question just under 48 hours holds the turn", task: startedTask(asked(true, 47*time.Hour)), want: Mine},
		{name: "all actions are listed in page order", task: startedTask(stage(2)), facts: model.Facts{
			PullRequests:     []model.PullRequest{pr("m", model.PRApproved), pr("r", model.PRReady), pr("p", model.PRPublished)},
			ReviewerThreads:  []model.ReviewerThread{draftThread("p")},
			Questions:        []model.Question{{ID: "q", Task: "T-1", Status: model.QuestionOpen}},
			OutgoingMessages: []model.OutgoingMessage{{ID: "m", Task: "T-1", Status: "ready"}},
		}, want: Mine, text: "Review and approve", kinds: "review reply merge answer send"},
		{name: "mine wins over a problem, and the problem is still shown", task: startedTask(stage(3)), facts: model.Facts{
			PullRequests:     []model.PullRequest{pr("a", model.PRPublished, ci(model.CIFail))},
			OutgoingMessages: []model.OutgoingMessage{{ID: "m", Task: "T-1", Status: "ready"}},
		}, want: Mine, kinds: "send"},
		{name: "a pull request problem is the task's problem", task: startedTask(stage(3)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRPublished, conflict)}}, want: Problem, text: "conflicts with main"},
		{name: "the task's own problem", task: startedTask(func(t *model.Task) { t.Problem = "Tests failed" }), want: Problem, text: "Tests failed"},
		{name: "a problem wins over a running agent", task: startedTask(func(t *model.Task) { t.Problem = "Tests failed" }), facts: model.Facts{Assistant: agentOn("T-1")}, want: Problem},
		{name: "an agent really running is the assistant's turn", task: startedTask(), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRDraft)}, Assistant: agentOn("T-1")}, want: Assistant, text: "Writing tests"},
		{name: "an agent on another task is not work on this one", task: startedTask(), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRDraft)}, Assistant: agentOn("T-9")}, want: Idle},
		{name: "a paused assistant runs nothing", task: startedTask(), facts: model.Facts{Assistant: model.Assistant{Paused: true, Agents: agentOn("T-1").Agents}}, want: Idle},
		{name: "a draft alone is not work", task: startedTask(), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRDraft)}}, want: Idle, text: "Waiting for a restart"},
		{name: "requested changes alone are not work", task: startedTask(stage(3)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRChanges)}}, want: Idle, text: "Paused"},
		{name: "a running agent wins over an awaited decision", task: startedTask(awaiting), facts: model.Facts{Assistant: agentOn("T-1")}, want: Assistant},
		{name: "an awaited decision", task: startedTask(awaiting), want: Decision, text: "Waiting for Rosa Lin to decide the launch date"},
		{name: "a decision wins over waiting colleagues", task: startedTask(stage(3), awaiting), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRPublished)}}, want: Decision},
		{name: "a published pull request waits for colleagues", task: startedTask(stage(3)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRPublished)}}, want: Colleagues},
		{name: "everything merged but not released is idle", task: startedTask(stage(5)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRMerged)}}, want: Idle, text: "waiting for the release"},
		{name: "the assistant answered in the chat", task: startedTask(stage(2), asked(false, time.Hour)), want: Idle, text: "answered in the chat"},
		{name: "a plan waits for the owner's yes, however long", task: startedTask(stage(0), asked(true, 30*24*time.Hour), func(t *model.Task) { t.Plan = "1. Round half up." }), want: Mine, text: "Read the plan", kinds: "plan"},
		{name: "nobody is on it at an early stage", task: startedTask(stage(0)), want: Idle, text: "Waiting for a restart"},
		{name: "nobody is on it later", task: startedTask(stage(3)), want: Idle, text: "Nobody is on it"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.facts
			f.People = people()
			f.Tasks = []model.Task{c.task}
			got := NewIndex(&f, now).Task(&f.Tasks[0])
			if got.Turn != c.want {
				t.Fatalf("turn = %q (%s), want %q", got.Turn, got.Text, c.want)
			}
			if c.text != "" && !strings.Contains(got.Text, c.text) {
				t.Fatalf("text = %q, want it to contain %q", got.Text, c.text)
			}
			var kinds []string
			for _, a := range got.Actions {
				kinds = append(kinds, a.Kind)
			}
			if c.kinds != "" && strings.Join(kinds, " ") != c.kinds {
				t.Fatalf("actions = %v, want %q", kinds, c.kinds)
			}
			if c.want == Mine && got.Text != got.Actions[0].Text {
				t.Fatalf("headline %q is not the first action %q", got.Text, got.Actions[0].Text)
			}
		})
	}
}

func TestProblemIsShownNextToTheOwnersAction(t *testing.T) {
	f := &model.Facts{
		Tasks:            []model.Task{startedTask(stage(3))},
		PullRequests:     []model.PullRequest{pr("a", model.PRPublished, ci(model.CIFail))},
		OutgoingMessages: []model.OutgoingMessage{{ID: "m", Task: "T-1", Status: "ready"}},
	}
	got := NewIndex(f, now).Task(&f.Tasks[0])
	if got.Turn != Mine || !strings.Contains(got.Problem, "Checks are failing") {
		t.Fatalf("turn=%q problem=%q", got.Turn, got.Problem)
	}
}

// --- board column ---

func TestBoardColumn(t *testing.T) {
	cases := []struct {
		name  string
		task  model.Task
		facts model.Facts
		want  int
	}{
		{name: "closed tasks are not on the board", task: startedTask(stage(5), func(t *model.Task) { t.Closed = true }), want: -1},
		{name: "not started", task: model.Task{Key: "T-1", Stage: 3}, want: 0},
		{name: "planning without an agent is not started", task: startedTask(stage(0)), want: 0},
		{name: "planning with an agent is assistant works", task: startedTask(stage(0)), facts: model.Facts{Assistant: agentOn("T-1")}, want: 1},
		{name: "assistant works", task: startedTask(stage(1)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRDraft)}}, want: 1},
		{name: "stage 1 with a ready branch is the owner's review", task: startedTask(stage(1)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRReady), pr("b", model.PRDraft)}}, want: 2},
		{name: "not while a note is unfixed", task: startedTask(stage(1)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRReady)}, LineNotes: []model.LineNote{newNote("a")}}, want: 1},
		{name: "not while an agent runs", task: startedTask(stage(1)), facts: model.Facts{PullRequests: []model.PullRequest{pr("a", model.PRReady)}, Assistant: agentOn("T-1")}, want: 1},
		{name: "otherwise the stage", task: startedTask(stage(4)), want: 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.facts
			f.Tasks = []model.Task{c.task}
			if got := NewIndex(&f, now).Task(&f.Tasks[0]).Column; got != c.want {
				t.Fatalf("column = %d, want %d", got, c.want)
			}
		})
	}
}

// --- project progress, home, live line, my pull requests ---

func TestProjectProgress(t *testing.T) {
	mk := func(key string, stage int, started, closed bool) model.Task {
		return model.Task{Key: key, Project: "p", Stage: stage, Started: started, Closed: closed}
	}
	f := &model.Facts{
		Projects: []model.Project{{ID: "p"}, {ID: "empty"}},
		Tasks: []model.Task{
			mk("A", 5, true, true), mk("B", 5, true, false), mk("C", 3, true, false),
			mk("D", 2, true, false), mk("E", 0, true, false), mk("F", 0, false, false),
		},
		Questions: []model.Question{{ID: "q", Task: "D", Status: model.QuestionOpen}},
	}
	d := Derive(f, now)
	if got, want := d.Projects["p"], (Progress{Done: 1, InReview: 2, InProgress: 2, NotStarted: 1, Mine: 1}); got != want {
		t.Fatalf("progress = %+v, want %+v", got, want)
	}
	if _, ok := d.Projects["empty"]; !ok {
		t.Fatal("a project without tasks still has progress")
	}
}

func TestHomeFeedAndItsCounter(t *testing.T) {
	verdict := &model.Verdict{Kind: "approve", Time: now}
	f := &model.Facts{
		People: people(),
		Tasks:  []model.Task{startedTask(stage(2))},
		PullRequests: []model.PullRequest{
			pr("ready-1", model.PRReady), pr("ready-2", model.PRReady),
			pr("approved", model.PRApproved), pr("published", model.PRPublished),
		},
		ReviewerThreads:  []model.ReviewerThread{draftThread("published")},
		Questions:        []model.Question{{ID: "q1", Task: "T-1", Status: model.QuestionOpen}},
		OutgoingMessages: []model.OutgoingMessage{{ID: "m1", Task: "T-1", Status: "ready"}},
		ReviewRequests:   []model.ReviewRequest{{ID: "r1"}, {ID: "r2", Verdict: verdict}},
		Chat: model.Chat{Items: []model.ChatItem{
			{ID: "c1", Kind: "wants_reply"}, {ID: "c2", Kind: "answered_me"}, {ID: "c3", Kind: "wants_work"},
		}},
	}
	h := Derive(f, now).Home
	// one approval per task (not per branch), one reply, one question, one merge, one message, one review request
	if h.Count != 6 {
		t.Fatalf("count = %d, want 6 (%+v)", h.Count, h)
	}
	if len(h.Approvals) != 1 || len(h.Reviews) != 1 || h.Reviews[0] != "r1" {
		t.Fatalf("approvals=%v reviews=%v", h.Approvals, h.Reviews)
	}
	if len(h.Chat) != 2 || len(h.Work) != 1 {
		t.Fatalf("chat=%v work=%v: chat items are listed but not counted", h.Chat, h.Work)
	}
}

func TestAMessageAnsweredFromTheAppLeavesHome(t *testing.T) {
	later, earlier := now.Add(-time.Minute), now.Add(-3*time.Hour)
	f := &model.Facts{Chat: model.Chat{Items: []model.ChatItem{
		{ID: "answered", Kind: "wants_reply", Time: now.Add(-time.Hour), Reply: "On it", RepliedAt: &later},
		{ID: "wrote-again", Kind: "wants_reply", Time: now.Add(-time.Hour), Reply: "On it", RepliedAt: &earlier},
		{ID: "work", Kind: "wants_work", Time: now.Add(-time.Hour), Reply: "Will do", RepliedAt: &later},
	}}}
	h := Derive(f, now).Home
	if len(h.Chat) != 1 || h.Chat[0] != "wrote-again" {
		t.Fatalf("chat = %v, want only the message newer than my reply", h.Chat)
	}
	if len(h.Work) != 1 {
		t.Fatalf("work = %v: a request for work stays until a task covers it", h.Work)
	}
}

func TestAReactionAnswersAMessage(t *testing.T) {
	later := now.Add(-time.Minute)
	f := &model.Facts{Chat: model.Chat{Items: []model.ChatItem{
		{ID: "reacted", Kind: "answered_me", Time: now.Add(-time.Hour), Reaction: "👍", ReactedAt: &later},
		{ID: "open", Kind: "wants_reply", Time: now.Add(-time.Hour)},
	}}}
	if h := Derive(f, now).Home; len(h.Chat) != 1 || h.Chat[0] != "open" {
		t.Fatalf("chat = %v, want only the message without a reaction", h.Chat)
	}
}

func TestAMessageTheOwnerIsLookingAtStillWaits(t *testing.T) {
	later := now.Add(-time.Minute)
	f := &model.Facts{Chat: model.Chat{Items: []model.ChatItem{
		{ID: "eyes-in-app", Kind: "wants_reply", Time: now.Add(-2 * time.Hour), Reaction: "👀", ReactedAt: &later, Looking: true},
		{ID: "eyes-in-chat", Kind: "wants_reply", Time: now.Add(-time.Hour), Looking: true},
		{ID: "thumbs", Kind: "wants_reply", Time: now.Add(-time.Hour), Reaction: "👍", ReactedAt: &later},
	}}}
	if h := Derive(f, now).Home; strings.Join(h.Chat, ",") != "eyes-in-app,eyes-in-chat" {
		t.Fatalf("chat = %v, want both looked-at messages and not the answered one", h.Chat)
	}
}

func TestAHiddenMessageStaysAwayUntilThePersonWritesAgain(t *testing.T) {
	later, earlier := now.Add(-time.Minute), now.Add(-3*time.Hour)
	f := &model.Facts{Chat: model.Chat{Items: []model.ChatItem{
		{ID: "hidden", Kind: "answered_me", Time: now.Add(-time.Hour), HiddenAt: &later},
		{ID: "hidden-work", Kind: "wants_work", Time: now.Add(-time.Hour), HiddenAt: &later},
		{ID: "wrote-again", Kind: "wants_reply", Time: now.Add(-time.Hour), HiddenAt: &earlier},
	}}}
	h := Derive(f, now).Home
	if len(h.Chat) != 1 || h.Chat[0] != "wrote-again" || len(h.Work) != 0 {
		t.Fatalf("chat = %v, work = %v: want only the message newer than its hiding", h.Chat, h.Work)
	}
}

func TestHomeListsAPlanToApproveAndNotWhatWaitsForColleagues(t *testing.T) {
	planned := startedTask(stage(0), func(t *model.Task) {
		t.Key, t.Plan, t.LastAnswer = "T-2", "1. Round half up.", &model.LastAnswer{Time: ago(30 * 24 * time.Hour), Asks: true}
	})
	f := &model.Facts{
		People:       people(),
		Tasks:        []model.Task{startedTask(stage(3)), planned},
		PullRequests: []model.PullRequest{pr("asked", model.PRPublished), pr("gone", model.PRMerged)},
	}
	h := Derive(f, now).Home
	if len(h.Plans) != 1 || h.Plans[0] != "T-2" {
		t.Fatalf("plans = %v, want the task whose plan waits for the owner's yes", h.Plans)
	}
	if h.Count != 1 {
		t.Fatalf("count = %d, want 1: the plan waits for the owner, the reviewers do not", h.Count)
	}
}

func TestHomeListsPullRequestsWithAProblem(t *testing.T) {
	f := &model.Facts{
		People: people(),
		Tasks:  []model.Task{startedTask(stage(3))},
		PullRequests: []model.PullRequest{
			pr("red", model.PRPublished, ci(model.CIFail)), pr("clash", model.PRPublished, conflict),
			pr("fine", model.PRPublished), pr("gone", model.PRMerged, ci(model.CIFail)),
		},
	}
	h := Derive(f, now).Home
	if len(h.Problems) != 2 || h.Problems[0] != "red" || h.Problems[1] != "clash" {
		t.Fatalf("problems = %v, want the failing and the conflicting one", h.Problems)
	}
	if h.Count != 2 {
		t.Fatalf("count = %d, want 2: a problem waits for the owner", h.Count)
	}
}

func TestLiveLine(t *testing.T) {
	two := model.Assistant{Agents: []model.Agent{{ID: "a", Task: "T-1", Text: "Writing tests", Since: ago(time.Minute)}, {ID: "b", Task: "T-2", Text: "Fixing a note"}}}
	cases := []struct {
		name  string
		a     model.Assistant
		state string
		count int
	}{
		{"free", model.Assistant{}, "free", 0},
		{"working", two, "working", 2},
		{"paused wins over running agents", model.Assistant{Paused: true, Agents: two.Agents}, "paused", 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := Derive(&model.Facts{Assistant: c.a}, now).Live
			if l.State != c.state || l.Count != c.count {
				t.Fatalf("live = %+v", l)
			}
			if c.state == "working" && l.Text != "Writing tests" {
				t.Fatalf("text = %q", l.Text)
			}
		})
	}
}

func TestMyPullRequestGroups(t *testing.T) {
	cases := []struct {
		name  string
		pr    model.PullRequest
		facts model.Facts
		want  string
	}{
		{name: "failing checks", pr: pr("a", model.PRPublished, ci(model.CIFail)), want: "problem"},
		{name: "ready for my review", pr: pr("a", model.PRReady), want: "mine"},
		{name: "ready to merge", pr: pr("a", model.PRApproved), want: "merge"},
		{name: "waiting for reviewers", pr: pr("a", model.PRPublished), want: "waiting"},
		{name: "changes requested", pr: pr("a", model.PRChanges), want: "assistant"},
		{name: "a local draft the assistant is working on", pr: pr("a", model.PRDraft), facts: model.Facts{Assistant: agentOn("T-1")}, want: "assistant"},
		{name: "a local draft nobody is working on", pr: pr("a", model.PRDraft), want: "local"},
		{name: "merged is in no group", pr: pr("a", model.PRMerged), want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.facts
			f.PullRequests = []model.PullRequest{c.pr}
			if got := NewIndex(&f, now).PR(&f.PullRequests[0]).Group; got != c.want {
				t.Fatalf("group = %q, want %q", got, c.want)
			}
		})
	}
}

func TestHomeCountsPullRequestsNoTaskHolds(t *testing.T) {
	yours := func(p *model.PullRequest) { p.Task, p.Yours = "", true }
	f := &model.Facts{
		People: people(),
		Tasks:  []model.Task{startedTask(stage(3))},
		PullRequests: []model.PullRequest{
			pr("asked", model.PRChanges, yours, ci(model.CIOk)), pr("ready", model.PRApproved, yours, ci(model.CIOk)),
			pr("waiting", model.PRPublished, yours, ci(model.CIOk), reviewers(model.Reviewer{Person: "ben", Verdict: "silent"})), pr("red", model.PRPublished, yours, ci(model.CIFail)),
		},
	}
	h := Derive(f, now).Home
	if len(h.Pulls) != 2 || h.Pulls[0] != "asked" || h.Pulls[1] != "ready" || len(h.Problems) != 1 {
		t.Fatalf("pulls = %v, problems = %v: want the two that wait for the owner, and the failing one apart", h.Pulls, h.Problems)
	}
	if h.Count != 3 {
		t.Fatalf("count = %d, want 3", h.Count)
	}
}

func TestWhatTheBranchRulesWantDecidesWhoIsNext(t *testing.T) {
	yours := func(p *model.PullRequest) { p.Yours = true }
	rules := func(r string) func(*model.PullRequest) { return func(p *model.PullRequest) { p.Review = r } }
	cases := []struct {
		name      string
		pr        model.PullRequest
		want      Turn
		text      string
		mergeable bool
	}{
		{"no rule wants a review: no nag, ready to merge", pr("a", model.PRPublished, yours, rules("none"), ci(model.CIOk)), Mine, "No review is needed; ready to merge", true},
		{"no rule wants a review, checks still run", pr("a", model.PRPublished, yours, rules("none"), ci(model.CIRunning)), Colleagues, "checks are still running", false},
		{"no rule wants a review, but someone is asked", pr("a", model.PRPublished, yours, rules("none"), reviewers(model.Reviewer{Person: "ben", Verdict: "silent"})), Colleagues, "", false},
		{"the rules are not known: ask someone", pr("a", model.PRPublished, yours), Mine, "Nobody is asked to review it yet", false},
		{"the rules want more approvals than there are", pr("a", model.PRPublished, yours, rules("required"), reviewers(model.Reviewer{Person: "ben", Verdict: "approved"})), Mine, "more approvals", false},
		{"the rules want more, and someone is asked", pr("a", model.PRPublished, yours, rules("required"), reviewers(model.Reviewer{Person: "ben", Verdict: "silent"})), Colleagues, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &model.Facts{People: people(), PullRequests: []model.PullRequest{c.pr}}
			got := NewIndex(f, now).PR(&f.PullRequests[0])
			if got.Turn != c.want || !strings.Contains(got.Text, c.text) || got.Mergeable != c.mergeable {
				t.Fatalf("turn %q (%s), mergeable %v; want %q with %q, mergeable %v", got.Turn, got.Text, got.Mergeable, c.want, c.text, c.mergeable)
			}
			if strings.Contains(got.Text, "Nobody is asked") && c.pr.Review == "none" {
				t.Fatalf("a branch no rule guards is nagged: %s", got.Text)
			}
		})
	}
}

func TestHomeIsInTheOrderToDoThings(t *testing.T) {
	yours := func(updated time.Duration) func(*model.PullRequest) {
		return func(p *model.PullRequest) { p.Task, p.Yours, p.Updated = "", true, ago(updated) }
	}
	f := &model.Facts{
		People: people(),
		Tasks:  []model.Task{startedTask(stage(2))},
		PullRequests: []model.PullRequest{
			pr("ready", model.PRApproved, yours(30*time.Hour), ci(model.CIOk)),
			pr("red", model.PRPublished, yours(10*time.Hour), ci(model.CIFail)),
		},
		Questions:      []model.Question{{ID: "q1", Task: "T-1", Status: model.QuestionOpen, Asked: ago(50 * time.Hour)}},
		ReviewRequests: []model.ReviewRequest{{ID: "r1", Time: ago(time.Hour)}},
		Chat:           model.Chat{Items: []model.ChatItem{{ID: "c1", Kind: "wants_reply", Time: ago(2 * time.Hour)}}},
	}
	order := func() string {
		var s []string
		for _, r := range Derive(f, now).Home.Order {
			s = append(s, r.Kind+":"+r.ID)
		}
		return strings.Join(s, " ")
	}
	// what blocks others, the longest waiting first; then what is broken; then
	// what is close to done; then the rest, however long it waited
	if got, want := order(), "chat:c1 review:r1 problem:red pull:ready question:q1"; got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
	// a broken pull request a reviewer waits on blocks the reviewer too: it
	// comes with its comments, as old as the oldest, and once
	f.ReviewerThreads = []model.ReviewerThread{{ID: "t1", PR: "red", Person: "rosa", Status: model.ThreadOpen, DraftReply: "Sure.", Time: ago(3 * time.Hour)}}
	if got, want := order(), "problem:red chat:c1 review:r1 pull:ready question:q1"; got != want {
		t.Fatalf("order = %s, want %s", got, want)
	} // the chat keeps the app's order, a question before work asked, however
	// old each is: one block, as old as its oldest message
	f.Chat.Items = []model.ChatItem{
		{ID: "c1", Kind: "wants_reply", Time: ago(2 * time.Hour)},
		{ID: "w1", Kind: "wants_work", Time: ago(5 * time.Hour)},
		{ID: "c2", Kind: "answered_me", Time: ago(30 * time.Minute)},
	}
	if got, want := order(), "chat:c1 work:w1 chat:c2 problem:red review:r1 pull:ready question:q1"; got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
}
