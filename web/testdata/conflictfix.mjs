// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// With one's own data a conflicted pull request has "Fix the conflict":
// a task's pull request asks its task, one no task holds asks for a fix of
// its own. While it runs one quiet line says so; when it is done one button
// pushes it, after a confirmation that names only the head branch, and a
// refused push is said in one line. Run by conflictfix_test.go: node
// web/testdata/conflictfix.mjs.

class El {
  constructor(tag) { this.tag = tag; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; this.style = {}; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  append(...cs) { this.children.push(...cs); }
  appendChild(c) { this.children.push(c); return c; }
  remove() { document.body.children = document.body.children.filter((c) => c !== this); }
  showModal() { this.open = true; }
  close() { this.open = false; this.remove(); }
  get open() { return this.attrs.has("open"); }
  set open(v) { if (v) this.attrs.set("open", ""); else this.attrs.delete("open"); }
  get classList() {
    const names = () => this.className.split(/\s+/).filter(Boolean);
    return {
      add: (c) => { if (!names().includes(c)) this.className = [...names(), c].join(" "); },
      remove: (c) => { this.className = names().filter((n) => n !== c).join(" "); },
      contains: (c) => names().includes(c),
    };
  }
}
globalThis.document = { createElement: (t) => new El(t), createElementNS: (_, t) => new El(t), createTextNode: (t) => ({ nodeType: 3, text: t }), querySelector: () => null, documentElement: { dataset: {} }, body: new El("body") };
El.prototype.nodeType = 1;
globalThis.window = globalThis;
globalThis.localStorage = { getItem: () => null, setItem: () => {} };
globalThis.sessionStorage = globalThis.localStorage;
globalThis.location = { hash: "#/" };
globalThis.navigator ||= { platform: "" };
globalThis.setTimeout = () => 0; // notices stay, so they can be read

let sent = [], answer = { status: 200, body: {} };
globalThis.fetch = async (path, req) => {
  sent.push({ path, action: JSON.parse(req.body) });
  return { ok: answer.status < 300, status: answer.status, json: async () => answer.body };
};

const { newDrawing, prRow, conflictControl } = await import("../static/js/parts.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const text = (n) => (n == null || n === false ? "" : Array.isArray(n) ? n.map(text).join("") : n.nodeType === 3 ? n.text : (n.children || []).map(text).join(""));
const all = (n, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, out)); else if (n?.nodeType === 1) { out.push(n); n.children.forEach((c) => all(c, out)); } return out; };
const buttons = (n) => all(n).filter((e) => e.tag === "button");
const button = (n, label) => buttons(n).find((b) => text(b) === label);
const press = async (b) => { for (const f of b.on.click || []) await f({ preventDefault() {} }); };

onChange(() => {});
state.open = {}; state.drafts = {}; state.notices = [];
state.session = { mode: "real", onboarded: true, signedIn: true };

const own = { id: "example-org/shop#7", host: "GitHub", repo: "example-org/shop", number: 7, title: "Footer links", task: "", yours: true, kind: "code",
  state: "published", conflict: true, head: "mia/footer", base: "main", updated: new Date().toISOString(), ci: { state: "ok", checks: [] }, reviewers: [] };
const tasks = { id: "example-org/shop#8", host: "GitHub", repo: "example-org/shop", number: 8, title: "Cart total", task: "LAN-1", kind: "code",
  state: "published", conflict: true, head: "agent/LAN-1", base: "main", updated: new Date().toISOString(), ci: { state: "ok", checks: [] }, reviewers: [] };
const load = (...prs) => {
  state.snap = {
    app: { mode: "real", name: "SlackOff" },
    repositories: [{ name: "example-org/shop", defaultBranch: "main" }],
    tasks: [{ key: "LAN-1", title: "Cart total" }],
    pullRequests: prs,
    derived: { prs: Object.fromEntries(prs.map((p) => [p.id, { text: "It conflicts with main", turn: "problem" }])), tasks: {} },
  };
};
const draw = (p) => { newDrawing(); return prRow(p); };

