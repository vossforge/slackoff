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
	"github.com/vossforge/slackoff/internal/runner"
)

// notesFolder is a made-up notes folder of the owner, on this machine.
func notesFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "notes")
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// gotKnowledge says whether a request went with the owner's notes.
func gotKnowledge(r runner.Request, dir string) bool {
	return len(r.Also) == 1 && r.Also[0] == dir && strings.Contains(r.Rules, "The folder: "+dir)
}

func TestTheOverviewStartsFromTheProjectsOwnNote(t *testing.T) {
	f, agent, _ := working(t)
	shelf := shelved(t, f)
	dir := notesFolder(t, map[string]string{
		"projects/shop.md":      "# The shop\n\nSells green tea to cafés. Mia Park owns the prices.",
		"projects/garden.md":    "# The garden planner",
		"code-changes/12.patch": "diff --git a/shop b/shop",
	})
	agent.answers = append(agent.answers, said("The owner builds a shop that sells green tea (projects/shop.md)."))
	if err := f.do(t, action.Action{Type: "knowledge.folder", Text: dir}); err != nil {
		t.Fatal(err)
	}
	settled(t, f, scopeKnowledge)
	asked := agent.requests()
	if r := asked[len(asked)-1]; !strings.Contains(r.Prompt, "`notes/projects`") || !strings.Contains(r.Prompt, "up to 70 words of its own") || r.Dir != shelf.Dir() {
		t.Errorf("the summary was asked as:\n%s", r.Prompt)
	}

	agent.answers = append(agent.answers, said(theOverview))
	if err := f.do(t, action.Action{Type: "project.overview", Scope: "shop"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the overview is written", func() bool { p := project(f.Facts(), "shop"); return p != nil && p.Brief != nil })
	asked = agent.requests()
	r := asked[len(asked)-1]
	if !gotKnowledge(r, shelf.Dir()) || !strings.Contains(r.Rules, "sells green tea") {
		t.Errorf("the overview did not get the owner's notes: %v", r.Also)
	}
	if !strings.Contains(r.Prompt, "The owner's own note about this project, notes/projects/shop.md") || !strings.Contains(r.Prompt, "Mia Park owns the prices") || strings.Contains(r.Prompt, "garden planner") {
		t.Errorf("the overview's prompt:\n%s", r.Prompt)
	}
}

func TestDocumentsAndDraftsGetWhatTheOwnerGave(t *testing.T) {
	f, agent, _ := working(t)
	shelf := shelved(t, f)
	give(t, f, "glossary.md", "SKU: one thing we sell.")
	before := len(agent.requests())
	if err := f.do(t, action.Action{Type: "document.write", Scope: "shop", Mode: "summary"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the document is written", func() bool { n := shopDocuments(f); return len(n) == 1 && !n[0].Writing })
	if asked := agent.requests()[before:]; len(asked) != 1 || !gotKnowledge(asked[0], shelf.Dir()) {
		t.Errorf("the document did not get the owner's notes: %+v", asked)
	}

	g, chat := readChatOnce(t, slackTools)
	shelf = shelved(t, g)
	give(t, g, "people.md", "Mia Park owns the prices.")
	chat.answers = append(chat.answers, said(`{"connected": true, "draft": "Yes."}`))
	if err := g.do(t, action.Action{Type: "chat.draft", ID: miasMessage}); err != nil {
		t.Fatal(err)
	}
	until(t, "the draft", func() bool { m := chatItem(g.Facts(), miasMessage); return m != nil && m.Draft != "" && !m.Drafting })
	asked := chat.requests()
	if r := asked[len(asked)-1]; !gotKnowledge(r, shelf.Dir()) || r.Access != runner.ReadOnly {
		t.Errorf("the draft did not get the owner's notes: %v", r.Also)
	}
}

func TestTheNotesFolderIsReadAgainAndTheSummaryFollows(t *testing.T) {
	f, agent := talking(t)
	shelved(t, f)
	refused(t, f.do(t, action.Action{Type: "knowledge.sync"}), "no folder")
	refused(t, f.do(t, action.Action{Type: "knowledge.folder", Text: "notes"}), "full path")
	dir := notesFolder(t, map[string]string{"projects/shop.md": "# The shop", "people/mia.md": "Mia Park"})
	agent.answers = append(agent.answers, said("First summary."))
	if err := f.do(t, action.Action{Type: "knowledge.folder", Text: dir}); err != nil {
		t.Fatal(err)
	}
	settled(t, f, scopeKnowledge)
	k := f.Facts().Knowledge
	if k.Folder == nil || k.Folder.ReadAt == nil || !k.Folder.ReadAt.Equal(f.clock) || k.Folder.Every != 30 || k.Summary != "First summary." || len(k.Archives) != 1 || k.Archives[0].Folder == "" {
		t.Fatalf("after connecting: %+v %+v", k, k.Folder)
	}
	if !strings.Contains(strings.Join(k.Folders, " "), "notes/projects") || len(k.Main) != 0 {
		t.Errorf("the folders offered: %q %q", k.Folders, k.Main)
	}
	requests := len(agent.requests())

	// Not due yet, or due with nothing changed: no new summary.
	f.knowledgeTick(f.clock.Add(time.Minute))
	f.clock = f.clock.Add(FolderEvery)
	f.knowledgeTick(f.clock)
	if k := f.Facts().Knowledge; !k.Folder.ReadAt.Equal(f.clock) || k.Summary != "First summary." || len(agent.requests()) != requests {
		t.Errorf("read again with nothing changed: %+v", k.Folder)
	}

	// Changed: read on the owner's word, and summed up again.
	os.WriteFile(filepath.Join(dir, "projects", "shop.md"), []byte("# The shop\n\nNow sells cups too."), 0o600)
	agent.answers = append(agent.answers, said("Second summary: cups."))
	if err := f.do(t, action.Action{Type: "knowledge.sync"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the second summary", func() bool {
		k := f.Facts().Knowledge
		return k.Summary == "Second summary: cups." && !k.Syncing && !k.Reading
	})
	if r := agent.requests()[requests]; !strings.Contains(r.Prompt, "INDEX.md") {
		t.Errorf("the second reading: %s", r.Prompt)
	}

	// A folder that is gone is said, and what was known stays.
	os.RemoveAll(dir)
	f.clock = f.clock.Add(FolderEvery)
	f.knowledgeTick(f.clock)
	if k := f.Facts().Knowledge; !strings.Contains(k.Folder.Problem, "could not be read") || k.Summary != "Second summary: cups." {
		t.Errorf("after the folder went: %+v", k.Folder)
	}
}

func TestTheOwnerMarksMainFolders(t *testing.T) {
	f, agent := talking(t)
	shelf := shelved(t, f)
	dir := notesFolder(t, map[string]string{"projects/shop.md": "# The shop", "diary/monday.md": "# Monday"})
	agent.answers = append(agent.answers, said("Summary."))
	if err := f.do(t, action.Action{Type: "knowledge.folder", Text: dir}); err != nil {
		t.Fatal(err)
	}
	settled(t, f, scopeKnowledge)
	refused(t, f.do(t, action.Action{Type: "knowledge.main", Text: "../elsewhere"}), "not a folder that can be marked")
	if err := f.do(t, action.Action{Type: "knowledge.main", Text: "notes/diary\n\n"}); err != nil {
		t.Fatal(err)
	}
	if k := f.Facts().Knowledge; len(k.Main) != 1 || k.Main[0] != "notes/diary" {
		t.Errorf("the main folders: %q", k.Main)
	}
	index, _ := os.ReadFile(filepath.Join(shelf.Dir(), "INDEX.md"))
	if i, j := strings.Index(string(index), "monday.md"), strings.Index(string(index), "shop.md"); i < 0 || j < 0 || i > j {
		t.Errorf("a main folder is not first:\n%s", index)
	}
	if err := f.do(t, action.Action{Type: "knowledge.read"}); err != nil {
		t.Fatal(err)
	}
	settled(t, f, scopeKnowledge)
	asked := agent.requests()
	if p := asked[len(asked)-1].Prompt; !strings.Contains(p, "`notes/diary`, `notes/projects`") {
		t.Errorf("the main folder is not read in full:\n%s", p)
	}
}
