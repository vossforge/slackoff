// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package rules derives meaning from facts: whose turn it is on a pull
// request and on a task, what must merge first, where a task sits on the
// board, and what is waiting for the owner. Every function is pure: the same
// facts and the same moment always give the same answer, whatever the data
// source is.
package rules

import (
	"fmt"
	"slices"
	"sort"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vossforge/slackoff/internal/model"
)

// Turn says who has to act next.
type Turn string

const (
	Mine       Turn = "mine"
	Assistant  Turn = "assistant"
	Colleagues Turn = "colleagues"
	Decision   Turn = "decision"
	Problem    Turn = "problem"
	NotStarted Turn = "not_started"
	Idle       Turn = "idle"
	Done       Turn = "done"
)

// AnswerWindow is how long a question at the end of the assistant's latest
// answer keeps the turn with the owner.
const AnswerWindow = 48 * time.Hour

// Groups of the "my pull requests" list, in display order.
var PRGroups = []string{"problem", "mine", "merge", "waiting", "draft", "assistant", "local"}

// PRView is what the rules say about one pull request.
type PRView struct {
	Turn         Turn       `json:"turn"`
	Text         string     `json:"text"`
	Since        *time.Time `json:"since,omitempty"`
	MergeFirst   []string   `json:"mergeFirst"`
	Mergeable    bool       `json:"mergeable"`
	MergeBlock   string     `json:"mergeBlock,omitempty"`
	UnfixedNotes int        `json:"unfixedNotes"`
	Group        string     `json:"group"`
	// Tickets are the tracker tickets it is for, the one it is shown under
	// first; empty when it names none.
	Tickets []string `json:"tickets,omitempty"`
}

// Action is one thing the owner can do on a task.
type Action struct {
	Kind string `json:"kind"` // review, publish, reply, changes, merge, answer, send, plan, chat
	Text string `json:"text"`
	PR   string `json:"pr,omitempty"`
	Ref  string `json:"ref,omitempty"`
}

// TaskView is what the rules say about one task.
type TaskView struct {
	Turn    Turn       `json:"turn"`
	Text    string     `json:"text"`
	Since   *time.Time `json:"since,omitempty"`
	Actions []Action   `json:"actions"`
	Problem string     `json:"problem,omitempty"`
	Column  int        `json:"column"` // -1 not on the board, 0 not started, 1 to 5 the stage
	Running bool       `json:"running"`
	// Latest is when something last happened to the task (latest.go):
	// tasks are listed newest first by it.
	Latest *time.Time `json:"latest,omitempty"`
	// Pulls are its pull requests in every repository; Repos counts those
	// repositories, and PullsOff says when the task and they disagree.
	Pulls    []TaskPull `json:"pulls,omitempty"`
	Repos    int        `json:"repos,omitempty"`
	PullsOff string     `json:"pullsOff,omitempty"`
}

// Progress counts the tasks of one project.
type Progress struct {
	Done       int `json:"done"`
	InReview   int `json:"inReview"`
	InProgress int `json:"inProgress"`
	NotStarted int `json:"notStarted"`
	Mine       int `json:"mine"`
}

// Home lists, by id, everything that waits for the owner.
type Home struct {
	Chat      []string `json:"chat"`      // chat items that want a reply or answered the owner
	Work      []string `json:"work"`      // chat items asking for work no task covers
	Reviews   []string `json:"reviews"`   // review requests without the owner's verdict
	Questions []string `json:"questions"` // the assistant's questions
	Approvals []string `json:"approvals"` // tasks with changes ready for the owner's review
	Messages  []string `json:"messages"`  // messages drafted for colleagues
	Replies   []string `json:"replies"`   // reviewer threads with a drafted reply
	Merges    []string `json:"merges"`    // pull requests ready to merge
	Problems  []string `json:"problems"`  // open pull requests with failing checks or a conflict
	Pulls     []string `json:"pulls"`     // pull requests no task holds that wait for the owner
	Plans     []string `json:"plans"`     // tasks whose plan waits for the owner's yes
	Count     int      `json:"count"`
	// Order is all of the above in the order to do them (see rank).
	Order []Ranked `json:"order"`
}