// 1. own data, no task: the button, and it asks for a fix of this pull request with the chosen model
load(own, tasks);
let row = draw(own);
const ask = button(row, "Fix the conflict");
check(!!ask, "own data: no Fix the conflict on the pull request: " + text(row));
check(all(row).some((e) => e.className.startsWith("pick-button joined")), "own data: no model picker beside the button");
// one split button, filled: the main action is orange as it was, and its picker shares that look
check(all(row).some((e) => e.className === "joined primary") && all(row).some((e) => e.className === "pick-button joined primary"), "the button and its picker are not one filled button: " + all(row).map((e) => e.className).filter((c) => c.includes("joined")).join(" | "));
{
  const { withPicker } = await import("../static/js/parts.js");
  const { h } = await import("../static/js/dom.js");
  const looks = ["primary", "quiet small", ""].map((cls) => all(withPicker("look:" + cls, h("button", { class: cls }, "Go"))).find((e) => e.className.startsWith("pick-button"))?.className);
  check(looks[0] === "pick-button joined primary" && looks[1] === "pick-button joined quiet" && looks[2] === "pick-button joined plain", "each button's picker takes its look: " + looks.join(" | "));
  // Auto is the accent's star alone, with the caret, and is still named Auto; a chosen model shows its name
  const half = (k) => all(withPicker(k, h("button", {}, "Go"))).find((e) => e.className.startsWith("pick-button"));
  const auto = half("star:auto");
  check(!text(auto).includes("Auto") && text(auto).includes("▾") && all(auto).some((e) => e.className === "auto-star"), "Auto shows more than its star: " + text(auto));
  check(auto.getAttribute("aria-label") === "Auto" && auto.getAttribute("title") === "Auto", "Auto is not named Auto: " + auto.getAttribute("aria-label"));
  state.drafts["star:opus:model"] = "opus";
  const opus = half("star:opus");
  check(text(opus).includes("Opus") && !all(opus).some((e) => e.className === "auto-star"), "a chosen model does not show its name: " + text(opus));
  state.drafts["star:high:effort"] = "high";
  check(half("star:high").getAttribute("aria-label") === "Auto · effort: High", "Auto with an effort is named " + half("star:high").getAttribute("aria-label"));
}
state.drafts["fix:" + own.id + ":model"] = "opus";
if (ask) await press(ask);
check(sent.length === 1 && sent[0].action.type === "pr.fixConflicts" && sent[0].action.pr === own.id && sent[0].action.model === "opus", "the fix was asked as " + JSON.stringify(sent));

// a task's pull request asks its task
sent = [];
row = draw(tasks);
const forTask = button(row, "Fix the conflict");
check(!!forTask, "own data: no Fix the conflict on a task's pull request");
if (forTask) await press(forTask);
check(sent.length === 1 && sent[0].action.type === "task.fixConflicts" && sent[0].action.task === "LAN-1", "a task's fix was asked as " + JSON.stringify(sent));

// no conflict, no button
check(conflictControl({ ...own, conflict: false }) === null, "a button without a conflict");

// 2. running: one line the button's height, in its place: how many files and for how long, never what the
// assistant is saying (that is in its chat), and a Stop; nothing in it changes as the assistant works
const asked = new Date(Date.now() - 3 * 60 * 1000).toISOString();
const running = { ...own, fix: { asked, running: true, stop: "conflict:" + own.id, files: ["src/footer.tsx", "src/nav.tsx", "README.md"] } };
load(running);
row = draw(running);
let said = text(row);
const note = all(row).find((e) => e.getAttribute("role") === "status");
check(note && text(note) === "Resolving 3 files · 3 min" && note.className.split(" ").includes("busy"), "running: " + said);
check(!/·\s*$/.test(text(note)) && !said.includes(" · ·"), "running: a bare dot: " + said);
check(!button(row, "Fix the conflict") && !button(row, "Push the fix"), "running: a button shows");
sent = [];
await press(button(row, "Stop"));
check(sent.length === 1 && JSON.stringify(sent[0].action) === JSON.stringify({ type: "assistant.stop", id: "conflict:" + own.id }), "Stop sent " + JSON.stringify(sent));
// just asked: no files yet, no time yet, no dot
const fresh = { ...own, fix: { asked: new Date().toISOString(), running: true, stop: "conflict:" + own.id } };
load(fresh);
check(text(all(draw(fresh)).find((e) => e.getAttribute("role") === "status")) === "Resolving…", "just asked: " + text(draw(fresh)));
// longer than usual: said calmly, with Stop still there
const slow = { ...running, fix: { ...running.fix, asked: new Date(Date.now() - 17 * 60 * 1000).toISOString() } };
load(slow);
row = draw(slow);
const slowNote = all(row).find((e) => e.getAttribute("role") === "status");
check(text(slowNote) === "Taking longer than usual · 17 min" && slowNote.getAttribute("title").includes("30 minutes") && !!button(row, "Stop"), "slow: " + text(row) + " / " + slowNote?.getAttribute("title"));

