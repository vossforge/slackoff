// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

// This file is what the owner changes on a code host from the app: a reply
// in a conversation on the code, a comment on a line, a review of a
// colleague's pull request, a merge, a request for reviewers. Every one of
// them happens only because the owner clicked, goes out under the owner's
// own token, and is tried once: when no answer comes the owner is told that
// the outcome is not known. No agent can reach any of this.

const (
	hostTimeout  = 60 * time.Second
	mergeTimeout = 120 * time.Second
	// hubSettle is how long after a change the code host is read again: its
	// own lists need a moment to catch up.
	hubSettle = 8 * time.Second

	// MaxDrafts is how many comments one review may hold.
	MaxDrafts = 200
	// MaxAsk is how many people one request for a review may name.
	MaxAsk = 15

	metaReviews = "reviews"
	metaSkipped = "threads.skipped"
	maxSkipped  = 500
)

// --- what the app remembers about the owner's reviews ---

type verdictNote struct {
	Kind   string    `json:"kind"`
	Time   time.Time `json:"time"`
	Commit string    `json:"commit"`
}

// reviewNote is what the app keeps about one review asked of the owner:
// the comments not posted yet, what the owner decided for which commit, and
// what the assistant wrote when the owner asked it to read the changes
// (file colleague.go).
type reviewNote struct {
	Drafts  []model.DraftComment `json:"drafts,omitempty"`
	Next    int                  `json:"next,omitempty"`
	Verdict *verdictNote         `json:"verdict,omitempty"`

	Status      string     `json:"status,omitempty"` // working, ready, error; empty when the assistant was not asked
	Started     *time.Time `json:"started,omitempty"`
	Commit      string     `json:"commit,omitempty"` // the commit the assistant read
	Explanation string     `json:"explanation,omitempty"`
	Summary     string     `json:"summary,omitempty"`   // a note for the author
	Knowledge   []string   `json:"knowledge,omitempty"` // the owner's notes that went with the review
}

// lay puts the note over a review request. A verdict counts only for the
// commit it was given for: new commits ask for a new review. What the
// assistant drafted for an earlier commit is held back for the same reason.
func (n reviewNote) lay(r *model.ReviewRequest, working bool) {
	stale := n.Commit != "" && n.Commit != r.HeadCommit
	for _, d := range n.Drafts {
		if d.Mine || !stale {
			r.Drafts = append(r.Drafts, d)
		}
	}
	if n.Verdict != nil && n.Verdict.Commit == r.HeadCommit {
		r.Verdict = &model.Verdict{Kind: n.Verdict.Kind, Time: n.Verdict.Time}
	}
	switch {
	case working:
		r.Status = "working"
	case n.Status == "working": // the app stopped while the assistant read
		r.Status = "error"
	case n.Status != "":
		r.Status = n.Status
	}
	r.KnowledgeNotes = n.Knowledge
	if n.Status != "" {
		r.ReviewStarted, r.Explanation, r.SummaryForAuthor = n.Started, n.Explanation, n.Summary
		r.Stale = stale && r.Status == "ready"
	}
}

func (l *Live) reviewNotes() map[string]reviewNote {
	out := map[string]reviewNote{}
	if text, ok, _ := l.o.Store.Meta(metaReviews); ok {
		_ = json.Unmarshal([]byte(text), &out)
	}
	return out
}

// saveReviewNotes keeps the notes that still say something: comments not
// posted, or a verdict or a review by the assistant young enough for its
// pull request to be still open.
func (l *Live) saveReviewNotes(notes map[string]reviewNote) error {
	old := l.o.Now().UTC().Add(-MergedFor)
	for id, n := range notes {
		if n.Verdict != nil && n.Verdict.Time.Before(old) {
			n.Verdict = nil
			notes[id] = n
		}
		if n.Status != "" && n.Started != nil && n.Started.Before(old) && len(n.Drafts) == 0 {
			n.Status, n.Started, n.Commit, n.Explanation, n.Summary, n.Knowledge = "", nil, "", "", "", nil
			notes[id] = n
		}
		if len(n.Drafts) == 0 && n.Verdict == nil && n.Status == "" && len(n.Knowledge) == 0 {
			delete(notes, id)
		}
	}
	text, err := json.Marshal(notes)
	if err == nil {
		err = l.o.Store.SetMeta(metaReviews, string(text))
	}
	if err != nil {
		return refuse("it could not be saved")
	}
	return nil
}

