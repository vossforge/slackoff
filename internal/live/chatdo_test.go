// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/repo"
	"github.com/vossforge/slackoff/internal/runner"
)

const (
	miasMessage = "C0123ABCD/1772358000.000100"
	samsMessage = "D0456EFGH/1772361000.000300"
	sendTool    = "mcp__claude_ai_Slack__slack_send_message"
	reactTool   = "mcp__claude_ai_Slack__slack_add_reaction"
	unreactTool = "mcp__claude_ai_Slack__slack_remove_reaction"
)

// slackTools are the tools a run of Claude Code lists for the chat's connector.
var slackTools = []string{"mcp__claude_ai_Slack__slack_read_channel", "mcp__claude_ai_Slack__slack_read_thread", sendTool, reactTool, unreactTool,
	"mcp__claude_ai_Slack__slack_delete_message", "mcp__claude_ai_Slack__slack_send_message_draft"}

// readChatOnce is a source whose chat was read once with chatAnswer, by an
// agent that listed its tools in that run.
func readChatOnce(t *testing.T, tools []string) (*fixture, *fakeAgent) {
	t.Helper()
	f, agent, _ := withConnectors(t, "claude.ai Slack")
	agent.answers = []answer{says(runner.Result{Answer: chatAnswer, Tools: tools}, nil)}
	if facts := settledFeed(t, f, feedChat); len(facts.Chat.Items) != 2 {
		t.Fatalf("items = %+v", facts.Chat.Items)
	}
	return f, agent
}

