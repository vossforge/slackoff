// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The pages where work is read and steered: a task, its changes, a colleague's review.
import { h, icon, ago, span, day, link, md, flash } from "./dom.js";
import { openCode } from "./code.js";
import { state, act, send, changed, prefs, person, task, pr, prView, taskView, prsOf, byId, watchTask, watchConversation, followConversation, loadDiff, loadExtras, dialog, notice, isOwn, newest } from "./store.js";
import { turnLine, turnMark, rail, section, empty, fold, box, input, hostLink, taken, prName, stateBadge, reviewersLine, botsLine, checkList, mergeControl, conflictControl, prActions, fixConflicts, checksLine, chat, withPicker, picked, diffView, branches, replyBox, replyButton, closeReply, writeDocument, documentOpen, byTurn, isSend, sendKeys, command, reviewSeen, askedUnder, docRow, checksRunning, rerunControl, testControl, testReport, keyLink, ticketLine, taskPulls, commitList, toPushLine, asksFull, jumpToFile, reposNote, notesWent } from "./parts.js";
import { lineQuote } from "./lineask.js";

const changesOf = (id, thread) => "#/changes/" + encodeURIComponent(id) + (thread ? "?thread=" + encodeURIComponent(thread) : "");
const STEP = { working: "working", done: "done", waiting: "waiting", failed: "failed" };

function chatColumn(key) {
  return h("aside", { class: "chat-column" },
    h("div", { class: "row between" }, h("h2", {}, "Chat about this task"), h("button", { class: "icon-button round", title: "Hide the chat", "aria-label": "Hide the chat", onclick: () => prefs.set("chatOpen", false) }, "×")),
    chat("task:" + key, (text) => ({ type: "task.message", task: key, text })));
}

// Where one thing the owner has to do is done.
/** An approved local branch: publishing is the owner's, so the page hands over the command. */
const publishBox = (p) => (p.approved && p.publish ? h("div", { class: "publish" },
  h("p", {}, h("strong", {}, "You approved “" + p.title + "”. "), "Publishing is yours: run this in a terminal" + (p.number ? "; its pull request picks the new commits up." : ", then open the pull request on the code host.")),
  command(p.publish), p.toPush ? h("p", { class: "muted small" }, toPushLine(p)) : null) : null);

const actionLink = (key, a) => (a.kind === "review" || a.kind === "merge" || a.kind === "publish" || a.kind === "changes" ? changesOf(a.pr) : a.kind === "reply" ? changesOf(a.pr, a.ref) : a.kind === "chat" ? "#/task/" + key + "/chat" : a.kind === "plan" ? "#/task/" + key : "#/");

function ticketCard(t, x) {
  const ticket = x?.ticket;
  if (x === undefined) return section("Ticket", h("p", { class: "loading", role: "status" }, "Reading the ticket…"));
  const title = t.link ? "Ticket" : "The task"; // written in the app: there is no tracker to open
  if (x.failed) {
    const again = () => loadExtras(t.key).catch(() => {}).finally(() => changed());
    return section(title, h("p", {}, t.summary), h("p", { class: "muted small" }, "Could not read the ticket · ", h("button", { class: "quiet", onclick: again }, "Try again")));
  }
  if (!ticket) return section(title, h("p", {}, t.summary)); // its key, over the page, opens it in the tracker
  const short = ticket.short && prefs.get("ticketShort", true);
  return section(title,
    ticket.short ? h("div", { class: "tabs" },
      h("button", { class: short ? "tab on" : "tab", "aria-pressed": String(!!short), data: { key: "ticket:short" }, onclick: () => prefs.set("ticketShort", true) }, "Short version"),
      h("button", { class: short ? "tab" : "tab on", "aria-pressed": String(!short), data: { key: "ticket:original" }, onclick: () => prefs.set("ticketShort", false) }, "Original text")) : null,
    short ? h("div", {}, h("p", {}, ticket.short.what), h("p", { class: "muted" }, "Must be true when done:"), h("ul", {}, ticket.short.needed.map((n) => h("li", {}, n))))
      : md(ticket.description),
    t.link ? h("p", { class: "muted small" }, "Reported by " + person(ticket.reporter) + " · " + day(ticket.created))
      : h("p", { class: "muted small" }, "Written by you · " + day(ticket.created)),
    ticket.comments?.length ? fold("comments:" + t.key, `Comments (${ticket.comments.length})`, () => h("div", {}, ticket.comments.map((c, i) => ticketComment(t, c, i)))) : null);
}

// A comment in the tracker; the owner can answer it in person, after one confirmation.
function ticketComment(t, c, i) {
  const key = `comment:${t.key}:${i}`;
  const post = (text) => {
    dialog("Post this comment?", h("div", {}, h("p", {}, `It will be posted on ${t.key} in the tracker, under your name.`), h("blockquote", {}, text)), "Post my comment", async () => {
      const ok = await act({ type: "ticket.comment", task: t.key, text });
      if (ok) { closeReply(key); loadExtras(t.key).then(() => changed(), () => {}); }
      return ok;
    });
    return false;
  };
  return h("div", { class: "line-item comment" },
    h("p", {}, h("strong", {}, person(c.who)), h("span", { class: "muted" }, " · " + day(c.time)), state.open[key] ? null : replyButton(key, "Reply", "quiet on-hover")),
    h("p", {}, c.text),
    state.open[key] ? replyBox(key, { placeholder: "Your comment on " + t.key, label: "Post in the tracker", onSend: post }) : null);
}

function codeCard(p) {
  const v = prView(p.id);
  return h("article", { class: "row-item" }, h("div", { class: "grow" },
    h("div", { class: "title-line" }, h("a", { class: "title", href: changesOf(p.id) }, p.title), stateBadge(p)),
    h("div", { class: "meta" }, h("span", {}, p.kind), h("span", {}, prName(p)), h("span", {}, branches(p)),
      p.baseWarning ? h("span", { class: "warn" }, p.baseWarning) : null),
    h("div", {}, turnLine(v)), h("div", {}, reviewersLine(p))),
    h("div", { class: "actions" }, mergeControl(p)));
}

/**
 * The plan, and while it waits for the owner's yes a way to change it with one's own hands:
 * the text opens in a box, and what is saved is what gets built. Asking the assistant to change it stays in the chat.
 */
