// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/agents"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/playbook"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/store"
)

// What the owner does with a message from the team chat: put it away, send
// a reply or a reaction, have the assistant draft a reply, or make a task of
// it. What was done is kept by the message's id, so a new read of the chat
// shows the message as the owner left it.
//
// A reply and a reaction go through the chat's connector inside the agent,
// only when the owner presses the button: the run may read, and may use the
// one tool that sends a message, adds a reaction or removes one, nothing
// else that changes. Where the agent has no such tool, the button is not
// shown.

const (
	metaChatMarks = "chat.marks"
	maxChatMarks  = 200
	// chatSendTimeout is how long one reply or reaction may take.
	chatSendTimeout = 180 * time.Second
	// MaxChatDraft is how much of a drafted reply is kept.
	MaxChatDraft = 2_000

	chatGone = "this message is not there anymore"
)

// chatMark is what the owner did with one message.
type chatMark struct {
	At        time.Time  `json:"at"` // the latest change, for keeping the newest
	Hidden    *time.Time `json:"hidden,omitempty"`
	Reply     string     `json:"reply,omitempty"`
	RepliedAt *time.Time `json:"repliedAt,omitempty"`
	Reaction  string     `json:"reaction,omitempty"`
	ReactedAt *time.Time `json:"reactedAt,omitempty"`
	Draft     string     `json:"draft,omitempty"`
	Task      string     `json:"task,omitempty"`
}

func (m chatMark) empty() bool {
	return m.Hidden == nil && m.Reply == "" && m.Reaction == "" && m.Draft == "" && m.Task == ""
}

func (l *Live) chatMarks() map[string]chatMark {
	out := map[string]chatMark{}
	if text, ok, _ := l.o.Store.Meta(metaChatMarks); ok {
		_ = json.Unmarshal([]byte(text), &out)
	}
	return out
}

// markChat changes what is kept about one message.
func (l *Live) markChat(id string, change func(*chatMark)) {
	l.cmu.Lock()
	defer l.cmu.Unlock()
	all := l.chatMarks()
	m := all[id]
	change(&m)
	m.At = l.o.Now().UTC()
	delete(all, id)
	if !m.empty() {
		all[id] = m
	}
	if len(all) > maxChatMarks { // the oldest go first
		ids := make([]string, 0, len(all))
		for id := range all {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return all[ids[i]].At.Before(all[ids[j]].At) })
		for _, id := range ids[:len(all)-maxChatMarks] {
			delete(all, id)
		}
	}
	if text, err := json.Marshal(all); err == nil {
		_ = l.o.Store.SetMeta(metaChatMarks, string(text))
	}
}

// markItems shows on the messages what the owner did with them.
func (l *Live) markItems(items []model.ChatItem) {
	marks := l.chatMarks()
	l.mu.Lock()
	drafting := l.drafting
	for i := range items {
		c := &items[i]
		if m, ok := marks[c.ID]; ok {
			c.HiddenAt, c.Reply, c.RepliedAt, c.Reaction, c.ReactedAt, c.Draft, c.Task = m.Hidden, m.Reply, m.RepliedAt, m.Reaction, m.ReactedAt, m.Draft, m.Task
			if m.Reaction != "" { // the app's reaction is the newest word: 👀 looks, another one answers
				c.Looking = model.LookingEmoji(m.Reaction)
			}
		}
		// messages in a row taken into one: one of them put away is that one put away,
		// until a newer message comes (rules compares the time)
		for _, older := range c.Merged {
			if m, ok := marks[older]; ok && m.Hidden != nil && (c.HiddenAt == nil || m.Hidden.After(*c.HiddenAt)) {
				c.HiddenAt = m.Hidden
			}
		}
		c.Drafting = drafting[c.ID]
	}
	l.mu.Unlock()
}

// heardChat is what the last good read of the chat kept.
func (l *Live) heardChat() heard {
	var h heard
	if s := l.fed(feedChat); len(s.Data) > 0 {
		_ = json.Unmarshal(s.Data, &h)
	}
	return h
}

// chatMessage finds a message of the last read, with its thread.
func (l *Live) chatMessage(id string) (model.ChatItem, string, bool) {
	h := l.heardChat()
	for _, c := range h.Items {
		if c.ID == id {
			return c, h.Threads[id], true
		}
	}
	return model.ChatItem{}, "", false
}

