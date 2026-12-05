// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
)

const (
	tools     = "example-group/tools/shop"
	toolsID   = tools + "!7"
	companyAt = "https://gitlab.example.com"
)

// sorting is a merge request of the owner as a GitLab would describe it.
func sorting() github.Pull {
	p := approved()
	p.Repo, p.Number, p.Title, p.Link = tools, 7, "Sort the shelves", companyAt+"/"+tools+"/-/merge_requests/7"
	return p
}

// company connects the GitLab of a company and reads it once.
func company(t *testing.T, f *fixture, p github.Pulls) model.Facts {
	t.Helper()
	f.gl.set(p, nil)
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "gitlab", Secret: token, Address: "gitlab.example.com"}); err != nil {
		t.Fatal(err)
	}
	return again(t, f)
}

func TestGitLabIsConnectedAtTheAddressTheOwnerNames(t *testing.T) {
	f := newLive(t)
	if a := access(f.Facts(), "gitlab"); a.Status != model.AccessMissing || a.Asks != "address" || a.Address != "" {
		t.Fatalf("before connecting: %+v", a)
	}
	refused(t, f.do(t, action.Action{Type: "integration.connect", ID: "gitlab", Secret: token, Address: "http://gitlab.example.com"}), "must begin with https://")
	refused(t, f.do(t, action.Action{Type: "integration.connect", ID: "gitlab", Secret: token, Address: "https://name@" + "gitlab.example.com"}), "plain address")
	if len(f.gl.asked) != 0 || len(f.gh.asked) != 0 {
		t.Fatalf("the token was sent to an address that was refused: %v %v", f.gl.asked, f.gh.asked)
	}
	if _, kept, _ := f.store.Secret("gitlab"); kept {
		t.Fatal("a token was saved for a refused address")
	}

	company(t, f, github.Pulls{})
	if len(f.gl.asked) == 0 || len(slices.Compact(slices.Clone(f.gl.asked))) != 1 || f.gl.asked[0] != token || len(f.gh.asked) != 0 {
		t.Errorf("who was asked about the token: GitLab %v, GitHub %v", f.gl.asked, f.gh.asked)
	}
	f.glMu.Lock()
	at := slices.Compact(slices.Clone(f.glAt))
	f.glMu.Unlock()
	if !slices.Equal(at, []string{companyAt}) {
		t.Errorf("GitLab was looked for at %v", at)
	}
	if a := access(f.Facts(), "gitlab"); a.Status != model.AccessOk || a.Account != "example-login" || a.Address != companyAt {
		t.Errorf("after connecting: %+v", a)
	}
	if text := strings.Join([]string{f.Facts().CodeHost.Names, capability(f.Facts(), "pulls").Detail}, "\n"); !strings.HasPrefix(text, "GitLab\n") || !strings.Contains(text, "read from GitLab:") {
		t.Errorf("what is read: %s", text)
	}

	// Without an address it is GitLab's own service.
	if err := f.do(t, action.Action{Type: "integration.connect", ID: "gitlab", Secret: token}); err != nil {
		t.Fatal(err)
	}
	if a := access(f.Facts(), "gitlab"); a.Address != "https://gitlab.com" {
		t.Errorf("with no address: %+v", a)
	}
}

func TestAMergeRequestIsReadAndMergedLikeAPullRequest(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Mine: []github.Pull{approved()}})
	facts := company(t, f, github.Pulls{Mine: []github.Pull{sorting()}, Asked: []github.Pull{giftCards()}})
	pr := hosted(facts, toolsID)
	if pr == nil || pr.Host != "GitLab" || pr.Number != 7 || pr.Repo != tools || hosted(facts, hubID("example-org/shop", 12)) == nil {
		t.Fatalf("both code hosts are read side by side: %+v", facts.PullRequests)
	}
	if facts.CodeHost.Names != "GitHub and GitLab" || len(facts.ReviewRequests) != 1 || facts.ReviewRequests[0].Host != "GitLab" {
		t.Errorf("what is read: %q, reviews asked: %+v", facts.CodeHost.Names, facts.ReviewRequests)
	}

	// A token that may only read says so in GitLab's words.
	f.gl.changeErr = host.ErrNotAllowed
	refused(t, f.do(t, action.Action{Type: "pr.merge", PR: toolsID}), "It needs the api scope")
	f.gl.changeErr = nil

	if err := f.do(t, action.Action{Type: "pr.merge", PR: toolsID}); err != nil {
		t.Fatal(err)
	}
	if len(f.gl.changes) != 1 || !strings.HasPrefix(f.gl.changes[0], "merge "+tools) || len(f.gh.changes) != 0 {
		t.Errorf("the merge went to GitLab %v and GitHub %v", f.gl.changes, f.gh.changes)
	}
}

func TestATaskFindsItsMergeRequestByWhereOriginPoints(t *testing.T) {
	f, agent, shop := working(t)
	readyTask(t, f, agent)
	git(t, shop, "remote", "add", "origin", "git@"+"gitlab.example.com:Example-Group/Tools/shop.git")
	p := sorting()
	p.Head = branch
	facts := company(t, f, github.Pulls{Mine: []github.Pull{p}})
	pr := hosted(facts, changes)
	if pr == nil || pr.Number != 7 || pr.Task != taskKey || pr.Host != "GitLab" || hosted(facts, toolsID) != nil {
		t.Fatalf("the merge request is not the task's own: %+v", facts.PullRequests)
	}

	// The same project path on another GitLab is somebody else's.
	git(t, shop, "remote", "set-url", "origin", "git@"+"gitlab.example.org:Example-Group/Tools/shop.git")
	if facts := again(t, f); hosted(facts, toolsID) == nil {
		t.Errorf("a repository of another GitLab took the merge request: %+v", facts.PullRequests)
	}
}