function planBody(t, running) {
  const key = "plan-edit:" + t.key;
  if (t.stage !== 0 || running) return md(t.plan);
  if (!state.open[key]) return [md(t.plan), h("div", { class: "row" },
    h("button", { onclick: () => { state.drafts[key] = t.plan; state.open[key] = true; changed(); } }, "Edit the plan"),
    h("span", { class: "muted small" }, "Or tell the assistant in the chat what to change."))];
  const close = () => { delete state.open[key]; delete state.drafts[key]; changed(); };
  const save = async () => {
    const text = (state.drafts[key] || "").trim();
    if (text && (text === t.plan.trim() || await act({ type: "task.plan", task: t.key, text }, "The plan is changed"))) close();
  };
  return h("div", { class: "reply-box plan-edit" },
    input(key, { rows: 8, "aria-label": "The plan", autofocus: true, onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); save(); } else if (e.key === "Escape") close(); } }),
    h("div", { class: "row" }, h("button", { class: "primary", onclick: save }, "Save the plan", " ", sendKeys()), h("button", { onclick: close }, "Cancel")));
}

function stageTrack(t) {
  const s = state.snap;
  const since = (i) => t.stageDates[i] && i <= t.stage ? day(t.stageDates[i]) : null;
  return [rail(s.stages.map((name, i) => [name, since(i)]), t.stage),
    // a phone has no room for six names: the stage reached is named under the line
    h("p", { class: "track-now phone-only" }, h("strong", {}, s.stages[t.stage]), since(t.stage) ? h("span", { class: "muted" }, " · " + since(t.stage)) : null)];
}

/** Closing a task removes its folder and local branch; what would be lost by that is said first. */
function closeTask(t) {
  const c = t.closing;
  dialog("Close " + t.key + "?", h("div", {}, h("p", { class: c.safe ? "" : "warn" }, c.text), h("p", { class: "muted" }, "The task leaves your lists; what was said in its chat stays.")),
    c.safe ? "Close the task" : "Close it and lose that work",
    () => act({ type: "task.close", task: t.key, ...(c.safe ? {} : { mode: "lose" }) }, "The task is closed"));
}

export function taskPage(key) {
  const t = task(key);
  if (!t) return empty("This task no longer exists.");
  if (state.watching !== "task:" + key) { state.watching = "task:" + key; watchTask(key); }
  const s = state.snap, v = taskView(key), x = state.extras[key], prs = prsOf(key);
  const writing = s.projects.find((p) => p.id === t.project)?.notes.find((n) => n.writing && n.task === key); // a document asked for from this page
  const siblings = newest(s.tasks.filter((o) => o.project === t.project && !o.closed)).sort(byTurn((o) => taskView(o.key).turn)); // what needs the owner comes first, then the newest
  const projectName = byId(s.projects, t.project)?.name || "Project", chatOpen = prefs.get("chatOpen", true);
  const list = h("nav", { class: "task-list", "aria-label": "Tasks of this project" },
    h("p", { class: "list-title" }, "Tasks of ", h("a", { href: "#/project/" + t.project }, projectName)),
    siblings.map((o) => h("a", { href: "#/task/" + o.key, "aria-current": o.key === key ? "page" : null, title: taskView(o.key).text },
      h("span", { class: "dot turn-dot-" + taskView(o.key).turn }), h("span", {}, h("span", { class: "muted" }, o.key), " ", o.title))));

  const head = h("header", { class: "page-head" },
    h("p", { class: "muted task-crumb" }, h("a", { href: "#/project/" + t.project }, projectName), " › ", keyLink(t.key, true), t.parentTitle && t.parentTitle !== projectName ? " · " + t.parentTitle : "",
      t.trackerState ? " · " + t.trackerState : "", t.assignee ? " · " + person(t.assignee) : ""), // what the tracker says
    h("div", { class: "head-line" }, h("h1", {}, t.title), h("span", { class: "row head-actions" },
      t.closing ? h("button", { class: "quiet", onclick: () => closeTask(t) }, "Close the task") : null,
      t.started && !writing && !documentOpen(t.project, key) ? writeDocument(t.project, key) : null, // a page action; its form opens under the head
      t.started && !chatOpen ? h("button", { class: "icon-button round desktop-only", title: "Show the chat", "aria-label": "Show the chat", onclick: () => prefs.set("chatOpen", true) }, icon("chat")) : null)),
    writing ? h("p", { class: "working", role: "status" }, h("span", { class: "dot working" }), `The assistant is writing “${writing.title}”…`)
      : t.started && documentOpen(t.project, key) ? writeDocument(t.project, key) : null);

  if (!t.started) {
    return h("div", { class: "task-layout no-chat" }, list, h("div", { class: "task-main" }, head, ticketCard(t, x), taskPulls(key),
      t.closed ? h("div", { class: "banner" }, "You closed this task before it was started.") : section("Start", reposNote("Tasks"), h("p", { class: "muted" }, "The assistant begins with a plan. You see the plan before any code is written."),
        h("div", { class: "row" }, withPicker("start:" + key,
          h("button", { class: "primary", onclick: () => act({ type: "task.start", task: key, ...picked("start:" + key) }) }, "Start with a plan")),
        s.queue.some((q) => q.task === key && q.when === "overnight") ? h("span", { class: "muted" }, "Queued for the night") :
          h("button", { class: "quiet", title: "The plan is written in the quiet hours, while Overnight work is on", onclick: () => act({ type: "task.night", task: key }) }, "Plan overnight")))));
  }

  const merged = prs.filter((p) => p.state === "merged").length;
  const drafts = prs.some((p) => p.state === "draft" && p.number > 0);
  const steps = t.steps || [];
  const running = v.running;
  const detail = h("div", { class: "task-main" }, head,
    h("p", { class: "phone-only" }, h("a", { class: "button", href: "#/task/" + key + "/chat" }, "Open the chat")),
    h("div", { class: "banner turn-" + v.turn }, turnMark(v.turn),
      v.actions.length ? h("ul", {}, v.actions.map((a) => h("li", {}, h("a", { href: actionLink(key, a) }, a.text)))) : h("p", {}, v.text, v.since ? " · " + span(v.since) : ""),
      v.problem && v.problem !== v.text && !v.actions.some((a) => a.text === v.problem) ? h("p", { class: "warn" }, "▲ " + v.problem) : null),
    prs.some((p) => p.conflict) ? h("div", { class: "row" }, fixConflicts(t)) : null,
    prs.map(publishBox),
    // the owner's yes to the plan: no code is written before it
    t.stage === 0 && t.plan && !running ? h("div", { class: "row" },
      withPicker("build:" + key, h("button", { class: "primary", onclick: () => act({ type: "task.build", task: key, ...picked("build:" + key) }) }, "Build this plan")),
      h("span", { class: "muted small" }, "No code is written before you agree.")) : null,
    // a first try that got no plan: asking again is one button
    t.stage === 0 && !t.plan && !running ? h("div", { class: "row" },
      withPicker("start:" + key, h("button", { class: "primary", onclick: () => act({ type: "task.start", task: key, ...picked("start:" + key) }) }, "Ask for the plan again"))) : null,
    stageTrack(t),
    t.stage === 1 && drafts ? h("p", { class: "muted" }, "Still at “Assistant works” because some pull requests are drafts on the code host.") : null,
    ticketCard(t, x),
    taskPulls(key, { skip: prs.map((p) => p.id) }), // the ones the Code section below does not show already
    section("Code", !prs.length ? empty("No code yet.")
      : merged === prs.length ? fold("code:" + key, "Everything is merged", () => h("div", {}, prs.map(codeCard))) : prs.map(codeCard)),
    // the rest is one click away: it is read now and then, not every time
    t.openItems?.length ? box("Open questions and blockers", [...t.openItems].sort((a, b) => (a.kind === "blocker" ? -1 : 1) - (b.kind === "blocker" ? -1 : 1)).map((o) =>
      h("p", { class: "line-item" }, h("strong", {}, o.kind === "blocker" ? "Blocker: " : "Question: "), o.text)),
      { key: "open:" + key, open: t.openItems.some((o) => o.kind === "blocker"), count: t.openItems.length, tone: t.openItems.some((o) => o.kind === "blocker") ? "warn" : "", pad: true }) : null,
    t.plan ? box("Plan", planBody(t, running), { key: "plan:" + key, open: t.stage === 0, pad: true }) : null,
    t.decisions?.length ? box("Decisions", h("ul", {}, t.decisions.map((d) => h("li", {}, d))), { key: "decisions:" + key, open: false, count: t.decisions.length, pad: true }) : null,
    t.documents?.length ? box("Documents", t.documents.map((d) => docRow(d)), { key: "docs:" + key, open: false, count: t.documents.length, pad: true }) : null,
    box("What the assistant did", [
      t.assistantNow && running ? h("p", { class: "line-item" }, "Now: " + t.assistantNow.text, h("span", { class: "muted" }, " · " + span(t.assistantNow.since))) : null,
      checksLine(t), notesWent(t.knowledgeNotes), t.checks?.notes?.length ? h("ul", {}, t.checks.notes.map((n) => h("li", { class: "muted" }, n))) : null,
      h("ol", { class: "steps" }, steps.slice(-6).reverse().map((st) => h("li", {}, st.text,
        h("span", { class: "muted" }, " · " + (st.state === "working" && !running ? "unfinished" : STEP[st.state] || st.state) + " · " + ago(st.time)))))],
      { key: "did:" + key, open: false, pad: true }));

  return h("div", { class: chatOpen ? "task-layout" : "task-layout no-chat" }, list, detail, chatOpen ? chatColumn(key) : null);
}