// Ranked is one thing on Home.
type Ranked struct {
	// Kind is chat, work, review, replies, problem, merge, pull, approval,
	// plan, question or message: the list above it comes from.
	Kind string `json:"kind"`
	ID   string `json:"id"` // for replies, the pull request they are on
}

// Live is the one always-visible line about the assistant.
type Live struct {
	State string     `json:"state"` // paused, free, working
	Text  string     `json:"text,omitempty"`
	Task  string     `json:"task,omitempty"`
	Since *time.Time `json:"since,omitempty"`
	Count int        `json:"count"`
}

// Derived is everything computed from one set of facts.
type Derived struct {
	PRs      map[string]PRView   `json:"prs"`
	Tasks    map[string]TaskView `json:"tasks"`
	Projects map[string]Progress `json:"projects"`
	Home     Home                `json:"home"`
	Live     Live                `json:"live"`
}

// Index prepares facts for the rules.
type Index struct {
	f            *model.Facts
	now          time.Time
	prs          map[string]*model.PullRequest
	byTask       map[string][]*model.PullRequest
	newNotes     map[string]int
	draftThreads map[string][]*model.ReviewerThread
	openThreads  map[string][]*model.ReviewerThread
	running      map[string]*model.Agent
	people       map[string]string
	tickets      map[string][]string // PullTickets, found once when first asked
}

// NewIndex builds an index over facts as seen at the moment now.
func NewIndex(f *model.Facts, now time.Time) *Index {
	ix := &Index{
		f: f, now: now,
		prs:          map[string]*model.PullRequest{},
		byTask:       map[string][]*model.PullRequest{},
		newNotes:     map[string]int{},
		draftThreads: map[string][]*model.ReviewerThread{},
		openThreads:  map[string][]*model.ReviewerThread{},
		running:      map[string]*model.Agent{},
		people:       map[string]string{},
	}
	for i := range f.PullRequests {
		pr := &f.PullRequests[i]
		ix.prs[pr.ID] = pr
		ix.byTask[pr.Task] = append(ix.byTask[pr.Task], pr)
	}
	for _, n := range f.LineNotes {
		if n.Status == model.NoteNew {
			ix.newNotes[n.PR]++
		}
	}
	for i := range f.ReviewerThreads {
		t := &f.ReviewerThreads[i]
		if t.Status == model.ThreadOpen {
			ix.openThreads[t.PR] = append(ix.openThreads[t.PR], t)
			if t.DraftReply != "" {
				ix.draftThreads[t.PR] = append(ix.draftThreads[t.PR], t)
			}
		}
	}
	if !f.Assistant.Paused {
		for i := range f.Assistant.Agents {
			a := &f.Assistant.Agents[i]
			if a.Task != "" {
				ix.running[a.Task] = a
			}
		}
	}
	for _, p := range f.People {
		ix.people[p.ID] = p.Name
	}
	return ix
}

func (ix *Index) name(id string) string {
	if n := ix.people[id]; n != "" {
		return n
	}
	return id
}

// MergeFirst lists the pull requests that must merge before pr: every
// unmerged one earlier in its chain and, for a pull request that is not
// code, the unmerged code pull requests of the same task.
func (ix *Index) MergeFirst(pr *model.PullRequest) []string {
	out := []string{}
	seen := map[string]bool{pr.ID: true}
	for cur := ix.prs[pr.After]; cur != nil && !seen[cur.ID]; cur = ix.prs[cur.After] {
		seen[cur.ID] = true
		if cur.State != model.PRMerged {
			out = append(out, cur.ID)
		}
	}
	if pr.Kind != "code" {
		for _, other := range ix.byTask[pr.Task] {
			if other.Kind == "code" && other.State != model.PRMerged && !seen[other.ID] {
				seen[other.ID] = true
				out = append(out, other.ID)
			}
		}
	}
	return out
}

// waitingThreads lists the reviewer threads of a pull request that wait
// for the owner: the ones with a drafted reply, or every open one when no
// assistant looks after the pull request.
func (ix *Index) waitingThreads(pr *model.PullRequest) []*model.ReviewerThread {
	if pr.Yours {
		return ix.openThreads[pr.ID]
	}
	return ix.draftThreads[pr.ID]
}

func ciPasses(pr *model.PullRequest) bool {
	return pr.CI.State == model.CIOk || pr.CI.State == model.CINone || pr.CI.State == model.CIUnknown || pr.CI.State == ""
}

