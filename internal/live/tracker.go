// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/store"
)

// This file reads the owner's tasks from the tracker connected inside the
// chosen agent (Jira, Linear, GitHub or GitLab issues, Asana, ClickUp,
// Trello, or another the owner describes) and shows them in the same list
// as the tasks written in the app. YouTrack is read by the app itself, with
// a token (youtrack.go), and its tasks join the same list. A tracker's task is only read:
// it is changed in the tracker itself.

const (
	// TrackerDefault is how old a read of the tracker may be before it is
	// read again, while the app is looked at, when the owner chose nothing else.
	TrackerDefault = 15 * time.Minute
	// MaxTrackerTasks is how many of the tracker's tasks are kept.
	MaxTrackerTasks = 500
	// ResolvedFor is how long a resolved task is still shown.
	ResolvedFor = 14 * 24 * time.Hour

	trackerTimeout = 300 * time.Second
)

// trackerEvery is how often the tracker is read by itself; false when it is
// read only when the owner presses refresh.
func trackerEvery(set model.Settings) (time.Duration, bool) {
	switch set.TrackerEvery {
	case -1:
		return 0, false
	case 2, 5, 15, 30, 60:
		return time.Duration(set.TrackerEvery) * time.Minute, true
	}
	return TrackerDefault, true
}

// everyWords is the interval in words, for the owner.
func everyWords(set model.Settings) string {
	d, ok := trackerEvery(set)
	switch {
	case !ok:
		return "when you press refresh"
	case d == time.Hour:
		return "every hour"
	}
	return fmt.Sprintf("every %d minutes", int(d.Minutes()))
}

// trackerFeed is the read of the tracker the owner chose, or false when
// none is chosen.
func trackerFeed(set model.Settings) (feed, bool) {
	k, ok := trackerKindOf(set.Tracker)
	if !ok {
		return feed{}, false
	}
	f := feed{id: feedTracker, what: k.name, timeout: trackerTimeout, words: k.words, plug: k.plug,
		connector: strings.TrimSpace(set.TrackerConnector), about: set.TrackerAbout}
	if k.id == "other" {
		f.what = "tracker"
		if strings.TrimSpace(set.TrackerAbout) == "" {
			f.words = []string{"tracker"}
			for _, o := range trackerKinds {
				f.words = append(f.words, o.words...)
			}
		}
	}
	return f, true
}

// tracked is what is kept of one read of the tracker.
type tracked struct {
	System string         `json:"system"` // the kind of tracker
	Site   string         `json:"site"`   // the tracker's address, where its links need it
	Issues []trackedIssue `json:"issues"`
}

type trackedIssue struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	State    string `json:"state"`
	Category string `json:"category"` // todo, started, review, testing, done
	Assignee string `json:"assignee,omitempty"`
	// Pulls are the addresses of the pull requests the tracker links to it.
	Pulls       []string   `json:"pulls,omitempty"`
	Resolved    *time.Time `json:"resolved,omitempty"`
	Parent      string     `json:"parent,omitempty"`
	ParentTitle string     `json:"parentTitle,omitempty"`
	Project     string     `json:"project,omitempty"` // where the key does not say it
	// Group is the project the work belongs to: a Linear project, a Jira
	// epic or a milestone; empty when none. Never a sprint, a cycle or an
	// iteration: those are times the work is planned in, not projects.
	Group string `json:"group,omitempty"`
	// GroupKey is the key of the issue that is the group, where a parent
	// issue is the project (YouTrack): the project is known by it, and named
	// by Group.
	GroupKey string `json:"groupKey,omitempty"`
	// Head says the issue is a project itself, a parent of others: it is
	// shown as the project and not as one of its tasks.
	Head bool `json:"head,omitempty"`
	// Backlog says the task waits in the backlog, planned into no sprint,
	// cycle or iteration.
	Backlog bool `json:"backlog,omitempty"`
}

