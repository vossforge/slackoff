// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package mock

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// The demo's stand-in for the notes the owner gives the assistant. A file
// that is chosen stays on the owner's disk: the demo is told its name and
// size and shows them. What the assistant "took from it" is invented, like
// the rest.

// ReadDelay is how long the pretend assistant reads the notes.
const ReadDelay = 5 * time.Second

const (
	knowledgeAgent = "knowledge"
	demoMaxUpload  = 256 << 20
)

const demoSummary = "Mostly decisions and meeting notes about the checkout. Three things come up again and again:\n\n" +
	"- Money is counted in whole cents. The one time it was not is still called \"the incident\".\n" +
	"- A declined card is explained in plain words, and the customer is told what to do next.\n" +
	"- Nobody remembers who owns the search synonyms.\n\n" +
	"There are 31 things to do \"later\". The oldest is from last spring."

// demoKnown are the projects the pretend assistant finds in the notes: one
// the tracker has too, by the tickets the notes link to it, and one only
// the notes tell of.
func demoKnown() []model.KnownProject {
	return []model.KnownProject{
		{Name: "The checkout rewrite", Goal: "Pay in fewer steps, with every cent counted.", File: "notes/checkout-decisions.md",
			Tickets: []string{"LAN-211", "LAN-187"}, People: []string{"Mira Okafor"}},
		{Name: "Gift cards", Goal: "Sell gift cards and take them at the checkout, from next quarter.", File: "notes/planning-2027.md",
			Tickets: []string{}, People: []string{"Jonas Weber", "Priya Raman"}},
	}
}

// known returns the notes the demo was given so far.
func (m *Mock) known() *model.Knowledge {
	if m.st.Knowledge == nil {
		m.st.Knowledge = &model.Knowledge{Archives: []model.KnowledgeArchive{}, MaxUpload: demoMaxUpload, MaxFile: 16 << 20, Pretend: true}
	}
	if k := m.st.Knowledge; k.Main == nil || k.Folders == nil {
		k.Main, k.Folders = []string{}, []string{}
	}
	return m.st.Knowledge
}

// demoFolders are the folders the demo pretends a notes folder holds.
var demoFolders = []string{"code-changes", "decisions", "diary", "people", "projects"}

// linkFolder pretends to connect a notes folder: the demo reads nothing on
// this machine, it only shows the path and invented folders.
func (m *Mock) linkFolder(path string) error {
	path = strings.TrimSpace(path)
	if !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "~/") {
		return refuse("Give the folder's full path, starting with /")
	}
	k := m.known()
	var keep []model.KnowledgeArchive
	for _, a := range k.Archives {
		if a.Folder == "" {
			keep = append(keep, a)
		}
	}
	m.st.Seq++
	at := m.now().UTC()
	id := fmt.Sprintf("demo-%d", m.st.Seq)
	k.Archives = append(keep, model.KnowledgeArchive{ID: id, Name: path[strings.LastIndex(path, "/")+1:], Folder: path, Files: 42, Bytes: 180 << 10, Added: at})
	k.Folder = &model.KnowledgeFolder{Path: path, ReadAt: &at, Every: 30}
	k.Folders, k.Main = []string{}, []string{}
	for _, d := range demoFolders {
		k.Folders = append(k.Folders, id+"/"+d)
	}
	k.Stale = k.Summary != ""
	return nil
}

// syncFolder pretends to read the notes folder again.
func (m *Mock) syncFolder() error {
	k := m.known()
	if k.Folder == nil {
		return refuse("No folder is connected")
	}
	at := m.now().UTC()
	k.Folder.ReadAt = &at
	return nil
}

// markMain keeps the folders marked as main, of those the demo offers.
func (m *Mock) markMain(text string) error {
	k := m.known()
	main := []string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !slices.Contains(k.Folders, line) {
			return refuse("%q is not a folder that can be marked", line)
		}
		if !slices.Contains(main, line) {
			main = append(main, line)
		}
	}
	k.Main = main
	return nil
}

