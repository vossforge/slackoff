// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Settings on the test data is the real page, filled: every tab draws
// something, and "What I work on" shows the picked repositories and
// projects and one proposal to confirm with one press. Run by
// demo_settings_test.go in the server package with the test data's own
// snapshot: node web/testdata/demosettings.mjs snapshot.json.

import { readFileSync } from "node:fs";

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
globalThis.location = { hash: "#/settings" };
globalThis.navigator ||= { platform: "" };
const posted = [];
globalThis.fetch = async (path, init) => { if (init?.body) posted.push(JSON.parse(init.body)); return { status: 200, ok: true, json: async () => ({}) }; };

const { newDrawing } = await import("../static/js/parts.js");
const { settingsPage } = await import("../static/js/settings.js");
const { TABS } = await import("../static/js/routes.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const text = (n) => (n == null || n === false ? "" : Array.isArray(n) ? n.map(text).join("") : n.nodeType === 3 ? n.text : (n.children || []).map(text).join(""));
const all = (n, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, out)); else if (n?.nodeType === 1) { out.push(n); n.children.forEach((c) => all(c, out)); } return out; };

onChange(() => {});
state.open = {};
state.drafts = {};
state.session = { mode: "demo", onboarded: true, canConnect: true };
state.snap = JSON.parse(readFileSync(process.argv[2], "utf8"));
state.snap.app = { ...(state.snap.app || {}), mode: "demo" };

const draw = (tab) => { newDrawing(); const page = settingsPage(tab); return all(page).find((e) => e.className === "settings-tab"); };

// every tab draws more than a line
for (const [id] of TABS) {
  const said = text(draw(id));
  check(said.length > 40, `the ${id} tab is (nearly) blank: "${said}"`);
  check(!said.includes("Picked in your own data"), `the ${id} tab sends to one's own data`);
}

// What I work on: the picked ones, the others folded, and a proposal
const scope = draw("scope"), said = text(scope);
for (const w of ["Working on", "lantern/api", "Checkout rewrite, take 3", "Suggested"]) check(said.includes(w), `What I work on lacks "${w}": ${said}`);
check(!said.includes("not connected") && !said.includes("No tracker"), "the test data is said to be unconnected: " + said);
const lines = all(scope).filter((e) => e.className.includes("proposal"));
check(lines.length === 2, "not one proposal of each list: " + lines.map(text));
const press = lines[0] && all(lines[0]).find((e) => e.tag === "button");
press?.on.click?.[0]?.();
await new Promise((r) => setTimeout(r, 10));
check(posted.length === 1 && posted[0].type === "pick.set" && posted[0].id === "lantern/docs" && posted[0].mode === "working", "the proposal is not one press: " + JSON.stringify(posted));

if (failed) { console.log(failed + " failed"); process.exit(1); }
console.log("ok");
process.exit(0); // the page's timers (a conversation followed) would keep node running
