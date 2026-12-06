// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A project's own note from the owner's notes shows quietly on its page
// and opens in place; with several that could be it, the owner chooses
// one, and can leave it to the app again. The notes that went with a task
// or a review are one quiet line. Run by ownnote_test.go: node
// web/testdata/ownnote.mjs.

import { check, done, snapshot, settle, served } from "./page.mjs";

const p = (extra = {}) => ({ id: "shop", name: "Shop", focus: "", nextMeeting: null, decisionsThisWeek: [], notes: [], brief: null, ...extra });
Object.assign(snapshot, {
  capabilities: [...snapshot.capabilities, { id: "tasks", state: "ready", name: "Tasks" }],
  projects: [p({ own: { path: "", choices: ["notes/projects/shop.md", "notes/projects/shop/README.md"] } })],
  tasks: [],
  stages: ["Not started", "Planned", "Building", "In review", "Merging", "Done"],
  derived: { home: { count: 0 }, prs: {}, tasks: {}, projects: { shop: { done: 0, inReview: 0, inProgress: 0, notStarted: 0, mine: 0 } }, live: { state: "idle" } },
});

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const { notesWent } = await import("../static/js/parts.js");
const sent = () => served.filter((x) => x.path === "api/action").map((x) => JSON.parse(x.body));
const select = (label) => document.querySelectorAll("select").find((s) => s.getAttribute("aria-label") === label);

location.hash = "#/project/shop";
store.changed();
await settle();
let text = document.body.textContent;
check(!text.includes("Note: ") && !!select("Choose its note"), "two that could be its note: the owner is asked to choose: " + text.slice(0, 300));
select("Choose its note").fire("change", { target: { value: "notes/projects/shop.md" } });
await settle();
check(sent().some((a) => a.type === "project.note" && a.scope === "shop" && a.text === "notes/projects/shop.md"), "the choice is sent: " + JSON.stringify(sent()));

store.state.snap.projects[0] = p({ own: { path: "notes/projects/shop.md", text: "Sells **green tea**.", chosen: true, choices: ["notes/projects/shop.md", "notes/projects/shop/README.md"] } });
store.changed();
await settle();
const fold = document.querySelector("details.own-note");
check(fold?.querySelector("summary")?.textContent === "Note: projects/shop.md" && fold.getAttribute("open") === null, "the note is one quiet folded line: " + fold?.textContent);
check(fold.textContent.includes("green tea"), "the note opens in place: " + fold.textContent);
select("Another note").fire("change", { target: { value: "" } });
await settle();
check(sent().some((a) => a.type === "project.note" && a.scope === "shop" && a.text === ""), "the app may find it again: " + JSON.stringify(sent()));

store.state.snap.projects[0] = p({ own: { path: "notes/projects/shop.md", text: "Sells tea.", chosen: false, choices: ["notes/projects/shop.md"] } });
store.changed();
await settle();
check(!select("Another note"), "a note found by itself, with nothing else to choose, has no chooser");

check(notesWent([]) === null && notesWent(undefined) === null, "no notes, no line");
check(notesWent(["notes/tickets/gift-3.md", "notes/projects/shop.md"]).textContent === "With your notes: notes/tickets/gift-3.md, notes/projects/shop.md", "the notes that went along are one line");
done();