func (l *Live) hideChat(id string, hide bool) error {
	c, _, ok := l.chatMessage(id)
	if !ok && hide {
		return refuse(chatGone)
	}
	now := l.o.Now().UTC()
	// messages in a row taken into one are put away, and back, together
	for _, one := range append([]string{id}, c.Merged...) {
		l.markChat(one, func(m *chatMark) {
			m.Hidden = nil
			if hide {
				m.Hidden = &now
			}
		})
	}
	return nil
}

// --- through the connector ---

// chatTools are the agent's tools that send a message, add a reaction and
// remove one in the team chat, by their names; empty where it has none.
func chatTools(tools []string) (send, react, unreact string) {
	for _, t := range tools {
		if runner.ToolKind(t) != runner.ToolChanges {
			continue
		}
		w := runner.ToolWords(t)
		has := func(words ...string) bool {
			return slices.ContainsFunc(words, func(x string) bool { return slices.Contains(w, x) })
		}
		reaction := has("reaction", "reactions", "react")
		switch {
		case unreact == "" && reaction && has("remove", "delete"):
			unreact = t
		case has("draft", "drafts", "schedule", "scheduled", "delete", "update", "edit", "remove", "canvas"):
		case send == "" && has("send", "post") && has("message", "reply"):
			send = t
		case react == "" && reaction:
			react = t
		}
	}
	return send, react, unreact
}

// chatPlace is the agent and the connectors a run in the team chat goes through.
type chatPlace struct {
	engine  agents.Engine
	program string
	use     []string // the chat's connectors that answer
	tools   []string // their tools the agent is known to have
}

// chatPlaceNow finds where the chat is reached, without asking the agent
// anything new: by the last list of its connectors and tools.
func (l *Live) chatPlaceNow(ctx context.Context) (chatPlace, error) {
	engine, _, err := l.pick("")
	if err != nil {
		return chatPlace{}, refuse("choose Claude Code or Codex first")
	}
	program, ok := engine.Program(l.o.Look)
	if !ok {
		return chatPlace{}, refuse("%s was not found on this machine", engine.Name)
	}
	p := l.connectors(ctx, engine, program, false)
	if p.err != nil {
		return chatPlace{}, refuse("%s could not list its connectors", engine.Name)
	}
	names := make([]string, 0, len(p.list))
	for _, c := range p.list {
		names = append(names, c.Name)
	}
	var use []string
	for _, n := range chatFeed.fits(names) {
		if c := p.find(n); c.Usable() {
			use = append(use, n)
		}
	}
	if len(use) == 0 {
		return chatPlace{}, refuse("the team chat is not connected in %s", engine.Name)
	}
	return chatPlace{engine: engine, program: program, use: use, tools: toolsOf(l.knownTools(engine.ID), use)}, nil
}

// chatCannot is what the buttons of the chat's messages cannot do with the
// agent as it is: send a reply or a reaction, or take a reaction off, without
// its tool, or make a task without a repository to put it in.
func (l *Live) chatCannot() []string {
	var out []string
	// While the chat's tools are not known yet, the buttons show: a press
	// says in one line what is missing, if anything turns out to be.
	if engine, _, err := l.pick(""); err == nil && l.chatToolsKnown(engine.ID) {
		send, react, unreact := chatTools(l.knownTools(engine.ID))
		if send == "" {
			out = append(out, "reply")
		}
		if react == "" {
			out = append(out, "react")
		}
		if unreact == "" {
			out = append(out, "unreact")
		}
	}
	if len(l.repositories()) == 0 {
		out = append(out, "task")
	}
	return out
}

// chatToolsKnown says whether any tool of the team chat's connectors is
// known: a run listed them since this agent's connectors were last looked at
// or earlier. Before, nothing can be said of what the chat can do.
func (l *Live) chatToolsKnown(engine string) bool {
	l.mu.Lock()
	p, looked := l.plugs[engine]
	l.mu.Unlock()
	if !looked || p.err != nil {
		return false
	}
	names := make([]string, 0, len(p.list))
	for _, c := range p.list {
		names = append(names, c.Name)
	}
	servers := map[string]bool{}
	for _, n := range chatFeed.fits(names) {
		servers[agents.ToolPrefix(n)] = true
	}
	return slices.ContainsFunc(l.knownTools(engine), func(t string) bool { return servers[runner.ToolServer(t)] })
}

