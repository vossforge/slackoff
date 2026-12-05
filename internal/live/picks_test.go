// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

func (f *fakeGitHub) Repos(_ context.Context, key string) (github.RepoList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reposRead++
	if key != token {
		return github.RepoList{}, host.ErrRejected
	}
	return f.repos, f.reposErr
}

func (f *fakeGitHub) SearchRepos(_ context.Context, key, term string, owners []string) ([]github.Repo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if key != token {
		return nil, host.ErrRejected
	}
	f.searched = append(f.searched, term+" @ "+strings.Join(owners, ","))
	var out []github.Repo
	for _, r := range f.found {
		if strings.Contains(strings.ToLower(r.Name), term) {
			out = append(out, r)
		}
	}
	return out, nil
}

func pick(t *testing.T, f *fixture, scope, id, mode string) {
	t.Helper()
	if err := f.do(t, action.Action{Type: "pick.set", Scope: scope, ID: id, Mode: mode}); err != nil {
		t.Fatal(err)
	}
}

func TestEveryRepositoryStartsAmongTheOthers(t *testing.T) {
	var p pickStore
	if s := p.repoState("example-org/shop"); s != model.PickOther {
		t.Errorf("a repository never picked is %q", s)
	}
	if err := p.pick(pickRepo, "", "Example-Org/Shop", model.PickWorking); err != nil {
		t.Fatal(err)
	}
	if p.repoState("example-org/SHOP") != model.PickWorking {
		t.Errorf("the name of a repository is not told apart by case: %+v", p.Repos)
	}
	if err := p.pick(pickRepo, "", "example-org/shop", model.PickHidden); err != nil || p.repoState("example-org/shop") != model.PickHidden {
		t.Errorf("hidden: %v %+v", err, p.Repos)
	}
	if err := p.pick(pickRepo, "", "example-org/shop", model.PickOther); err != nil || len(p.Repos) != 0 {
		t.Errorf("among the others again, nothing is kept: %v %+v", err, p.Repos)
	}
	for _, bad := range []struct{ scope, kind, id, mode string }{
		{pickRepo, "", "example-org/shop", "starred"},
		{pickRepo, "", "../shop", model.PickWorking},
		{pickRepo, "", "example-org", model.PickWorking},
		{pickRepo, "", "https://github.com/example-org/shop", model.PickWorking},
		{pickProject, "linear", "two words", model.PickWorking},
		{pickProject, "gitlab", "example-org", model.PickWorking},
		{"file", "", "example-org/shop", model.PickWorking},
	} {
		if err := p.pick(bad.scope, bad.kind, bad.id, bad.mode); err == nil {
			t.Errorf("%+v was taken", bad)
		}
	}
	if err := p.pick(pickProject, "linear", "eng", model.PickWorking); err != nil || p.Projects["linear"]["ENG"] != model.PickWorking {
		t.Errorf("a Linear team is kept by its key: %v %+v", err, p.Projects)
	}
	if err := p.pick(pickProject, "trello", "Sprint board", model.PickWorking); err != nil || len(p.Projects["trello"]) != 1 {
		t.Errorf("a Trello board is kept by its name: %v %+v", err, p.Projects)
	}
}

func TestPicksAreSavedAndRefusedWhenWrong(t *testing.T) {
	f := newLive(t)
	pick(t, f, "repo", "example-org/shop", model.PickWorking)
	pick(t, f, "repo", "example-user/notes", model.PickHidden)
	if got := f.picks().Repos; len(got) != 2 || got["example-org/shop"] != model.PickWorking || got["example-user/notes"] != model.PickHidden {
		t.Errorf("saved: %+v", got)
	}
	pick(t, f, "repo", "example-user/notes", model.PickOther)
	if got := f.picks().Repos; len(got) != 1 {
		t.Errorf("un-hidden: %+v", got)
	}
	if err := f.do(t, action.Action{Type: "pick.set", Scope: "project", ID: "ENG", Mode: model.PickWorking}); err == nil {
		t.Error("a project was picked with no tracker chosen")
	}
	if err := f.do(t, action.Action{Type: "pick.set", Scope: "repo", ID: "not a repository", Mode: model.PickWorking}); err == nil {
		t.Error("a wrong name was taken")
	}
}

