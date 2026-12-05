// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Folds start closed, and opening one opens only it. Run by folds_test.go:
// node web/testdata/folds.mjs. A small stand-in for the page is enough.

class El {
  constructor(tag) { this.tag = tag; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  append(...cs) { this.children.push(...cs); }
  get open() { return this.attrs.has("open"); }
  set open(v) { if (v) this.attrs.set("open", ""); else this.attrs.delete("open"); }
  // the owner clicks the summary: the browser flips it and says so
  click() { this.open = !this.open; for (const f of this.on.toggle || []) f(); }
}
globalThis.document = { createElement: (t) => new El(t), createTextNode: (t) => ({ nodeType: 3, text: t }), querySelector: () => null, documentElement: { dataset: {} }, body: new El("body") };
El.prototype.nodeType = 1;
globalThis.window = globalThis;
globalThis.localStorage = { getItem: () => null, setItem: () => {} };
globalThis.sessionStorage = globalThis.localStorage;
globalThis.location = { hash: "" };
globalThis.navigator ||= { platform: "" };

const { fold, box, newDrawing } = await import("../static/js/parts.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };

// The page: two helps with the same key (one sign-in shown twice), another fold, and a box.
let page;
const draw = () => {
  newDrawing();
  page = [fold("signin", "Sign in", () => "steps"), fold("signin", "Sign in", () => "steps"), fold("other", "Other", () => "more"), box("Box", "body", { key: "box" })];
};
onChange(() => {});
state.open = {};
draw();
check(page.slice(0, 3).every((d) => !d.open), "every fold starts closed");
check(page[3].open, "a box still starts open");

page[0].click();
draw();
check(page[0].open, "the fold the owner opened stays open after a redraw");
check(!page[1].open, "opening one fold opened another with the same key");
check(!page[2].open, "opening one fold opened another");

page[1].click();
draw();
check(page[0].open && page[1].open && !page[2].open, "the second copy opens on its own");

if (failed) process.exit(1);
console.log("ok");