// what came of it, at once: stopped or failed says why with Try again; pushed waits for the code host
const failedFix = { ...own, fix: { asked, problem: "Stopped before the conflict was fixed." } };
load(failedFix);
row = draw(failedFix);
check(all(row).some((e) => e.className === "warn" && text(e) === "Stopped before the conflict was fixed.") && !!button(row, "Try again"), "failed: " + text(row));
const pushedFix = { ...own, fix: { asked, pushed: new Date().toISOString() } };
load(pushedFix);
said = text(draw(pushedFix));
check(said.includes("Pushed · waiting for GitHub to check again") && !button(draw(pushedFix), "Fix the conflict"), "pushed: " + said);

// a task's pull request: the same, from its task's run, not from a timer
state.snap.tasks = [{ key: "LAN-1", title: "Cart total", conflictAskedAt: asked }];
const taskRun = { ...tasks, fix: { asked, running: true, stop: "task:LAN-1" } };
load(taskRun);
row = conflictControl(taskRun);
check(text(row) === "Resolving… · 3 minStop", "a task's fix while it works: " + text(row));
sent = [];
await press(button(row, "Stop"));
check(sent[0]?.action.id === "task:LAN-1", "a task's Stop sent " + JSON.stringify(sent));
const taskDone = { ...tasks, fix: { asked, committed: true } };
load(taskDone);
check(text(conflictControl(taskDone)) === "Merged · waiting for your push", "a task's committed fix: " + text(conflictControl(taskDone)));
const taskFailed = { ...tasks, fix: { asked, problem: "The assistant finished without a fix. Its chat says why." } };
load(taskFailed);
sent = [];
row = conflictControl(taskFailed);
await press(button(row, "Try again"));
check(text(row).includes("without a fix") && sent[0]?.action.type === "task.fixConflicts", "a task's failed fix: " + text(row));
// the task's page finds the pull request itself
const { fixConflicts } = await import("../static/js/parts.js");
load(taskRun);
check(text(fixConflicts({ key: "LAN-1" })).startsWith("Resolving…"), "the task's page: " + text(fixConflicts({ key: "LAN-1" })));
load(tasks);
check(text(fixConflicts({ key: "LAN-1", conflictAskedAt: asked })) === "Fix the conflict", "an old ask still shows a timer: " + text(fixConflicts({ key: "LAN-1" })));

// 3. ready: what was resolved, the tests, one Push the fix
const ready = { ...own, fix: { asked, ready: true, files: ["footer.txt"], tests: "passed", diff: "+links: home, about, help\n" } };
load(ready);
row = draw(ready);
said = text(row);
check(said.includes("1 file resolved") && said.includes("the tests passed"), "ready: " + said);
check(buttons(row).filter((b) => text(b) === "Push the fix").length === 1, "ready: not one Push the fix");
check(!button(row, "Fix the conflict"), "ready: asks again");

// the confirmation names the head branch only, never forced, never the base; then pushes only this
sent = [];
await press(button(row, "Push the fix"));
const sheet = document.body.children.find((c) => c.tag === "dialog");
check(!!sheet, "no confirmation before the push");
check(sent.length === 0, "pushed without the confirmation");
const sheetSaid = text(sheet);
check(sheetSaid.includes("to mia/footer only") && sheetSaid.includes("Never forced") && sheetSaid.includes("never to main"), "the confirmation says: " + sheetSaid);
check(sheetSaid.includes("footer.txt") && sheetSaid.includes("The tests passed") && sheetSaid.includes("+links: home, about, help"), "the confirmation does not show the result: " + sheetSaid);
await press(button(sheet, "Push the fix"));
check(sent.length === 1 && JSON.stringify(sent[0].action) === JSON.stringify({ type: "pr.pushFix", pr: own.id }), "the push sent " + JSON.stringify(sent));

// 4. a refused push is one line
answer = { status: 409, body: { message: "The push was refused: Permission to example-org/shop.git denied to example-login" } };
state.notices = [];
await press(button(draw(ready), "Push the fix"));
await press(button(document.body.children.find((c) => c.tag === "dialog"), "Push the fix"));
check(state.notices.length === 1 && state.notices[0].kind === "error" && !state.notices[0].text.includes("\n") && state.notices[0].text.startsWith("The push was refused"), "a refused push says " + JSON.stringify(state.notices));
const noted = { ...ready, fix: { ...ready.fix, pushNote: answer.body.message } };
load(noted);
row = draw(noted);
const warned = all(row).filter((e) => e.className === "warn" && text(e).includes("refused"));
check(warned.length === 1, "the refusal is not one line on the pull request: " + text(row));

if (failed) { console.log(failed + " failed"); process.exit(1); }
console.log("ok");