// readAgain is the owner's refresh, answered with this answer.
func readAgain(t *testing.T, f *fixture, agent *fakeAgent, answer string) model.Facts {
	t.Helper()
	before := len(agent.requests())
	agent.answers = append(agent.answers, said(answer))
	f.clock = f.clock.Add(FreshFor) // a look a moment old is not looked again
	if err := f.do(t, action.Action{Type: "context.refresh"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the new read of the chat", func() bool { return len(agent.requests()) > before && !f.feeding(feedChat) })
	return f.Facts()
}

func TestAHiddenMessageStaysHiddenAfterANewRead(t *testing.T) {
	f, agent := readChatOnce(t, nil)
	if err := f.do(t, action.Action{Type: "chat.hide", ID: miasMessage}); err != nil {
		t.Fatal(err)
	}
	if m := chatItem(f.Facts(), miasMessage); m == nil || m.HiddenAt == nil {
		t.Fatalf("not hidden: %+v", m)
	}
	facts := readAgain(t, f, agent, chatAnswer)
	if m := chatItem(facts, miasMessage); m == nil || m.HiddenAt == nil {
		t.Fatalf("a new read brought a hidden message back: %+v", m)
	}
	if m := chatItem(facts, samsMessage); m == nil || m.HiddenAt != nil {
		t.Errorf("another message was hidden too: %+v", m)
	}
	if err := f.do(t, action.Action{Type: "chat.unhide", ID: miasMessage}); err != nil {
		t.Fatal(err)
	}
	if m := chatItem(f.Facts(), miasMessage); m == nil || m.HiddenAt != nil {
		t.Errorf("not shown again: %+v", m)
	}
	if err := f.do(t, action.Action{Type: "chat.hide", ID: "C0123ABCD/1772000000.000100"}); err == nil || !strings.Contains(err.Error(), chatGone) {
		t.Errorf("a message that was never read was hidden: %v", err)
	}
}

func TestAMessageTheOwnerAnsweredIsLeftOut(t *testing.T) {
	item := func(ts, more string) string {
		// each from another person: messages in a row from one person are taken into one
		return `{"kind": "wants_reply", "who": "Person ` + ts[6:10] + `", "channel_id": "C0123ABCD", "ts": "` + ts + `", "thread_ts": "1772350000.000200", "summary": "Asks about the fix"` + more + `}`
	}
	answered := `{"connected": true, "team_domain": "acme", "items": [` +
		item("1772358000.000100", `, "owner_last_ts": "1772358100.000100"`) + `,` + // the owner wrote after it
		item("1772358200.000100", `, "owner_last_ts": "1772358100.000100"`) + `,` + // the owner wrote before it
		item("1772358300.000100", `, "owner_reacted": true`) + `,` +
		item("1772358400.000100", `, "owner_last_ts": "not a ts"`) + `]}`
	f, agent, _ := withConnectors(t, "claude.ai Slack")
	agent.answers = []answer{said(answered)}
	facts := settledFeed(t, f, feedChat)
	var ids []string
	for _, c := range facts.Chat.Items {
		ids = append(ids, c.ID)
	}
	if want := []string{"C0123ABCD/1772358200.000100", "C0123ABCD/1772358400.000100"}; !slices.Equal(ids, want) {
		t.Errorf("shown %v, want %v", ids, want)
	}

	// once the owner answers, the next read drops the message
	g, agent2 := readChatOnce(t, nil)
	later := strings.Replace(chatAnswer, `"thread_ts": "1772350000.000200",`, `"thread_ts": "1772350000.000200", "owner_last_ts": "1772358060.000001",`, 1)
	facts = readAgain(t, g, agent2, later)
	if chatItem(facts, miasMessage) != nil || chatItem(facts, samsMessage) == nil {
		t.Errorf("after the owner's answer: %+v", facts.Chat.Items)
	}
}

func TestAReplyIsSentWithTheOneToolThatSendsAndNothingElse(t *testing.T) {
	f, agent := readChatOnce(t, slackTools)
	facts := f.Facts()
	if c := facts.Chat.Cannot; slices.Contains(c, "reply") || slices.Contains(c, "react") {
		t.Errorf("cannot = %v, with both tools", c)
	}
	agent.answers = append(agent.answers, said(`{"done": true}`))
	if err := f.do(t, action.Action{Type: "chat.reply", ID: miasMessage, Text: "  Yes, it goes out at five.  "}); err != nil {
		t.Fatal(err)
	}
	asked := agent.requests()
	r := asked[len(asked)-1]
	if r.Access != runner.ReadOnly || !slices.Equal(r.Send, []string{sendTool}) || r.Timeout != chatSendTimeout ||
		!strings.Contains(r.Prompt, "\nYes, it goes out at five.\n") || !strings.Contains(r.Prompt, "C0123ABCD") || !strings.Contains(r.Prompt, "1772350000.000200") ||
		!strings.Contains(r.Rules, "exactly as given") || !slices.Contains(r.Tools, sendTool) {
		t.Errorf("asked %+v", r)
	}
	m := chatItem(f.Facts(), miasMessage)
	if m == nil || m.Reply != "Yes, it goes out at five." || m.RepliedAt == nil {
		t.Errorf("after the reply: %+v", m)
	}

	// the chat refused it: nothing is marked as sent
	agent.answers = append(agent.answers, said(`{"done": false}`))
	if err := f.do(t, action.Action{Type: "chat.reply", ID: samsMessage, Text: "Thanks"}); err == nil {
		t.Error("a reply the chat refused was taken as sent")
	}
	if m := chatItem(f.Facts(), samsMessage); m.RepliedAt != nil {
		t.Errorf("a refused reply was kept: %+v", m)
	}
	if err := f.do(t, action.Action{Type: "chat.reply", ID: miasMessage, Text: "  "}); err == nil {
		t.Error("an empty reply was sent")
	}
}

func TestAReactionIsAddedWithTheOneToolThatReacts(t *testing.T) {
	f, agent := readChatOnce(t, slackTools)
	agent.answers = append(agent.answers, said(`{"done": true}`))
	if err := f.do(t, action.Action{Type: "chat.react", ID: samsMessage, Text: "👍"}); err != nil {
		t.Fatal(err)
	}
	asked := agent.requests()
	r := asked[len(asked)-1]
	if !slices.Equal(r.Send, []string{reactTool}) || !strings.Contains(r.Prompt, "thumbsup") || !strings.Contains(r.Prompt, "1772361000.000300") {
		t.Errorf("asked %+v", r)
	}
	if m := chatItem(f.Facts(), samsMessage); m == nil || m.Reaction != "👍" || m.ReactedAt == nil {
		t.Errorf("after the reaction: %+v", m)
	}
	before := len(agent.requests())
	if err := f.do(t, action.Action{Type: "chat.react", ID: samsMessage, Text: "💣"}); err == nil || len(agent.requests()) != before {
		t.Errorf("an unknown reaction was sent: %v", err)
	}
	// another emoji: the first is removed with the tool that removes, then the new one added
	agent.answers = append(agent.answers, said(`{"done": true}`), said(`{"done": true}`))
	if err := f.do(t, action.Action{Type: "chat.react", ID: samsMessage, Text: "👀"}); err != nil {
		t.Fatal(err)
	}
	asked = agent.requests()
	if gone, put := asked[len(asked)-2], asked[len(asked)-1]; !slices.Equal(gone.Send, []string{unreactTool}) || !strings.Contains(gone.Prompt, "thumbsup") ||
		!slices.Equal(put.Send, []string{reactTool}) || !strings.Contains(put.Prompt, "eyes") {
		t.Errorf("asked %+v then %+v", gone, put)
	}
	if m := chatItem(f.Facts(), samsMessage); m.Reaction != "👀" {
		t.Errorf("after the change: %+v", m)
	}

	// taken off: the mark goes, and the same emoji again asks nothing
	agent.answers = append(agent.answers, said(`{"done": true}`))
	if err := f.do(t, action.Action{Type: "chat.unreact", ID: samsMessage}); err != nil {
		t.Fatal(err)
	}
	if r := agent.requests()[len(agent.requests())-1]; !slices.Equal(r.Send, []string{unreactTool}) || !strings.Contains(r.Prompt, "eyes") {
		t.Errorf("asked %+v", r)
	}
	if m := chatItem(f.Facts(), samsMessage); m.Reaction != "" || m.ReactedAt != nil {
		t.Errorf("after removing: %+v", m)
	}
	before = len(agent.requests())
	if err := f.do(t, action.Action{Type: "chat.unreact", ID: samsMessage}); err != nil || len(agent.requests()) != before {
		t.Errorf("removing nothing asked the agent: %v", err)
	}
}

func TestChatToolsFindTheToolThatRemovesAReaction(t *testing.T) {
	send, react, unreact := chatTools(slackTools)
	if send != sendTool || react != reactTool || unreact != unreactTool {
		t.Errorf("send %q, react %q, unreact %q", send, react, unreact)
	}
	// in any order, and named the other way round
	_, react, unreact = chatTools([]string{"mcp__chat__reactions_remove", "mcp__chat__reactions_add"})
	if react != "mcp__chat__reactions_add" || unreact != "mcp__chat__reactions_remove" {
		t.Errorf("react %q, unreact %q", react, unreact)
	}
}

func TestWithoutAToolThatRemovesAReactionNothingIsRemoved(t *testing.T) {
	f, agent := readChatOnce(t, []string{sendTool, reactTool})
	agent.answers = append(agent.answers, said(`{"done": true}`))
	if err := f.do(t, action.Action{Type: "chat.react", ID: samsMessage, Text: "👍"}); err != nil {
		t.Fatal(err)
	}
	before := len(agent.requests())
	for _, a := range []action.Action{{Type: "chat.unreact", ID: samsMessage}, {Type: "chat.react", ID: samsMessage, Text: "👀"}} {
		if err := f.do(t, a); err == nil || !strings.Contains(err.Error(), "cannot remove a reaction") {
			t.Errorf("%s: %v", a.Type, err)
		}
	}
	if len(agent.requests()) != before {
		t.Error("the agent was asked without a tool that removes")
	}
	if m := chatItem(f.Facts(), samsMessage); m.Reaction != "👍" {
		t.Errorf("the reaction changed: %+v", m)
	}
}

func TestWithoutToolsThatSendTheButtonsAreNotThereAndNothingIsSent(t *testing.T) {
	f, agent := readChatOnce(t, []string{"mcp__claude_ai_Slack__slack_read_channel"})
	if c := f.Facts().Chat.Cannot; !slices.Equal(c, []string{"reply", "react", "unreact", "task"}) {
		t.Errorf("cannot = %v", c)
	}
	before := len(agent.requests())
	if err := f.do(t, action.Action{Type: "chat.reply", ID: miasMessage, Text: "Yes"}); err == nil {
		t.Error("a reply was taken without a tool to send it")
	}
	if err := f.do(t, action.Action{Type: "chat.react", ID: miasMessage, Text: "👍"}); err == nil {
		t.Error("a reaction was taken without a tool to add it")
	}
	if len(agent.requests()) != before {
		t.Error("the agent was asked to send without a tool for it")
	}
}

func TestTheAssistantDraftsAReplyAndSendsNothing(t *testing.T) {
	f, agent := readChatOnce(t, slackTools)
	agent.answers = append(agent.answers, said(`{"connected": true, "draft": "Yes, it goes out at five."}`))
	if err := f.do(t, action.Action{Type: "chat.draft", ID: miasMessage, Text: "say yes"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the draft", func() bool {
		m := chatItem(f.Facts(), miasMessage)
		return m != nil && m.Draft != "" && !m.Drafting
	})
	if m := chatItem(f.Facts(), miasMessage); m.Draft != "Yes, it goes out at five." || m.RepliedAt != nil {
		t.Errorf("after the draft: %+v", m)
	}
	asked := agent.requests()
	if r := asked[len(asked)-1]; r.Access != runner.ReadOnly || len(r.Send) != 0 || !strings.Contains(r.Prompt, "say yes") || !strings.Contains(r.Prompt, "send nothing") ||
		!strings.Contains(r.Prompt, "the owner wrote to them: Says the fix is in review; they answered: Asks for the date") {
		t.Errorf("asked %+v", r)
	}
}

func TestAMessageThatAsksForWorkBecomesATask(t *testing.T) {
	f, agent, _ := withConnectors(t, "claude.ai Slack")
	shop := filepath.Join(t.TempDir(), "shop")
	os.Mkdir(shop, 0o755)
	f.o.ReposDir = t.TempDir()
	f.o.Repos = func(string) []repo.Repo { return []repo.Repo{{Name: "shop", Dir: shop, DefaultBranch: "main"}} }
	asks := `{"connected": true, "team_domain": "acme", "items": [{"kind": "wants_work", "who": "Mia Example", "channel_id": "C0123ABCD", "channel_name": "shop", "ts": "1772358000.000100", "summary": "Asks to fix the cart total"}]}`
	agent.answers = []answer{said(asks)}
	if c := settledFeed(t, f, feedChat).Chat.Cannot; slices.Contains(c, "task") {
		t.Errorf("cannot = %v, with a repository", c)
	}
	if err := f.do(t, action.Action{Type: "chat.task", ID: miasMessage, Text: "Fix the cart total"}); err != nil {
		t.Fatal(err)
	}
	facts := f.Facts()
	m := chatItem(facts, miasMessage)
	if m == nil || m.Task == "" {
		t.Fatalf("no task on the message: %+v", m)
	}
	made, ok, _ := f.o.Store.Task(m.Task)
	if !ok || made.Title != "Fix the cart total" || made.Repo != "shop" || !strings.Contains(made.Text, "Mia Example asked for it in #shop") {
		t.Fatalf("task = %+v", made)
	}
	if err := f.do(t, action.Action{Type: "chat.task", ID: miasMessage, Text: "Again"}); err == nil {
		t.Error("a second task was made from one message")
	}
}

func TestTheOwnersMarkOnAnErrorStaysOnIt(t *testing.T) {
	f, agent := alerting(t)
	agent.answers = []answer{said(alertsAnswer)}
	g := settledAlerts(t, f).Errors.Groups
	if len(g) == 0 || g[0].Reacted {
		t.Fatalf("groups = %+v", g)
	}
	if err := f.do(t, action.Action{Type: "error.mark", ID: g[0].ID, Mark: "on_it"}); err != nil {
		t.Fatal(err)
	}
	// The owner's own mark is not a reaction in the channel: the row keeps its place.
	if got := f.Facts().Errors.Groups[0]; got.Mark != "on_it" || got.Reacted {
		t.Errorf("after the mark: %+v", got)
	}
	if err := f.do(t, action.Action{Type: "error.mark", ID: g[0].ID}); err != nil {
		t.Fatal(err)
	}
	if got := f.Facts().Errors.Groups[0]; got.Mark != "" || got.Reacted {
		t.Errorf("the mark was not taken back: %+v", got)
	}
	if err := f.do(t, action.Action{Type: "error.mark", ID: "2020-01-01-nothing", Mark: "fine"}); err == nil {
		t.Error("an unknown error was marked")
	}
}

func TestTheAssistantIsAskedToResolveATasksConflicts(t *testing.T) {
	f, agent, _ := working(t)
	if err := f.do(t, action.Action{Type: "task.fixConflicts", Task: taskKey}); err == nil {
		t.Error("conflicts of a task nothing was built for were sent to the assistant")
	}
	readyTask(t, f, agent)
	agent.answers = append(agent.answers, said("Merged main and kept both changes."))
	c := do(t, f, action.Action{Type: "task.fixConflicts", Task: taskKey})
	asked := agent.requests()
	if r := asked[len(asked)-1]; !strings.Contains(r.Prompt, "merge conflicts") {
		t.Errorf("asked %+v", r)
	}
	if said := events(c); !strings.Contains(said, "You asked the assistant to resolve the merge conflicts.") {
		t.Errorf("the conversation says %q", said)
	}
	if tk := task(f.Facts(), taskKey); tk == nil || tk.ConflictAskedAt == nil {
		t.Errorf("task = %+v", tk)
	}
}

func TestActionsWithNothingToActOnAreRefusedPlainly(t *testing.T) {
	f, _ := talking(t)
	if err := f.do(t, action.Action{Type: "assistant.resume"}); err != nil {
		t.Errorf("resume: %v", err)
	}
	for _, a := range []action.Action{
		{Type: "question.answer", ID: "q-1", Text: "yes"},
		{Type: "remind", ID: "m-1"},
		{Type: "ticket.comment", ID: "PAY-1", Text: "done"},
		{Type: "chat.reply", ID: miasMessage, Text: "yes"},
		{Type: "demo.reset"},
	} {
		err := f.do(t, a)
		if err == nil || strings.Contains(err.Error(), "not possible") {
			t.Errorf("%s: %v", a.Type, err)
		}
	}
}
