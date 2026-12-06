// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A task page whose ticket cannot be read does not wait forever: it shows
// the task's own summary and one quiet line to try again, which reads the
// ticket once more. Run by ticket_test.go: node web/testdata/ticket.mjs.

import { check, done, snapshot, served, serving, settle } from "./page.mjs";

snapshot.capabilities.push({ id: "tasks", state: "ready", name: "Tasks" }, { id: "tracker", state: "ready", name: "Tracker" });
snapshot.projects = [{ id: "shop", name: "Shop", notes: [], decisionsThisWeek: [] }];
snapshot.tasks = [{ key: "ENG-7", project: "shop", title: "Round the tax", summary: "Half a cent rounds up", started: false, steps: [], checks: { notes: [] }, link: "https://tracker.example/ENG-7" }];
snapshot.derived.tasks = { "ENG-7": { turn: "mine", text: "Start it" } };
let reads = 0, works = false;
serving((path) => {
  if (!path.startsWith("api/task?")) return undefined;
  reads++;
  if (!works) throw new Error("This task no longer exists");
  return { ticket: { reporter: "Kim", created: new Date().toISOString(), description: "The whole ticket", comments: [] }, conversation: null };
});
location.hash = "#/task/ENG-7";
await import("../static/js/app.js");
await settle();
await settle(); // the page is drawn, then the ticket is asked for

const said = () => document.querySelector(".task-main")?.textContent || "";
check(!said().includes("Reading the ticket"), "it waits forever: " + said());
check(said().includes("Half a cent rounds up") && said().includes("Could not read the ticket"), "no summary or no line: " + said());
check(reads === 1, `the ticket was read ${reads} times`);

works = true;
document.querySelectorAll(".task-main button").find((b) => b.textContent === "Try again").click();
await settle();
check(reads === 2 && served.filter((r) => r.path.startsWith("api/task?")).length === 2, "Try again did not read it again");
check(said().includes("The whole ticket") && !said().includes("Could not read"), "the ticket read again is not shown: " + said());
done();
