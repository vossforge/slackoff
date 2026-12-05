// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/gitlab"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/team"
	"github.com/vossforge/slackoff/internal/youtrack"
)

// The team lead's view reads everyone's pull requests and tasks in the
// repositories and projects worked on, only when it is on and only when it
// is opened. It never changes anything anywhere.

const (
	// teamFresh is how long what was read is shown before it is read again.
	teamFresh = 5 * time.Minute
	// teamTimeout bounds one read for the view.
	teamTimeout = time.Minute
)

// teamRead is what was last read for the view, and for which picks.
type teamRead struct {
	at  time.Time
	key string
	in  team.Input
}

// teamReader is a code host client that can read everyone's pull requests.
type teamReader interface {
	TeamPulls(ctx context.Context, token string, repos []string, mergedSince time.Time) ([]team.Pull, bool, error)
}

// Team reads the team lead's view; false while it is off.
func (l *Live) Team() (model.Team, bool) {
	set := l.settings().Team
	if !set.On {
		return model.Team{}, false
	}
	now := l.o.Now().UTC()
	picks := l.teamPicks()
	key := strings.Join(picks.repos, " ") + "\n" + strings.Join(picks.gitlab, " ") + "\n" + strings.Join(picks.projects, " ")

	l.teamMu.Lock()
	defer l.teamMu.Unlock()
	if l.team.key != key || l.team.at.IsZero() || now.Sub(l.team.at) > teamFresh {
		ctx, cancel := context.WithTimeout(context.Background(), teamTimeout)
		in := l.readTeam(ctx, picks, now)
		cancel()
		l.team = teamRead{at: now, key: key, in: in}
	}
	// the trackers read through the agent are read in the background, and
	// what they last gave is added each time
	in := l.team.in
	in.From = slices.Clone(in.From)
	in.Problems = slices.Clone(in.Problems)
	in.Tasks = slices.Clone(in.Tasks)
	l.teamTrackers(&in, now)
	out := team.Build(in, set, now)
	out.ReadAt = l.team.at
	return out, true
}

// teamSources are what the view reads with the app's own sign-ins.
type teamSources struct {
	repos    []string // GitHub repositories worked on
	gitlab   []string // GitLab projects worked on: those of the repositories cloned from the owner's GitLab
	projects []string // YouTrack projects worked on
}

// teamPicks are the repositories and projects worked on.
func (l *Live) teamPicks() teamSources {
	p := l.picks()
	var out teamSources
	active := l.repoActivity()
	gitlabRepos := map[string]bool{}
	if l.integration(gitlabID) != nil {
		for _, path := range l.hostedRepos(site{id: gitlabID}) {
			if gitlab.ValidProject(path) && !gitlabRepos[path] {
				gitlabRepos[path] = true
				out.gitlab = append(out.gitlab, path)
			}
		}
		byActivity(out.gitlab, active[gitlabID])
	}
	for _, name := range workingIDs(p.Repos) {
		if !gitlabRepos[name] {
			out.repos = append(out.repos, name)
		}
	}
	byActivity(out.repos, active[githubID])
	out.projects = workingIDs(p.Projects[youtrackID])
	return out
}

// repoActivity is when each repository was last active, by code host and
// lower-case name there: the last push GitHub's list of repositories says,
// and the newest commit of a folder cloned from it.
func (l *Live) repoActivity() map[string]map[string]time.Time {
	out := map[string]map[string]time.Time{githubID: {}, gitlabID: {}}
	later := func(host, name string, at time.Time) {
		name = strings.ToLower(name)
		if at.After(out[host][name]) {
			out[host][name] = at
		}
	}
	l.mu.Lock()
	for _, r := range append(slices.Clone(l.rlook.list.Repos), l.rlook.found...) {
		later(githubID, r.Name, r.Pushed)
	}
	l.mu.Unlock()
	there := gitlab.Host(l.gitlabAddress())
	for _, r := range l.repositories() {
		switch {
		case r.GitHub != "":
			later(githubID, r.GitHub, r.Active())
		case r.OriginHost == there && r.OriginPath != "":
			later(gitlabID, r.OriginPath, r.Active())
		}
	}
	return out
}

// byActivity sorts repositories by when they were last active, the most
// recent first; those it knows nothing of come last, by name.
func byActivity(names []string, at map[string]time.Time) {
	sort.SliceStable(names, func(i, j int) bool {
		a, b := at[strings.ToLower(names[i])], at[strings.ToLower(names[j])]
		if !a.Equal(b) {
			return a.After(b)
		}
		return names[i] < names[j]
	})
}