export function taskChatPage(key) {
  const t = task(key);
  if (!t) return empty("This task no longer exists.");
  if (state.watching !== "task:" + key) { state.watching = "task:" + key; watchTask(key); }
  return h("div", {}, h("header", { class: "page-head" }, h("h1", {}, t.title)), // the way back is the Back above the page
    chat("task:" + key, (text) => ({ type: "task.message", task: key, text })));
}

// --- changes of my own pull request ---

const NOTE = { new: "the assistant is on it", fixed: "fixed", answered: "answered", resolved: "resolved", posted: "posted on the code host", waiting: "posted when you publish this" };
const MINE = new Set(["posted", "waiting"]); // the owner's own comments for colleagues, not notes for the assistant

/**
 * What the owner wrote under a line. A note for reviewers is one paragraph that waits for the code host.
 * Everything else is a dialogue with the assistant: it answers, the owner replies again, closes it or opens it again.
 */
function noteBox(n) {
  if (MINE.has(n.status)) {
    return h("div", { class: "under note" },
      h("p", {}, h("strong", {}, "For reviewers"), h("span", { class: "muted" }, " · " + NOTE[n.status] + " · " + ago(n.time))), h("p", {}, n.text));
  }
  const key = "note-reply:" + n.id, replying = state.open[key], seen = "note-seen:" + n.id;
  const said = n.messages?.length ? n.messages : [{ from: "owner", text: n.text, time: n.time }];
  const toggle = (k) => () => { state.open[k] = !state.open[k]; changed(); };
  const stop = () => { delete state.drafts[key]; state.open[key] = false; changed(); };
  const reply = async () => {
    const text = (state.drafts[key] || "").trim();
    if (text && await act({ type: "note.reply", id: n.id, text })) stop();
  };
  if (n.status === "resolved" && !state.open[seen]) { // closed: one line, so it stays out of the way
    return h("div", { class: "under note resolved closed" },
      h("div", { class: "row between" },
        h("p", { class: "muted" }, h("span", { class: "turn-done" }, "✓ Resolved"), " · " + (n.text.length > 90 ? n.text.slice(0, 90) + "…" : n.text)),
        h("span", { class: "row" }, h("button", { class: "quiet", onclick: toggle(seen) }, "Show"), h("button", { class: "quiet", onclick: () => act({ type: "note.reopen", id: n.id }) }, "Reopen"))));
  }
  return h("div", { class: "under note" + (n.status === "resolved" ? " resolved" : "") },
    said.map((m) => h("div", { class: "said said-" + m.from },
      h("p", { class: "who" }, m.from === "owner" ? h("strong", {}, "You") : h("strong", { class: "with-icon" }, icon("spark"), "Assistant"), h("span", { class: "muted" }, " · " + ago(m.time))),
      h("p", { class: "words" }, m.text))),
    n.status === "new" ? h("p", { class: "working", role: "status" }, h("span", { class: "src src-spark" }, icon("spark")), "The assistant is answering…") : null,
    replying ? input(key, { rows: 2, placeholder: "Your reply", "aria-label": "Your reply to the assistant", autofocus: true, onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); reply(); } } }) : null,
    h("div", { class: "row" },
      replying ? [h("button", { class: "primary", onclick: reply }, "Reply ", sendKeys()), h("button", { class: "quiet", onclick: stop }, "Cancel")]
        : n.status === "resolved" ? [h("span", { class: "turn-done" }, "✓ Resolved"), h("button", { onclick: () => act({ type: "note.reopen", id: n.id }) }, "Reopen"), h("button", { class: "quiet", onclick: toggle(seen) }, "Hide")]
          : [h("button", { onclick: toggle(key) }, "Reply"), h("button", { onclick: () => act({ type: "note.resolve", id: n.id }, "Resolved") }, "Resolve")]));
}

