// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
)

// ownTask is the task begun in the app, with a key the database gave.
func ownTask(t *testing.T, f model.Facts) model.Task {
	t.Helper()
	for _, mt := range f.Tasks {
		if strings.HasPrefix(mt.Key, "T-") {
			return mt
		}
	}
	t.Fatalf("no task begun in the app: %+v", f.Tasks)
	return model.Task{}
}

// withTwoRepos is the shop repository with a task begun in it, and a second
// repository nothing is done in.
func withTwoRepos(t *testing.T) (*fixture, *fakeAgent) {
	f, agent, shop := working(t)
	other := filepath.Join(filepath.Dir(shop), "ledger")
	os.Mkdir(other, 0o755)
	git(t, other, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(other, "a.txt"), []byte("a\n"), 0o644)
	git(t, other, "add", "a.txt")
	git(t, other, "commit", "-q", "-m", "start")
	f.reposAt = time.Time{} // the second one was added a moment ago
	return f, agent
}

func TestRepositoriesAreNotProjectsAndATasksProjectIsTheTrackers(t *testing.T) {
	f, agent := withTwoRepos(t)
	f.o.Connectors = (&plugs{names: []string{"Linear"}}).list
	agent.answers = []answer{said("```json\n" + `{"connected": true, "site": "acme", "issues": [
  {"key": "ENG-30", "title": "Split the invoice", "state": "In Progress", "category": "started", "pulls": ["https://code.example/acme/shop/pull/4"]},
  {"key": "ENG-31", "title": "Refunds", "state": "Todo", "category": "todo"}]}` + "\n```")}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear")})
	facts := settledFeed(t, f, feedTracker)

	if len(facts.Repositories) != 2 {
		t.Fatalf("repositories = %+v", facts.Repositories)
	}
	for _, r := range facts.Repositories {
		if project(facts, r.Name) != nil {
			t.Errorf("the repository %q is shown as a project: %+v", r.Name, facts.Projects)
		}
	}
	if p := project(facts, "ENG"); p == nil {
		t.Fatalf("the tracker's project is not shown: %+v", facts.Projects)
	}
	for _, key := range []string{"ENG-30", "ENG-31"} {
		if g := task(facts, key); g == nil || g.Project != "ENG" {
			t.Errorf("%s is not in the project of its key: %+v", key, g)
		}
	}
	// begun in the shop repository, whose pull requests the tracker's ENG tasks link
	if own := ownTask(t, facts); own.Project != "ENG" {
		t.Errorf("the task begun in the app is in %q, not in the tracker's project", own.Project)
	}
	if len(facts.Projects) != 1 {
		t.Errorf("projects = %+v", facts.Projects)
	}
}

func TestWithNoTrackerOnlyARepositoryWithATaskStandsForItsProject(t *testing.T) {
	f, _ := withTwoRepos(t)
	facts := f.Facts()
	if own := ownTask(t, facts); own.Project != "shop" || project(facts, "shop") == nil {
		t.Errorf("the task begun in the app has no project: %+v in %+v", own, facts.Projects)
	}
	if project(facts, "ledger") != nil {
		t.Errorf("a repository with no task is shown as a project: %+v", facts.Projects)
	}
}

func TestAPullRequestAddressNamesItsRepository(t *testing.T) {
	for link, want := range map[string]string{
		"https://code.example/acme/Shop/pull/4":                 "shop",
		"https://lab.example/group/sub/shop/-/merge_requests/9": "shop",
		"https://code.example/acme/shop/issues/4":               "",
	} {
		if got := pullRepo(link); got != want {
			t.Errorf("pullRepo(%q) = %q, want %q", link, got, want)
		}
	}
}
