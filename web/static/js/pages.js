// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The pages: Home, My pull requests, Projects, Assistant, Errors, and the test data's tabs of Settings.
import { h, ago, span, day, link, md, icon } from "./dom.js";
import { knowledgeFold, size } from "./knowing.js";
import { learned } from "./learning.js";
import { state, act, changed, prefs, notice, person, task, pr, prView, taskView, prsOf, byId, followConversation, loadNote, loadChat, signOut, isOwn, newest } from "./store.js";
import { turnLine, turnMark, section, part, empty, fold, why, box, input, taken, radios, setting, stageIcon, source, refreshButton, refreshing, themeSwitch, prRow, prName, prTag, mergeControl, conflictControl, reviewersLine, checksLine, chat, chatTools, branches, outLink, reviewHref, replyBox, replyButton, closeReply, popup, writeDocument, documentOpen, withPicker, picked, isSend, sendKeys, TURN, choice, arrows, docRow, keyLink, taskPulls, asksShort, readingNow, readingMark, byTicket, ticketGroup, alsoFor, closedRow, reposNote } from "./parts.js";
import { openOwnData, openTour } from "./setup.js";
import { teamSettings } from "./team.js";
import { pickParts } from "./pick.js";

const go = (href, label, cls = "") => h("a", { class: "button " + cls, href }, label);
/** The way into a thing, as an arrow: the card says in words what it is, the arrow says on hover where it leads. */
const way = (href, label) => h("a", { class: "open-link", href, title: label, "aria-label": label }, icon("arrow"));
const changesOf = (id, thread) => "#/changes/" + encodeURIComponent(id) + (thread ? "?thread=" + encodeURIComponent(thread) : "");

// --- Home ---

// One thing that waits: what it is in words first, then the thing itself, then its buttons.
function card(kind, what, facts, ...body) {
  return h("article", { class: "row-item" }, typeof kind === "string" ? source(kind) : kind, h("div", { class: "grow" },
    h("div", { class: "meta" }, h("strong", { class: "what" }, what), facts), body));
}

/** A card that is read and acted on elsewhere: its arrow leads there. */
function leading(el, href, label) {
  el.append(way(href, label));
  return el;
}

const REACTIONS = ["👍", "✅", "👀", "🙏", "❤️"]; // the same list the server accepts
// 👀 or ⏳ on a message: the owner is on it and still owes the answer, so the card stays, quietly marked
export const LOOKING = "You're looking 👀";
const reacting = new Map(); // message -> the emoji on its way ("" while one is taken off)
/** A pull request's short name from its address: lantern/web#392. */
const prRef = (href) => { const m = /^https:\/\/[^/]+\/(.+?)\/(?:pull|-\/merge_requests)\/(\d+)/.exec(href); return m ? m[1] + "#" + m[2] : "Pull request"; };
const CHAT_KIND = { answered_me: " answered you", wants_work: " asks for work no task covers" };

function chatCard(c) {
  const s = state.snap;
  const ownPR = c.pr && pr(c.pr);
  const thread = c.prThread && byId(s.reviewerThreads, c.prThread);
  const key = "chat-reply:" + c.id, taskKey = "chat-task:" + c.id;
  const demo = s.app.mode === "demo";
  const sent = demo ? "With the test data nothing is really sent" : "Your reply is sent";
  const cannot = s.chat?.cannot || []; // what the app cannot do with these messages: its button is not shown
  const wantsWork = c.kind === "wants_work" && !c.task && !cannot.includes("task");
  const canReply = !cannot.includes("reply");
  // A reaction the connector cannot take off stays: no Remove, and no picker once one is on, since another would replace it.
  const canUnreact = !cannot.includes("unreact"), canReact = !cannot.includes("react") && (canUnreact || !c.reaction);
  const makeTask = async () => {
    const title = (state.drafts[taskKey] ?? c.taskTitle ?? "").trim();
    if (title && await act({ type: "chat.task", id: c.id, text: title }, demo ? "The task is created in the test data" : "The task is created")) closeReply(taskKey);
  };
  // The magic button: the assistant writes the reply into the box (around the owner's words, if there are some); the owner edits and sends.
  const wantKey = key + ":want";
  const draft = () => { state.open[key] = true; state.open[wantKey] = true; act({ type: "chat.draft", id: c.id, text: (state.drafts[key] || "").trim() }); };
  if (state.open[wantKey] && c.draft && !c.drafting) { state.drafts[key] = c.draft; delete state.open[wantKey]; }
  const magic = () => h("button", { class: "icon-button round magic" + (c.drafting ? " spinning" : ""), disabled: !!c.drafting, title: c.drafting ? "The assistant is writing the reply…" : "The assistant writes the reply; you read it, change it and send it", "aria-label": "Reply with the assistant's help", onclick: draft }, icon("spark"));
  // A reaction goes through the assistant and takes seconds: the button shows the emoji dimmed until it is on the message.
  // The current one, pressed again or with Remove, comes off; another one takes its place.
  const busy = reacting.get(c.id);
  const reactWith = async (r) => {
    state.open.popup = null;
    reacting.set(c.id, r);
    changed();
    await act(r ? { type: "chat.react", id: c.id, text: r } : { type: "chat.unreact", id: c.id });
    reacting.delete(c.id);
    changed();
  };
  const react = popup("react:" + c.id, { class: "icon-button round" + (busy !== undefined ? " pending" : ""), disabled: busy !== undefined, "aria-busy": busy !== undefined ? "true" : null,
    title: busy !== undefined ? "Sending…" : c.reaction ? "Change or remove your reaction" : "Put a reaction on the message", "aria-label": "React to the message" },
  busy !== undefined ? busy || c.reaction || "☺" : c.reaction || "☺",
  () => h("div", { class: "reactions" }, REACTIONS.map((r) => r === c.reaction && canUnreact
    ? h("button", { class: "reaction chosen", "aria-pressed": "true", "aria-label": "Remove " + r, onclick: () => reactWith("") }, r)
    : h("button", { class: "reaction", "aria-label": "React with " + r, onclick: () => reactWith(r) }, r)),
  c.reaction && canUnreact ? h("button", { class: "subtle", onclick: () => reactWith("") }, "Remove") : null));
  const hide = async () => { // put away: nothing is needed, or it is dealt with elsewhere; a new message brings the card back
    if (await act({ type: "chat.hide", id: c.id })) notice("Hidden. It comes back if " + c.who.split(" ")[0] + " writes again", "info", { label: "Undo", run: () => act({ type: "chat.unhide", id: c.id }) });
  };
  // the pull request someone asks the owner to look at, on the code host (the owner's own opens in the app, below),
  // and the ticket it is for: one quiet mark when it is the owner's, nothing more when it is someone else's
  const ticket = c.ticket ? h("span", {}, c.ticketMine && task(c.ticket) ? h("a", { href: "#/task/" + c.ticket }, c.ticket) : link(c.ticketLink, c.ticket, { title: "Open the ticket" }),
    c.ticketMine ? h("span", { title: "Assigned to you" }, ", yours") : null) : null;
  const facts = [h("span", {}, c.where), h("span", {}, ago(c.time)), c.count > 1 ? h("span", {}, c.count + " messages") : null,
    ticket || (c.task ? h("a", { href: "#/task/" + c.task }, c.task) : null),
    c.prLink && !ownPR ? link(c.prLink, prRef(c.prLink), { title: "Open the pull request" }) : null];
  return card("chat", c.who + (CHAT_KIND[c.kind] || " wrote to you"), facts,
    h("button", { class: "hide-card", title: "Hide: nothing is needed here", "aria-label": "Hide this message", onclick: hide }, "×"),
    // the person's own words say what there is to answer; the summary stands in when they are not known.
    // The message is also the way to the original: a click opens it in the chat.
    link(c.link, c.quote ? h("blockquote", {}, c.quote) : h("p", {}, c.text), { class: "message-link", title: "Open in the chat" }),
    before(c),
    conversation(c),
    c.reply ? h("p", { class: "muted" }, "You replied: " + c.reply) : null,
    c.looking ? h("p", { class: "muted" }, LOOKING) : c.reaction ? h("p", { class: "muted" }, "You reacted " + c.reaction) : null,
    state.open[key] ? replyBox(key, {
      placeholder: "Your reply to " + c.who.split(" ")[0], label: "Send", note: `Goes to ${c.where} as your own message.`,
      onSend: (text) => act({ type: "chat.reply", id: c.id, text }, sent), extra: magic(),
    }) : state.open[taskKey] ? h("div", { class: "reply-box" },
      input(taskKey, { value: c.taskTitle || "", "aria-label": "Title of the new task", placeholder: "Title of the new task", autofocus: true,
        onkeydown: (e) => { if (e.key === "Enter" && !e.isComposing) makeTask(); else if (e.key === "Escape") closeReply(taskKey); } }, "input"),
      h("div", { class: "row" }, h("button", { class: "primary", onclick: makeTask }, "Create the task"), h("button", { onclick: () => closeReply(taskKey) }, "Cancel"),
        h("span", { class: "muted small" }, demo ? "A new task in your tracker, with this message as its description." : "A new task, with this message as its description.")))
      : h("div", { class: "row" },
        wantsWork ? h("button", { class: "primary", onclick: () => { state.open[taskKey] = true; changed(); } }, "Create a task") : null,
        canReply ? replyButton(key, c.reply ? "Reply again" : "Reply", c.kind === "wants_reply" ? "button" : "quiet") : null,
        canReply ? magic() : null, canReact ? react : null,
        // the card holds the person's words alone; the pull request they are about opens beside them,
        // at the place of the review the message belongs to when that is known
        ownPR ? h("a", { class: "button icon-button round", href: changesOf(ownPR.id, thread && thread.id), title: "Open the pull request", "aria-label": "Open the pull request" }, icon("pr")) : null));
}

