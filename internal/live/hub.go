// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/diff"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/gitlab"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/repo"
	"github.com/vossforge/slackoff/internal/store"
)

// This file reads the owner's pull requests and the reviews asked of them
// from a code host and turns them into the app's facts. It only reads: what
// the owner changes there is in the file hostdo.go.
//
// What was read is kept in memory and reused: a page that asks gets the
// last reading at once, and a reading older than HubEvery is renewed in the
// background, one at a time. When the code host cannot be reached the last
// good reading stays and the next try comes after a full HubEvery. Nobody
// looking at the app means nobody asks the code host.

const (
	// HubEvery is how old what was read from a code host may be before it
	// is read again.
	HubEvery = 2 * time.Minute
	// MergedFor is how long a merged pull request is still asked about, so
	// its task can be shown as done.
	MergedFor = 14 * 24 * time.Hour
	// MaxHubDiffs is how many pull requests' changes are kept in memory.
	MaxHubDiffs = 24

	hubTimeout = 40 * time.Second

	noAnswer    = "%s could not be reached; this is the last reading."
	noAnswerYet = "%s could not be reached yet."
	// askedMissing: the rest was read, the reviews asked of the owner were not
	askedMissing = "The reviews asked of you could not be read from %s this time."
)

// site is one code host the app can be connected to.
type site struct {
	id, name string
	mark     string // what stands between a repository and a number in the name of a pull request
	reads    string // the access a token needs to read there
	writes   string // the access it needs to change things there
	hidden   string // why a repository may be hidden from a token that has the access
}

var sites = []site{
	{id: githubID, name: "GitHub", mark: "#", reads: "read access to Pull requests, Contents and Commit statuses for the repositories you work in",
		writes: "write access to Pull requests, and to Contents for merging", hidden: github.PendingNote},
	{id: gitlabID, name: "GitLab", mark: "!", reads: "the read_api scope", writes: "the api scope"},
}

func siteOf(id string) (site, bool) {
	for _, s := range sites {
		if s.id == id {
			return s, true
		}
	}
	return site{}, false
}

func (s site) noAccess() string {
	return "The saved " + s.name + " token may not read pull requests. Make one with " + s.reads + ", and connect again."
}

// pullID is the name the app gives a pull request it read from a code host.
func (s site) pullID(repo string, number int) string { return repo + s.mark + strconv.Itoa(number) }

// hub is what was last read from one code host.
type hub struct {
	pulls   host.Pulls
	tried   time.Time // when the last reading ended, good or not
	read    time.Time // when the last good reading ended
	loading bool
	asked   bool // the owner asked for this reading: the pages say it reads, unlike the quiet one every HubEvery
	problem string
	refused bool // the code host knows the token and does not let it read pull requests
	turn    int  // goes up when the connection changes: a reading begun before is dropped
	diffs   map[string]hubDiff
}

type hubDiff struct {
	commit string
	files  []model.DiffFile
}

func hubID(repo string, number int) string { return sites[0].pullID(repo, number) }

// client returns the code host behind a connection.
func (l *Live) client(id string) host.Client {
	if id == gitlabID {
		return l.o.GitLab(l.gitlabAddress())
	}
	return l.o.GitHub
}

// gitlabAddress is where the owner's GitLab lives.
func (l *Live) gitlabAddress() string {
	if address, ok, _ := l.o.Store.Meta(metaGitLab); ok && address != "" {
		return address
	}
	return gitlab.Address
}

