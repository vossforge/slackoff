// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/team"
)

// This file reads everyone's tasks for the team lead's view from a tracker
// connected inside the chosen agent (Jira, Linear and the others read the
// same way as the owner's own tasks, tracker.go). The connectors see the
// owner's tasks unless asked otherwise, so the agent is told to ask by
// project or team, and only for the few fields the view shows. A read runs
// in the background like every other read through a connector; the view
// shows the last one and says when one failed.

const (
	// teamTasksEvery is how old the last read may be before the view, when
	// it is opened, starts a new one.
	teamTasksEvery = TrackerDefault
	// MaxTeamTasks is how many tasks of one tracker are kept.
	MaxTeamTasks = 300
	// teamTasksFor is how long a finished task still counts.
	teamTasksFor = 30 * 24 * time.Hour
)

// teamFeedID is the name a tracker's team read is kept under.
func teamFeedID(kind string) string { return "team." + kind }

// teamTasksFeed is the read of one tracker for the view.
func teamTasksFeed(k trackerKind, connector string) feed {
	return feed{id: teamFeedID(k.id), what: k.name, timeout: trackerTimeout, words: k.words, plug: k.plug, connector: connector}
}

// teamTracked is what is kept of one read.
type teamTracked struct {
	System   string            `json:"system"`
	Site     string            `json:"site"`
	Projects []string          `json:"projects"` // the projects that were asked for
	Tasks    []teamTrackedTask `json:"tasks"`
}

type teamTrackedTask struct {
	Key      string     `json:"key"`
	Title    string     `json:"title"`
	Assignee string     `json:"assignee,omitempty"`
	State    string     `json:"state"`
	Category string     `json:"category"` // todo, started, review, testing, blocked, done
	Since    *time.Time `json:"since,omitempty"`
	Resolved *time.Time `json:"resolved,omitempty"`
	Project  string     `json:"project,omitempty"`
}

// teamTasksHow is how each tracker is asked for a team's tasks, in a way
// that keeps its answers small.
func teamTasksHow(kind string, projects []string) string {
	switch kind {
	case "jira":
		keys := make([]string, 0, len(projects))
		for _, p := range projects {
			if jiraKey.MatchString(p + "-1") {
				keys = append(keys, p)
			}
		}
		if len(keys) == 0 {
			break
		}
		return fmt.Sprintf(`Search with JQL, all of it in one query:
  project in (%s) AND (statusCategory != Done OR resolved >= -30d) ORDER BY updated DESC
Ask only for the fields summary, status, assignee, updated and resolutiondate, 100 issues a page, and read further pages only until you have %d issues. Do not read descriptions, comments or changelogs.`, strings.Join(keys, ", "), MaxTeamTasks)
	case "linear":
		return fmt.Sprintf(`List the issues of each team with the team as the filter, never the whole workspace and never only the owner's: first those not completed or canceled, then those completed in the last 30 days (updated within -P30D). Ask for 50 issues a call and follow the cursor, until you have %d issues in all. Do not list all teams or users when the team's key is known, and do not read descriptions or comments.`, MaxTeamTasks)
	}
	return fmt.Sprintf(`Ask by project, not by person, and only for each task's key, title, state, assignee and when it last changed or was finished. Do not read descriptions or comments. Stop at %d tasks.`, MaxTeamTasks)
}

func teamTasksPrompt(k trackerKind, only []string, keys []string) func([]string) string {
	says := trackerSays[k.id]
	where := k.name
	if k.id == "other" {
		where = "the tracker"
	}
	return func(use []string) string {
		return fmt.Sprintf(`Read the tasks of the whole team, not only the owner's, from %s through the connector %s. Read only from these %s, and from no other: %s.

Take every open task, whoever it is assigned to or none, and the tasks finished in the last 30 days; the most recently changed first.

%s

Answer with one JSON object of this shape:
{"connected": true,
 "site": %s,
 "tasks": [{"key": "%s",
   "title": "its title, shortened to 10 words at most",
   "assignee": "the user name of the person it is assigned to as the tracker shows it, or empty",
   "state": "the name of its state, status or column in the tracker",
   "category": "todo" or "started" or "review" or "testing" or "blocked" (only where the tracker itself marks it blocked or flagged) or "done",
   "since": "when it last changed, as 2026-03-01T12:00:00Z",
   "resolved": "when it was finished, as 2026-03-01T12:00:00Z, or empty"}]}`,
			where, strings.Join(use, ", "), projectsUnit(k.id), strings.Join(only, ", "), teamTasksHow(k.id, keys), says[1], says[0])
	}
}

