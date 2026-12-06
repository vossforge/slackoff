// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One's own open pull request has a quiet Close, in the row's menu and in
// the pull request page's row of actions. It asks first, with the pull
// request's name and a word that it stays on the code host and can be
// reopened there; nothing is sent before the yes, and a refused close is one
// line. It asks why, too: a few quick picks, the other pull request's link or
// number for "Replaced by…", and the owner's own words; "Close it" stays off
// until there is a reason, which goes along as the action's text and to the
// pull request as the owner's comment. A closed one shows why in the lists.
// The page's row of actions sits under the title: merge, fix, push and
// close together, and the reason it cannot be merged in a calm line. Run by
// prclose_test.go: node web/testdata/prclose.mjs.

class El {
  constructor(tag) { this.tag = tag; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; this.style = {}; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  append(...cs) { this.children.push(...cs); }
  replaceChildren(...cs) { this.children = [...cs]; }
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

const { newDrawing, prRow, prActions, canClose, closedRow, taskPulls, closeReason } = await import("../static/js/parts.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const text = (n) => (n == null || n === false ? "" : Array.isArray(n) ? n.map(text).join("") : n.nodeType === 3 ? n.text : (n.children || []).map(text).join(""));
const all = (n, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, out)); else if (n?.nodeType === 1) { out.push(n); n.children.forEach((c) => all(c, out)); } return out; };
const buttons = (n) => all(n).filter((e) => e.tag === "button");
const button = (n, label) => buttons(n).find((b) => text(b) === label);
const press = async (b) => { for (const f of b.on.click || []) await f({ preventDefault() {} }); };
const sheet = () => document.body.children.find((c) => c.tag === "dialog");
const yes = (d) => button(d, "Close it");
const field = (d, label) => all(d).find((e) => e.attrs.get("aria-label") === label);
const type = async (el, v) => { el.value = v; for (const f of el.on.input || []) await f({ target: el }); };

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

// it asks why: "Close it" stays off until there is a reason
await press(button(prRow(open), "⋯") || more);
newDrawing();
await press(button(prRow(open), "Close…"));
let s = sheet();
check(text(s).includes("Why is it closed?"), "the dialog does not ask why: " + text(s));
check(text(s).includes("The reason goes to the pull request as your comment."), "the dialog does not say where the reason goes: " + text(s));
for (const c of ["Replaced by another PR", "No longer needed", "Done another way", "Duplicate"]) check(!!button(s, c), "no quick pick " + c);
check(yes(s).disabled === true, "Close it is on with no reason");
await press(yes(s));
check(sent.length === 0, "a close with no reason was sent: " + JSON.stringify(sent));
const otherRow = () => all(s).find((e) => e.className === "close-other-row");
check(otherRow().hidden === true, "the other pull request's field shows before Replaced by is picked");
await press(button(s, "Replaced by another PR"));
check(otherRow().hidden === false, "Replaced by does not ask for the other pull request");
check(yes(s).disabled === true, "Replaced by with no other pull request is a reason");
await type(field(s, "The other pull request"), " 57 ");
check(yes(s).disabled === false, "Close it stays off with a reason");
await press(yes(s));
check(sent.length === 1 && JSON.stringify(sent[0].action) === JSON.stringify({ type: "pr.close", pr: open.id, text: "Replaced by #57" }), "the close sent " + JSON.stringify(sent));

// a pick, one's own words, or both
check(closeReason("No longer needed", "", "") === "No longer needed", "a pick alone");
check(closeReason("", "", "  the API changed ") === "the API changed", "words alone");
check(closeReason("Duplicate", "", "of #3") === "Duplicate. of #3", "a pick and words");
check(closeReason("Replaced by another PR", "https://github.com/example-org/shop/pull/57", "") === "Replaced by https://github.com/example-org/shop/pull/57", "a link");
check(closeReason("", "", "   ") === "", "blank words are a reason");
sent = [];
newDrawing();
await press(button(prActions(open), "Close"));
s = sheet();
await press(button(s, "Duplicate"));
await press(button(sheet(), "Duplicate"));
check(yes(sheet()).disabled === true, "a pick pressed again is not dropped");
await type(field(sheet(), "Why is it closed?"), "same as #6");
check(yes(sheet()).disabled === false, "own words are no reason");
await press(yes(sheet()));
check(sent.length === 1 && sent[0].action.text === "same as #6", "own words sent " + JSON.stringify(sent));

// a merged pull request has no menu
newDrawing();
check(!buttons(prRow(merged)).some((b) => b.attrs.get("aria-label")?.startsWith("More for")), "a merged pull request has a Close");

// 2. a refused close is one line
answer = { status: 403, body: { message: "GitHub did not allow it: the token may not change this repository" } };
state.notices = []; sent = [];
newDrawing();
await press(button(prActions(open), "Close"));
await press(button(sheet(), "No longer needed"));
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

// 4. a closed one shows why: in the list of pull requests and on its task
const gone = { ...base, id: "example-org/shop#6", number: 6, title: "Old footer", state: "closed", closeReason: "Replaced by #7", closedAt: new Date().toISOString(), link: "https://github.com/example-org/shop/pull/6" };
newDrawing();
const cr = closedRow(gone);
check(text(cr).includes("Old footer") && text(cr).includes("Closed: Replaced by #7") && text(cr).includes("#6"), "the closed row: " + text(cr));
check(!buttons(cr).some((b) => text(b) === "Close" || text(b) === "Close…"), "a closed one can be closed again");
state.snap.tasks = [{ key: "LAN-7", title: "Footer" }];
state.snap.derived.tasks["LAN-7"] = { pulls: [{ id: gone.id, repo: gone.repo, number: 6, title: gone.title, state: "closed", reason: "Replaced by #7" }, { id: open.id, repo: open.repo, number: 7, title: open.title, state: "open" }], repos: 1 };
const tp = text(taskPulls("LAN-7"));
check(tp.includes("Closed: Replaced by #7") && tp.split("Closed:").length === 2, "the task's pull requests: " + tp);
check(tp.includes("2 pull requests in " + gone.repo), "the one repository is said once: " + tp);
const rest = text(taskPulls("LAN-7", { skip: [open.id] }));
check(rest.includes("1 more pull request") && rest.includes("#6") && !rest.includes(open.title), "the task page leaves out what its Code section shows: " + rest);
check(taskPulls("LAN-7", { board: true }) === null, "on the board, nothing when no pull request waits on the owner");
state.snap.derived.prs = { ...state.snap.derived.prs, [open.id]: { turn: "mine", text: "Review and approve" } };
const card = text(taskPulls("LAN-7", { board: true }));
check(card.includes("#7") && card.includes("Review and approve") && !card.includes("#6") && !card.includes("pull request"), "on the board, only the one that waits, its number and what is wanted: " + card);

if (failed) { console.log(failed + " failed"); process.exit(1); }
console.log("ok");
