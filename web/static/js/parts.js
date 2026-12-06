// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Pieces shared by several pages.
import { h, ago, span, clock, day, dayName, link, firstParagraph, md, icon, mark, MAC, flash } from "./dom.js";
import { state, act, send, changed, prefs, person, pr as prById, prView, task, taskView, dialog, notice, pendingFor, conversationOf, isOwn, applyCode } from "./store.js";
import { attachTools, attachedRow, takeAttached, giveBack, takeFiles, sentFiles } from "./attach.js";
import { selectedName, openCode } from "./code.js";
import { fileTree, asTree, treeView, folderCount } from "./filetree.js";
import { lineAsks } from "./lineask.js";

/** The name as a logo: "SlackOFF", the ending in round orange capitals. */
export function logo(name) {
  const off = /off$/i.test(name) ? 3 : 0;
  return h("a", { class: "brand", href: "#/", "aria-label": name }, name.slice(0, name.length - off), off ? h("span", { class: "off" }, name.slice(-off).toUpperCase()) : null);
}

export const TURN = {
  mine: ["●", "Your turn"],
  assistant: ["◐", "Assistant"],
  colleagues: ["○", "Colleagues"],
  decision: ["◇", "Decision"],
  problem: ["▲", "Problem"],
  not_started: ["·", "Not started"],
  idle: ["–", "Idle"],
  done: ["✓", "Done"],
};

// The order of a list sorted by state: what is broken or waits for the owner first, what nobody has to touch last.
const TURN_ORDER = ["problem", "mine", "decision", "assistant", "colleagues", "not_started", "idle", "done"];
/** A comparison for `sort`: `turnOf` gives the turn of one item. Items of one state keep their order. */
export const byTurn = (turnOf) => (a, b) => TURN_ORDER.indexOf(turnOf(a)) - TURN_ORDER.indexOf(turnOf(b));

export function turnMark(turn) {
  const [glyph, word] = TURN[turn] || TURN.idle;
  return h("span", { class: "turn turn-" + turn }, h("span", { class: "glyph", "aria-hidden": "true" }, glyph), " ", word);
}

/**
 * Stages as a line with a stop for each: what is behind is filled, a dot stands where things are.
 * `stops` are [name, note]; `at` is the stop reached, or null for a picture in which the dot travels.
 */
export function rail(stops, at = null) {
  const el = h("ol", { class: "track" + (at === null ? " travelling" : ""), "aria-label": "Stages" },
    h("span", { class: "track-passed", "aria-hidden": "true" }), at === null ? h("span", { class: "runner", "aria-hidden": "true" }) : null,
    stops.map(([name, note], i) => h("li", { class: "stop" + (at === null ? " s" + i : i < at ? " past" : i === at ? " now" : ""), "aria-current": i === at ? "step" : null },
      h("span", { class: "stop-name" }, name), note ? h("span", { class: "muted small" }, note) : null)));
  el.style.setProperty("--n", stops.length); // set from the script: the page allows no inline styles
  el.style.setProperty("--at", at ?? 0);
  return el;
}

/** "Waiting for Tomas Lind · 2 days" */
export function turnLine(view) {
  const word = (TURN[view.turn] || TURN.idle)[1];
  return h("span", { class: "turn-line" }, turnMark(view.turn), " ", h("span", { class: "muted" }, view.text === word ? "" : view.text, view.since ? " · " + span(view.since) : ""));
}

/** "main ← feature": the branch it merges into first, as the code host shows it. */
export const branches = (p) => `${p.base} ← ${p.head}`;

export function section(title, ...children) {
  return h("section", { class: "block" }, title ? h("h2", {}, title) : null, children);
}

/**
 * A section that a link can point at by its name (?at=name). The one pointed
 * at is flashed once when the link is followed (app.js), never on a redraw;
 * lit is kept for the sections that open a fold when pointed at.
 */
export function part(at, lit, title, ...children) {
  return h("section", { class: "block", "data-at": at }, title ? h("h2", {}, title) : null, children);
}

/** Why, and how: folded under a small label ("Details" unless a clearer one is given), one click away and never inline. */
export function why(key, text, label = "Details") {
  return text ? fold("why:" + key, label, () => h("p", {}, text), "why") : null;
}

/** The owner's notes that went along with the assistant's last request: one quiet line, or nothing. */
export function notesWent(paths) {
  if (!paths?.length) return null;
  return h("p", { class: "muted small notes-went", title: "Found by the ticket's key, the project, the repository or the branch" }, "With your notes: ", paths.join(", "));
}

/**
 * The state of something the owner set up, in a few words: calm when a step
 * is only not taken yet, marked when something set up is broken. It holds at
 * most one link and a button that checks again; why is under Details.
 */
export function noteLine(note) {
  if (!note?.text) return null;
  const checking = !!state.snap?.setup?.plugs?.checking;
  let go = null;
  const [path, qs] = (note.link || "").split("?");
  if (note.link?.startsWith("#") && path === location.hash.split("?")[0]) {
    // what it points at is on this very tab: go there without opening the tab again, which would close its folds
    const at = new URLSearchParams(qs || "").get("at");
    go = h("a", { href: note.link, onclick: (e) => { e.preventDefault(); const el = document.querySelector(`[data-at="${CSS.escape(at || "")}"]`); el?.scrollIntoView({ behavior: "smooth", block: "start" }); flash(el); } }, note.label);
  } else if (note.link) {
    go = note.link.startsWith("#") ? h("a", { href: note.link }, note.label) : link(note.link, note.label);
  }
  return h("div", { class: "note-line" + (note.broken ? " broken" : ""), role: "status" },
    h("p", {}, note.text, go ? [" · ", go] : null),
    h("button", { type: "button", disabled: checking, onclick: () => act({ type: "integration.check" }, "Checked") }, checking ? "Looking…" : "Check again"),
    why("note:" + note.text, note.detail));
}

/**
 * One option of a group of radios or tabs. The chosen one is marked and is the group's one Tab stop
 * (the first when none is chosen), and the focus stays on it when the page is drawn again.
 */
export function choice(role, group, value, on, first, attrs, ...children) {
  return h("button", { role, [role === "tab" ? "aria-selected" : "aria-checked"]: String(on), tabindex: on || first ? "0" : "-1", data: { key: `${role}:${group}:${value}` }, ...attrs }, ...children);
}

/** The arrow keys, Home and End move the choice within a group, as the device's own controls do. Set on the group. */
export function arrows(e) {
  const items = [...e.currentTarget.querySelectorAll('[role="radio"], [role="tab"]')], i = items.indexOf(e.target);
  const to = { ArrowRight: i + 1, ArrowDown: i + 1, ArrowLeft: i - 1, ArrowUp: i - 1, Home: 0, End: items.length - 1 }[e.key];
  if (i < 0 || to === undefined) return;
  e.preventDefault();
  const next = items[(to + items.length) % items.length];
  next.focus();
  if (next !== e.target) next.click();
}

/** One choice out of a few, as a row of pills. */
export function radios(label, options, current, onPick) {
  const none = !options.some(([v]) => v === current);
  return h("div", { class: "segments", role: "radiogroup", "aria-label": label, onkeydown: arrows },
    options.map(([v, text], i) => choice("radio", label, v, current === v, none && i === 0, { class: current === v ? "tab on" : "tab", onclick: () => onPick(v) }, text)));
}

/** One setting: what it is on the left, its control on the right. */
const THEMES = [["system", "auto", "Same as the device"], ["light", "sun", "Light"], ["dark", "moon", "Dark"]];

/** Three small buttons: the device's theme, light, dark. */
export function themeSwitch() {
  const now = state.snap.settings.theme;
  const none = !THEMES.some(([v]) => v === now);
  return h("div", { class: "segments theme-switch", role: "radiogroup", "aria-label": "Theme", onkeydown: arrows }, THEMES.map(([v, picture, label], i) =>
    choice("radio", "Theme", v, now === v, none && i === 0, { class: now === v ? "tab on" : "tab", title: label, "aria-label": label, onclick: () => act({ type: "settings.update", settings: { theme: v } }) }, icon(picture))));
}

export function setting(title, text, control) {
  return h("div", { class: "setting" }, h("div", { class: "grow" }, h("p", { class: "setting-title" }, title), text ? h("p", { class: "muted small" }, text) : null), h("div", { class: "setting-control" }, control));
}

/** A small circle that fills up as a task moves through its stages (0 to 5). */
export function stageIcon(column, turn) {
  const n = Math.max(0, Math.min(5, column || 0));
  return h("span", { class: `stage-ic st${n}` + (turn === "problem" ? " bad" : turn === "mine" ? " mine" : ""), "aria-hidden": "true" });
}