/**
 * The message as written and the messages around it: its thread, or the
 * latest of its conversation. Read from the chat when the fold is opened and
 * shown as plain text; the owner's own are marked, the message itself stands out.
 */
export function conversation(c) {
  return fold("chat-context:" + c.id, "The conversation", () => {
    const got = state.chats[c.id];
    if (!got) { loadChat(c.id); return h("p", { class: "muted small" }, "Reading…"); }
    if (got.reading) return h("p", { class: "muted small" }, "Reading…");
    if (got.error) return h("p", { class: "muted small" }, "Could not read the conversation. ",
      h("button", { class: "subtle", onclick: () => { loadChat(c.id, true); changed(); } }, "Try again"));
    return h("div", { class: "chat-context" }, got.messages.map((m) =>
      h("div", { class: "chat-line" + (m.mine ? " mine" : "") + (m.this ? " this" : "") },
        h("p", { class: "muted small" }, h("strong", {}, m.mine ? "You" : m.who), " · ", ago(m.time)),
        h("p", { class: "chat-text" }, m.text))));
  }, "muted small before");
}

/** What was said with the person just before the message: one quiet line, the thread behind it. Nothing when nothing was. */
export function beforeLine(b) {
  if (!b?.you) return "";
  return (b.asked ? "You asked: " : "You wrote: ") + b.you + (b.them ? " · They answered: " + b.them : "");
}
function before(c) {
  const line = beforeLine(c.before);
  if (!line) return null;
  const thread = c.before.thread || [];
  if (thread.length < 2) return h("p", { class: "muted small before" }, line);
  return fold("before:" + c.id, line, () => h("div", { class: "before-thread" },
    thread.map((l) => h("p", { class: "muted small" }, h("strong", {}, l.mine ? "You" : (l.who || c.who).split(" ")[0]), ": ", l.text))), "muted small before");
}

/**
 * Someone the owner waits for: who, about what, and a way to remind them in one's own words.
 * `w` = { who (as the data names them), name, about, meta, href, reminded }.
 */
function waitRow(project, w) {
  const key = `remind:${project}:${w.who}:${w.about}`, first = w.name.split(" ")[0];
  const demo = state.snap.app.mode === "demo";
  if (state.open[key]) {
    return h("div", { class: "line-item" }, h("p", {}, h("strong", {}, w.name), ": ", w.about),
      replyBox(key, { placeholder: "Your reminder to " + first, label: "Send the reminder", note: `Goes to ${first} as your own message.`,
        onSend: (text) => act({ type: "remind", scope: project, id: w.who, about: w.about, text }, demo ? "With the test data nothing is really sent" : "The reminder is sent") }));
  }
  const open = () => { state.drafts[key] ??= `Hi ${first}, a reminder: ${w.about}. Is there any news?`; state.open[key] = true; changed(); };
  return h("p", { class: "line-item go-row" },
    h(w.href ? "a" : "span", { class: "grow", href: w.href || null }, h("strong", {}, w.name), ": ", w.about),
    h("span", { class: "muted small" }, w.reminded ? "reminded " + ago(w.reminded) : w.meta),
    h("button", { class: "quiet with-icon", onclick: open }, icon("reply"), w.reminded ? "Remind again" : "Remind"));
}

function questionCard(q) {
  const key = "answer:" + q.id;
  const old = Date.now() - new Date(q.asked) > 86400000;
  const answer = (a) => act({ type: "question.answer", id: q.id, answer: a });
  return card("spark", "A question", [h("a", { href: "#/task/" + q.task }, q.task), old ? h("span", {}, "open for " + span(q.asked)) : null],
    h("p", { class: "title" }, q.text),
    q.recommendation ? fold("why:" + q.id, `The assistant suggests: ${q.recommendation}`, () => h("p", { class: "muted" }, q.reasoning)) : null,
    h("div", { class: "row" },
      h("button", { class: q.recommendation === "yes" ? "primary" : "", onclick: () => answer("yes") }, "Yes"),
      h("button", { class: q.recommendation === "no" ? "primary" : "", onclick: () => answer("no") }, "No"),
      h("button", { class: "quiet", "aria-expanded": String(!!state.open[key]), onclick: () => { state.open[key] = !state.open[key]; changed(); } }, "Another answer")),
    state.open[key] ? h("div", { class: "row" },
      input(key, { "aria-label": "Your answer", placeholder: "Your answer", autofocus: true, onkeydown: (e) => { if (e.key === "Enter" && !e.isComposing) { const a = taken(key); if (a) answer(a); } } }, "input"),
      h("button", { class: "primary", onclick: () => { const a = taken(key); if (a) answer(a); } }, "Send"),
      h("button", { class: "quiet", onclick: () => act({ type: "question.snooze", id: q.id, days: 1 }) }, "Ask me tomorrow")) : null);
}

function approvalCard(key) {
  const t = task(key), first = prsOf(key).find((p) => p.state === "ready");
  const el = card("spark", "Ready for your review", keyLink(key, true),
    first ? h("a", { class: "title", href: changesOf(first.id) }, t.title) : h("p", { class: "title" }, t.title), checksLine(t));
  return first ? leading(el, changesOf(first.id), "See the changes") : el;
}

/** A plan the assistant wrote and builds only on the owner's yes. The yes is given on the task's page, where the whole plan is. */
function planCard(key) {
  const t = task(key), steps = (t.plan || "").split("\n").filter((l) => l.trim());
  return leading(card("spark", "A plan to approve", keyLink(key, true),
    h("a", { class: "title", href: "#/task/" + key }, t.title),
    steps.length ? h("p", { class: "muted one-line" }, steps.length === 1 ? "" : `${steps.length} steps, first: `, steps[0].replace(/^\s*\d+[.)]\s*/, "")) : null),
  "#/task/" + key, "Read the plan");
}

function messageCard(m) {
  const chat = m.channel === "chat";
  return card(chat ? "chat" : "pr", "A message for " + person(m.person),
    [h("span", {}, chat ? "to send in the chat" : "to send on the code host"), h("a", { href: "#/task/" + m.task }, m.task)],
    h("blockquote", {}, m.text),
    h("div", { class: "row" },
      h("button", { onclick: () => navigator.clipboard.writeText(m.text).then(() => notice("Copied"), () => notice("Could not copy; select the text instead", "error")) }, "Copy"),
      h("button", { class: "primary", onclick: () => act({ type: "message.sent", id: m.id }) }, "I sent it")));
}

function reviewCard(r) {
  const to = reviewHref(r);
  return leading(card(source("pr", r.host), person(r.author) + " asks for your review", [(r.tickets || []).map((k) => keyLink(k)), prTag(r), h("span", {}, ago(r.time))],
    h("a", { class: "title", href: to }, r.title), h("p", { class: "muted" }, r.explanation)),
  to, "Open the review");
}

// One card for a pull request, however many comments wait on it.
function repliesCard(p, threads) {
  const n = threads.length, first = changesOf(p.id, threads[0].id);
  return leading(card(source("pr", p.host), "Needs your reply", [prTag(p), h("span", {}, n === 1 ? "1 comment from a reviewer" : `${n} comments from reviewers`), h("span", {}, n === 1 ? "a reply is drafted" : "replies are drafted")],
    h("a", { class: "title", href: first }, p.title),
    threads.slice(0, 2).map((th) => h("p", { class: "one-line" }, h("strong", {}, person(th.person)), ": ", th.text)),
    n > 2 ? h("p", { class: "muted small" }, `and ${n - 2} more ${n - 2 === 1 ? "comment" : "comments"}`) : null),
  first, n === 1 ? "Open the reply" : "Open the replies");
}

// A pull request that cannot go on as it is: failing checks or a conflict.
function problemCard(p, threads) {
  const failed = (p.ci?.checks || []).filter((c) => c.state === "fail"), fix = conflictControl(p);
  const el = card(source("pr", p.host), prView(p.id).text, [taskLink(p), prTag(p)],
    h("a", { class: "title", href: changesOf(p.id) }, p.title),
    failed.length ? h("p", { class: "muted" }, "Failed: ", failed.map((c, i) => [i ? ", " : "", link(c.link, c.name)])) : null,
    threads ? h("p", { class: "muted" }, threads.length === 1 ? "1 comment from a reviewer also waits for your reply." : `${threads.length} comments from reviewers also wait for your reply.`) : null,
    fix ? h("div", { class: "row" }, fix) : null);
  el.classList.add("problem");
  return leading(el, changesOf(p.id), "Open the pull request");
}

function mergeCard(p) {
  return card(source("pr", p.host), "Ready to merge", [taskLink(p), prTag(p)],
    h("a", { class: "title", href: changesOf(p.id) }, p.title),
    reviewersLine(p),
    h("div", { class: "row" }, mergeControl(p), conflictControl(p)));
}

// The task a pull request belongs to; one opened on the code host by hand has none.
const taskLink = (p) => keyLink(p.task, true);