// keepTeamTasks checks a tracker's answer for the view and keeps what may
// be kept: tasks with a key of the tracker's shape, from the projects asked.
func keepTeamTasks(k trackerKind, projects []string, now time.Time) func([]byte, json.RawMessage) (json.RawMessage, error) {
	return func(answer []byte, _ json.RawMessage) (json.RawMessage, error) {
		var got struct {
			Site  string `json:"site"`
			Tasks []struct {
				Key, Title, Assignee, State, Category, Since, Resolved, Project string
			} `json:"tasks"`
		}
		if err := json.Unmarshal(answer, &got); err != nil || got.Tasks == nil {
			return nil, errors.New("the answer is not in the agreed shape")
		}
		t := teamTracked{System: k.id, Projects: projects, Tasks: []teamTrackedTask{}}
		// the site is checked as for the owner's own tasks
		t.Site = (&tracked{System: k.id, Site: strings.ToLower(strings.TrimSpace(got.Site))}).checkedSite()
		picked := map[string]bool{}
		for _, p := range projects {
			picked[p] = true
		}
		key := trackerKeys[k.id]
		seen := map[string]bool{}
		for _, i := range got.Tasks {
			id := strings.TrimSpace(i.Key)
			if !key.MatchString(id) || seen[id] {
				continue
			}
			it := teamTrackedTask{Key: id, Title: oneLine(i.Title, 160), Assignee: oneLine(i.Assignee, 80), State: oneLine(i.State, 40),
				Category: strings.ToLower(strings.TrimSpace(i.Category)), Project: oneLine(i.Project, 40)}
			if it.Title == "" {
				continue
			}
			if p := issuePick(k.id, trackedIssue{Key: it.Key, Project: it.Project}); p != "" && !picked[p] {
				continue // from a project nobody asked for
			}
			if s, err := time.Parse(time.RFC3339, strings.TrimSpace(i.Since)); err == nil && !s.After(now) {
				s = s.UTC()
				it.Since = &s
			}
			switch it.Category {
			case "todo", "started", "review", "testing", "blocked":
			case "done":
				r, err := time.Parse(time.RFC3339, strings.TrimSpace(i.Resolved))
				if err != nil || now.Sub(r) > teamTasksFor || r.After(now) {
					continue
				}
				r = r.UTC()
				it.Resolved = &r
			default:
				it.Category = "todo"
			}
			seen[id] = true
			t.Tasks = append(t.Tasks, it)
			if len(t.Tasks) == MaxTeamTasks {
				break
			}
		}
		return json.Marshal(t)
	}
}

// checkedSite is the tracker's address when it looks like one, as the
// owner's own read keeps it.
func (t *tracked) checkedSite() string {
	switch t.System {
	case "jira", "youtrack", "gitlab":
		if jiraSite.MatchString(t.Site) && len(t.Site) <= 120 {
			return t.Site
		}
	case "linear":
		if slug.MatchString(t.Site) {
			return t.Site
		}
	}
	return ""
}

// teamTrackers adds the tasks last read from each tracker read through a
// connector, and starts a new read where the last one is old or asked for
// other projects. It never waits for a read.
func (l *Live) teamTrackers(in *team.Input, now time.Time) {
	set := l.settings()
	p := l.picks()
	for _, k := range trackerKinds {
		if direct(k.id) {
			continue
		}
		ids := workingIDs(p.Projects[k.id])
		if len(ids) == 0 {
			continue
		}
		connector := ""
		if set.Tracker == k.id || k.id == "other" && set.Tracker == "agent" {
			connector = strings.TrimSpace(set.TrackerConnector)
		}
		fd := teamTasksFeed(k, connector)
		s := l.fed(fd.id)
		var t teamTracked
		read := len(s.Data) > 0 && json.Unmarshal(s.Data, &t) == nil && t.System == k.id
		same := read && slices.Equal(t.Projects, ids)
		if last, ok := l.idle(fd.id); ok && (last.Tried == nil || !same || olderThan(last.Tried, now, teamTasksEvery)) {
			l.readFeed(fd, feedRead{prompt: teamTasksPrompt(k, l.workingProjects(k.id), ids), keep: keepTeamTasks(k, ids, now)}, false)
		}
		switch {
		case s.Failed && s.Problem != "":
			in.Problems = append(in.Problems, s.Problem)
		case s.Missing:
			in.Problems = append(in.Problems, k.name+" has no connector in the agent, so its tasks are not shown.")
		case s.Waits != "":
			in.Problems = append(in.Problems, s.Waits+" waits for a sign-in in the agent, so "+k.name+" tasks are not shown.")
		}
		if !same {
			continue // nothing yet, or read for other projects: the new read shows them
		}
		in.From = append(in.From, k.name)
		site, rules := tracked{System: k.id, Site: t.Site}, stageRulesOf(set, k)
		for _, i := range t.Tasks {
			in.Tasks = append(in.Tasks, teamTrackerTask(site, i, rules))
		}
	}
}

// teamTrackerTask turns a tracker's task into a task of the view: by the
// category the tracker gives its state, or by the owner's rules where one
// names the state. Blocked only where the tracker says so, never by words
// in the state's name.
func teamTrackerTask(site tracked, i teamTrackedTask, rules []model.StageRule) team.Task {
	out := team.Task{Ref: i.Key, Title: i.Title, Link: issueLink(site, i.Key), Assignee: i.Assignee}
	if i.Since != nil {
		out.Since = *i.Since
	}
	switch {
	case i.Category == "done" && i.Resolved != nil:
		out.State, out.Closed = team.Done, *i.Resolved
	case i.Category == "blocked":
		out.State = team.Blocked
	case trackerStage(rules, i.State, i.Category) > 0:
		out.State = team.Doing
	default:
		out.State = team.Todo
	}
	return out
}