// groupWords say, for each tracker, what a task's group is: the project
// its work belongs to, which the pages show as a project. A sprint, a cycle
// or an iteration is not one: it is when the work is planned, and a task in
// one belongs to its project, or to its parent's.
var groupWords = map[string]string{
	"linear": "the name of its Linear project, or of its parent issue's project when it is in none; empty when neither. Never its cycle",
	"jira":   "the name of its epic, or of its parent's epic when it is a sub-task; empty when none. Never its sprint",
	"gitlab": "the title of its milestone, or empty. Never its iteration",
	"github": "the title of its milestone, or empty",
}

// groupKinds are the kinds of group the read may name; the timed ones are
// not projects.
var groupKinds = map[string]bool{"project": true, "epic": true, "milestone": true, "sprint": false, "cycle": false, "iteration": false}

// timedGroup tells a sprint, a cycle or an iteration by its name, for a read
// that did not say the kind: "Sprint 12", "Cycle 14", "Iteration 3", "Q3
// Sprint 2", "Current sprint". A project that only has the word in it, as
// "Billing cycle rework", stays a project.
var timedGroup = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:sprint|cycle|iteration|спринт|цикл|итерация)\s*[#№:-]?\s*\d|^(?:(?:the|current|active|next|this|текущий|текущая)\s+)?(?:sprint|cycle|iteration|спринт|цикл|итерация)$`)

// projectGroup is the group a task may be shown under as a project: none
// when it is a sprint, a cycle or an iteration, by the kind the read named
// or, without one, by its name.
func projectGroup(name, kind string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if ok, known := groupKinds[strings.ToLower(strings.TrimSpace(kind))]; known && !ok {
		return ""
	}
	if timedGroup.MatchString(name) {
		return ""
	}
	return name
}

var (
	jiraKey     = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,19}-[0-9]{1,9}$`)
	youtrackKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,19}-[0-9]{1,9}$`)
	githubKey   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}#[0-9]{1,9}$`)
	gitlabKey   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,100}(?:/[A-Za-z0-9][A-Za-z0-9._-]{0,100}){1,5}#[0-9]{1,9}$`)
	asanaKey    = regexp.MustCompile(`^[0-9]{6,20}$`)
	clickupKey  = regexp.MustCompile(`^[a-z0-9]{6,12}$`)
	trelloKey   = regexp.MustCompile(`^[A-Za-z0-9]{8}$`)
	otherKey    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._#/-]{0,59}$`)
	jiraSite    = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)+$`)
	slug        = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,62})$`)
)

// trackerKeys are what a key looks like in each tracker.
var trackerKeys = map[string]*regexp.Regexp{"jira": jiraKey, "linear": jiraKey, "youtrack": youtrackKey, "github": githubKey,
	"gitlab": gitlabKey, "asana": asanaKey, "clickup": clickupKey, "trello": trelloKey, "other": otherKey}

// trackerSays is, for each tracker, what its key and its site are.
var trackerSays = map[string][2]string{
	"jira":     {"the issue's key exactly as Jira shows it, such as PAY-12", `the address of the Jira site without https, such as "example.atlassian.net"`},
	"linear":   {"the issue's identifier exactly as Linear shows it, such as ENG-12", `the workspace's short name as in its links ("acme" for linear.app/acme)`},
	"github":   {"owner/repo#12, with the repository's owner and name and the issue's number", `""`},
	"gitlab":   {"group/project#12, with the project's full path and the issue's number", `the GitLab host without https, such as "gitlab.com"`},
	"youtrack": {"the issue's id exactly as YouTrack shows it, such as APP-12", `the address of the YouTrack site without https, such as "example.youtrack.cloud"`},
	"asana":    {"the task's numeric gid", `""`},
	"clickup":  {"the task's id exactly as ClickUp gives it, such as 86a1b2c3d", `""`},
	"trello":   {"the card's short link: the 8 letters and digits after trello.com/c/", `""`},
	"other":    {"the task's id or key exactly as the tracker shows it", `""`},
}

