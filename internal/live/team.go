// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"strings"
	"time"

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
	repos, projects := l.teamPicks()
	key := strings.Join(repos, " ") + "\n" + strings.Join(projects, " ")

	l.teamMu.Lock()
	defer l.teamMu.Unlock()
	if l.team.key != key || l.team.at.IsZero() || now.Sub(l.team.at) > teamFresh {
		ctx, cancel := context.WithTimeout(context.Background(), teamTimeout)
		in := l.readTeam(ctx, repos, projects, now)
		cancel()
		l.team = teamRead{at: now, key: key, in: in}
	}
	out := team.Build(l.team.in, set, now)
	out.ReadAt = l.team.at
	return out, true
}

// teamPicks are the GitHub repositories and YouTrack projects worked on.
func (l *Live) teamPicks() (repos, projects []string) {
	p := l.picks()
	gitlabRepos := map[string]bool{}
	for _, name := range l.hostedRepos(site{id: gitlabID}) {
		gitlabRepos[name] = true
	}
	for _, name := range workingIDs(p.Repos) {
		if !gitlabRepos[name] {
			repos = append(repos, name)
		}
	}
	return repos, workingIDs(p.Projects[youtrackID])
}

// readTeam reads what the view is built from. What cannot be read is said
// in a sentence and the rest is still shown.
func (l *Live) readTeam(ctx context.Context, repos, projects []string, now time.Time) team.Input {
	in := team.Input{From: []string{}, Problems: []string{}}
	since := now.Add(-30 * 24 * time.Hour)

	switch reader, ok := l.o.GitHub.(teamReader); {
	case len(repos) == 0:
	case !ok:
		in.Problems = append(in.Problems, "GitHub cannot be read for the team view.")
	default:
		s, _ := siteOf(githubID)
		token, missing, err := l.token(githubID)
		if _, ok := connected(s, l.integration(githubID), now); !ok || missing || err != nil {
			in.Problems = append(in.Problems, "GitHub is not connected, so pull requests are not shown.")
			break
		}
		if len(repos) > 40 {
			repos = repos[:40]
			in.Problems = append(in.Problems, "Only the first 40 repositories worked on are read.")
		}
		pulls, cut, err := reader.TeamPulls(ctx, token, repos, since)
		if err != nil {
			in.Problems = append(in.Problems, "GitHub: "+teamProblem(err))
			break
		}
		in.From = append(in.From, "GitHub")
		in.Pulls = pulls
		if cut {
			in.Problems = append(in.Problems, "GitHub found more pull requests than are read; some are left out.")
		}
	}

	if len(projects) > 0 {
		if c, token, ok := l.youtrackClient(); !ok {
			in.Problems = append(in.Problems, "YouTrack is not connected, so tasks are not shown.")
		} else if issues, cut, err := c.TeamIssues(ctx, token, projects, since); err != nil {
			in.Problems = append(in.Problems, "YouTrack: "+teamProblem(err))
		} else {
			in.From = append(in.From, "YouTrack")
			site := youtrack.Host(c.Base)
			for _, i := range issues {
				in.Tasks = append(in.Tasks, teamTask(site, i))
			}
			if cut {
				in.Problems = append(in.Problems, "YouTrack found more issues than are read; some are left out.")
			}
		}
	}

	if l.integration(gitlabID) != nil {
		in.Problems = append(in.Problems, "GitLab is not read for the team view yet.")
	}
	p := l.picks()
	for _, k := range trackerKinds {
		if k.id != youtrackID && len(workingIDs(p.Projects[k.id])) > 0 {
			in.Problems = append(in.Problems, k.name+" tasks are not read for the team view yet.")
		}
	}
	return in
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
func teamTask(site string, i youtrack.TeamIssue) team.Task {
	t := team.Task{Ref: i.ID, Title: i.Summary, Assignee: i.Assignee, Since: i.Updated}
	if youtrackKey.MatchString(i.ID) && site != "" {
		t.Link = "https://" + site + "/issue/" + i.ID
	}
	s := strings.ToLower(i.State)
	switch {
	case !i.Resolved.IsZero():
		t.State, t.Closed = team.Done, i.Resolved
	case strings.Contains(s, "block"), strings.Contains(s, "hold"), strings.Contains(s, "wait"):
		t.State = team.Blocked
	case youtrackCategory(i.State) != "todo":
		t.State = team.Doing
	default:
		t.State = team.Todo
	}
	return t
}
