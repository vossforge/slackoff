// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

// webhookAlert is the newest alert of the webhook's error in alertsAnswer.
const webhookAlert = "C0ALERTS1/1772360000.000100"

// alertingInChat is a source whose alerts are read from a channel through
// a chat connector with these tools. The alerts' reads and every run that
// sends in the chat are answered from the agent's list; the chat's own
// look always finds nothing.
func alertingInChat(t *testing.T, tools []string) (*fixture, *fakeAgent, model.ErrorGroup) {
	t.Helper()
	f, agent, _ := withConnectors(t, "claude.ai Slack")
	alerts := f.o.Run
	f.o.Run = func(ctx context.Context, req runner.Request, step func(string)) (runner.Result, error) {
		if strings.Contains(req.Prompt, "alerts posted") || len(req.Send) > 0 {
			return alerts(ctx, req, step)
		}
		return runner.Result{Answer: `{"connected": true, "team_domain": "acme", "items": []}`}, nil
	}
	settledFeed(t, f, feedChat)
	f.learnTools("claude-code", runner.Result{Tools: tools})
	sources(t, f, model.AlertSource{Kind: "chat", Place: "#alerts"})
	agent.answers = []answer{said(alertsAnswer)}
	for _, g := range settledAlerts(t, f).Errors.Groups {
		if chatAlert(g) == webhookAlert {
			return f, agent, g
		}
	}
	t.Fatal("no webhook error")
	return nil, nil, model.ErrorGroup{}
}

// markSettles marks the error and waits until the chat says the mark.
func markSettles(t *testing.T, f *fixture, id, mark string) model.ErrorGroup {
	t.Helper()
	if err := f.do(t, action.Action{Type: "error.mark", ID: id, Mark: mark}); err != nil {
		t.Fatal(err)
	}
	until(t, "the mark reaches the chat", func() bool {
		m, ok := f.errorMarks()[id]
		return !ok || markEmoji[m.Mark] == m.Put && (m.Put == "" || m.On != "") || m.Here
	})
	for _, g := range f.Facts().Errors.Groups {
		if g.ID == id {
			return g
		}
	}
	t.Fatal("the error is gone")
	return model.ErrorGroup{}
}

// On it, checked and fine go to the chat as the owner's reaction on the
// newest alert of the error: one at a time, the old taken off first, and
// none once the mark is taken back.
func TestTheOwnersMarkOnAnErrorIsAReactionInTheChat(t *testing.T) {
	f, agent, g := alertingInChat(t, slackTools)
	if len(g.Alerts) < 2 || g.Alerts[0].Chat != webhookAlert || g.Alerts[0].Link == "" {
		t.Fatalf("alerts = %+v", g.Alerts)
	}
	agent.answers = append(agent.answers, said(`{"done": true}`))
	before := len(agent.requests())
	if got := markSettles(t, f, g.ID, "on_it"); got.Mark != "on_it" || got.MarkChat != "" {
		t.Errorf("after on it: %+v", got)
	}
	asked := agent.requests()[before:]
	if len(asked) != 1 || !slices.Equal(asked[0].Send, []string{reactTool}) || !strings.Contains(asked[0].Prompt, `"eyes"`) ||
		!strings.Contains(asked[0].Prompt, "1772360000.000100") || !strings.Contains(asked[0].Prompt, "C0ALERTS1") {
		t.Errorf("asked %+v", asked)
	}

	agent.answers = append(agent.answers, said(`{"done": true}`), said(`{"done": true}`))
	before = len(agent.requests())
	if got := markSettles(t, f, g.ID, "checked"); got.Mark != "checked" || got.MarkChat != "" {
		t.Errorf("after checked: %+v", got)
	}
	asked = agent.requests()[before:]
	if len(asked) != 2 || !slices.Equal(asked[0].Send, []string{unreactTool}) || !strings.Contains(asked[0].Prompt, `"eyes"`) ||
		!slices.Equal(asked[1].Send, []string{reactTool}) || !strings.Contains(asked[1].Prompt, `"white_check_mark"`) {
		t.Errorf("asked %+v", asked)
	}

	agent.answers = append(agent.answers, said(`{"done": true}`))
	before = len(agent.requests())
	if got := markSettles(t, f, g.ID, ""); got.Mark != "" || got.MarkChat != "" {
		t.Errorf("after taking it back: %+v", got)
	}
	if asked = agent.requests()[before:]; len(asked) != 1 || !slices.Equal(asked[0].Send, []string{unreactTool}) || !strings.Contains(asked[0].Prompt, "white_check_mark") {
		t.Errorf("asked %+v", asked)
	}
	if _, ok := f.errorMarks()[g.ID]; ok {
		t.Error("nothing is left to keep, yet the mark is kept")
	}

	agent.answers = append(agent.answers, said(`{"done": true}`))
	if got := markSettles(t, f, g.ID, "fine"); got.Mark != "fine" || f.errorMarks()[g.ID].Put != "👍" {
		t.Errorf("after fine: %+v", got)
	}
}