const SOURCES = { chat: "From Slack", pr: "From GitHub", spark: "From the assistant", local: "Only on this machine, not published yet" };
// The test data's chat is Slack and its code host is GitHub; another connector brings its own mark.
const MARK_OF = { chat: "slack", pr: "github" };
const HOST_MARK = { GitLab: "gitlab" };

/** A small mark saying where a card came from; a pull request names its code host. */
export function source(kind, host) {
  const from = kind === "pr" && host ? "From " + host : SOURCES[kind], drawn = kind === "pr" && HOST_MARK[host] || MARK_OF[kind];
  return h("span", { class: "src src-" + kind, role: "img", "aria-label": from, title: from }, drawn ? mark(drawn) : icon(kind));
}

// --- what a reviewer asked to change, as the code host keeps it; shown as plain text ---

const askPlace = (th) => (th.file || "") + (th.file && th.line ? ":" + th.line : "");

/** On a card: the review's words and the first two conversations, each on one short line, and how many more. */
export function asksShort(a) {
  if (!a) return null;
  const threads = a.threads || [], more = threads.length - 2;
  return [
    a.summary ? h("p", { class: "one-line" }, "“" + a.summary + "”") : null,
    threads.slice(0, 2).map((th) => h("p", { class: "one-line" }, askPlace(th) ? h("span", { class: "muted" }, askPlace(th) + " ") : null, "“" + (th.comments?.[0]?.text || "") + "”")),
    more > 0 ? h("p", { class: "muted small" }, more + " more") : null,
  ];
}

/** On the pull request's page: the whole review, each open conversation with its code, every comment and its way to the code host. */
export function asksFull(p) {
  const a = p.changesAsked;
  if (!a) return null;
  const there = "Open on " + (p.host || "the code host");
  return box("What was asked", [
    h("p", { class: "muted small" }, h("strong", {}, person(a.person)), " · " + ago(a.time), a.link ? [" · ", link(a.link, there)] : null),
    a.summary ? h("p", { class: "asked-text" }, a.summary) : null,
    (a.threads || []).map((th) => h("div", { class: "ask-thread" },
      h("p", { class: "muted small" }, askPlace(th) ? h("code", {}, askPlace(th)) : null, th.link ? [askPlace(th) ? " · " : null, link(th.link, there)] : null),
      th.code ? h("pre", { class: "ask-code" }, th.code) : null,
      (th.comments || []).map((c) => h("div", { class: "ask-said" },
        h("p", { class: "small" }, h("strong", {}, person(c.person)), h("span", { class: "muted" }, " · " + ago(c.time))),
        h("p", { class: "asked-text" }, c.text))))),
  ], { key: "asked:" + p.id, count: (a.threads || []).length || null, pad: true });
}

/** A small "↗" to the same pull request on its code host, among a card's facts. */
export function outLink(href, host) {
  if (typeof href !== "string" || !href.startsWith("https://")) return null;
  const where = "Open on " + (host || "the code host");
  return link(href, "↗", { title: where, "aria-label": where });
}

// The review requests a link was made to, with where they live on the code
// host: a request answered or closed meanwhile still has its way there.
const reviewsSeen = new Map();

/** The address of the review page; an id is a pull request's name (acme/web#12), so it is written escaped. */
export function reviewHref(r) {
  if (r.link) reviewsSeen.set(r.id, { link: r.link, host: r.host, name: prName(r) });
  return "#/review/" + encodeURIComponent(r.id);
}

/** What was last known of a review request the snapshot no longer has. */
export const reviewSeen = (id) => reviewsSeen.get(id);

/** The way to the same thing on its code host: the host's own mark, with the words kept for a screen reader and the pointer. */
export function hostLink(href, host) {
  if (typeof href !== "string" || !href.startsWith("https://")) return null;
  const where = "Open on " + (host || "the code host");
  return link(href, mark(HOST_MARK[host] || MARK_OF.pr), { class: "button icon-button round", title: where, "aria-label": where });
}

export function empty(text) {
  return h("p", { class: "empty" }, text);
}

// The fold keys given out in this drawing of the page. The same help can
// stand twice on a page (an agent's sign-in, on its row and in its
// connectors): each gets a key of its own, so opening one opens only it.
const drawn = new Map();

/** A new drawing of the page starts: fold keys may be given out again. */
export function newDrawing() {
  drawn.clear();
}

function folding(key, summary, body, openByDefault, cls) {
  const n = drawn.get(key) || 0;
  drawn.set(key, n + 1);
  if (n) key += "#" + (n + 1);
  const open = state.open[key] ?? openByDefault;
  const d = h("details", { open, class: cls }, h("summary", {}, summary), open ? body() : null);
  d.addEventListener("toggle", () => {
    if (d.open !== open) { state.open[key] = d.open; changed(); }
  });
  return d;
}

/** Help or detail folded away. It always starts closed; one the owner opens stays open until they leave the page. */
export function fold(key, summary, body, cls = null) {
  return folding(key, summary, body, false, cls);
}

/** A framed block with a heading bar. With a key it folds. tone: "warn" or "mine". */
export function box(title, body, { key, open = true, tone = "", count = null, note = "", pad = false } = {}) {
  const head = [h("span", {}, title), count === null ? null : h("span", { class: "muted" }, count), note ? h("span", { class: "box-note" }, note) : null];
  const inside = () => h("div", { class: pad ? "box-body pad" : "box-body" }, body);
  const cls = tone ? "group tone-" + tone : "group";
  return key ? folding(key, head, inside, open, cls) : h("section", { class: cls }, h("div", { class: "box-head" }, head), inside());
}

/** A text box whose content survives re-rendering. */
export function input(key, attrs = {}, tag = "textarea") {
  return h(tag, {
    ...attrs,
    data: { key },
    value: state.drafts[key] ?? attrs.value ?? "",
    oninput: (e) => { state.drafts[key] = e.target.value; attrs.oninput?.(e); },
  });
}

export function taken(key) {
  const v = (state.drafts[key] || "").trim();
  delete state.drafts[key];
  return v;
}

// --- the owner's own words ---

/** Ctrl/Cmd+Enter sends whatever the owner is writing, everywhere. */
export const isSend = (e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && !e.isComposing;
export const sendKeys = () => h("kbd", {}, MAC ? "⌘↵" : "Ctrl ↵");

export function closeReply(key) {
  delete state.drafts[key];
  state.open[key] = false;
  changed();
}

/** A command to run in a terminal, with a button that copies it. */
/**
 * The folder with the owner's repositories is missing: one calm line where it gets in the way (tasks, conflict fixes, the study of the
 * repositories), that what does not work without it, and how to give it. what names that, as a subject: "Tasks", "Conflict fixes".
 */
export function reposNote(what) {
  const setup = state.snap?.setup;
  if (!setup?.reposMissing) return null;
  return h("div", { class: "note-line repos-missing", role: "status" },
    h("p", {}, "No folder with your repositories is connected. " + what + " won't work without it."),
    setup.container ? null : h("button", { type: "button", onclick: () => { state.flow = { step: "repos", alone: true }; changed(); } }, "Name the folder"),
    h("p", { class: "muted small how" }, setup.container
      ? ["In compose.yaml, uncomment the line under “The folder with your repositories”, put your folder before the colon, then run ", h("code", {}, "docker compose up -d"), "."]
      : ["Or start the app with ", h("code", {}, "-repos"), " and the folder."]));
}

export function command(text) {
  return h("div", { class: "cmd" }, h("code", {}, text),
    h("button", { type: "button", class: "quiet", onclick: () => navigator.clipboard?.writeText(text).then(() => notice("Copied"), () => notice("Copying is not allowed here; select the text instead", "error")) }, "Copy"));
}

/** A quiet way in: the owner answers in person instead of asking the assistant. */
export function replyButton(key, label = "Reply", cls = "", mark = "reply") {
  return h("button", { class: "with-icon " + cls, onclick: () => { state.open[key] = true; changed(); } }, icon(mark), label);
}

/**
 * Where the owner writes in their own words: a box, the button that sends and a way out.
 * `onSend(text)` returns false to keep the box open (a confirmation follows).
 */
export function replyBox(key, { placeholder, label, note = "", onSend, extra = null }) {
  const go = async () => {
    const text = (state.drafts[key] || "").trim();
    if (text && (await onSend(text)) !== false) closeReply(key);
  };
  return h("div", { class: "reply-box" },
    input(key, {
      rows: 3, placeholder, "aria-label": placeholder, autofocus: true,
      onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); go(); } else if (e.key === "Escape") closeReply(key); },
    }),
    h("div", { class: "row" }, h("button", { class: "primary", onclick: go }, label, " ", sendKeys()), extra, h("button", { onclick: () => closeReply(key) }, "Cancel"),
      note ? h("span", { class: "muted small" }, note) : null));
}