// skippedThreads says which conversations the owner decided not to answer,
// and what was the latest word there at that time.
func (l *Live) skippedThreads() map[string]time.Time {
	out := map[string]time.Time{}
	if text, ok, _ := l.o.Store.Meta(metaSkipped); ok {
		_ = json.Unmarshal([]byte(text), &out)
	}
	return out
}

// --- one change on a code host ---

// hostError says in the owner's words why a change did not happen.
func hostError(s site, err error) error {
	var no host.Refused
	switch {
	case err == nil:
		return nil
	case errors.Is(err, host.ErrRejected):
		return refuse("%s no longer accepts the saved token. Connect again with a new one.", s.name)
	case errors.Is(err, host.ErrNotAllowed), errors.Is(err, host.ErrRefused):
		return refuse("%s", strings.TrimSpace("The saved token may not do this. It needs "+s.writes+". Connect again with such a token, or do this on "+s.name+". "+s.hidden))
	case errors.As(err, &no):
		return refuse("%s refused: %s", s.name, no.Reason)
	}
	return refuse("No answer came from %s, so it is not known whether this went through. Look there before trying again.", s.name)
}

// change makes one change under the owner's token. When it did not go
// through, the code host is read again, so the page shows what is true.
func (l *Live) change(at found, timeout time.Duration, do func(ctx context.Context, c host.Client, token string) error) error {
	token, missing, err := l.token(at.site.id)
	if err != nil || missing {
		return refuse("%s is not connected", at.site.name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err = do(ctx, l.client(at.site.id), token); err == nil {
		return nil
	}
	if !errors.Is(err, host.ErrNotAllowed) {
		l.readHub(at.site.id)
	}
	return hostError(at.site, err)
}

// seen writes a change that went through into what is remembered of the
// last reading, so the page shows it at once. A reading that was under way
// is dropped, since it may be older than the change, and the next one comes
// after hubSettle.
func (l *Live) seen(at found, change func(p *host.Pull)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.hubs[at.site.id]
	fresh := func(list []host.Pull) []host.Pull { // somebody may still be reading the old list
		out := append([]host.Pull(nil), list...)
		for i := range out {
			if out[i].Repo == at.pull.Repo && out[i].Number == at.pull.Number {
				change(&out[i])
			}
		}
		return out
	}
	h.pulls.Mine, h.pulls.Asked = fresh(h.pulls.Mine), fresh(h.pulls.Asked)
	h.turn++
	h.loading, h.tried = false, time.Now().Add(hubSettle-HubEvery)
	l.hubs[at.site.id] = h
}

// --- the owner's own pull requests ---

// threadOf finds a conversation on the code of one of the owner's pull
// requests.
func (l *Live) threadOf(id string) (found, host.Thread, bool) {
	now := l.o.Now().UTC()
	for _, s := range sites {
		owner, ok := connected(s, l.integration(s.id), now)
		if !ok {
			continue
		}
		tasks, worked := l.taskPulls(s), l.workedOn(s)
		l.mu.Lock()
		h := l.hubs[s.id]
		for _, p := range h.pulls.Mine {
			if _, mine := tasks[pullKey(p)]; !mine && !worked(p.Repo) {
				continue // not shown, so not answered from here either
			}
			for _, t := range p.Threads {
				if t.ID == id {
					l.mu.Unlock()
					return found{site: s, pull: p, owner: owner, turn: h.turn}, t, true
				}
			}
		}
		l.mu.Unlock()
	}
	return found{}, host.Thread{}, false
}

const threadGone = "this conversation is no longer open; read the pull request again"

// replyThread posts the owner's answer in a conversation on the code.
func (l *Live) replyThread(a action.Action) error {
	text := strings.TrimSpace(a.Text)
	if text == "" {
		return refuse("the reply is empty")
	}
	l.wmu.Lock()
	defer l.wmu.Unlock()
	at, th, ok := l.threadOf(a.ID)
	if !ok || th.Resolved || at.pull.Merged {
		return refuse(threadGone)
	}
	return l.postReply(at, th, text)
}

// postReply posts the owner's reply in a conversation; l.wmu is held.
func (l *Live) postReply(at found, th host.Thread, text string) error {
	if err := l.change(at, hostTimeout, func(ctx context.Context, c host.Client, token string) error {
		return c.Reply(ctx, token, at.pull, th.ID, text)
	}); err != nil {
		return err
	}
	now := l.o.Now().UTC()
	l.seen(at, func(p *host.Pull) {
		p.Threads = append([]host.Thread(nil), p.Threads...)
		for i := range p.Threads {
			if p.Threads[i].ID == th.ID {
				p.Threads[i].Last, p.Threads[i].Text, p.Threads[i].At = at.owner, text, now
			}
		}
	})
	l.suggestReply(th.ID, replyNote{}) // answered: what the assistant suggested is no longer needed
	return nil
}

// skipThread takes a conversation off the owner's list without answering
// it. It comes back when somebody says something new there.
func (l *Live) skipThread(a action.Action) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	_, th, ok := l.threadOf(a.ID)
	if !ok || th.Resolved {
		return refuse(threadGone)
	}
	skipped := l.skippedThreads()
	skipped[th.ID] = th.At
	if len(skipped) > maxSkipped { // the oldest decisions go first
		ids := make([]string, 0, len(skipped))
		for id := range skipped {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return skipped[ids[i]].Before(skipped[ids[j]]) })
		for _, id := range ids[:len(skipped)-maxSkipped] {
			delete(skipped, id)
		}
	}
	text, err := json.Marshal(skipped)
	if err == nil {
		err = l.o.Store.SetMeta(metaSkipped, string(text))
	}
	if err != nil {
		return refuse("it could not be saved")
	}
	l.suggestReply(th.ID, replyNote{})
	return nil
}

