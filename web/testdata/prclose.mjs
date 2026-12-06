// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One's own open pull request has a quiet Close, in the row's menu and in
// the pull request page's row of actions. It asks first, with the pull
// request's name and a word that it stays on the code host and can be
// reopened there; nothing is sent before the yes, and a refused close is one
// line. The page's row of actions sits under the title: merge, fix, push and
// close together, and the reason it cannot be merged in a calm line. Run by
// prclose_test.go: node web/testdata/prclose.mjs.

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
globalThis.setTimeout = () => 0;

let sent = [], answer = { status: 200, body: {} };
globalThis.fetch = async (path, req) => {
  sent.push({ path, action: JSON.parse(req.body) });
  return { ok: answer.status < 300, status: answer.status, json: async () => answer.body };
};

const { newDrawing, prRow, prActions, canClose } = await import("../static/js/parts.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const text = (n) => (n == null || n === false ? "" : Array.isArray(n) ? n.map(text).join("") : n.nodeType === 3 ? n.text : (n.children || []).map(text).join(""));
const all = (n, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, out)); else if (n?.nodeType === 1) { out.push(n); n.children.forEach((c) => all(c, out)); } return out; };
const buttons = (n) => all(n).filter((e) => e.tag === "button");
const button = (n, label) => buttons(n).find((b) => text(b) === label);
const press = async (b) => { for (const f of b.on.click || []) await f({ preventDefault() {} }); };
const sheet = () => document.body.children.find((c) => c.tag === "dialog");

onChange(() => {});
state.open = {}; state.drafts = {}; state.notices = [];
state.session = { mode: "real", onboarded: true, signedIn: true };

const base = { host: "GitHub", repo: "example-org/shop", task: "", yours: true, kind: "code", head: "mia/footer", base: "main",
  updated: new Date().toISOString(), ci: { state: "ok", checks: [] }, reviewers: [] };
const open = { ...base, id: "example-org/shop#7", number: 7, title: "Footer links", state: "published" };
const ready = { ...base, id: "example-org/shop#8", number: 8, title: "Cart total", state: "approved" };
const conflicted = { ...base, id: "example-org/shop#9", number: 9, title: "Gift cards", state: "published", conflict: true };
const merged = { ...base, id: "example-org/shop#10", number: 10, title: "Old", state: "merged" };
const local = { ...base, id: "local:LAN-1", number: 0, title: "Local", state: "ready" };
state.snap = {
  app: { mode: "real", name: "SlackOff" },
  repositories: [{ name: "example-org/shop", defaultBranch: "main" }],
  tasks: [],
  pullRequests: [open, ready, conflicted, merged, local],
  derived: { prs: {
    [open.id]: { text: "Waits for a review", turn: "others" },
    [ready.id]: { text: "Ready to merge", turn: "you", mergeable: true },
    [conflicted.id]: { text: "It conflicts with main", turn: "problem" },
    [merged.id]: { text: "Merged", turn: "done" },
  }, tasks: {} },
};

// who may close: published and open only
check(canClose(open) && canClose(ready) && canClose(conflicted), "an open pull request cannot be closed");
check(!canClose(merged) && !canClose(local), "a merged pull request or a local branch can be closed");

// 1. the row's menu holds a quiet Close; the confirmation comes first
newDrawing();
let row = prRow(open);
const more = buttons(row).find((b) => b.attrs.get("aria-label")?.startsWith("More for"));
check(!!more, "no menu on the row: " + text(row));
check(!button(row, "Close…"), "Close shows before the menu is opened");
await press(more);
newDrawing();
row = prRow(open);
const item = button(row, "Close…");
check(!!item, "no Close in the open menu: " + text(row));
await press(item);
const d = sheet();
check(!!d, "closed without asking");
check(sent.length === 0, "something was sent before the yes: " + JSON.stringify(sent));
const said = text(d);
check(said.includes("Close this pull request?") && said.includes("Footer links") && said.includes("#7"), "the question does not name the pull request: " + said);
check(said.includes("stays on GitHub") && said.includes("can be reopened there"), "the question does not say it stays and can be reopened: " + said);
await press(button(d, "Cancel"));
check(sent.length === 0, "Cancel sent " + JSON.stringify(sent));

// the yes sends pr.close and nothing else
await press(button(prRow(open), "⋯") || more);
newDrawing();
await press(button(prRow(open), "Close…"));
await press(button(sheet(), "Close it"));
check(sent.length === 1 && JSON.stringify(sent[0].action) === JSON.stringify({ type: "pr.close", pr: open.id }), "the close sent " + JSON.stringify(sent));

// a merged pull request has no menu
newDrawing();
check(!buttons(prRow(merged)).some((b) => b.attrs.get("aria-label")?.startsWith("More for")), "a merged pull request has a Close");

// 2. a refused close is one line
answer = { status: 403, body: { message: "GitHub did not allow it: the token may not change this repository" } };
state.notices = []; sent = [];
newDrawing();
await press(button(prActions(open), "Close"));
await press(button(sheet(), "Close it"));
check(state.notices.length === 1 && state.notices[0].kind === "error" && !state.notices[0].text.includes("\n"), "a refused close says " + JSON.stringify(state.notices));

// 3. the page's row of actions: merge and close together; the reason it cannot be merged, calmly
newDrawing();
let acts = prActions(ready);
check(button(acts, "Merge into main") && button(acts, "Close"), "an approved pull request's row: " + text(acts));
acts = prActions(conflicted);
const calm = all(acts).find((e) => e.className.includes("merge-reason"));
check(calm && text(calm) === "Not ready to merge: it conflicts with main" && calm.className.includes("muted"), "the reason is not one calm line: " + text(acts));
check(button(acts, "Fix the conflict") && button(acts, "Close"), "the conflicted row has no fix or close: " + text(acts));
check(prActions(local) === null, "a local branch has a row of code host actions");
acts = prActions(merged);
check(acts === null || !button(acts, "Close"), "a merged pull request's row: " + text(acts));

if (failed) { console.log(failed + " failed"); process.exit(1); }
console.log("ok");