func TestTheTrackerIsReadOnlyFromThePickedProjects(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	text := "```json\n" + `{"connected": true, "issues": [
  {"key": "ENG-7", "title": "Round the tax per line", "state": "In Review", "category": "review"},
  {"key": "OPS-2", "title": "Someone else's work", "state": "In Progress", "category": "started"}]}` + "\n```"
	agent.answers = []answer{says(runner.Result{Answer: text, Tokens: 300}, nil)}
	if err := f.do(t, action.Action{Type: "settings.update", Settings: &action.SettingsPatch{Tracker: ptr("linear")}}); err != nil {
		t.Fatal(err)
	}

	facts := settledFeed(t, f, feedTracker)
	if n := len(readsOf(agent, "Linear")); n != 0 {
		t.Fatalf("the tracker was read %d times before any team was picked", n)
	}
	c := capability(facts, "tracker")
	if c.State != model.CapOptional || c.Link != "#/settings/scope?at=projects" || !strings.Contains(c.Text, "teams") {
		t.Errorf("before a pick, a quiet step: %+v", c)
	}

	pick(t, f, "project", "eng", model.PickWorking)
	facts = settledFeed(t, f, feedTracker)
	asked := readsOf(agent, "Linear")
	if len(asked) != 1 || !strings.Contains(asked[0].Prompt, "Read only from these teams") || !strings.Contains(asked[0].Prompt, "ENG") {
		t.Fatalf("the read names the picked team: %+v", asked)
	}
	if task(facts, "ENG-7") == nil {
		t.Error("a task of the picked team is not shown")
	}
	if task(facts, "OPS-2") != nil {
		t.Error("a task of a team never picked is shown")
	}
	if c := capability(facts, "tracker"); c.State != model.CapReady {
		t.Errorf("after a pick: %+v", c)
	}
}

func TestOnlyThePickedRepositoriesShowTheirPullRequests(t *testing.T) {
	f := newLive(t)
	web := giftCards()
	web.Repo, web.Link = "example-org/web", "https://github.com/example-org/web/pull/30"
	facts := reading(t, f, github.Pulls{Mine: []github.Pull{rounding()}, Asked: []github.Pull{web}})
	if hosted(facts, "example-org/shop#12") == nil || len(facts.ReviewRequests) != 1 {
		t.Fatalf("both picked: %+v %+v", facts.PullRequests, facts.ReviewRequests)
	}

	pick(t, f, "repo", "example-org/web", model.PickOther)
	pick(t, f, "repo", "example-org/shop", model.PickHidden)
	facts = again(t, f)
	if hosted(facts, "example-org/shop#12") != nil {
		t.Error("the owner's pull request in a hidden repository is shown")
	}
	if len(facts.ReviewRequests) != 1 {
		t.Errorf("a review asked of the owner is not shown in a repository among the others: %+v", facts.ReviewRequests)
	}
	pick(t, f, "repo", "example-org/web", model.PickHidden)
	if facts = again(t, f); len(facts.ReviewRequests) != 0 {
		t.Errorf("a review asked in a hidden repository is shown: %+v", facts.ReviewRequests)
	}
}

