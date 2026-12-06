// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package gitlab

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vossforge/slackoff/internal/host"
)

// This file reads. One reading is a handful of lists and, for every open
// merge request, what the lists leave out: its reviewers, approvals,
// conversations and pipeline. Either all of it is read or the reading fails,
// so the app never shows half of the truth as the whole.

const (
	// maxPulls is how many merge requests of one kind a reading follows.
	maxPulls = 50
	// together is how many merge requests are read at the same time.
	together = 4
)

type mergeRequest struct {
	IID          int       `json:"iid"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	WebURL       string    `json:"web_url"`
	State        string    `json:"state"`
	Author       user      `json:"author"`
	Draft        bool      `json:"draft"`
	WIP          bool      `json:"work_in_progress"` // what older versions call a draft
	Source       string    `json:"source_branch"`
	Target       string    `json:"target_branch"`
	SHA          string    `json:"sha"`
	HasConflicts bool      `json:"has_conflicts"`
	MergeStatus  string    `json:"merge_status"`          // older versions say only this
	Detailed     string    `json:"detailed_merge_status"` // what keeps it from merging, from GitLab 15.6
	Created      time.Time `json:"created_at"`
	Updated      time.Time `json:"updated_at"`
	References   struct {
		Full string `json:"full"`
	} `json:"references"`
	Reviewers []user `json:"reviewers"`

	// Only a single merge request carries these.
	DiffRefs *struct {
		Base  string `json:"base_sha"`
		Head  string `json:"head_sha"`
		Start string `json:"start_sha"`
	} `json:"diff_refs"`
	HeadPipeline *struct {
		ID      int64  `json:"id"`
		Project int64  `json:"project_id"`
		Status  string `json:"status"`
	} `json:"head_pipeline"`
	User *struct {
		CanMerge bool `json:"can_merge"`
	} `json:"user"` // what the token's account may do with it
	SquashOnMerge bool  `json:"squash_on_merge"`
	RemoveSource  *bool `json:"force_remove_source_branch"`
}

// project is the full path of the project a merge request belongs to.
func (m mergeRequest) project() string {
	full, _, _ := strings.Cut(m.References.Full, "!")
	return full
}

func (m mergeRequest) pull() host.Pull {
	return host.Pull{Repo: m.project(), Number: m.IID, Title: host.Clip(m.Title, 500), Body: host.Clip(m.Description, host.MaxText), Link: host.WebLink(m.WebURL),
		Author: m.Author.Username, Draft: m.Draft || m.WIP, Merged: m.State == "merged", Head: m.Source, Base: m.Target, HeadCommit: m.SHA,
		DefaultBranch: m.Target, Conflict: m.HasConflicts, Hold: m.hold(), Created: m.Created, Updated: m.Updated}
}

// hold says what GitLab says keeps the merge request from merging. Not
// approved and a conflict are left out: the review state and the conflict
// say those.
func (m mergeRequest) hold() string {
	if m.User != nil && !m.User.CanMerge {
		return host.HoldRights
	}
	switch m.Detailed {
	case "":
		if m.MergeStatus == "checking" || m.MergeStatus == "unchecked" {
			return host.HoldPending
		}
	case "checking", "unchecked", "preparing", "approvals_syncing":
		return host.HoldPending
	case "ci_must_pass", "ci_still_running", "status_checks_must_pass", "external_status_checks":
		return host.HoldChecks
	case "need_rebase":
		return host.HoldBehind
	case "mergeable", "not_approved", "conflict", "broken_status", "draft_status", "not_open", "requested_changes":
	default:
		return host.HoldBlocked
	}
	return ""
}

// Pulls reads the owner's open merge requests, the ones merged since a
// moment, and the open ones whose review is asked of the owner and not
// given yet.
func (c Client) Pulls(ctx context.Context, token, login string, mergedSince time.Time) (host.Pulls, error) {
	if !ValidLogin(login) {
		return host.Pulls{}, host.ErrUnreachable
	}
	var out host.Pulls
	first := func(path string) ([]mergeRequest, error) {
		var some []mergeRequest
		_, err := c.get(ctx, path+"&order_by=updated_at&per_page="+strconv.Itoa(maxPulls), token, &some)
		return some, err
	}
	mine, err := first("/merge_requests?scope=created_by_me&state=opened")
	if err != nil {
		return out, err
	}
	merged, err := first("/merge_requests?scope=created_by_me&state=merged&updated_after=" + url.QueryEscape(mergedSince.UTC().Format(time.RFC3339)))
	if err != nil {
		return out, err
	}
	asked, err := first("/merge_requests?scope=all&state=opened&reviewer_username=" + url.QueryEscape(login))
	if err != nil {
		return out, err
	}
	for _, m := range merged {
		if p := m.pull(); ValidProject(p.Repo) {
			out.Merged = append(out.Merged, p)
		}
	}

	branches := &defaults{c: c, token: token, known: map[string]string{}}
	read := func(list []mergeRequest, full bool) ([]host.Pull, error) {
		pulls := make([]host.Pull, len(list))
		errs := make([]error, len(list))
		gate := make(chan struct{}, together)
		var wg sync.WaitGroup
		for i, m := range list {
			wg.Add(1)
			go func() {
				defer wg.Done()
				gate <- struct{}{}
				defer func() { <-gate }()
				pulls[i], errs[i] = c.one(ctx, token, m, full, branches)
			}()
		}
		wg.Wait()
		var kept []host.Pull
		for i, p := range pulls {
			if errs[i] != nil {
				return nil, errs[i]
			}
			if p.Repo != "" {
				kept = append(kept, p)
			}
		}
		return kept, nil
	}
	if out.Mine, err = read(mine, true); err != nil {
		return host.Pulls{}, err
	}
	others, err := read(asked, false)
	if err != nil {
		return host.Pulls{}, err
	}
	for _, p := range others {
		for _, a := range p.Asked { // a review already given is no longer asked for
			if strings.EqualFold(a.Login, login) {
				out.Asked = append(out.Asked, p)
				break
			}
		}
	}
	return out, nil
}

// defaults remembers the default branch of every project of one reading.
type defaults struct {
	c     Client
	token string
	mu    sync.Mutex
	known map[string]string
}

func (d *defaults) of(ctx context.Context, project, otherwise string) string {
	d.mu.Lock()
	name, ok := d.known[project]
	d.mu.Unlock()
	if ok {
		return name
	}
	var p struct {
		Default string `json:"default_branch"`
	}
	if _, err := d.c.get(ctx, "/projects/"+url.PathEscape(project), d.token, &p); err != nil || p.Default == "" {
		return otherwise // not worth failing a reading for
	}
	d.mu.Lock()
	d.known[project] = p.Default
	d.mu.Unlock()
	return p.Default
}

// softly lets a part GitLab does not let this token read, or does not have
// in this version, stay empty instead of failing the reading.
func softly(err error) error {
	if errors.Is(err, host.ErrRefused) {
		return nil
	}
	return err
}

// one fills in what the lists leave out about a merge request. full adds
// the conversations and the single jobs of the pipeline, which only the
// owner's own merge requests need.
func (c Client) one(ctx context.Context, token string, m mergeRequest, full bool, branches *defaults) (host.Pull, error) {
	p := m.pull()
	path, ok := mrPath(p.Repo, p.Number)
	if !ok {
		return host.Pull{}, nil
	}
	var single mergeRequest
	if _, err := c.get(ctx, path, token, &single); err != nil {
		return host.Pull{}, err
	}
	if single.DiffRefs != nil {
		p.HeadCommit, p.BaseCommit, p.StartCommit = single.DiffRefs.Head, single.DiffRefs.Base, single.DiffRefs.Start
	}
	p.Conflict = single.HasConflicts
	p.Hold = single.hold()
	p.DefaultBranch = branches.of(ctx, p.Repo, p.Base)

	// Who is asked, and what they said.
	var reviewers []struct {
		User    user      `json:"user"`
		State   string    `json:"state"`
		Created time.Time `json:"created_at"`
	}
	_, err := c.get(ctx, path+"/reviewers", token, &reviewers)
	if errors.Is(err, host.ErrRefused) { // an older GitLab: the list names them, without what they said
		for _, u := range m.Reviewers {
			p.Asked = append(p.Asked, host.Asked{Login: u.Username})
		}
	} else if err != nil {
		return host.Pull{}, err
	}
	said := map[string]bool{}
	for _, r := range reviewers {
		state := map[string]string{"reviewed": host.ReviewCommented, "requested_changes": host.ReviewChanges, "approved": host.ReviewApproved}[r.State]
		if state == "" { // not reviewed yet, or only begun
			p.Asked = append(p.Asked, host.Asked{Login: r.User.Username, Since: r.Created})
			continue
		}
		said[r.User.Username] = true
		p.Reviews = append(p.Reviews, host.Review{Login: r.User.Username, Bot: r.User.automation(), State: state, At: r.Created})
		if state == host.ReviewChanges && !r.User.automation() {
			p.Decision = host.ReviewChanges
		}
	}
	var approvals struct {
		Approved bool       `json:"approved"`
		Left     int        `json:"approvals_left"`
		By       []approval `json:"approved_by"`
	}
	_, err = c.get(ctx, path+"/approvals", token, &approvals)
	if softly(err) != nil {
		return host.Pull{}, err
	}
	p.Ruled = err == nil // the approval rules were read: what they still want is known
	for _, a := range approvals.By {
		if !said[a.User.Username] { // somebody approved without being asked
			p.Reviews = append(p.Reviews, host.Review{Login: a.User.Username, Bot: a.User.automation(), State: host.ReviewApproved, At: a.At})
		}
	}
	switch {
	case p.Decision != "" || !p.Ruled:
	case approvals.Left > 0:
		p.Decision = host.ReviewRequired
	case approvals.Approved && slices.ContainsFunc(approvals.By, func(a approval) bool { return !a.User.automation() }):
		p.Decision = host.ReviewApproved // a person approved, not only automation accounts
	}

	if single.HeadPipeline != nil {
		p.CI = pipelineState[single.HeadPipeline.Status]
		if full && single.HeadPipeline.ID > 0 {
			project := url.PathEscape(p.Repo)
			if single.HeadPipeline.Project > 0 { // the pipeline of a fork runs in the fork
				project = strconv.FormatInt(single.HeadPipeline.Project, 10)
			}
			var jobs []job
			_, err := c.get(ctx, "/projects/"+project+"/pipelines/"+strconv.FormatInt(single.HeadPipeline.ID, 10)+"/jobs?per_page="+strconv.Itoa(perPage), token, &jobs)
			switch {
			case errors.Is(err, host.ErrRefused):
				p.ChecksHidden = true
			case err != nil:
				return host.Pull{}, err
			}
			for _, j := range jobs {
				p.Checks = append(p.Checks, j.check())
			}
		}
	}
	if full {
		threads, err := c.threads(ctx, token, path, single)
		if err != nil {
			return host.Pull{}, err
		}
		p.Threads = threads
		if p.History, p.HistoryCount, err = c.history(ctx, token, path); err != nil {
			return host.Pull{}, err
		}
	}
	return p, nil
}

// history reads a merge request's latest commits, newest first as GitLab
// gives them, and how many it has in all.
func (c Client) history(ctx context.Context, token, path string) ([]host.Commit, int, error) {
	var commits []struct {
		ID        string    `json:"short_id"`
		Title     string    `json:"title"`
		Author    string    `json:"author_name"`
		Committed time.Time `json:"committed_date"`
		WebURL    string    `json:"web_url"`
	}
	head, err := c.get(ctx, path+"/commits?per_page="+strconv.Itoa(host.MaxHistory), token, &commits)
	if err != nil {
		return nil, 0, softly(err)
	}
	var out []host.Commit
	for _, m := range commits {
		if hash := host.ShortHash(m.ID); hash != "" {
			out = append(out, host.Commit{Hash: hash, Title: host.Clip(host.Plain(m.Title), 200), Author: host.Clip(host.Plain(m.Author), 80), Time: m.Committed, Link: host.WebLink(m.WebURL)})
		}
	}
	total, _ := strconv.Atoi(head.Get("X-Total"))
	return out, max(total, len(out)), nil
}

// pipelineState says what a pipeline's state means for the merge request.
// A pipeline that waits for somebody's click has not passed yet.
var pipelineState = map[string]string{"success": host.CheckOk, "failed": host.CheckFail, "canceled": host.CheckFail,
	"created": host.CheckRunning, "waiting_for_resource": host.CheckRunning, "preparing": host.CheckRunning, "pending": host.CheckRunning,
	"running": host.CheckRunning, "scheduled": host.CheckRunning, "manual": host.CheckRunning}

type job struct {
	Name         string `json:"name"`
	Status       string `json:"status"`
	WebURL       string `json:"web_url"`
	AllowFailure bool   `json:"allow_failure"`
	Reason       string `json:"failure_reason"`
}

func (j job) check() host.Check {
	state := map[string]string{"success": host.CheckOk, "failed": host.CheckFail, "created": host.CheckRunning, "waiting_for_resource": host.CheckRunning,
		"preparing": host.CheckRunning, "pending": host.CheckRunning, "running": host.CheckRunning, "scheduled": host.CheckRunning}[j.Status]
	if state == "" || state == host.CheckFail && j.AllowFailure { // skipped, canceled, waiting for a click, or allowed to fail
		state = host.CheckSkipped
	}
	check := host.Check{Name: host.Clip(j.Name, 200), State: state, Link: host.WebLink(j.WebURL), Stale: j.Status == "canceled"}
	if state == host.CheckFail && j.Reason != "" {
		check.Detail = host.Plain(strings.ReplaceAll(j.Reason, "_", " "))
	}
	return check
}

type note struct {
	ID         int64     `json:"id"`
	Type       string    `json:"type"`
	Body       string    `json:"body"`
	Author     user      `json:"author"`
	Created    time.Time `json:"created_at"`
	System     bool      `json:"system"`
	Resolvable bool      `json:"resolvable"`
	Resolved   bool      `json:"resolved"`
	Position   *struct {
		Head    string `json:"head_sha"`
		OldPath string `json:"old_path"`
		NewPath string `json:"new_path"`
		OldLine *int   `json:"old_line"`
		NewLine *int   `json:"new_line"`
	} `json:"position"`
}

// threads returns the conversations on the code of a merge request.
func (c Client) threads(ctx context.Context, token, path string, m mergeRequest) ([]host.Thread, error) {
	discussions, err := list[struct {
		ID    string `json:"id"`
		Alone bool   `json:"individual_note"`
		Notes []note `json:"notes"`
	}](ctx, c, path+"/discussions", token)
	if err != nil {
		return nil, err
	}
	var out []host.Thread
	for _, d := range discussions {
		if d.Alone || len(d.Notes) == 0 || d.Notes[0].Type != "DiffNote" || d.Notes[0].Position == nil || !validThread(d.ID) {
			continue
		}
		open, at := d.Notes[0], d.Notes[0].Position
		t := host.Thread{ID: d.ID, File: at.NewPath, Opener: open.Author.Username, Outdated: at.Head != "" && at.Head != m.SHA, Resolved: true}
		switch {
		case at.NewLine != nil:
			t.Line = *at.NewLine
		case at.OldLine != nil:
			t.Line, t.Old, t.File = *at.OldLine, true, at.OldPath
		}
		resolvable := false
		for _, n := range d.Notes {
			if n.System {
				continue
			}
			if n.Resolvable {
				resolvable = true
				t.Resolved = t.Resolved && n.Resolved
			}
			t.Bot = t.Bot || n.Author.automation()
			t.Last, t.Text, t.At = n.Author.Username, host.Clip(n.Body, host.MaxText), n.Created
			t.Link = host.WebLink(m.WebURL + "#note_" + strconv.FormatInt(n.ID, 10))
			if len(t.Said) < host.MaxComments {
				t.Said = append(t.Said, host.Comment{Login: n.Author.Username, Bot: n.Author.automation(), Text: t.Text, At: n.Created, Link: t.Link})
			}
		}
		t.Resolved = t.Resolved && resolvable
		out = append(out, t)
	}
	return out, nil
}

func validThread(id string) bool {
	return len(id) >= 8 && len(id) <= 64 && strings.Trim(id, "0123456789abcdef") == ""
}

// --- the changes of a merge request ---

type fileDiff struct {
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`
	AMode   string `json:"a_mode"`
	BMode   string `json:"b_mode"`
	Diff    string `json:"diff"`
	New     bool   `json:"new_file"`
	Renamed bool   `json:"renamed_file"`
	Deleted bool   `json:"deleted_file"`
}