// ownPull finds one of the owner's pull requests on a code host, or says
// why nothing can be done with it there.
func (l *Live) ownPull(id string) (found, error) {
	at, ok := l.pulled(id, false)
	switch {
	case ok && at.pull.Merged:
		return at, refuse("It is already merged")
	case ok:
		return at, nil
	}
	if _, local := l.taskOf(id); local {
		return at, refuse("This branch is not published yet")
	}
	return at, refuse("this pull request is no longer among the ones read from the code host")
}

// mergePull merges one of the owner's pull requests. The rules decide
// whether it may be merged at all; the code host has the last word.
func (l *Live) mergePull(a action.Action) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	at, err := l.ownPull(a.PR)
	if err != nil {
		return err
	}
	f := l.Facts()
	var pr *model.PullRequest
	for i := range f.PullRequests {
		if f.PullRequests[i].ID == a.PR {
			pr = &f.PullRequests[i]
		}
	}
	if pr == nil {
		return refuse("this pull request is no longer among the ones read from the code host")
	}
	switch v := rules.NewIndex(&f, f.FetchedAt).PR(pr); {
	case pr.CI.State == model.CIFail:
		return refuse("Checks are failing; it cannot be merged")
	case pr.Conflict:
		return refuse("It conflicts with %s; it cannot be merged", pr.Base)
	case !v.Mergeable && v.MergeBlock != "":
		return refuse("%s", v.MergeBlock)
	case !v.Mergeable:
		return refuse("It is not approved yet")
	}
	if err := l.change(at, mergeTimeout, func(ctx context.Context, c host.Client, token string) error {
		return c.Merge(ctx, token, at.pull)
	}); err != nil {
		return err
	}
	l.seen(at, func(p *host.Pull) { p.Merged = true })
	return nil
}

// closePull closes one of the owner's pull requests on its code host, with
// the reason the owner gave: it goes to the pull request as the owner's
// comment first, and the app keeps it to show on the closed one. The branch
// stays, and the pull request can be reopened there.
func (l *Live) closePull(a action.Action) error {
	reason := strings.TrimSpace(a.Text)
	if reason == "" {
		return refuse("Say why it is closed")
	}
	l.wmu.Lock()
	defer l.wmu.Unlock()
	at, err := l.ownPull(a.PR)
	if err != nil {
		return err
	}
	if !strings.EqualFold(at.pull.Author, at.owner) && at.pull.Author != "" {
		return refuse("Only its author can close it from here; it was opened by %s", at.pull.Author)
	}
	if err := l.change(at, hostTimeout, func(ctx context.Context, c host.Client, token string) error {
		return c.Close(ctx, token, at.pull, closeComment(reason))
	}); err != nil {
		return err
	}
	pr := hostedPull(at.site, at.pull, at.owner)
	pr.ID = a.PR
	if t, mine := l.taskPulls(at.site)[pullKey(at.pull)]; mine {
		pr.ID, pr.Task, pr.Repo = prID(t), t.Key, t.Repo
	}
	l.keepClosed(pr, reason, time.Now())
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.hubs[at.site.id]
	h.pulls.Mine = slices.DeleteFunc(append([]host.Pull(nil), h.pulls.Mine...), func(p host.Pull) bool {
		return p.Repo == at.pull.Repo && p.Number == at.pull.Number
	})
	h.turn++
	h.loading, h.tried = false, time.Now().Add(hubSettle-HubEvery)
	l.hubs[at.site.id] = h
	return nil
}