func trackerPrompt(set model.Settings, only ...string) func([]string) string {
	k, _ := trackerKindOf(set.Tracker)
	in := ""
	if len(only) > 0 {
		in = fmt.Sprintf("\n\nRead only from these %s, and from no other: %s.", projectsUnit(k.id), strings.Join(only, ", "))
	}
	return func(use []string) string {
		where := k.name
		if k.id == "other" {
			where = "the tracker"
			if about := strings.TrimSpace(set.TrackerAbout); about != "" {
				where = fmt.Sprintf("the tracker the owner describes so: %q", about)
			}
		}
		says := trackerSays[k.id]
		project := ""
		if k.id == "asana" || k.id == "clickup" || k.id == "trello" || k.id == "other" {
			project = "\n   \"project\": \"the name of its project, list or board\","
		}
		if g, ok := groupWords[k.id]; ok {
			project += "\n   \"group\": \"" + strings.ReplaceAll(g, `"`, `\"`) + "\","
			project += "\n   \"groupKind\": \"project\" or \"epic\" or \"milestone\": what that group is, or empty,"
		}
		project += "\n   \"backlog\": true when it waits in the backlog, planned into no sprint, cycle or iteration, else false,"
		return fmt.Sprintf(`Read the owner's tasks from %s through the connector %s.`+in+`

Take the tasks assigned to the owner (the account the connector signs in as) that are open, and those resolved in the last 14 days; at most %d, the most recently changed first. Ask the tracker for the assignee: a task assigned to someone else, or to nobody, is not the owner's.

Answer with one JSON object of this shape:
{"connected": true,
 "site": %s,
 "issues": [{"key": "%s",
   "title": "its title, shortened to 12 words at most",
   "mine": true when it is assigned to the owner, false when to someone else or to nobody,
   "assignee": "the name of whom it is assigned to, or empty",
   "pulls": ["the address of each pull or merge request the tracker links to it; none when it links none"],
   "state": "the name of its state, status or column in the tracker",
   "category": "todo" or "started" or "review" or "testing" or "done": the kind of its state as the tracker itself keeps it (the state's type, status category or workflow stage), never guessed from the name alone, as teams name their states as they like. Not begun yet (to do, backlog, ready for development) is todo; being worked on is started; in code review is review; being tested or waiting for a release is testing; finished or cancelled is done,
   "resolved": "when it was resolved, as 2026-03-01T12:00:00Z, or empty",%s
   "parent": "the key of its epic or parent task, or empty",
   "parentTitle": "the title of that parent, shortened, or empty"}]}`, where, strings.Join(use, ", "), MaxTrackerTasks, says[1], says[0], project)
	}
}

// keepTracked checks the tracker's answer and keeps what may be kept.
func keepTracked(kind string, now time.Time) func([]byte, json.RawMessage) (json.RawMessage, error) {
	return func(answer []byte, _ json.RawMessage) (json.RawMessage, error) {
		var got struct {
			Site   string `json:"site"`
			Issues []struct {
				Key, Title, State, Category, Resolved, Parent, ParentTitle, Project, Group, GroupKind, Assignee string
				Pulls                                                                                           []string
				Mine                                                                                            *bool // false: the tracker says someone else holds it, or nobody
				Backlog                                                                                         bool
			} `json:"issues"`
		}
		if err := json.Unmarshal(answer, &got); err != nil || got.Issues == nil {
			return nil, errors.New("the answer is not in the agreed shape")
		}
		k, ok := trackerKindOf(kind)
		if !ok {
			return nil, errors.New("no tracker is chosen")
		}
		t := tracked{System: k.id, Site: strings.ToLower(strings.TrimSpace(got.Site)), Issues: []trackedIssue{}}
		t.Site = t.checkedSite() // none: no link then, but the tasks are still shown
		key := trackerKeys[t.System]
		seen := map[string]bool{}
		for _, i := range got.Issues {
			k := strings.TrimSpace(i.Key)
			if !key.MatchString(k) || seen[k] || (i.Mine != nil && !*i.Mine) {
				continue
			}
			it := trackedIssue{Key: k, Title: oneLine(i.Title, 160), State: oneLine(i.State, 40),
				Category: strings.ToLower(strings.TrimSpace(i.Category)), Project: oneLine(i.Project, 40), Backlog: i.Backlog,
				Assignee: oneLine(i.Assignee, 80), Pulls: pullLinks(i.Pulls)}
			if _, grouped := groupWords[t.System]; grouped {
				it.Group = oneLine(projectGroup(i.Group, i.GroupKind), 60)
			}
			switch it.Category {
			case "todo", "started", "review", "testing":
			case "done":
				r, err := time.Parse(time.RFC3339, strings.TrimSpace(i.Resolved))
				if err != nil || now.Sub(r) > ResolvedFor {
					continue // resolved long ago, or nobody knows when
				}
				r = r.UTC()
				it.Resolved = &r
			default:
				it.Category = "todo"
			}
			if it.Title == "" {
				continue
			}
			if p := strings.TrimSpace(i.Parent); key.MatchString(p) {
				it.Parent, it.ParentTitle = p, oneLine(i.ParentTitle, 160)
			}
			seen[k] = true
			t.Issues = append(t.Issues, it)
			if len(t.Issues) == MaxTrackerTasks {
				break
			}
		}
		return json.Marshal(t)
	}
}