// PR applies the whose-turn rules to one pull request; the first match wins.
func (ix *Index) PR(pr *model.PullRequest) PRView {
	v := PRView{MergeFirst: ix.MergeFirst(pr), UnfixedNotes: ix.newNotes[pr.ID]}
	// a pull request the branch's rules want no review for may merge as it is
	free := pr.State == model.PRPublished && pr.Number > 0 && pr.Review == "none" && len(pr.Reviewers) == 0
	// Mergeable is the one answer to "can the app merge it now": the Merge
	// button, the merge itself and every "ready to merge" go by it.
	v.Mergeable = (pr.State == model.PRApproved || free) && ciPasses(pr) && !pr.Conflict && len(v.MergeFirst) == 0 && pr.Unpublished == "" && pr.Hold == ""

	if (pr.State == model.PRApproved || free) && !v.Mergeable {
		v.MergeBlock = ix.mergeBlock(pr, v.MergeFirst)
	}

	threads := ix.waitingThreads(pr)
	switch {
	case pr.State == model.PRMerged:
		v.Turn, v.Text = Done, "Merged"
	case pr.Unpublished != "" && ix.running[pr.Task] != nil:
		v.Turn, v.Text = Assistant, "The assistant is changing it"
	case pr.Unpublished != "" && v.UnfixedNotes > 0:
		v.Turn, v.Text = Assistant, "The assistant is fixing "+plural(v.UnfixedNotes, "your note", "your %d notes")
	case pr.Unpublished == "ready" && pr.Approved:
		v.Turn, v.Text = Mine, "Approved; publish the new commits with the command shown here"
	case pr.Unpublished == "ready":
		v.Turn, v.Text = Mine, "The assistant changed it: review and approve"
	case pr.Unpublished != "":
		v.Turn, v.Text = Problem, "The assistant's new changes are not ready for your review"
	case pr.CI.State == model.CIFail:
		v.Turn, v.Text = Problem, "Checks are failing"
	case pr.Conflict:
		v.Turn, v.Text = Problem, "It conflicts with "+pr.Base
	case v.UnfixedNotes > 0:
		v.Turn, v.Text = Assistant, "The assistant is fixing "+plural(v.UnfixedNotes, "your note", "your %d notes")
	case pr.State == model.PRDraft && !pr.Yours:
		v.Turn, v.Text = Assistant, "The assistant is still working on it"
	case pr.State == model.PRReady && pr.Approved:
		v.Turn, v.Text = Mine, "Approved; publish it with the command shown here"
	case pr.State == model.PRReady:
		v.Turn, v.Text = Mine, "Review and approve"
	case len(threads) > 0:
		v.Turn, v.Text = Mine, "Reply to "+ix.name(threads[0].Person)
		if pr.Yours && len(threads) > 1 {
			v.Text += plural(len(threads)-1, " and to one more comment", " and to %d more comments")
		}
		v.Since = &threads[0].Time
	case pr.State == model.PRDraft:
		v.Turn, v.Text = Idle, "A draft: nobody is asked to review it yet"
	case pr.State == model.PRChanges && pr.Yours:
		v.Turn, v.Text = Mine, ix.whoAskedForChanges(pr)+" asked for changes"
	case pr.State == model.PRChanges:
		v.Turn, v.Text = Assistant, ix.whoAskedForChanges(pr)+" asked for changes; it is back with the assistant"
	case pr.State == model.PRPublished && pr.Number == 0:
		// Only the owner opens a pull request; until then nobody can review it.
		v.Turn, v.Text = Mine, "Published as a branch: open the pull request on the code host"
	case free && pr.Yours, free && !v.Mergeable:
		v.Turn, v.Text = mergeTurn(pr, v), "No review is needed; "+mergeText(v)
	case pr.State == model.PRPublished && len(pr.Reviewers) == 0 && pr.Yours && pr.Review != "none":
		// said only where a review is wanted, or where the code host does not say
		v.Turn, v.Text = Mine, "Nobody is asked to review it yet: ask someone"
	case pr.State == model.PRPublished && pr.Review == "required" && pr.Yours && !ix.anySilent(pr):
		v.Turn, v.Text = Mine, "The branch needs more approvals: ask someone"
	case pr.State == model.PRPublished:
		v.Turn = Colleagues
		v.Text, v.Since = ix.waitingForReviewers(pr)
	case pr.State == model.PRApproved:
		v.Turn, v.Text = mergeTurn(pr, v), "Approved; "+mergeText(v)
	default:
		v.Turn, v.Text = Idle, "Nobody is on it"
	}

	switch v.Turn {
	case Problem:
		v.Group = "problem"
	case Mine:
		v.Group = "mine"
		if v.Mergeable {
			v.Group = "merge"
		}
	case Colleagues:
		v.Group = "waiting"
	case Assistant, Idle:
		v.Group = "assistant"
		switch {
		case pr.Yours:
			v.Group = "draft"
		case pr.Number == 0 && ix.running[pr.Task] == nil:
			v.Group = "local"
		}
	}
	return v
}

