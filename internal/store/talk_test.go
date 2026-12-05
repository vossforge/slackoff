// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package store

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestAConversationIsKeptWithItsTurns(t *testing.T) {
	s, path := open(t)
	at := time.Date(2026, 5, 4, 9, 30, 0, 0, time.UTC)
	want := Conversation{Name: "general", Engine: "claude-code", Session: "s-1", State: "done", Handover: "We spoke about lunch.", Answers: 3, Context: 4200, Window: 200_000, Updated: at}
	if err := s.SaveConversation(want); err != nil {
		t.Fatal(err)
	}
	turns := []Turn{
		{Role: "owner", Text: "What is for lunch?", Time: at},
		{Role: "assistant", Text: "Soup.", Steps: []string{"Read menu.txt", "Searched the files"}, Tokens: 120, Time: at.Add(time.Minute)},
	}
	for _, turn := range turns {
		if err := s.AddTurn("general", turn); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	s, err := Open(path) // everything is still there after a restart
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, ok, err := s.Conversation("general")
	if err != nil || !ok || got != want {
		t.Errorf("the conversation came back as %+v, %v, %v", got, ok, err)
	}
	said, err := s.Turns("general")
	if err != nil {
		t.Fatal(err)
	}
	if len(said) != 2 || said[0].Text != "What is for lunch?" || len(said[0].Steps) != 0 || !reflect.DeepEqual(said[1], turns[1]) {
		t.Errorf("the turns came back as %+v", said)
	}
	if _, ok, _ := s.Conversation("app"); ok {
		t.Error("a conversation nobody had was found")
	}
}

func TestOnlyTheLastTurnsAreKept(t *testing.T) {
	s, _ := open(t)
	for i := 0; i < MaxTurns+5; i++ {
		if err := s.AddTurn("general", Turn{Role: "owner", Text: fmt.Sprint("message ", i), Time: time.Unix(int64(i), 0)}); err != nil {
			t.Fatal(err)
		}
	}
	s.AddTurn("app", Turn{Role: "owner", Text: "another chat", Time: time.Unix(1, 0)})
	said, _ := s.Turns("general")
	if len(said) != MaxTurns || said[0].Text != "message 5" || said[MaxTurns-1].Text != fmt.Sprint("message ", MaxTurns+4) {
		t.Errorf("%d turns are kept, from %q", len(said), said[0].Text)
	}
	if other, _ := s.Turns("app"); len(other) != 1 {
		t.Error("cutting one conversation touched another")
	}
}

func TestDroppingAConversationRemovesWhatWasSaid(t *testing.T) {
	s, _ := open(t)
	now := time.Unix(100, 0)
	for _, name := range []string{"general", "app"} {
		s.SaveConversation(Conversation{Name: name, State: "done", Updated: now})
		s.AddTurn(name, Turn{Role: "owner", Text: "hello", Time: now})
	}
	if err := s.DropConversation("general"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Conversation("general"); ok {
		t.Error("the conversation is still there")
	}
	if said, _ := s.Turns("general"); len(said) != 0 {
		t.Error("its turns are still there")
	}
	all, _ := s.Conversations()
	if said, _ := s.Turns("app"); len(all) != 1 || all[0].Name != "app" || len(said) != 1 {
		t.Error("another conversation was touched")
	}
}

func TestWhatADayCostIsAddedUp(t *testing.T) {
	s, _ := open(t)
	s.AddSpent("2026-05-04", "claude-code", 1000)
	s.AddSpent("2026-05-04", "claude-code", 500)
	s.AddSpent("2026-05-04", "codex", 30)
	s.AddSpent("2026-05-04", "codex", 0)
	s.AddSpent("2026-05-05", "codex", 7)
	if n, err := s.Spent("2026-05-04"); err != nil || n != 1530 {
		t.Errorf("the day cost %d, %v", n, err)
	}
	if n, _ := s.Spent("2026-05-06"); n != 0 {
		t.Errorf("a day without work cost %d", n)
	}
}

func TestEventsOfTheLastDaysAreFound(t *testing.T) {
	s, _ := open(t)
	day := func(d int) time.Time { return time.Date(2026, 3, d, 9, 0, 0, 0, time.UTC) }
	for _, turn := range []struct {
		in string
		t  Turn
	}{
		{"task:T-1", Turn{Role: "event", Text: "Too long ago.", Time: day(1)}},
		{"task:T-1", Turn{Role: "event", Text: "You approved the changes.", Time: day(5)}},
		{"general", Turn{Role: "owner", Text: "Not an event.", Time: day(6)}},
		{"review:example-org/shop#30", Turn{Role: "event", Text: "You asked for a review.", Time: day(6)}},
	} {
		if err := s.AddTurn(turn.in, turn.t); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Events(day(4))
	if err != nil || len(got) != 2 || got[0].Conversation != "task:T-1" || got[0].Text != "You approved the changes." || !got[1].Time.Equal(day(6)) {
		t.Fatalf("events = %+v, %v", got, err)
	}
}