const DOC_KINDS = [["summary", "Summary"], ["design", "Design note"], ["release", "Release notes"], ["handover", "Handover"], ["other", "Something else"]];
const DOC_HINT = { summary: "Who is it for, and how long?", design: "What should it explain or decide?", release: "Since when, and for whom?", handover: "Who takes it over?", other: "What should the document be about?" };

/**
 * Asks the assistant for a document about a project or one of its tasks.
 * The document lands in the project's notes; nothing is published.
 */
const documentKey = (project, taskKey) => `doc:${project}:${taskKey}`;
/** Whether the form of `writeDocument` is open, for a page that keeps the button and the form in different places. */
export const documentOpen = (project, taskKey = "") => !!state.open[documentKey(project, taskKey)];

export function writeDocument(project, taskKey = "") {
  const key = documentKey(project, taskKey), kindKey = key + ":kind";
  if (!state.open[key]) return h("button", { class: "icon-button round", title: "Write a document", "aria-label": "Write a document", onclick: () => { state.open[key] = true; changed(); } }, icon("doc"));
  const kind = state.open[kindKey] || "summary";
  const go = async () => {
    const text = (state.drafts[key] || "").trim(), mode = state.open[kindKey] || "summary"; // as chosen at the click, not at the last redraw
    if (mode === "other" && !text) return;
    if (await act({ type: "document.write", scope: project, task: taskKey, mode, text, ...picked(key) }, "The assistant is writing it. It appears in the project's notes")) closeReply(key);
  };
  return h("div", { class: "doc-form" },
    h("p", { class: "setting-title" }, taskKey ? "A document about this task" : "A document about this project"),
    radios("Which document", DOC_KINDS, kind, (k) => { state.open[kindKey] = k; changed(); }),
    input(key, { rows: 2, placeholder: DOC_HINT[kind] + (kind === "other" ? "" : " (optional)"), "aria-label": "What should be in it", autofocus: true,
      onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); go(); } else if (e.key === "Escape") closeReply(key); } }),
    h("div", { class: "row" }, withPicker(key, h("button", { class: "primary", onclick: go }, "Write it ", sendKeys())), h("button", { onclick: () => closeReply(key) }, "Cancel"),
      h("span", { class: "muted small" }, "Saved in this project's notes on this machine. Nothing is published.")));
}

/**
 * How far a pop-up moves sideways to stand wholly in the window: none when it fits where it opened; else lined up with
 * its button's right edge, when that fits; else pushed in from whichever edge it crosses, a gutter away from it.
 */
export function popupShift(left, width, buttonRight, viewport, gutter = 8) {
  const fits = (x) => x >= gutter && x + width <= viewport - gutter;
  if (fits(left)) return 0;
  if (fits(buttonRight - width)) return buttonRight - width - left;
  return Math.max(gutter, Math.min(left, viewport - gutter - width)) - left;
}

/** After each drawing and on resize (app.js): every open pop-up is moved into the window, and one with no room above opens below. */
export function fitPopups() {
  const viewport = document.documentElement.clientWidth;
  for (const el of document.querySelectorAll(".popup")) {
    el.style.removeProperty("--popup-shift");
    el.classList.remove("below");
    const r = el.getBoundingClientRect(), button = el.parentElement.querySelector("button").getBoundingClientRect();
    if (!r.width) continue; // not laid out: nothing to measure
    const dx = popupShift(r.left, r.width, button.right, viewport);
    if (dx) el.style.setProperty("--popup-shift", Math.round(dx) + "px"); // CSSOM, which the page's rules allow; a style attribute they do not
    if (r.top < 8 && r.bottom <= button.top) el.classList.add("below");
  }
}

/** A small pop-up next to its button. One is open at a time; Escape and a click outside close it (app.js); it always stands wholly in the window (fitPopups). */
export function popup(key, attrs, face, body) {
  const open = state.open.popup === key;
  return h("span", { class: "popup-anchor", data: { popup: key } },
    h("button", { ...attrs, "aria-expanded": String(open), "aria-haspopup": "dialog", onclick: () => { state.open.popup = open ? null : key; changed(); } }, face),
    open ? h("div", { class: "popup", role: "dialog", "aria-label": attrs["aria-label"] }, body()) : null);
}

// --- pull requests ---

const CI = { ok: "checks passed", fail: "checks failing", running: "checks running", none: "no checks", unknown: "checks not readable" };
const CI_GLYPH = { ok: "✓", fail: "✕", running: "●", none: "○", unknown: "?" };
const PR_STATE = { draft: "Draft", open: "Open", published: "Open", in_review: "In review", changes: "Changes requested", approved: "Approved", merged: "Merged", closed: "Closed" };

export function ciBadge(p) {
  const st = CI[p.ci?.state] ? p.ci.state : "none";
  return h("span", { class: "ci ci-" + st, title: st === "unknown" ? `${p.host || "The code host"} does not let the saved token read the checks of this repository. Open the pull request there to see them.` : null },
    h("span", { "aria-hidden": "true" }, CI_GLYPH[st]), " ", CI[st]);
}

export function stateBadge(p) {
  if (!p.number) return h("span", { class: "pill pill-local" }, "Local");
  return PR_STATE[p.state] ? h("span", { class: "pill pill-" + p.state }, PR_STATE[p.state]) : null;
}
const VERDICT = { silent: "has not answered", approved: "approved", changes: "asked for changes", commented: "commented" };

/** A pull request's number the way its code host writes it. */
export const numberOf = (p) => (p.host === "GitLab" ? "!" : "#") + p.number;

export function prName(p) {
  return p.number ? `${p.repo} ${numberOf(p)}` : `${p.repo} · local branch`;
}

/** A pull request's name and its "↗" to the code host, kept together on one line (.pr-tag): only a very long
 * repository name gives way, shortened. Without repo, the number alone, for a list under its repository. */
export function prTag(p, { repo = true } = {}) {
  return h("span", { class: "pr-tag", title: prName(p) }, repo ? h("span", { class: "pr-repo" }, p.repo) : null,
    h("span", {}, p.number ? numberOf(p) : repo ? "· local branch" : "local branch"), outLink(p.link, p.host));
}

export function reviewersLine(p) {
  if (!p.reviewers?.length) return null;
  return h("span", { class: "muted" }, p.reviewers.map((r, i) => [i ? ", " : "", person(r.person), " ", VERDICT[r.verdict] || r.verdict]));
}

/**
 * What automation accounts said: an approval or an ask for changes of a bot is
 * no person's review, so it stands apart, quiet, and never as "Approved".
 */
export function botsLine(p) {
  const bots = (p.bots || []).filter((b) => b.verdict === "approved" || b.verdict === "changes");
  if (!bots.length) return null;
  return h("span", { class: "muted bots" }, "Bots: ", bots.map((b, i) => [i ? ", " : "", b.person, " ", b.verdict === "approved" ? "approved" : "asked for changes"]), " · not a person's review");
}

const VERDICT_MARK = { approved: ["✓", "ci-ok"], changes: ["✕", "ci-fail"], commented: ["●", "muted"], silent: ["○", "muted"] };
const CHECK = { ok: "passed", fail: "failed", running: "running" };

/** The reviewers of a pull request, one per line. */
export function reviewerList(p) {
  return (p.reviewers || []).map((r) => {
    const [glyph, cls] = VERDICT_MARK[r.verdict] || VERDICT_MARK.silent;
    return h("p", { class: "fact" }, h("span", { class: "ci " + cls, "aria-hidden": "true" }, glyph), " ", h("strong", {}, person(r.person)), " ", VERDICT[r.verdict] || r.verdict,
      r.since ? h("span", { class: "muted" }, " · " + span(r.since)) : null);
  });
}

/** The checks of a pull request on the code host, one per line. */
export function checkList(p) {
  return (p.ci?.checks || []).map((c) => [h("p", { class: "fact" },
    h("span", { class: "ci ci-" + c.state, "aria-hidden": "true" }, CI_GLYPH[c.state] || CI_GLYPH.none), " ", link(c.link, c.name), h("span", { class: "muted" }, " " + (CHECK[c.state] || c.state))),
  c.state === "fail" && c.detail ? h("p", { class: "fact why" }, c.detail) : null]); // why it failed, without a trip to the code host
}

