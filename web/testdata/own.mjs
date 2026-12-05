// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home for one's own data is the test data's Home once something is read:
// the same dashboard, no list of what works, and at most one short line
// when the owner must act. Before anything is read it is one line and the
// way to the test data. Run by own_test.go: node web/testdata/own.mjs.

class El {
  constructor(tag) { this.tag = tag; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; this.style = {}; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  append(...cs) { this.children.push(...cs); }
  appendChild(c) { this.children.push(c); return c; }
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

const { newDrawing } = await import("../static/js/parts.js");
const { ownHome, capsPart } = await import("../static/js/own.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const text = (n) => (n == null || n === false ? "" : Array.isArray(n) ? n.map(text).join("") : n.nodeType === 3 ? n.text : (n.children || []).map(text).join(""));
const all = (n, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, out)); else if (n?.nodeType === 1) { out.push(n); n.children.forEach((c) => all(c, out)); } return out; };

const now = new Date().toISOString();
onChange(() => {});
state.open = {};
state.drafts = {};
state.session = { mode: "real", onboarded: true, canConnect: true, passphraseSet: true, signedIn: true };

const cap = (id, name, st, more = {}) => ({ id, name, state: st, ...more });
const snap = (caps, home = {}, more = {}) => ({
  app: { mode: "real", name: "SlackOff" },
  capabilities: caps,
  accesses: [],
  setup: { engine: "claude-code", engines: [{ id: "claude-code" }] },
  chat: { items: [], lookedAt: now },
  reviewRequests: [], questions: [], outgoingMessages: [], reviewerThreads: [],
  pullRequests: [{ id: "pr-1", host: "GitHub", repo: "example-org/shop", number: 7, title: "Fix the cart total", task: "" }],
  errors: { groups: [] },
  derived: {
    prs: { "pr-1": { text: "Needs you", turn: "mine" } }, tasks: {}, live: { state: "idle" },
    home: { chat: [], work: [], reviews: [], questions: [], approvals: [], messages: [], replies: [], merges: [], problems: [], pulls: [], plans: [], count: 0, ...home },
  },
  ...more,
});
const draw = () => { newDrawing(); return ownHome(); };
const calm = (said, where) => {
  for (const w of ["Your own data", "What the app does", "Not set up", "No copies on this machine", "-repos", "Details"]) check(!said.includes(w), `${where}: Home says "${w}"`);
};

// 1. fresh setup: nothing is read yet; one line to connect, and the test data
state.snap = snap([cap("assistant", "The assistant", "ready"), cap("pulls", "Pull requests", "optional", { link: "#/settings/connections?at=hosts" }), cap("tasks", "Tasks", "optional")]);
let page = draw(), said = text(page);
calm(said, "fresh");
check(said.includes("Connect your code host or tracker · Connect"), "fresh: no line to connect: " + said);
check(all(page).some((e) => e.tag === "button" && text(e) === "Test data"), "fresh: no way to the test data");
check(!said.includes("Waiting for you"), "fresh: the dashboard is shown with nothing read");

// 2. all connected: the dashboard, filled from what was read; no line, no test data
const ready = [cap("assistant", "The assistant", "ready"), cap("pulls", "Pull requests", "ready"), cap("tasks", "Tasks", "ready"), cap("chat", "Chat", "ready")];
state.snap = snap(ready, { pulls: ["pr-1"], count: 1 });
page = draw(); said = text(page);
calm(said, "connected");
check(said.includes("Waiting for you"), "connected: not the dashboard: " + said);
check(said.includes("My pull requests") && said.includes("Fix the cart total"), "connected: a pull request that waits is not shown");
check(!all(page).some((e) => e.tag === "a" && (e.getAttribute("href") || "").startsWith("#/task/")), "connected: a pull request no task holds links to a task");
check(!said.includes("Test data"), "connected: the test data is offered on Home");
check(!said.includes("needs you ·") && !said.includes("· Fix"), "connected: a line to act when nothing needs the owner");
check(!said.includes("The assistant asks") && !said.includes("Colleagues ask"), "connected: an empty section is shown");

// 3. one source broken: the dashboard, and one short line to fix it
state.snap = snap([...ready.slice(0, 3), cap("chat", "Chat", "needs", { text: "Slack: sign-in ended", detail: "The token was revoked.", link: "#/settings/connections?at=connectors" })]);
page = draw(); said = text(page);
calm(said, "broken");
check(said.includes("Waiting for you"), "broken: not the dashboard");
check(said.includes("1 thing needs you · Fix"), "broken: no line to fix: " + said);
check(!said.includes("The token was revoked") && !said.includes("Slack: sign-in ended"), "broken: the error is spelled out on Home");
const fix = all(page).find((e) => e.tag === "a" && text(e) === "Fix");
check(fix?.getAttribute("href") === "#/settings/connections?at=connectors", "broken: Fix does not lead to the broken part");

// 4. Settings > Connections lists every part; the reasons stay behind a toggle
const rows = capsPart();
const listed = text(rows);
check(listed.includes("Chat") && listed.includes("Slack: sign-in ended"), "settings: the broken part is not listed");
check(!listed.includes("The token was revoked") || all(rows).some((e) => e.tag === "details"), "settings: a reason is shown without a toggle");

// 5. a message from the chat: always the small × to put it away; a button the app cannot do with the agent's connector is not there
const asks = { id: "C0ACME01/1772366400.000100", kind: "wants_work", who: "Mia Example", where: "#shop", time: now, text: "Can you fix the cart total?", taskTitle: "Fix the cart total" };
const buttons = (p) => all(p).filter((e) => e.tag === "button").map((e) => e.getAttribute("aria-label") || text(e));
state.snap = snap(ready, { chat: [asks.id], count: 1 }, { chat: { items: [asks], lookedAt: now } });
let shown = buttons(draw());
check(shown.includes("Hide this message"), "chat: no × to hide: " + shown);
check(shown.includes("Create a task") && shown.includes("Reply") && shown.includes("React to the message"), "chat: a button is missing: " + shown);
state.snap = snap(ready, { chat: [asks.id], count: 1 }, { chat: { items: [asks], lookedAt: now, cannot: ["reply", "react", "task"] } });
page = draw(); said = text(page); shown = buttons(page);
check(shown.includes("Hide this message"), "chat, cannot: no × to hide: " + shown);
check(!shown.includes("Create a task") && !shown.includes("Reply") && !shown.includes("React to the message") && !shown.includes("Reply with the assistant's help"), "chat, cannot: a button that cannot work is shown: " + shown);
check(!said.includes("not possible"), "chat, cannot: Home says what is not possible: " + said);

if (failed) { console.log(failed + " failed"); process.exit(1); }
