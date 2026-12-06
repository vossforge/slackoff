// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A pull request's page lists the branch's commits as the local folder
// holds them: the ones not pushed yet first, marked quietly, and one short
// line says how many wait to be pushed, also on a branch with no pull
// request yet. Run by commits_test.go: node web/testdata/commits.mjs.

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

const { newDrawing, prRow, commitList, commitCount, toPushLine } = await import("../static/js/parts.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const text = (n) => (n == null || n === false ? "" : Array.isArray(n) ? n.map(text).join("") : n.nodeType === 3 ? n.text : (n.children || []).map(text).join(""));
const all = (n, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, out)); else if (n?.nodeType === 1) { out.push(n); n.children.forEach((c) => all(c, out)); } return out; };

onChange(() => {});
state.open = {}; state.drafts = {}; state.notices = [];
state.session = { mode: "real", onboarded: true, signedIn: true };

const now = new Date().toISOString();
const published = { id: "example-org/shop@agent/LAN-1", host: "GitHub", repo: "example-org/shop", number: 8, title: "Cart total", task: "LAN-1", kind: "code",
  state: "published", head: "agent/LAN-1", base: "main", updated: now, ci: { state: "ok", checks: [] }, reviewers: [], toPush: 2,
  commits: [{ hash: "c3c3c3c", title: "Round the total", time: now, unpushed: true }, { hash: "b2b2b2b", title: "Test the total", time: now, unpushed: true },
    { hash: "a1a1a1a", title: "Show the cart total", time: now }] };
const local = { id: "example-org/shop@agent/LAN-2", repo: "example-org/shop", number: 0, title: "Gift cards", task: "LAN-2", kind: "code",
  state: "ready", head: "agent/LAN-2", base: "main", updated: now, ci: { state: "none", checks: [] }, reviewers: [], toPush: 1,
  commits: [{ hash: "d4d4d4d", title: "Add gift cards", time: now, unpushed: true }] };
const pushed = { ...published, id: "example-org/shop#9", toPush: 0, commits: [{ hash: "e5e5e5e", title: "Fix the footer", time: now }] };
state.snap = {
  app: { mode: "real", name: "SlackOff" },
  repositories: [{ name: "example-org/shop", defaultBranch: "main" }],
  tasks: [{ key: "LAN-1", title: "Cart total" }, { key: "LAN-2", title: "Gift cards" }],
  pullRequests: [published, local, pushed],
  derived: { prs: {}, tasks: {} },
};

// 1. the commits not pushed yet come first and say so quietly; the pushed one says nothing more
newDrawing();
const list = commitList(published), body = text(list);
check(body.indexOf("Round the total") < body.indexOf("Show the cart total"), "the commits not pushed yet are listed first: " + body);
check((body.match(/not pushed/g) || []).length === 2, "two commits are marked not pushed: " + body);
check(body.includes("2 commits to push"), "the box says how many wait: " + body);
const lines = all(list).filter((e) => e.tag === "p" && e.className?.includes("commit"));
check(lines.length === 3 && lines.filter((e) => e.className.includes("unpushed")).length === 2, "three lines, two of them quietly marked");

// 2. a branch with no pull request yet: everything is to push, one commit in the singular
newDrawing();
check(text(commitList(local)).includes("1 commit to push"), "a local branch: " + text(commitList(local)));
check(toPushLine(local) === "1 commit to push" && toPushLine(pushed) === "" && toPushLine(undefined) === "", "the short line");

// 3. all pushed: no line about pushing; no commits: no box
newDrawing();
check(!text(commitList(pushed)).includes("push"), "a pushed branch says nothing about pushing: " + text(commitList(pushed)));
check(commitList({ ...pushed, commits: [] }) === null && commitList({ id: "x" }) === null, "no commits, no box");

// 4. the row in a list says how many wait, and only then
newDrawing();
check(text(prRow(published)).includes("2 commits to push"), "the row: " + text(prRow(published)));
check(!text(prRow(pushed)).includes("to push"), "a pushed row says nothing");

// 5. a pull request with no folder here: the code host's commits, newest first, folded as "42 commits";
// each hash opens the commit on the code host, each row says who and when
newDrawing();
const hosted = { ...pushed, id: "example-org/shop#10", commits: undefined, toPush: 0, historyCount: 42,
  history: [{ hash: "4567def", title: "Tidy the cart", author: "example-login", time: now, link: "https://github.com/example-org/shop/commit/4567def" },
    { hash: "0123abc", title: "Show the cart total", author: "Example Owner", time: now, link: "https://github.com/example-org/shop/commit/0123abc" }] };
const folded = commitList(hosted);
check(commitCount(hosted) === "42 commits" && text(folded) === "42 commits" && !folded.open, "it starts folded and reads how many: " + text(folded));
newDrawing();
state.open["commits:" + hosted.id] = true; // the owner opens it
const box = commitList(hosted), said = text(box);
check(said.indexOf("Tidy the cart") < said.indexOf("Show the cart total"), "newest first: " + said);
check(said.includes("example-login · ") && said.includes("Example Owner · "), "who wrote each: " + said);
const hashes = all(box).filter((e) => e.tag === "a" && e.className === "commit-hash");
check(hashes.length === 2 && hashes[0].attrs.get("href") === hosted.history[0].link && text(hashes[0]) === "4567def", "each hash opens the commit");
check(said.includes("The latest 2 are shown."), "more than shown says so: " + said);
check(commitCount({ id: "y", history: [hosted.history[0]] }) === "1 commit", "one commit in the singular");
check(text(commitList(published)).startsWith("3 commits"), "the folder's list counts its own: " + text(commitList(published)));

if (failed) process.exit(1);
console.log("ok");