// chatNotKnown is said when a reply or a reaction is asked for before the
// chat's tools are known: the next look at the chat learns them.
const chatNotKnown = "the team chat's tools are not known yet: they are learned on the next look at the chat, which starts now. Try again after it"

// errNotDone is a reply or a reaction the agent says it could not make.
var errNotDone = errors.New("not done")

// plainRules are the rules of a kind of work without what the owner gave
// the assistant to know: for reads whose answer is data for the app, where
// the summary would only cost. chatRun reads them itself when they are "".
func plainRules(kind playbook.Kind) string {
	rules, _ := playbook.Rules(kind, "")
	return rules
}

// chatRun asks the agent to do one thing in the chat and answers the JSON
// object it gave. send names the one tool that changes something it may use.
func (l *Live) chatRun(ctx context.Context, at chatPlace, kind playbook.Kind, rules string, also []string, prompt string, send []string, timeout time.Duration) ([]byte, error) {
	if rules == "" {
		var err error
		if rules, also, err = l.rulesFor(kind, ""); err != nil {
			return nil, err
		}
		rules += l.myRules(kind)
	}
	choice, _ := l.choose(at.engine.ID, playbook.Bulk, playbook.Signs{}, playbook.Choice{})
	res, err := l.o.Run(ctx, runner.Request{Engine: at.engine.ID, Program: at.program, Dir: l.o.WorkDir, Prompt: prompt, Rules: rules, Model: choice.Model, Effort: choice.Effort,
		Access: runner.ReadOnly, Also: also, Connectors: at.use, Tools: at.tools, Send: send, Timeout: timeout, Env: l.agentEnv(at.engine.ID)}, func(string) {})
	l.ran(at.engine.ID, res, err)
	switch {
	case errors.Is(err, runner.ErrSignIn):
		return nil, refuse("%s is not signed in on this machine", at.engine.Name)
	case err != nil:
		return nil, refuse("the team chat could not be reached: %v", err)
	}
	answer, err := jsonObject(res.Answer)
	if err != nil {
		return nil, errNotDone
	}
	return answer, nil
}

