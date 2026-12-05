// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// This file reads the owner's tasks from the tracker connected inside the
// chosen agent (Jira, Linear, or GitHub issues) and shows them in the same
// list as the tasks written in the app. A tracker's task is only read: it
// is changed in the tracker itself.

const (
	// TrackerEvery is how old a read of the tracker may be before it is
	// read again, while the app is looked at.
	TrackerEvery = 2 * time.Minute
	// MaxTrackerTasks is how many of the tracker's tasks are kept.
	MaxTrackerTasks = 500
	// ResolvedFor is how long a resolved task is still shown.
	ResolvedFor = 14 * 24 * time.Hour

	trackerTimeout = 300 * time.Second
)

// trackerFeed is the read of the tracker for a setting, or false when the
// owner chose none.
func trackerFeed(setting string) (feed, bool) {
	switch setting {
	case "agent":
		return feed{id: feedTracker, what: "tracker", timeout: trackerTimeout,
			words: []string{"jira", "atlassian", "linear", "youtrack", "tracker"}}, true
	case "github":
		return feed{id: feedTracker, what: "GitHub issues connector", timeout: trackerTimeout, words: []string{"github"}}, true
	}
	return feed{}, false
}

// tracked is what is kept of one read of the tracker.
type tracked struct {
	System string         `json:"system"` // jira, linear, github
	Site   string         `json:"site"`   // the Jira address or the Linear workspace
	Issues []trackedIssue `json:"issues"`
}

type trackedIssue struct {
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	State       string     `json:"state"`
	Category    string     `json:"category"` // todo, started, review, testing, done
	Resolved    *time.Time `json:"resolved,omitempty"`
	Parent      string     `json:"parent,omitempty"`
	ParentTitle string     `json:"parentTitle,omitempty"`
}

var (
	jiraKey   = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,19}-[0-9]{1,9}$`)
	githubKey = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}#[0-9]{1,9}$`)
	jiraSite  = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)+$`)
	slug      = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,62})$`)
)

func trackerPrompt(setting string) func([]string) string {
	return func(use []string) string {
		where := "the tracker"
		if setting == "github" {
			where = "GitHub issues"
		}
		return fmt.Sprintf(`Read the owner's tasks from %s through the connector %s.

Take the issues assigned to the owner that are open, and those resolved in the last 14 days; at most %d, the most recently changed first.

Answer with one JSON object of this shape:
{"connected": true,
 "system": "jira" or "linear" or "github",
 "site": for Jira the address of the site without https (such as "example.atlassian.net"), for Linear the workspace's short name as in its links, for GitHub "",
 "issues": [{"key": "the issue's key exactly as the tracker shows it (PAY-12, or owner/repo#12 on GitHub)",
   "title": "its title, shortened to 12 words at most",
   "state": "the name of its state in the tracker",
   "category": "todo" or "started" or "review" or "testing" or "done",
   "resolved": "when it was resolved, as 2026-03-01T12:00:00Z, or empty",
   "parent": "the key of its epic or parent issue, or empty",
   "parentTitle": "the title of that parent, shortened, or empty"}]}`, where, strings.Join(use, ", "), MaxTrackerTasks)
	}
}