// A pull request no task holds that waits for the owner: what it needs, and the way to it.
function pullCard(p) {
  // a task of the same tracker key is the same piece of work: its key leads there
  const a = p.changesAsked;
  return leading(card(source("pr", p.host), prView(p.id).text, [prTag(p), a ? h("span", {}, ago(a.time)) : null, keyLink(p.key, true)],
    h("a", { class: "title", href: changesOf(p.id) }, p.title), asksShort(a),
    prView(p.id).mergeable ? h("div", { class: "row" }, mergeControl(p)) : null), changesOf(p.id), "Open the pull request");
}

// What people talked about in the owner's channels: for reading, nothing to answer.
function refresh(chat) {
  // only a chat that is set up and broken is named here; one not set up is Settings' business
  const note = chat.note ? (chat.note.broken ? chat.note : null) : chat.error ? { text: chat.error, broken: true } : null;
  const looking = refreshing();
  // past the cap, how many more wait, quietly: they come on a later look
  const text = looking ? "Reading…" : note ? note.text : chat.lookedAt ? "Checked " + ago(chat.lookedAt) + (chat.more > 0 ? " · +" + chat.more + " more" : "") : "";
  const go = !looking && note?.link ? [" · ", note.link.startsWith("#") ? h("a", { href: note.link }, note.label) : link(note.link, note.label)] : null;
  return h("div", { class: "head-side" }, h("span", { class: note && !looking ? "small warn-text" : "small muted", title: note?.detail || null }, text, go), refreshButton());
}

// How many columns Home has room for, by the window's width: one on a phone
// or a narrow window, else as many 300px ones as fit beside the sidebar, two or three.
export function homeColumns(width) {
  if (!(width > 760)) return 1;
  const room = Math.min(width - 264 - 72, 1180); // the sidebar and the page's margins
  return room < 520 ? 1 : Math.max(2, Math.min(3, Math.floor((room + 28) / 328)));
}

// spread lays Home's groups (each a list of {title} and {card} in its order)
// into n columns, read top to bottom, then left to right. A group keeps its
// column; an empty one gives its room to the others, and a long one flows on
// into the columns left free, the ones with the most cards first. With more
// groups than columns, neighbours share one, the split that keeps the
// longest column shortest. A column that goes on with a group starts with
// {title, continued: true}, so its first card stands level with the others.
export function spread(groups, n) {
  const count = (g) => g.filter((e) => e.card).length;
  groups = groups.filter((g) => count(g) > 0 || g.some((e) => e.keep)); // a kept heading shows even with nothing under it yet
  if (groups.length >= n) {
    let best = null;
    const cuts = (from, left) => { // every way to cut the groups, in order, into `left` columns
      if (left === 1) return [[groups.slice(from)]];
      const out = [];
      for (let to = from + 1; to <= groups.length - left + 1; to++) for (const rest of cuts(to, left - 1)) out.push([groups.slice(from, to), ...rest]);
      return out;
    };
    for (const c of n > 0 && groups.length ? cuts(0, n) : []) {
      const longest = Math.max(...c.map((col) => col.reduce((s, g) => s + count(g), 0)));
      if (!best || longest < best.longest) best = { longest, c };
    }
    return best ? best.c.map((col) => col.flat()) : [];
  }
  const cols = groups.map(() => 1);
  for (let free = n - groups.length; free > 0; free--) {
    let at = -1;
    groups.forEach((g, i) => { if (count(g) > cols[i] && (at < 0 || count(g) / cols[i] > count(groups[at]) / cols[at])) at = i; });
    if (at < 0) break;
    cols[at]++;
  }
  return groups.flatMap((g, i) => {
    const k = cols[i], cards = count(g);
    const per = Array.from({ length: k }, (_, j) => Math.floor(cards / k) + (j < cards % k ? 1 : 0));
    const out = [[]];
    let title = null, taken = 0, pending = [];
    for (const e of g) {
      if (!e.card) { pending.push(e); title = e.title; continue; }
      if (taken === per[out.length - 1]) {
        out.push(pending.length ? [] : [{ title, continued: true }]);
        taken = 0;
      }
      out.at(-1).push(...pending, e);
      pending = [];
      taken++;
    }
    out.at(-1).push(...pending); // a kept heading with nothing under it
    return out;
  });
}

// The line of a card that says what it is and where it comes from.
const metaOf = (el) => { for (const c of el.children || []) { if (c.classList?.contains("meta")) return c; const m = c.nodeType === 1 && metaOf(c); if (m) return m; } return null; };

export function home() {
  const s = state.snap, d = s.derived.home;
  const waiting = new Map(); // pull request -> its comments that wait for a reply
  for (const th of d.replies.map((id) => byId(s.reviewerThreads, id))) waiting.set(th.pr, [...(waiting.get(th.pr) || []), th]);
  const inProblem = new Set(d.problems || []);
  // one card for each thing on Home, by its kind
  const make = {
    chat: (id) => chatCard(byId(s.chat.items, id)),
    work: (id) => chatCard(byId(s.chat.items, id)),
    review: (id) => reviewCard(byId(s.reviewRequests, id)),
    question: (id) => questionCard(byId(s.questions, id)),
    plan: planCard,
    approval: approvalCard,
    message: (id) => messageCard(byId(s.outgoingMessages, id)),
    problem: (id) => problemCard(pr(id), waiting.get(id)),
    replies: (id) => (inProblem.has(id) ? null : repliesCard(pr(id), waiting.get(id))),
    merge: (id) => mergeCard(pr(id)),
    pull: (id) => pullCard(pr(id)),
  };
  // what to do first comes first in each column: what blocks others, what is
  // broken, what is close to done, then the longest waiting (rules.rank)
  const rank = new Map((d.order || []).map((r, i) => [r.kind + ":" + r.id, i]));
  const column = (...lists) => lists.flatMap(([kind, ids]) => (ids || []).map((id, i) => ({ id, el: make[kind](id), at: rank.get(kind + ":" + id) ?? rank.size + i })))
    .filter((c) => c.el).sort((a, b) => a.at - b.at);
  const columns = [
    column(["question", d.questions], ["plan", d.plans], ["approval", d.approvals], ["message", d.messages]),
    column(["problem", d.problems], ["replies", [...waiting.keys()]], ["merge", d.merges], ["pull", d.pulls]),
    column(["review", d.reviews]),
    column(["chat", d.chat], ["work", d.work]),
  ];
  // one quiet mark on the card to do first of all: the first the rank names that is shown
  const top = columns.flat().filter((c) => c.at < rank.size).sort((a, b) => a.at - b.at)[0];
  if (top) metaOf(top.el)?.append(h("span", { class: "muted small first" }, "first"));
  const [assistant, mine, reviews, colleagues] = columns.map((c) => c.map(({ el }) => el));
  // my pull requests by ticket: one card for a ticket with all of its, where the most urgent of them would be;
  // each keeps its own card, rank and mark inside; those for no ticket after, as they are
  const mineCards = byTicket(columns[1]).map((g) => ({ ...g, at: Math.min(...g.items.map((c) => c.at)) }))
    .sort((a, b) => !a.key - !b.key || a.at - b.at)
    .map((g) => g.key ? ticketGroup(g.key, g.items.map((c) => { const also = alsoFor(c.id, g.key); if (also) metaOf(c.el)?.append(also); return c.el; }), g.items.length) : g.items[0].el);
  // The line under the heading names every block, so nothing hides behind "more".
  const summary = [
    [assistant.length, "from the assistant"],
    [mine.length, "on my pull requests"],
    [reviews.length, reviews.length === 1 ? "review request" : "review requests"],
    [colleagues.length, colleagues.length === 1 ? "message from colleagues" : "messages from colleagues"],
  ].filter(([n]) => n > 0).map(([n, w]) => `${n} ${w}`).join(" · ");
  const live = s.derived.live;
  const errors = (s.errors?.groups || []).filter((g) => !g.reacted && !g.mark).length; // only what nobody took
  // each block shows what was read before at once; one still being read says so quietly, and fills when it lands
  const code = readingNow("code"), talk = readingNow("chat");
  const askedQuiet = askedLine(s);

  return h("div", {},
    h("header", { class: "page-head" },
      h("div", { class: "head-line" }, h("h1", {}, "Waiting for you"), refresh(s.chat)),
      s.chat.note?.broken && !s.chat.looking ? why("chat", s.chat.note.detail) : null,
      summary ? h("p", { class: "muted" }, summary) : null),
    errors ? h("p", { class: "phone-only" }, h("a", { href: "#/errors" }, `${errors} ${errors === 1 ? "error" : "errors"} nobody took`)) : null,
    summary || code || talk ? null : empty("Nothing needs you." + (live.state === "paused" ? " The assistant is paused." : "")),
    homeGrid([ // by where it comes from: the assistant, the code host, the chat
      [{ title: "The assistant asks" }, ...assistant.map((card) => ({ card }))],
      [{ title: ["My pull requests", readingMark("code")], keep: !!code }, ...mineCards.map((card) => ({ card })), ...(reviews.length || askedQuiet ? [{ title: ["Your review is asked", readingMark("code")] }] : []), ...reviews.map((card) => ({ card })), ...(askedQuiet ? [{ card: askedQuiet }] : [])],
      [{ title: ["Colleagues ask", readingMark("chat")], keep: !!talk, at: "colleagues" }, ...colleagues.map((card) => ({ card }))],
    ]));
}