// loginsIn reads the logins the owner typed: words separated by spaces or
// commas, with or without an @ in front. Nothing is guessed: a word that
// cannot be a login is an error.
func loginsIn(text string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == ',' || r == ';' || r == '\n' || r == '\t' }) {
		word = strings.TrimPrefix(word, "@")
		if word == "" || utf8.RuneCountInString(word) > 100 || strings.Trim(word, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.") != "" || strings.HasPrefix(word, "-") {
			return nil, refuse("“%s” is not a login. Write the logins of the people to ask, separated by spaces.", action.Cut(word, 40))
		}
		if !seen[strings.ToLower(word)] {
			seen[strings.ToLower(word)] = true
			out = append(out, word)
		}
	}
	return out, nil
}

// askReviewers asks people to review one of the owner's pull requests.
func (l *Live) askReviewers(a action.Action) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	at, err := l.ownPull(a.PR)
	if err != nil {
		return err
	}
	if at.pull.Draft {
		return refuse("It is a draft: mark it ready on %s first, then ask for a review", at.site.name)
	}
	typed, err := loginsIn(a.Text)
	if err != nil {
		return err
	}
	asked := map[string]bool{}
	for _, p := range at.pull.Asked {
		asked[strings.ToLower(p.Login)] = true
	}
	var logins []string
	for _, who := range typed {
		switch {
		case strings.EqualFold(who, at.owner):
			return refuse("You cannot ask yourself for a review")
		case !asked[strings.ToLower(who)]:
			logins = append(logins, who)
		}
	}
	switch {
	case len(typed) == 0:
		return refuse("Write the logins of the people to ask")
	case len(logins) == 0:
		return refuse("They are asked already")
	case len(logins) > MaxAsk:
		return refuse("At most %d people can be asked at once", MaxAsk)
	}
	if err := l.change(at, hostTimeout, func(ctx context.Context, c host.Client, token string) error {
		return c.AskReviewers(ctx, token, at.pull, logins)
	}); err != nil {
		return err
	}
	now := l.o.Now().UTC()
	l.seen(at, func(p *host.Pull) {
		p.Asked = append([]host.Asked(nil), p.Asked...)
		for _, who := range logins {
			p.Asked = append(p.Asked, host.Asked{Login: who, Since: now})
		}
	})
	return nil
}

// commentLine posts the owner's comment on a line of their own published
// pull request, for the people there.
func (l *Live) commentLine(at found, a action.Action) error {
	text := strings.TrimSpace(a.Text)
	switch {
	case text == "":
		return refuse("the comment is empty")
	case a.Line <= 0:
		return refuse("choose a line of the changes")
	case at.pull.Merged:
		return refuse("It is already merged")
	}
	if t, ok := l.taskOf(a.PR); ok { // the lines on screen are the ones in the task's folder
		if tip := l.look(t, true).Tip; tip != "" && tip != at.pull.HeadCommit {
			return refuse("The branch in the task's folder has commits that are not published yet. Publish them first, then comment.")
		}
	}
	l.wmu.Lock()
	defer l.wmu.Unlock()
	return l.change(at, hostTimeout, func(ctx context.Context, c host.Client, token string) error {
		return c.Comment(ctx, token, at.pull, host.Place{File: a.File, Line: a.Line, Old: a.Side == "old"}, text)
	})
}

// --- a review asked of the owner ---

const reviewGone = "this review is no longer asked of you on the code host"

