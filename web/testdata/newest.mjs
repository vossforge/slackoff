// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Tasks stand newest first on a project's board and in its list, by the
// latest activity the server worked out; one with no time goes last, the
// same moment falls back to the key, and an order the owner once gave by
// hand is no longer followed. Each card says quietly when it last moved.
// Run by newest_test.go: node web/testdata/newest.mjs.

import { check, done, snapshot, settle } from "./page.mjs";

const hoursAgo = (n) => new Date(Date.now() - n * 3600e3).toISOString();
const t = (key, title) => ({ key, project: "shop", title, stage: 0 });
const v = (latest) => ({ turn: "not_started", column: 0, text: "", ...(latest ? { latest } : {}) });
Object.assign(snapshot, {
  capabilities: [...snapshot.capabilities, { id: "tasks", state: "ready", name: "Tasks" }],
  projects: [{ id: "shop", name: "Shop", focus: "", nextMeeting: null, decisionsThisWeek: [], notes: [], brief: null }],
  tasks: [t("ENG-1", "Round the tax"), t("ENG-2", "Receipts"), t("ENG-3", "Gift cards"), t("ENG-4", "Coupons"), t("ENG-5", "Wish list")],
  stages: ["Not started", "Planned", "Building", "In review", "Merging", "Done"],
  derived: { home: { count: 0 }, prs: {}, live: { state: "idle" },
    tasks: { "ENG-1": v(hoursAgo(50)), "ENG-2": v(hoursAgo(2)), "ENG-3": v(), "ENG-4": v(hoursAgo(5)), "ENG-5": v(hoursAgo(5)) },
    projects: { shop: { done: 0, inReview: 0, inProgress: 0, notStarted: 5, mine: 0 } } },
});
snapshot.settings = { ...snapshot.settings, taskOrder: ["ENG-3", "ENG-1"] }; // an old order by hand: ignored

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const want = "ENG-2 ENG-4 ENG-5 ENG-1 ENG-3";
const keys = () => document.querySelectorAll(".key").map((k) => k.textContent.trim()).filter((k) => k.startsWith("ENG-")).join(" ");

location.hash = "#/project/shop";
store.prefs.set("projectView", "board");
store.changed();
await settle();
check(keys() === want, "the board is newest first: " + keys());
const text = document.body.textContent;
check(text.includes("2 hours ago") && text.includes("2 days ago"), "each card says when it last moved: " + text.slice(0, 400));

store.prefs.set("projectView", "list");
store.changed();
await settle();
check(keys() === want, "the list is newest first too: " + keys());
check(store.newest(snapshot.tasks).map((x) => x.key).join(" ") === want, "the shared rule: newest, then the key, the timeless last");
done();
