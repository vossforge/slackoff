// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

func (f *fakeGitHub) Activity(_ context.Context, key, login string, _ time.Time) ([]github.RepoActivity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if key != token {
		return nil, host.ErrRejected
	}
	f.actsAsked = append(f.actsAsked, login)
	return f.acts, nil
}

// What the owner did proposes the repositories, busiest first, each with
// its reason in one line; a repository that only exists is not proposed,
// and nothing is picked until the owner presses a proposal.
func TestRepositoriesAreProposedFromTheOwnersActivityAndNoneIsPicked(t *testing.T) {
	f := newLive(t)
	now := f.o.Now().UTC()
	f.gh.repos = github.RepoList{Repos: []github.Repo{
		{Name: "example-org/big"}, {Name: "example-org/shop"}, {Name: "example-org/docs"}, {Name: "example-org/old"},
	}}
	f.gh.acts = []github.RepoActivity{
		{Name: "example-org/docs", Reviews: 2, Last: now.Add(-20 * 24 * time.Hour)},
		{Name: "example-org/shop", Pulls: 12, Reviews: 3, Commits: 40, Last: now.Add(-24 * time.Hour)},
		{Name: "example-org/old", Pulls: 1, Last: now.Add(-2 * 24 * time.Hour)},
		{Name: "example-user/notes", Commits: 1},
	}
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	pick(t, f, "repo", "example-org/old", model.PickHidden)
	facts := settledRepos(t, f)

	list := facts.Setup.Picks.Repos
	var ids, whys []string
	for _, p := range list.Proposals {
		ids, whys = append(ids, p.ID), append(whys, p.Why)
	}
	if strings.Join(ids, " ") != "example-org/shop example-org/docs example-user/notes" {
		t.Errorf("proposed %v", ids)
	}
	if len(whys) == 3 && (whys[0] != "12 of your PRs · 3 reviews in 30 days" || whys[1] != "2 reviews in 30 days" || whys[2] != "1 commit in 30 days") {
		t.Errorf("reasons %q", whys)
	}
	// nothing was turned on: every repository is still among the others
	if w := workingIDs(f.picks().Repos); len(w) != 0 {
		t.Errorf("picked without the owner: %v", w)
	}
	for _, i := range list.Items {
		if i.State == model.PickWorking {
			t.Errorf("%s is worked on", i.ID)
		}
	}
	if c := capability(facts, "pulls"); c.State == model.CapReady {
		t.Errorf("pull requests are read with nothing picked: %+v", c)
	}

	// one press picks it, and it is proposed no more
	pick(t, f, "repo", list.Proposals[0].ID, model.PickWorking)
	if p := f.Facts().Setup.Picks.Repos.Proposals; len(p) != 2 || p[0].ID != "example-org/docs" {
		t.Errorf("after the pick: %+v", p)
	}
}

// Busier and more recent ranks higher; the tracker keys of the owner's pull
// requests link a repository to the tracker's project, and propose it.
func TestProposalsRankByTheOwnersOwnActivityAndLinkTheTracker(t *testing.T) {
	now := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	acts := []github.RepoActivity{
		{Name: "example-org/quiet", Pulls: 1, Last: now.Add(-25 * day)},
		{Name: "example-org/web", Pulls: 3, Last: now.Add(-day), Keys: []string{"WEB-3"}},
		{Name: "example-org/shop", Pulls: 3, Last: now.Add(-10 * day), Keys: []string{"PAY-1", "PAY-2", "OTHER-9"}},
		{Name: "example-org/reviewed", Reviews: 1, Asked: 2, Last: now.Add(-2 * day)},
	}
	listed := map[string]bool{"PAY": true, "WEB": true}
	got := repoProposals(acts, nil, "jira", listed, now)
	var ids []string
	for _, p := range got {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, " ") != "example-org/web example-org/reviewed example-org/shop example-org/quiet" {
		t.Errorf("ranked %v", ids)
	}
	if got[2].Why != "3 of your PRs in 30 days · tasks in PAY" || got[1].Why != "1 review in 30 days · 2 reviews asked of you" {
		t.Errorf("reasons %+v", got)
	}

	// the tracker: the owner's tasks count most, then comments, then keys in the PRs
	projects := []listedProject{
		{ID: "ADS", Name: "Ads"}, // exists, nothing of the owner's: not proposed
		{ID: "PAY", Name: "Payments", Commented: 1},
		{ID: "WEB", Name: "Web", Mine: 4},
		{ID: "OPS", Name: "Ops", Mine: 9},
	}
	pr := projectProposals(projects, map[string]string{"OPS": model.PickHidden}, namedProjects("jira", acts))
	if len(pr) != 2 || pr[0].ID != "WEB" || pr[0].Why != "4 of your tasks · 1 task in your PRs" ||
		pr[1].ID != "PAY" || pr[1].Why != "commented on 1 lately · 2 tasks in your PRs" {
		t.Errorf("projects %+v", pr)
	}
}

// Home holds only what is about the owner, from the repositories worked
// on: the owner's own pull requests and the reviews asked of the owner
// or the owner's team, the one asked longest ago first. A pull request of
// the owner's own among the asked ones, or one in a hidden repository, is
// not there, and the picks proposed change nothing on Home.
func TestHomeHoldsOnlyTheOwnersItemsWhatWaitsLongestFirst(t *testing.T) {
	f := newLive(t)
	newer := giftCards()
	newer.Repo, newer.Number, newer.Link = "example-org/web", 31, "https://github.com/example-org/web/pull/31"
	newer.Asked = []github.Asked{{Login: owner, Since: at(1, 9)}}
	own := rounding()
	own.Number, own.Link = 13, "https://github.com/example-org/shop/pull/13" // the owner's own, asked of the owner too
	elsewhere := giftCards()
	elsewhere.Repo, elsewhere.Number, elsewhere.Link = "example-org/ads", 5, "https://github.com/example-org/ads/pull/5"
	// GitHub answers the most recently changed first
	f.gh.acts = []github.RepoActivity{{Name: "example-org/ads", Pulls: 9, Last: f.o.Now()}}
	facts := reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}, Asked: []github.Pull{newer, giftCards(), own}})
	pick(t, f, "repo", "example-org/ads", model.PickHidden)
	f.gh.set(github.Pulls{Mine: []github.Pull{rounding()}, Asked: []github.Pull{newer, giftCards(), own, elsewhere}}, nil)
	facts = again(t, f)

	home := rules.Derive(&facts, f.o.Now()).Home
	if strings.Join(home.Reviews, " ") != "example-org/shop#30 example-org/web#31" {
		t.Errorf("reviews on Home: %v", home.Reviews)
	}
	for _, id := range append(append([]string{}, home.Problems...), home.Pulls...) {
		if pr := hosted(facts, id); pr == nil || pr.Repo != "example-org/shop" || pr.Number != 12 {
			t.Errorf("on Home and not the owner's: %s", id)
		}
	}
	if home.Count == 0 {
		t.Error("nothing of the owner's is on Home")
	}
}