/** A tracker key. When the tracker has an address for it the key itself opens it there, in a new tab, quietly
 * underlined; otherwise it leads to the task in the app when there is one (known: the server matched it to one). */
export function keyLink(key, known = false) {
  if (!key) return null;
  const t = task(key), at = t?.link || state.snap?.ticketLinks?.[key] || "";
  if (at.startsWith("https://")) return h("span", { class: "key-link" }, link(at, key, { class: "key in-tracker", title: "Open " + key + " in the tracker" }));
  return h("span", { class: "key-link" }, t || known ? h("a", { class: "key", href: "#/task/" + key }, key) : h("span", { class: "key" }, key));
}

/** The tickets of the tracker a pull request is for, the main one first: the server reads them from its task,
 * branch, title, description and commit messages (rules.PullTickets). */
export const ticketsOf = (id) => prView(id)?.tickets || [];

/** Things about pull requests gathered under the first ticket each is for, in the order the first of each
 * ticket comes; those for no ticket after them, each on its own. A pull request for two tickets is under the
 * first, and says "also" the other (alsoFor). */
export function byTicket(items, idOf = (x) => x.id) {
  const groups = new Map(), loose = [];
  for (const it of items) {
    const k = ticketsOf(idOf(it))[0];
    if (!k) loose.push({ key: "", items: [it] });
    else if (groups.has(k)) groups.get(k).items.push(it);
    else groups.set(k, { key: k, items: [it] });
  }
  return [...groups.values(), ...loose];
}

/** One ticket as a card: its key (to the tracker) and title (to the task), then its pull requests. */
export function ticketGroup(key, rows, count) {
  const t = task(key);
  return h("section", { class: "ticket-group", data: { ticket: key } },
    h("div", { class: "ticket-head" }, keyLink(key), t?.title ? h("a", { class: "ticket-title", href: "#/task/" + key }, t.title) : null,
      h("span", { class: "muted small" }, count === 1 ? "1 pull request" : count + " pull requests")),
    rows);
}

/** One quiet line atop a pull request: the ticket it is for (to its task, and "↗" to the tracker) with the
 * task's title, and "also" any other; with no ticket, the task that holds it. Null when it is for neither. */
export function ticketLine(p) {
  const keys = ticketsOf(p.id), k = keys[0] || p.task;
  if (!k) return null;
  const t = task(k);
  return h("p", { class: "muted ticket-line" }, keyLink(k, k === p.task), t?.title ? " · " + t.title : "",
    keys.length > 1 ? [" · ", alsoFor(p.id, k, keys)] : null);
}

/** "also KITE-14": quietly, the other tickets a pull request is for, where it shows under one of them. */
export function alsoFor(id, but, others = null) {
  const rest = (others || ticketsOf(id)).filter((k) => k !== but);
  return rest.length ? h("span", { class: "muted small also" }, "also\u00a0", rest.map((k, i) => [i ? ", " : "", keyLink(k)])) : null;
}

/**
 * The pull requests of a task, from every code host and repository: one short line each, its name (the
 * repository cut short when there are several, the number to its changes), a short state, and the button
 * when there is something to do. On the board ({ board: true }) only those that wait on the owner, as the
 * number and what is wanted; nothing when none does. On the task page ({ skip }) those the Code section
 * already shows are left out.
 */
export function taskPulls(key, { board = false, skip = [] } = {}) {
  const v = taskView(key), all = v.pulls || [];
  const several = v.repos > 1;
  const waits = (p) => { const d = prView(p.id); return d.mergeable || d.turn === "mine" || d.turn === "problem"; };
  const pulls = all.filter((p) => !skip.includes(p.id) && (!board || waits(p)));
  const off = v.pullsOff ? h("p", { class: "muted small pulls-off" }, v.pullsOff) : null;
  if (!pulls.length) return off ? h("div", { class: "task-pulls" }, off) : null;
  const name = (p, repo) => {
    const known = prById(p.id), href = known ? "#/changes/" + encodeURIComponent(p.id) : p.link?.startsWith("https://") ? p.link : null;
    const label = [repo ? h("span", { class: "pull-repo" }, p.repo) : null, h("span", { class: "pull-num" }, p.number ? numberOf(p) : repo ? "" : "local branch")];
    const attrs = { class: "pull-name", title: prName(p) + (p.title ? " — " + p.title : "") };
    return href ? h("a", { ...attrs, href, ...(known ? {} : { target: "_blank", rel: "noopener" }) }, label) : h("span", attrs, label);
  };
  const row = (p) => {
    const known = prById(p.id), d = prView(p.id);
    if (board) {
      return h("div", { class: "pull-line" }, name(p, !p.number && several),
        h("span", { class: "pull-state" + (d.turn === "problem" ? " wrong" : "") }, d.mergeable ? "ready to merge" : d.text || p.state));
    }
    const short = p.state === "open" && p.review ? p.review : p.state;
    return h("div", { class: "pull-line" }, name(p, several), known ? outLink(p.link, p.host) : null,
      p.reason ? h("span", { class: "pull-state close-reason" }, "Closed: " + p.reason) : h("span", { class: "pull-state" }, short),
      toPushLine(known) ? h("span", { class: "muted" }, toPushLine(known)) : null,
      h("span", { class: "pull-about" }, p.title),
      p.also?.length ? alsoFor(p.id, key, p.also) : null,
      known ? mergeControl(known) : null);
  };
  const n = pulls.length, more = skip.length && n < all.length;
  return h("div", { class: "task-pulls" + (board ? " on-board" : "") },
    board ? null : h("p", { class: "muted small" },
      more ? (n === 1 ? "1 more pull request" : n + " more pull requests") : n === 1 ? "1 pull request" : n + " pull requests",
      several || !pulls[0].repo ? "" : " in " + pulls[0].repo),
    pulls.map(row), off);
}

/** "3 commits to push": what the local branch holds that the code host does not have yet. */
export const toPushLine = (p) => (p?.toPush ? (p.toPush === 1 ? "1 commit to push" : p.toPush + " commits to push") : "");

/** "12 commits": how many the pull request has, the folder's when it holds the branch, else the code host's. */
export function commitCount(p) {
  const n = p?.commits?.length || Math.max(p?.historyCount || 0, p?.history?.length || 0);
  return n ? (n === 1 ? "1 commit" : n + " commits") : "";
}

/** The pull request's commits, newest first: the folder's, the ones not pushed yet marked quietly, or without a
 * folder the code host's. Each hash opens the commit on the code host. Folded unless some wait to be pushed. */
export function commitList(p) {
  const cs = p.commits?.length ? p.commits : p.history || [];
  if (!cs.length) return null;
  const shown = p.commits?.length ? cs.length : Math.max(p.historyCount || 0, cs.length);
  return box(commitCount(p), [cs.map((c) => h("p", { class: c.unpushed ? "line-item commit unpushed" : "line-item commit" },
    link(c.link, h("code", {}, c.hash), { class: "commit-hash", title: "Open the commit on " + (p.host || "the code host") }), " ", h("span", { class: "grow" }, c.title), " ",
    h("span", { class: "muted small" }, (c.unpushed ? "not pushed · " : "") + [c.author, c.time ? ago(c.time) : ""].filter(Boolean).join(" · ")))),
    shown > cs.length ? h("p", { class: "muted small" }, "The latest " + cs.length + " are shown.") : null],
  { key: "commits:" + p.id, open: p.toPush > 0, note: toPushLine(p), pad: true });
}

/** One pull request as a line of a list: what it is, where it lives, what happens next. Under a ticket's card
 * (ticket) its key is the card's; the row says only what else it is for. */
export function prRow(p, { ticket = "" } = {}) {
  const v = prView(p.id), who = reviewersLine(p);
  const repoDefault = state.snap.repositories.find((r) => r.name === p.repo)?.defaultBranch || "main";
  return h("article", { class: "pr-row" }, source(p.number ? "pr" : "local", p.host),
    h("div", { class: "grow" },
      h("div", { class: "title-line" }, h("a", { class: "title", href: "#/changes/" + encodeURIComponent(p.id) }, p.title), stateBadge(p), p.number ? ciBadge(p) : null),
      h("div", { class: "meta" },
        ticket ? null : keyLink(p.task || p.key, true), prTag(p), p.yours ? null : h("span", {}, p.kind), h("span", {}, "updated " + ago(p.updated)),
        p.base !== repoDefault ? h("span", { class: "warn" }, "merges into " + p.base) : null,
        p.baseWarning ? h("span", { class: "warn" }, p.baseWarning) : null,
        p.toPush ? h("span", {}, toPushLine(p)) : null,
        ticket ? alsoFor(p.id, ticket) : null),
      h("p", { class: v.turn === "problem" ? "next warn" : "next" }, v.text, v.since ? " · " + span(v.since) : "", who ? [" · ", who] : null)),
    h("div", { class: "actions" }, mergeControl(p), conflictControl(p), prMenu(p)));
}

