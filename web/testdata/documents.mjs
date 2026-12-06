// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A project's page and a task's page list what there is to read in one
// calm "Documents" list: each with its kind, its name, which opens it, and
// its date. Run by documents_test.go: node web/testdata/documents.mjs.

import { check, done, snapshot, serving, settle } from "./page.mjs";
import { changed } from "../static/js/store.js";

const at = (d) => new Date(Date.UTC(2026, 2, d, 9)).toISOString();
const docs = [
  { kind: "note", name: "Tax rules", link: "#/note/shop/tax", date: at(5), task: "ENG-7" },
  { kind: "drive", name: "Pricing sheet", link: "https://docs.example.test/s/pricing", date: at(4) },
  { kind: "attachment", name: "receipt.png", link: "https://tracker.example.test/a/1", date: at(3), task: "ENG-7" },
  { kind: "file", name: "tax.go", link: "https://code.example.test/shop/tax.go", task: "ENG-7" },
];
snapshot.capabilities.push({ id: "tasks", state: "ready", name: "Tasks" });
snapshot.projects = [{ id: "shop", name: "Shop", notes: [{ id: "tax", title: "Tax rules", updated: at(5), task: "ENG-7" }, { id: "new", title: "Refunds", writing: true }], decisionsThisWeek: [], documents: docs }];
snapshot.tasks = [{ key: "ENG-7", project: "shop", title: "Round the tax", summary: "Half a cent", started: true, stage: 1, stageDates: [at(1), at(2), null, null, null, null], steps: [], checks: { notes: [] }, link: "https://tracker.example.test/ENG-7",
  documents: docs.map(({ task, ...d }) => d) }];
snapshot.derived.tasks = { "ENG-7": { turn: "assistant", text: "Working", actions: [] } };
serving((path) => (path.startsWith("api/task?") ? { ticket: null, conversation: null } : undefined));

location.hash = "#/project/shop";
await import("../static/js/app.js");
await settle();
const rows = () => [...document.querySelectorAll("p.doc")].map((p) => p.textContent);
const project = rows();
check(project.length === 4, "the project lists " + project.length + " documents: " + project.join(" | "));
check(project[0]?.startsWith("Note · Tax rules · ENG-7"), "a note, with its task and date: " + project[0]);
check(project[1]?.startsWith("Drive · Pricing sheet ·"), "a Drive file: " + project[1]);
check(project[2]?.startsWith("Attachment · receipt.png · ENG-7"), "an attachment: " + project[2]);
check(project[3] === "File · tax.go · ENG-7", "a file with no date: " + project[3]);
const opens = [...document.querySelectorAll("p.doc a")].map((a) => a.getAttribute("href"));
check(opens[0] === "#/note/shop/tax" && opens[1] === "https://docs.example.test/s/pricing", "the names do not open the documents: " + opens);
check((document.body.textContent || "").includes("Refunds · the assistant is writing it"), "the note being written is not said");

location.hash = "#/task/ENG-7";
changed();
await settle();
await settle();
const said = document.querySelector(".task-main")?.textContent || "";
check(said.includes("Documents") && !said.includes("Documents and threads"), "the task has no Documents list: " + said);
done();
