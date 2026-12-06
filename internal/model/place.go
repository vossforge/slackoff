// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package model

import "strings"

// PlaceOf names the page where the work of a conversation shows, by the
// conversation's name, so that the line about the assistant leads there;
// nil where no page shows it. Work in the background of a conversation
// ("task:T-1#bg2") shows where the conversation does. note finds the
// project and the title of a document being written.
func PlaceOf(name string, note func(id string) (project, title string, ok bool)) *Place {
	if i := strings.Index(name, "#bg"); i >= 0 {
		name = name[:i]
	}
	kind, id, _ := strings.Cut(name, ":")
	switch kind {
	case "task":
		return &Place{Kind: "task", ID: id, Name: id}
	case "pr", "test", "conflict":
		return &Place{Kind: "changes", ID: id, Name: id}
	case "review":
		return &Place{Kind: "review", ID: id, Name: id}
	case "overview":
		return &Place{Kind: "project", ID: id, Name: id}
	case "document":
		if note == nil {
			return nil
		}
		if project, title, ok := note(id); ok {
			return &Place{Kind: "note", ID: id, Project: project, Name: title}
		}
		return nil
	case "general":
		return &Place{Kind: "assistant", Name: "Assistant"}
	case "app":
		return &Place{Kind: "app", Name: "Change this app"}
	case "knowledge":
		return &Place{Kind: "knowledge", Name: "What it knows"}
	case "learning":
		return &Place{Kind: "learned", Name: "What it learned"}
	}
	return nil
}
