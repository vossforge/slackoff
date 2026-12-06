// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A ticket begun outside the app (its pull request is open, its tracker
// says it is in review) comes settled from the server: started, at its
// stage. Its page asks for no plan; a ticket not begun still does. Run by
// begun_test.go: node web/testdata/begun.mjs.

import { check, done, snapshot, settle } from "./page.mjs";

snapshot.capabilities.push({ id: "tasks", state: "ready", name: "Tasks" }, { id: "tracker", state: "ready", name: "Tracker" });
snapshot.stages = ["Plan", "Assistant works", "Your review", "Colleagues' review", "Merge", "Release"];
snapshot.projects = [{ id: "shop", name: "Shop", notes: [], decisionsThisWeek: [] }];
const ticket = (key, started, stage, trackerState) => ({ key, project: "shop", title: "Ticket " + key, summary: "", trackerState, started, stage,
  stageDates: [null, null, null, null, null, null], steps: [], checks: { notes: [] }, plan: "", link: "https://tracker.example/" + key });
snapshot.tasks = [ticket("ENG-8", true, 3, "Code Review"), ticket("ENG-9", false, 0, "Ready for dev")];
snapshot.derived.tasks = { "ENG-8": { turn: "colleagues", text: "Waiting for a review", actions: [], column: 3 }, "ENG-9": { turn: "not_started", text: "Not started", actions: [], column: 0 } };

location.hash = "#/task/ENG-8";
await import("../static/js/app.js");
const store = await import("../static/js/store.js");
await settle();
await settle();
const said = () => document.querySelector(".task-main")?.textContent || "";
const buttons = () => document.querySelectorAll(".task-main button").map((b) => b.textContent);
check(said().includes("Ticket ENG-8"), "the page is not drawn: " + said());
for (const asks of ["Start with a plan", "Plan overnight", "Build this plan", "Ask for the plan again"]) {
  check(!buttons().includes(asks), `a ticket in review offers “${asks}”: ` + buttons());
}

location.hash = "#/task/ENG-9";
store.changed();
await settle();
await settle();
check(buttons().includes("Start with a plan"), "a ticket not begun offers no start: " + buttons());
done();