// mergeBlock says, in a few words, why an approved pull request, or one
// that needs no review, cannot be merged from here yet.
func (ix *Index) mergeBlock(pr *model.PullRequest, first []string) string {
	switch {
	case pr.Unpublished != "":
		return "New commits are not published yet"
	case len(first) > 0:
		return fmt.Sprintf("“%s” must merge first", ix.title(first[0]))
	case pr.CI.State == model.CIFail:
		return "Checks are failing"
	case pr.Conflict:
		return "It conflicts with " + pr.Base
	case pr.Hold == "rights":
		return "Your token can't merge here"
	case pr.Hold == "checks":
		return "Waiting for required checks"
	case pr.CI.State == model.CIRunning:
		return "Checks are still running"
	case pr.Hold == "behind":
		return "It must be brought up to date with " + pr.Base + " first"
	case pr.Hold == "blocked":
		return "The branch's rules block merging it"
	case pr.Hold == "pending":
		host := pr.Host
		if host == "" {
			host = "the code host"
		}
		return "Waiting for " + host + " to check whether it can merge"
	}
	return "Checks are still running"
}

// mergeText is the end of the line of a pull request that may merge once
// nothing holds it: "ready to merge" only when the app can merge it.
func mergeText(v PRView) string {
	if v.Mergeable {
		return "ready to merge"
	}
	r, n := utf8.DecodeRuneInString(v.MergeBlock)
	return string(unicode.ToLower(r)) + v.MergeBlock[n:]
}

// mergeTurn is whose turn it is then: the owner's when it can merge, or
// when only the owner can free it (rights, an old branch, the branch's
// rules); the others' while it waits for something that comes by itself.
func mergeTurn(pr *model.PullRequest, v PRView) Turn {
	switch {
	case v.Mergeable:
		return Mine
	case len(v.MergeFirst) > 0, pr.CI.State == model.CIRunning, pr.Hold == "checks", pr.Hold == "pending":
		return Colleagues
	}
	return Mine
}

func (ix *Index) title(prID string) string {
	if pr := ix.prs[prID]; pr != nil {
		return pr.Title
	}
	return prID
}

func (ix *Index) whoAskedForChanges(pr *model.PullRequest) string {
	for _, r := range pr.Reviewers {
		if r.Verdict == "changes" {
			return ix.name(r.Person)
		}
	}
	return "A reviewer"
}

func (ix *Index) anySilent(pr *model.PullRequest) bool {
	for _, r := range pr.Reviewers {
		if r.Verdict == "silent" {
			return true
		}
	}
	return false
}

func (ix *Index) waitingForReviewers(pr *model.PullRequest) (string, *time.Time) {
	var silent []*model.Reviewer
	for i := range pr.Reviewers {
		if pr.Reviewers[i].Verdict == "silent" {
			silent = append(silent, &pr.Reviewers[i])
		}
	}
	switch {
	case len(pr.Reviewers) == 0:
		return "No reviewers yet", nil
	case len(silent) == 0:
		return "Waiting for the reviewers to finish", nil
	case len(silent) == 1:
		return "Waiting for " + ix.name(silent[0].Person), &silent[0].Since
	default:
		return fmt.Sprintf("Waiting for %s and %d more", ix.name(silent[0].Person), len(silent)-1), &silent[0].Since
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, n)
}

