// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/runner"
)

// A later run in which the chat's connector had not started lists none of
// its tools: the reply and reaction buttons stay, as their tools are kept.
func TestTheChatsToolsAreKeptWhenALaterRunDoesNotListThem(t *testing.T) {
	f, _ := readChatOnce(t, slackTools)
	f.learnTools("claude-code", runner.Result{Tools: []string{"mcp__claude_ai_Linear__list_issues"}})
	known := f.knownTools("claude-code")
	if !slices.Contains(known, reactTool) || !slices.Contains(known, sendTool) || !slices.Contains(known, "mcp__claude_ai_Linear__list_issues") {
		t.Errorf("known = %v", known)
	}
	if c := f.Facts().Chat.Cannot; slices.Contains(c, "react") || slices.Contains(c, "reply") {
		t.Errorf("cannot = %v after a run without the chat", c)
	}
	// A run that lists the chat's tools replaces what was known of it.
	f.learnTools("claude-code", runner.Result{Tools: []string{"mcp__claude_ai_Slack__slack_read_channel", sendTool}})
	if c := f.Facts().Chat.Cannot; !slices.Contains(c, "react") || slices.Contains(c, "reply") {
		t.Errorf("cannot = %v, with a chat that has no reaction tool", c)
	}
}

// Before the chat's tools are known, the buttons show; a press says in one
// line that they are not known yet and starts a look that learns them.
func TestBeforeTheChatsToolsAreKnownTheButtonsShowAndAPressSaysWhy(t *testing.T) {
	f, agent := readChatOnce(t, nil)
	if c := f.Facts().Chat.Cannot; slices.Contains(c, "react") || slices.Contains(c, "reply") {
		t.Errorf("cannot = %v, with tools not known yet", c)
	}
	before := len(agent.requests())
	agent.answers = append(agent.answers, says(runner.Result{Answer: chatAnswer, Tools: slackTools}, nil))
	err := f.do(t, action.Action{Type: "chat.react", ID: miasMessage, Text: "👍"})
	if err == nil || !strings.Contains(err.Error(), "not known yet") {
		t.Fatalf("a reaction before the tools are known: %v", err)
	}
	until(t, "the look that learns the tools", func() bool { return len(agent.requests()) > before && !f.feeding(feedChat) })
	if !slices.Contains(f.knownTools("claude-code"), reactTool) {
		t.Error("the look did not learn the tools")
	}
	agent.answers = append(agent.answers, said(`{"done": true}`))
	if err := f.do(t, action.Action{Type: "chat.react", ID: miasMessage, Text: "👍"}); err != nil {
		t.Errorf("a reaction once the tools are known: %v", err)
	}
	if m := chatItem(f.Facts(), miasMessage); m == nil || m.Reaction != "👍" {
		t.Errorf("message = %+v", m)
	}
}

// A connector that adds a reaction but cannot take one off: the reaction
// button stays and Remove is not offered; while the tools are not known
// yet, nothing is said to be missing.
func TestAConnectorThatCannotTakeAReactionOffHasNoRemove(t *testing.T) {
	f, _ := readChatOnce(t, nil)
	if c := f.Facts().Chat.Cannot; slices.Contains(c, "unreact") {
		t.Errorf("cannot = %v, with tools not known yet", c)
	}
	f.learnTools("claude-code", runner.Result{Tools: []string{"mcp__claude_ai_Slack__slack_read_channel", sendTool, reactTool}})
	if c := f.Facts().Chat.Cannot; !slices.Contains(c, "unreact") || slices.Contains(c, "react") || slices.Contains(c, "reply") {
		t.Errorf("cannot = %v, with a chat that adds reactions but cannot remove them", c)
	}
	f.learnTools("claude-code", runner.Result{Tools: slackTools})
	if c := f.Facts().Chat.Cannot; slices.Contains(c, "unreact") {
		t.Errorf("cannot = %v, with the tool that removes a reaction", c)
	}
}
