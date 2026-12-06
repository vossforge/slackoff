// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// This file reads, through the team chat connected inside the chosen agent,
// which messages wait for the owner: someone asks them something, someone
// answered their question, someone asks for work. The agent hands back a
// short summary and the message's ids; the app builds the link and keeps
// nothing of the message itself.
//
// A look is costly, so it is not repeated on every page: it runs when the
// last good look is older than ChatEvery, or when the owner presses refresh.
// A look that failed for a passing reason is tried again by itself, later
// each time (retryDue); one that waits for the owner waits for their refresh.

const (
	// ChatEvery is how old the last look at the chat may be before the
	// app looks again by itself.
	ChatEvery = 4 * time.Hour
	// MaxChatItems is how many waiting messages are kept. When more wait,
	// the ones kept are chosen by chatRank, not by newness.
	MaxChatItems = 30
	// chatAsks is how long a message that asks the owner something or for
	// work is shown; chatAnswers, an answer to the owner's question.
	chatAsks    = 5 * 24 * time.Hour
	chatAnswers = 2 * 24 * time.Hour
	// chatWords is how long a summary of one message may be.
	chatWords = 20
	// maxBefore is how many messages of an earlier exchange are kept.
	maxBefore = 6
	// topicGap is the pause after which a direct message or a channel,
	// outside a thread, is taken to have moved on to another subject when
	// the agent did not say where the subject starts.
	topicGap = 3 * time.Hour

	chatTimeout = 420 * time.Second
)

var chatFeed = feed{id: feedChat, what: "team chat", timeout: chatTimeout, words: []string{"slack", "chat", "teams", "mattermost"}, plug: plugSlack}

// heard is what is kept of one look at the chat.
type heard struct {
	Items []model.ChatItem `json:"items"`
	// Threads holds the thread of each message that is in one, by its id:
	// a reply goes there.
	Threads map[string]string `json:"threads,omitempty"`
	// Keys holds the tracker keys (PAY-12) a message names, by its id.
	Keys map[string][]string `json:"keys,omitempty"`
	// Pulls holds the pull requests a message links or names, by its id,
	// in the shapes pullsOf keeps.
	Pulls map[string][]string `json:"pulls,omitempty"`
	// Topics holds, for a message outside a thread, the ts where the
	// conversation turned to its subject, by its id: what is read around it
	// starts there.
	Topics map[string]string `json:"topics,omitempty"`
	// More is how many more messages waited than were kept.
	More int `json:"more,omitempty"`
}

var (
	slackDomain  = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,62})$`)
	slackChannel = regexp.MustCompile(`^[CDG][A-Z0-9]{5,20}$`)
	slackTS      = regexp.MustCompile(`^[0-9]{9,11}\.[0-9]{6}$`)
)

func chatPrompt(use []string) string {
	return fmt.Sprintf(`Find the messages in the owner's team chat that wait for the owner, through the connector %s.

Look at direct messages to the owner, messages that mention the owner, and replies in threads the owner started or wrote in, from the last 5 days; and answers to questions the owner asked, from the last 2 days.
A search for mentions does not find direct messages: list the owner's direct message conversations (ids D…) and group direct messages (ids G…, also called mpim) that had a message in the last 5 days, and read each of them one by one.
Leave out: bots and integrations, announcements, thanks, acknowledgements, messages of only emoji, a greeting with nothing else in it, messages the owner already answered, and messages the owner reacted to with anything but a looking emoji. A looking emoji (eyes 👀, eye, hourglass ⏳, hourglass_flowing_sand, mag 🔍, mag_right) means the owner is on it and still owes the answer: keep that message, and name its reactions. Never leave out a direct message for being short: a greeting with a question in it ("hi, got a minute?") waits for an answer. A link sent to the owner counts as a request to look at it; so does a pull request someone asks the owner to look at.
When one person sent several messages in a row in the same thread or direct message about the same subject after the owner last wrote there, give them as one item: the newest one's ts, "count" with how many there are, and a summary that covers all of them.
A direct message conversation without threads holds several subjects one after another: it moves to another subject where the words turn to something else, or after a pause of a few hours. Messages about different subjects are separate items, each with its own summary and its own earlier exchange, even from the same person in the same conversation.

Sort each one into a kind:
- "wants_reply": someone asks the owner something or waits for their answer;
- "answered_me": someone answered a question the owner asked;
- "wants_work": someone asks the owner to do a piece of work.