// issueLink builds the address of an issue from its key and the site the
// tracker named; never from a link the model wrote. Empty when the
// tracker's address is not known.
func issueLink(t tracked, key string) string {
	switch t.System {
	case "jira":
		if t.Site != "" {
			return "https://" + t.Site + "/browse/" + key
		}
	case "youtrack":
		if t.Site != "" {
			return "https://" + t.Site + "/issue/" + key
		}
	case "linear":
		if t.Site != "" {
			return "https://linear.app/" + t.Site + "/issue/" + key
		}
	case "github":
		if repo, n, ok := strings.Cut(key, "#"); ok {
			return "https://github.com/" + repo + "/issues/" + n
		}
	case "gitlab":
		host := t.Site
		if host == "" {
			host = "gitlab.com"
		}
		if path, n, ok := strings.Cut(key, "#"); ok {
			return "https://" + host + "/" + path + "/-/issues/" + n
		}
	case "asana":
		return "https://app.asana.com/0/0/" + key
	case "clickup":
		return "https://app.clickup.com/t/" + key
	case "trello":
		return "https://trello.com/c/" + key
	}
	return ""
}

// issueProject is the project an issue belongs to: from its key where the
// key says it, otherwise as the tracker named it.
func issueProject(t tracked, i trackedIssue, name string, names map[string]string) (id, label string) {
	// a parent issue that is the project, known by its key
	if i.GroupKey != "" {
		return projectID(i.GroupKey), nameOr(i.Group, i.GroupKey)
	}
	// the project the work belongs to, by its own name, before the team or
	// the project the key says; never a sprint or a cycle, which a read kept
	// from before may still name
	if g := projectID(projectGroup(i.Group, "")); g != "" {
		return g, i.Group
	}
	switch t.System {
	case "jira", "linear", "youtrack":
		p, _, _ := strings.Cut(i.Key, "-")
		return p, nameOr(names[strings.ToUpper(p)], p)
	case "github", "gitlab":
		path, _, _ := strings.Cut(i.Key, "#")
		p := path[strings.LastIndex(path, "/")+1:]
		return p, p
	}
	label = projectGroup(i.Project, "")
	if projectID(label) == "" {
		label = name
	}
	return projectID(label), label
}

// pickedProject is the project a picked one is shown as, as issueProject
// names the project of its issues.
func pickedProject(kind, pick string) string {
	switch kind {
	case "jira", "linear", "youtrack":
		return pick
	case "github", "gitlab":
		return pick[strings.LastIndex(pick, "/")+1:]
	}
	return projectID(pick)
}

// nameOr is the real name when there is one.
func nameOr(name, id string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return id
}