// Right after GitHub is connected nothing of the owner's own pull requests
// is shown, not their comments, and nothing of them can be opened or acted
// on, until a repository is picked; then only the picked ones are. A
// review asked of the owner is about the owner, and shows in any
// repository the owner did not hide.
func TestNothingFromGitHubIsShownBeforeARepositoryIsPicked(t *testing.T) {
	f := newLive(t)
	web := giftCards()
	web.Repo, web.Number, web.Link = "example-org/web", 30, "https://github.com/example-org/web/pull/30"
	public := giftCards()
	public.Repo, public.Number, public.Link = "example-public/lib", 7, "https://github.com/example-public/lib/pull/7"
	f.gh.set(github.Pulls{Mine: []github.Pull{rounding()}, Asked: []github.Pull{web, public}}, nil)
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	facts := again(t, f)
	if len(facts.PullRequests) != 0 || len(facts.ReviewRequests) != 2 || len(facts.ReviewerThreads) != 0 {
		t.Fatalf("shown before anything is picked: %+v %+v %+v", facts.PullRequests, facts.ReviewRequests, facts.ReviewerThreads)
	}
	pulls := capability(facts, "pulls")
	if pulls.State != model.CapOptional || pulls.Link != pickPage {
		t.Errorf("the pull requests should ask for a pick: %+v", pulls)
	}
	// what is not shown can't be reached by its id either
	if _, ok := f.pulled("example-org/web#30", true); !ok {
		t.Error("a review asked of the owner can't be opened")
	}
	if _, ok := f.pulled("example-org/shop#12", false); ok {
		t.Error("the owner's pull request in a repository not picked can be opened")
	}
	if _, _, ok := f.threadOf("T1"); ok {
		t.Error("a comment in a repository not picked can be answered")
	}

	// picked, not picked and hidden, side by side: the hidden one's review is not shown
	pick(t, f, "repo", "example-org/web", model.PickWorking)
	pick(t, f, "repo", "example-public/lib", model.PickHidden)
	facts = again(t, f)
	if len(facts.ReviewRequests) != 1 || facts.ReviewRequests[0].Repo != "example-org/web" {
		t.Errorf("only the review asked outside the hidden repository: %+v", facts.ReviewRequests)
	}
	if len(facts.PullRequests) != 0 || len(facts.ReviewerThreads) != 0 {
		t.Errorf("the owner's pull request in a repository not picked is shown: %+v %+v", facts.PullRequests, facts.ReviewerThreads)
	}
	if _, ok := f.pulled("example-public/lib#7", true); ok {
		t.Error("a review asked in a hidden repository can be opened")
	}
	pick(t, f, "repo", "example-org/shop", model.PickWorking)
	facts = again(t, f)
	if hosted(facts, "example-org/shop#12") == nil || len(facts.ReviewerThreads) != 1 {
		t.Errorf("picked, the owner's pull request and its comment are shown: %+v %+v", facts.PullRequests, facts.ReviewerThreads)
	}
	if _, _, ok := f.threadOf("T1"); !ok {
		t.Error("a comment in a picked repository can't be answered")
	}
}

// settledRepos reads the facts until the list of repositories is read.
func settledRepos(t *testing.T, f *fixture) model.Facts {
	t.Helper()
	f.Facts()
	until(t, "the repositories are listed", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return !f.rlook.loading && !f.rlook.tried.IsZero()
	})
	return f.Facts()
}

func TestTheRepositoriesOnGitHubAreListedToPick(t *testing.T) {
	f := newLive(t)
	f.gh.repos = github.RepoList{Repos: []github.Repo{
		{Name: "example-org/shop", Private: true},
		{Name: "example-user/notes"},
		{Name: "example-org/old", Archived: true},
	}, HiddenOrgs: 2, HiddenOrgNames: []string{"example-org", "example-two"}}
	if f.Facts().Setup.Picks != nil {
		t.Error("something to pick before GitHub is connected")
	}
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	pick(t, f, "repo", "example-org/shop", model.PickWorking)
	pick(t, f, "repo", "example-org/gone", model.PickHidden)

	facts := settledRepos(t, f)
	list := facts.Setup.Picks.Repos
	if list == nil || !list.Listed || list.Loading || list.Problem != "" || list.ReadAt == nil {
		t.Fatalf("the list: %+v", list)
	}
	states := map[string]model.PickItem{}
	for _, i := range list.Items {
		states[i.ID] = i
	}
	if len(states) != 4 || states["example-org/shop"].State != model.PickWorking || !states["example-org/shop"].Private ||
		states["example-user/notes"].State != model.PickOther || states["example-user/notes"].Owner != "example-user" ||
		!states["example-org/old"].Archived || !states["example-org/gone"].Gone || states["example-org/gone"].State != model.PickHidden {
		t.Errorf("the repositories: %+v", list.Items)
	}
	// one short line; the steps are behind "How", and nothing about an approval GitHub did not report
	if len(list.Access) != 1 || list.Access[0].Text != "2 organisations need access" || list.Access[0].Label != "How" ||
		list.Access[0].Detail != "" || len(list.Access[0].Steps) != 4 {
		t.Errorf("the organisations that need access: %+v", list.Access)
	} else if s := list.Access[0].Steps; s[0].Link != "https://github.com/settings/tokens" || s[0].Text+s[0].LinkText+s[0].After != "On GitHub open Settings → Developer settings → Personal access tokens." ||
		s[1].Text != "Next to this token, click Configure SSO." ||
		s[2].Text != "Click Authorize next to example-org and example-two." ||
		s[3].Text != `Come back and click "Read the list again".` {
		t.Errorf("the steps: %+v", s)
	}
	if capability(facts, "pulls").State != model.CapReady {
		t.Errorf("one repository picked: %+v", capability(facts, "pulls"))
	}

	// the list is reused for an hour
	f.Facts()
	f.gh.mu.Lock()
	n := f.gh.reposRead
	f.gh.mu.Unlock()
	if n != 1 {
		t.Errorf("listed %d times", n)
	}
	if err := f.do(t, action.Action{Type: "pick.list", Scope: "repo"}); err != nil {
		t.Fatal(err)
	}
	settledRepos(t, f)
	f.gh.mu.Lock()
	n = f.gh.reposRead
	f.gh.mu.Unlock()
	if n != 2 {
		t.Errorf("listed again when asked: %d", n)
	}
}