// Home's columns: as many as the window has room for, each holding its
// blocks under their headings; one going on with a block has the heading's
// room kept, unread, so the cards stand level. A heading being read now
// (keep) stays though nothing is under it yet. The count is a class, as
// the page allows no inline styles.
function homeGrid(groups) {
  const n = state.phone ? 1 : homeColumns(window.innerWidth);
  state.homeColumns = n;
  return h("div", { class: `columns columns-${n}` }, spread(groups.map((g) => g.filter((e, i) => e.card || e.keep || g.slice(i + 1).find((x) => x.card || x.title)?.card)), n).map((col) => {
    const blocks = [];
    for (const e of col) {
      if (e.card) blocks.at(-1).cards.push(e.card);
      else blocks.push({ title: e.title, continued: e.continued, at: e.at, cards: [] });
    }
    return h("div", { class: "home-column" }, blocks.map((b) => b.continued
      ? h("section", { class: "block" }, h("h2", { class: "continued", "aria-hidden": "true" }, b.title), b.cards)
      : b.at ? part(b.at, false, b.title, b.cards) : section(b.title, b.cards)));
  }));
}

// --- My pull requests ---

const GROUPS = [["problem", "Failing checks or a conflict"], ["mine", "Needs you"], ["merge", "Ready to merge"], ["waiting", "Waiting for others"], ["draft", "Drafts"], ["assistant", "The assistant is on it"], ["local", "Local, not published yet"]];
const NEEDS_ME = new Set(["problem", "mine", "merge"]); // these groups are open from the start
const REVIEW_STATE = { new: "not started", starting: "the assistant is starting", working: "the assistant is working", ready: "the assistant's review is ready", error: "stopped with an error" };

// askedLine is Home's quiet word under the reviews asked of the owner: the
// ones asked of a team the owner is in, which wait for nobody in particular,
// and the reviews that could not be read, so none is not taken for nothing.
function askedLine(s) {
  const team = (s.reviewRequests || []).filter((r) => r.forTeam && !r.verdict).length, missing = s.codeHost?.asked;
  if (!team && !missing) return null;
  return h("p", { class: "muted small asked-line" },
    team ? h("a", { href: "#/prs" }, team === 1 ? "1 asked of your team" : `${team} asked of your team`) : null,
    team && missing ? " · " : null, missing || null);
}

function requestRow(r) {
  return h("article", { class: "pr-row" }, source("pr", r.host),
    h("div", { class: "grow" },
      h("a", { class: "title", href: reviewHref(r) }, r.title),
      h("div", { class: "meta" }, h("span", {}, person(r.author)), prTag(r), h("span", {}, branches(r)), h("span", {}, (r.forTeam ? "asked of your team " : "asked ") + ago(r.time))),
      h("p", { class: "next" }, r.verdict ? (r.verdict.kind === "approve" ? "You approved it " : "You asked for changes ") + ago(r.verdict.time)
        : r.drafts.length ? (r.drafts.length === 1 ? "One comment is not posted yet" : `${r.drafts.length} comments are not posted yet`) : r.forTeam && r.status === "new" ? "Your team's review" : isOwn() ? "Waits for your review" : REVIEW_STATE[r.status] || r.status)),
    r.verdict ? null : way(reviewHref(r), "Open the review"));
}

export function pulls() {
  const s = state.snap;
  const open = s.pullRequests.filter((p) => p.state !== "merged");
  const order = GROUPS.map(([g]) => g), at = (p) => order.indexOf(prView(p.id).group);
  const mine = open.filter((p) => NEEDS_ME.has(prView(p.id).group)).length; // each pull request counts for itself
  // the pull requests of one ticket together, in the box of the most urgent of them; those for no ticket after
  const parts = byTicket(open.filter((p) => at(p) >= 0)).map((g) => ({ ...g, box: Math.min(...g.items.map(at)) }));
  const blocks = GROUPS.map(([group, label], i) => {
    const here = parts.filter((g) => g.box === i);
    if (!here.length) return null;
    const count = here.reduce((n, g) => n + g.items.length, 0), needsMe = NEEDS_ME.has(group);
    const rows = here.map((g) => g.key ? ticketGroup(g.key, g.items.sort((a, b) => at(a) - at(b)).map((p) => prRow(p, { ticket: g.key })), g.items.length) : prRow(g.items[0]));
    return box(label, rows, { key: "prs:" + group, open: needsMe, count, tone: group === "problem" ? "warn" : needsMe ? "mine" : "", note: needsMe ? "waits for you" : "" });
  });
  const all = s.reviewRequests, requests = all.filter((r) => !r.forTeam), team = all.filter((r) => r.forTeam);
  const asked = requests.filter((r) => !r.verdict).length, closed = s.closedPulls || [];
  const host = s.codeHost, from = host?.names || "the code host"; // one's own data: how fresh the reading of the code host is
  return h("div", {},
    h("header", { class: "page-head" }, h("div", { class: "head-line" }, h("h1", {}, "My pull requests"),
      host ? h("div", { class: "head-side" }, h("span", { class: "small muted" }, host.reading || readingNow("code") ? `Reading ${from}…` : host.readAt ? `Read from ${from} ` + ago(host.readAt) : ""), refreshButton("", `Read ${from} again`)) : null),
      host?.problem ? h("p", { class: "warn" }, host.problem) : null,
      host?.asked ? h("p", { class: "muted" }, host.asked) : null,
      open.length ? h("p", { class: "muted" }, mine ? `${mine} of ${open.length} wait for you.` : "None of them waits for you.", " The rest is with reviewers or the assistant.") : null),
    !open.length && !all.length ? empty(host?.reading ? `Reading your pull requests from ${from}…` : host?.asked ? "No open pull requests." : "No open pull requests and nobody is asking for your review.") : null,
    blocks,
    requests.length ? box("Asked for your review", requests.map(requestRow), { key: "prs:requests", open: true, count: requests.length, tone: asked ? "mine" : "", note: asked ? "waits for you" : "" }) : null,
    team.length ? box("Asked of your team", team.map(requestRow), { key: "prs:team", open: false, count: team.length, note: "your team" }) : null,
    closed.length ? box("Closed lately", closed.map(closedRow), { key: "prs:closed", open: false, count: closed.length }) : null);
}

// --- Projects ---

function progressBar(p) {
  const total = p.done + p.inReview + p.inProgress + p.notStarted || 1;
  const part = (n, cls) => n ? h("span", { class: "seg " + cls, style: null, data: { w: String(n / total) } }) : null;
  const bar = h("div", { class: "bar", role: "img", "aria-label": `${p.done} done, ${p.inReview} in review, ${p.inProgress} in progress, ${p.notStarted} not started` },
    part(p.done, "done"), part(p.inReview, "review"), part(p.inProgress, "progress"), part(p.notStarted, "todo"));
  for (const seg of bar.children) seg.style.flexGrow = seg.dataset.w;
  return h("div", {}, bar, h("p", { class: "muted small" }, `${p.done} done · ${p.inReview} in review · ${p.inProgress} in progress · ${p.notStarted} not started`));
}

// The star next to a project's name: filled when it is one of the favourites.
function star(id) {
  const on = state.snap.settings.favourites.includes(id), what = on ? "In your favourites. Press to remove." : "Add to your favourites";
  return h("button", { class: "star", "aria-pressed": String(on), "aria-label": what, title: what, onclick: () => toggleFavourite(id) }, on ? "★" : "☆");
}

function toggleFavourite(id) {
  const fav = state.snap.settings.favourites;
  return act({ type: "settings.update", settings: { favourites: fav.includes(id) ? fav.filter((x) => x !== id) : [...fav, id] } });
}

export function projects(all) {
  const s = state.snap, fav = s.settings.favourites;
  if (all) {
    return h("div", {},
      h("header", { class: "page-head" }, h("h1", {}, "All projects"), go("#/projects", "Back to my projects")),
      s.projects.map((p) => {
        const g = s.derived.projects[p.id];
        return h("article", { class: "row-item" },
          h("div", { class: "grow" }, h("div", { class: "title-row" }, h("a", { class: "title", href: "#/project/" + p.id }, p.name), star(p.id)),
            h("p", { class: "muted" }, `${g.done + g.inReview + g.inProgress + g.notStarted} tasks · ${g.mine} waiting for you`)));
      }));
  }
  const starred = s.projects.filter((p) => fav.includes(p.id)), shown = starred.length ? starred : s.projects; // nothing starred yet: show them all rather than an empty page
  const mine = shown.filter((p) => !isQuiet(p)), still = shown.filter(isQuiet), hidden = s.hiddenProjects || [];
  return h("div", {},
    h("header", { class: "page-head" }, h("h1", {}, starred.length ? "My projects" : "Projects"), starred.length ? go("#/projects/all", "All projects") : null),
    !shown.length ? empty("No projects yet.") : null,
    projectCards(mine),
    still.length ? fold("projects:quiet", `+${still.length} quiet`, () => projectCards(still)) : null,
    hidden.length ? fold("projects:hidden", `Hidden (${hidden.length})`, () => hidden.map((x) => h("p", { class: "line-item" },
      h("span", { class: "grow" }, x.name), h("button", { class: "quiet", onclick: () => act({ type: "pick.set", scope: "shown", id: x.id, mode: "other" }, x.name + " is shown again") }, "Show")))) : null);
}

/** A project with no task and no overview is quiet: it waits behind a fold, out of the way. One the owner's documents tell of is not: the owner wrote it down. */
export function isQuiet(p) {
  const g = state.snap.derived.projects[p.id];
  return !p.brief && !p.briefWriting && !p.known && !(g && g.done + g.inReview + g.inProgress + g.notStarted);
}

