// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The box under a line of a pull request offers both, always, with one's own
// data: a comment for the code host, the button saying where it goes, and a
// question for the assistant, which answers under the line. On one's own
// published pull request "Post on GitHub" asks first and sends line.comment;
// "Ask the assistant" sends pr.ask with the line quoted, task or not. On a
// review, "Add to my review" keeps the comment and "Ask the assistant" is
// there whether or not the assistant reviewed it. Run by lineask_test.go:
// node web/testdata/lineask.mjs.

import { check, done, snapshot, served, serving, settle } from "./page.mjs";
import { lineAsks, lineHead, lineQuote } from "../static/js/lineask.js";

// a dialog that opens and closes, as the browser's does
const make = document.createElement;
document.createElement = (t) => {
  const e = make(t);
  if (t === "dialog") {
    e.showModal = () => { e.isOpen = true; };
    e.close = () => { e.isOpen = false; e.parentNode.children = e.parentNode.children.filter((c) => c !== e); };
  }
  return e;
};

// --- the quote, and finding the question and its answer again ---
check(lineHead("src/cart.ts", 12, "new") === "> src/cart.ts, line 12:", "the head of a question: " + lineHead("src/cart.ts", 12, "new"));
check(lineHead("src/cart.ts", 3, "old") === "> src/cart.ts, removed line 3:", "a removed line is not named so");
check(lineQuote("src/cart.ts", 12, "new", "  total += tax  ", "Why here?") === "> src/cart.ts, line 12: total += tax\nWhy here?", "the quote: " + lineQuote("src/cart.ts", 12, "new", "  total += tax  ", "Why here?"));
const t0 = "2026-12-01T10:00:00Z";
const turns = [
  { role: "owner", text: "> src/cart.ts, line 12: total += tax\nWhy here?", time: t0 },
  { role: "event", text: "Reading", time: t0 },
  { role: "assistant", text: "Because the tax is added once.", time: t0 },
  { role: "owner", text: "> src/cart.ts, line 120: x\nAnd this?", time: t0 },
  { role: "owner", text: "> src/cart.ts, line 12: total += tax\nIs it rounded?", time: t0 },
];
const asks = lineAsks(turns, [{ text: "> src/cart.ts, line 12: total += tax\nThird?" }], "src/cart.ts", 12, "new");
check(asks.length === 3, "three questions about line 12, not line 120: " + JSON.stringify(asks));
check(asks[0].question === "Why here?" && asks[0].answer === "Because the tax is added once." && !asks[0].waiting, "the answer is under its question: " + JSON.stringify(asks[0]));
check(asks[1].question === "Is it rounded?" && asks[1].waiting && !asks[1].sending, "a question with no answer yet waits: " + JSON.stringify(asks[1]));
check(asks[2].sending, "a message not read back yet is being sent");
check(lineAsks(turns, [], "src/cart.ts", 12, "old").length === 0, "a removed line 12 is another line");

// --- the pages, with one's own data ---
const now = new Date().toISOString();
const pull = { id: "pr-7", host: "GitHub", repo: "example-org/shop", number: 7, title: "Round the tax", task: "", state: "published", yours: true, kind: "code",
  head: "mia/tax", base: "main", ci: { state: "none", checks: [] }, reviewers: [], updated: now };
const local = { ...pull, id: "local:SHOP-1", number: 0, title: "Local tax", state: "ready", task: "SHOP-1" };
const review = { id: "rv-9", host: "GitHub", repo: "example-org/shop", number: 9, author: "lantern", title: "Gift cards", head: "lantern/gift", base: "main",
  status: "new", time: now, drafts: [], tickets: [], link: "https://github.example/example-org/shop/pull/9" };
Object.assign(snapshot, {
  capabilities: [...snapshot.capabilities, { id: "pulls", state: "ready", name: "Pull requests" }],
  repositories: [{ name: "shop", kind: "code", defaultBranch: "main" }],
  tasks: [{ key: "SHOP-1", project: "shop", title: "Round the tax", started: true, stage: 1, stageDates: [], steps: [], checks: { tests: "", notes: [] }, updated: now }],
  pullRequests: [pull, local], reviewRequests: [review],
  derived: { ...snapshot.derived, home: { count: 0, chat: [], work: [], reviews: [], questions: [], approvals: [], messages: [], replies: [], merges: [], problems: [], pulls: [], plans: [] }, prs: { "pr-7": { text: "Waits for a review", turn: "colleagues" }, "local:SHOP-1": { text: "Ready", turn: "mine" } }, tasks: { "SHOP-1": { text: "Building", turn: "assistant", column: 1, actions: [] } } },
});
const diff = { files: [{ name: "src/cart.ts", added: 1, removed: 0, lines: [{ kind: "ctx", old: 11, new: 11, text: "let total = 0" }, { kind: "add", old: 0, new: 12, text: "total += tax" }] }] };
let refuse = "";
const said = { "pr:pr-7": { state: "idle", turns: [{ role: "owner", text: "> src/cart.ts, line 12: total += tax\nWhy here?", time: now }, { role: "assistant", text: "Because the tax is added once.", time: now }] } };
serving((path) => {
  if (path.startsWith("api/diff")) return diff;
  if (path.startsWith("api/conversation")) return said[decodeURIComponent(path.split("scope=")[1])] || { state: "idle", turns: [] };
  if (path === "api/action" && refuse) return undefined; // the stand-in answers 404: refused
  if (path === "api/action") return { snapshot };
  return undefined;
});

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const { state } = store;
await settle();

