// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A bot's approval or ask for changes is shown apart and quietly, never as a
// person's verdict: the pull request keeps its state, the reviewers name only
// people, and the bots' line says it is not a person's review. Run by
// botreviews_test.go: node web/testdata/botreviews.mjs.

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
const { botsLine, reviewersLine, stateBadge } = await import("../static/js/parts.js");
const { state } = await import("../static/js/store.js");
state.snap = { people: [] };

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const text = (n) => (n == null || n === false ? "" : Array.isArray(n) ? n.map(text).join("") : n.nodeType === 3 ? n.text : (n.children || []).map(text).join(""));

const p = { host: "GitHub", repo: "example-org/shop", id: "example-org/shop#7", number: 7, title: "Footer links", state: "published",
  reviewers: [{ person: "kim-park", verdict: "silent", since: new Date().toISOString() }],
  bots: [{ person: "review-bot[bot]", verdict: "approved", since: new Date().toISOString() }, { person: "lint-bot[bot]", verdict: "changes", since: new Date().toISOString() }] };

const line = text(botsLine(p));
check(line === "Bots: review-bot[bot] approved, lint-bot[bot] asked for changes · not a person's review", "the bots' line: " + line);
check(botsLine(p).className.includes("muted"), "the bots' line is quiet");
check(!text(reviewersLine(p)).includes("bot"), "the reviewers are people only: " + text(reviewersLine(p)));
check(text(stateBadge(p)) === "Open", "a bot's approval leaves it open: " + text(stateBadge(p)));
check(botsLine({ ...p, bots: [] }) === null && botsLine({ ...p, bots: undefined }) === null, "no bots, no line");
check(botsLine({ ...p, bots: [{ person: "note-bot[bot]", verdict: "commented" }] }) === null, "a bot's comment is no mark");

if (failed) { console.log(failed + " failed"); process.exit(1); }
console.log("ok");
