// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/host"
	"github.com/vossforge/slackoff/internal/model"
)

// An approval or an ask for changes of an automation account is no person's
// review: the pull request is not approved by it, a bot's ask does not hold
// it up, and the bot's word stands apart as a quiet mark.
func TestABotsReviewIsNoPersonsVerdict(t *testing.T) {
	at := time.Date(2030, 5, 1, 12, 0, 0, 0, time.UTC)
	botYes := host.Review{Login: "review-bot[bot]", Bot: true, State: host.ReviewApproved, At: at}
	botNo := host.Review{Login: "lint-bot[bot]", Bot: true, State: host.ReviewChanges, At: at}
	personYes := host.Review{Login: "ben", State: host.ReviewApproved, At: at}
	personNo := host.Review{Login: "rosa", State: host.ReviewChanges, At: at}
	cases := []struct {
		name string
		p    host.Pull
		want string
	}{
		{"the rules count a bot's approval, and nobody else approved: not approved",
			host.Pull{Decision: host.ReviewApproved, Ruled: true, Reviews: []host.Review{botYes}}, model.PRPublished},
		{"a bot and a person approved: approved",
			host.Pull{Decision: host.ReviewApproved, Ruled: true, Reviews: []host.Review{botYes, personYes}}, model.PRApproved},
		{"no decision, only a bot approved: not approved",
			host.Pull{Reviews: []host.Review{botYes}}, model.PRPublished},
		{"only a bot asked for changes: not held up",
			host.Pull{Decision: host.ReviewChanges, Reviews: []host.Review{botNo}}, model.PRPublished},
		{"a bot asked for changes and a person approved: approved",
			host.Pull{Decision: host.ReviewChanges, Reviews: []host.Review{botNo, personYes}}, model.PRApproved},
		{"a person asked for changes and a bot approved: changes",
			host.Pull{Decision: host.ReviewChanges, Reviews: []host.Review{personNo, botYes}}, model.PRChanges},
	}
	for _, c := range cases {
		if got := prState(c.p, "example-login"); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}

	p := host.Pull{Reviews: []host.Review{botYes, botNo, personYes, {Login: "note-bot[bot]", Bot: true, State: host.ReviewCommented, At: at}}}
	if got := prReviewers(p, "example-login"); len(got) != 1 || got[0].Person != "ben" {
		t.Errorf("reviewers %+v, want only the person", got)
	}
	bots := prBots(p)
	if len(bots) != 2 || bots[0].Person != "review-bot[bot]" || bots[0].Verdict != "approved" || bots[1].Verdict != "changes" {
		t.Errorf("bots %+v, want the bot's approval and its ask for changes, not its comment", bots)
	}
	if got := prBots(host.Pull{Reviews: []host.Review{personYes}}); got == nil || len(got) != 0 {
		t.Errorf("bots %+v, want an empty list", got)
	}
}