function threadBox(th) {
  const key = "reply:" + th.id, editing = state.open[key];
  const publish = (text) => {
    dialog("Publish this reply?",
      h("div", {}, h("p", {}, `It will be posted in the thread on ${pr(th.pr)?.host || "the code host"}, under your name.`), h("blockquote", {}, text)),
      "Publish the reply", async () => {
        const ok = await act({ type: "thread.publish", id: th.id, text }, isOwn() ? "Your reply is posted" : undefined);
        if (ok) closeReply(key);
        return ok;
      });
    return false; // the box stays until the reply is confirmed
  };
  const of = pr(th.pr);
  // A reply that speaks of a fix the pull request does not have yet goes out only with the push of that fix.
  const pushAndPost = (text) => {
    dialog("Push the fix and publish this reply?",
      h("div", {}, h("p", {}, `The fix is pushed to ${of?.head || "the pull request's branch"}, then the reply is posted on ${of?.host || "the code host"}, under your name.`), h("blockquote", {}, text)),
      "Push and reply", async () => {
        const ok = await act({ type: "thread.pushReply", id: th.id, text }, isOwn() ? "The fix is pushed and your reply is posted" : undefined);
        if (ok) closeReply(key);
        return ok;
      });
    return false;
  };
  const send = th.fixPending ? pushAndPost : publish;
  const mine = () => { const text = (state.drafts[key] ?? th.draftReply).trim(); if (text) send(text); };
  // The comment goes to the assistant of the task that holds the pull request: to talk it over, or to fix it one of two ways.
  const hand = (mode, said) => async () => {
    const ok = await act({ type: "thread.work", id: th.id, mode }, said);
    if (ok && mode === "discuss") location.hash = "#/task/" + of.task + "/chat";
  };
  const work = of?.task ? [
    h("button", { onclick: hand("discuss", "The assistant reads it and answers in the task's chat") }, "Discuss"),
    h("button", { onclick: hand("quick", "The assistant fixes it, without the second review") }, "Fix quickly"),
    h("button", { onclick: hand("full", "The assistant fixes it, tests it and has it reviewed") }, "Fix and check")] : null;
  return h("div", { class: "under thread", id: "thread-" + th.id, tabindex: "-1" },
    (th.earlier || []).map((c) => h("div", { class: "said said-earlier" },
      h("p", { class: "who" }, h("strong", {}, person(c.person)), h("span", { class: "muted" }, " · " + ago(c.time))), h("p", { class: "words" }, c.text))),
    h("p", {}, h("strong", {}, person(th.person)), h("span", { class: "muted" }, " · " + ago(th.time))), h("p", { class: "words" }, th.text),
    th.status === "open" && th.draftReply ? h("div", {},
      h("p", { class: "muted" }, "The assistant drafted this reply", th.fixPending ? h("span", { class: "fix-pending" }, " · fix not pushed yet") : ":"),
      editing ? input(key, { rows: 4, value: th.draftReply, "aria-label": "Your reply", onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); mine(); } } }) : h("blockquote", {}, th.draftReply),
      h("div", { class: "row" },
        editing ? h("button", { class: "primary", onclick: mine }, th.fixPending ? "Push fix and reply " : "Publish my version ", sendKeys())
          : h("button", { class: "primary", onclick: () => send(th.draftReply) }, th.fixPending ? "Push fix and reply" : "Publish as it is"),
        h("button", { onclick: () => { state.open[key] = !editing; changed(); } }, editing ? "Cancel editing" : "Edit first"),
        h("button", { onclick: () => act({ type: "thread.skip", id: th.id }) }, "Do not reply")))
      : th.status === "open" ? (editing ? replyBox(key, { placeholder: "Your reply to " + person(th.person), label: "Publish my reply", onSend: publish })
        : h("div", { class: "row" }, replyButton(key, "Reply", "button primary"), work,
          h("button", { onclick: () => act({ type: "thread.skip", id: th.id }, "Left unanswered until somebody writes there again") }, "Do not reply"),
          hostLink(th.link, of?.host)))
        : h("p", { class: "muted" }, th.status === "published" ? "You published: " + th.ownerReply : th.status === "skipped" ? "You decided not to reply." : "You already replied: " + th.ownerReply));
}

/**
 * While the assistant still has a pull request in its hands: one plaque that says so and what exactly
 * happens now — the running agent, a question it waits on, or its place in the queue.
 */
function workingPlaque(p, t) {
  const s = state.snap;
  const agent = s.assistant.agents.find((g) => g.task === p.task);
  const question = s.questions.find((q) => q.task === p.task && q.status === "open");
  const queued = s.queue.find((q) => q.task === p.task);
  const last = t?.steps?.[t.steps.length - 1];
  if (agent) return h("div", { class: "banner plaque" }, h("span", { class: "dot working" }),
    h("div", {}, h("p", {}, h("strong", {}, "The assistant is working on this")), h("p", { class: "muted" }, agent.text + " · " + span(agent.since))));
  if (question) return h("div", { class: "banner plaque turn-mine" }, h("span", { class: "dot turn-dot-mine" }),
    h("div", { class: "grow" }, h("p", {}, h("strong", {}, "The assistant waits for your answer")), h("p", { class: "muted" }, question.text)),
    h("a", { class: "button primary", href: "#/" }, "Answer"));
  return h("div", { class: "banner plaque" }, h("span", { class: "dot" }),
    h("div", {}, h("p", {}, h("strong", {}, queued ? "The assistant has this in its queue" : "The assistant has not finished this")),
      h("p", { class: "muted" }, queued ? queued.text : last ? "Last: " + last.text + " · " + ago(last.time) : "Nothing is running for it right now.")));
}

/** Reviewers are asked for a published pull request that is neither a draft nor merged. */
const canAsk = (p) => p.number > 0 && p.state !== "draft" && p.state !== "merged";