// Without a tool that reacts, the mark is only in the app, and the error
// says so quietly; without one that removes, a reaction taken back stays.
func TestAMarkTheChatCannotShowStaysInTheApp(t *testing.T) {
	f, agent, g := alertingInChat(t, []string{"mcp__claude_ai_Slack__slack_read_channel", sendTool})
	before := len(agent.requests())
	if got := markSettles(t, f, g.ID, "on_it"); got.Mark != "on_it" || got.MarkChat != "here" {
		t.Errorf("without a tool that reacts: %+v", got)
	}
	if len(agent.requests()) != before {
		t.Error("the agent was asked without a tool for it")
	}

	f, agent, g = alertingInChat(t, []string{sendTool, reactTool})
	agent.answers = append(agent.answers, said(`{"done": true}`))
	markSettles(t, f, g.ID, "on_it")
	before = len(agent.requests())
	if got := markSettles(t, f, g.ID, ""); got.Mark != "" || got.MarkChat != "left" {
		t.Errorf("without a tool that removes: %+v", got)
	}
	if len(agent.requests()) != before {
		t.Error("the agent was asked to remove without a tool for it")
	}

	// the chat says it did not take it: only in the app
	f, agent, g = alertingInChat(t, slackTools)
	agent.answers = append(agent.answers, said(`{"done": false}`))
	if got := markSettles(t, f, g.ID, "checked"); got.Mark != "checked" || got.MarkChat != "here" {
		t.Errorf("refused by the chat: %+v", got)
	}

	// an error from another source has no message in the chat to react on
	other := model.ErrorGroup{ID: "elsewhere", Alerts: []model.Alert{{Time: f.clock, Link: "https://sentry.example/1"}}}
	if err := f.markError(action.Action{ID: other.ID, Mark: "fine"}, []model.ErrorGroup{other}); err != nil {
		t.Fatal(err)
	}
	until(t, "the mark settles", func() bool { return f.errorMarks()[other.ID].Here })
}

// A reply goes into the thread of the error's newest alert, as the owner,
// and stays on the error; a note stays only in the app.
func TestTheOwnerRepliesUnderAnErrorAndKeepsANote(t *testing.T) {
	f, agent, g := alertingInChat(t, slackTools)
	agent.answers = append(agent.answers, said(`{"done": true}`))
	if err := f.do(t, action.Action{Type: "error.reply", ID: g.ID, Text: " Looking at the provider's status page "}); err != nil {
		t.Fatal(err)
	}
	asked := agent.requests()
	if r := asked[len(asked)-1]; !slices.Equal(r.Send, []string{sendTool}) || !strings.Contains(r.Prompt, "in the thread of the message 1772360000.000100") ||
		!strings.Contains(r.Prompt, "in the channel C0ALERTS1") || !strings.Contains(r.Prompt, "Looking at the provider's status page\n---") {
		t.Errorf("asked %+v", r)
	}
	if err := f.do(t, action.Action{Type: "error.note", ID: g.ID, Text: "Happens when the provider deploys."}); err != nil {
		t.Fatal(err)
	}
	got := markOf(f, g.ID)
	if got.Reply != "Looking at the provider's status page" || got.RepliedAt == nil || got.Note != "Happens when the provider deploys." || got.NoteAt == nil || got.Mark != "" {
		t.Errorf("after the reply and the note: %+v", got)
	}
	n := len(agent.requests())
	if err := f.do(t, action.Action{Type: "error.note", ID: g.ID}); err != nil {
		t.Fatal(err)
	}
	if got := markOf(f, g.ID); got.Note != "" || got.NoteAt != nil || got.Reply == "" {
		t.Errorf("the note was not taken away: %+v", got)
	}
	if len(agent.requests()) != n {
		t.Error("a note went to the agent")
	}

	// refused: the chat did not take it, an empty reply, an unknown error
	agent.answers = append(agent.answers, said(`{"done": false}`))
	if err := f.do(t, action.Action{Type: "error.reply", ID: g.ID, Text: "Again"}); err == nil || markOf(f, g.ID).Reply != "Looking at the provider's status page" {
		t.Errorf("a reply the chat did not take: %v", err)
	}
	for _, a := range []action.Action{{Type: "error.reply", ID: g.ID, Text: "  "}, {Type: "error.reply", ID: "nothing", Text: "Hi"}, {Type: "error.note", ID: "nothing", Text: "Hi"}} {
		if err := f.do(t, a); err == nil {
			t.Errorf("%+v was taken", a)
		}
	}
	other := model.ErrorGroup{ID: "elsewhere", Alerts: []model.Alert{{Time: f.clock}}}
	if err := f.replyError(action.Action{ID: other.ID, Text: "Hi"}, []model.ErrorGroup{other}); err == nil || !strings.Contains(err.Error(), "no thread") {
		t.Errorf("a reply without a thread: %v", err)
	}
}

func markOf(f *fixture, id string) model.ErrorGroup {
	for _, g := range f.Facts().Errors.Groups {
		if g.ID == id {
			return g
		}
	}
	return model.ErrorGroup{}
}