// QuestionIsOpen reports whether a question waits for the owner now: it is
// open, or it was snoozed and the snooze time has passed.
func QuestionIsOpen(q *model.Question, now time.Time) bool {
	switch q.Status {
	case model.QuestionOpen:
		return true
	case model.QuestionSnoozed:
		return q.SnoozedUntil == nil || !q.SnoozedUntil.After(now)
	}
	return false
}

// Task applies the whose-turn rules to one task.
func (ix *Index) Task(t *model.Task) TaskView {
	agent := ix.running[t.Key]
	v := TaskView{Actions: []Action{}, Running: agent != nil, Column: ix.column(t, agent != nil)}
	if t.Closed {
		v.Turn, v.Text = Done, "Done"
		return v
	}
	if !t.Started {
		v.Turn, v.Text = NotStarted, "Not started"
		return v
	}

	prs := ix.byTask[t.Key]
	views := make([]PRView, len(prs))
	for i, pr := range prs {
		views[i] = ix.PR(pr)
	}

	// Everything the owner can do, in the order it is offered on the task page.
	for i, pr := range prs {
		switch {
		case pr.State != model.PRReady && pr.Unpublished != "ready" || views[i].UnfixedNotes > 0 || views[i].Turn != Mine:
		case pr.Approved: // the owner's yes is given; publishing is the owner's too
			v.Actions = append(v.Actions, Action{Kind: "publish", PR: pr.ID, Text: "Publish “" + pr.Title + "” with the command on its page"})
		default:
			v.Actions = append(v.Actions, Action{Kind: "review", PR: pr.ID, Text: "Review and approve “" + pr.Title + "”"})
		}
	}
	for i, pr := range prs {
		if pr.State == model.PRMerged {
			continue
		}
		threads := ix.waitingThreads(pr)
		for _, th := range threads {
			v.Actions = append(v.Actions, Action{Kind: "reply", PR: pr.ID, Ref: th.ID, Text: "Reply to " + ix.name(th.Person) + " on “" + pr.Title + "”"})
		}
		if pr.Yours && pr.State == model.PRChanges && len(threads) == 0 && views[i].Turn == Mine {
			v.Actions = append(v.Actions, Action{Kind: "changes", PR: pr.ID, Text: views[i].Text + " on “" + pr.Title + "”"})
		}
	}
	for i, pr := range prs {
		if views[i].Mergeable {
			v.Actions = append(v.Actions, Action{Kind: "merge", PR: pr.ID, Text: "Merge “" + pr.Title + "”"})
		}
	}
	for i := range ix.f.Questions {
		q := &ix.f.Questions[i]
		if q.Task == t.Key && QuestionIsOpen(q, ix.now) {
			v.Actions = append(v.Actions, Action{Kind: "answer", Ref: q.ID, Text: "Answer: " + q.Text})
		}
	}
	for _, m := range ix.f.OutgoingMessages {
		if m.Task == t.Key && m.Status == "ready" {
			v.Actions = append(v.Actions, Action{Kind: "send", Ref: m.ID, Text: "Send the prepared message to " + ix.name(m.Person)})
		}
	}
	plan := t.Stage == 0 && t.Plan != "" && len(prs) == 0 // no code is written before the owner's yes, however long it takes
	if a := t.LastAnswer; a != nil && a.Asks && agent == nil && (plan || ix.now.Sub(a.Time) < AnswerWindow) {
		kind, text := "chat", "Answer the assistant in the chat"
		if plan {
			kind, text = "plan", "Read the plan: build it, or say what to change"
		}
		v.Actions = append(v.Actions, Action{Kind: kind, Text: text})
	}

	v.Problem = t.Problem
	for i, pr := range prs {
		if v.Problem == "" && views[i].Turn == Problem {
			v.Problem = views[i].Text + " on “" + pr.Title + "”"
		}
	}

	switch {
	case len(v.Actions) > 0:
		v.Turn, v.Text = Mine, v.Actions[0].Text
	case v.Problem != "":
		v.Turn, v.Text = Problem, v.Problem
	case agent != nil:
		v.Turn, v.Text, v.Since = Assistant, agent.Text, &agent.Since
	case t.Awaiting != nil:
		v.Turn, v.Since = Decision, &t.Awaiting.Since
		v.Text = "Waiting for " + ix.name(t.Awaiting.Who) + " to decide " + t.Awaiting.About
	default:
		for i := range prs {
			if views[i].Turn == Colleagues {
				v.Turn, v.Text, v.Since = Colleagues, views[i].Text, views[i].Since
				return v
			}
		}
		// the owner's own pull requests for its ticket, opened by hand: where they stand is where the task stands
		linked := ix.ticketPulls(t)
		for _, want := range []Turn{Problem, Mine, Colleagues} {
			for _, pr := range linked {
				if pr.State == model.PRMerged {
					continue
				}
				if pv := ix.PR(pr); pv.Turn == want {
					v.Turn, v.Text, v.Since = want, pv.Text+" on “"+pr.Title+"”", pv.Since
					return v
				}
			}
		}
		v.Turn, v.Text = Idle, idleText(t, append(slices.Clone(prs), linked...))
	}
	return v
}