const actions = () => served.filter((r) => r.path === "api/action").map((r) => JSON.parse(r.body));
// a button of the box under the line; its words may end with the keys that send
const words = (b) => b.textContent.replace(/\s*(⌘|Ctrl).*$/, "").trim();
const button = (label) => (document.querySelector(".editor")?.querySelectorAll("button") || []).find((b) => words(b) === label);
const go = async (hash) => { location.hash = hash; store.changed(); await settle(); await settle(); };
const openLine = async (id, draftKey, text) => {
  state.open.editor = { at: `${id}:src/cart.ts`, line: 12, side: "new", code: "total += tax" };
  state.drafts[draftKey] = text;
  store.changed(); await settle();
};
const dialogOpen = () => document.querySelectorAll("dialog").at(-1);

// 1. one's own published pull request, no task
await go("#/changes/pr-7");
check(document.body.textContent.includes("Because the tax is added once."), "the assistant's answer is not under the line");
check(document.querySelectorAll(".asked").length === 1, "the question asked before is not one box under the line");
await openLine("pr-7", "note:pr-7:src/cart.ts:12", "Please round this");
check(!!button("Post on GitHub"), "no Post on GitHub: " + document.querySelectorAll("button").map((b) => b.textContent).join(" | "));
check(!!button("Ask the assistant"), "no Ask the assistant on one's own pull request without a task");
check(!button("Leave a comment") && !button("Discuss with the assistant"), "the old words are still there");
let before = actions().length;
button("Post on GitHub").click(); await settle();
check(actions().length === before, "the comment was posted before the yes");
const sheet = dialogOpen();
check(sheet && sheet.textContent.includes("posted on GitHub under your name"), "the question does not say where it goes");
sheet.querySelectorAll("button").find((b) => b.textContent === "Post my comment").click(); await settle();
let last = actions().at(-1);
check(last?.type === "line.comment" && last.pr === "pr-7" && last.line === 12 && last.text === "Please round this", "Post on GitHub sent " + JSON.stringify(last));

await openLine("pr-7", "note:pr-7:src/cart.ts:12", "Is the tax rounded?");
button("Ask the assistant").click(); await settle();
last = actions().at(-1);
check(last?.type === "pr.ask" && last.pr === "pr-7" && last.text === "> src/cart.ts, line 12: total += tax\nIs the tax rounded?", "Ask the assistant sent " + JSON.stringify(last));
check(state.open.editor == null, "the box stays open after asking");

// a refused comment is one line, not lost silently
refuse = "yes";
state.notices = [];
await openLine("pr-7", "note:pr-7:src/cart.ts:12", "Please round this");
button("Post on GitHub").click(); await settle();
dialogOpen().querySelectorAll("button").find((b) => b.textContent === "Post my comment").click(); await settle();
check(state.notices.some((n) => n.kind === "error" && !n.text.includes("\n")), "a refused comment says nothing: " + JSON.stringify(state.notices));
refuse = "";

// 2. a local branch with one's own data: the assistant first; the host only once it is published
await go("#/changes/" + encodeURIComponent("local:SHOP-1"));
await openLine("local:SHOP-1", "note:local:SHOP-1:src/cart.ts:12", "Why?");
check(!!button("Ask the assistant") && !!button("Post on GitHub"), "a local branch does not offer both: " + document.querySelectorAll("button").map((b) => b.textContent).join(" | "));
before = actions().length; state.notices = [];
button("Post on GitHub").click(); await settle();
check(actions().length === before && state.notices.some((n) => n.text.includes("not published yet")), "posting from a local branch does not say why it cannot: " + JSON.stringify(state.notices));
button("Ask the assistant").click(); await settle();
last = actions().at(-1);
check(last?.type === "note.add" && last.pr === "local:SHOP-1" && last.line === 12, "asking on a local branch sent " + JSON.stringify(last));

// 3. a review: kept for the review, or asked, before the assistant reviewed it
await go("#/review/rv-9");
await openLine("rv-9", "review-line:rv-9:src/cart.ts:12", "Why this?");
check(!!button("Add to my review"), "no Add to my review");
check(!!button("Ask the assistant"), "Ask the assistant waits for the assistant's review");
button("Ask the assistant").click(); await settle();
last = actions().at(-1);
check(last?.type === "review.ask" && last.id === "rv-9" && last.text.startsWith("> src/cart.ts, line 12: total += tax\n"), "asking on a review sent " + JSON.stringify(last));
await openLine("rv-9", "review-line:rv-9:src/cart.ts:12", "Mind the rounding");
button("Add to my review").click(); await settle();
last = actions().at(-1);
check(last?.type === "review.comment" && last.text === "Mind the rounding", "Add to my review sent " + JSON.stringify(last));

done();