/** One pull request the owner closed from the app lately, with why. */
export function closedRow(p) {
  return h("article", { class: "pr-row closed" }, source("pr", p.host),
    h("div", { class: "grow" },
      h("div", { class: "title-line" }, h("span", { class: "title" }, p.title), stateBadge(p)),
      h("div", { class: "meta" }, keyLink(p.task || p.key, true), prTag(p), p.closedAt ? h("span", {}, "closed " + ago(p.closedAt)) : null),
      p.closeReason ? h("p", { class: "next close-reason" }, "Closed: " + p.closeReason) : null));
}

/** Whether the owner may close it from here: one of their own pull requests, published and still open. */
export const canClose = (p) => !!p.number && p.state !== "merged" && p.state !== "closed";

/** The usual reasons a pull request is closed, picked with one press. */
export const CLOSE_PICKS = ["Replaced by another PR", "No longer needed", "Done another way", "Duplicate"];
const REPLACED = CLOSE_PICKS[0];

/** The reason as it is sent: a pick, the other pull request it was replaced by, and the owner's own words. */
export function closeReason(pick, other, words) {
  other = (other || "").trim(); words = (words || "").trim();
  const head = pick === REPLACED ? (other ? "Replaced by " + (/^\d+$/.test(other) ? "#" + other : other) : "") : pick || "";
  return head && words ? head + ". " + words : head || words;
}

/** Asks why first, then posts the reason as the owner's comment and closes the pull request on its code host. The branch stays. */
export function closePull(p) {
  let pick = "", other = "", words = "";
  const picks = h("div", { class: "row wrap close-picks", role: "group", "aria-label": "Quick reasons" });
  const otherField = h("input", { type: "text", class: "close-other", placeholder: "Link or number of the other pull request", "aria-label": "The other pull request",
    oninput: (e) => { other = e.target.value; update(); } });
  const otherRow = h("label", { class: "close-other-row" }, otherField);
  const wordsField = h("textarea", { rows: 2, maxlength: 2000, placeholder: "A few words", "aria-label": "Why is it closed?",
    oninput: (e) => { words = e.target.value; update(); } });
  const drawPicks = () => {
    picks.replaceChildren();
    for (const c of CLOSE_PICKS) picks.append(h("button", { type: "button", class: pick === c ? "chip on" : "chip", "aria-pressed": pick === c ? "true" : "false",
      onclick: () => { pick = pick === c ? "" : c; drawPicks(); update(); } }, c));
  };
  const update = () => {
    otherRow.hidden = pick !== REPLACED;
    if (d) d.confirm.disabled = !closeReason(pick, other, words);
  };
  drawPicks();
  const d = dialog("Close this pull request?",
    h("div", { class: "close-form" },
      h("p", {}, h("strong", {}, p.title), " — ", prName(p)),
      h("p", { class: "muted" }, `It stays on ${p.host || "the code host"} and can be reopened there. The branch `, h("code", {}, p.head), " is kept."),
      h("p", { class: "close-why" }, h("strong", {}, "Why is it closed?")),
      picks, otherRow, wordsField,
      h("p", { class: "muted small" }, "The reason goes to the pull request as your comment.")),
    "Close it",
    () => {
      const reason = closeReason(pick, other, words);
      if (!reason) return false;
      return act({ type: "pr.close", pr: p.id, text: reason }, "Closed " + prName(p));
    });
  update();
}

/** A quiet Close, the way the pull request page shows it. */
export function closeControl(p) {
  return canClose(p) ? h("button", { class: "quiet", onclick: () => closePull(p) }, "Close") : null;
}

/** A quiet pulse on the checks line while they run, or were just asked to run again. */
export function checksRunning(p) {
  if (!p.ci?.rerunning && p.ci?.state !== "running") return null;
  return h("span", { class: "dot working", role: "status", title: p.ci.rerunning ? "Asked to run again" : "Running", "aria-label": p.ci.rerunning ? "Asked to run again" : "Running" });
}

/** "Run checks again" on the code host, while some failed, were cancelled or went stale. */
export function rerunControl(p) {
  if (!p.number || !p.ci?.again || p.ci.rerunning) return null;
  return h("button", { onclick: () => act({ type: "pr.rerunChecks", pr: p.id }) }, "Run checks again");
}

/** "Test it": the assistant runs the tests and lint on its head in a folder of its own, and reports; it pushes and posts nothing. */
export function testControl(p) {
  if (!p.number || p.state === "merged" || p.state === "closed") return null;
  if (p.testing) return workingNote("Testing…");
  const key = "test:" + p.id;
  return withPicker(key, h("button", { class: "primary", title: "The assistant runs the tests and lint on its latest commit and reports here. It pushes and posts nothing.",
    onclick: () => act({ type: "pr.test", pr: p.id, ...picked(key) }) }, p.tested ? "Test it again" : "Test it"));
}

/** The assistant's last report on the tests, in a few lines. */
export function testReport(p) {
  const r = p.tested;
  if (!r) return null;
  return h("div", { class: "test-report" + (r.problem ? " warn" : "") },
    h("p", { class: "muted small" }, h("span", { class: "src src-spark" }, icon("spark")), " The assistant tested ", r.commit ? h("code", {}, r.commit) : "it", " " + ago(r.time)),
    r.problem ? h("p", {}, r.text) : md(r.text));
}

/** Why it cannot be merged yet, in one calm line; nothing when it can, or is merged. */
export function mergeReason(p) {
  if (!p.number || p.state === "merged" || p.state === "closed") return null;
  const v = prView(p.id);
  if (v.mergeable) return null;
  const why = p.conflict ? `It conflicts with ${p.base}` : p.ci?.state === "fail" ? "Checks are failing" : v.mergeBlock ? v.mergeBlock
    : p.state === "draft" ? "It is a draft" : p.state === "changes" ? "Changes were asked for" : "It is not approved yet";
  return h("span", { class: "muted merge-reason" }, "Not ready to merge: " + why[0].toLowerCase() + why.slice(1));
}

/** Everything done to one pull request, in one row under its title: merge, fix and push, close. */
export function prActions(p, more = []) {
  if (!p.number) return null;
  const items = [prView(p.id).mergeable ? mergeControl(p) : mergeReason(p), conflictControl(p), ...more, closeControl(p)].flat().filter(Boolean);
  return items.length ? h("div", { class: "row pr-actions" }, items) : null;
}

/** The row's small menu: what is done to a pull request less often. */
function prMenu(p) {
  if (!canClose(p)) return null;
  return popup("pr-menu:" + p.id, { class: "icon-button", title: "More", "aria-label": "More for " + prName(p) }, "⋯",
    () => h("button", { class: "quiet", onclick: () => { state.open.popup = null; closePull(p); } }, "Close…"));
}

/**
 * The Merge button with its confirm, wherever a pull request is ready to merge. It goes by the
 * server's one answer, mergeable: the line that says "ready to merge" says it by the same answer,
 * and while it is false that line already says why, so nothing is drawn here.
 */
export function mergeControl(p) {
  if (!p?.number || p.state === "merged" || p.state === "closed" || !prView(p.id).mergeable) return null;
  const repoDefault = state.snap.repositories.find((r) => r.name === p.repo)?.defaultBranch || "main";
  return h("button", {
    class: "primary",
    onclick: () => dialog("Merge this pull request?",
      h("div", {},
        h("p", {}, h("strong", {}, p.title), " — ", prName(p)),
        h("p", {}, "It merges ", h("code", {}, p.head), " into ", h("code", {}, p.base), p.host ? ` on ${p.host}, under your name.` : ", under your name."),
        p.base !== repoDefault ? h("p", { class: "warn" }, `Careful: ${p.base} is not the repository's default branch (${repoDefault}).`) : null),
      "Merge into " + p.base,
      () => act({ type: "pr.merge", pr: p.id }, "Merged into " + p.base)),
  }, "Merge into " + p.base);
}

// a fix that runs this long takes longer than usual; the run stops by itself at 30 minutes
const SLOW_FIX = 15 * 60 * 1000;

/**
 * What stands in a button's place while the assistant does what it was asked: a few words that do not
 * change and keep the button's height, so the row does not move. What it is doing is in its chat.
 */
export function workingNote(words, title = "") {
  return h("span", { class: "muted busy", role: "status", ...(title ? { title } : {}) }, h("span", { class: "dot working", "aria-hidden": "true" }), words);
}