// ticketPulls are the owner's pull requests that are for a task without
// the task holding them: opened by hand, they name its key or the tracker
// links them.
func (ix *Index) ticketPulls(t *model.Task) []*model.PullRequest {
	if ix.tickets == nil {
		ix.tickets = PullTickets(ix.f)
	}
	var out []*model.PullRequest
	named := keyPattern(t.Key)
	for _, list := range [][]model.PullRequest{ix.f.PullRequests, ix.f.OtherPulls} {
		for i := range list {
			p := &list[i]
			if p.Task == "" && p.State != model.PRClosed && (pullOf(p, t, named) || slices.Contains(ix.tickets[p.ID], t.Key)) {
				out = append(out, p)
			}
		}
	}
	return out
}

func idleText(t *model.Task, prs []*model.PullRequest) string {
	merged, paused := 0, false
	for _, pr := range prs {
		switch pr.State {
		case model.PRMerged:
			merged++
		case model.PRDraft, model.PRChanges:
			paused = true
		}
	}
	switch {
	case len(prs) > 0 && merged == len(prs):
		return "Everything is merged; waiting for the release"
	case t.Stage <= 1:
		return "Waiting for a restart"
	case paused:
		return "Paused; the assistant is not working on it"
	case t.LastAnswer != nil:
		return "The assistant answered in the chat"
	}
	return "Nobody is on it"
}

// column places a task on the project board.
func (ix *Index) column(t *model.Task, running bool) int {
	switch {
	case t.Closed:
		return -1
	case !t.Started, t.Stage == 0 && !running:
		return 0
	case t.Stage == 0:
		return 1
	case t.Stage == 1 && !running:
		ready, notes := false, 0
		for _, pr := range ix.byTask[t.Key] {
			ready = ready || pr.State == model.PRReady
			notes += ix.newNotes[pr.ID]
		}
		if ready && notes == 0 {
			return 2
		}
	}
	return t.Stage
}

