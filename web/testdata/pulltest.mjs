// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// "Run checks again" shows only while some checks failed, were cancelled or
// went stale, and sends pr.rerunChecks; while they are asked for or run, the
// checks line pulses quietly. "Test it" sends pr.test for one's own pull
// request and for one under review, shows "Testing…" while the assistant
// runs them, and the report afterwards. Run by pulltest_test.go:
// node web/testdata/pulltest.mjs.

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
  set innerHTML(v) { this.children = [{ nodeType: 3, text: v }]; }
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

let sent = [];
globalThis.fetch = async (path, req) => {
  sent.push({ path, action: JSON.parse(req.body) });
  return { ok: true, status: 200, json: async () => ({}) };
};

const { newDrawing, prActions, rerunControl, checksRunning, testControl, testReport } = await import("../static/js/parts.js");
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

const base = { host: "GitHub", repo: "example-org/shop", task: "", yours: true, kind: "code", head: "mia/footer", base: "main", state: "published",
  updated: new Date().toISOString(), reviewers: [] };
const failing = { ...base, id: "example-org/shop#7", number: 7, title: "Footer links", ci: { state: "fail", again: true, checks: [{ name: "unit tests", state: "fail" }] } };
const passing = { ...base, id: "example-org/shop#8", number: 8, title: "Cart total", ci: { state: "ok", checks: [{ name: "lint", state: "ok" }] } };
const asked = { ...failing, id: "example-org/shop#9", number: 9, ci: { ...failing.ci, again: false, rerunning: true } };
const running = { ...passing, id: "example-org/shop#10", number: 10, ci: { state: "running", checks: [] } };
const local = { ...base, id: "local:LAN-1", number: 0, title: "Local", state: "ready", ci: { state: "none", checks: [] } };
const review = { id: "example-org/shop#30", repo: "example-org/shop", number: 30, title: "Gift cards", author: "rosa-lin", status: "new", drafts: [] };
state.snap = {
  app: { mode: "real", name: "SlackOff" },
  repositories: [{ name: "example-org/shop", defaultBranch: "main" }],
  tasks: [], pullRequests: [failing, passing, asked, running, local], reviewRequests: [review],
  derived: { prs: {}, tasks: {} },
};

// 1. Run checks again: only while something failed, was cancelled or went stale
newDrawing();
check(button(rerunControl(failing), "Run checks again"), "failing checks offer no run again");
check(rerunControl(passing) === null && rerunControl(asked) === null && rerunControl(local) === null, "a run again is offered where it should not be");
await press(button(prActions(failing, [rerunControl(failing)]), "Run checks again"));
check(sent.length === 1 && JSON.stringify(sent[0].action) === JSON.stringify({ type: "pr.rerunChecks", pr: failing.id }), "the run again sent " + JSON.stringify(sent));

// the quiet pulse while asked for or running, and none otherwise
check(checksRunning(asked)?.className === "dot working" && checksRunning(running)?.className === "dot working", "no pulse while the checks run");
check(checksRunning(failing) === null && checksRunning(passing) === null, "a pulse with nothing running");

// 2. Test it, on one's own pull request and on one under review
sent = [];
newDrawing();
await press(button(testControl(passing), "Test it"));
check(sent.length === 1 && sent[0].action.type === "pr.test" && sent[0].action.pr === passing.id, "Test it sent " + JSON.stringify(sent));
await press(button(testControl(review), "Test it"));
check(sent.length === 2 && sent[1].action.type === "pr.test" && sent[1].action.pr === review.id, "Test it on a review sent " + JSON.stringify(sent));
check(button(testControl(passing), "Test it")?.className === "primary", "Test it is not the filled main action: " + button(testControl(passing), "Test it")?.className);
check(testControl(local) === null, "a local branch offers Test it: its task's assistant tests it");
check(testControl({ ...passing, state: "merged" }) === null, "a merged pull request offers Test it");

const testing = testControl({ ...passing, testing: true });
check(text(testing).includes("Testing…") && buttons(testing).length === 0, "while it runs: " + text(testing));

// the report, or why there is none
check(testReport(passing) === null, "a report with none");
const report = testReport({ ...passing, tested: { time: new Date().toISOString(), commit: "abc123def456", text: "All pass: make test and make lint." } });
check(text(report).includes("abc123def456") && text(report).includes("All pass") && !report.className.includes("warn"), "the report: " + text(report));
const problem = testReport({ ...passing, tested: { time: new Date().toISOString(), text: "The tests took longer than 30m0s and were stopped.", problem: true } });
check(problem.className.includes("warn") && text(problem).includes("were stopped"), "the problem: " + text(problem));
check(button(testControl({ ...passing, tested: { text: "x" } }), "Test it again"), "after a report it is not Test it again");

if (failed) { console.log(failed + " failed"); process.exit(1); }
console.log("ok");