/** Where a project was found, in one quiet line: the tracker, a document of the owner's, or both; then what the document says of it that the page does not. */
function knownFrom(p) {
  const from = p.from || [], k = p.known;
  if (!from.length && !k) return null;
  const parts = [];
  if (from.includes("tracker")) parts.push("the tracker");
  if (from.includes("document") || k) parts.push(k?.file ? "a document: " + k.file : "a document");
  const tickets = (k?.tickets || []), people = (k?.people || []);
  return h("div", { class: "known muted small" },
    h("p", {}, "From " + parts.join(" · ")),
    k?.goal && k.goal !== p.focus ? h("p", {}, k.goal) : null,
    people.length ? h("p", {}, "People: " + people.join(", ")) : null,
    tickets.length ? h("p", {}, "Tickets: ", tickets.map((t, i) => [i ? ", " : "", byId(state.snap.tasks, t, "key") ? h("a", { href: "#/task/" + t }, t) : t])) : null);
}

function projectCards(list) {
  const s = state.snap;
  return h("div", { class: "cards" }, list.map((p) => {
      const g = s.derived.projects[p.id];
      return h("a", { class: "card", href: "#/project/" + p.id },
        h("h2", {}, p.name), h("p", {}, p.focus),
        h("p", {}, g.mine ? h("strong", {}, `${g.mine} waiting for you`) : h("span", { class: "muted" }, "Nothing waits for you")),
        progressBar(g),
        p.nextMeeting ? h("p", { class: "muted small" }, `${p.nextMeeting.title} · ${day(p.nextMeeting.time)}`) : null);
  }));
}

/** Asks the assistant to read the project and write its overview; it only reads. Asked again, it is written anew. */
function overviewButton(p) {
  const key = "overview:" + p.id;
  return withPicker(key, h("button", { class: p.brief ? "quiet" : "", onclick: () => act({ type: "project.overview", scope: p.id, ...picked(key) }, "The assistant is reading the project. Nothing is changed") },
    p.brief ? "Refresh" : "Write overview"));
}

// The parent ticket is worth showing only when it says more than the project name does.
function parent(t) {
  const p = byId(state.snap.projects, t.project);
  return t.parentTitle && t.parentTitle !== p?.name ? h("span", {}, t.parentTitle) : null;
}

/** A mark that says more when pointed at: the board stays a board, the words are one hover away. */
function tip(cls, glyph, text) {
  return h("span", { class: "tip " + cls, role: "img", "aria-label": text }, glyph, h("span", { class: "tip-pop" }, text));
}

// On the board a task is its key and its name; a red mark only where something is wrong.
function taskCard(t) {
  const v = taskView(t.key), wrong = v.turn === "problem" ? v.text : v.problem;
  const to = "#/task/" + t.key;
  return h("div", { class: "card small-card" },
    h("div", { class: "card-top" }, keyLink(t.key, true),
      wrong ? tip("wrong", "▲", wrong) : v.turn === "mine" ? tip("mine", "●", "Your turn: " + v.text) : null),
    h("a", { class: "title", href: to }, t.title),
    taskPulls(t.key, { board: true }), // only the pull requests that wait on the owner: a calm card says nothing more
    v.latest ? h("p", { class: "muted small" }, ago(v.latest)) : null); // when something last happened: the newest stand on top
}

const LIST_ORDER = ["mine", "problem", "assistant", "decision", "colleagues", "idle", "not_started"];

function brief(p) {
  const b = p.brief;
  const doing = p.briefWriting ? h("p", { class: "line-item", role: "status" }, h("span", { class: "dot working" }), " Writing the overview…")
    : p.briefError ? h("p", { class: "muted small" }, p.briefError) : null;
  if (!b) return h("div", {}, doing, p.briefWriting ? null : h("div", { class: "row" }, overviewButton(p)));
  return h("div", {}, doing,
    section("What it is", h("p", {}, b.about), h("p", {}, b.ownerPart)),
    // What others owe comes first and in full: what the owner owes is already on Home and on every other board.
    b.blockers?.length ? box("Waiting for others", b.blockers.map((x) => waitRow(p.id, { who: x.who, name: x.who, about: x.text, reminded: x.reminded, meta: x.since ? "since " + day(x.since) : "" })),
      { count: b.blockers.length, pad: true }) : null,
    b.needs?.length ? box("Needs you", b.needs.map((n) => h(n.where?.startsWith("#/") ? "a" : "p", { class: "line-item go-row", href: n.where?.startsWith("#/") ? n.where : null, title: [n.context, ...(n.points || []), n.afterwards ? "Afterwards: " + n.afterwards : ""].filter(Boolean).join("\n") },
      h("span", { class: "grow" }, n.text), n.who ? h("span", { class: "muted small" }, n.who + " is waiting") : null,
      n.where?.startsWith("#/") ? h("span", { class: "muted", "aria-hidden": "true" }, "›") : null)), { count: b.needs.length, pad: true }) : null,
    b.areas?.length ? section("Parts of the project", b.areas.map((a) => h("div", {}, h("h3", {}, a.name),
      a.parts.map((x) => h("p", { class: "line-item" }, h("strong", {}, x.name), " — ", x.what, " ", h("span", { class: "muted" }, "· " + x.state.replace("_", " "))))))) : null,
    b.decisions?.length ? section("Decisions", b.decisions.map((x) => h("p", { class: "line-item" }, x.text, h("span", { class: "muted" }, x.reason ? " — " + x.reason : "", x.source ? " · " + x.source : "")))) : null,
    h("div", { class: "row" }, h("span", { class: "muted small" }, "Written " + ago(b.generatedAt)), p.briefWriting ? null : overviewButton(p)));
}

/**
 * The project's own note from the owner's notes, quietly: its path, opened
 * in place. When several notes could be it, or none was found, the owner
 * chooses; a chosen note can be left to the app again.
 */
function ownNote(p) {
  const n = p.own;
  if (!n) return null;
  const choose = (path) => act({ type: "project.note", scope: p.id, text: path }, path ? "This note goes with the project" : "The app finds the project's note again");
  const picker = (label) => h("select", { "aria-label": label, class: "small", onchange: (e) => choose(e.target.value) },
    h("option", { value: "", selected: !n.chosen }, n.chosen ? "Let the app find it" : label + "…"),
    (n.choices || []).map((c) => h("option", { value: c, selected: n.chosen && c === n.path }, c)));
  if (!n.path) return (n.choices || []).length ? h("span", { class: "muted small own-note" }, picker("Choose its note")) : null;
  return h("details", { class: "own-note muted small" }, h("summary", { title: n.path }, "Note: " + n.path.replace(/^[^/]+\/(?=.+\/)/, "")),
    h("div", { class: "block" }, md(n.text || "")),
    (n.choices || []).length > 1 || n.chosen ? h("div", { class: "row" }, picker("Another note")) : null);
}

/** The deadline of a project: one line with the date as a tag, red when it is two weeks away or closer. */
function deadline(d) {
  const soon = (new Date(d.date) - Date.now()) / 86400000 <= 14;
  return h("p", { class: soon ? "deadline soon" : "deadline" }, h("span", { class: "date" }, day(d.date)), h("span", {}, "Deadline: ", h("strong", {}, d.what)), h("span", { class: "left" }, ago(d.date)));
}


/** A task the owner writes here: the first line is its title. Nothing starts until the owner starts it. */
function newTask(project) {
  const key = "newtask:" + project;
  if (!state.open[key]) return replyButton(key, "New task", "primary", "plus");
  return replyBox(key, { placeholder: "What should be done? The first line becomes the title.", label: "Add the task",
    note: "Nothing starts yet: you start it from the task, and the assistant begins with a plan.",
    onSend: (text) => act({ type: "task.add", scope: project, text }, "The task is added") });
}