/** The way out of a merge conflict: a task's assistant fixes its own branch; a pull request no task holds gets a fix of its own, pushed only when the owner says so. */
export function conflictControl(p) {
  if (!p.conflict) return null;
  const missing = reposNote("Conflict fixes");
  if (missing && !p.fix?.ready && !p.fix?.running) return missing;
  return p.task ? fixConflicts(task(p.task), p) : ownFix(p);
}

const FIX_TESTS = { passed: "the tests passed", failed: "the tests failed", none: "no tests were run" };

/**
 * Where a conflict's fix stands, the same for a task's pull request and one no task holds: being resolved,
 * one line the button's height with the files and the time and a Stop; pushed and waiting for the code
 * host to look again; committed and waiting for the owner's push; or why there is none, with Try again.
 * Null when there is nothing to say, or a fix is ready to push (that is the owner's own fix's to show).
 */
export function fixState(p, again) {
  const f = p.fix;
  if (!f) return null;
  if (f.running) {
    const took = Date.now() - new Date(f.asked), n = f.files?.length || 0;
    const words = took >= SLOW_FIX ? "Taking longer than usual" : n ? `Resolving ${n} file${n === 1 ? "" : "s"}` : "Resolving…";
    const title = took >= SLOW_FIX ? "The run stops by itself after 30 minutes, or stop it now." : "What the assistant does is in its chat.";
    return [workingNote(took >= 60 * 1000 ? words + " · " + span(f.asked) : words, title),
      f.stop ? h("button", { onclick: () => act({ type: "assistant.stop", id: f.stop }) }, "Stop") : null];
  }
  if (f.pushed) return h("span", { class: "muted busy" }, `Pushed · waiting for ${p.host || "the code host"} to check again`);
  if (f.committed) return h("span", { class: "muted busy" }, "Merged · waiting for your push");
  if (f.problem) return [h("span", { class: "warn" }, f.problem), again("Try again")];
  return null;
}

function ownFix(p) {
  const f = p.fix, key = "fix:" + p.id;
  const ask = (label) => withPicker(key, h("button", { class: "primary", onclick: () => act({ type: "pr.fixConflicts", pr: p.id, ...picked(key) }) }, label));
  if (!f?.ready) return fixState(p, ask) || ask("Fix the conflict");
  const files = f.files?.length ? (f.files.length === 1 ? "1 file resolved" : `${f.files.length} files resolved`) : "merged without conflicts";
  const tests = FIX_TESTS[f.tests] || "the tests were not mentioned";
  const push = () => dialog("Push the fix?",
    h("div", {},
      h("p", {}, h("strong", {}, p.title), " — ", prName(p)),
      h("p", {}, "It pushes the merge of ", h("code", {}, p.base), " into ", h("code", {}, p.head), " to ", h("code", {}, p.head), " only", p.host ? ` on ${p.host}, under your name.` : ", under your name.", " Never forced, and never to ", h("code", {}, p.base), "."),
      f.files?.length ? h("ul", {}, f.files.map((name) => h("li", {}, h("code", {}, name)))) : null,
      h("p", { class: f.tests === "failed" ? "warn" : "muted" }, tests[0].toUpperCase() + tests.slice(1) + "."),
      f.diff ? h("details", {}, h("summary", {}, "The changes"), h("pre", { class: "fix-diff" }, f.diff)) : null),
    "Push the fix",
    () => act({ type: "pr.pushFix", pr: p.id }, "Pushed the fix to " + p.head));
  return [h("span", { class: f.tests === "failed" ? "warn" : "muted" }, `Fixed: ${files}, ${tests}`),
    f.pushNote ? h("span", { class: "warn" }, f.pushNote) : null,
    h("button", { class: "primary", onclick: push }, "Push the fix")];
}

/** A task's way out of a conflict: its assistant fixes its own branch, in the task's chat; what came of it is on its pull request. */
export function fixConflicts(t, p = (state.snap?.pullRequests || []).find((q) => q.task === t?.key && q.conflict)) {
  if (!t) return null;
  const ask = (label) => h("button", { class: "primary", onclick: () => act({ type: "task.fixConflicts", task: t.key }) }, label);
  return (p && fixState(p, ask)) || ask("Fix the conflict");
}

export function checksLine(t) {
  const words = { passed: "The assistant's own tests passed", failed: "The assistant's own tests failed", pending: "The assistant's tests are still running" };
  if (!t.checks?.tests) return null;
  return h("span", { class: t.checks.tests === "failed" ? "warn" : "muted" }, words[t.checks.tests]);
}

// --- model and effort ---

const MODELS = [["", "Automatic", "spark"], ["opus", "Opus", "claude"], ["fable", "Fable", "claude"], ["sonnet", "Sonnet", "claude"], ["haiku", "Haiku", "claude"], ["codex", "Codex", "codex"], ["gemini", "Gemini", "gemini"]];
const EFFORTS = [["", "Automatic"], ["low", "Low"], ["medium", "Medium"], ["high", "High"], ["xhigh", "Extra high"], ["max", "Max"]];
const face = (kind) => (kind === "claude" ? mark("claude") : icon(kind));

/**
 * Who answers and how hard it thinks: a round button with the agent's mark, the choice in a pop-up.
 * It applies to one request and is not remembered.
 */
export function picker(key, joined = false, look = "") {
  const model = state.drafts[key + ":model"] || "", effort = state.drafts[key + ":effort"] || "";
  const [, name, kind] = MODELS.find(([v]) => v === model) || MODELS[0];
  const says = `Model: ${name} · effort: ${EFFORTS.find(([v]) => v === effort)?.[1] || "Automatic"}`;
  const set = (what, v) => { state.drafts[key + ":" + what] = v; changed(); };
  // beside a button, Auto is the accent's star alone; its name stays for those who listen
  const auto = joined && !model;
  const label = auto ? "Auto" + (effort ? ` · effort: ${EFFORTS.find(([v]) => v === effort)?.[1]}` : "") : says;
  const caret = h("span", { class: "caret", "aria-hidden": "true" }, "▾");
  const shown = auto ? [h("span", { class: "auto-star" }, icon("spark")), caret] : joined ? [face(kind), h("span", {}, name), caret] : face(kind);
  return popup("pick:" + key, { class: "pick-button" + (joined ? " joined" + (look ? " " + look : "") : "") + (model || effort ? " chosen" : ""), title: label, "aria-label": label }, shown, () => [
    h("p", { class: "popup-title" }, "Who answers"),
    h("div", { role: "radiogroup", "aria-label": "Model", onkeydown: arrows }, MODELS.map(([v, text, k]) =>
      choice("radio", "Model:" + key, v, model === v, false, { class: model === v ? "pick-row on" : "pick-row", onclick: () => set("model", v) },
        h("span", { class: "pick-face" }, face(k)), h("span", { class: "grow" }, text), model === v ? h("span", { "aria-hidden": "true" }, "✓") : null))),
    h("p", { class: "popup-title" }, "How hard it thinks"),
    radios("Effort", EFFORTS, effort, (v) => set("effort", v)),
  ]);
}

/**
 * A button that starts the assistant and, joined to it as one split button, the choice of who does it:
 * the two halves share the button's look (filled, outlined or quiet), its height, one border and radius, and a thin divider.
 */
export function withPicker(key, button) {
  const cls = " " + (button.className || "") + " ";
  const look = cls.includes(" primary ") ? "primary" : cls.includes(" quiet ") ? "quiet" : "plain";
  return h("span", { class: "joined " + look }, button, picker(key, true, look));
}

export function picked(key) {
  const out = { model: state.drafts[key + ":model"] || "", effort: state.drafts[key + ":effort"] || "" };
  delete state.drafts[key + ":model"];
  delete state.drafts[key + ":effort"];
  return out;
}

// --- conversations ---

function answer(turn, i, conv) {
  const full = prefs.get("fullAnswers", true);
  const [first, rest] = firstParagraph(turn.text);
  const n = turn.steps?.length;
  return h("div", { class: "turn-assistant" },
    n ? fold(`steps:${conv}:${i}`, n === 1 ? "Took 1 step" : `Took ${n} steps`, () => h("ul", { class: "steps" }, turn.steps.map((s) => h("li", {}, s.text))), "did") : null,
    md(full ? turn.text : first),
    !full && rest ? fold(`rest:${conv}:${i}`, "The rest of the answer", () => md(rest), "did rest") : null,
    h("div", { class: "when" }, clock(turn.time), turn.tokens ? " · " + (turn.tokens >= 1000 ? (turn.tokens / 1000).toFixed(1) + "k" : turn.tokens) + " tokens" : ""));
}

