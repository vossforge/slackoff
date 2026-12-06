// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One's own pull requests by ticket: on Home's pull requests column and on
// the pull requests page, the pull requests of one ticket are one card with
// the ticket's key and title; one for two tickets is under the first and
// says "also" the other; those for no ticket come after, as they are. Each
// keeps its own state, and the pull requests page counts what waits for one
// per pull request. Run by byticket_test.go: node web/testdata/byticket.mjs.

import { check, done, snapshot, settle } from "./page.mjs";

const now = new Date().toISOString();
const pr = (id, repo, number, title, extra = {}) => ({ id, repo, number, title, host: "GitHub", task: "", key: "", yours: true, kind: "code", state: "published",
  head: "b" + number, base: "main", updated: now, link: `https://code.example/${repo}/pull/${number}`, ci: { state: "ok", checks: [] }, reviewers: [], ...extra });
const pulls = [
  pr("acme/web#1", "acme/web", 1, "Scrubber keeps its place"),
  pr("acme/api#2", "acme/api", 2, "One seek bar for both"),
  pr("acme/web#3", "acme/web", 3, "Bump a decoder"),
  pr("acme/docs#4", "acme/docs", 4, "Document the seek bar", { state: "draft" }),
  pr("acme/api#5", "acme/api", 5, "Offline queue"),
];
const view = (group, text, tickets) => ({ group, text, turn: group === "problem" ? "problem" : "you", tickets });
Object.assign(snapshot, {
  capabilities: [...snapshot.capabilities, { id: "tasks", state: "ready", name: "Tasks" }, { id: "pulls", state: "ready", name: "Pull requests" }],
  repositories: [{ name: "acme/web", defaultBranch: "main" }, { name: "acme/api", defaultBranch: "main" }, { name: "acme/docs", defaultBranch: "main" }],
  tasks: [{ key: "KITE-12", title: "Seeking in the player", stage: 2, project: "" }],
  pullRequests: pulls,
  derived: {
    ...snapshot.derived,
    home: { count: 5, replies: [], problems: ["acme/api#2"], merges: [], pulls: ["acme/web#1", "acme/web#3", "acme/api#5"], order: [] },
    prs: {
      "acme/web#1": view("waiting", "Waits for a review", ["KITE-12"]),
      "acme/api#2": view("problem", "A check fails", ["KITE-12", "KITE-14"]),
      "acme/web#3": view("mine", "Answer a comment"),
      "acme/docs#4": view("draft", "A draft", ["KITE-12"]),
      "acme/api#5": view("waiting", "Waits for a review", ["LOOM-3"]),
    },
    tasks: { "KITE-12": { turn: "you", column: 2, text: "" } },
  },
});

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const cards = () => document.querySelectorAll(".ticket-group");
const titles = (el) => el.querySelectorAll(".title").map((t) => t.textContent);

// Home: KITE-12's two pull requests on Home are one card, with the task's title; LOOM-3's one is a card of its own; the one for no ticket comes last
location.hash = "#/";
store.changed();
await settle();
let groups = cards();
check(groups.length === 2, "Home has a card for each ticket: " + groups.length);
const kite = groups.find((g) => g.dataset.ticket === "KITE-12");
check(kite && kite.textContent.includes("Seeking in the player") && kite.textContent.includes("2 pull requests"), "the ticket's card has its key, title and count: " + kite?.textContent);
check(kite && titles(kite).join("|") === "One seek bar for both|Scrubber keeps its place", "the most urgent first inside it: " + (kite && titles(kite)));
check(kite?.querySelector(".also")?.textContent.includes("KITE-14"), "one for two tickets says also the other");
let all = document.querySelectorAll(".title").map((t) => t.textContent);
check(all.indexOf("Bump a decoder") > all.indexOf("Offline queue"), "the one for no ticket comes after the tickets: " + all);
check(!document.querySelector(".ticket-group .ticket-group"), "a card is not inside another");

// the pull requests page: KITE-12 is in the box of its failing pull request, with its draft too; the counts stay per pull request
location.hash = "#/prs";
store.changed();
await settle();
groups = cards();
const boxes = document.querySelectorAll(".group");
const problem = boxes.find((b) => b.textContent.includes("Failing checks"));
check(problem && titles(problem).join("|") === "One seek bar for both|Scrubber keeps its place|Document the seek bar", "the ticket's pull requests are in the box of the most urgent: " + (problem && titles(problem)));
check(!boxes.some((b) => b.textContent.includes("Drafts")), "the draft went with its ticket");
const rows = problem?.querySelectorAll(".pr-row") || [];
check(rows.map((r) => r.querySelector(".next")?.textContent).join("|").startsWith("A check fails|Waits for a review|A draft"), "each keeps its own state: " + rows.map((r) => r.querySelector(".next")?.textContent));
check(rows[0]?.querySelector(".also")?.textContent.includes("KITE-14"), "also on the pull requests page");
check(document.body.textContent.includes("2 of 5 wait for you."), "what waits for one is counted per pull request");
const needs = boxes.find((b) => b.textContent.includes("Needs you"));
check(needs && !needs.querySelector(".ticket-group") && titles(needs).includes("Bump a decoder"), "the one for no ticket is as it was");

done();
