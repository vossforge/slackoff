// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Every pull request the server calls mergeable has the Merge button where
// it is shown: Home's card of a pull request no task holds, the pull
// requests page's row (one that needs no review too) and the task page's
// line. It asks first and sends pr.merge on the yes. One the server says
// cannot be merged has no button, and its line says why, never "ready to
// merge". Run by mergehere_test.go: node web/testdata/mergehere.mjs.

import { check, done, snapshot, settle, served, serving } from "./page.mjs";

const make = document.createElement;
document.createElement = (t) => {
  const e = make(t);
  if (t === "dialog") {
    e.showModal = () => { e.isOpen = true; };
    e.close = () => { e.isOpen = false; if (e.parentNode) e.parentNode.children = e.parentNode.children.filter((c) => c !== e); };
  }
  return e;
};

const now = new Date().toISOString();
const pr = (id, repo, number, title, extra = {}) => ({ id, repo, number, title, host: "GitHub", task: "", key: "", yours: true, kind: "code", state: "approved",
  head: "b" + number, base: "main", updated: now, link: `https://code.example/${repo}/pull/${number}`, ci: { state: "ok", checks: [] }, reviewers: [], ...extra });
const pulls = [
  pr("acme/web#1", "acme/web", 1, "Scrubber keeps its place"),
  pr("acme/api#2", "acme/api", 2, "Seek bar tokens"),
  pr("acme/docs#3", "acme/docs", 3, "Fix a typo", { state: "published" }),
  pr("acme/api#4", "acme/api", 4, "Cache the frames", { task: "KITE-12" }),
];
Object.assign(snapshot, {
  capabilities: [...snapshot.capabilities, { id: "tasks", state: "ready", name: "Tasks" }, { id: "pulls", state: "ready", name: "Pull requests" }],
  repositories: [{ name: "acme/web", defaultBranch: "main" }, { name: "acme/api", defaultBranch: "main" }, { name: "acme/docs", defaultBranch: "main" }],
  tasks: [{ key: "KITE-12", project: "", title: "Seeking in the player", summary: "Seeking in the player", started: true, stage: 4, stageDates: [], steps: [], checks: { tests: "", notes: [] }, updated: now }],
  pullRequests: pulls,
  derived: {
    ...snapshot.derived,
    home: { count: 3, replies: [], problems: [], merges: [], pulls: ["acme/web#1", "acme/api#2", "acme/docs#3"], order: [] },
    prs: {
      "acme/web#1": { turn: "you", group: "merge", text: "Approved; ready to merge", mergeable: true },
      "acme/api#2": { turn: "you", group: "mine", text: "Approved; your token can't merge here", mergeable: false, mergeBlock: "Your token can't merge here" },
      "acme/docs#3": { turn: "you", group: "merge", text: "No review is needed; ready to merge", mergeable: true },
      "acme/api#4": { turn: "you", group: "merge", text: "Approved; ready to merge", mergeable: true },
    },
    tasks: { "KITE-12": { turn: "you", column: 4, text: "", actions: [], pulls: [{ id: "acme/api#4", repo: "acme/api", number: 4, title: "Cache the frames", state: "approved", link: "https://code.example/acme/api/pull/4", host: "GitHub" }] } },
  },
});
serving((path) => (path === "api/action" ? { ok: true } : undefined));

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const show = async (hash) => { location.hash = hash; store.changed(); await settle(); };
const holder = (title) => document.querySelectorAll("article").find((a) => a.querySelector(".title")?.textContent === title);
const mergeIn = (el) => el?.querySelectorAll("button").find((b) => b.textContent === "Merge into main");

// Home: the ready ones have the button on their card; the one the token cannot merge says so and has none
await show("#/");
check(mergeIn(holder("Scrubber keeps its place")), "an approved pull request no task holds has Merge on Home: " + holder("Scrubber keeps its place")?.textContent);
check(mergeIn(holder("Fix a typo")), "one that needs no review has Merge on Home");
const held = holder("Seek bar tokens");
check(held && !mergeIn(held) && held.textContent.includes("your token can't merge here") && !held.textContent.includes("ready to merge"), "the held one says why and has no button: " + held?.textContent);

// the button asks first, then merges
mergeIn(holder("Scrubber keeps its place")).click();
await settle();
const sheet = document.querySelectorAll("dialog").at(-1);
check(sheet && sheet.textContent.includes("Merge this pull request?") && sheet.textContent.includes("acme/web"), "it asks first: " + sheet?.textContent);
check(!served.some((s) => s.path === "api/action"), "nothing is sent before the yes");
sheet.querySelectorAll("button").find((b) => b.textContent === "Merge into main").click();
await settle();
const sent = served.filter((s) => s.path === "api/action").map((s) => JSON.parse(s.body));
check(sent.length === 1 && sent[0].type === "pr.merge" && sent[0].pr === "acme/web#1", "the yes sends pr.merge: " + JSON.stringify(sent));

// the pull requests page: the same, one that needs no review included
await show("#/prs");
check(mergeIn(holder("Scrubber keeps its place")) && mergeIn(holder("Fix a typo")), "the ready rows have Merge");
check(!mergeIn(holder("Seek bar tokens")), "the held row has none");

// the task page: its pull request's card under Code has the button, and no second line repeats it above
await show("#/task/KITE-12");
const card = document.querySelectorAll("article.row-item").find((l) => l.textContent.includes("Cache the frames"));
check(card && mergeIn(card), "the task's pull request card has Merge: " + card?.textContent);
check(!document.querySelectorAll(".pull-line").length, "the pull request is not listed twice");


done();
