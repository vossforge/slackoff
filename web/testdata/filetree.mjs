// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changed files of a pull request as folders: one row per folder with
// how many files changed under it and its +/−, a folder holding only one
// folder is one row with it ("src/app/ui"), a few files stay flat, and a
// file's name opens its diff. Run by filetree_test.go: node web/testdata/filetree.mjs.

import assert from "node:assert/strict";

class El {
  constructor(tag) { this.tag = tag; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; this.style = {}; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  append(...cs) { this.children.push(...cs); }
  appendChild(c) { this.children.push(c); return c; }
  remove() {}
  get open() { return this.attrs.has("open"); }
  set open(v) { if (v) this.attrs.set("open", ""); else this.attrs.delete("open"); }
  get classList() {
    const names = () => this.className.split(/\s+/).filter(Boolean);
    return { add: (c) => { if (!names().includes(c)) this.className = [...names(), c].join(" "); }, remove: (c) => { this.className = names().filter((n) => n !== c).join(" "); }, contains: (c) => names().includes(c) };
  }
}
globalThis.document = { createElement: (t) => new El(t), createElementNS: (_, t) => new El(t), createTextNode: (t) => ({ nodeType: 3, text: t }), querySelector: () => null, documentElement: { dataset: {} }, body: new El("body") };
El.prototype.nodeType = 1;
globalThis.window = globalThis;
globalThis.localStorage = { getItem: () => null, setItem: () => {} };
globalThis.sessionStorage = globalThis.localStorage;
globalThis.location = { hash: "#/" };
globalThis.navigator ||= { platform: "" };

const { fileTree, asTree } = await import("../static/js/filetree.js");
const { changedFiles: drawFiles, newDrawing } = await import("../static/js/parts.js");
const { state } = await import("../static/js/store.js");
const changedFiles = (...a) => { newDrawing(); return drawFiles(...a); };

const f = (name, added = 1, removed = 0) => ({ name, added, removed, lines: [] });

// grouping: folders first, each with its count and +/−, a lone chain as one row
const files = [
  f("README.md", 2, 1),
  f("src/app/ui/Button.tsx", 10, 2),
  f("src/app/ui/Card.tsx", 5, 5),
  f("src/app/ui/icons/Close.svg", 1, 0),
  f("src/server/main.go", 3, 1),
  f("docs/guide/setup/install.md", 4, 0),
];
const top = fileTree(files);
assert.equal(top.count, 6);
assert.equal(top.added, 25);
assert.equal(top.removed, 9);
assert.deepEqual(top.files.map((x) => x.name), ["README.md"]);
assert.deepEqual(top.dirs.map((d) => d.name), ["docs/guide/setup", "src"], "docs/guide/setup is one row; src holds two folders, so it stays");
const docs = top.dirs[0];
assert.equal(docs.path, "docs/guide/setup");
assert.deepEqual(docs.files.map((x) => x.path), ["docs/guide/setup/install.md"]);
const src = top.dirs[1];
assert.equal(src.count, 4);
assert.equal(src.added, 19);
assert.equal(src.removed, 8);
assert.deepEqual(src.dirs.map((d) => d.name), ["app/ui", "server"], "app holds only ui: one row");
const ui = src.dirs[0];
assert.equal(ui.path, "src/app/ui");
assert.equal(ui.count, 3);
assert.deepEqual(ui.files.map((x) => x.name), ["Button.tsx", "Card.tsx"]);
assert.deepEqual(ui.dirs.map((d) => d.name), ["icons"], "a folder with files of its own stops the chain");
assert.equal(ui.dirs[0].files[0].path, "src/app/ui/icons/Close.svg");

// a chain stops where a folder has a file of its own
const chain = fileTree([f("a/b/c.txt"), f("a/b/d/e/f.txt"), f("x.txt")]);
assert.deepEqual(chain.dirs.map((d) => d.name), ["a/b"]);
assert.deepEqual(chain.dirs[0].dirs.map((d) => d.name), ["d/e"]);

// a few files stay flat; so do files that are all at the top
assert.equal(asTree(files.slice(0, 5)), false);
assert.equal(asTree(files), true);
assert.equal(asTree([1, 2, 3, 4, 5, 6].map((n) => f(`n${n}.md`))), false);

// on the page
const text = (n) => n == null || n === false ? "" : typeof n === "string" || typeof n === "number" ? String(n) : Array.isArray(n) ? n.map(text).join("") : n.text !== undefined ? n.text : text(n.children);
const all = (n, ok, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, ok, out)); else if (n && n.tag) { if (ok(n)) out.push(n); all(n.children, ok, out); } return out; };

assert.equal(changedFiles("pr1", [f("one.go")]), null, "one file needs no list");

const flat = changedFiles("pr1", files.slice(0, 3));
assert.ok(flat.className.includes("flat"));
assert.equal(all(flat, (n) => n.tag === "details").length, 0);
assert.deepEqual(all(flat, (n) => n.tag === "button").map(text), ["README.md", "src/app/ui/Button.tsx", "src/app/ui/Card.tsx"]);

const tree = changedFiles("pr1", files);
const rows = all(tree, (n) => n.tag === "details");
assert.deepEqual(rows.map((d) => text(d.children[0]).split("/")[0]), ["docs", "src", "app", "icons", "server"]);
const srcRow = text(rows[1].children[0]);
assert.match(srcRow, /^src\/4 files\+19 −8$/);
assert.match(text(rows[2].children[0]), /^app\/ui\/3 files/);
assert.ok(rows.every((d) => d.open), "folders start open");

// folding a folder stays so on this page
rows[1].open = false;
rows[1].on.toggle[0]();
assert.equal(state.open["tree:pr1:src"], false);
const redrawn = changedFiles("pr1", files), again = all(redrawn, (n) => n.tag === "details");
assert.equal(again.find((d) => text(d.children[0]).startsWith("src/")).open, false);
assert.deepEqual(all(redrawn, (n) => n.tag === "button").map(text), ["install.md", "README.md"], "a folded folder's files are not drawn");

// a file's name opens its diff
state.open["file:pr1:src/server/main.go"] = false;
state.open["tree:pr1:src"] = true;
const button = all(changedFiles("pr1", files), (n) => n.tag === "button" && text(n) === "main.go")[0];
assert.equal(button.getAttribute("title"), "src/server/main.go");
button.on.click[0]();
assert.equal(state.open["file:pr1:src/server/main.go"], true);

console.log("file tree: ok");