function askReview(p) {
  const key = "reviewers:" + p.id, own = isOwn(), there = p.host || "the code host";
  // people who reviewed in this repository before: one click puts them in
  const known = [...new Set(state.snap.pullRequests.filter((x) => x.repo === p.repo).flatMap((x) => (x.reviewers || []).map((r) => r.person)))]
    .filter((who) => !(p.reviewers || []).some((r) => r.person === who && r.verdict === "silent")).slice(0, 8);
  const open = () => {
    const box = input(key, { type: "text", id: "ask-reviewers", "aria-label": "Who to ask", placeholder: own ? "Logins, separated by spaces" : "First names or logins", maxlength: "300", autofocus: true }, "input");
    const add = (who) => { box.value = (box.value.trim() + " " + who).trim(); state.drafts[key] = box.value; box.focus(); };
    dialog("Ask for a review", h("div", { class: "record" },
      h("p", {}, h("strong", {}, p.title), " — ", prName(p)),
      h("label", { for: "ask-reviewers" }, own ? `Their logins on ${there}` : "Who should review it"), box,
      known.length ? h("p", { class: "row" }, h("span", { class: "muted small" }, "Reviewed here before:"), known.map((who) => h("button", { class: "quiet", type: "button", onclick: () => add(who) }, person(who)))) : null,
      h("p", { class: "muted small" }, `They are asked under your name. Nobody is guessed: a name ${there} does not know is refused.`)),
    "Ask them", async () => {
      const text = (state.drafts[key] || "").trim();
      if (!text) return false;
      const ok = await act({ type: "pr.addReviewers", pr: p.id, text }, "Asked for a review");
      if (ok) delete state.drafts[key];
      return ok;
    });
  };
  return h("button", { class: "quiet", onclick: open }, p.reviewers?.length ? "Ask someone else" : "Ask for a review");
}