func TestAListThatFailsNeverShowsTheToken(t *testing.T) {
	f := newLive(t)
	f.gh.reposErr = errors.New("Get \"https://api.github.com/user/repos?access_token=" + token + "\": timeout")
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	facts := settledRepos(t, f)
	list := facts.Setup.Picks.Repos
	if list == nil || list.Problem == "" || list.Listed {
		t.Fatalf("the failed list: %+v", list)
	}
	data, _ := json.Marshal(facts)
	if strings.Contains(string(data), token) {
		t.Error("the token is in what the page is shown")
	}

	f.gh.reposErr = host.Refused{Reason: github.SSONote}
	if err := f.do(t, action.Action{Type: "pick.list", Scope: "repo"}); err != nil {
		t.Fatal(err)
	}
	if p := settledRepos(t, f).Setup.Picks.Repos; p.Problem != "GitHub: an organisation needs access" || p.Why != "" ||
		len(p.Fix) != 4 || p.Fix[2].Text != "Click Authorize next to the organisation." {
		t.Errorf("the help for an organisation's single sign-on: %q, %q, %+v", p.Problem, p.Why, p.Fix)
	}
	// when GitHub names the organisation, the step names it too
	f.gh.reposErr = github.SSORequired{Org: "example-org"}
	if err := f.do(t, action.Action{Type: "pick.list", Scope: "repo"}); err != nil {
		t.Fatal(err)
	}
	if p := settledRepos(t, f).Setup.Picks.Repos; len(p.Fix) != 4 || p.Fix[2].Text != "Click Authorize next to example-org." {
		t.Errorf("the organisation is not named: %+v", p.Fix)
	}
}

// A list that stopped at the cap does not hide the rest from a search: the
// search is asked of GitHub, once a term, and what it finds can be picked.
// Nothing about the cap is said, and a picked one past it is not "gone".
func TestASearchFindsRepositoriesPastTheCap(t *testing.T) {
	f := newLive(t)
	f.gh.repos = github.RepoList{Repos: []github.Repo{{Name: "example-org/web"}}, More: true, Owners: []string{"example-user", "example-org"}}
	f.gh.found = []github.Repo{{Name: "example-org/ios-app", Private: true}, {Name: "example-org/web"}}
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	pick(t, f, "repo", "example-org/ios-old", model.PickWorking)
	list := settledRepos(t, f).Setup.Picks.Repos
	if !list.More || len(list.Access) != 0 {
		t.Errorf("the cap is said or not known: more %v, %+v", list.More, list.Access)
	}
	for _, i := range list.Items {
		if i.Gone {
			t.Errorf("a picked one past the cap is called gone: %+v", i)
		}
	}

	for range 2 {
		if err := f.do(t, action.Action{Type: "pick.search", Scope: "repo", Text: "iOS"}); err != nil {
			t.Fatal(err)
		}
	}
	until(t, "the search found the repository", func() bool {
		for _, i := range f.Facts().Setup.Picks.Repos.Items {
			if i.ID == "example-org/ios-app" {
				return i.Private && i.State == model.PickOther && i.Owner == "example-org"
			}
		}
		return false
	})
	items := f.Facts().Setup.Picks.Repos.Items
	seen := map[string]int{}
	for _, i := range items {
		seen[i.ID]++
	}
	if seen["example-org/web"] != 1 || seen["example-org/ios-app"] != 1 {
		t.Errorf("found twice or lost: %v", seen)
	}
	f.gh.mu.Lock()
	searched := strings.Join(f.gh.searched, "; ")
	f.gh.mu.Unlock()
	if searched != "ios @ example-user,example-org" {
		t.Errorf("searches asked: %s", searched)
	}
	pick(t, f, "repo", "example-org/ios-app", model.PickWorking)

	// a list that is whole is never searched on GitHub
	g := newLive(t)
	g.gh.repos = github.RepoList{Repos: []github.Repo{{Name: "example-org/web"}}}
	if err := g.do(t, action.Action{Type: "integration.connect", ID: "github", Secret: token}); err != nil {
		t.Fatal(err)
	}
	settledRepos(t, g)
	if err := g.do(t, action.Action{Type: "pick.search", Scope: "repo", Text: "ios"}); err != nil {
		t.Fatal(err)
	}
	g.gh.mu.Lock()
	defer g.gh.mu.Unlock()
	if len(g.gh.searched) != 0 {
		t.Errorf("a whole list was searched on GitHub: %v", g.gh.searched)
	}
}