// tryKnowledge lists a file the owner chose; the file itself was not sent.
func (m *Mock) tryKnowledge(name string, bytes int64) error {
	k := m.known()
	switch {
	case bytes < 0 || bytes > demoMaxUpload:
		return refuse("This file is too large: one upload may be up to %d MB", demoMaxUpload>>20)
	case len(k.Archives) >= 20:
		return refuse("That is enough files for the test data. Remove one first")
	}
	m.st.Seq++
	k.Archives = append(k.Archives, model.KnowledgeArchive{ID: fmt.Sprintf("demo-%d", m.st.Seq), Name: strings.TrimSpace(name), Bytes: bytes, Added: m.now().UTC()})
	k.Stale = k.Summary != ""
	return nil
}

func (m *Mock) removeKnowledge(id string) error {
	k := m.known()
	for i, a := range k.Archives {
		if a.ID == id {
			k.Archives = append(k.Archives[:i], k.Archives[i+1:]...)
			if a.Folder != "" {
				k.Folder, k.Folders, k.Main = nil, []string{}, []string{}
			}
			if k.Stale = k.Summary != ""; len(k.Archives) == 0 {
				k.Summary, k.SummaryAt, k.Stale, k.Projects = "", nil, false, nil
			}
			return nil
		}
	}
	return errNotFound
}

// readKnowledge starts the pretend read-through that leaves a summary.
func (m *Mock) readKnowledge() error {
	switch k := m.known(); {
	case len(k.Archives) == 0:
		return refuse("Give the assistant a file first")
	case m.runs(knowledgeAgent):
		return refuse("The assistant is reading already")
	}
	m.startAgent(knowledgeAgent, "", "Reading your notes")
	m.soon(ReadDelay, func() {
		k := m.known()
		if !m.runs(knowledgeAgent) || len(k.Archives) == 0 { // stopped or emptied meanwhile
			return
		}
		at := m.now().UTC()
		k.Summary, k.SummaryAt, k.Stale, k.Projects = demoSummary, &at, false, demoKnown()
		m.stopAgent(knowledgeAgent)
	})
	return nil
}

// demoNotes are the notes about projects the demo pretends a connected
// notes folder holds: one for each project, by its id.
func (m *Mock) demoNotes() []string {
	k := m.known()
	if k.Folder == nil {
		return nil
	}
	var out []string
	for _, a := range k.Archives {
		if a.Folder == "" {
			continue
		}
		for _, p := range m.st.Projects {
			out = append(out, a.ID+"/projects/"+p.ID+".md")
		}
	}
	return out
}

// ownNote is the demo's note about a project, once a notes folder is
// connected: the one the owner chose, else the one named like the project.
func (m *Mock) ownNote(p model.Project) *model.ProjectNote {
	all := m.demoNotes()
	if len(all) == 0 {
		return nil
	}
	n := &model.ProjectNote{Choices: all}
	if path, ok := m.st.ProjectNotes[p.ID]; ok && slices.Contains(all, path) {
		n.Path, n.Chosen = path, true
	} else if i := slices.IndexFunc(all, func(s string) bool { return strings.HasSuffix(s, "/projects/"+p.ID+".md") }); i >= 0 {
		n.Path = all[i]
	}
	if n.Path != "" {
		n.Text = "# " + p.Name + "\n\nThe demo's own note about this project: what it is, where it stands and who decides. A real notes folder gives the real one."
	}
	return n
}

// chooseNote keeps which note is the project's own; an empty path lets
// the demo find it again.
func (m *Mock) chooseNote(project, path string) error {
	path = strings.TrimSpace(path)
	if path != "" && !slices.Contains(m.demoNotes(), path) {
		return refuse("this note is not among what the assistant knows")
	}
	if m.st.ProjectNotes == nil {
		m.st.ProjectNotes = map[string]string{}
	}
	if path == "" {
		delete(m.st.ProjectNotes, project)
	} else {
		m.st.ProjectNotes[project] = path
	}
	return nil
}
