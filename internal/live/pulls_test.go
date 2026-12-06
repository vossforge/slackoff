// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

func TestPullRequestsAreKeptOnlyInTheShapeOfOne(t *testing.T) {
	got := pullsOf([]string{
		"<https://github.com/acme/shop/pull/12/files?w=1>", "https://github.com/acme/shop/pull/12",
		"https://gitlab.example.test/group/sub/app/-/merge_requests/7", "acme/shop#40", "PR #9", "#9",
		"https://github.com/acme/shop/issues/3", "javascript:alert(1)//pull/1", "https://github.com/acme/shop/pull/0",
	})
	want := []string{"https://github.com/acme/shop/pull/12", "https://gitlab.example.test/group/sub/app/-/merge_requests/7", "acme/shop#40"}
	if !slices.Equal(got, want) {
		t.Errorf("pulls = %v, want %v", got, want)
	}
	if got := pullsOf([]string{"#9"}); !slices.Equal(got, []string{"#9"}) {
		t.Errorf("a bare number = %v", got)
	}
}

func TestTicketsComeFromTheTitleAndFromKnownProjectsOnly(t *testing.T) {
	projects := map[string]bool{"PAY": true}
	got := ticketsOf("Skeleton loaders", "pay-40-skeletons", "Uses UTF-8 and SHA-256. Part of PAY-41.", "acme/web", "jira", projects)
	if !slices.Equal(got, []string{"PAY-40", "PAY-41"}) {
		t.Errorf("tickets = %v", got)
	}
	if got := ticketsOf("OPS-3: one more", "", "Fixes #12", "acme/web", "jira", projects); !slices.Equal(got, []string{"OPS-3"}) {
		t.Errorf("tickets with jira = %v", got)
	}
	if got := ticketsOf("Loaders", "", "Fixes #12, closes acme/api#3", "acme/web", "github", projects); !slices.Equal(got, []string{"acme/web#12", "acme/api#3"}) {
		t.Errorf("tickets with github = %v", got)
	}
}

// A colleague asks the owner to look at their pull request. The message
// gets the pull request's link and the ticket it is for, whether or not
// the ticket is the owner's; one that is not theirs is still on Home.
func TestAChatAskToLookAtAPullRequestShowsItAndItsTicket(t *testing.T) {
	data, err := keepHeard(chatNow)([]byte(`{"team_domain": "acme", "items": [
	  {"kind": "wants_work", "who": "Mia Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(4*time.Hour)+`", "summary": "Asks you to review her loaders", "keys": ["PAY-12"], "pulls": ["https://github.com/acme/web/pull/392?x=1"]},
	  {"kind": "wants_reply", "who": "Sam Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(3*time.Hour)+`", "summary": "Asks whether PR 77 can go in", "pulls": ["#77"]},
	  {"kind": "wants_reply", "who": "Ola Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(2*time.Hour)+`", "summary": "Asks for a look", "pulls": ["https://github.com/other/thing/pull/5"]},
	  {"kind": "wants_reply", "who": "Kim Example", "channel_id": "C0123ABCD", "ts": "`+chatTS(time.Hour)+`", "summary": "Asks for a look", "pulls": ["https://evil.example.test/a/b/pull/5"]}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	var h heard
	_ = json.Unmarshal(data, &h)
	f := &model.Facts{
		Tasks: []model.Task{{Key: "PAY-12", Title: "Round the tax", Link: "https://acme.atlassian.net/browse/PAY-12"}},
		PullRequests: []model.PullRequest{
			{ID: "pr-77", Repo: "acme/api", Number: 77, Title: "Round the tax", Head: "pay-12-rounding", Link: "https://github.com/acme/api/pull/77"},
		},
		ReviewRequests: []model.ReviewRequest{
			{ID: "rr-392", Repo: "acme/web", Number: 392, Title: "PAY-40: skeleton loaders", Head: "pay-40", Link: "https://github.com/acme/web/pull/392"},
		},
		Chat: model.Chat{Items: h.Items},
	}
	linkByKey(f, h.Keys)
	site := tracked{System: "jira", Site: "acme.atlassian.net"}
	linkPulls(f, h.Pulls, h.Keys, "jira", func(key string) (string, bool) {
		for _, t := range f.Tasks {
			if t.Key == key {
				return t.Link, true
			}
		}
		return issueLink(site, key), false
	})
	by := map[string]model.ChatItem{}
	for _, c := range f.Chat.Items {
		by[c.Who] = c
	}
	// someone else's pull request, for a ticket that is not the owner's
	if c := by["Mia Example"]; c.PRLink != "https://github.com/acme/web/pull/392" || c.PR != "" || c.Ticket != "PAY-40" || c.TicketMine ||
		c.TicketLink != "https://acme.atlassian.net/browse/PAY-40" {
		t.Errorf("the ask to review = %+v", c)
	}
	// the owner's own, named by its number alone: its ticket is theirs
	if c := by["Sam Example"]; c.PRLink != "https://github.com/acme/api/pull/77" || c.PR != "pr-77" || c.Ticket != "PAY-12" || !c.TicketMine {
		t.Errorf("the own pull request = %+v", c)
	}
	// not read from the code host: the link on a known host, and no ticket
	if c := by["Ola Example"]; c.PRLink != "https://github.com/other/thing/pull/5" || c.Ticket != "" {
		t.Errorf("an unknown pull request = %+v", c)
	}
	if c := by["Kim Example"]; c.PRLink != "" {
		t.Errorf("a link on a host no pull request comes from is shown: %+v", c)
	}

	// the ask names the owner's task, but the pull request is someone
	// else's: it still waits on Home
	home := rules.Derive(f, chatNow).Home
	if !slices.Contains(home.Work, by["Mia Example"].ID) {
		t.Errorf("work = %v: the ask to review left Home", home.Work)
	}
}

// A pull request for a ticket that is no task of the owner's opens that
// ticket in the tracker; a task's ticket keeps the task's own link.
func TestTicketsThatAreNoTaskAreLinkedInTheTracker(t *testing.T) {
	f := &model.Facts{
		Tasks: []model.Task{{Key: "PAY-12", Title: "Round the tax", Link: "https://acme.atlassian.net/browse/PAY-12"}},
		PullRequests: []model.PullRequest{
			{ID: "pr-77", Repo: "acme/api", Number: 77, Title: "PAY-12, PAY-40: round the tax", Link: "https://github.com/acme/api/pull/77"},
			{ID: "pr-78", Repo: "acme/api", Number: 78, Title: "Tidy up", Link: "https://github.com/acme/api/pull/78"},
		},
	}
	site := tracked{System: "jira", Site: "acme.atlassian.net"}
	got := ticketLinks(f, func(key string) (string, bool) {
		if key == "PAY-12" {
			return f.Tasks[0].Link, true
		}
		return issueLink(site, key), false
	})
	if len(got) != 1 || got["PAY-40"] != "https://acme.atlassian.net/browse/PAY-40" {
		t.Errorf("links = %v", got)
	}
	if got := ticketLinks(f, func(key string) (string, bool) { return issueLink(tracked{System: "jira"}, key), false }); got != nil {
		t.Errorf("with no tracker address = %v", got)
	}
}
