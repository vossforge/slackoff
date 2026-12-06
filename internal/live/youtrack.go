// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/store"
	"github.com/vossforge/slackoff/internal/youtrack"
)

// This file reads YouTrack by itself: with the address of the owner's
// YouTrack and a permanent token made there, through YouTrack's REST API.
// No agent and no connector stand in between. The token is sealed in the
// vault like a code host's, and goes to that address and nowhere else.

const (
	youtrackID   = "youtrack"
	metaYouTrack = "youtrack.address"
	// youtrackTimeout bounds one read of the projects or the issues.
	youtrackTimeout = 2 * time.Minute
)

// direct says whether a tracker is read by the app itself, with a token,
// and not through the agent's connector.
func direct(kind string) bool { return kind == youtrackID }

// youtrackAddress is where the owner's YouTrack lives, empty before it is
// connected.
func (l *Live) youtrackAddress() string {
	address, _, _ := l.o.Store.Meta(metaYouTrack)
	return address
}

// connectYouTrack checks a token with the YouTrack at the address the owner
// typed and, only when YouTrack accepts it, seals and saves both. The token
// is never returned, shown or logged.
func (l *Live) connectYouTrack(token, address string) error {
	clean, err := youtrack.CleanAddress(address)
	if err != nil {
		return refuse("%s; nothing was saved", err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	login, err := youtrack.Client{Base: clean}.Me(ctx, strings.TrimSpace(token))
	switch {
	case errors.Is(err, host.ErrRejected):
		return refuse("YouTrack did not accept this token; nothing was saved")
	case errors.Is(err, youtrack.ErrAddress):
		return refuse("no YouTrack answers at %s; nothing was saved", youtrack.Host(clean))
	case err != nil:
		return refuse("YouTrack could not be reached; nothing was saved")
	}
	sealed, err := l.o.Vault.Seal(youtrackID, []byte(strings.TrimSpace(token)))
	if err != nil {
		return refuse("the token could not be sealed; nothing was saved")
	}
	now := l.o.Now().UTC()
	l.hmu.Lock()
	defer l.hmu.Unlock()
	if err := l.o.Store.SetMeta(metaYouTrack, clean); err != nil {
		return refuse("the address could not be saved")
	}
	if err := l.o.Store.SetSecret(youtrackID, sealed, now); err != nil {
		return refuse("the token could not be saved")
	}
	rec := store.Integration{ID: youtrackID, Account: login, Status: model.AccessOk, Checked: &now, Connected: &now}
	if err := l.o.Store.SaveIntegration(rec); err != nil {
		_ = l.o.Store.DeleteSecret(youtrackID)
		return refuse("the connection could not be saved")
	}
	// what another token or another YouTrack gave is not shown as this one's
	l.forgetFeed(feedTracker)
	l.forgetFeed(feedProjects)
	l.readProjects() // in the background: the picker comes next
	return nil
}

// disconnectYouTrack forgets the token, the address and what was read.
func (l *Live) disconnectYouTrack() error {
	l.hmu.Lock()
	defer l.hmu.Unlock()
	if err := l.o.Store.Disconnect(youtrackID, youtrackID); err != nil {
		return err
	}
	_ = l.o.Store.DeleteMeta(metaYouTrack)
	l.forgetFeed(feedTracker)
	l.forgetFeed(feedProjects)
	return nil
}

// youtrackClient is the client for the owner's YouTrack and its token;
// false when it is not connected.
func (l *Live) youtrackClient() (youtrack.Client, string, bool) {
	address := l.youtrackAddress()
	if address == "" || l.integration(youtrackID) == nil {
		return youtrack.Client{}, "", false
	}
	token, missing, err := l.token(youtrackID)
	if err != nil || missing {
		return youtrack.Client{}, "", false
	}
	return youtrack.Client{Base: address}, token, true
}

// youtrackReady says whether YouTrack is connected and its token was not
// refused: only then is it read without the owner asking.
func (l *Live) youtrackReady() bool {
	rec := l.integration(youtrackID)
	return l.youtrackAddress() != "" && rec != nil && rec.Status != model.AccessExpired
}

// readDirect runs one read of the app's own in the background, unless one
// of this feed runs already, and keeps its outcome like a read through a
// connector: what was read before stays when a read fails.
func (l *Live) readDirect(id string, read func(ctx context.Context) (json.RawMessage, error)) {
	l.mu.Lock()
	if l.feeds[id] {
		l.mu.Unlock()
		return
	}
	l.feeds[id] = true
	l.mu.Unlock()
	go func() {
		defer l.changed()
		defer l.fedDone(id)
		s := l.fed(id)
		now := l.o.Now().UTC()
		s.Tried, s.Engine = &now, ""
		ctx, cancel := context.WithTimeout(context.Background(), youtrackTimeout)
		defer cancel()
		data, err := read(ctx)
		if err != nil {
			problem := youtrackProblem(err)
			s.Fails, s.Act, s.Tell = s.Fails+1, problem != ytUnreachable, s.At == nil
			s.Failed, s.Problem = true, problem
			if errors.Is(err, host.ErrRejected) {
				l.youtrackRefused()
			}
		} else {
			s.At, s.Data, s.Failed, s.Problem, s.Fails, s.Act, s.Tell = &now, data, false, "", 0, false, false
		}
		s.Missing, s.Said, s.Waits, s.WaitState, s.Signed = false, false, "", "", ""
		l.saveFed(id, s)
	}()
	go l.changed()
}

// youtrackRefused marks the saved token as no longer accepted.
func (l *Live) youtrackRefused() {
	l.hmu.Lock()
	defer l.hmu.Unlock()
	if rec := l.integration(youtrackID); rec != nil && rec.Status != model.AccessExpired {
		now := l.o.Now().UTC()
		rec.Status, rec.Checked = model.AccessExpired, &now
		_ = l.o.Store.SaveIntegration(*rec)
	}
}

// The problems a read of YouTrack can have, as they are kept. The note
// turns each into one short line and its reason.
const (
	ytRefused     = "refused"
	ytNoAccess    = "no access"
	ytAddress     = "address"
	ytQuery       = "query"
	ytUnreachable = "unreachable"
)

func youtrackProblem(err error) string {
	switch {
	case errors.Is(err, host.ErrRejected):
		return ytRefused
	case errors.Is(err, host.ErrRefused):
		return ytNoAccess
	case errors.Is(err, youtrack.ErrAddress):
		return ytAddress
	case errors.Is(err, youtrack.ErrQuery):
		return ytQuery
	}
	return ytUnreachable
}

// youtrackNote says in one short line why YouTrack is not read, with the
// one link that helps; nothing when the last read went well.
func (l *Live) youtrackNote(s fed) model.Note {
	where := youtrack.Host(l.youtrackAddress())
	if rec := l.integration(youtrackID); rec == nil || where == "" {
		return model.Note{Text: "YouTrack: not connected", Detail: "Add your YouTrack's address and a permanent token.", Link: trackerPage, Label: "Connect"}
	} else if rec.Status == model.AccessExpired && !s.Failed {
		s.Failed, s.Problem = true, ytRefused
	}
	if !s.Failed || s.Problem == ytUnreachable && !s.warns() { // a passing failure is tried again first
		return model.Note{}
	}
	switch s.Problem {
	case ytRefused:
		return model.Note{Text: "YouTrack: token refused", Detail: where + " no longer accepts the saved token. Make a new permanent token in YouTrack and connect again.",
			Link: trackerPage, Label: "Fix", Broken: true}
	case ytNoAccess:
		return model.Note{Text: "YouTrack: no access", Detail: "The token may not read issues or projects on " + where + ". Make one with access to YouTrack and connect again.",
			Link: trackerPage, Label: "Fix", Broken: true}
	case ytQuery:
		return model.Note{Text: "YouTrack: search not taken", Detail: where + " did not take the search for your issues. It is tried again later; if it stays, tell the app's developer which YouTrack version this is.",
			Link: trackerPage, Label: "Check", Broken: true}
	case ytAddress:
		return model.Note{Text: "YouTrack: wrong address", Detail: "No YouTrack answers at " + where + ". Check the address and connect again.",
			Link: trackerPage, Label: "Fix", Broken: true}
	}
	return model.Note{Text: "YouTrack: not reachable", Detail: where + " could not be reached. It is tried again later.", Broken: true}
}

// readYouTrack reads the owner's open issues in the projects worked on,
// with their parents and subtasks.
func (l *Live) readYouTrack(only []string) {
	c, token, ok := l.youtrackClient()
	if !ok {
		return
	}
	site, me := youtrack.Host(c.Base), l.youtrackLogin()
	l.readDirect(feedTracker, func(ctx context.Context) (json.RawMessage, error) {
		issues, _, err := c.Issues(ctx, token, me, only)
		if err != nil {
			return nil, err
		}
		return keepYouTrack(site, issues)
	})
}

// youtrackLogin is the login of the account the token belongs to, as
// YouTrack said it when the token was checked.
func (l *Live) youtrackLogin() string {
	if rec := l.integration(youtrackID); rec != nil {
		return rec.Account
	}
	return ""
}

// keepYouTrack keeps the issues as every tracker's tasks are kept: the
// owner's own first, each subtask with its parent's key and title, then
// the open subtasks of the owner's issues, under their parent.
//
// In YouTrack a project is often an issue with subtasks: the topmost parent
// is the project its subtasks are shown in, and is not a task itself.
func keepYouTrack(site string, issues []youtrack.Issue) (json.RawMessage, error) {
	t := tracked{System: youtrackID, Site: site, Issues: []trackedIssue{}}
	seen := map[string]bool{}
	parentOf := map[string]youtrack.Linked{}
	for _, i := range issues {
		if i.Parent != nil {
			parentOf[i.ID] = *i.Parent
		}
		for _, sub := range i.Subtasks {
			parentOf[sub.ID] = youtrack.Linked{ID: i.ID, Summary: i.Summary}
		}
	}
	// top is the topmost parent known of an issue; false when it has none
	top := func(key string) (youtrack.Linked, bool) {
		var at youtrack.Linked
		found := false
		for range 10 { // a loop of parents ends somewhere
			p, ok := parentOf[key]
			if !ok || !youtrackKey.MatchString(p.ID) || p.ID == key || p.ID == at.ID {
				break
			}
			at, found, key = p, true, p.ID
		}
		return at, found
	}
	add := func(i youtrack.Issue) {
		key := strings.TrimSpace(i.ID)
		title := oneLine(i.Summary, 160)
		if !youtrackKey.MatchString(key) || seen[key] || title == "" || len(t.Issues) == MaxTrackerTasks {
			return
		}
		seen[key] = true
		state := oneLine(i.State, 40)
		it := trackedIssue{Key: key, Title: title, State: state, Category: youtrackCategory(state), Assignee: oneLine(i.Assignee, 80)}
		if !i.Open() {
			at := i.Resolved
			it.Category, it.Resolved = "done", &at
		}
		if p := i.Parent; p != nil && youtrackKey.MatchString(p.ID) && p.ID != key {
			it.Parent, it.ParentTitle = p.ID, oneLine(p.Summary, 160)
		}
		if p, ok := top(key); ok {
			it.GroupKey, it.Group = p.ID, nameOr(oneLine(p.Summary, 160), p.ID)
		} else if len(i.Subtasks) > 0 {
			it.GroupKey, it.Group, it.Head = key, title, true
		}
		t.Issues = append(t.Issues, it)
	}
	for _, i := range issues {
		add(i)
	}
	// a parent holds its subtasks: the open ones are shown under it, whoever
	// they are assigned to
	for _, i := range issues {
		for _, sub := range i.Subtasks {
			if sub.Open() {
				add(sub)
			}
		}
	}
	return json.Marshal(t)
}

// youtrackCategory guesses the kind of a state from its name, for a state
// the stage rules do not name. A resolved issue is done whatever its state.
func youtrackCategory(state string) string {
	s := strings.ToLower(state)
	switch {
	case strings.HasPrefix(s, "ready for"), strings.Contains(s, "to do"), strings.Contains(s, "backlog"), strings.HasPrefix(s, "open"), strings.HasPrefix(s, "submitted"):
		return "todo" // "Ready for development" is not begun, whatever word follows
	case strings.Contains(s, "review"):
		return "review"
	case strings.Contains(s, "test"), strings.Contains(s, "verif"), strings.Contains(s, "qa"), strings.Contains(s, "deploy"), strings.Contains(s, "release"):
		return "testing"
	case strings.Contains(s, "progress"), strings.Contains(s, "develop"), strings.Contains(s, "doing"):
		return "started"
	}
	return "todo"
}

// listYouTrackProjects lists the projects the token can see, for the picker.
func (l *Live) listYouTrackProjects() {
	c, token, ok := l.youtrackClient()
	if !ok {
		return
	}
	since, me := l.o.Now().Add(-ActivityFor), l.youtrackLogin()
	l.readDirect(feedProjects, func(ctx context.Context) (json.RawMessage, error) {
		list, _, err := c.Projects(ctx, token)
		if err != nil {
			return nil, err
		}
		// what the owner has in each proposes it; a failed reading proposes nothing
		mine, err := c.Involvement(ctx, token, me, since)
		if err != nil {
			mine = nil
		}
		out := listedProjects{System: youtrackID, Projects: []listedProject{}}
		seen := map[string]bool{}
		for _, p := range list {
			id, ok := projectKey(youtrackID, p.ShortName)
			if !ok || seen[id] {
				continue
			}
			seen[id] = true
			name := oneLine(p.Name, 80)
			if name == "" {
				name = id
			}
			in := mine[p.ShortName]
			out.Projects = append(out.Projects, listedProject{ID: id, Name: name, Mine: in.Tasks, Commented: in.Commented})
			if len(out.Projects) == MaxProjects {
				break
			}
		}
		sort.Slice(out.Projects, func(i, j int) bool {
			return strings.ToLower(out.Projects[i].Name) < strings.ToLower(out.Projects[j].Name)
		})
		return json.Marshal(out)
	})
}

// checkYouTrack asks YouTrack whether the saved token still works. When it
// cannot be reached nothing changes: no answer is not a refusal.
func (l *Live) checkYouTrack(all bool) {
	c, token, ok := l.youtrackClient()
	if !ok {
		return
	}
	if rec := l.integration(youtrackID); rec != nil && !all && !olderThan(rec.Checked, l.o.Now().UTC(), CheckEvery) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	login, err := c.Me(ctx, token)
	l.hmu.Lock()
	defer l.hmu.Unlock()
	rec := l.integration(youtrackID)
	if rec == nil {
		return
	}
	now := l.o.Now().UTC()
	switch {
	case errors.Is(err, host.ErrRejected):
		rec.Status = model.AccessExpired
	case err != nil:
		return
	default:
		rec.Status, rec.Account = model.AccessOk, login
	}
	rec.Checked = &now
	_ = l.o.Store.SaveIntegration(*rec)
}

// youtrackSite tells the Settings page how YouTrack is connected.
func (l *Live) youtrackSite() *model.TrackerSite {
	out := &model.TrackerSite{Address: l.youtrackAddress()}
	if rec := l.integration(youtrackID); rec != nil && out.Address != "" {
		out.Connected, out.Account = true, rec.Account
		out.Refused = rec.Status == model.AccessExpired
	}
	return out
}