// Derive computes everything the client shows from one set of facts. The
// tasks are settled first (see Settle): the facts given come back with the
// stage their pull requests show, as the clients read it there too.
func Derive(f *model.Facts, now time.Time) Derived {
	f.Tasks = Settle(f)
	ix := NewIndex(f, now)
	d := Derived{PRs: map[string]PRView{}, Tasks: map[string]TaskView{}, Projects: map[string]Progress{}}
	h := Home{Chat: []string{}, Work: []string{}, Reviews: []string{}, Questions: []string{}, Approvals: []string{}, Messages: []string{}, Replies: []string{}, Merges: []string{}, Problems: []string{}, Pulls: []string{}, Plans: []string{}}

	for _, p := range f.Projects {
		d.Projects[p.ID] = Progress{}
	}
	tickets := PullTickets(f)
	ix.tickets = tickets
	for i := range f.PullRequests {
		pr := &f.PullRequests[i]
		v := ix.PR(pr)
		v.Tickets = tickets[pr.ID]
		d.PRs[pr.ID] = v
		switch turn := d.PRs[pr.ID].Turn; {
		case turn == Problem:
			h.Problems = append(h.Problems, pr.ID)
		case turn == Mine && pr.Task == "": // a task counts its own pull request through its actions
			h.Pulls = append(h.Pulls, pr.ID)
		}
	}
	latest := latestActivity(f, now)
	for i := range f.Tasks {
		t := &f.Tasks[i]
		tv := ix.Task(t)
		if at, ok := latest[t.Key]; ok {
			tv.Latest = &at
		}
		tv.Pulls = taskPulls(f, t, tickets)
		tv.Repos, tv.PullsOff = PullRepos(tv.Pulls), PullsOff(t, tv.Pulls)
		d.Tasks[t.Key] = tv

		p := d.Projects[t.Project]
		switch {
		case t.Closed:
			p.Done++
		case !t.Started:
			p.NotStarted++
		case t.Stage >= 3:
			p.InReview++
		default:
			p.InProgress++
		}
		if tv.Turn == Mine {
			p.Mine++
		}
		d.Projects[t.Project] = p

		approval := false
		for _, a := range tv.Actions {
			switch a.Kind {
			case "review":
				approval = true
			case "reply":
				h.Replies = append(h.Replies, a.Ref)
			case "merge":
				h.Merges = append(h.Merges, a.PR)
			case "answer":
				h.Questions = append(h.Questions, a.Ref)
			case "send":
				h.Messages = append(h.Messages, a.Ref)
			case "plan":
				h.Plans = append(h.Plans, t.Key)
			}
		}
		if approval {
			h.Approvals = append(h.Approvals, t.Key)
		}
	}
	for _, c := range f.Chat.Items {
		if c.HiddenAt != nil && !c.HiddenAt.Before(c.Time) { // put away by the owner; a newer message shows it again
			continue
		}
		if c.Kind == "wants_work" {
			// once a task or a pull request of the owner's covers it, nothing is asked of them;
			// someone else's pull request to look at still is, whoever's its ticket is
			if c.PR == "" && (c.Task == "" || c.PRLink != "") {
				h.Work = append(h.Work, c.ID)
			}
		} else if !answered(c.RepliedAt, c.Time) && (c.Looking || !answered(c.ReactedAt, c.Time)) { // a reply or a reaction from the app: nothing waits; 👀 still waits
			h.Chat = append(h.Chat, c.ID)
		}
	}
	// the review asked longest ago waits longest, and comes first
	asked := make([]*model.ReviewRequest, 0, len(f.ReviewRequests))
	for i := range f.ReviewRequests {
		if f.ReviewRequests[i].Verdict == nil && !f.ReviewRequests[i].ForTeam { // one asked of a team is shown, quietly, and waits for nobody in particular
			asked = append(asked, &f.ReviewRequests[i])
		}
	}
	sort.SliceStable(asked, func(i, j int) bool { return asked[i].Time.Before(asked[j].Time) })
	for _, r := range asked {
		h.Reviews = append(h.Reviews, r.ID)
	}
	h.Order = rank(f, ix, d, h, now)
	h.Count = len(h.Approvals) + len(h.Replies) + len(h.Questions) + len(h.Merges) + len(h.Messages) + len(h.Reviews) + len(h.Problems) + len(h.Pulls) + len(h.Plans)
	d.Home = h

	d.Live = Live{State: "free", Count: len(f.Assistant.Agents)}
	switch {
	case f.Assistant.Paused:
		d.Live.State = "paused"
	case len(f.Assistant.Agents) > 0:
		a := f.Assistant.Agents[0]
		d.Live = Live{State: "working", Text: a.Text, Task: a.Task, Since: &a.Since, Count: len(f.Assistant.Agents)}
	}
	return d
}

// What comes first on Home, as the owner's "what next" skill says it
// (playbook/skills/next.md): what blocks other people (a review asked of
// the owner, a reviewer's or a colleague's question), then what is broken
// (failing checks, a conflict), then what is close to done (ready to
// merge, a change ready for the owner's review, the owner's own pull
// request that waits for the owner), then the rest; within each, what has
// waited longest first.
const (
	blocksOthers = iota
	broken
	closeToDone
	theRest
)