export function changesPage(id, query) {
  const s = state.snap, p = pr(id);
  if (!p) return empty("This pull request no longer exists.");
  if (state.diffs[id] === undefined) loadDiff(id);
  const v = prView(id), t = task(p.task), siblings = p.task ? prsOf(p.task) : [p]; // without a task a pull request stands alone
  const notes = s.lineNotes.filter((n) => n.pr === id), threads = s.reviewerThreads.filter((x) => x.pr === id);
  const files = state.diffs[id], nothing = Array.isArray(files) && !files.length;
  // Open comments in the order of the code: file by file as the changes list them, line by line. One that sits on no line shown here is listed on its own.
  const order = Array.isArray(files) ? files.map((f) => f.name) : [];
  const onShownLine = (x) => x.line > 0 && Array.isArray(files) && files.some((f) => f.name === x.file && f.lines.some((l) => l.new === x.line));
  const openThreads = threads.filter((x) => x.status === "open")
    .sort((a, b) => (order.indexOf(a.file) >>> 0) - (order.indexOf(b.file) >>> 0) || a.line - b.line);
  const placed = openThreads.filter(onShownLine), unplaced = openThreads.filter((x) => !onShownLine(x));
  const local = p.number === 0;
  const there = p.host || "the code host";

  if (query.thread && state.scrolled !== id + query.thread) scrollToThread(id, query.thread);

  // What is settled (a resolved note, a reviewer's comment that got its answer) stays out of the code until the owner asks for it.
  const settledNotes = notes.filter((n) => n.status === "resolved"), settledThreads = threads.filter((x) => x.status !== "open");
  const settled = settledNotes.length + settledThreads.length, showSettled = prefs.get("showSettled", false);
  const shownNotes = showSettled ? notes : notes.filter((n) => !settledNotes.includes(n));
  const shownThreads = showSettled || query.thread ? threads : threads.filter((x) => !settledThreads.includes(x)); // a link to one comment shows it whatever its state
  const prConv = "pr:" + id; // questions about a published pull request's lines, task or not
  if (!local) followConversation(prConv);
  const under = (file, line, side) => [
    shownThreads.filter((x) => x.file === file && x.line === line && side === "new").map(threadBox),
    shownNotes.filter((n) => n.file === file && n.line === line && n.side === side).map(noteBox),
    local ? null : askedUnder(prConv, file, line, side),
  ];
  const aboveCode = !settled ? null : h("p", { class: "muted small row" }, [
    h("span", {}, [settledNotes.length ? settledNotes.length + " resolved" : "", settledThreads.length ? settledThreads.length + " answered" : ""].filter(Boolean).join(" and "),
      settled === 1 ? " comment is " : " comments are ", showSettled ? "shown." : "hidden."),
    h("button", { class: "quiet", onclick: () => { prefs.set("showSettled", !showSettled); } }, showSettled ? (settled === 1 ? "Hide it" : "Hide them") : (settled === 1 ? "Show it" : "Show them"))]);
  const editor = (file, line, side, code) => {
    const key = `note:${id}:${file}:${line}`;
    const close = () => { delete state.drafts[key]; state.open.editor = null; changed(); };
    // With the assistant, task or not: on a local branch the dialogue is a note under the line; once published, a question in the pull request's
    // own conversation, shown under the line it quotes. The assistant only reads.
    const discuss = async () => {
      const text = (state.drafts[key] || "").trim();
      if (!text) return;
      if (local) {
        if (await act({ type: "note.add", pr: id, file, line, side, text })) { close(); prefs.set("noteHintSeen", true); }
        return;
      }
      close();
      send(prConv, { type: "pr.ask", pr: id, text: lineQuote(file, line, side, code, text) });
    };
    // For people: it goes to the code host, so it needs a published pull request and one confirmation.
    const comment = async () => {
      const text = (state.drafts[key] || "").trim();
      if (!text) return;
      if (local && isOwn()) { // with one's own data the owner publishes the branch, so nothing can wait to be posted with it
        notice(`This branch is not published yet. Publish it first, then post your comment on ${there}.`, "warn");
        return;
      }
      if (local) { // nothing leaves the machine yet: it is posted with the branch, on the owner's Approve
        if (await act({ type: "line.comment", pr: id, file, line, side, text }, "Kept. It is posted when you publish this branch")) close();
        return;
      }
      dialog("Post this comment?", h("div", {}, h("p", {}, `It will be posted on ${there} under your name, on line ${line} of ${file}.`), h("blockquote", {}, text)), "Post my comment", async () => {
        const ok = await act({ type: "line.comment", pr: id, file, line, side, text }, isOwn() ? "Your comment is posted" : undefined);
        if (ok) close();
        return ok;
      });
    };
    // Both, always: the button says where the words go. On a local branch only the assistant can answer yet, so asking it comes first.
    const first = local ? discuss : comment;
    const askButton = h("button", { class: local ? "primary with-icon button" : "with-icon button", onclick: discuss }, icon("spark"), "Ask the assistant", local ? [" ", sendKeys()] : null);
    const postButton = h("button", { class: local ? "" : "primary", onclick: comment }, local && !isOwn() ? `Post on ${there} with the branch` : `Post on ${there}`, local ? null : [" ", sendKeys()]);
    return h("div", { class: "under editor" },
      input(key, { rows: 3, placeholder: "Your comment, or a question for the assistant", "aria-label": `Comment on line ${line}`, autofocus: true,
        onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); first(); } } }),
      h("div", { class: "row" }, local ? [askButton, postButton] : [postButton, askButton],
        h("button", { class: "quiet", onclick: close }, "Close")));
  };

  const toApprove = (x) => x.state === "ready" || x.unpublished === "ready"; // a local branch, or new commits of a published one
  const ready = siblings.filter(toApprove);
  const unfixed = siblings.reduce((n, x) => n + (prView(x.id).unfixedNotes || 0), 0);
  // The app publishes nothing, with the test data as with one's own: the owner's yes is recorded and the command to push is handed over.
  const approve = () => dialog("Approve these changes?",
    h("div", {}, h("p", {}, "The app pushes nothing. After your yes you get the exact command to publish the branch yourself."),
      h("ul", {}, ready.map((x) => h("li", {}, h("strong", {}, x.title), " — ", x.repo, ", ", branches(x))))),
    "Approve", async () => { const ok = await act({ type: "task.approve", task: p.task }); if (ok) location.hash = "#/task/" + p.task; return ok; }); // the command is at the top of the task

  const tests = query.tab === "tests";
  const tab = (on, href, label) => h("a", { class: on ? "tab on" : "tab", href, "aria-current": on ? "page" : null }, label);
  const checks = checkList(p), states = (p.ci?.checks || []).map((c) => c.state), failed = (p.ci?.checks || []).filter((c) => c.state === "fail"), failing = failed.length;
  const checksNote = p.ci?.rerunning ? "asked to run again" : failing ? `${failing} failing` : states.includes("running") ? "running" : states.length ? "all passed" : local ? "start when it is published" : p.ci?.state === "unknown" ? "not readable with this token" : "none ran";
  const other = (x) => h("a", { class: x.id === id ? "pr-tab on" : "pr-tab", href: changesOf(x.id), "aria-current": x.id === id ? "page" : null },
    h("strong", {}, x.kind[0].toUpperCase() + x.kind.slice(1)), h("span", { class: "muted" }, x.repo), stateBadge(x));

  return h("div", { class: "changes" },
    h("header", { class: "page-head" },
      ticketLine(p),
      h("div", { class: "title-row" }, h("h1", {}, p.title), stateBadge(p), hostLink(p.link, p.host)),
      h("p", { class: "muted" }, prName(p), " · " + branches(p), p.baseWarning ? h("span", { class: "warn" }, " · " + p.baseWarning) : null),
      prActions(p, [rerunControl(p), testControl(p)]),
      p.reviewers?.length || canAsk(p) ? h("p", { class: "muted small row" }, p.reviewers?.length ? h("span", {}, "Reviewers: ", reviewersLine(p)) : null, canAsk(p) ? askReview(p) : null) : null,
      botsLine(p) ? h("p", { class: "muted small" }, botsLine(p)) : null),
    siblings.length > 1 ? h("nav", { class: "pr-tabs", "aria-label": "Pull requests of this task" }, siblings.map(other)) : null,
    v.turn === "assistant" ? workingPlaque(p, t) : h("div", { class: "banner with-action turn-" + v.turn },
      h("span", { class: "grow" }, turnLine(v), v.mergeBlock ? h("span", { class: "muted" }, " · " + v.mergeBlock) : null),
      failed.length && p.task ? h("button", { onclick: () => act({ type: "task.message", task: p.task, text: `On ${prName(p)} ${failed.map((c) => `the check “${c.name}” fails${c.detail ? ": " + c.detail : ""}`).join("; ")} Find the cause and fix it.` }, "Sent to the assistant") }, "Ask the assistant to fix it") : null),
    // nothing is written yet: the plaque is the whole page, there is nothing else to read or press
    publishBox(p),
    v.turn === "assistant" && (nothing || files === undefined || files === "loading") ? null : [
    asksFull(p),
    p.description ? box("Description", md(p.description), { key: "desc:" + id, open: false, pad: true }) : null,
    commitList(p),
    box("Checks", [checks.length ? checks : h("p", { class: "fact muted" }, local ? "They start when it is published." : "No checks ran on the code host."), t && checksLine(t) ? h("p", { class: "fact" }, checksLine(t)) : null, testReport(p)],
      { key: "checks:" + id, open: failing > 0 || !!p.tested, note: [checksRunning(p), checksRunning(p) ? " " : null, checksNote], tone: failing && !p.ci?.rerunning ? "warn" : checksNote === "all passed" ? "ok" : "", pad: true }),
    p.task ? h("div", { class: "tabs" }, tab(!tests, changesOf(id), "Changes"), tab(tests, changesOf(id) + "?tab=tests", "Tests")) : null,
    tests && p.task ? testsTab(p, t) : [
      openThreads.length ? commentsLine(id, openThreads.length, placed, unplaced) : null,
      nothing ? empty(p.state === "draft" && !p.yours ? "The assistant has not written anything here yet. The changes appear as soon as it has." : "This pull request has no changes to show.") : [
        local && !prefs.get("noteHintSeen", false) && Array.isArray(files) ? h("p", { class: "hint" }, "Select any line to comment on it. The assistant answers under the line.") : null,
        Array.isArray(files) ? aboveCode : null,
        diffView(id, files, { under, editor, code: (ask) => openCode(id, ask), marked: (file) => shownNotes.some((n) => n.file === file) || shownThreads.some((x) => x.file === file),
          comments: commentsUnder(openThreads), onTalk: (path) => { const x = openThreads.find((t) => t.file === path); if (x) { jumpToFile(id, x.file); scrollToThread(id, x.id); } } })],
    ],
    h("footer", { class: "bottom-bar" },
      unfixed ? h("span", { class: "muted" }, unfixed === 1 ? "The assistant is still fixing one note." : `The assistant is still fixing ${unfixed} notes.`) : null,
      toApprove(p) && p.approved ? h("span", { class: "muted" }, "You approved this; the command to publish it is above.") : null,
      p.toPush ? h("span", { class: "muted" }, toPushLine(p)) : null,
      toApprove(p) && !p.approved ? h("button", { class: "primary", disabled: unfixed > 0, onclick: approve }, "Approve") : null,
      local ? conflictControl(p) : null)]);
}

// --- the tests of a pull request: on the code host, the assistant's own, and clicked through ---

