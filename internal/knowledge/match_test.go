// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package knowledge

import (
	"reflect"
	"strings"
	"testing"
)

// tickets is a made-up notes export with notes about tickets.
func tickets(t *testing.T, s *Shelf) {
	t.Helper()
	_, err := s.Add("vault.zip", archive(t,
		entry{name: "tasks/pay.md", data: "---\ntype: task\nproject: Shop\nticket: SHOP-12\n---\n# Pay with a card\n\nThe button moves to the right."},
		entry{name: "tasks/SHOP-7.md", data: "# Gift cards\n\nLater."},
		entry{name: "meetings/monday.md", data: "# Monday\n\nWe spoke about shop-12 and the colours."},
		entry{name: "meetings/tuesday.md", data: "# Tuesday\n\nThe lantern repository is slow."},
		entry{name: "branches.md", data: "Work goes on in feature/pay-card until Friday."},
		entry{name: "projects/shop.md", data: "---\ntype: project\nkey: SHOP\n---\n# The shop\n\nSells tea."},
		entry{name: "code-changes/SHOP-12.patch", data: "diff --git a/pay b/pay SHOP-12"},
	), day)
	if err != nil {
		t.Fatal(err)
	}
}

func paths(found []Found) []string {
	var out []string
	for _, f := range found {
		out = append(out, f.Path)
	}
	return out
}

func TestNotesAreMatchedByTheTicketsKey(t *testing.T) {
	s := shelf(t, DefaultLimits)
	tickets(t, s)
	found := s.Match(Query{Keys: []string{"shop-12"}}, 5)
	if want := []string{"vault/tasks/pay.md", "vault/meetings/monday.md"}; !reflect.DeepEqual(paths(found), want) {
		t.Fatalf("%v", paths(found))
	}
	if found[0].Why != "key SHOP-12 in its header" || found[1].Why != "mentions SHOP-12" {
		t.Errorf("why: %q, %q", found[0].Why, found[1].Why)
	}
	if strings.Contains(found[0].Text, "ticket:") || !strings.HasPrefix(found[0].Text, "# Pay with a card") {
		t.Errorf("the note's text: %q", found[0].Text)
	}

	// the key in the branch's name, a note named by the key, and at most max
	if got := paths(s.Match(Query{Branch: "claude/shop-7-gift"}, 5)); !reflect.DeepEqual(got, []string{"vault/tasks/SHOP-7.md"}) {
		t.Errorf("by the branch: %v", got)
	}
	if got := s.Match(Query{Keys: []string{"SHOP-12"}}, 1); len(got) != 1 {
		t.Errorf("max: %v", paths(got))
	}
}

func TestNotesAreMatchedByProjectAndBranchButNotByTheRepositoryAlone(t *testing.T) {
	s := shelf(t, DefaultLimits)
	tickets(t, s)
	got := paths(s.Match(Query{Projects: []string{"Shop"}}, 5))
	if want := []string{"vault/projects/shop.md", "vault/tasks/pay.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("by the project: %v", got)
	}
	if got := paths(s.Match(Query{Branch: "feature/pay-card"}, 5)); !reflect.DeepEqual(got, []string{"vault/branches.md"}) {
		t.Errorf("by the branch: %v", got)
	}
	if got := s.Match(Query{Repo: "acme/lantern"}, 5); len(got) != 0 {
		t.Errorf("by a mention of the repository: %v", paths(got))
	}
	if got := s.Match(Query{}, 5); got != nil {
		t.Errorf("nothing asked: %v", paths(got))
	}
}

func TestAProjectsNoteIsFoundByItsHeaderAndTheOwnerChoosesWhenThereAreSeveral(t *testing.T) {
	s := shelf(t, DefaultLimits)
	_, err := s.Add("vault.zip", archive(t,
		entry{name: "projects/tea-online.md", data: "---\nproject: SHOP\n---\n# Tea online"},
		entry{name: "projects/garden.md", data: "# Garden"},
		entry{name: "projects/garden/README.md", data: "# Garden, again"},
		entry{name: "tasks/pay.md", data: "---\nproject: SHOP\ntype: task\n---\n# Pay"},
	), day)
	if err != nil {
		t.Fatal(err)
	}
	if path, text, ok := s.Note("The shop", "SHOP"); !ok || path != "vault/projects/tea-online.md" || !strings.Contains(text, "Tea online") {
		t.Errorf("by its header: %q %v", path, ok)
	}
	if got := s.ProjectNotes("Garden"); !reflect.DeepEqual(got, []string{"vault/projects/garden.md", "vault/projects/garden/README.md"}) {
		t.Errorf("two to choose from: %v", got)
	}
	if _, _, ok := s.Note("Garden"); ok {
		t.Error("one of two is taken without the owner")
	}
	if got := s.ProjectChoices(); len(got) != 3 {
		t.Errorf("choices: %v", got)
	}
	for _, bad := range []string{"vault/../x", "other/projects/garden.md", "vault/projects", "/etc/hosts", ""} {
		if _, ok := s.Read(bad); ok {
			t.Errorf("read %q", bad)
		}
	}
}