func rank(f *model.Facts, ix *Index, d Derived, h Home, now time.Time) []Ranked {
	type item struct {
		Ranked
		tier  int
		since time.Time
		// latest breaks a tie between tasks: the newer comes first
		latest time.Time
	}
	var all []item
	add := func(kind, id string, tier int, since time.Time) {
		if since.IsZero() || since.After(now) { // not known: as if it came just now
			since = now
		}
		var latest time.Time
		if kind == "approval" || kind == "plan" {
			if v := d.Tasks[id]; v.Latest != nil {
				latest = *v.Latest
			}
		}
		all = append(all, item{Ranked{kind, id}, tier, since, latest})
	}
	prs := map[string]*model.PullRequest{}
	for i := range f.PullRequests {
		prs[f.PullRequests[i].ID] = &f.PullRequests[i]
	}
	prSince := func(id string) time.Time {
		if v := d.PRs[id]; v.Since != nil {
			return *v.Since
		}
		if pr := prs[id]; pr != nil {
			return pr.Updated
		}
		return time.Time{}
	}
	// The chat keeps the order the app read it in (a question to the owner,
	// then work asked, then an answer; the longest waiting first): it is
	// ranked as one block, at the time of its oldest message.
	kind := map[string]string{}
	for _, id := range h.Chat {
		kind[id] = "chat"
	}
	for _, id := range h.Work {
		kind[id] = "work"
	}
	var block time.Time
	for _, c := range f.Chat.Items {
		if kind[c.ID] != "" && !c.Time.IsZero() && (block.IsZero() || c.Time.Before(block)) {
			block = c.Time
		}
	}
	for _, c := range f.Chat.Items {
		if k := kind[c.ID]; k != "" {
			add(k, c.ID, blocksOthers, block)
		}
	}
	for _, id := range h.Reviews {
		for _, r := range f.ReviewRequests {
			if r.ID == id {
				add("review", id, blocksOthers, r.Time)
			}
		}
	}
	// the comments waiting on one pull request are one thing, as old as the oldest
	threads := map[string]time.Time{}
	var order []string
	for _, id := range h.Replies {
		for _, th := range f.ReviewerThreads {
			if th.ID != id {
				continue
			}
			if at, ok := threads[th.PR]; !ok || th.Time.Before(at) {
				if !ok {
					order = append(order, th.PR)
				}
				threads[th.PR] = th.Time
			}
		}
	}
	for _, id := range h.Problems {
		if at, ok := threads[id]; ok { // broken, and a reviewer waits: it blocks them too
			delete(threads, id)
			add("problem", id, blocksOthers, at)
			continue
		}
		if pr := prs[id]; pr != nil && len(ix.waitingThreads(pr)) > 0 {
			add("problem", id, blocksOthers, oldest(ix.waitingThreads(pr)))
			continue
		}
		add("problem", id, broken, prSince(id))
	}
	for _, id := range order {
		if at, ok := threads[id]; ok {
			add("replies", id, blocksOthers, at)
		}
	}
	for _, id := range h.Merges {
		add("merge", id, closeToDone, prSince(id))
	}
	for _, id := range h.Pulls {
		tier := closeToDone
		since := prSince(id)
		if pr := prs[id]; pr != nil && len(ix.waitingThreads(pr)) > 0 { // a reviewer asked something
			tier, since = blocksOthers, oldest(ix.waitingThreads(pr))
		}
		add("pull", id, tier, since)
	}
	taskSince := func(key string) time.Time {
		if v := d.Tasks[key]; v.Since != nil {
			return *v.Since
		}
		return time.Time{}
	}
	for _, key := range h.Approvals {
		add("approval", key, closeToDone, taskSince(key))
	}
	for _, key := range h.Plans {
		add("plan", key, theRest, taskSince(key))
	}
	for _, id := range h.Questions {
		var at time.Time
		for _, q := range f.Questions {
			if q.ID == id {
				at = q.Asked
			}
		}
		add("question", id, theRest, at)
	}
	for _, id := range h.Messages {
		add("message", id, theRest, time.Time{})
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].tier != all[j].tier {
			return all[i].tier < all[j].tier
		}
		if !all[i].since.Equal(all[j].since) {
			return all[i].since.Before(all[j].since)
		}
		return all[i].latest.After(all[j].latest) // the rank gives no order: the newest first
	})
	out := make([]Ranked, 0, len(all))
	for _, it := range all {
		out = append(out, it.Ranked)
	}
	return out
}

// oldest is when the longest waiting of the comments came.
func oldest(threads []*model.ReviewerThread) time.Time {
	var at time.Time
	for _, th := range threads {
		if at.IsZero() || th.Time.Before(at) {
			at = th.Time
		}
	}
	return at
}

// answered says whether the owner's reply or reaction came after the message it belongs to.
func answered(at *time.Time, message time.Time) bool {
	return at != nil && at.After(message)
}