Answer with one JSON object of this shape, with at most %d items; when more wait, keep direct messages first, then the ones that waited longest, and say in "more" how many you left out:
{"connected": true,
 "more": 0,
 "team_domain": "the workspace's domain as in its links (acme for acme.slack.com)",
 "items": [{"kind": "wants_reply" or "answered_me" or "wants_work",
   "who": "the person's display name",
   "channel_id": "the channel's id exactly as the chat gives it (C…, D… or G…)",
   "channel_name": "the channel's name without #, or empty for a direct message",
   "ts": "the message's ts exactly as the chat gives it",
   "thread_ts": "the ts of the thread's first message, or empty",
   "topic_ts": "outside a thread: the ts of the first message about this message's subject, where the conversation turned to it from another subject or after a long pause (this message's own ts when it starts the subject); empty in a thread",
   "owner_last_ts": "the ts of the owner's own newest message in the same thread (for a message outside a thread: in its replies, or in the direct message conversation), or empty when the owner wrote none",
   "owner_reactions": ["the name of each emoji the owner put on this message, like eyes or white_check_mark; none when the owner put none"],
   "keys": ["each tracker issue key the message names, like PAY-12, or none"],
   "pulls": ["each pull or merge request the message links or names: its address as in the message (https://github.com/acme/shop/pull/12), or acme/shop#12 when it names one by number and the repository is clear, or #12 when only the number is; or none"],
   "summary": "what they want from the owner, in your own words, %d words at most",
   "count": how many messages in a row of the person this item stands for, 1 when one,
   "before": the exchange just before this message about the same subject, read from the same thread, or from the same direct message or channel since topic_ts: {"you": "what the owner last wrote to this person there about it before the message, in your own words, %d words at most", "you_ts": "the ts of that message of the owner's", "you_asked": true when that was a question, "them": "what the person answered to it before this message, in your own words, or empty", "thread": [{"ts": "the message's ts", "mine": true for the owner's own message, "who": "the writer's display name", "text": "in your own words, %d words at most"}, at most %d of the last messages about this subject before this one, oldest first]}; or null when the owner wrote nothing to this person about this subject there before. Never give an earlier exchange about another subject as the one before.}]}
Read the earlier exchange from what you already read for these messages; do not look for more.`, strings.Join(use, ", "), MaxChatItems, chatWords, chatWords, chatWords, maxBefore)
}

// keepHeard checks the chat's answer and keeps what may be kept: no
// message older than its kind may wait (chatAge), whatever the agent sent.
func keepHeard(now time.Time) func(answer []byte, _ json.RawMessage) (json.RawMessage, error) {
	return func(answer []byte, _ json.RawMessage) (json.RawMessage, error) { return keepHeardAt(now, answer) }
}

func keepHeardAt(now time.Time, answer []byte) (json.RawMessage, error) {
	var got struct {
		Domain string `json:"team_domain"`
		More   int    `json:"more"`
		Items  []struct {
			Kind, Who, Summary string
			Channel            string   `json:"channel_id"`
			ChannelName        string   `json:"channel_name"`
			TS                 string   `json:"ts"`
			Thread             string   `json:"thread_ts"`
			Topic              string   `json:"topic_ts"`
			OwnerLast          string   `json:"owner_last_ts"`
			OwnerReacted       bool     `json:"owner_reacted"` // the older shape: a reaction, which one not said
			OwnerReactions     []string `json:"owner_reactions"`
			Count              int      `json:"count"`
			Keys               []string
			Pulls              []string
			Before             *struct {
				You    string `json:"you"`
				YouTS  string `json:"you_ts"`
				Asked  bool   `json:"you_asked"`
				Them   string `json:"them"`
				Thread []struct {
					TS   string `json:"ts"`
					Mine bool   `json:"mine"`
					Who  string `json:"who"`
					Text string `json:"text"`
				} `json:"thread"`
			} `json:"before"`
		} `json:"items"`
	}
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(answer, &got); err != nil || json.Unmarshal(answer, &shape) != nil {
		return nil, errors.New("the answer is not in the agreed shape")
	}
	// No items, or null, is a chat where nothing waits, when the answer
	// says the chat was reached; an object without either is no answer.
	if _, said := shape["connected"]; got.Items == nil && !said {
		if _, listed := shape["items"]; !listed {
			return nil, errors.New("the answer is not in the agreed shape")
		}
	}
	domain := strings.ToLower(strings.TrimSpace(got.Domain))
	if !slackDomain.MatchString(domain) {
		domain = "" // no links then, but the messages are still shown
	}
	h := heard{Items: []model.ChatItem{}, Threads: map[string]string{}, Topics: map[string]string{}, Keys: map[string][]string{}, Pulls: map[string][]string{}}
	seen := map[string]bool{}
	for _, i := range got.Items {
		ch, ts, thread := strings.TrimSpace(i.Channel), strings.TrimSpace(i.TS), strings.TrimSpace(i.Thread)
		kind := strings.TrimSpace(i.Kind)
		if !slackChannel.MatchString(ch) || !slackTS.MatchString(ts) || (thread != "" && !slackTS.MatchString(thread)) {
			continue
		}
		if kind != "wants_reply" && kind != "answered_me" && kind != "wants_work" {
			continue
		}
		looking, reacted := ownerReactions(i.OwnerReactions, i.OwnerReacted)
		if last := strings.TrimSpace(i.OwnerLast); reacted || (slackTS.MatchString(last) && tsAfter(last, ts)) {
			continue // the owner answered it already, whatever the agent thought
		}
		id := ch + "/" + ts
		text := words(oneLine(i.Summary, 400), chatWords)
		if seen[id] || text == "" || tooOld(kind, tsTime(ts), now) {
			continue
		}
		seen[id] = true
		item := model.ChatItem{ID: id, Kind: kind, Who: oneLine(i.Who, 60), Where: where(ch, i.ChannelName), Time: tsTime(ts), Text: text, Looking: looking}
		if i.Count > 1 {
			item.Count = min(i.Count, 99)
		}
		if domain != "" {
			item.Link = slackLink(domain, ch, ts, thread)
		}
		topic := strings.TrimSpace(i.Topic)
		if thread != "" || !slackTS.MatchString(topic) || tsAfter(topic, ts) {
			topic = ""
		}
		// outside a thread the earlier exchange counts only when it is about
		// this message's subject: from where the subject starts, or, when the
		// agent did not say, not long before
		inTopic := func(at string) bool {
			at = strings.TrimSpace(at)
			return thread != "" || slackTS.MatchString(at) && !tsAfter(at, ts) && sameTopic(ts, topic, at)
		}
		if b := i.Before; b != nil && inTopic(b.YouTS) {
			if you := words(oneLine(b.You, 400), chatWords); you != "" {
				before := &model.ChatBefore{You: you, Asked: b.Asked, Them: words(oneLine(b.Them, 400), chatWords)}
				for _, l := range b.Thread {
					if t := words(oneLine(l.Text, 400), chatWords); t != "" && inTopic(l.TS) {
						line := model.ChatLine{Mine: l.Mine, Text: t}
						if !l.Mine {
							line.Who = oneLine(l.Who, 60)
						}
						before.Thread = append(before.Thread, line)
					}
				}
				if len(before.Thread) > maxBefore {
					before.Thread = before.Thread[len(before.Thread)-maxBefore:]
				}
				item.Before = before
			}
		}
		h.Items = append(h.Items, item)
		if thread != "" {
			h.Threads[id] = thread
		}
		if topic != "" {
			h.Topics[id] = topic
		}
		if keys := keysOf(i.Keys, text); len(keys) > 0 {
			h.Keys[id] = keys
		}
		if pulls := pullsOf(i.Pulls); len(pulls) > 0 {
			h.Pulls[id] = pulls
		}
	}
	mergeRuns(&h)
	rankChat(h.Items)
	h.More = min(max(got.More, 0), 999)
	if len(h.Items) > MaxChatItems {
		// past the cap, direct messages are kept first: they are the ones meant for the owner alone
		sort.SliceStable(h.Items, func(a, b int) bool { return directChat(h.Items[a].ID) && !directChat(h.Items[b].ID) })
		for _, c := range h.Items[MaxChatItems:] {
			delete(h.Threads, c.ID)
			delete(h.Topics, c.ID)
			delete(h.Keys, c.ID)
			delete(h.Pulls, c.ID)
		}
		h.More += len(h.Items) - MaxChatItems
		h.Items = h.Items[:MaxChatItems]
		rankChat(h.Items)
	}
	return json.Marshal(h)
}

// ownerReactions reads the owner's reactions on a message: looking when
// they are all of the "I am on it" kind (👀, ⏳), so the message still
// waits; reacted when any other one answers it. A reaction the agent did
// not name (the older owner_reacted) answers, as it always did.
func ownerReactions(names []string, any bool) (looking, reacted bool) {
	for _, n := range names {
		if strings.TrimSpace(n) == "" {
			continue
		}
		if !model.LookingEmoji(n) {
			return false, true
		}
		looking = true
	}
	return looking, any && !looking
}

// directChat says whether a message is in a direct message or a group direct
// message, by its id (channel/ts).
func directChat(id string) bool { return strings.HasPrefix(id, "D") || strings.HasPrefix(id, "G") }

// mergeRuns makes one message of several in a row from one person in the
// same thread, or in the same direct message outside a thread about the
// same subject (sameTopic): they all
// came after the owner last wrote there (keepHeardAt left out the answered
// ones), so one answer meets them all. The newest gives the id, the link
// and the place a reply or a reaction goes; the summary covers them all,
// the earlier exchange is the one before the first, and Merged names the
// older ones, so putting it away puts them all away.
func mergeRuns(h *heard) {
	groups := map[string][]int{}
	var order []string
	for i, c := range h.Items {
		ch, _, _ := strings.Cut(c.ID, "/")
		thread := h.Threads[c.ID]
		if thread == "" && !directChat(c.ID) {
			continue // a channel's own messages are not one conversation with the owner
		}
		key := strings.ToLower(c.Who) + "|" + ch + "|" + thread
		if groups[key] == nil {
			order = append(order, key)
		}
		groups[key] = append(groups[key], i)
	}
	tsOf := func(i int) string { _, ts, _ := strings.Cut(h.Items[i].ID, "/"); return ts }
	var runs [][]int
	for _, key := range order {
		run := groups[key]
		sort.SliceStable(run, func(a, b int) bool { return tsAfter(tsOf(run[b]), tsOf(run[a])) })
		// outside a thread, a direct message moves from subject to subject:
		// each subject's messages are their own
		from := 0
		for k := 1; k <= len(run); k++ {
			if k == len(run) || h.Threads[h.Items[run[k]].ID] == "" && !sameRun(h, tsOf(run[k-1]), run[k-1], tsOf(run[k]), run[k]) {
				runs = append(runs, run[from:k])
				from = k
			}
		}
	}
	gone := map[int]bool{}
	for _, run := range runs {
		if len(run) < 2 {
			continue
		}
		newest := run[len(run)-1]
		m := h.Items[newest]
		topic := h.Topics[h.Items[run[0]].ID]
		var texts []string
		count := 0
		for _, i := range run {
			c := h.Items[i]
			texts = append(texts, c.Text)
			count += max(c.Count, 1)
			if chatKindRank[c.Kind] < chatKindRank[m.Kind] {
				m.Kind = c.Kind
			}
			if i == newest {
				continue
			}
			m.Merged = append(m.Merged, c.ID)
			m.Merged = append(m.Merged, c.Merged...)
			for _, k := range h.Keys[c.ID] {
				if !slices.Contains(h.Keys[m.ID], k) {
					h.Keys[m.ID] = append(h.Keys[m.ID], k)
				}
			}
			for _, p := range h.Pulls[c.ID] {
				if !slices.Contains(h.Pulls[m.ID], p) {
					h.Pulls[m.ID] = append(h.Pulls[m.ID], p)
				}
			}
			delete(h.Threads, c.ID)
			delete(h.Topics, c.ID)
			delete(h.Keys, c.ID)
			delete(h.Pulls, c.ID)
			gone[i] = true
		}
		m.Text = words(strings.Join(texts, "; "), 2*chatWords)
		m.Count = min(count, 99)
		if first := h.Items[run[0]]; first.Before != nil {
			m.Before = first.Before
		}
		if topic != "" {
			h.Topics[m.ID] = topic
		}
		h.Items[newest] = m
	}
	kept := h.Items[:0]
	for i, c := range h.Items {
		if !gone[i] {
			kept = append(kept, c)
		}
	}
	h.Items = kept
}

// chatAge is how long a message of a kind is shown.
func chatAge(kind string) time.Duration {
	if kind == "answered_me" {
		return chatAnswers
	}
	return chatAsks
}

// tooOld says whether a message no longer waits for the owner by its age.
// sameTopic says whether an earlier message (at) of a conversation outside
// a thread is about the same subject as the message ts: from topic on, where
// the agent said the subject starts, or, when it did not, at most topicGap
// before it.
func sameTopic(ts, topic, at string) bool {
	if topic != "" {
		return !tsAfter(topic, at)
	}
	return tsTime(ts).Sub(tsTime(at)) <= topicGap
}

// sameRun says whether two messages in a row of one person in a direct
// message, a older than b, are about the same subject: the subject the agent
// gave each, or, when it gave none, no long pause between them.
func sameRun(h *heard, aTS string, a int, bTS string, b int) bool {
	ta, tb := h.Topics[h.Items[a].ID], h.Topics[h.Items[b].ID]
	if ta != "" && tb != "" {
		return ta == tb
	}
	return sameTopic(bTS, tb, aTS)
}

func tooOld(kind string, at, now time.Time) bool { return at.Before(now.Add(-chatAge(kind))) }

// chatRank orders waiting messages by what they want of the owner (a
// question first, then work, then an answer to read) and, within a kind,
// the one that waited longest first: a cap then drops the newest, which the
// next look finds again, and never the one somebody waits on for days.
func rankChat(items []model.ChatItem) {
	sort.SliceStable(items, func(a, b int) bool {
		if ra, rb := chatKindRank[items[a].Kind], chatKindRank[items[b].Kind]; ra != rb {
			return ra < rb
		}
		return items[a].Time.Before(items[b].Time)
	})
}

// chatKindRank orders the kinds by what they want of the owner.
var chatKindRank = map[string]int{"wants_reply": 0, "wants_work": 1, "answered_me": 2}

// where names a channel for the owner.
func where(channel, name string) string {
	name = strings.TrimPrefix(strings.TrimSpace(name), "#")
	switch {
	case strings.HasPrefix(channel, "D"):
		return "direct message"
	case name != "" && !strings.ContainsAny(name, " \t\n/:"):
		return "#" + cut(name, 80)
	}
	return "a channel"
}

// words keeps the first n words of a text.
func words(text string, n int) string {
	f := strings.Fields(text)
	if len(f) > n {
		return strings.Join(f[:n], " ") + "…"
	}
	return strings.Join(f, " ")
}

// tsTime is the moment in a Slack ts ("1772366400.000100").
func tsTime(ts string) time.Time {
	sec, _, _ := strings.Cut(ts, ".")
	n, _ := strconv.ParseInt(sec, 10, 64)
	return time.Unix(n, 0).UTC()
}

// tsAfter says whether one Slack ts is later than another. Both have the
// shape slackTS checks: seconds, a dot, six digits.
func tsAfter(a, b string) bool {
	as, af, _ := strings.Cut(a, ".")
	bs, bf, _ := strings.Cut(b, ".")
	if len(as) != len(bs) {
		return len(as) > len(bs)
	}
	return as+af > bs+bf
}

// slackLink is the address of a message, built from its ids alone.
func slackLink(domain, channel, ts, thread string) string {
	link := "https://" + domain + ".slack.com/archives/" + channel + "/p" + strings.Replace(ts, ".", "", 1)
	if thread != "" && thread != ts {
		link += "?thread_ts=" + thread + "&cid=" + channel
	}
	return link
}

// chatDue says whether the app looks at the chat by itself: never looked,
// the last good look is old, or a failed one is due to be tried again.
func chatDue(s fed, now time.Time) bool {
	switch {
	case s.Tried == nil:
		return true
	case s.Failed:
		return retryDue(s, now, ChatEvery)
	}
	return !s.Missing && olderThan(s.At, now, ChatEvery)
}

// chatFacts shows the messages that wait for the owner, and looks again
// when it is time.
func (l *Live) chatFacts(f *model.Facts, in *Inputs, engineReady bool) {
	s := l.fed(feedChat)
	if last, ok := l.idle(feedChat); engineReady && ok && chatDue(last, l.o.Now().UTC()) {
		l.readChat(false)
	}
	f.Chat.Looking = l.feeding(feedChat)
	f.Chat.LookedAt = s.At
	in.ChatNote, in.ChatRead = feedNote(s, chatFeed, in.Engine), s.At != nil
	if in.ChatNote.Text != "" {
		f.Chat.Error, f.Chat.Note = in.ChatNote.Text, &in.ChatNote
	}
	var h heard
	if len(s.Data) > 0 && json.Unmarshal(s.Data, &h) == nil && h.Items != nil {
		now := l.o.Now().UTC()
		f.Chat.Items = slices.DeleteFunc(h.Items, func(c model.ChatItem) bool { return tooOld(c.Kind, c.Time, now) }) // kept ones expire too
		rankChat(f.Chat.Items)
		l.markItems(f.Chat.Items)
		f.Chat.Cannot = l.chatCannot()
		f.Chat.More = h.More
		in.ChatKeys, in.ChatPulls = h.Keys, h.Pulls
	}
}

// readChat looks at the chat in the background.
func (l *Live) readChat(fresh bool) {
	l.readFeed(chatFeed, feedRead{prompt: chatPrompt, keep: keepHeard(l.o.Now().UTC())}, fresh)
}
