// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A folder of notes on this machine is the knowledge: its path is typed
// and sent, then it shows when it was read, reads again on a button, and
// offers its folders to mark as main. Run by knowfolder_test.go: node
// web/testdata/knowfolder.mjs.

import { check, done, served, snapshot } from "./page.mjs";
import { state } from "../static/js/store.js";

const { knowledge } = await import("../static/js/knowing.js");
const text = (n) => (n.nodeType === 3 ? n.textContent : (n.children || []).map(text).join(""));
const all = (n, tag) => { const out = []; const walk = (x) => { for (const c of x.children || []) if (c.nodeType === 1) { if (c.tagName === tag) out.push(c); walk(c); } }; walk(n); return out; };
const sentActions = () => served.filter((r) => r.path === "api/action").map((r) => JSON.parse(r.body));
const now = new Date().toISOString();
const settle = () => new Promise((r) => setTimeout(r, 5));
const on = (el) => el.getAttribute("checked") !== null;
state.snap = { ...snapshot };

state.snap.assistant = { agents: [] };
state.snap.knowledge = { archives: [], maxFile: 16 << 20, maxUpload: 256 << 20, main: [], folders: [] };
let page = knowledge();
const field = all(page, "INPUT").find((i) => i.getAttribute("aria-label") === "Folder with your notes");
check(field, "no field for the folder: " + text(page));
const connect = all(page, "BUTTON").find((b) => text(b) === "Connect folder");
connect.click();
await settle();
check(!sentActions().some((a) => a.type === "knowledge.folder"), "an empty path was sent");
field.value = " ~/Notes ";
field.fire("input");
connect.click();
await settle();
const asked = sentActions().find((a) => a.type === "knowledge.folder");
check(asked?.text === "~/Notes", "the folder was sent as " + JSON.stringify(asked));

state.snap.knowledge = {
  archives: [{ id: "notes", name: "notes", folder: "/srv/notes", files: 12, bytes: 4096, added: now, skipped: 0 }],
  folder: { path: "/srv/notes", readAt: now, every: 30, problem: "The folder could not be read." },
  maxFile: 16 << 20, maxUpload: 256 << 20, summary: "", main: ["notes/projects"], folders: ["notes/people", "notes/projects"],
};
page = knowledge();
const said = text(page);
check(said.includes("/srv/notes") && said.includes("12 files") && said.includes("read ") && said.includes("every 30 minutes"), "the folder is not shown: " + said);
check(said.includes("The folder could not be read."), "the folder's problem is not said: " + said);
check(!all(page, "INPUT").some((i) => i.getAttribute("aria-label") === "Folder with your notes"), "the field is still there with a folder connected");
all(page, "BUTTON").find((b) => text(b) === "Read the folder again").click();
await settle();
check(sentActions().some((a) => a.type === "knowledge.sync"), "the folder is not read again");

const boxes = all(page, "INPUT").filter((i) => i.getAttribute("type") === "checkbox");
check(boxes.length === 2 && on(boxes[1]) && !on(boxes[0]), "the main folders are not offered: " + text(page));
boxes[0].fire("change", { target: { checked: true } });
await settle();
const main = sentActions().filter((a) => a.type === "knowledge.main").pop();
check(main?.text === "notes/projects\nnotes/people", "the main folders were sent as " + JSON.stringify(main));

state.snap.knowledge.syncing = true;
check(text(knowledge()).includes("Reading the folder…"), "a reading is not shown");
done();
