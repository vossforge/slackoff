// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package store

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestTasksGetTheirKeysAndKeepWhatTheyGathered(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	first, err := s.AddTask(Task{Repo: "shop", Title: "Round the tax", Text: "Half a cent goes missing.", Phase: "new", Created: at, Updated: at})
	if err != nil || first.Key != "T-1" {
		t.Fatalf("the first task: %+v, %v", first, err)
	}
	second, _ := s.AddTask(Task{Repo: "shop", Title: "Another", Phase: "new", Created: at, Updated: at})
	if second.Key != "T-2" {
		t.Fatalf("the second task got the key %q", second.Key)
	}

	first.Phase, first.Plan, first.Verdict, first.VerdictCommit = "build", "1. Fix it.", "minor", "abc123"
	first.Dates[0] = &at
	for i := 0; i < MaxSteps+5; i++ {
		first.Steps = append(first.Steps, TaskStep{Text: fmt.Sprint("step ", i), State: "done", Time: at})
	}
	first.Updated = at.Add(time.Hour)
	if err := s.SaveTask(first); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Task("T-1")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if got.Phase != "build" || got.Plan != "1. Fix it." || got.Verdict != "minor" || got.VerdictCommit != "abc123" || got.Text != "Half a cent goes missing." {
		t.Errorf("the task came back as %+v", got)
	}
	if got.Dates[0] == nil || !got.Dates[0].Equal(at) || !got.Updated.Equal(at.Add(time.Hour)) || !got.Created.Equal(at) {
		t.Errorf("the times came back as %v, %v, %v", got.Dates[0], got.Created, got.Updated)
	}
	if len(got.Steps) != MaxSteps || got.Steps[MaxSteps-1].Text != fmt.Sprint("step ", MaxSteps+4) {
		t.Errorf("%d steps are kept, the last is %q", len(got.Steps), got.Steps[len(got.Steps)-1].Text)
	}

	all, _ := s.Tasks()
	if len(all) != 2 || all[0].Key != "T-1" || all[1].Key != "T-2" {
		t.Errorf("all tasks: %+v", all)
	}
	if _, ok, _ := s.Task("T-9"); ok {
		t.Error("a task that was never added was found")
	}
	if err := s.SaveTask(Task{Key: "T-9", Phase: "new"}); err == nil {
		t.Error("saving a task that does not exist must fail")
	}
}

func TestTheDialoguesUnderLinesBelongToTheirTask(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	n, err := s.AddNote(Note{Task: "T-1", File: "tax.go", Line: 12, Side: "new", Status: "new", Created: at,
		Messages: []NoteMessage{{From: "owner", Text: "Why a float?", Time: at}}})
	if err != nil || n.ID != "n1" {
		t.Fatalf("the note: %+v, %v", n, err)
	}
	s.AddNote(Note{Task: "T-2", File: "cart.go", Line: 3, Side: "new", Status: "new", Created: at})

	n.Status = "answered"
	n.Messages = append(n.Messages, NoteMessage{From: "assistant", Text: "It should not be one. Fixed.", Time: at.Add(time.Minute)})
	if err := s.SaveNote(n); err != nil {
		t.Fatal(err)
	}
	got, ok, _ := s.Note("n1")
	if !ok || got.Status != "answered" || len(got.Messages) != 2 || got.Messages[1].From != "assistant" || got.File != "tax.go" || got.Line != 12 {
		t.Errorf("the note came back as %+v", got)
	}
	if mine, _ := s.Notes("T-1"); len(mine) != 1 || mine[0].ID != "n1" {
		t.Errorf("the notes of the first task: %+v", mine)
	}
	if all, _ := s.Notes(""); len(all) != 2 {
		t.Errorf("all notes: %+v", all)
	}
	for _, id := range []string{"", "n", "x1", "n99"} {
		if _, ok, _ := s.Note(id); ok {
			t.Errorf("the id %q found a note", id)
		}
	}
}