const RUN = { passed: ["✓", "ci-ok", "passed"], failed: ["✕", "ci-fail", "failed"], running: ["●", "ci-running", "is being recorded since"], signin: ["○", "ci-fail", "stopped at a sign-in page"] };

function scenarioRow(sc) {
  const last = [...(sc.runs || [])].sort((a, b) => new Date(b.started) - new Date(a.started))[0];
  const [glyph, cls, word] = last ? RUN[last.status] || ["○", "muted", last.status] : ["○", "muted", "not run yet"];
  return h("article", { class: "pr-row" }, h("span", { class: "src ci " + cls, "aria-hidden": "true" }, glyph),
    h("div", { class: "grow" },
      h("p", { class: "title" }, sc.title),
      h("div", { class: "meta" }, h("span", {}, last ? `${word} ${ago(last.started)}` : word), h("span", {}, sc.target), sc.reason ? h("span", {}, sc.reason) : null),
      last?.error ? h("p", { class: "warn" }, last.error) : null,
      fold("scenario:" + sc.id, "Steps and what to expect", () => h("div", {},
        h("ol", {}, sc.steps.map((x) => h("li", {}, x))),
        h("p", { class: "muted" }, "Expected:"), h("ul", {}, sc.expected.map((x) => h("li", {}, x))),
        last?.steps?.length ? [h("p", { class: "muted" }, "The last run:"), last.steps.map((st) =>
          h("p", { class: "fact" }, h("span", { class: st.ok ? "ci ci-ok" : "ci ci-fail", "aria-hidden": "true" }, st.ok ? "✓" : "✕"), " ", st.text))] : null))));
}

function testsTab(p, t) {
  const scenarios = state.snap.uiScenarios?.[p.task] || [], checks = checkList(p), notes = t?.checks?.notes || [];
  return h("div", {},
    box("Checks on the code host", checks.length ? checks : h("p", { class: "fact muted" }, p.number ? "No checks ran for this pull request." : "They start when the pull request is published."), { pad: true }),
    box("The assistant's own tests", t && checksLine(t) ? [h("p", { class: "fact" }, checksLine(t)), notes.length ? h("ul", {}, notes.map((n) => h("li", { class: "muted" }, n))) : null]
      : h("p", { class: "fact muted" }, "The assistant has not run tests for this task yet."), { pad: true }),
    box("Clicked through in the app", scenarios.length ? scenarios.map(scenarioRow) : h("p", { class: "fact muted pad" }, "No scenarios for this task yet."), { count: scenarios.length || null }));
}

/** How many open comments sit at a path: on the file itself, or anywhere under a folder (a path ending in "/", or one that is no file). */
export const commentsUnder = (threads) => (path) => threads.filter((x) => x.file === path || x.file.startsWith(path.endsWith("/") ? path : path + "/")).length;

/**
 * Above the code: who waits for whom and what was said. Each open comment is a reviewer's last word, so it
 * waits for the owner's reply; it is named in one clamped line with who wrote it and a way to it ("see" goes
 * to its line, one on no line shown here keeps its file and its link to the code host). "next ›" goes through
 * those in the code in the order of the code.
 */
function commentsLine(id, n, placed, unplaced) {
  const next = () => {
    const at = placed.findIndex((x) => x.id === state.nextThread?.[id]);
    const th = placed[(at + 1) % placed.length];
    state.nextThread = { ...state.nextThread, [id]: th.id };
    scrollToThread(id, th.id);
  };
  const said = (x) => h("li", { class: "said" }, h("strong", {}, person(x.person)), ": " + x.text + " ",
    placed.includes(x) ? h("a", { href: changesOf(id, x.id), onclick: (e) => { e.preventDefault(); scrollToThread(id, x.id); } }, "see")
      : [x.file ? h("span", { class: "muted" }, x.file + " ") : null, hostLink(x.link, pr(x.pr)?.host)]);
  return h("div", { class: "comments-line" },
    h("p", { class: "muted small row" }, h("span", {}, (n === 1 ? "1 open comment" : `${n} open comments`) + " · waiting for your reply"),
      placed.length ? h("button", { class: "quiet", onclick: next, "aria-label": "Go to the next open comment" }, "next ›") : null),
    h("ul", { class: "said-list small" }, [...placed, ...unplaced].map(said)));
}

function scrollToThread(id, thread) {
  state.scrolled = id + thread;
  let tries = 0;
  const look = setInterval(() => { // looked for every 250 ms, up to about 5 seconds
    const el = document.getElementById("thread-" + thread);
    if (el) { el.scrollIntoView({ block: "center" }); flash(el); el.focus({ preventScroll: true }); }
    if (el || ++tries >= 20) clearInterval(look);
  }, 250);
}

// --- review of a colleague's pull request ---