export function project(id) {
  const s = state.snap, p = byId(s.projects, id);
  if (!p) return empty("This project no longer exists.");
  const written = !isOwn() || !!p.brief || !!p.briefWriting; // one's own projects have no overview until one is asked for; documents can be asked for in both
  const view = written ? prefs.get("projectView", "board") : prefs.get("projectView", "board") === "list" ? "list" : "board";
  const tasks = newest(s.tasks.filter((t) => t.project === id));
  const tab = (name, label) => choice("tab", "projectView", name, view === name, false, { class: view === name ? "tab on" : "tab", onclick: () => prefs.set("projectView", name) }, label);

  let body;
  if (view === "overview") body = brief(p);
  else if (view === "list") {
    body = LIST_ORDER.map((turn) => {
      const list = tasks.filter((t) => taskView(t.key).turn === turn);
      if (!list.length) return null;
      const key = "group:" + turn, folded = prefs.get(key, false);
      const d = h("details", { class: "issue-group", open: !folded }, h("summary", {}, turnMark(turn), h("span", { class: "muted" }, " " + list.length)), list.map((t) => {
        const v = taskView(t.key);
        return h("a", { class: "issue", href: "#/task/" + t.key },
          stageIcon(v.column, v.turn), h("span", { class: "key" }, t.key), h("span", { class: "issue-title" }, t.title),
          h("span", { class: "issue-meta" }, t.started ? h("span", { class: "chip" }, s.stages[t.stage]) : null, h("span", { class: "muted" }, v.text, v.since ? " · " + span(v.since) : ""), v.latest && !v.since ? h("span", { class: "muted small" }, ago(v.latest)) : null)); // one time a row: how long it waits, else when it last moved
      }));
      d.addEventListener("toggle", () => { if (d.open === folded) prefs.set(key, !d.open); });
      return d;
    });
  } else {
    const cols = ["Not started", ...s.stages.slice(1)];
    body = h("div", { class: "board" }, cols.map((name, i) => {
      const list = tasks.filter((t) => taskView(t.key).column === i);
      return h("section", { class: "column", "aria-label": name }, h("h3", {}, name, " ", h("span", { class: "muted" }, list.length || "")), list.map(taskCard));
    }));
  }

  const waiting = s.waitingAnswers.filter((w) => w.project === id);
  return h("div", {},
    h("header", { class: "page-head" },
      h("div", { class: "head-line" }, h("div", { class: "title-row" }, h("h1", {}, p.name), star(id)),
        // page actions; the document's form opens under the head. Hide puts the project away: it leaves every page and is not proposed again; Projects brings it back
        h("span", { class: "row head-actions" }, !documentOpen(id) && !written ? overviewButton(p) : null, !documentOpen(id) ? writeDocument(id) : null,
          h("button", { class: "quiet", onclick: () => act({ type: "pick.set", scope: "shown", id, mode: "hidden" }, p.name + " is hidden. Projects shows it again") }, "Hide project"))),
      documentOpen(id) ? writeDocument(id) : null,
      h("p", {}, p.focus),
      knownFrom(p),
      p.brief?.deadline ? deadline(p.brief.deadline) : null,
      h("div", { class: "row" },
        p.nextMeeting ? h("span", { class: "muted" }, `${p.nextMeeting.title} · ${day(p.nextMeeting.time)}`) : null,
        p.notes.length ? h("span", { class: "muted" }, p.notes.length + " knowledge notes") : null,
        ownNote(p),
        readingNow("tracker") ? h("span", { class: "muted small", role: "status" }, "Reading the tracker…") : null),
      h("div", { class: "tabs", role: "tablist", onkeydown: arrows }, tab("board", "Board"), tab("list", "List"), written ? tab("overview", "Overview") : null)),
    view !== "overview" ? h("div", { class: "row new-task" }, newTask(id)) : null,
    view !== "overview" ? reposNote("Tasks") : null,
    view !== "overview" && !tasks.length ? empty("No tasks yet. Write the first one: say what should be done, in your own words.") : null,
    body,
    view !== "overview" && waiting.length ? section("Waiting for answers", waiting.map((w) => waitRow(id, {
      who: w.person, name: person(w.person), about: w.about, reminded: w.reminded, href: w.task ? "#/task/" + w.task : null,
      meta: `${w.task ? w.task + " · " : ""}${span(w.since)} · ${w.sent ? "asked" : "not asked yet"}` }))) : null,
    view !== "overview" && p.decisionsThisWeek.length ? section("Decisions this week", p.decisionsThisWeek.slice(0, 3).map((x) => h("p", { class: "line-item" }, x.text, h("span", { class: "muted" }, x.source ? " · " + x.source : "")))) : null,
    // one list of what there is to read, whatever the source, newest first; a note being written says so
    !((p.documents || []).length || p.notes.some((n) => n.writing)) ? null : section("Documents",
      (p.documents || []).map((d) => docRow(d, true)),
      p.notes.filter((n) => n.writing).map((n) => h("p", { class: "line-item" }, h("span", { class: "dot working" }), " ", n.title, h("span", { class: "muted" }, " · the assistant is writing it…")))));
}

export function note(projectId, noteId) {
  const key = projectId + "/" + noteId, n = state.notes[key];
  if (n === undefined) { state.notes[key] = null; loadNote(projectId, noteId); }
  return h("div", {},
    h("header", { class: "page-head" }, go("#/project/" + projectId, "Back to the project")),
    !n ? h("p", { class: "loading", role: "status" }, "Opening…") : n === "failed" ? empty("This note could not be read.")
      : h("article", { class: "block" }, h("p", { class: "muted small" }, "Updated " + day(n.updated)), md(n.markdown)));
}

// --- Assistant ---

const WHEN = { now: "Now", background: "In the background", overnight: "Overnight" };

const TOKENS = (n) => (n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1000 ? Math.round(n / 1000) + "k" : String(n));

const DAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

/** When a window starts again: a time today or tomorrow, else a weekday. */
function resetsAt(iso) {
  const d = new Date(iso), hm = d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const days = Math.round((new Date(d).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) / 86400000);
  return days <= 0 ? hm : days === 1 ? "tomorrow " + hm : days < 7 ? DAYS[d.getDay()] + " " + hm : d.toLocaleDateString([], { day: "numeric", month: "short" });
}

const SUM = (t) => (t?.input || 0) + (t?.output || 0);

/** What the agents spent today and this week by model, and how much of each plan is left. */
function usageBox(u) {
  const models = (u?.models || []).filter((m) => SUM(m.week) > 0);
  if (!u?.today && !u?.week && !models.length && !u?.limits?.length && !u?.quiet?.length) return null;
  const engines = new Set(models.map((m) => m.engine));
  const byEngine = new Map();
  for (const l of u.limits || []) byEngine.set(l.engine || "", [...(byEngine.get(l.engine || "") || []), l]);
  return box("Tokens and limits", [
    h("p", { class: "fact" }, h("strong", {}, TOKENS(u.today)), " today",
      u.week > u.today ? h("span", { class: "muted" }, " · ", TOKENS(u.week), " this week") : null),
    models.length ? h("table", { class: "usage" },
      h("thead", {}, h("tr", {}, h("th", {}, "Model"), h("th", {}, "Today"), h("th", {}, "7 days"))),
      h("tbody", {}, models.map((m) => h("tr", {},
        h("th", { scope: "row" }, m.model || m.engine, engines.size > 1 && m.model ? h("span", { class: "muted small" }, " " + m.engine) : null,
          SUM(m.today) || m.today?.cache ? h("span", { class: "split muted small" },
            `${TOKENS(m.today.input)} in, ${TOKENS(m.today.output)} out` + (m.today.cache ? `, ${TOKENS(m.today.cache)} from cache` : "")) : null),
        h("td", {}, SUM(m.today) ? TOKENS(SUM(m.today)) : "–"),
        h("td", {}, TOKENS(SUM(m.week))))))) : null,
    [...byEngine].map(([engine, limits]) => h("div", { class: "limits" },
      byEngine.size > 1 || engine ? h("p", { class: "muted small limits-of" }, engine || "Plan") : null,
      limits.map((l) => h("div", { class: "limit" },
        h("div", { class: "row between" }, h("span", {}, l.name),
          h("span", {}, h("strong", { class: l.used >= 85 ? "warn" : "" }, l.used + "% used"), l.resets ? h("span", { class: "muted" }, ", resets " + resetsAt(l.resets)) : null)),
        h("progress", { max: 100, value: l.used, class: l.used >= 85 ? "full" : "", "aria-label": `${engine ? engine + ", " : ""}${l.name}: ${l.used}% used` }))))),
    (u.quiet || []).map((q) => h("p", { class: "muted small usage-quiet" }, q))], { pad: true });
}

// The chat is the page; what runs, what waits and what it costs stay in sight beside it.
export function assistant(lit) {
  const s = state.snap, a = s.assistant;
  followConversation("general");
  const dayAgo = Date.now() - 86400000;
  const done = s.activity.filter((x) => new Date(x.time) > dayAgo);
  const line = (x, ...rest) => h("div", { class: "pr-row" }, h("div", { class: "grow" }, x.task ? [h("a", { class: "key", href: "#/task/" + x.task }, x.task), " "] : null, x.text, rest));
  return h("div", {},
    h("header", { class: "page-head" }, h("h1", {}, "Assistant")),
    h("div", { class: "assistant-layout" },
      h("div", { class: "assistant-chat" },
        h("div", { class: "row end" }, chatTools("general", true)),
        chat("general", (text) => ({ type: "ask", scope: "general", page: "Assistant", text }), { placeholder: "Ask about your work or about this app" })),
      h("aside", { class: "assistant-side" },
        box("Working now", !a.agents.length ? h("p", { class: "fact muted pad" }, "Nothing. The assistant is free.")
          : a.agents.map((g) => h("div", { class: "pr-row" }, h("span", { class: "dot working" }),
            h("div", { class: "grow" }, g.task ? [h("a", { class: "key", href: "#/task/" + g.task }, g.task), " "] : null, g.about ? [h("strong", {}, g.about), " · "] : null, g.text, h("span", { class: "muted" }, " · " + span(g.since))),
            h("button", { onclick: () => act({ type: "assistant.stop", id: g.id }) }, "Stop"))),
          { count: a.agents.length || null }),
        s.queue.length ? box("Waiting in the queue", s.queue.map((q) => h("div", { class: "pr-row" }, h("div", { class: "grow" }, q.task ? [h("a", { class: "key", href: "#/task/" + q.task }, q.task), " "] : null, q.text, " ", h("span", { class: q.when === "now" ? "chip on" : "chip" }, WHEN[q.when])),
          h("button", { class: "quiet", title: "The assistant will not start this", onclick: () => act({ type: "queue.remove", task: q.task || "", text: q.text }) }, "Remove"))), { count: s.queue.length }) : null,
        usageBox(s.usage),
        done.length ? box("Done in the last 24 hours", done.map((x) => line(x, h("span", { class: "muted" }, " · " + ago(x.time), x.kind === "sandbox" ? " · sandbox test" : ""))), { key: "done-today", open: false, count: done.length }) : null)),
    knows(lit));
}

/** The Assistant page before the assistant can talk: only what it knows and learned. */
export function assistantNotes(lit) {
  return h("div", {}, h("header", { class: "page-head" }, h("h1", {}, "Assistant")), knows(lit));
}

// --- Errors ---

