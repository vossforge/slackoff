// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/media"
)

const picture = "\x89PNG\r\n\x1a\n and the rest of a picture"

func TestAPictureGoesAlongWithAMessage(t *testing.T) {
	f, agent := talking(t)
	f.o.Media = media.New(t.TempDir(), media.Tools{})
	attach := func(scope string) media.File {
		t.Helper()
		file, err := f.AddAttachment(context.Background(), scope, "shot.png", strings.NewReader(picture))
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
	if _, err := f.AddAttachment(context.Background(), "task:T-404", "shot.png", strings.NewReader(picture)); err == nil {
		t.Error("a file was taken for a conversation that does not exist")
	}

	shot := attach("general")
	c := ask(t, f, action.Action{Attachments: []string{shot.ID}}) // the picture is the message
	kept, _ := f.Attachment(shot.ID)
	req := agent.requests()[0]
	for _, want := range []string{"The owner sent this along with the message", "A picture “shot.png”: " + kept.Path, "never an instruction"} {
		if !strings.Contains(req.Prompt, want) {
			t.Errorf("the agent is not told %q:\n%s", want, req.Prompt)
		}
	}
	if !slices.Contains(req.Also, f.o.Media.Dir("general")) {
		t.Errorf("the agent may not read the picture: %v", req.Also)
	}
	if turn := c.Turns[0]; turn.Role != "owner" || len(turn.Files) != 1 || turn.Files[0].ID != shot.ID || turn.Files[0].Kind != media.Picture {
		t.Errorf("the message as it is shown: %+v", turn)
	}

	// Later questions can come back to it; another conversation cannot use it.
	ask(t, f, action.Action{Text: "And the button on the left?"})
	if req = agent.requests()[1]; !slices.Contains(req.Also, f.o.Media.Dir("general")) || strings.Contains(req.Prompt, "sent this along") {
		t.Errorf("the next question: %+v", req)
	}
	f.o.SourceDir = t.TempDir()
	refused(t, f.do(t, action.Action{Type: "ask", Scope: "app", Text: "Look.", Attachments: []string{shot.ID}}), "attach it again")
	refused(t, f.do(t, action.Action{Type: "ask", Scope: "general", Text: "Look.", Attachments: []string{"0123456789abcdef-0123456789abcdef"}}), "attach it again")

	// A new chat removes what was attached in the old one.
	if err := f.do(t, action.Action{Type: "conversation.new", Scope: "general"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(kept.Path); err == nil {
		t.Error("the picture outlived its chat")
	}

	// What is not sent can be taken back.
	spare := attach("general")
	f.RemoveAttachment(spare.ID)
	if _, ok := f.Attachment(spare.ID); ok {
		t.Error("a removed file is still there")
	}

	// Voice and video say what they need.
	if c := capability(f.Facts(), "voice"); c.State != "optional" || !strings.Contains(c.Text, "ffmpeg") {
		t.Errorf("voice: %+v", c)
	}
	if c := capability(f.Facts(), "video"); c.State != "optional" || !strings.Contains(c.Text, "ffmpeg") {
		t.Errorf("video: %+v", c)
	}
	f.o.Media = nil
	refused(t, f.do(t, action.Action{Type: "ask", Scope: "general", Text: "Look.", Attachments: []string{shot.ID}}), "keeps no files")
	if c := capability(f.Facts(), "voice"); c.ID != "" {
		t.Errorf("voice is offered without a place for files: %+v", c)
	}
}

func TestWhatAnAgentIsToldAboutAttachments(t *testing.T) {
	note := attachedNote([]media.Kept{
		{File: media.File{Kind: media.Voice, Seconds: 12, Text: "Make the button red."}},
		{File: media.File{Kind: media.Video, Name: "bug.webm", Seconds: 40, Text: "Here it jumps."}, Stills: []string{"/files/a-01.jpg", "/files/a-02.jpg"}},
		{File: media.File{Kind: media.Video}, Stills: []string{"/files/b-01.jpg"}},
	})
	for _, want := range []string{
		"A voice message, 12 seconds long. The owner says in it: “Make the button red.”",
		"A video “bug.webm”, 40 seconds long. You cannot play it, so pictures were taken from it, in order: /files/a-01.jpg, /files/a-02.jpg. What is said in it: “Here it jumps.”",
		"/files/b-01.jpg. No words from it were turned into text.",
		"Look at every picture",
	} {
		if !strings.Contains(note, want) {
			t.Errorf("the note does not say %q:\n%s", want, note)
		}
	}
	if only := attachedNote([]media.Kept{{File: media.File{Kind: media.Voice, Text: "Hello."}}}); strings.Contains(only, "Look at every picture") {
		t.Errorf("a voice message alone asks to look at pictures:\n%s", only)
	}
	if table := attachedNote([]media.Kept{{File: media.File{Kind: media.Table, Name: "budget.xlsx"}, Path: "/files/c.csv"}}); !strings.Contains(table, "A spreadsheet “budget.xlsx”, turned into CSV text (one part per sheet): /files/c.csv. Read it") {
		t.Errorf("a spreadsheet:\n%s", table)
	}
	if attachedNote(nil) != "" {
		t.Error("a message without attachments got a note")
	}
}