// readTeam reads what the view is built from with the app's own sign-ins.
// What cannot be read is said in a sentence and the rest is still shown.
func (l *Live) readTeam(ctx context.Context, picks teamSources, now time.Time) team.Input {
	in := team.Input{From: []string{}, Problems: []string{}}
	since := now.Add(-30 * 24 * time.Hour)

	l.teamPulls(ctx, &in, githubID, "GitHub", "pull requests", picks.repos, since, now)
	l.teamPulls(ctx, &in, gitlabID, "GitLab", "merge requests", picks.gitlab, since, now)

	if projects := picks.projects; len(projects) > 0 {
		if c, token, ok := l.youtrackClient(); !ok {
			in.Problems = append(in.Problems, "YouTrack is not connected, so tasks are not shown.")
		} else if issues, cut, err := c.TeamIssues(ctx, token, projects, since); err != nil {
			in.Problems = append(in.Problems, "YouTrack: "+teamProblem(err))
		} else {
			in.From = append(in.From, "YouTrack")
			site := youtrack.Host(c.Base)
			kind, _ := trackerKindOf(youtrackID)
			rules := stageRulesOf(l.settings(), kind)
			for _, i := range issues {
				in.Tasks = append(in.Tasks, teamTask(site, i, rules))
			}
			if cut {
				in.Problems = append(in.Problems, "YouTrack found more issues than are read; some are left out.")
			}
		}
	}
	return in
}

// teamPulls reads everyone's pull requests from one code host.
func (l *Live) teamPulls(ctx context.Context, in *team.Input, id, name, what string, repos []string, since, now time.Time) {
	if len(repos) == 0 {
		return
	}
	reader, ok := l.client(id).(teamReader)
	if !ok {
		in.Problems = append(in.Problems, name+" cannot be read for the team view.")
		return
	}
	s, _ := siteOf(id)
	token, missing, err := l.token(id)
	if _, ok := connected(s, l.integration(id), now); !ok || missing || err != nil {
		in.Problems = append(in.Problems, name+" is not connected, so "+what+" are not shown.")
		return
	}
	if len(repos) > maxTeamRepos { // the most recently active are read
		repos = repos[:maxTeamRepos]
		in.Problems = append(in.Problems, fmt.Sprintf("Only the %d most recently active %s worked on are read.", maxTeamRepos, unitOf(id)))
	}
	pulls, cut, err := reader.TeamPulls(ctx, token, repos, since)
	if err != nil {
		in.Problems = append(in.Problems, name+": "+teamProblem(err))
		return
	}
	in.From = append(in.From, name)
	in.Pulls = append(in.Pulls, pulls...)
	if cut {
		in.Problems = append(in.Problems, name+" found more "+what+" than are read; some are left out.")
	}
}

// maxTeamRepos is how many repositories or projects of one code host the
// view reads.
const maxTeamRepos = 40

func unitOf(id string) string {
	if id == gitlabID {
		return "projects"
	}
	return "repositories"
}

func teamProblem(err error) string {
	switch {
	case errors.Is(err, host.ErrRejected):
		return "the saved token is no longer accepted."
	case errors.Is(err, host.ErrRefused):
		return "the token may not read this."
	case errors.Is(err, context.DeadlineExceeded):
		return "it took too long to answer."
	}
	return "it could not be reached."
}

// teamTask turns a YouTrack issue into a task of the view. YouTrack does not
// say when an issue entered its state, so the last change stands for it.
// YouTrack has no category of its own for a state: the owner's rules for
// its states say whether a task is in progress, or, where none names the
// state, its usual words do. Nothing is shown as blocked by its name alone.
func teamTask(site string, i youtrack.TeamIssue, rules []model.StageRule) team.Task {
	t := team.Task{Ref: i.ID, Title: i.Summary, Assignee: i.Assignee, Since: i.Updated}
	if youtrackKey.MatchString(i.ID) && site != "" {
		t.Link = "https://" + site + "/issue/" + i.ID
	}
	switch {
	case !i.Resolved.IsZero():
		t.State, t.Closed = team.Done, i.Resolved
	case trackerStage(rules, i.State, youtrackCategory(i.State)) > 0:
		t.State = team.Doing
	default:
		t.State = team.Todo
	}
	return t
}