const MARKS = [["on_it", "I am on it"], ["checked", "Checked"], ["fine", "Fine, hide"]];
const MARK_BUTTONS = [["on_it", "On it", "I am looking into this"], ["checked", "Checked", "I looked: nothing to do"], ["fine", "Hide", "It is fine: do not show it"]];

const ERROR_FILTERS = [["open", "All"], ["new", "Nobody reacted"], ["reacted", "Taken"], ["mine", "With my mark"], ["hidden", "Hidden"]];
const ERROR_STATE = { new: ["Nobody reacted", "pill pill-changes"], reacted: ["Taken", "pill"], mine: ["", "pill pill-open"], hidden: ["Hidden", "pill"] };
const errorState = (g) => g.mark === "fine" ? "hidden" : g.mark ? "mine" : g.reacted ? "reacted" : "new";
// Who took an error where it was raised, and how: "Anna replied", "Ivan · :eyes:", "You reacted"; "Taken" when the source did not say.
export const reactedWords = (g) => g.reaction?.text || "Taken";

/**
 * Set the owner's mark at once, before the server answers: the press shows
 * on the button right away. A refusal puts the mark back, and its notice
 * says why.
 */
export async function markError(g, mark) {
  const before = g.mark;
  g.mark = mark;
  changed();
  if (!(await act({ type: "error.mark", id: g.id, mark }))) {
    const now = (state.snap?.errors?.groups || []).find((x) => x.id === g.id);
    if (now && now.mark === mark) now.mark = before;
    changed();
  }
}

/**
 * The message and the stack, each said once: the message is left out where
 * it is the error's line already shown, and a stack that starts with the
 * message, or with that line, starts after it.
 */
export function errorMessage(text, d) {
  const said = (text || "").trim(), message = (d?.message || "").trim();
  let stack = (d?.stack || "").replace(/^\s*\n/, "").trimEnd();
  for (const head of [message, said]) {
    if (head && stack.trimStart().startsWith(head)) stack = stack.trimStart().slice(head.length).replace(/^[ \t]*\r?\n/, "");
  }
  return { message: message && message !== said ? message : "", stack: stack.trim() ? stack : "" };
}

// What the source told of one error, behind the row's fold: the row itself stays one line.
export function errorDetails(g) {
  const d = g.detail, from = g.source || "the source";
  const line = (k, v) => v ? h("div", {}, h("span", { class: "muted" }, k + ": "), v) : null;
  const days = (g.days || []).map((x) => `${x.day} ×${x.count}`).join(" · ");
  const { message, stack } = errorMessage(g.text, d);
  return h("div", { class: "err-detail" },
    h("p", {}, g.text),
    line("Days", (g.days || []).length > 1 ? days : ""),
    d ? [
      message ? h("pre", {}, message) : null,
      stack ? h("pre", { class: "stack" }, stack) : null,
      line("Where", d.where), line("Service", d.service), line("Environment", d.environment),
      line("First seen", d.firstSeen ? new Date(d.firstSeen).toISOString().slice(0, 16).replace("T", " ") + " UTC" : ""),
      line("Last seen", d.lastSeen ? new Date(d.lastSeen).toISOString().slice(0, 16).replace("T", " ") + " UTC" : ""),
      line("Count", d.count ? String(d.count) : ""),
    ] : h("p", { class: "muted" }, "No details from " + from),
    link(g.alerts[0]?.link, "Open in " + from),
    errorWords(g));
}

/** A word in the thread of the error's alert, and a note of the owner's own: both quiet until pressed. */
export function errorWords(g) {
  const s = state.snap, demo = s?.app?.mode === "demo";
  const replyKey = "error-reply:" + g.id, noteKey = "error-note:" + g.id;
  // a reply needs a message in the chat to answer under, and a connector that can send
  const canReply = g.alerts.some((a) => a.chat) && !(s?.chat?.cannot || []).includes("reply");
  const openNote = () => { state.drafts[noteKey] = g.note || ""; state.open[noteKey] = true; changed(); };
  const saveNote = (text) => act({ type: "error.note", id: g.id, text });
  return h("div", { class: "err-words" },
    g.note && !state.open[noteKey] ? h("p", { class: "err-note-full" }, h("span", { class: "muted" }, "Your note: "), g.note) : null,
    g.reply ? h("p", { class: "muted small" }, "You replied: " + g.reply) : null,
    state.open[replyKey] ? replyBox(replyKey, {
      placeholder: "Reply in the alert's thread", label: "Send", note: "Goes to the thread as your own message.",
      onSend: (text) => act({ type: "error.reply", id: g.id, text }, demo ? "With the test data nothing is really sent" : "Your reply is sent"),
    }) : state.open[noteKey] ? replyBox(noteKey, {
      placeholder: "A note for yourself", label: "Save", note: "Only you see it, here.", onSend: saveNote,
      extra: g.note ? h("button", { class: "subtle", onclick: async () => { if (await saveNote("")) closeReply(noteKey); } }, "Delete") : null,
    }) : h("div", { class: "row" },
      canReply ? replyButton(replyKey, g.reply ? "Reply again" : "Reply in the thread", "quiet") : null,
      h("button", { class: "quiet", onclick: openNote }, g.note ? "Edit the note" : "Add a note")));
}

// How the owner's mark stands in the chat, when it is not there as a reaction: said quietly, only then.
const MARK_CHAT = { here: "Only in SlackOff", left: "The reaction stays in the chat" };

// Errors come by the hundred: a dense table with filters, not cards.
export function errors() {
  const e = state.snap.errors, groups = e.groups || [];
  const latest = (g) => Math.max(...g.alerts.map((a) => new Date(a.time).getTime()));
  const filter = state.open.errorFilter || "open", words = (state.drafts["errors:words"] || "").trim().toLowerCase();
  const fits = (g, f) => f === "open" ? errorState(g) !== "hidden" : errorState(g) === f;
  const list = groups.filter((g) => fits(g, filter) && (!words || (g.title + " " + g.text).toLowerCase().includes(words)))
    .sort((a, b) => (a.reacted - b.reacted) || (latest(b) - latest(a)));
  const row = (g) => {
    const st = errorState(g), [word, cls] = ERROR_STATE[st];
    const said = st === "mine" ? MARKS.find(([m]) => m === g.mark)[1] : st === "reacted" ? reactedWords(g) : word;
    return h("div", { class: "err-row" },
      // the owner's own note shows under the title, one line; the whole of it on hover and when opened
      h("div", { class: "err-main" }, fold("alert:" + g.id, g.title, () => errorDetails(g)),
        g.note ? h("p", { class: "err-note muted small", title: g.note }, "Note: " + g.note) : null),
      h("span", { class: "muted" }, g.alerts.length + "×"),
      h("span", { class: "muted" }, ago(new Date(latest(g)).toISOString())),
      // a long state is cut short, whole on hover: the links beside it stay where they are
      h("span", { class: "err-state" }, h("span", { class: cls, title: said }, said),
        MARK_CHAT[g.markChat] ? h("span", { class: "muted small" }, MARK_CHAT[g.markChat]) : null),
      h("span", { class: "err-links" }, link(g.logs, "Logs"), link(g.alerts[0]?.link, "Alert")),
      g.mark === "fine" ? h("button", { class: "quiet", onclick: () => markError(g, "") }, "Show again")
        // one press sets a mark, pressing the same one again takes it off
        : h("span", { class: "mark-buttons", role: "group", "aria-label": "Your mark for " + g.title }, MARK_BUTTONS.map(([v, text, tip]) =>
          h("button", { class: g.mark === v ? "tab on" : "tab", "aria-pressed": String(g.mark === v), title: tip, data: { key: `mark:${g.id}:${v}` }, onclick: () => markError(g, g.mark === v ? "" : v) }, text))));
  };
  return h("div", {},
    h("header", { class: "page-head" }, h("h1", {}, "Errors"),
      h("p", { class: e.error ? "warn-text" : "muted" }, e.error ? e.error : e.readAt ? "Last 7 days · read " + ago(e.readAt) : "", e.partial ? " · newest only" : "", readingMark("alerts")),
      why("errors", e.detail)),
    !groups.length ? empty("No errors this week.") : [
      h("div", { class: "filters" },
        radios("Which errors to show", ERROR_FILTERS.map(([f, label]) => [f, `${label} ${groups.filter((g) => fits(g, f)).length}`]), filter, (f) => { state.open.errorFilter = f; changed(); }),
        input("errors:words", { placeholder: "Filter by words", "aria-label": "Filter by words", oninput: changed }, "input")),
      h("div", { class: "group" },
        h("div", { class: "err-row err-head" }, h("span", {}, "Error"), h("span", {}, "Times"), h("span", {}, "Last"), h("span", {}, "State"), h("span", {}, "Open"), h("span", {}, "What you do")),
        list.length ? list.map(row) : h("p", { class: "fact muted pad" }, "Nothing fits this filter."))]);
}

// --- Settings, for the test data ---

const ACCESS = { ok: "Connected", expiring: "Expires soon", expired: "Sign-in needed", missing: "Not connected", off: "Not in use" };
const RANK = { expired: 0, missing: 1, expiring: 2, ok: 3, off: 4 };

export function accessButton(a) {
  if (a.status === "ok" || a.status === "off") return null; // an agent the app does not use needs nothing
  return h("button", { class: "primary", onclick: () => act({ type: "access.signIn", id: a.id }, "Signed in to " + a.name) }, "Sign in to " + a.name);
}

