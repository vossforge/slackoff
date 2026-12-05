// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// With one's own data no page sends an action only the test data does.
// Every page of one's own data is drawn, every button on it is pressed and
// every file chooser is given a file; none of what goes to the server may
// be in TEST_DATA_ONLY. The same list is in internal/live/reach_test.go,
// which checks that everything else has a handler there. Run by
// own_test.go: node web/testdata/reach.mjs.

import { draw, check, done, snapshot, served, settle } from "./page.mjs";

export const TEST_DATA_ONLY = ["access.signIn", "cleanup.run", "demo.reset", "knowledge.try", "task.release"];

const now = new Date().toISOString();
const ready = (id, name) => ({ id, name, state: "ready" });
Object.assign(snapshot, {
  capabilities: [ready("assistant", "Assistant"), ready("app", "Changing this app"), ready("pulls", "Pull requests"), ready("tasks", "Tasks"), ready("chat", "Chat"), ready("errors", "Errors")],
  // what lets the test data's controls show there: sign-ins that ended, a cleanup, a file chooser
  accesses: [
    { id: "claude-code", name: "Claude Code", status: "expired", signIn: "app", note: "Installed, but not signed in." },
    { id: "github", name: "GitHub", status: "expired", signIn: "token", note: "Sign-in ended." },
    { id: "gitlab", name: "GitLab", status: "missing", signIn: "token", note: "Not connected." },
  ],
  cleanup: { lastRun: now, compacted: 1, stillLong: 0, running: false },
  knowledge: { archives: [], summary: "", stale: false, reading: false, maxUpload: 1 << 20, maxFile: 1 << 20, pretend: false },
  stages: ["Not started", "Building", "Ready", "Published", "In review", "Merged"],
  repositories: [{ name: "shop", kind: "code", defaultBranch: "main" }],
  projects: [{ id: "shop", name: "shop", focus: "", nextMeeting: null, decisionsThisWeek: [], notes: [{ id: "doc-1", title: "Summary: shop", updated: now }], brief: null }],
  tasks: [{ key: "SHOP-1", project: "shop", title: "Round the tax", summary: "Round the tax", started: true, stage: 1, stageDates: [], steps: [], checks: { tests: "", notes: [] }, plan: "1. Round half up.", updated: now }],
  pullRequests: [{ id: "pr-1", host: "GitHub", repo: "example-org/shop", number: 7, title: "Fix the cart total", task: "", state: "published", ci: { state: "none", checks: [] }, reviewers: [], updated: now }],
  errors: { groups: [] },
  settings: { theme: "system", favourites: [], doNotPing: [], taskOrder: [], schedule: { trackerSync: true, overnight: false, noCleanup: false }, answerStyle: "" },
  setup: { engine: "claude-code", engines: [{ id: "claude-code", name: "Claude Code", installed: true }], keyPlace: "file" },
  server: { online: true, freeDiskGb: 20, source: "live" },
  derived: { home: { count: 0, chat: [], work: [], reviews: [], questions: [], approvals: [], messages: [], replies: [], merges: [], problems: [], pulls: [], plans: [] },
    prs: { "pr-1": { text: "Waiting for review", turn: "theirs" } }, tasks: { "SHOP-1": { text: "Building", turn: "assistant", column: 1, actions: [] } },
    projects: { shop: { done: 0, inReview: 0, inProgress: 1, notStarted: 0, mine: 0 } }, live: { state: "idle" } },
});

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
await settle();

const sent = () => served.filter((r) => r.path === "api/action").map((r) => JSON.parse(r.body).type);
const pages = ["#/", "#/settings/connections", "#/settings/scope", "#/settings/behaviour", "#/settings/app", "#/settings/app?at=diagnostics", "#/settings/connections?at=hosts", "#/projects", "#/project/shop", "#/task/SHOP-1", "#/prs", "#/assistant", "#/assistant?at=knowledge", "#/errors", "#/note/shop/doc-1"];
let pressed = 0;
for (const page of pages) {
  location.hash = page;
  store.changed();
  try { await settle(); } catch (e) { check(false, `${page} is not drawn: ${e.stack.split("\n").slice(0, 3).join(" ")}`); continue; }
  // press what is there, and what opens after: a form opened by a button has its own buttons
  for (let round = 0; round < 2; round++) {
    for (const b of document.querySelectorAll("button")) {
      if (location.hash !== page) { location.hash = page; store.changed(); await settle(); }
      try { b.click(); pressed++; await settle(); } catch { /* a button whose page went away */ }
    }
    for (const input of document.querySelectorAll("input").filter((i) => i.getAttribute("type") === "file")) {
      try { input.fire("change", { target: { files: [{ name: "notes.md", size: 10 }], value: "" } }); await settle(); } catch { /* the upload is not served here */ }
    }
  }
}
check(pressed > 50, `only ${pressed} buttons were pressed: the pages are not drawn`);
const types = new Set(sent());
for (const t of TEST_DATA_ONLY) check(!types.has(t), `with one's own data a page sends ${t}`);

// a document is asked for with one's own data too: from the project, and from a started task
for (const [page, scope, task] of [["#/project/shop", "shop", ""], ["#/task/SHOP-1", "shop", "SHOP-1"]]) {
  location.hash = page; store.changed(); await settle();
  const open = document.querySelectorAll("button").find((b) => b.getAttribute("aria-label") === "Write a document");
  check(open, `${page}: no way to ask for a document`);
  if (!open) continue;
  open.click(); await settle();
  document.querySelectorAll("button").find((b) => b.textContent.startsWith("Write it"))?.click(); await settle();
  const asked = served.filter((r) => r.path === "api/action").map((r) => JSON.parse(r.body)).find((a) => a.type === "document.write" && a.task === task);
  check(asked?.scope === scope && asked?.mode === "summary", `${page}: the document is not asked for: ${JSON.stringify(asked)}`);
}
check(!served.some((r) => r.path === "api/action" && JSON.parse(r.body).type === "knowledge.try") && served.some((r) => r.path.startsWith("api/upload") || r.path.startsWith("api/knowledge")), "a chosen file is not uploaded with one's own data: " + JSON.stringify([...new Set(served.map((r) => r.path))]));
console.log("sent:", [...types].sort().join(" "));
done();