// integration returns what is remembered about one connection.
func (l *Live) integration(id string) *store.Integration {
	list, _ := l.o.Store.Integrations()
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

// token opens the saved token of a connection. missing means there is none
// that can be opened; an error means the database could not be asked.
func (l *Live) token(id string) (token string, missing bool, err error) {
	sealed, ok, err := l.o.Store.Secret(id)
	if err != nil {
		return "", false, err
	}
	if !ok {
		return "", true, nil
	}
	plain, err := l.o.Vault.Open(id, sealed)
	if err != nil {
		return "", true, nil
	}
	return string(plain), false, nil
}

// connected says whether a code host can be read, and as whom.
func connected(s site, rec *store.Integration, now time.Time) (login string, ok bool) {
	if rec == nil || rec.Account == "" {
		return "", false
	}
	if status, _ := accessStatus(s, rec, now); status == model.AccessExpired {
		return "", false
	}
	return rec.Account, true
}

// forgetHub drops everything read from a code host: the connection changed.
func (l *Live) forgetHub(id string) {
	l.mu.Lock()
	l.hubs[id] = hub{turn: l.hubs[id].turn + 1}
	l.mu.Unlock()
}

// readHubs asks every connected code host now, all at once, and waits for
// the answers.
func (l *Live) readHubs() {
	each(sites, func(s site) { l.readHub(s.id) })
}

// readHub asks a code host now and waits for the answer, unless a reading
// is already under way.
func (l *Live) readHub(id string) {
	l.mu.Lock()
	h := l.hubs[id]
	busy, turn := h.loading, h.turn
	h.loading, h.asked = true, true
	l.hubs[id] = h
	l.mu.Unlock()
	if !busy {
		l.fetchHub(id, turn)
	}
}

// fetchHub does one reading that was marked as under way.
func (l *Live) fetchHub(id string, turn int) {
	s, _ := siteOf(id)
	now := l.o.Now().UTC()
	rec := l.integration(id)
	login, ok := connected(s, rec, now)

	var got host.Pulls
	token, missing, err := "", false, error(nil)
	if ok {
		if token, missing, err = l.token(id); err == nil && !missing {
			ctx, cancel := context.WithTimeout(context.Background(), hubTimeout)
			got, err = l.client(id).Pulls(ctx, token, login, now.Add(-MergedFor))
			cancel()
		}
	}
	if ok && (missing || errors.Is(err, host.ErrRejected)) { // the code host no longer accepts the token: say so on the connection
		l.hmu.Lock()
		l.mu.Lock()
		same := l.hubs[id].turn == turn
		l.mu.Unlock()
		if same { // a connection that was removed or made anew meanwhile is not this one
			rec.Status = model.AccessExpired
			_ = l.o.Store.SaveIntegration(*rec)
		}
		l.hmu.Unlock()
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.hubs[id]
	if h.turn != turn { // disconnected, connected anew or changed by the owner meanwhile: this answer is not the latest word
		return
	}
	h.loading, h.asked, h.tried = false, false, time.Now()
	var no host.Refused
	switch {
	case !ok || missing || errors.Is(err, host.ErrRejected): // show nothing stale
		h = hub{turn: turn + 1}
	case errors.Is(err, host.ErrRefused):
		h.pulls, h.read, h.problem, h.refused = host.Pulls{}, time.Time{}, s.noAccess(), true
	case errors.As(err, &no):
		h.pulls, h.read, h.problem, h.refused = host.Pulls{}, time.Time{}, no.Reason, true
	case err != nil:
		h.problem = fmt.Sprintf(noAnswer, s.name)
		if h.read.IsZero() {
			h.problem = fmt.Sprintf(noAnswerYet, s.name)
		}
	default:
		h.pulls, h.read, h.problem, h.refused = got, now, got.Note, false
	}
	l.hubs[id] = h
}

// hubNow returns the last reading and starts a new one in the background
// when it is old.
func (l *Live) hubNow(id string) hub {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.hubs[id]
	if !h.loading && (h.tried.IsZero() || time.Since(h.tried) > HubEvery) {
		h.loading = true
		l.hubs[id] = h
		go func(turn int) {
			l.fetchHub(id, turn)
			l.changed()
		}(h.turn)
	}
	return h
}

// --- a code host's words as the app's facts ---

// prState follows the rule for a pull request's state: merged; draft;
// changes requested; approved; otherwise published. A reviewer asked again
// after their review has not said anything yet. What the code host decided
// by the branch's rules wins over counting reviews: one approval where the
// rules want two is not approved, and changes asked by a reviewer who is
// asked again wait for that reviewer. Only where the code host decides
// nothing do the reviews themselves count.
func prState(p host.Pull, owner string) string {
	again := map[string]time.Time{} // asked right now, and since when
	for _, a := range p.Asked {
		again[strings.ToLower(a.Login)] = a.Since
	}
	pending, saidChanges, approvedBy := false, false, false
	botApproved, botChanges, humanApproved := false, false, false
	for _, r := range p.Reviews {
		if r.Bot {
			botApproved = botApproved || r.State == host.ReviewApproved
			botChanges = botChanges || r.State == host.ReviewChanges
			continue
		}
		if strings.EqualFold(r.Login, owner) {
			continue
		}
		humanApproved = humanApproved || r.State == host.ReviewApproved
		since, asked := again[strings.ToLower(r.Login)]
		asked = asked && (since.IsZero() || since.After(r.At))
		saidChanges = saidChanges || r.State == host.ReviewChanges
		pending = pending || (r.State == host.ReviewChanges && !asked)
		approvedBy = approvedBy || (r.State == host.ReviewApproved && !asked)
	}
	var changes, approved bool
	decision := p.Decision
	switch {
	case decision == host.ReviewApproved && botApproved && !humanApproved,
		decision == host.ReviewChanges && botChanges && !saidChanges:
		decision = "" // only an automation account said it: that is no person's word
	}
	switch decision {
	case host.ReviewChanges: // whoever asked is asked again; a team's or an unknown reviewer's word stands
		changes = pending || !saidChanges
	case host.ReviewApproved:
		approved = true
	case host.ReviewRequired:
		changes = pending
	default:
		changes, approved = pending, approvedBy
	}
	switch {
	case p.Merged:
		return model.PRMerged
	case p.Draft:
		return model.PRDraft
	case changes:
		return model.PRChanges
	case approved:
		return model.PRApproved
	}
	return model.PRPublished
}

var checkOrder = map[string]int{host.CheckFail: 0, host.CheckRunning: 1, host.CheckOk: 2, host.CheckSkipped: 3}

func prChecks(p host.Pull) model.CI {
	ci := model.CI{State: model.CINone, Checks: []model.Check{}}
	switch p.CI {
	case host.CheckOk:
		ci.State = model.CIOk
	case host.CheckFail:
		ci.State = model.CIFail
	case host.CheckRunning:
		ci.State = model.CIRunning
	}
	if p.ChecksHidden {
		ci.State = model.CIUnknown
	}
	ci.Again = p.Rerunnable()
	for _, c := range p.Checks {
		ci.Checks = append(ci.Checks, model.Check{Name: c.Name, State: c.State, Link: c.Link, Detail: c.Detail})
	}
	sort.SliceStable(ci.Checks, func(i, j int) bool { return checkOrder[ci.Checks[i].State] < checkOrder[ci.Checks[j].State] })
	return ci
}

// prReviewers follows the rule for reviewers: everyone asked right now is
// silent since they were asked, even if they reviewed before; the others
// carry the verdict of their latest review. The owner and automation
// accounts are left out.
func prReviewers(p host.Pull, owner string) []model.Reviewer {
	out := []model.Reviewer{}
	asked := map[string]bool{}
	for _, a := range p.Asked {
		if strings.EqualFold(a.Login, owner) {
			continue
		}
		asked[strings.ToLower(a.Login)] = true
		since := a.Since
		if since.IsZero() {
			since = p.Created
		}
		out = append(out, model.Reviewer{Person: a.Login, Verdict: "silent", Since: since})
	}
	for _, r := range p.Reviews {
		if r.Bot || strings.EqualFold(r.Login, owner) || asked[strings.ToLower(r.Login)] {
			continue
		}
		out = append(out, model.Reviewer{Person: r.Login, Verdict: r.State, Since: r.At})
	}
	return out
}

// prBots are the reviews of automation accounts that approve or ask for
// changes: shown apart and quietly, as no person's verdict.
func prBots(p host.Pull) []model.Reviewer {
	out := []model.Reviewer{}
	for _, r := range p.Reviews {
		if r.Bot && (r.State == host.ReviewApproved || r.State == host.ReviewChanges) {
			out = append(out, model.Reviewer{Person: r.Login, Verdict: r.State, Since: r.At})
		}
	}
	return out
}

// prThreads returns the conversations on the code that wait for the owner:
// not resolved, last word not the owner's, no automation account in it.
func prThreads(p host.Pull, owner, pr string) []model.ReviewerThread {
	var out []model.ReviewerThread
	for _, t := range p.Threads {
		if t.Resolved || t.Bot || t.Last == "" || strings.EqualFold(t.Last, owner) {
			continue
		}
		th := model.ReviewerThread{ID: t.ID, PR: pr, Person: t.Last, Text: t.Text, File: t.File, Line: t.Line, Status: model.ThreadOpen, Time: t.At, Link: t.Link}
		if t.Old { // the page shows threads on the new side only; this one is listed without a line
			th.Line = 0
		}
		for _, c := range t.Said {
			if c.Bot || strings.TrimSpace(c.Text) == "" || (c.Link != "" && c.Link == t.Link) {
				continue
			}
			th.Earlier = append(th.Earlier, model.AskComment{Person: c.Login, Text: c.Text, Time: c.At, Link: c.Link})
		}
		out = append(out, th)
	}
	return out
}

func hostedPull(s site, p host.Pull, owner string) model.PullRequest {
	return model.PullRequest{ID: s.pullID(p.Repo, p.Number), Number: p.Number, Kind: "code", Title: p.Title, Repo: p.Repo, State: prState(p, owner),
		CI: prChecks(p), Reviewers: prReviewers(p, owner), Bots: prBots(p), Conflict: p.Conflict && !p.Merged, Hold: p.Hold, Review: prRules(p), Link: p.Link, Head: p.Head, Base: p.Base,
		Description: p.Body, Yours: true, Host: s.name, Tip: p.HeadCommit, Updated: p.Updated, Changes: changesAsked(p, owner), CommitTitles: p.Commits,
		History: hostedCommits(p.History), HistoryCount: p.HistoryCount}
}

func hostedCommits(cs []host.Commit) []model.Commit {
	var out []model.Commit
	for _, c := range cs {
		out = append(out, model.Commit{Hash: c.Hash, Title: c.Title, Time: c.Time, Author: c.Author, Link: c.Link})
	}
	return out
}

// linked gives the folder's commits the code host's links and authors,
// where the code host has them.
func linked(cs, hosted []model.Commit) []model.Commit {
	for i, c := range cs {
		for _, o := range hosted {
			if len(c.Hash) >= 4 && len(o.Hash) >= 4 && (strings.HasPrefix(o.Hash, c.Hash) || strings.HasPrefix(c.Hash, o.Hash)) {
				cs[i].Link, cs[i].Author = o.Link, o.Author
				break
			}
		}
	}
	return cs
}

// maxAskThreads is how many open conversations a request for changes lists.
const maxAskThreads = 20

// changesAsked says what the latest reviewer who asked for changes asked:
// the summary of the review and the conversations on the code that are not
// resolved. Nil when nobody asks for changes, or once it is merged.
func changesAsked(p host.Pull, owner string) *model.ChangesAsk {
	if p.Merged {
		return nil
	}
	var r *host.Review
	for i := range p.Reviews {
		x := &p.Reviews[i]
		if x.State == host.ReviewChanges && !x.Bot && !strings.EqualFold(x.Login, owner) && (r == nil || x.At.After(r.At)) {
			r = x
		}
	}
	if r == nil {
		return nil
	}
	out := &model.ChangesAsk{Person: r.Login, Time: r.At, Summary: strings.TrimSpace(r.Text), Link: r.Link, Threads: []model.AskThread{}}
	for _, t := range p.Threads {
		if t.Resolved || len(out.Threads) == maxAskThreads {
			continue
		}
		th := model.AskThread{ID: t.ID, File: t.File, Line: t.Line, Code: t.Code, Link: t.Link, Comments: []model.AskComment{}}
		for _, c := range t.Said {
			if c.Bot || strings.TrimSpace(c.Text) == "" {
				continue
			}
			th.Comments = append(th.Comments, model.AskComment{Person: c.Login, Text: c.Text, Time: c.At, Link: c.Link})
		}
		if len(th.Comments) == 0 { // the conversation only an automation account had
			continue
		}
		if th.Comments[0].Link != "" {
			th.Link = th.Comments[0].Link
		}
		out.Threads = append(out.Threads, th)
	}
	return out
}

// prRules says what the branch's rules want of reviews, when the code host said.
func prRules(p host.Pull) string {
	switch {
	case !p.Ruled:
		return ""
	case p.Decision == host.ReviewRequired:
		return "required"
	case p.Decision == "":
		return "none"
	}
	return ""
}

var stageOf = map[string]int{model.PRDraft: 1, model.PRPublished: 3, model.PRChanges: 3, model.PRApproved: 4, model.PRMerged: 5}

// hostedRepos says which of the owner's repositories live on a code host:
// the folder's name -> its name there, lower case.
func (l *Live) hostedRepos(s site) map[string]string {
	out := map[string]string{}
	there := ""
	if s.id == gitlabID {
		there = gitlab.Host(l.gitlabAddress())
	}
	for _, r := range l.repositories() {
		switch {
		case s.id == githubID && r.GitHub != "":
			out[r.Name] = strings.ToLower(r.GitHub)
		case s.id == gitlabID && there != "" && r.OriginHost == there:
			out[r.Name] = strings.ToLower(r.OriginPath)
		}
	}
	return out
}

// taskPulls says which task holds which pull request of a code host: a
// task's branch is the head of its pull request in the repository its
// folder was cloned from. The key is the repository's name there, lower
// case, a line break, and the branch.
func (l *Live) taskPulls(s site) map[string]store.Task {
	hosted := l.hostedRepos(s)
	out := map[string]store.Task{}
	tasks, _ := l.o.Store.Tasks()
	for _, t := range tasks {
		if name := hosted[t.Repo]; name != "" && t.Branch != "" {
			out[name+"\n"+t.Branch] = t
		}
	}
	return out
}

func pullKey(p host.Pull) string { return strings.ToLower(p.Repo) + "\n" + p.Head }

// codeHost adds what the connected code hosts say to the facts: the state
// of the pull requests the tasks already have, the owner's other open pull
// requests, and the reviews asked of the owner.
func (l *Live) codeHost(f *model.Facts, in *Inputs) {
	seen, refused, noRead := 0, 0, ""
	for _, s := range sites {
		owner, ok := connected(s, l.integration(s.id), f.FetchedAt)
		if !ok {
			continue
		}
		h := l.hubNow(s.id)
		seen++
		if h.refused {
			refused++
			noRead = strings.TrimSpace(noRead + " " + h.problem)
		}
		state := model.CodeHost{Problem: h.problem, Reading: h.loading && h.read.IsZero()}
		if h.pulls.AskedMissing {
			state.Asked = fmt.Sprintf(askedMissing, s.name)
		}
		if !h.read.IsZero() {
			state.ReadAt = &h.read
		}
		if f.CodeHost == nil {
			f.CodeHost = &state
		} else { // two code hosts: the page shows the older reading and every problem
			f.CodeHost.Reading = f.CodeHost.Reading || state.Reading
			if state.ReadAt != nil && (f.CodeHost.ReadAt == nil || state.ReadAt.Before(*f.CodeHost.ReadAt)) {
				f.CodeHost.ReadAt = state.ReadAt
			}
			if state.Problem != "" {
				f.CodeHost.Problem = strings.TrimSpace(f.CodeHost.Problem + " " + state.Problem)
			}
			if state.Asked != "" {
				f.CodeHost.Asked = strings.TrimSpace(f.CodeHost.Asked + " " + state.Asked)
			}
		}
		l.lay(f, s, h, owner)
	}
	if seen > 0 && refused == seen {
		in.PullsRefused = noRead
	}
	if f.CodeHost != nil {
		f.CodeHost.Names = strings.Join(in.Hosts, " and ")
	}
	f.ClosedPulls = l.closedPulls(f)

	// A pull request comes after the open one of the same repository whose branch it merges into.
	heads := map[string]string{}
	for _, pr := range f.PullRequests {
		if pr.Yours && pr.State != model.PRMerged {
			heads[pr.Repo+"\n"+pr.Head] = pr.ID
		}
	}
	for i := range f.PullRequests {
		if pr := &f.PullRequests[i]; pr.Yours && pr.State != model.PRMerged {
			if before := heads[pr.Repo+"\n"+pr.Base]; before != pr.ID {
				pr.After = before
			}
		}
	}
}

// lay puts one code host's reading over the facts.
func (l *Live) lay(f *model.Facts, s site, h hub, owner string) {
	taskOf := l.taskPulls(s)
	known := map[string]bool{}
	for _, r := range f.Repositories {
		known[r.Name] = true
	}
	skipped, replies := l.skippedThreads(), l.suggestedReplies()

	// put lays one pull request over the facts: over its task's local branch when it has one.
	put := func(p host.Pull) {
		pr := hostedPull(s, p, owner)
		t, mine := taskOf[pullKey(p)]
		if mine {
			pr.ID, pr.Task, pr.Repo = prID(t), t.Key, t.Repo
		} else if !known[p.Repo] {
			known[p.Repo] = true
			f.Repositories = append(f.Repositories, model.Repository{Name: p.Repo, Kind: "code", DefaultBranch: p.DefaultBranch})
		}
		at := -1
		for i := range f.PullRequests {
			if f.PullRequests[i].ID == pr.ID {
				at = i
			}
		}
		if at < 0 {
			if r, ok := l.localRepo(found{site: s, pull: p}); ok && pr.State != model.PRMerged {
				pr.Commits, pr.ToPush = shownCommits(l.ownCommits(r, p.Head, p.Base))
				pr.Commits = linked(pr.Commits, pr.History)
			}
			f.PullRequests = append(f.PullRequests, pr)
		} else {
			local := f.PullRequests[at]
			pr.Tip = local.Tip // the changes shown are the ones in the task's folder
			pr.Commits, pr.ToPush = linked(slices.Clone(local.Commits), pr.History), local.ToPush
			if pr.Description == "" {
				pr.Description = local.Description
			}
			// The folder holds commits the code host has not seen, such as a fix for what a reviewer said:
			// the code host stands on what was last pushed from here, and the folder has moved on.
			if s := l.look(t, false); pr.State != model.PRMerged && s.sent != "" && s.sent == p.HeadCommit && s.Tip != s.sent {
				pr.Unpublished, pr.Approved, pr.Publish = "working", local.Approved, local.Publish
				if local.State == model.PRReady {
					pr.Unpublished = "ready"
				}
			}
			f.PullRequests[at] = pr
		}
		if pr.State != model.PRMerged {
			for _, th := range prThreads(p, owner, pr.ID) {
				if at, ok := skipped[th.ID]; ok && !th.Time.After(at) { // the owner decided not to answer what was said until then
					continue
				}
				if r, ok := replies[th.ID]; ok && !th.Time.After(r.At) { // the assistant suggested it for what was said last
					th.DraftReply = r.Text
					// the fix it speaks of is still only in the task's folder: the code host's head does not hold it
					th.FixPending = mine && r.Commit != "" && !repo.Contains(l.folder(t.Key), p.HeadCommit, r.Commit)
				}
				f.ReviewerThreads = append(f.ReviewerThreads, th)
			}
		}
		if mine {
			for i := range f.Tasks {
				if tk := &f.Tasks[i]; tk.Key == t.Key {
					tk.Stage, tk.Closed = stageOf[pr.State], tk.Closed || pr.State == model.PRMerged
					if pr.State == model.PRMerged && tk.Closing != nil && tk.Closing.Safe {
						tk.Closing = closing(t, l.look(t, false), true)
					}
				}
			}
		}
	}
	// the others are kept for the task they name, in any repository, and shown only there
	other := func(p host.Pull) { f.OtherPulls = append(f.OtherPulls, hostedPull(s, p, owner)) }
	for _, p := range h.pulls.Merged { // merged ones first: an open pull request of the same branch is the newer truth
		if _, mine := taskOf[pullKey(p)]; mine {
			put(p)
		} else {
			other(p)
		}
	}
	// on GitHub, only the repositories the owner works on are shown; what a task holds always is
	worked := l.workedOn(s)
	for _, p := range h.pulls.Mine {
		if _, mine := taskOf[pullKey(p)]; mine || worked(p.Repo) {
			put(p)
		} else {
			other(p)
		}
	}

	notes, shown := l.reviewNotes(), l.askedIn(s)
	for _, p := range h.pulls.Asked {
		if strings.EqualFold(p.Author, owner) || !shown(p.Repo) { // asked of the owner: shown in any repository not hidden
			continue
		}
		asked := p.Updated
		for _, a := range p.Asked {
			if strings.EqualFold(a.Login, owner) && !a.Since.IsZero() {
				asked = a.Since
			}
		}
		r := model.ReviewRequest{ID: s.pullID(p.Repo, p.Number), Repo: p.Repo, Number: p.Number, Author: p.Author,
			Title: p.Title, Description: p.Body, Head: p.Head, Base: p.Base, HeadCommit: p.HeadCommit, Status: "new", Time: asked,
			Drafts: []model.DraftComment{}, Link: p.Link, Host: s.name, Tickets: []string{}, ForTeam: p.ForTeam}
		notes[r.ID].lay(&r, l.answering(reviewScope(r.ID)))
		f.ReviewRequests = append(f.ReviewRequests, r)
	}
}

// found is a pull request of the last reading, and where it was read.
type found struct {
	site  site
	pull  host.Pull
	owner string // the owner's login there
	turn  int
}

// pulled looks a pull request up in what was last read: one of the owner's
// (by its own name or by its task's) when asked is false, one the owner is
// asked to review otherwise.
func (l *Live) pulled(id string, asked bool) (found, bool) {
	now := l.o.Now().UTC()
	for _, s := range sites {
		owner, ok := connected(s, l.integration(s.id), now)
		if !ok {
			continue
		}
		var tasks map[string]store.Task
		if !asked {
			tasks = l.taskPulls(s)
		}
		worked := l.workedOn(s)
		if asked {
			worked = l.askedIn(s)
		}
		l.mu.Lock()
		h := l.hubs[s.id]
		list := h.pulls.Mine
		if asked {
			list = h.pulls.Asked
		}
		var hit *host.Pull
		for i := range list {
			p := &list[i]
			// what is not shown can't be opened or acted on either: on GitHub, a
			// repository the owner does not work on, unless a task holds it, or
			// for a review asked of the owner, one the owner hid
			if t, mine := tasks[pullKey(*p)]; mine && prID(t) == id {
				hit = p
			} else if s.pullID(p.Repo, p.Number) == id && (mine || worked(p.Repo)) {
				hit = p
			}
		}
		l.mu.Unlock()
		if hit != nil {
			return found{site: s, pull: *hit, owner: owner, turn: h.turn}, true
		}
	}
	return found{}, false
}

// hubDiff returns the changes of a pull request read from a code host: one
// of the owner's that no task holds, or one the owner is asked to review.
// They are read once per commit.
func (l *Live) hubDiff(id string) ([]model.DiffFile, bool) {
	at, ok := l.pulled(id, false)
	if !ok {
		if at, ok = l.pulled(id, true); !ok {
			return nil, false
		}
	}
	p := at.pull
	l.mu.Lock()
	kept, ok := l.hubs[at.site.id].diffs[id]
	l.mu.Unlock()
	if ok && kept.commit == p.HeadCommit {
		return kept.files, true
	}

	token, missing, err := l.token(at.site.id)
	if err != nil || missing {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), hubTimeout)
	defer cancel()
	text, err := l.client(at.site.id).Diff(ctx, token, p.Repo, p.Number)
	if err != nil {
		return nil, false
	}
	files := diff.Parse(text)

	l.mu.Lock()
	if h := l.hubs[at.site.id]; h.turn == at.turn {
		if h.diffs == nil || len(h.diffs) >= MaxHubDiffs {
			h.diffs = map[string]hubDiff{}
		}
		h.diffs[id] = hubDiff{commit: p.HeadCommit, files: files}
		l.hubs[at.site.id] = h
	}
	l.mu.Unlock()
	return files, true
}