// draftReview keeps, changes or drops a comment of the review the owner is
// writing. Nothing is posted.
func (l *Live) draftReview(a action.Action) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	at, ok := l.pulled(a.ID, true)
	if !ok {
		return refuse(reviewGone)
	}
	notes := l.reviewNotes()
	n := notes[a.ID]
	if n.Verdict != nil && n.Verdict.Commit == at.pull.HeadCommit {
		return refuse("You already reviewed this commit")
	}
	text := strings.TrimSpace(a.Text)
	at2 := -1
	for i := range n.Drafts {
		if n.Drafts[i].ID == a.Draft {
			at2 = i
		}
	}
	switch a.Type {
	case "review.comment":
		switch {
		case text == "":
			return refuse("the comment is empty")
		case len(n.Drafts) >= MaxDrafts:
			return refuse("a review holds at most %d comments", MaxDrafts)
		}
		n.Next++
		n.Drafts = append(n.Drafts, model.DraftComment{ID: "d" + strconv.Itoa(n.Next), File: a.File, Line: a.Line, Side: a.Side, Text: text, Mine: true})
	case "review.editDraft":
		if at2 < 0 || text == "" {
			return refuse("this comment no longer exists")
		}
		n.Drafts[at2].Text, n.Drafts[at2].Mine = text, true // the owner's wording now
	case "review.dropDraft":
		if at2 < 0 {
			return refuse("this comment no longer exists")
		}
		n.Drafts = append(n.Drafts[:at2:at2], n.Drafts[at2+1:]...)
	}
	notes[a.ID] = n
	return l.saveReviewNotes(notes)
}

var verdicts = map[string]string{"approve": host.ReviewApproved, "changes": host.ReviewChanges, "comment": host.ReviewCommented}

// onLine says whether the changes still have the line a comment was
// written for.
func onLine(files []model.DiffFile, d model.DraftComment) bool {
	if d.File == "" || d.Line <= 0 {
		return false
	}
	for _, f := range files {
		if f.Name != d.File {
			continue
		}
		for _, line := range f.Lines {
			if d.Side == "old" && line.Old == d.Line || d.Side != "old" && line.New == d.Line && line.Kind != "del" {
				return true
			}
		}
	}
	return false
}

// submitReview posts the owner's review of a colleague's pull request: one
// review, for the commit the owner looked at. Comments on lines the changes
// no longer have go into the note to the author.
func (l *Live) submitReview(a action.Action) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	at, ok := l.pulled(a.ID, true)
	if !ok {
		return refuse(reviewGone)
	}
	notes := l.reviewNotes()
	n := notes[a.ID]
	if n.Verdict != nil && n.Verdict.Commit == at.pull.HeadCommit {
		return refuse("You already reviewed this commit")
	}
	note := strings.TrimSpace(a.Text)
	drafts := a.IncludeDrafts && len(n.Drafts) > 0
	switch {
	case a.Verdict == "changes" && note == "" && !drafts:
		return refuse("Requesting changes needs a note to the author or at least one comment")
	case a.Verdict == "comment" && note == "" && !drafts:
		return refuse("There is nothing to post yet: write a comment first")
	}
	review := host.NewReview{Verdict: verdicts[a.Verdict]}
	if drafts {
		files, ok := l.hubDiff(a.ID)
		if !ok {
			return refuse("The changes could not be read from %s, so your comments cannot be placed. Try again.", at.site.name)
		}
		for _, d := range n.Drafts {
			switch {
			case onLine(files, d):
				review.Remarks = append(review.Remarks, host.Remark{Place: host.Place{File: d.File, Line: d.Line, Old: d.Side == "old"}, Text: d.Text})
			case d.File != "":
				note = strings.TrimSpace(note + "\n\n" + d.File + ", line " + strconv.Itoa(d.Line) + ": " + d.Text)
			default:
				note = strings.TrimSpace(note + "\n\n" + d.Text)
			}
		}
	}
	review.Note = note

	moved := false
	if err := l.change(at, hostTimeout, func(ctx context.Context, c host.Client, token string) error {
		head, err := c.Head(ctx, token, at.pull)
		if err != nil {
			return err
		}
		if moved = head != at.pull.HeadCommit; moved {
			return host.Refused{}
		}
		return c.Review(ctx, token, at.pull, review)
	}); err != nil {
		if moved {
			return refuse("New commits arrived since you looked. Read the changes again, then review.")
		}
		return err
	}
	if drafts {
		n.Drafts = nil // posted
	}
	if a.Verdict != "comment" {
		n.Verdict = &verdictNote{Kind: a.Verdict, Time: l.o.Now().UTC(), Commit: at.pull.HeadCommit}
	}
	notes[a.ID] = n
	return l.saveReviewNotes(notes)
}
