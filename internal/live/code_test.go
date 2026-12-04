// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/github"
	"github.com/vossforge/slackoff/internal/model"
)

func TestTheCodeOfATaskIsReadInItsFolder(t *testing.T) {
	f, agent, shop := working(t)
	readyTask(t, f, agent)

	all, err := f.Code(changes, model.CodeAsk{})
	if err != nil || !slices.Equal(all.Files, []string{"tax.txt"}) {
		t.Fatalf("the files: %+v, %v", all, err)
	}
	// The branch's own text, not what the owner has on main.
	file, err := f.Code(changes, model.CodeAsk{File: "tax.txt"})
	if err != nil || file.Text != "rate 20\nround half up\n" {
		t.Fatalf("the file: %q, %v", file.Text, err)
	}
	uses, err := f.Code(changes, model.CodeAsk{Word: "half"})
	if err != nil || len(uses.Found) != 1 || uses.Found[0] != (model.CodeLine{File: "tax.txt", Line: 2, Text: "round half up"}) {
		t.Fatalf("where the name stands: %+v, %v", uses, err)
	}
	if none, err := f.Code(changes, model.CodeAsk{Word: "nowhere"}); err != nil || len(none.Found) != 0 {
		t.Errorf("a name nobody uses: %+v, %v", none, err)
	}
	for ask, words := range map[model.CodeAsk]string{
		{File: "../outside.txt"}: "no such file",
		{File: "gone.txt"}:       "no such file",
		{Word: "two words"}:      "not a name",
	} {
		_, err := f.Code(changes, ask)
		refused(t, err, words)
	}

	// A colleague's pull request is read in the owner's copy of the repository, and only at the commit it stands on.
	git(t, shop, "remote", "add", "origin", "https://github.com/Example-Org/shop.git")
	p := giftCards()
	reading(t, f, github.Pulls{Asked: []github.Pull{p}})
	_, err = f.Code(gifts, model.CodeAsk{})
	refused(t, err, "does not have the latest commit")
	p.HeadCommit = git(t, shop, "rev-parse", "HEAD")
	reading(t, f, github.Pulls{Asked: []github.Pull{p}})
	if file, err := f.Code(gifts, model.CodeAsk{File: "tax.txt"}); err != nil || file.Text != "rate 20\n" {
		t.Errorf("the colleague's file: %q, %v", file.Text, err)
	}

	_, err = f.Code("example-org/shop#999", model.CodeAsk{})
	refused(t, err, "no longer exists")
}

func TestCodeThatIsNotOnThisMachineIsNotRead(t *testing.T) {
	f := newLive(t)
	reading(t, f, github.Pulls{Asked: []github.Pull{giftCards()}})
	_, err := f.Code(gifts, model.CodeAsk{})
	refused(t, err, "not on this machine")
	if err != nil && strings.Contains(err.Error(), "/") {
		t.Errorf("the refusal names a path: %v", err)
	}
}