export function reviewPage(id) {
  const s = state.snap, r = byId(s.reviewRequests, id);
  if (!r) { // answered or closed since the link was made: no dead end, the way to the code host stays
    const seen = reviewSeen(id);
    return h("div", {}, empty("It no longer waits for your review."), seen ? h("p", { class: "muted" }, link(seen.link, (seen.name || "The pull request") + " on " + (seen.host || "the code host") + " ↗")) : null);
  }
  const conv = "review:" + id, own = isOwn(), there = r.host || "the code host";
  if (state.watching !== conv) { state.watching = conv; watchConversation(conv, 4000, 30000); }
  if (state.diffs[id] === undefined) loadDiff(id);
  const files = Array.isArray(state.diffs[id]) ? state.diffs[id] : [];
  const onLine = (d) => d.file && files.some((f) => f.name === d.file && f.lines.some((l) => l.new === d.line));
  const whole = r.drafts.filter((d) => !onLine(d)), assistants = r.drafts.filter((d) => !d.mine).length;
  const start = (label, main) => withPicker("review:" + id, h("button", { class: main ? "primary" : "", onclick: () => act({ type: "review.start", id, ...picked("review:" + id) }) }, label));
  const draftBox = (d) => {
    const key = "draft-edit:" + d.id;
    if (state.open[key]) return h("div", { class: "under note" }, replyBox(key, { placeholder: "Your comment", label: "Save", note: "Posted under your name when you send the review.",
      onSend: (text) => act({ type: "review.editDraft", id, draft: d.id, text }) }));
    return h("div", { class: "under note" }, h("p", {}, h("strong", {}, d.mine ? "Your comment" : "Drafted by the assistant"), h("span", { class: "muted" }, " · not posted yet")), h("p", {}, d.text),
      r.verdict ? null : h("div", { class: "row" },
        h("button", { onclick: () => { state.drafts[key] = d.text; state.open[key] = true; changed(); } }, "Edit"),
        h("button", { class: "quiet", onclick: () => act({ type: "review.dropDraft", id, draft: d.id }) }, "Drop")));
  };
  // A line of the diff opens a box for the owner's own comment; the same words can go to the assistant as a question instead.
  const editor = r.verdict ? null : (file, line, side, code) => {
    const key = `review-line:${id}:${file}:${line}`;
    const close = () => { delete state.drafts[key]; state.open.editor = null; changed(); };
    const add = async () => {
      const text = (state.drafts[key] || "").trim();
      if (text && await act({ type: "review.comment", id, file, line, side, text })) close();
    };
    // whether or not the assistant reviewed it: it reads the code and answers under the line
    const ask = () => {
      const text = (state.drafts[key] || "").trim();
      if (!text) return;
      send(conv, { type: "review.ask", id, text: lineQuote(file, line, side, code, text) });
      close();
    };
    return h("div", { class: "under editor" },
      input(key, { rows: 3, placeholder: "Your comment, or a question for the assistant", "aria-label": `Comment on line ${line}`, autofocus: true, onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); add(); } } }),
      h("div", { class: "row" },
        h("button", { class: "primary", onclick: add, title: `Posted on ${there} under your name when you send the review` }, "Add to my review ", sendKeys()),
        h("button", { class: "with-icon button", onclick: ask }, icon("spark"), "Ask the assistant"),
        h("button", { class: "quiet", onclick: close }, "Close")));
  };

  const verdict = (kind) => {
    const key = "verdict:" + id + kind, include = "include:" + id + kind;
    if (state.drafts[key] === undefined && kind === "changes") state.drafts[key] = r.summaryForAuthor || "";
    if (state.open[include] === undefined) state.open[include] = kind !== "approve";
    const box = h("input", { type: "checkbox", checked: state.open[include], onchange: (e) => { state.open[include] = e.target.checked; } });
    dialog(kind === "approve" ? "Approve this pull request?" : kind === "changes" ? "Request changes?" : "Post your comments?",
      h("div", {}, h("p", {}, kind === "comment" ? `Your comments on ${prName(r)} will be posted on ${there} under your name. You neither approve nor request changes yet.` : `Your review of ${prName(r)} will be posted on ${there} under your name.`),
        h("label", {}, "A note to the author (optional)", input(key, { rows: 4 })),
        r.drafts.length ? h("label", { class: "switch" }, box, r.drafts.length === 1 ? " Include the comment on the code" : ` Include the ${r.drafts.length} comments on the code`) : null),
      kind === "approve" ? "Approve" : kind === "changes" ? "Request changes" : "Post the comments",
      async () => {
        const ok = await act({ type: "review.submit", id, verdict: kind, text: (state.drafts[key] || "").trim(), includeDrafts: box.checked }, own ? "Your review is posted" : undefined);
        if (ok) delete state.drafts[key];
        return ok;
      });
  };

  return h("div", { class: "changes" },
    h("header", { class: "page-head" },
      h("p", { class: "muted" }, `${prName(r)} · by ${person(r.author)} · ${branches(r)}`, (r.tickets || []).map((k) => [" · ", keyLink(k)])),
      h("div", { class: "title-row" }, h("h1", {}, r.title), hostLink(r.link, r.host)), r.explanation ? h("p", {}, r.explanation) : null, notesWent(r.knowledgeNotes)),
    r.description ? box("Description", md(r.description), { key: "desc:" + id, open: false, pad: true }) : null,
    r.verdict ? h("div", { class: "banner" }, r.verdict.kind === "approve" ? "You approved this pull request " : "You asked for changes ", ago(r.verdict.time), ".")
      : [own ? h("div", { class: "banner turn-mine" }, h("span", { class: "grow" }, h("strong", {}, person(r.author) + " asks for your review"),
        h("span", { class: "muted" }, " · asked " + ago(r.time) + ". Select a line to comment on it; nothing is posted until you send the review."))) : null,
      section("The assistant's review",
        r.status === "new" ? h("div", {}, h("p", { class: "muted" }, "The assistant only prepares drafts. Nothing is published without you."), h("div", { class: "row" }, start("Ask the assistant for a review", true)))
          : r.status === "working" ? h("div", { class: "row" }, h("p", { class: "working grow", role: "status" }, "The assistant is reading the changes…"),
            h("button", { onclick: () => act({ type: "assistant.stop", id: conv }) }, "Stop"))
            : [r.status === "error" ? h("div", { class: "row" }, h("p", { class: "warn grow" }, "The assistant did not finish its review."), start("Try again", true)) : null,
              r.stale ? h("div", { class: "row" }, h("p", { class: "warn grow" }, "New commits arrived since the assistant read this. Its comments for the earlier commit are held back."), start("Review the new commits", true)) : null,
              chat(conv, (text) => ({ type: "review.ask", id, text }), { placeholder: "Ask about this pull request" }),
              r.status === "ready" && !r.stale ? h("div", { class: "row" },
                assistants ? null : h("button", { onclick: () => send(conv, { type: "review.ask", id, text: "Lay your remarks out as comments on the lines of the code." }) }, "Lay the remarks out by line"),
                start("Review again", false)) : null])],
    section("Tests", [h("div", { class: "row" }, h("p", { class: "muted grow" }, "The assistant runs the project's tests and lint on its latest commit, in a folder of its own. Nothing is pushed or posted."), testControl(r)), testReport(r)]),
    whole.length ? section("Comments on the whole pull request", whole.map(draftBox)) : null,
    section("Changes", [diffView(id, state.diffs[id], {
      under: (file, line, side) => [r.drafts.filter((d) => d.file === file && d.line === line && (d.side || "new") === side).map(draftBox), askedUnder(conv, file, line, side)],
      editor, code: (ask) => openCode(id, ask), marked: (file) => r.drafts.some((d) => d.file === file),
    })]),
    !r.verdict && Array.isArray(state.diffs[id]) ? h("footer", { class: "bottom-bar" },
      r.drafts.length ? h("button", { class: "quiet", onclick: () => verdict("comment") }, r.drafts.length === 1 ? "Post the comment only" : `Post the ${r.drafts.length} comments only`) : null,
      h("button", { onclick: () => verdict("changes") }, "Request changes"), h("button", { class: "primary", onclick: () => verdict("approve") }, "Approve")) : null);
}