/** The owner's message; what was quoted from a page ("> " lines at the start) is set apart from the owner's own words. */
function ownWords(text) {
  const lines = text.split("\n"), quote = [];
  while (lines[0]?.startsWith("> ")) quote.push(lines.shift().slice(2));
  const rest = lines.join("\n").trim();
  return [quote.length ? h("blockquote", {}, quote.join("\n")) : null, rest ? h("p", {}, rest) : null];
}

// A button that starts slow work spins the moment it is pressed, not only once the server says it is working.
// It stops when the work it started is over, when the server refuses it, or after three minutes at most.
const PRESS_LIMIT = 3 * 60 * 1000;
const pressedAt = {}; // key -> { at, seen }: pressedAt, and whether the server has said it is working since

/** Whether the work behind `key` is under way: the server says so, or it was just pressedAt and has not finished. */
export function underWay(key, busy) {
  const p = pressedAt[key];
  if (!p) return !!busy;
  if (busy) p.seen = true;
  else if (p.seen || Date.now() - p.at > PRESS_LIMIT) { delete pressedAt[key]; return false; }
  return true;
}

/** Send `action` for the button `key`, spinning at once. `busy()` reads whether the server is still at it. */
export async function press(key, action, busy) {
  const p = pressedAt[key] = { at: Date.now(), seen: false };
  changed();
  setTimeout(() => { if (pressedAt[key] === p) { delete pressedAt[key]; changed(); } }, PRESS_LIMIT);
  const ok = await act(action);
  if (pressedAt[key] === p && (!ok || !busy())) { delete pressedAt[key]; changed(); }
  return ok;
}

/**
 * Whether a block is being read now: "code" (the pull requests and reviews), "tracker", "chat" or "alerts";
 * with none named, whether any is. Each block fills by itself when its read lands.
 */
export function readingNow(block) {
  const r = state.snap?.reading || {}, chat = !!state.snap?.chat?.looking;
  return block ? !!r[block] || (block === "chat" && chat) : chat || Object.values(r).some(Boolean);
}

/** The quiet word beside a block whose new read has not landed yet; nothing otherwise. */
export const readingMark = (block) => (readingNow(block) ? h("span", { class: "muted small reading", role: "status" }, " · reading…") : null);

const looking = () => readingNow();

/** Whether the chat, the code host and the tracker are being read again. */
export const refreshing = () => underWay("refresh", looking());

/** Reads the chat, the code host and the tracker again. With a label it is a quiet button with words. */
export function refreshButton(label = "", what = "Read the chat, the code host and the tracker again") {
  const busy = refreshing();
  return h("button", { class: (label ? "quiet with-icon" : "icon-button") + (busy ? " spinning" : ""), disabled: busy, title: what, "aria-label": label ? null : what, onclick: () => press("refresh", { type: "context.refresh" }, looking) },
    icon("refresh"), label ? (busy ? "Reading…" : label) : null);
}

/**
 * What every general chat offers beside the conversation itself: read everything again,
 * and start a new chat, which removes what was said (asked first: it cannot be undone).
 */
export function chatTools(scope, words = false) {
  const fresh = () => dialog("Start a new chat?", h("p", {}, "Everything said in this chat is removed. The next question starts from nothing."), "Start a new chat",
    () => act({ type: "conversation.new", scope }));
  const empty = !conversationOf(scope)?.turns?.length;
  return h("span", { class: "chat-tools" }, refreshButton(words ? "Refresh context" : ""),
    h("button", { class: words ? "quiet with-icon" : "icon-button", disabled: empty, title: "Start a new chat: what was said here is removed", "aria-label": words ? null : "New chat", onclick: fresh }, icon("newchat"), words ? "New chat" : null));
}

/** What was asked of the assistant about one line, and its answers, as boxes under the line. */
export function askedUnder(conv, file, line, side) {
  const c = conversationOf(conv);
  return lineAsks(c?.turns, pendingFor(conv), file, line, side).map((a) => h("div", { class: "under note asked" },
    h("p", {}, h("strong", {}, "You asked the assistant"), a.time ? h("span", { class: "muted" }, " · " + ago(a.time)) : null),
    h("p", {}, a.question),
    a.answer ? [h("p", {}, h("span", { class: "src src-spark" }, icon("spark")), h("strong", {}, " The assistant")), md(a.answer)]
      : h("p", { class: "working", role: "status" }, h("span", { class: "src src-spark" }, icon("spark")), a.sending ? "Sending…" : c?.state === "working" ? "The assistant is answering…" : "No answer yet.")));
}

/**
 * A conversation with a message box. `make(text)` builds the action to send.
 * Enter sends, Shift+Enter makes a new line; input-method composition is respected.
 * The box, the model and the send button share one line.
 */
export function chat(conv, make, { last = 30, placeholder = "Write to the assistant", welcome = "Nothing has been said here yet." } = {}) {
  const c = conversationOf(conv);
  const turns = (c?.turns || []).slice(-last);
  const pending = pendingFor(conv);
  const key = "chat:" + conv;
  const submit = async () => {
    if (!(state.drafts[key] || "").trim() && !state.attached[conv]?.length) return;
    const files = takeAttached(conv);
    if (!files) return; // one is still being prepared
    const text = taken(key);
    const ok = await send(conv, { ...make(text), ...picked(key), ...(files.length ? { attachments: files.map((f) => f.id) } : {}) });
    if (!ok && files.length) giveBack(conv, files);
  };
  let shownDay = "";
  const dayLine = (time) => { // one line whenever the day changes, so it is clear when things were said
    const name = dayName(time);
    if (name === shownDay) return null;
    shownDay = name;
    return h("p", { class: "day-line" }, name);
  };
  return h("div", { class: "chat" },
    h("div", { class: "turns", data: { stick: conv } },
      !turns.length && !pending.length ? h("p", { class: "empty welcome" }, h("span", { class: "src src-spark" }, icon("spark")), welcome) : null,
      turns.map((t, i) => [dayLine(t.time),
        t.role === "owner" ? h("div", { class: "turn-owner" }, ownWords(t.text), sentFiles(t.files), h("div", { class: "when" }, clock(t.time)))
          : t.role === "event" ? h("p", { class: "turn-event" }, t.text, " · " + clock(t.time))
            : answer(t, i, conv)]),
      pending.map((p) => h("div", { class: "turn-owner pending" }, p.text ? h("p", {}, p.text) : null, h("div", { class: "when" }, "sending…"))),
      // Work handed to a background agent: the chat stays free, each piece can be stopped on its own.
      (c?.background || []).map((b) => h("p", { class: "working background", role: "status" }, h("span", { class: "src src-spark" }, icon("spark")),
        h("span", { class: "grow" }, "In the background: ", h("strong", {}, b.about), b.text ? " · " + b.text : ""),
        h("button", { onclick: () => act({ type: "assistant.stop", id: b.id }) }, "Stop"))),
      c?.state === "working" ? h("p", { class: "working", role: "status" }, h("span", { class: "src src-spark" }, icon("spark")), "Working…") : null),
    conv === "app" ? applyLine() : null,
    attachedRow(conv),
    h("div", { class: "compose", ondragover: (e) => { if (e.dataTransfer?.types?.includes("Files")) e.preventDefault(); }, ondrop: (e) => takeFiles(conv, e) },
      input(key, {
        rows: 1, placeholder, "aria-label": placeholder,
        onpaste: (e) => takeFiles(conv, e),
        onkeydown: (e) => {
          if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); submit(); }
        },
      }),
      h("div", { class: "compose-row" }, attachTools(conv), picker(key),
        h("button", { class: "send", title: "Send", "aria-label": "Send", onclick: submit }, icon("up")))));
}

// One line above the input of the chat that changes the app, when the
// assistant changed the app's code: the owner applies it there. After a
// click it says how it went, in a few words.
const FAILED = { build: "it did not build", vet: "the checks failed", tests: "the tests failed" };
let pressed = -1; // how many turns the chat had when the owner applied from here; the result shows until it goes on
function applyLine() {
  const a = isOwn() ? state.snap.app.apply : null, turns = conversationOf("app")?.turns?.length || 0;
  if (a?.state === "changed" || a?.state === "rolledBack" || pressed !== turns) pressed = -1;
  if (!a && pressed < 0) return null;
  const press = (label, what) => h("button", { data: { key: "apply:" + what }, onclick: async () => { if ((await applyCode(what)) && what === "apply") pressed = turns; changed(); } }, label);
  const [text, button] =
    !a ? ["Applied"]
      : a.state === "applying" ? ["Applying…"]
        : a.state === "failed" ? [`Not applied: ${FAILED[a.step] || "it failed"}`, press("OK", "dismiss")]
          : a.state === "rolledBack" ? ["The new code did not start · rolled back", press("OK", "dismiss")]
            : ["The app's code changed", press("Apply", "apply")];
  return h("p", { class: "apply-line", role: "status" }, h("span", { class: "grow" }, text), button);
}