// The third step names the organisations GitHub named, and only when it
// named every one of them.
func TestTheSingleSignOnStepsNameWhatGitHubNamed(t *testing.T) {
	for _, c := range []struct {
		names []string
		n     int
		want  string
	}{
		{nil, 1, "the organisation"},
		{nil, 3, "each organisation"},
		{[]string{"example-org"}, 1, "example-org"},
		{[]string{"example-org"}, 2, "each organisation"},
		{[]string{"a-org", "b-org", "c-org"}, 3, "a-org, b-org and c-org"},
	} {
		if got := ssoSteps(c.names, c.n)[2].Text; got != "Click Authorize next to "+c.want+"." {
			t.Errorf("%v, %d: %q", c.names, c.n, got)
		}
	}
}

func TestAnApprovalIsMentionedOnlyWhenAFineGrainedTokenSeesNothing(t *testing.T) {
	for _, c := range []struct {
		list github.RepoList
		want int
	}{
		{github.RepoList{FineGrained: true, Repos: []github.Repo{{Name: "example-user/notes"}}}, 0},
		{github.RepoList{FineGrained: false}, 0},
		{github.RepoList{FineGrained: true}, 1},
	} {
		got := repoPicks(repoLook{list: c.list, at: time.Unix(1764892800, 0)}, nil)
		if len(got.Access) != c.want {
			t.Errorf("%+v: access %+v", c.list, got.Access)
		}
		for _, a := range got.Access {
			if len(a.Text) > 40 || a.Label != "Why" || a.Detail != github.PendingNote {
				t.Errorf("not one short line with its reason behind Why: %+v", a)
			}
		}
	}
	// more than the app reads is not said: a search finds the rest
	if got := repoPicks(repoLook{list: github.RepoList{More: true}, at: time.Unix(1764892800, 0)}, nil); len(got.Access) != 0 || !got.More {
		t.Errorf("more than the app reads: %+v", got)
	}
}

func TestTheListOfProjectsIsChecked(t *testing.T) {
	keep := keepProjects("linear")
	out, err := keep([]byte(`{"projects": [
  {"id": "pay", "name": "Payments"},
  {"id": "ENG", "name": "Engineering\nteam"},
  {"id": "ENG", "name": "Twice"},
  {"id": "https://evil.example", "name": "Not a key"},
  {"id": "", "name": "No key"}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got listedProjects
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.System != "linear" || len(got.Projects) != 2 || got.Projects[0] != (listedProject{ID: "ENG", Name: "Engineering team"}) || got.Projects[1].ID != "PAY" {
		t.Errorf("kept: %+v", got)
	}
	if _, err := keep([]byte(`{"issues": []}`), nil); err == nil {
		t.Error("an answer of another shape was kept")
	}
	byName, _ := keepProjects("trello")([]byte(`{"projects": [{"id": "5f1a", "name": "Sprint board"}]}`), nil)
	if !strings.Contains(string(byName), `"id":"sprint-board"`) {
		t.Errorf("a Trello board is kept by its name: %s", byName)
	}
}
