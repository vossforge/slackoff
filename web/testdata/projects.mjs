// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Projects with nothing in them wait behind a "+N quiet" fold, the hidden
// ones behind "Hidden (N)" with a Show button each; a project page hides its
// project with one quiet button and asks for its overview, which says while
// it is written and offers Refresh once it is. Run by projects_test.go:
// node web/testdata/projects.mjs.

import { check, done, snapshot, settle, served } from "./page.mjs";

const p = (id, name, extra = {}) => ({ id, name, focus: "", nextMeeting: null, decisionsThisWeek: [], notes: [], brief: null, ...extra });
const counts = (n) => ({ done: 0, inReview: 0, inProgress: 0, notStarted: n, mine: 0 });
Object.assign(snapshot, {
  capabilities: [...snapshot.capabilities, { id: "tasks", state: "ready", name: "Tasks" }],
  projects: [p("shop", "Shop"), p("receipts", "Receipts"), p("docs", "docs")],
  hiddenProjects: [{ id: "design-tokens", name: "design-tokens" }],
  tasks: [{ key: "ENG-1", project: "shop", title: "Round the tax", stage: 0 }, { key: "ENG-2", project: "receipts", title: "Receipts", stage: 0 }],
  stages: ["Not started", "Planned", "Building", "In review", "Merging", "Done"],
  derived: { home: { count: 0 }, prs: {}, tasks: { "ENG-1": { turn: "not_started", column: 0, text: "" }, "ENG-2": { turn: "not_started", column: 0, text: "" } },
    projects: { shop: counts(1), "receipts": counts(1), docs: counts(0) }, live: { state: "idle" } },
});

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const sent = () => served.filter((x) => x.path === "api/action").map((x) => JSON.parse(x.body));
const button = (label) => document.querySelectorAll("button").find((b) => b.textContent.trim() === label);

location.hash = "#/projects";
store.changed();
await settle();
let text = document.body.textContent;
const cards = document.querySelectorAll(".cards").map((c) => c.textContent);
check(cards[0]?.includes("Shop") && cards[0]?.includes("Receipts") && !cards[0]?.includes("docs"), "the projects with tasks are the cards: " + cards[0]);
const folds = document.querySelectorAll("details").map((d) => d.querySelector("summary")?.textContent);
check(folds.includes("+1 quiet") && folds.includes("Hidden (1)"), "the quiet and the hidden wait behind folds: " + folds);
check(!text.includes("design-tokens"), "the hidden project is not shown until its fold is opened");
store.state.open["projects:hidden"] = true;
store.changed();
await settle();
check(document.body.textContent.includes("design-tokens"), "opened, the fold lists the hidden project");
button("Show")?.click();
await settle();
check(sent().some((a) => a.type === "pick.set" && a.scope === "shown" && a.id === "design-tokens" && a.mode === "other"), "Show brings the project back: " + JSON.stringify(sent()));

location.hash = "#/project/shop";
store.changed();
await settle();
check(!!button("Write overview"), "a project with no overview offers to write one");
button("Write overview").click();
await settle();
check(sent().some((a) => a.type === "project.overview" && a.scope === "shop"), "Write overview asks for it");
check(!button("Hide") && button("Hide project")?.parentNode?.className === "row head-actions", "Hide is one of the project's actions in its head, not a lone link under the board");
button("Hide project").click();
await settle();
check(sent().some((a) => a.type === "pick.set" && a.scope === "shown" && a.id === "shop" && a.mode === "hidden"), "Hide puts the project away");

store.state.snap.projects[0] = p("shop", "Shop", { briefWriting: true });
store.changed();
await settle();
document.querySelectorAll("button").find((b) => b.textContent.trim() === "Overview")?.click();
await settle();
text = document.body.textContent;
check(text.includes("Writing the overview…") && !button("Write overview") && !button("Refresh"), "while it is written it says so, with no button: " + text.slice(0, 300));

store.state.snap.projects[0] = p("shop", "Shop", { briefError: "Stopped before it was written.",
  brief: { generatedAt: new Date().toISOString(), about: "A web shop.", ownerPart: "Keeps the checkout.", needs: [], blockers: [], areas: [], decisions: [], threads: [], documents: [] } });
store.changed();
await settle();
text = document.body.textContent;
check(text.includes("A web shop.") && !!button("Refresh") && text.includes("Stopped before it was written."), "once written it is shown, with Refresh and why the last try failed");
check(!document.querySelector(".known"), "a project with no source said says none");

// Where a project was found is said quietly: the tracker, a document, or both.
const known = { name: "Garden", goal: "Grow beans by June.", file: "notes/garden.md", tickets: ["ENG-1", "OLD-9"], people: ["Nell Hart"] };
store.state.snap.projects.push(p("garden", "Garden", { focus: "Grow beans by June.", from: ["document"], known }));
store.state.snap.projects[1] = p("receipts", "Receipts", { focus: "Print them", from: ["tracker", "document"], known: { ...known, name: "Receipts", goal: "Send them by mail" } });
store.state.snap.derived.projects.garden = counts(0);
location.hash = "#/projects";
store.changed();
await settle();
check(document.querySelectorAll(".cards")[0]?.textContent.includes("Garden"), "a project of the owner's documents is a card, not a quiet one");
location.hash = "#/project/garden";
store.changed();
await settle();
let line = document.querySelector(".known")?.textContent || "";
check(line.includes("From a document: notes/garden.md") && !line.includes("tracker") && !line.includes("Grow beans") && line.includes("Nell Hart"), "a project of a document says which: " + line);
const links = document.querySelectorAll(".known a").map((a) => a.getAttribute("href"));
check(links.length === 1 && links[0] === "#/task/ENG-1" && line.includes("OLD-9"), "a ticket the app has is a link, another only its key: " + links);
location.hash = "#/project/receipts";
store.changed();
await settle();
line = document.querySelector(".known")?.textContent || "";
check(line.includes("From the tracker · a document: notes/garden.md") && line.includes("Send them by mail"), "one of both says both, and the document's goal: " + line);
done();