// The owner says once, in their own words, how the assistant should talk to them; it goes along with every request.
/** How the assistant answers: one line that opens both the length of its answers and the owner's own words. */
export function answerStyle(st) {
  const key = "answerStyle", typed = state.drafts[key], changedText = typed !== undefined && typed.trim() !== (st.answerStyle || "");
  const full = prefs.get("fullAnswers", true), own = (st.answerStyle || "").trim();
  const save = async () => { if (await act({ type: "settings.update", settings: { answerStyle: (state.drafts[key] || "").trim() } }, "Saved")) delete state.drafts[key]; };
  const toggle = () => { state.open.answers = !state.open.answers; changed(); };
  if (!state.open.answers && !changedText) {
    return setting("How the assistant answers", (full ? "Detailed answers" : "Short answers") + (own ? ` · in your words: “${own.length > 70 ? own.slice(0, 70) + "…" : own}”` : " · nothing in your own words yet"),
      h("button", { "aria-expanded": "false", onclick: toggle }, "Change"));
  }
  return h("div", { class: "setting tall" },
    h("div", { class: "grow" },
      h("div", { class: "row between" }, h("p", { class: "setting-title" }, "How the assistant answers"), h("button", { class: "quiet", "aria-expanded": "true", onclick: toggle }, "Done")),
      h("div", { class: "row" }, radios("The length of the answers", [["short", "Short"], ["long", "Detailed"]], full ? "long" : "short", (v) => prefs.set("fullAnswers", v === "long")),
        h("span", { class: "muted small" }, "Short shows the first paragraph; the rest is one click away. Kept on this device.")),
      input(key, { rows: 4, value: st.answerStyle || "", maxlength: 2000, "aria-label": "How the assistant talks to you, in your own words", placeholder: "In your own words. For example: the answer first, in plain words, details after. Do not ask yes-or-no questions: recommend and carry on.",
        onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); save(); } } }),
      changedText ? h("div", { class: "row" }, h("button", { class: "primary", onclick: save }, "Save ", sendKeys()), h("button", { onclick: () => { delete state.drafts[key]; changed(); } }, "Discard")) : null));
}

// The owner's standing rules for every agent, like a CLAUDE.md of their own: the rules of their projects, their style, what must
// never be done. They go along with every task, review, draft and answer; the answer style above is only how the assistant talks to them.
/** My rules: one line with how many there are, opened to a box to write them in. */
export function myRules(st) {
  const key = "myRules", saved = (st.myRules || "").trim(), typed = state.drafts[key], changedText = typed !== undefined && typed.trim() !== saved;
  const save = async () => { if (await act({ type: "settings.update", settings: { myRules: (state.drafts[key] || "").trim() } }, "Saved")) delete state.drafts[key]; };
  const toggle = () => { state.open.myRules = !state.open.myRules; changed(); };
  if (!state.open.myRules && !changedText) {
    const lines = saved ? saved.split("\n").filter((l) => l.trim()).length : 0;
    return setting("My rules", lines ? (lines === 1 ? "1 line" : lines + " lines") + " · every agent gets them with each task, review and answer" : "None yet · rules every agent follows",
      h("button", { "aria-expanded": "false", onclick: toggle }, "Change"));
  }
  return h("div", { class: "setting tall" },
    h("div", { class: "grow" },
      h("div", { class: "row between" }, h("p", { class: "setting-title" }, "My rules"), h("button", { class: "quiet", "aria-expanded": "true", onclick: toggle }, "Done")),
      h("p", { class: "muted small" }, "Every agent gets them with each task, review, draft and answer, after the app's own rules."),
      input(key, { rows: 8, value: st.myRules || "", maxlength: 6000, "aria-label": "My rules for every agent",
        placeholder: "Your project rules, your style, what must never be done. For example: tests go next to the code. Never change the generated files.",
        onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); save(); } } }),
      changedText ? h("div", { class: "row" }, h("button", { class: "primary", onclick: save }, "Save ", sendKeys()), h("button", { onclick: () => { delete state.drafts[key]; changed(); } }, "Discard")) : null));
}

// The test data's Settings, tab by tab: the same four tabs as one's own data, with what the test data has.
export const demoTabs = {
  connections(lit) {
    const accesses = [...state.snap.accesses].sort((a, b) => RANK[a.status] - RANK[b.status]);
    const allOk = accesses.every((a) => a.status === "ok" || a.status === "off");
    // green when it works, amber when it is about to end, red when it does not work, grey when the app does not use it
    const integrations = () => h("div", { class: "group" }, accesses.map((a) => h("div", { class: "pr-row" },
      h("span", { class: "dot state-" + a.status, "aria-hidden": "true" }),
      h("div", { class: "grow" }, h("p", { class: "title" }, a.name),
        h("p", { class: "next" }, h("strong", { class: "state-" + a.status }, ACCESS[a.status]), a.status === "expiring" && a.expires ? " · " + span(a.expires) + " left" : "", a.note ? " · " + a.note : "")),
      h("div", { class: "actions" }, accessButton(a)))));
    return [part("hosts", lit, "Integrations", allOk && lit !== "hosts" ? fold("integrations", "Everything is connected", integrations) : integrations())];
  },
  // the same picker as one's own data, on the test data's lists; a pick changes only the test data
  scope(lit) {
    return state.snap.setup?.picks ? pickParts(lit) : [section("", h("p", { class: "empty" }, "None picked yet"))];
  },
  behaviour(lit) {
    const s = state.snap, st = s.settings;
    return [
      part("night", lit, "Schedule",
        setting("Sync with the tracker", "", sw("trackerSync", st.schedule.trackerSync, "Sync with the tracker")),
        setting("Overnight work", "Plans only; nothing is built before your yes.", sw("overnight", st.schedule.overnight, "Overnight work")),
        setting("Nightly conversation cleanup", "", sw("cleanup", !st.schedule.noCleanup, "Nightly conversation cleanup")),
        s.backup ? setting("Backup", "", sw("backup", !st.schedule.noBackup, "Backup")) : null),
      section("The assistant", answerStyle(st), myRules(st))];
  },
  app(lit) {
    const s = state.snap, se = state.session;
    followConversation("app");
    return [
      section("Your own data", se?.canConnect
        ? h("div", { class: "row" }, h("button", { class: "primary", onclick: openOwnData }, se.passphraseSet ? "Switch to your own data" : "Set up your own data"),
          se.signedIn ? h("button", { onclick: signOut }, "Sign out") : null)
        : [h("p", { class: "muted" }, "Test data only"), why("own:memory", "This run of the app keeps nothing. Start it without -memory to connect your own accounts.")]),
      section("This browser", setting("Theme", "", themeSwitch())),
      section("Team", teamSettings()),
      box("Change this app", chat("app", (text) => ({ type: "ask", scope: "app", page: "Settings", text }), { last: 12, placeholder: "What should be different in this app?",
        welcome: "Edits stay on this machine; nothing is published." }), { pad: true, note: chatTools("app") }),
      diagnostics(lit, [
        setting(state.offline ? "Not reachable" : "Running", `${s.server.freeDiskGb} GB free · data: ${s.server.source}`, null),
        s.server.lastOvernight ? lastNight(s.server.lastOvernight) : null,
        setting("Conversation cleanup", (s.cleanup.lastRun ? "Last ran " + ago(s.cleanup.lastRun) : "Has not run yet") + ` · ${s.cleanup.compacted} made shorter · ${s.cleanup.stillLong} still long`,
          h("button", { disabled: s.cleanup.running, onclick: () => act({ type: "cleanup.run" }) }, s.cleanup.running ? "Cleaning…" : "Clean now")),
        s.backup ? backupRow(s.backup) : null]),
    ];
  },
};

const sw = (key, on, label) => h("input", { type: "checkbox", class: "toggle", checked: on, "aria-label": label, onchange: (e) => act({ type: "settings.update", settings: { [key]: e.target.checked } }) });

/** What last night's run did, in one line. */
export function lastNight(run) {
  return setting("Last night's run", ago(run.time) + (run.ok ? " · " : " · failed: ") + run.text, null);
}

/** What only helps to find out why something does not work: folded at the bottom, opened by hand or by a link to it. */
export function diagnostics(lit, rows) {
  const s = state.snap;
  const server = [
    setting("Address", "", h("code", {}, location.origin)),
    s.app?.version ? setting("Version", "", h("code", {}, s.app.version)) : null];
  if (lit === "diagnostics") state.open.diagnostics ??= true; // a link to it opens it
  return part("diagnostics", lit, "", fold("diagnostics", "Diagnostics", () => h("div", {}, server, rows)));
}

/** What the assistant knows and learned: the owner's own to see and change, on the Assistant page. */
export function knows(lit) {
  const s = state.snap;
  return [
    s.knowledge ? part("knowledge", lit, "", knowledgeFold(lit)) : null,
    s.learned || s.setup?.reposMissing ? part("learned", lit, "What it learned from your repositories", learned()) : null];
}

// backupRow says how the last backup went. A backup holds no key and no
// sign-in, so after a restore the connections are made again.
export function backupRow(b) {
  const last = b.last;
  const text = (last ? "Last " + ago(last.time) + (last.ok ? " · " + size(last.bytes) : ", failed: " + last.text) : "None yet")
    + " · in " + b.folder + ". It holds no passwords, tokens or keys: after a restore you connect again.";
  return setting("Backup", text, h("button", { disabled: b.running, onclick: () => act({ type: "backup.run" }) }, b.running ? "Backing up…" : "Back up now"));
}

export { TURN, mergeControl, prName };
