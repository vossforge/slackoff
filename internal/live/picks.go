// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
)

// This file keeps which repositories on GitHub and which projects of the
// tracker the owner works on. Every one the saved sign-in or the tracker's
// connector can see is listed; each is either worked on, left among the
// others, or hidden. Only the ones worked on are read: their pull requests,
// the reviews asked in them, the tracker's tasks in them. Every one starts
// among the others, so none of that is read before the owner picks; only
// what the owner did lately is counted, to propose some (proposals.go).

const (
	metaPicks    = "picks"
	feedProjects = "projects"
	// ReposEvery is how long the list of repositories on GitHub is reused.
	ReposEvery = time.Hour
	// MaxProjects is how many of a tracker's projects are listed.
	MaxProjects = 1000

	pickRepo    = "repo"
	pickProject = "project"
	pickShown   = "shown"
)

// pickStore is what is kept: the state of every repository and project
// that is not among the others. Repositories are kept by owner/name in
// lower case, projects by the kind of tracker and their id there.
type pickStore struct {
	Repos    map[string]string            `json:"repos,omitempty"`
	Projects map[string]map[string]string `json:"projects,omitempty"`
	// Shown holds the projects of the pages the owner hid, by their id;
	// Was what hiding one did to the picks behind it, to be undone when it
	// is shown again: "repo:owner/name" or "project:kind:id" to its state.
	Shown map[string]string `json:"shown,omitempty"`
	Was   map[string]string `json:"was,omitempty"`
}

func (l *Live) picks() pickStore {
	var p pickStore
	if text, ok, _ := l.o.Store.Meta(metaPicks); ok {
		_ = json.Unmarshal([]byte(text), &p)
	}
	return p
}

// repoState is the state of one repository: PickOther unless it was picked.
func (p pickStore) repoState(name string) string {
	return stateOr(p.Repos[strings.ToLower(name)])
}

func stateOr(s string) string {
	if s == model.PickWorking || s == model.PickHidden {
		return s
	}
	return model.PickOther
}