// --- diff ---

const isTest = (name) => /(_test\.|\.test\.|\.spec\.|(^|\/)tests?\/)/.test(name);

/**
 * A unified diff. `under(file, line)` returns what is shown under a line;
 * `editor(file, line)` returns the editor opened by activating a line.
 */
/** The way to the code a pull request does not change: every file of the project, and from there a whole file or where a name is used. Quiet, in the line above the files. */
export const allFiles = (id) => h("button", { class: "quiet tree-all", title: "Every file of the project as this pull request leaves it. Double-click a name in the code to see where it is used", onclick: () => openCode(id) }, "All files");

/**
 * The changes of a pull request, file by file. code, when given, opens the
 * code beyond the changes: a whole file or where a name is used. comments(path)
 * counts the open comments of reviewers on a file or under a folder, shown on
 * the files above; onTalk(path) opens the first on a file.
 */
export function diffView(id, files, { under, editor, marked, code, comments = null, onTalk = null }) {
  if (files === "loading" || !files) return h("p", { class: "loading", role: "status" }, "Loading the changes…");
  if (files === "failed") return empty("The changes could not be loaded.");
  if (!files.length) return empty("Nothing to show yet.");
  return h("div", { class: "diff" }, changedFiles(id, files, { all: code ? allFiles(id) : null, comments, onTalk }), files.map((f) => {
    const key = `file:${id}:${f.name}`;
    const openByDefault = !isTest(f.name) || marked(f.name);
    const total = f.added + f.removed, green = total ? Math.round((f.added / total) * 5) : 0;
    const stat = h("span", { class: "diffstat", "aria-label": `${f.added} added, ${f.removed} removed` },
      h("span", { class: "plus" }, "+" + f.added), " ", h("span", { class: "minus" }, "−" + f.removed), " ",
      h("span", { class: "blocks", "aria-hidden": "true" }, [0, 1, 2, 3, 4].map((i) => h("span", { class: !total ? "" : i < green ? "g" : "r" }))));
    // A file that is gone has no whole to show.
    const whole = code && f.lines.some((l) => l.new) ? h("button", { class: "quiet whole-file", onclick: (e) => { e.preventDefault(); code({ file: f.name }); } }, "Whole file") : null;
    // A double click selects a name: the sheet says where else it stands. The line's own click has opened the comment box by then, so it is closed again.
    const uses = code ? () => { const word = selectedName(); if (!word) return; state.open.editor = null; changed(); code({ word }); } : null;
    const block = folding(key, h("span", { class: "file-head" }, h("span", { class: "file-name" }, f.name), whole, stat), () =>
      h("div", { class: "lines", role: "table", "aria-label": f.name, ondblclick: uses }, f.lines.map((l) => {
        if (l.kind === "cut") return h("div", { class: "line cut" }, h("span", { "aria-hidden": "true" }, "⋯ "), l.text);
        const n = l.kind === "del" ? l.old : l.new, side = l.kind === "del" ? "old" : "new";
        const openKey = `${id}:${f.name}`, here = state.open.editor?.at === openKey && state.open.editor.line === n && state.open.editor.side === side;
        const row = h("div", {
          class: "line " + l.kind, role: "row", tabindex: editor ? "0" : null,
          "aria-label": editor ? `Line ${n}: comment on it` : null,
          // selecting text in a line is not a wish to comment on it
          onclick: editor ? () => { if (String(window.getSelection?.() || "").trim()) return; state.open.editor = here ? null : { at: openKey, line: n, side, code: l.text }; changed(); } : null,
          onkeydown: editor ? (e) => { if (e.key === "Enter") e.currentTarget.click(); } : null,
        },
          h("span", { class: "num" }, l.old || ""), h("span", { class: "num" }, l.new || "", editor ? h("span", { class: "add-note", "aria-hidden": "true" }, "+") : null),
          h("span", { class: "sign", "aria-hidden": "true" }, l.kind === "add" ? "+" : l.kind === "del" ? "−" : " "),
          h("span", { class: "code" }, l.text));
        return [row, under(f.name, n, side), here && editor ? editor(f.name, n, side, l.text) : null];
      })), openByDefault, null);
    block.setAttribute("data-file", f.name);
    return block;
  }));
}

/** "+12 −3" in the diff's colours. */
const plusMinus = (added, removed) => h("span", { class: "diffstat", "aria-label": `${added} added, ${removed} removed` },
  h("span", { class: "plus" }, "+" + added), " ", h("span", { class: "minus" }, "−" + removed));

/** Opens a file's diff and brings it into view. */
export function jumpToFile(id, name) {
  state.open[`file:${id}:${name}`] = true;
  state.open[`at:${id}`] = name; // marked in the list of files
  changed();
  setTimeout(() => {
    const all = document.querySelectorAll ? [...document.querySelectorAll(".diff > details")] : [];
    all.find((d) => d.getAttribute("data-file") === name)?.scrollIntoView?.({ block: "start" });
  }, 0);
}

/**
 * The changed files above the diff, calm: a line with "All files" at its
 * right (and, when every file is under one folder, that folder's name once);
 * then a few files flat, or more as folders that fold, closed until opened,
 * a closed folder with its +/−. A folder that only holds one folder is one row
 * with it. What is opened stays so while the page is open. A file jumps to its
 * diff; the one last jumped to is marked softly. A file or folder with open
 * comments of reviewers says how many; on a file the count opens the first.
 * The tree is the one the code sheet uses too.
 */
const trees = new WeakMap(); // the files of a diff → their folders, built once
export function changedFiles(id, files, { all = null, comments = null, onTalk = null } = {}) {
  const talk = comments || (() => 0), talkOn = onTalk;
  if (files.length < 2) return all ? h("div", { class: "tree-head" }, h("span", {}), all) : null; // one file is its own list
  const stat = (r) => plusMinus(r.added, r.removed);
  if (!asTree(files)) {
    const at = state.open[`at:${id}`];
    return h("nav", { class: "file-tree flat", "aria-label": "Changed files" },
      all ? h("div", { class: "tree-head" }, h("span", {}), all) : null,
      files.map((f) => {
        const cut = f.name.lastIndexOf("/"), n = talk(f.name);
        return h("button", { class: "tree-row tree-file" + (f.name === at ? " on" : ""), title: f.name, "aria-current": f.name === at ? "true" : null, onclick: () => jumpToFile(id, f.name) },
          h("span", { class: "tree-icon", "aria-hidden": "true" }, icon("file")),
          h("span", { class: "tree-name" }, cut > 0 ? h("span", { class: "tree-dirname" }, f.name.slice(0, cut + 1)) : null, f.name.slice(cut + 1)),
          n ? h("span", { class: "tree-talk", title: n === 1 ? "1 open comment" : `${n} open comments`, "aria-label": n === 1 ? "1 open comment" : `${n} open comments`,
            onclick: talkOn ? (e) => { e.stopPropagation(); talkOn(f.name); } : null }, icon("chat"), String(n)) : null,
          h("span", { class: "tree-stat" }, stat(f)));
      }));
  }
  if (!trees.has(files)) trees.set(files, fileTree(files));
  return h("nav", { class: "changed-files" }, treeView({
    top: trees.get(files), label: "Changed files", head: all, talk, onTalk: talkOn,
    kept: { get: (path) => state.open[`tree:${id}:${path}`], set: (path, v) => { state.open[`tree:${id}:${path}`] = v; } },
    go: (path) => jumpToFile(id, path), at: () => state.open[`at:${id}`],
    folder: stat, file: stat,
  }));
}

export { link, taskView, prById };

// One document to read, on a project's or a task's list: its kind, its name
// (which opens it: a page of this app, or the file where it lives) and its
// date; on a project's list, the task it belongs to.
export const DOC_KIND = { drive: "Drive", attachment: "Attachment", file: "File", note: "Note", link: "Link" };
export function docRow(d, withTask = false) {
  return h("p", { class: "line-item doc" }, h("span", { class: "muted" }, (DOC_KIND[d.kind] || DOC_KIND.link) + " · "),
    d.link?.startsWith("#/") ? h("a", { href: d.link }, d.name) : link(d.link, d.name),
    h("span", { class: "muted" }, (withTask && d.task ? " · " + d.task : "") + (d.date ? " · " + day(d.date) : "")));
}