// sendInChat has the agent do one thing in the chat with one tool, and
// says whether it was done.
func (l *Live) sendInChat(tool, what string) error {
	ctx := context.Background()
	at, err := l.chatPlaceNow(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(at.tools, tool) {
		return refuse("the team chat's connector cannot do this")
	}
	prompt := fmt.Sprintf("%s\n\nUse only the tool %s, once. Answer with one JSON object: {\"done\": true} when it is done, {\"done\": false} when not.", what, tool)
	answer, err := l.chatRun(ctx, at, playbook.ChatSend, "", nil, prompt, []string{tool}, chatSendTimeout)
	if err != nil && !errors.Is(err, errNotDone) {
		return err
	}
	var got struct {
		Done bool `json:"done"`
	}
	if err != nil || json.Unmarshal(answer, &got) != nil || !got.Done {
		return refuse("the team chat did not take it; nothing was changed by the app")
	}
	return nil
}

func (l *Live) replyChat(a action.Action) error {
	text := strings.TrimSpace(a.Text)
	if text == "" {
		return refuse("the reply is empty")
	}
	c, thread, ok := l.chatMessage(a.ID)
	if !ok {
		return refuse(chatGone)
	}
	engine, _, err := l.pick("")
	if err != nil {
		return refuse("choose Claude Code or Codex first")
	}
	tool, _, _ := chatTools(l.knownTools(engine.ID))
	if tool == "" {
		return l.chatMissing(engine.ID, "the team chat's connector cannot send a message")
	}
	channel, ts, _ := strings.Cut(c.ID, "/")
	place := fmt.Sprintf("in the channel %s, in the thread of the message %s", channel, ts)
	if thread != "" {
		place = fmt.Sprintf("in the channel %s, in the thread %s", channel, thread)
	}
	what := fmt.Sprintf("Send this reply of the owner %s, as the owner's own message. The text, exactly, between the lines:\n---\n%s\n---", place, text)
	l.smu.Lock()
	defer l.smu.Unlock()
	if err := l.sendInChat(tool, what); err != nil {
		return err
	}
	now := l.o.Now().UTC()
	l.markChat(c.ID, func(m *chatMark) { m.Reply, m.RepliedAt, m.Draft = text, &now, "" })
	return nil
}

// emojiNames are the names the chat knows the app's reactions by.
var emojiNames = map[string]string{"👍": "thumbsup", "✅": "white_check_mark", "👀": "eyes", "🙏": "pray", "❤️": "heart"}

// reactChat puts the owner's reaction on a message. Another reaction of
// the owner's is taken off first, so the message carries one.
func (l *Live) reactChat(a action.Action) error {
	name, ok := emojiNames[a.Text]
	if !ok {
		return refuse("unknown reaction")
	}
	c, _, ok := l.chatMessage(a.ID)
	if !ok {
		return refuse(chatGone)
	}
	engine, _, err := l.pick("")
	if err != nil {
		return refuse("choose Claude Code or Codex first")
	}
	_, tool, untool := chatTools(l.knownTools(engine.ID))
	if tool == "" {
		return l.chatMissing(engine.ID, "the team chat's connector cannot add a reaction")
	}
	l.smu.Lock()
	defer l.smu.Unlock()
	old := l.chatMarks()[c.ID].Reaction
	if old == a.Text {
		return nil
	}
	if old != "" {
		if untool == "" {
			return refuse("the team chat's connector cannot remove a reaction")
		}
		if err := l.takeReaction(c.ID, old, untool); err != nil {
			return err
		}
	}
	channel, ts, _ := strings.Cut(c.ID, "/")
	if err := l.sendInChat(tool, fmt.Sprintf("Add the reaction %q (%s) to the message %s in the channel %s, as the owner.", name, a.Text, ts, channel)); err != nil {
		return err
	}
	now := l.o.Now().UTC()
	l.markChat(c.ID, func(m *chatMark) { m.Reaction, m.ReactedAt = a.Text, &now })
	return nil
}

// unreactChat takes the owner's reaction off a message.
func (l *Live) unreactChat(a action.Action) error {
	c, _, ok := l.chatMessage(a.ID)
	if !ok {
		return refuse(chatGone)
	}
	l.smu.Lock()
	defer l.smu.Unlock()
	old := l.chatMarks()[c.ID].Reaction
	if old == "" {
		return nil
	}
	engine, _, err := l.pick("")
	if err != nil {
		return refuse("choose Claude Code or Codex first")
	}
	_, _, untool := chatTools(l.knownTools(engine.ID))
	if untool == "" {
		return l.chatMissing(engine.ID, "the team chat's connector cannot remove a reaction")
	}
	return l.takeReaction(c.ID, old, untool)
}

// chatMissing is the refusal of a reply or a reaction without its tool:
// plainly missing when the chat's tools are known, and otherwise not known
// yet, with a look at the chat started to learn them.
func (l *Live) chatMissing(engine, missing string) error {
	if l.chatToolsKnown(engine) {
		return refuse("%s", missing)
	}
	l.readChat(true)
	return refuse(chatNotKnown)
}

// takeReaction removes one reaction of the owner's with the tool that
// removes, and forgets it. The caller holds smu.
func (l *Live) takeReaction(id, emoji, tool string) error {
	channel, ts, _ := strings.Cut(id, "/")
	name := emojiNames[emoji]
	if name == "" {
		name = emoji
	}
	if err := l.sendInChat(tool, fmt.Sprintf("Remove the owner's reaction %q (%s) from the message %s in the channel %s.", name, emoji, ts, channel)); err != nil {
		return err
	}
	l.markChat(id, func(m *chatMark) { m.Reaction, m.ReactedAt = "", nil })
	return nil
}

// draftChat has the assistant write a reply in the background. It reads
// the conversation and sends nothing; the owner edits the draft and sends it.
func (l *Live) draftChat(a action.Action) error {
	c, thread, ok := l.chatMessage(a.ID)
	if !ok {
		return refuse(chatGone)
	}
	at, err := l.chatPlaceNow(context.Background())
	if err != nil {
		return err
	}
	l.mu.Lock()
	if l.drafting[c.ID] {
		l.mu.Unlock()
		return refuse("the assistant is writing this reply already")
	}
	if l.drafting == nil {
		l.drafting = map[string]bool{}
	}
	l.drafting[c.ID] = true
	l.mu.Unlock()
	rules, also, err := l.rulesFor(playbook.Connector, "") // a reply in the owner's name gets what they gave the assistant to know
	if err != nil {
		l.stopDrafting(c.ID)
		return err
	}
	rules += l.learnedRules(playbook.Connector, "", true) + playbook.ChatVoice(l.learned()[chatVoiceID].Text)
	channel, ts, _ := strings.Cut(c.ID, "/")
	if thread == "" {
		thread = ts
	}
	prompt := fmt.Sprintf(`Write a reply the owner could send to %s's message %s in the channel %s (its thread is %s), through the connector %s. Read the message and its thread first; send nothing.
The owner reads the reply, changes it and sends it themselves. Write it in the language of the conversation, short, in the owner's voice: the way they write in the chat, when that is in your rules.`, c.Who, ts, channel, thread, strings.Join(at.use, ", "))
	if b := c.Before; b != nil {
		prompt += "\nJust before, the owner wrote to them: " + b.You
		if b.Them != "" {
			prompt += "; they answered: " + b.Them
		}
		prompt += ". The reply goes on from there."
	}
	if hint := strings.TrimSpace(a.Text); hint != "" {
		prompt += "\nThe owner's own words for it, to build the reply around:\n---\n" + hint + "\n---"
	}
	prompt += "\n\nAnswer with one JSON object: {\"connected\": true, \"draft\": \"the reply\"}."
	go func() {
		defer l.changed()
		defer l.stopDrafting(c.ID)
		answer, err := l.chatRun(context.Background(), at, playbook.Connector, rules, also, prompt, nil, chatTimeout)
		var got struct {
			Draft string `json:"draft"`
		}
		if err != nil || json.Unmarshal(answer, &got) != nil {
			return
		}
		if draft := cut(strings.TrimSpace(got.Draft), MaxChatDraft); draft != "" {
			l.markChat(c.ID, func(m *chatMark) { m.Draft = draft })
		}
	}()
	return nil
}

func (l *Live) stopDrafting(id string) {
	l.mu.Lock()
	delete(l.drafting, id)
	l.mu.Unlock()
}

// taskFromChat writes a task down from a message that asks for work. It
// goes into the repository the owner worked in last.
func (l *Live) taskFromChat(a action.Action) error {
	c, _, ok := l.chatMessage(a.ID)
	if !ok {
		return refuse(chatGone)
	}
	if m := l.chatMarks()[c.ID]; c.Kind != "wants_work" || m.Task != "" {
		return refuse("a task already covers this message")
	}
	where := l.newTaskRepo()
	if where == "" {
		return refuse("there is no repository to put the task in")
	}
	title := strings.TrimSpace(a.Text)
	text := title + "\n\n" + c.Who + " asked for it in " + c.Where + ": " + c.Text
	if c.Link != "" {
		text += "\n" + c.Link
	}
	now := l.o.Now().UTC()
	t, err := l.o.Store.AddTask(store.Task{Repo: where, Title: title, Text: text, Phase: phaseNew, Created: now, Updated: now})
	if err != nil {
		return refuse("the task could not be saved")
	}
	l.markChat(c.ID, func(m *chatMark) { m.Task = t.Key })
	return nil
}

// newTaskRepo is where a task made from elsewhere goes: the repository of
// the task changed last, or else the first one the app knows.
func (l *Live) newTaskRepo() string {
	repos := l.repositories()
	known := map[string]bool{}
	for _, r := range repos {
		known[r.Name] = true
	}
	tasks, _ := l.o.Store.Tasks()
	best, at := "", time.Time{}
	for _, t := range tasks {
		if known[t.Repo] && t.Updated.After(at) {
			best, at = t.Repo, t.Updated
		}
	}
	if best == "" && len(repos) > 0 {
		names := make([]string, 0, len(repos))
		for _, r := range repos {
			names = append(names, r.Name)
		}
		sort.Strings(names)
		best = names[0]
	}
	return best
}