// Diff returns what a merge request changes, as one unified diff. GitLab
// gives the changes file by file; the lines around them are the ones git
// writes.
func (c Client) Diff(ctx context.Context, token, repo string, number int) (string, error) {
	files, err := c.files(ctx, token, repo, number)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, f := range files {
		before, after := "a/"+f.OldPath, "b/"+f.NewPath
		b.WriteString("diff --git " + before + " " + after + "\n")
		switch {
		case f.New:
			b.WriteString("new file mode " + mode(f.BMode) + "\n")
			before = "/dev/null"
		case f.Deleted:
			b.WriteString("deleted file mode " + mode(f.AMode) + "\n")
			after = "/dev/null"
		case f.Renamed:
			b.WriteString("rename from " + f.OldPath + "\nrename to " + f.NewPath + "\n")
		}
		if f.Diff == "" { // a file without lines to show: renamed only, binary, or too large
			continue
		}
		b.WriteString("--- " + before + "\n+++ " + after + "\n" + f.Diff)
		if !strings.HasSuffix(f.Diff, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String(), nil
}

func mode(m string) string {
	if m == "" || m == "0" {
		return "100644"
	}
	return m
}

func (c Client) files(ctx context.Context, token, repo string, number int) ([]fileDiff, error) {
	path, ok := mrPath(repo, number)
	if !ok {
		return nil, host.ErrUnreachable
	}
	return list[fileDiff](ctx, c, path+"/diffs", token)
}

// Head returns the commit a merge request stands on this moment.
func (c Client) Head(ctx context.Context, token string, p host.Pull) (string, error) {
	path, ok := mrPath(p.Repo, p.Number)
	if !ok {
		return "", host.ErrUnreachable
	}
	var m mergeRequest
	if _, err := c.get(ctx, path, token, &m); err != nil {
		return "", err
	}
	if m.SHA == "" {
		return "", host.ErrUnreachable
	}
	return m.SHA, nil
}

// approval is one account's approval of a merge request.
type approval struct {
	User user      `json:"user"`
	At   time.Time `json:"approved_at"`
}