// working lists the ids in a map of states that are worked on, sorted.
func workingIDs(states map[string]string) []string {
	var out []string
	for id, s := range states {
		if s == model.PickWorking {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// pick changes the state of one repository or project.
func (p *pickStore) pick(scope, kind, id, state string) error {
	if state != model.PickWorking && state != model.PickOther && state != model.PickHidden {
		return refuse("a repository or a project is worked on, among the others, or hidden")
	}
	var states map[string]string
	switch scope {
	case pickRepo:
		id = strings.ToLower(strings.TrimSpace(id))
		if !github.ValidRepo(id) {
			return refuse("this is not the name of a repository on GitHub")
		}
		if p.Repos == nil {
			p.Repos = map[string]string{}
		}
		states = p.Repos
	case pickShown:
		id = strings.TrimSpace(id)
		if id == "" || len(id) > 200 {
			return refuse("this project no longer exists")
		}
		if state == model.PickWorking {
			return refuse("a project is shown or hidden")
		}
		if p.Shown == nil {
			p.Shown = map[string]string{}
		}
		states = p.Shown
	case pickProject:
		var ok bool
		if id, ok = projectKey(kind, id); !ok {
			return refuse("this is not the id of a project in this tracker")
		}
		if p.Projects == nil {
			p.Projects = map[string]map[string]string{}
		}
		if p.Projects[kind] == nil {
			p.Projects[kind] = map[string]string{}
		}
		states = p.Projects[kind]
	default:
		return refuse("pick a repository or a project")
	}
	if state == model.PickOther {
		delete(states, id)
	} else {
		states[id] = state
	}
	return nil
}

// setPick changes the state of one repository or of one project of the
// chosen tracker. When the projects worked on change, the tracker is read
// again at once.
func (l *Live) setPick(scope, id, state string) error {
	kind := ""
	if scope == pickProject {
		k, ok := trackerKindOf(l.settings().Tracker)
		if !ok {
			return refuse("choose your tracker in Settings first")
		}
		kind = k.id
	}
	name := id
	if scope == pickShown {
		if k, ok := trackerKindOf(l.settings().Tracker); ok {
			kind = k.id
		}
		if state == model.PickHidden {
			all := l.Facts().Projects
			i := slices.IndexFunc(all, func(p model.Project) bool { return p.ID == id })
			if i < 0 {
				return refuse("this project no longer exists")
			}
			name = all[i].Name
		}
	}
	var behind [2][]string
	if scope == pickShown {
		behind[0], behind[1] = l.behind(id, kind)
	}
	l.pmu.Lock()
	p := l.picks()
	before := strings.Join(workingIDs(p.Projects[kind]), "\n")
	err := p.pick(scope, kind, id, state)
	if err == nil && scope == pickShown {
		p.hideBehind(behind, kind, state == model.PickHidden)
		if state == model.PickHidden {
			p.Was["name:"+id] = name // to be listed when its tracker no longer shows it
		} else {
			delete(p.Was, "name:"+id)
		}
	}
	if err == nil {
		var data []byte
		if data, err = json.Marshal(p); err == nil {
			err = l.o.Store.SetMeta(metaPicks, string(data))
		}
		if err != nil {
			err = refuse("the choice could not be saved")
		}
	}
	l.pmu.Unlock()
	if err == nil && scope != pickRepo && before != strings.Join(workingIDs(p.Projects[kind]), "\n") {
		l.readTracker(true)
	}
	// a repository picked to work on gets its copy here at once
	if _, gh := connected(sites[0], l.integration(githubID), l.o.Now()); err == nil && scope == pickRepo && state == model.PickWorking && gh && l.copyDir() != "" {
		_ = l.getCopies(false)
	}
	return err
}

var (
	projectKeyID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,19}$`)
	gitlabPath   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,100}(?:/[a-z0-9][a-z0-9._-]{0,100}){1,5}$`)
)

// projectKey is the id a project is kept under, from the id the list or
// the owner gave: the key of a Jira or YouTrack project or of a Linear
// team, as its issues' keys start; owner/repo on GitHub; the full path on
// GitLab; for the other trackers, its name made fit for an address.
func projectKey(kind, id string) (string, bool) {
	id = strings.TrimSpace(id)
	switch kind {
	case "jira", "linear", "youtrack":
		return strings.ToUpper(id), projectKeyID.MatchString(id)
	case "github":
		return strings.ToLower(id), github.ValidRepo(id)
	case "gitlab":
		id = strings.ToLower(id)
		return id, gitlabPath.MatchString(id)
	}
	id = projectID(id)
	return id, id != "" && len(id) <= 80
}

// issuePick is the project an issue of the tracker is picked by, in the
// form projectKey gives.
func issuePick(kind string, i trackedIssue) string {
	switch kind {
	case "jira", "linear", "youtrack":
		p, _, _ := strings.Cut(i.Key, "-")
		return strings.ToUpper(p)
	case "github", "gitlab":
		p, _, _ := strings.Cut(i.Key, "#")
		return strings.ToLower(p)
	}
	return projectID(i.Project)
}

// projectWords is what a tracker calls the groups its tasks are in, and
// what their id is, for the request that lists them.
var projectWords = map[string][2]string{
	"jira":     {"projects", "the project's key, such as PAY, as its issues' keys start"},
	"linear":   {"teams", "the team's key, such as ENG, as its issues' identifiers start"},
	"youtrack": {"projects", "the project's short name, such as APP, as its issues' ids start"},
	"github":   {"repositories", "owner/repo"},
	"gitlab":   {"projects", "the project's full path, such as group/project"},
	"asana":    {"projects", "its name"},
	"clickup":  {"lists", "its name"},
	"trello":   {"boards", "its name"},
	"other":    {"projects", "its name"},
}

// projectsUnit is what the chosen tracker calls its projects, in words.
func projectsUnit(kind string) string {
	if w, ok := projectWords[kind]; ok {
		return w[0]
	}
	return "projects"
}

// --- the list of repositories on GitHub ---

// repoLook is the last list of repositories read from GitHub.
type repoLook struct {
	list    github.RepoList
	at      time.Time
	tried   time.Time
	loading bool
	problem error // why the last read failed; nil when it went well
	// found are what searches on GitHub found beyond a list that stopped
	// early; asked are the searches asked since the list was read, each once.
	found []github.Repo
	asked map[string]bool
	// acts is what the owner did lately, read with the list; it proposes
	// what to work on and picks nothing.
	acts []github.RepoActivity
}

// repoLister is a code host that can list the repositories a sign-in sees.
type repoLister interface {
	Repos(ctx context.Context, token string) (github.RepoList, error)
}

// repoSearcher is a code host that can find repositories by name.
type repoSearcher interface {
	SearchRepos(ctx context.Context, token, term string, owners []string) ([]github.Repo, error)
}

// maxAsked is how many searches are asked between two reads of the list.
const maxAsked = 50

// searchRepos asks GitHub for the repositories whose name holds the term,
// when the list stopped before the end, and adds what it finds to the
// list. Each term is asked once until the list is read again.
func (l *Live) searchRepos(text string) {
	searcher, ok := l.client(githubID).(repoSearcher)
	term := github.SearchTerm(text)
	if !ok || len(term) < 2 {
		return
	}
	l.mu.Lock()
	if !l.rlook.list.More || l.rlook.asked[term] || len(l.rlook.asked) >= maxAsked {
		l.mu.Unlock()
		return
	}
	if l.rlook.asked == nil {
		l.rlook.asked = map[string]bool{}
	}
	l.rlook.asked[term] = true
	owners := l.rlook.list.Owners
	l.mu.Unlock()
	go func() {
		key, missing, err := l.token(githubID)
		if err != nil || missing {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		repos, err := searcher.SearchRepos(ctx, key, term, owners)
		if err != nil || len(repos) == 0 {
			return
		}
		l.mu.Lock()
		have := map[string]bool{}
		for _, r := range l.rlook.list.Repos {
			have[strings.ToLower(r.Name)] = true
		}
		for _, r := range l.rlook.found {
			have[strings.ToLower(r.Name)] = true
		}
		for _, r := range repos {
			if !have[strings.ToLower(r.Name)] {
				have[strings.ToLower(r.Name)] = true
				l.rlook.found = append(l.rlook.found, r)
			}
		}
		l.mu.Unlock()
		l.changed()
	}()
}

// lookRepos reads the list of repositories from GitHub in the background,
// unless a read runs, or the last one is fresh and no new one is asked.
func (l *Live) lookRepos(fresh bool) {
	lister, ok := l.client(githubID).(repoLister)
	if !ok {
		return
	}
	now := l.o.Now()
	l.mu.Lock()
	if l.rlook.loading || !fresh && !l.rlook.tried.IsZero() && now.Sub(l.rlook.tried) < ReposEvery {
		l.mu.Unlock()
		return
	}
	l.rlook.loading, l.rlook.tried = true, now
	l.mu.Unlock()
	go func() {
		defer l.changed()
		list, err := l.listRepos(lister)
		var acts []github.RepoActivity
		if err == nil {
			acts = l.readActivity(now)
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		l.rlook.loading = false
		if err != nil {
			l.rlook.problem = err
			return
		}
		if acts != nil { // a reading that failed leaves the last one
			l.rlook.acts = acts
		}
		// the list is as GitHub gave it when the read began: the clock is not
		// read again from the background
		l.rlook.list, l.rlook.at, l.rlook.problem = list, now.UTC(), nil
		l.rlook.asked = nil // what was found stays; a search may be asked again

	}()
}

func (l *Live) listRepos(lister repoLister) (github.RepoList, error) {
	key, missing, err := l.token(githubID)
	if err != nil || missing {
		return github.RepoList{}, host.ErrRejected
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return lister.Repos(ctx, key)
}

// reposProblem says in a few words that the list could not be read, and
// why with what to do apart; neither ever holds the saved sign-in.
func reposProblem(err error) (text, why string) {
	var refused host.Refused
	switch {
	case err == nil:
		return "", ""
	case errors.Is(err, host.ErrRejected):
		return "GitHub: token refused", "GitHub no longer accepts the saved token. Connect again with a new one in Settings, under Connections."
	case errors.As(err, &refused) && refused.Reason == github.SSONote:
		return "GitHub: an organisation needs access", "" // its steps are the list's Fix
	case errors.As(err, &refused):
		return "GitHub: access refused", refused.Reason
	case errors.Is(err, host.ErrRefused):
		return "GitHub: the token may not list repositories", "Give the token read access to the repositories' metadata (or the repo scope), and connect again."
	}
	return "GitHub: not reachable", "GitHub could not be reached. Try again in a moment."
}

// ssoSteps are what to do on GitHub so that a token sees the repositories
// of organisations with single sign-on: n of them, named when GitHub named
// them.
func ssoSteps(names []string, n int) []model.HowStep {
	org := "the organisation"
	switch {
	case len(names) > 0 && len(names) == n:
		org = joinAnd(names)
	case n > 1:
		org = "each organisation"
	}
	return []model.HowStep{
		{Text: "On GitHub open ", Link: "https://github.com/settings/tokens", LinkText: "Settings → Developer settings → Personal access tokens", After: "."},
		{Text: "Next to this token, click Configure SSO."},
		{Text: "Click Authorize next to " + org + "."},
		{Text: `Come back and click "Read the list again".`},
	}
}

// joinAnd writes "a", "a and b", "a, b and c".
func joinAnd(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// --- what the picker page is shown ---

// pickFacts says what can be picked, and counts what is picked for the
// home page. The list of repositories is read when it is not known or old.
func (l *Live) pickFacts(f *model.Facts, setup *model.Setup, in *Inputs) {
	p := l.picks()
	out := &model.Picks{}
	_, gh := connected(sites[0], l.integration(githubID), f.FetchedAt)
	in.GitHub = gh
	var look repoLook
	if gh {
		in.Picked = len(workingIDs(p.Repos))
		l.mu.Lock()
		look = l.rlook
		l.mu.Unlock()
		if !look.loading && (look.tried.IsZero() || l.o.Now().Sub(look.tried) >= ReposEvery) {
			l.lookRepos(false)
			look.loading = true
		}
		out.Repos = repoPicks(look, p.Repos)
	}
	kind := ""
	if k, ok := trackerKindOf(f.Settings.Tracker); ok {
		kind = k.id
	}
	listed := l.listedProjectIDs(kind)
	if out.Repos != nil {
		out.Repos.Proposals = repoProposals(look.acts, p.Repos, kind, listed, f.FetchedAt)
	}
	if k, ok := trackerKindOf(f.Settings.Tracker); ok {
		in.TrackerUnit = projectsUnit(k.id)
		in.ProjectsPicked = len(workingIDs(p.Projects[k.id]))
		if k.id == "github" && gh {
			out.Projects = repoPicks(look, p.Projects[k.id])
			out.Projects.Access = nil
			out.Projects.Proposals = repoProposals(look.acts, p.Projects[k.id], "", nil, f.FetchedAt)
		} else {
			out.Projects = l.projectPicks(k, p.Projects[k.id], in.Engine)
			out.Projects.Proposals = projectProposals(l.listed(k.id), p.Projects[k.id], namedProjects(k.id, look.acts))
		}
		out.Projects.What = k.name
		out.Projects.Unit = projectsUnit(k.id)
		if k.id == "other" {
			out.Projects.What = "your tracker"
		}
	}
	if out.Repos != nil || out.Projects != nil {
		setup.Picks = out
	}
}

// repoPicks lists the repositories read from GitHub with their states.
func repoPicks(look repoLook, states map[string]string) *model.PickList {
	out := &model.PickList{What: "GitHub", Unit: "repositories", Items: []model.PickItem{}, Listed: !look.at.IsZero(), Loading: look.loading}
	out.Problem, out.Why = reposProblem(look.problem)
	var refused host.Refused
	if errors.As(look.problem, &refused) && refused.Reason == github.SSONote {
		var sso github.SSORequired
		var names []string
		if errors.As(look.problem, &sso) && sso.Org != "" {
			names = []string{sso.Org}
		}
		out.Fix = ssoSteps(names, 1)
	}
	if out.Listed {
		at := look.at
		out.ReadAt = &at
	}
	seen := map[string]bool{}
	for _, r := range append(slices.Clip(look.list.Repos), look.found...) {
		id := strings.ToLower(r.Name)
		if seen[id] {
			continue
		}
		seen[id] = true
		owner, _, _ := strings.Cut(r.Name, "/")
		out.Items = append(out.Items, model.PickItem{ID: id, Name: r.Name, Owner: owner, State: stateOr(states[id]), Private: r.Private, Archived: r.Archived})
	}
	// a list that stopped early cannot say a picked one is gone
	out.Items = append(out.Items, gone(states, seen, out.Listed && !look.list.More)...)
	out.More = look.list.More
	if n := look.list.HiddenOrgs; n > 0 {
		orgs := "1 organisation needs access"
		if n > 1 {
			orgs = fmt.Sprintf("%d organisations need access", n)
		}
		out.Access = append(out.Access, model.AccessNote{Note: model.Note{Text: orgs, Label: "How"}, Steps: ssoSteps(look.list.HiddenOrgNames, n)})
	}
	// GitHub does not tell a token that an organisation has yet to approve
	// it; a fine-grained token that sees no repository at all is the sign.
	if look.list.FineGrained && len(look.list.Repos) == 0 && out.Listed && look.problem == nil {
		out.Access = append(out.Access, model.AccessNote{Note: model.Note{Text: "No repositories visible to this token", Label: "Why", Detail: github.PendingNote}})
	}
	return out
}

// gone lists what was picked and is not in the list: still shown, so that
// it can be left, and marked when a list was read.
func gone(states map[string]string, seen map[string]bool, listed bool) []model.PickItem {
	var out []model.PickItem
	for id, s := range states {
		if seen[id] {
			continue
		}
		owner := ""
		if o, _, ok := strings.Cut(id, "/"); ok {
			owner = o
		}
		out = append(out, model.PickItem{ID: id, Name: id, Owner: owner, State: stateOr(s), Gone: listed})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// listedProjects is what a read of the tracker's projects keeps.
type listedProjects struct {
	System   string          `json:"system"`
	Projects []listedProject `json:"projects"`
}

type listedProject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Mine is how many of its tasks are the owner's, open or changed in
	// the last 30 days; Commented on how many the owner commented lately.
	Mine      int `json:"mine,omitempty"`
	Commented int `json:"commented,omitempty"`
}

// listed is the tracker's projects as last listed; none when the list is
// of another tracker.
func (l *Live) listed(kind string) []listedProject {
	var got listedProjects
	if s := l.fed(feedProjects); kind == "" || len(s.Data) == 0 || json.Unmarshal(s.Data, &got) != nil || got.System != kind {
		return nil
	}
	return got.Projects
}

// listedProjectIDs are the ids of the tracker's projects as last listed.
func (l *Live) listedProjectIDs(kind string) map[string]bool {
	out := map[string]bool{}
	for _, p := range l.listed(kind) {
		out[p.ID] = true
	}
	return out
}

// projectPicks lists the tracker's projects, as its connector last listed them.
func (l *Live) projectPicks(k trackerKind, states map[string]string, agent string) *model.PickList {
	s := l.fed(feedProjects)
	out := &model.PickList{Items: []model.PickItem{}, Loading: l.feeding(feedProjects)}
	var got listedProjects
	if len(s.Data) > 0 && json.Unmarshal(s.Data, &got) == nil && got.System == k.id && s.At != nil {
		out.Listed = true
		at := *s.At
		out.ReadAt = &at
	}
	var note model.Note
	if direct(k.id) {
		note = l.youtrackNote(s)
	} else if pf, ok := projectsFeed(l.settings()); ok {
		note = feedNote(s, pf, agent)
	}
	out.Problem, out.Why = note.Text, note.Detail
	seen := map[string]bool{}
	if out.Listed {
		for _, p := range got.Projects {
			seen[p.ID] = true
			out.Items = append(out.Items, model.PickItem{ID: p.ID, Name: p.Name, State: stateOr(states[p.ID])})
		}
	}
	out.Items = append(out.Items, gone(states, seen, out.Listed)...)
	return out
}

// projectsFeed is the read of the chosen tracker's projects.
func projectsFeed(set model.Settings) (feed, bool) {
	k, ok := trackerFeed(set)
	if !ok {
		return feed{}, false
	}
	kind, _ := trackerKindOf(set.Tracker)
	k.id = feedProjects
	k.what = "list of " + projectsUnit(kind.id) + " in " + kind.name
	if kind.id == "other" {
		k.what = "list of projects in your tracker"
	}
	return k, true
}

// readProjects lists the chosen tracker's projects: through its connector,
// or for GitHub's issues, from GitHub itself when it is connected.
func (l *Live) readProjects() {
	set := l.settings()
	k, ok := projectsFeed(set)
	if !ok {
		return
	}
	if direct(set.Tracker) {
		l.listYouTrackProjects()
		return
	}
	if set.Tracker == "github" {
		if _, gh := connected(sites[0], l.integration(githubID), l.o.Now()); gh {
			l.lookRepos(true)
			return
		}
	}
	l.readFeed(k, feedRead{prompt: projectsPrompt(set.Tracker), keep: keepProjects(set.Tracker)}, true)
}

func projectsPrompt(kind string) func([]string) string {
	k, _ := trackerKindOf(kind)
	words := projectWords[k.id]
	where := k.name
	if k.id == "other" {
		where = "the tracker"
	}
	return func(use []string) string {
		return fmt.Sprintf(`List the %s the owner can see in %s, through the connector %s; at most %d, by name. Change nothing.

Answer with one JSON object of this shape:
{"connected": true,
 "projects": [{"id": "%s", "name": "its name, as %s shows it",
   "mine": how many of its tasks are assigned to the owner and open or changed in the last 30 days,
   "commented": on how many of its tasks the owner commented in the last 30 days}]}`, words[0], where, strings.Join(use, ", "), MaxProjects, words[1], where)
	}
}

// keepProjects checks the list of projects and keeps what may be kept.
func keepProjects(kind string) func([]byte, json.RawMessage) (json.RawMessage, error) {
	return func(answer []byte, _ json.RawMessage) (json.RawMessage, error) {
		var got struct {
			Projects []struct {
				ID        string `json:"id"`
				Name      string `json:"name"`
				Mine      int    `json:"mine"`
				Commented int    `json:"commented"`
			} `json:"projects"`
		}
		if err := json.Unmarshal(answer, &got); err != nil || got.Projects == nil {
			return nil, errors.New("the answer is not in the agreed shape")
		}
		k, ok := trackerKindOf(kind)
		if !ok {
			return nil, errors.New("no tracker is chosen")
		}
		out := listedProjects{System: k.id, Projects: []listedProject{}}
		seen := map[string]bool{}
		for _, p := range got.Projects {
			raw := p.ID
			if projectWords[k.id][1] == "its name" || raw == "" {
				raw = p.Name
			}
			id, ok := projectKey(k.id, raw)
			if !ok || seen[id] {
				continue
			}
			seen[id] = true
			name := oneLine(p.Name, 80)
			if name == "" {
				name = id
			}
			out.Projects = append(out.Projects, listedProject{ID: id, Name: name, Mine: tally(p.Mine), Commented: tally(p.Commented)})
			if len(out.Projects) == MaxProjects {
				break
			}
		}
		sort.Slice(out.Projects, func(i, j int) bool {
			return strings.ToLower(out.Projects[i].Name) < strings.ToLower(out.Projects[j].Name)
		})
		return json.Marshal(out)
	}
}

// tally keeps a count an answer gave within reason.
func tally(n int) int { return min(max(n, 0), 999) }

// workingProjects names the projects of the chosen tracker the owner works
// on, with their names where the list has them, for the request that reads
// the tracker.
func (l *Live) workingProjects(kind string) []string {
	ids := workingIDs(l.picks().Projects[kind])
	byID := map[string]string{}
	var got listedProjects
	if s := l.fed(feedProjects); json.Unmarshal(s.Data, &got) == nil && got.System == kind {
		for _, p := range got.Projects {
			byID[p.ID] = p.Name
		}
	}
	var names []string
	for _, id := range ids {
		if n := byID[id]; n != "" && n != id {
			names = append(names, fmt.Sprintf("%s (%s)", n, id))
		} else {
			names = append(names, id)
		}
	}
	return names
}

// workedOn says whether the pull requests of a repository on a code host
// are shown: on GitHub only the ones of the repositories worked on.
// askedIn says in which repositories a review asked of the owner is shown:
// any one the owner did not hide. Being asked is about the owner whichever
// repository it is in.
func (l *Live) askedIn(s site) func(repo string) bool {
	if s.id != githubID {
		return func(string) bool { return true }
	}
	p := l.picks()
	return func(repo string) bool { return p.repoState(repo) != model.PickHidden }
}

func (l *Live) workedOn(s site) func(repo string) bool {
	if s.id != githubID {
		return func(string) bool { return true }
	}
	p := l.picks()
	return func(repo string) bool { return p.repoState(repo) == model.PickWorking }
}

// --- a project of the pages hidden by the owner ---

// behind are the picks a project of the pages stands for: the repositories
// on GitHub of its name, and the tracker's project of its id or its name.
// Hiding it hides them, so it is not read nor proposed again.
func (l *Live) behind(id, kind string) (repos, projects []string) {
	name := strings.ToLower(id)
	l.mu.Lock()
	for _, r := range append(slices.Clip(l.rlook.list.Repos), l.rlook.found...) {
		if _, short, _ := strings.Cut(strings.ToLower(r.Name), "/"); short == name || strings.EqualFold(r.Name, id) {
			repos = append(repos, strings.ToLower(r.Name))
		}
	}
	l.mu.Unlock()
	for _, p := range l.listed(kind) {
		if strings.EqualFold(p.ID, id) || projectID(p.Name) == projectID(id) {
			projects = append(projects, p.ID)
		}
	}
	if k, ok := projectKey(kind, id); ok && kind != "" && !slices.Contains(projects, k) {
		if _, picked := l.picks().Projects[kind][k]; picked {
			projects = append(projects, k)
		}
	}
	return repos, projects
}

// hideBehind hides the picks behind a project of the pages, keeping what
// they were; shown again, they are as they were.
func (p *pickStore) hideBehind(behind [2][]string, kind string, hide bool) {
	if p.Was == nil {
		p.Was = map[string]string{}
	}
	one := func(scope, key, id string, states map[string]string) {
		if hide {
			if _, kept := p.Was[key]; !kept {
				p.Was[key] = stateOr(states[id])
			}
			_ = p.pick(scope, kind, id, model.PickHidden)
			return
		}
		if was, kept := p.Was[key]; kept {
			_ = p.pick(scope, kind, id, was)
			delete(p.Was, key)
		}
	}
	for _, r := range behind[0] {
		one(pickRepo, "repo:"+r, r, p.Repos)
	}
	for _, id := range behind[1] {
		if kind != "" {
			one(pickProject, "project:"+kind+":"+id, id, p.Projects[kind])
		}
	}
}

// hideProjects takes the projects the owner hid off the pages, with the
// tracker's tasks in them, so that they count nowhere; the tasks begun in
// the app stay where they are. What is hidden is listed to be shown again.
func (l *Live) hideProjects(f *model.Facts) {
	picks := l.picks()
	hidden := picks.Shown
	if len(hidden) == 0 {
		return
	}
	gone := map[string]bool{}
	kept := f.Projects[:0]
	for _, p := range f.Projects {
		if hidden[p.ID] == model.PickHidden {
			gone[p.ID] = true
			f.HiddenProjects = append(f.HiddenProjects, model.HiddenProject{ID: p.ID, Name: p.Name})
			continue
		}
		kept = append(kept, p)
	}
	f.Projects = kept
	// hidden with the picks behind it, it may no longer be read at all
	for id, state := range hidden {
		if state == model.PickHidden && !gone[id] {
			gone[id] = true
			f.HiddenProjects = append(f.HiddenProjects, model.HiddenProject{ID: id, Name: nameOr(picks.Was["name:"+id], id)})
		}
	}
	slices.SortFunc(f.HiddenProjects, func(a, b model.HiddenProject) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	tasks := f.Tasks[:0]
	for _, t := range f.Tasks {
		if !gone[t.Project] || t.Started {
			tasks = append(tasks, t)
		}
	}
	f.Tasks = tasks
}