// keepTracked checks the tracker's answer and keeps what may be kept.
func keepTracked(now time.Time) func([]byte, json.RawMessage) (json.RawMessage, error) {
	return func(answer []byte, _ json.RawMessage) (json.RawMessage, error) {
		var got struct {
			System string `json:"system"`
			Site   string `json:"site"`
			Issues []struct {
				Key, Title, State, Category, Resolved, Parent, ParentTitle string
			} `json:"issues"`
		}
		if err := json.Unmarshal(answer, &got); err != nil {
			return nil, errors.New("the answer is not in the agreed shape")
		}
		t := tracked{System: strings.ToLower(strings.TrimSpace(got.System)), Site: strings.ToLower(strings.TrimSpace(got.Site)), Issues: []trackedIssue{}}
		key := jiraKey
		switch t.System {
		case "jira":
			if !jiraSite.MatchString(t.Site) || len(t.Site) > 120 {
				t.Site = "" // no link then, but the tasks are still shown
			}
		case "linear":
			if !slug.MatchString(t.Site) {
				t.Site = ""
			}
		case "github":
			key, t.Site = githubKey, ""
		default:
			return nil, errors.New("the agent did not say which tracker it read")
		}
		seen := map[string]bool{}
		for _, i := range got.Issues {
			k := strings.TrimSpace(i.Key)
			if !key.MatchString(k) || seen[k] {
				continue
			}
			it := trackedIssue{Key: k, Title: oneLine(i.Title, 160), State: oneLine(i.State, 40), Category: strings.ToLower(strings.TrimSpace(i.Category))}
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

// issueLink builds the address of an issue from its key; empty when the
// tracker's address is not known.
func issueLink(t tracked, key string) string {
	switch t.System {
	case "jira":
		if t.Site != "" {
			return "https://" + t.Site + "/browse/" + key
		}
	case "linear":
		if t.Site != "" {
			return "https://linear.app/" + t.Site + "/issue/" + key
		}
	case "github":
		repo, n, ok := strings.Cut(key, "#")
		if ok {
			return "https://github.com/" + repo + "/issues/" + n
		}
	}
	return ""
}

// stageOf turns the tracker's state into the stages of a task (SPEC 5.2):
// in progress 1, in review 3, testing and done 5.
func trackerStage(category string) int {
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

// trackerFacts adds the tracker's tasks to what the pages are shown, and
// starts a new read when the last one is old.
func (l *Live) trackerFacts(f *model.Facts, in *Inputs, engineReady bool) {
	k, ok := trackerFeed(f.Settings.Tracker)
	if !ok {
		return
	}
	now := l.o.Now().UTC()
	s := l.fed(k.id)
	if engineReady && !l.feeding(k.id) && olderThan(s.Tried, now, TrackerEvery) {
		l.readTracker(false)
	}
	in.TrackerNote = feedNote(s, k, in.Engine)
	in.TrackerRead = s.At != nil
	var t tracked
	if len(s.Data) == 0 || json.Unmarshal(s.Data, &t) != nil {
		return
	}
	own := map[string]bool{}
	for _, mt := range f.Tasks {
		own[mt.Key] = true
	}
	projects := map[string]bool{}
	for _, p := range f.Projects {
		projects[p.ID] = true
	}
	var added []string
	for _, i := range t.Issues {
		if own[i.Key] {
			continue // a task written in the app has this key already
		}
		project := i.Key
		if t.System == "github" {
			repo, _, _ := strings.Cut(i.Key, "#")
			_, project, _ = strings.Cut(repo, "/")
		} else {
			project, _, _ = strings.Cut(i.Key, "-")
		}
		if !projects[project] {
			projects[project] = true
			added = append(added, project)
		}
		mt := model.Task{Key: i.Key, Project: project, Parent: i.Parent, ParentTitle: i.ParentTitle, Title: i.Title, Summary: i.Title,
			TrackerState: i.State, Stage: trackerStage(i.Category), Closed: i.Category == "done", Steps: []model.Step{},
			Checks: model.Checks{Notes: []string{}}, Updated: *s.At, Link: issueLink(t, i.Key)}
		if i.Resolved != nil {
			mt.StageDates[5] = i.Resolved
		}
		f.Tasks = append(f.Tasks, mt)
	}
	sort.Strings(added)
	for _, p := range added {
		f.Projects = append(f.Projects, model.Project{ID: p, Name: p, DecisionsThisWeek: []model.Decision{}, Notes: []model.KnowledgeNote{}})
	}
}

// readTracker reads the tracker in the background.
func (l *Live) readTracker(fresh bool) {
	set := l.settings()
	k, ok := trackerFeed(set.Tracker)
	if !ok {
		return
	}
	l.readFeed(k, feedRead{prompt: trackerPrompt(set.Tracker), keep: keepTracked(l.o.Now().UTC())}, fresh)
}