// projectID makes a name fit to stand in an address.
func projectID(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// trackerStage turns the tracker's state into the stages of a task (SPEC
// 5.2): by the owner's rules for this tracker (or its usual ones) where one
// names the state, otherwise by the kind of the state, never by a name the
// rules do not know (teams name their states as they like): in progress 1,
// in review 3, testing and done 5, not begun yet 0.
func trackerStage(rules []model.StageRule, state, category string) int {
	for _, r := range rules {
		if strings.EqualFold(strings.TrimSpace(r.State), strings.TrimSpace(state)) {
			return r.Stage
		}
	}
	switch category {
	case "started":
		return 1
	case "review":
		return 3
	case "testing", "done":
		return 5
	}
	return 0
}

// trackerBegun says whether the tracker's ticket is work begun: its kind
// of state says so, or a rule puts its state past the start. Such a ticket
// is not done from nothing, and its task does not start again with a plan.
func trackerBegun(category string, stage int) bool {
	switch category {
	case "started", "review", "testing":
		return true
	case "done":
		return false
	}
	return stage > 0
}

// stageRulesOf are the owner's rules for a tracker, or its usual ones.
func stageRulesOf(set model.Settings, k trackerKind) []model.StageRule {
	if r, ok := set.TrackerStages[k.id]; ok {
		return r
	}
	return k.stages
}

// trackerFacts adds the tracker's tasks to what the pages are shown, and
// starts a new read when the last one is old. Read only on refresh, the
// tracker is still read once when it is chosen.
func (l *Live) trackerFacts(f *model.Facts, in *Inputs, engineReady bool) {
	k, ok := trackerFeed(f.Settings)
	if !ok {
		return
	}
	kind, _ := trackerKindOf(f.Settings.Tracker)
	in.TrackerName, in.TrackerEvery = kind.name, everyWords(f.Settings)
	now := l.o.Now().UTC()
	s := l.fed(k.id)
	every, auto := trackerEvery(f.Settings)
	picked := map[string]bool{}
	for _, id := range workingIDs(l.picks().Projects[kind.id]) {
		picked[id] = true
	}
	in.TrackerUnit, in.ProjectsPicked = projectsUnit(kind.id), len(picked)
	// YouTrack is read by the app itself, with its token: it needs no agent
	in.TrackerDirect = direct(kind.id)
	ready := engineReady
	if in.TrackerDirect {
		ready = l.youtrackReady()
	}
	if len(picked) == 0 {
		// nothing is read, and nothing read before is shown, until the owner
		// picks; a connector the list of projects could not use is a step
		if in.TrackerDirect {
			in.TrackerNote = l.youtrackNote(l.fed(feedProjects))
		} else if pf, ok := projectsFeed(f.Settings); ok {
			in.TrackerNote = feedNote(l.fed(feedProjects), pf, in.Engine)
		}
		return
	}
	if last, ok := l.idle(k.id); ready && ok && (last.Tried == nil || auto && olderThan(last.Tried, now, every) || retryDue(last, now, max(every, time.Hour))) {
		l.readTracker(false)
	}
	if in.TrackerDirect {
		in.TrackerNote = l.youtrackNote(s)
	} else {
		in.TrackerNote = feedNote(s, k, in.Engine)
	}
	in.TrackerRead = s.At != nil
	var t tracked
	if len(s.Data) == 0 || json.Unmarshal(s.Data, &t) != nil || t.System != kind.id {
		return
	}
	rules := stageRulesOf(f.Settings, kind)
	own := map[string]bool{}
	for _, mt := range f.Tasks {
		own[mt.Key] = true
	}
	projects := map[string]bool{}
	for _, p := range f.Projects {
		projects[p.ID] = true
	}
	added := map[string]string{}
	names := map[string]string{} // the tracker's projects by id, with their real names
	for _, p := range l.listed(kind.id) {
		names[p.ID] = p.Name
	}
	// a unit only in the backlog is not shown: only one with a task of the
	// owner's that is planned or under way
	planned := map[string]bool{}
	for _, i := range t.Issues {
		if p, _ := issueProject(t, i, kind.name, names); !i.Backlog && i.Category != "done" {
			planned[p] = true
		}
	}
	read := map[string]bool{} // the picked projects something was read from
	for _, i := range t.Issues {
		if own[i.Key] {
			continue // a task written in the app has this key already
		}
		// from a project the owner does not work on; one whose project is not
		// said was read from the picked ones only, and stays
		p := issuePick(kind.id, i)
		if p != "" && !picked[p] {
			continue
		}
		read[p] = true
		project, label := issueProject(t, i, kind.name, names)
		if i.Head { // a parent issue is the project of its subtasks, not one of them
			if !projects[project] {
				projects[project] = true
				added[project] = label
			}
			continue
		}
		if i.Backlog && i.Category == "todo" && !planned[project] {
			continue
		}
		if !projects[project] {
			projects[project] = true
			added[project] = label
		}
		stage := trackerStage(rules, i.State, i.Category)
		mt := model.Task{Key: i.Key, Project: project, Parent: i.Parent, ParentTitle: i.ParentTitle, Title: i.Title, Summary: i.Title,
			TrackerState: i.State, Assignee: i.Assignee, TrackerPulls: i.Pulls, Started: trackerBegun(i.Category, stage), Stage: stage, Closed: i.Category == "done", Steps: []model.Step{},
			Checks: model.Checks{Notes: []string{}}, Updated: *s.At, Link: issueLink(t, i.Key)}
		if i.Resolved != nil {
			mt.StageDates[5] = i.Resolved
		}
		f.Tasks = append(f.Tasks, mt)
	}
	// a project the owner picked is one the owner works in: one with
	// nothing of the owner's is shown, and empty; one whose issues all went
	// to their own projects (a parent, an epic) is not shown as well
	for id := range picked {
		if pid := pickedProject(kind.id, id); !projects[pid] && !read[id] {
			projects[pid] = true
			added[pid] = nameOr(names[id], id)
		}
	}
	ids := make([]string, 0, len(added))
	for id := range added {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, p := range ids {
		f.Projects = append(f.Projects, model.Project{ID: p, Name: added[p], From: []string{model.FromTracker}, DecisionsThisWeek: []model.Decision{}, Notes: []model.KnowledgeNote{}})
	}
}

// tracks says whether the last read of the tracker holds a task.
func (l *Live) tracks(key string) bool {
	k, ok := trackerFeed(l.settings())
	if !ok {
		return false
	}
	var t tracked
	if json.Unmarshal(l.fed(k.id).Data, &t) != nil {
		return false
	}
	for _, i := range t.Issues {
		if i.Key == key {
			return true
		}
	}
	return false
}

// readTracker reads the tracker in the background.
func (l *Live) readTracker(fresh bool) {
	set := l.settings()
	k, ok := trackerFeed(set)
	if !ok {
		return
	}
	// only the projects the owner works on are read; none picked, none read
	kind, _ := trackerKindOf(set.Tracker)
	only := l.workingProjects(kind.id)
	if len(only) == 0 {
		return
	}
	// what the owner just picked is read once the read under way ends
	if fresh && l.readAgain(k.id, func() { l.readTracker(true) }) {
		return
	}
	if direct(kind.id) { // by their short names, not as the agent is told them
		l.readYouTrack(workingIDs(l.picks().Projects[kind.id]))
		return
	}
	l.readFeed(k, feedRead{prompt: trackerPrompt(set, only...), keep: keepTracked(set.Tracker, l.o.Now().UTC())}, fresh)
}

// placeOwnTasks puts each task begun in the app into the tracker's
// project its repository's work is in, for a project is the tracker's and
// never the code host's: the one named as the repository is, else the one
// whose tasks link most pull requests there or whose keys the owner's pull
// requests there name most. A repository no project of the tracker's takes
// stands for its tasks' project, and only while one of them is in it.
func (l *Live) placeOwnTasks(f *model.Facts, own map[string]string) {
	if len(own) == 0 {
		return
	}
	hidden := l.picks().Shown
	named := map[string]string{} // the tracker's projects by id and by name, as compared
	for _, p := range f.Projects {
		if hidden[p.ID] != model.PickHidden {
			named[strings.ToLower(p.ID)] = p.ID
			named[strings.ToLower(strings.TrimSpace(p.Name))] = p.ID
		}
	}
	tally := map[string]map[string]int{} // repository → project → how much of its work is there
	count := func(repo, project string, n int) {
		if tally[repo] == nil {
			tally[repo] = map[string]int{}
		}
		tally[repo][project] += n
	}
	for _, t := range f.Tasks {
		if _, mine := own[t.Key]; mine || named[strings.ToLower(t.Project)] == "" {
			continue
		}
		for _, u := range t.TrackerPulls {
			if r := pullRepo(u); r != "" {
				count(r, named[strings.ToLower(t.Project)], 1)
			}
		}
	}
	if kind, ok := trackerKindOf(l.settings().Tracker); ok {
		l.mu.Lock()
		acts := l.rlook.acts
		l.mu.Unlock()
		for _, a := range acts {
			_, short, _ := strings.Cut(strings.ToLower(a.Name), "/")
			for id, n := range keyProjects(kind.id, a.Keys) {
				if p := named[strings.ToLower(id)]; p != "" {
					count(short, p, n)
				}
			}
		}
	}
	added := map[string]bool{}
	defer l.keepPlaced(f, own)
	for i := range f.Tasks {
		t := &f.Tasks[i]
		repo, mine := own[t.Key]
		if !mine {
			continue
		}
		r := strings.ToLower(repo)
		if p := cmp.Or(named[r], named[projectID(repo)]); p != "" {
			t.Project = p
			continue
		}
		best, most := "", 0
		for p, n := range tally[r] {
			if n > most || n == most && p < best {
				best, most = p, n
			}
		}
		if best != "" {
			t.Project = best
			continue
		}
		t.Project = repo
		if !added[repo] && !slices.ContainsFunc(f.Projects, func(p model.Project) bool { return p.ID == repo }) {
			added[repo] = true
			f.Projects = append(f.Projects, model.Project{ID: repo, Name: repo, DecisionsThisWeek: []model.Decision{}, Notes: []model.KnowledgeNote{}})
		}
	}
}

// keepPlaced remembers the project each task begun in the app was put in,
// by its id and its name, so the owner's notes about it can go along.
func (l *Live) keepPlaced(f *model.Facts, own map[string]string) {
	names := map[string]string{}
	for _, p := range f.Projects {
		names[p.ID] = p.Name
	}
	placed := map[string][]string{}
	for _, t := range f.Tasks {
		if _, mine := own[t.Key]; mine && t.Project != "" {
			placed[t.Key] = []string{t.Project, names[t.Project]}
		}
	}
	l.mu.Lock()
	l.placed = placed
	l.mu.Unlock()
}

// placedIn is the project a task begun in the app was put in, by its id and
// name, with its repository's name.
func (l *Live) placedIn(t store.Task) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{t.Repo}, l.placed[t.Key]...)
}

// pullRepo is the repository's short name in a pull request's address, in
// lower case; empty when the address does not say it.
func pullRepo(link string) string {
	for _, sep := range []string{"/-/merge_requests/", "/pull/", "/pull-requests/"} {
		if path, _, ok := strings.Cut(link, sep); ok {
			return strings.ToLower(path[strings.LastIndex(path, "/")+1:])
		}
	}
	return ""
}

// pullLinks keeps the addresses of pull requests a tracker links to a task:
// secure ones only, each once, at most a few.
func pullLinks(said []string) []string {
	var out []string
	for _, l := range said {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "https://") && len(l) <= 300 && !slices.Contains(out, l) && len(out) < 10 {
			out = append(out, l)
		}
	}
	return out
}
