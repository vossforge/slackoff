// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Files as folders, the one way the app lists files: folders closed until
// opened, folders first and then files by name, a folder holding only one
// folder is one row with it ("src/app/ui"), each folder with how many files
// are under it (and how many of them changed), a search keeps only the files
// that match inside their opened folders, and the keys move, open and close.
// Run by filetree_test.go: node web/testdata/filetree.mjs.

import assert from "node:assert/strict";

class El {
  constructor(tag) { this.tag = tag; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; this.style = { setProperty(k, v) { this[k] = v; } }; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  append(...cs) { this.children.push(...cs); }
  appendChild(c) { this.children.push(c); return c; }
  replaceChildren(...cs) { this.children = cs; }
  remove() {}
  focus() { document.activeElement = this; }
  click() { for (const f of this.on.click || []) f({ target: this }); }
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

const { fileTree, asTree, treeRows, treeView, folderCount, searchWords, loneFolder, shortName, talkUnder } = await import("../static/js/filetree.js");
const { changedFiles: drawFiles, newDrawing } = await import("../static/js/parts.js");
const { state } = await import("../static/js/store.js");
const { h } = await import("../static/js/dom.js");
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
const src = top.dirs[1];
assert.equal(src.count, 4);
assert.deepEqual(src.dirs.map((d) => d.name), ["app/ui", "server"], "app holds only ui: one row");
const ui = src.dirs[0];
assert.equal(ui.path, "src/app/ui");
assert.equal(ui.count, 3);
assert.deepEqual(ui.files.map((x) => x.name), ["Button.tsx", "Card.tsx"]);
assert.deepEqual(ui.dirs.map((d) => d.name), ["icons"], "a folder with files of its own stops the chain");

// a chain stops where a folder has a file of its own
const chain = fileTree([f("a/b/c.txt"), f("a/b/d/e/f.txt"), f("x.txt")]);
assert.deepEqual(chain.dirs.map((d) => d.name), ["a/b"]);
assert.deepEqual(chain.dirs[0].dirs.map((d) => d.name), ["d/e"]);

// a few changed files stay flat; so do files that are all at the top
assert.equal(asTree(files.slice(0, 5)), false);
assert.equal(asTree(files), true);
assert.equal(asTree([1, 2, 3, 4, 5, 6].map((n) => f(`n${n}.md`))), false);

// every file of a project, by name, some of them changed
const project = ["go.mod", "cmd/tool/main.go", "lib/parse/lexer.go", "lib/parse/parser.go", "lib/parse/parser_test.go", "lib/print/print.go", "docs/intro.md"];
const whole = fileTree(project, new Set(["lib/parse/parser.go", "lib/print/print.go"]));
assert.equal(whole.changed, 2);
const names = (rows) => rows.map((r) => (r.kind === "dir" ? r.name + "/" : r.name));

// folders start closed: only the top is drawn
let shown = treeRows(whole);
assert.deepEqual(names(shown.rows), ["cmd/tool/", "docs/", "lib/", "go.mod"], "folders first, then files, each by name; a lone chain is one row");
assert.deepEqual(shown.rows.map((r) => r.open ?? "-"), [false, false, false, "-"]);
const lib = shown.rows[2];
assert.equal(folderCount(lib), "4 files · 2 changed");
assert.equal(folderCount(shown.rows[0]), "1 file");
assert.equal(folderCount(lib, true), "4 files", "a list of changes alone says only how many");
assert.equal(shown.more, 0);

// opening a folder draws what is in it, one level deeper
const opened = new Set(["lib"]);
shown = treeRows(whole, { open: (p) => (opened.has(p) ? true : undefined) });
assert.deepEqual(names(shown.rows), ["cmd/tool/", "docs/", "lib/", "parse/", "print/", "go.mod"]);
assert.deepEqual(shown.rows.map((r) => r.depth), [0, 0, 0, 1, 1, 0]);
assert.equal(folderCount(shown.rows[3]), "3 files · 1 changed");

// a search keeps only the files that match, in their folders, opened
shown = treeRows(whole, { words: searchWords(" PARSER ") });
assert.deepEqual(names(shown.rows), ["lib/", "parse/", "parser.go", "parser_test.go"]);
assert.ok(shown.rows.filter((r) => r.kind === "dir").every((r) => r.open));
assert.equal(shown.found, 2);
assert.equal(folderCount(shown.rows[0]), "2 files · 1 changed", "a folder counts what matches");
assert.deepEqual(names(treeRows(whole, { words: searchWords("lib test") }).rows), ["lib/", "parse/", "parser_test.go"], "every word is looked for in the whole path");
assert.deepEqual(treeRows(whole, { words: ["zzz"] }).rows, []);
// a folder closed during a search hides its files but still counts them
shown = treeRows(whole, { words: ["parse"], open: (p) => (p === "lib/parse" ? false : undefined) });
assert.deepEqual(names(shown.rows), ["lib/", "parse/"]);
assert.equal(shown.more, 0);

// a large project: the tree is built once, and only what is open is walked
const big = [];
for (let a = 0; a < 40; a++) for (let b = 0; b < 50; b++) for (let c = 0; c < 25; c++) big.push(`pkg${a}/mod${b}/file${c}.go`);
let t0 = performance.now();
const bigTree = fileTree(big);
assert.equal(bigTree.count, 50000);
assert.equal(treeRows(bigTree).rows.length, 40, "closed, a project of 50000 files is 40 rows");
const found = treeRows(bigTree, { words: ["file7.go"], most: 400 });
assert.equal(found.found, 2000);
assert.equal(found.rows.length, 400, "a search draws at most `most` rows");
assert.ok(found.more > 0, "and says how many more there are");
assert.ok(performance.now() - t0 < 2000, "fast enough for a large project");

// the drawn tree and its keys
const text = (n) => n == null || n === false ? "" : typeof n === "string" || typeof n === "number" ? String(n) : Array.isArray(n) ? n.map(text).join("") : n.text !== undefined ? n.text : text(n.children);
const all = (n, ok, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, ok, out)); else if (n && n.tag) { if (ok(n)) out.push(n); all(n.children, ok, out); } return out; };
const rowsOf = (el) => all(el, (n) => n.className?.includes("tree-row"));
const key = (el, row, k) => { let stopped = false; for (const h of el.on.keydown) h({ key: k, target: row, preventDefault: () => { stopped = true; } }); return stopped; };

const kept = new Map(), went = [];
const drawn = treeView({ top: whole, label: "All files", kept: { get: (p) => kept.get(p), set: (p, v) => kept.set(p, v) }, go: (p) => went.push(p), folder: (r) => folderCount(r), empty: "No file has this in its name." });
const view = all(drawn, (n) => n.getAttribute?.("role") === "tree")[0]; // the rows, under the line above them
assert.equal(view.getAttribute("aria-label"), "All files");
let rows = rowsOf(view);
assert.deepEqual(rows.map((r) => r.getAttribute("title")), ["cmd/tool", "docs", "lib", "go.mod"]);
assert.equal(rows[2].getAttribute("aria-expanded"), "false");
assert.equal(rows[0].getAttribute("tabindex"), "0", "one row is in the tab order");
assert.match(text(rows[2]), /^lib4 files · 2 changed$/);
assert.equal(rows[2].style["--depth"], "0", "the indent is a property: the page's policy refuses a style attribute");

key(view, rows[0], "ArrowDown");
assert.equal(document.activeElement, rows[1], "down moves to the next row");
key(view, rows[1], "ArrowDown");
assert.ok(key(view, rows[2], "ArrowRight"), "right opens a folder");
assert.equal(kept.get("lib"), true, "what is opened is kept");
rows = rowsOf(view);
assert.deepEqual(rows.map((r) => r.getAttribute("title")), ["cmd/tool", "docs", "lib", "lib/parse", "lib/print", "go.mod"]);
assert.equal(document.activeElement, rows[2], "the opened folder keeps the focus");
key(view, rows[2], "ArrowRight");
assert.equal(document.activeElement, rows[3], "right on an open folder steps into it");
key(view, rows[3], "Enter");
rows = rowsOf(view);
assert.deepEqual(rows.slice(3, 7).map((r) => r.getAttribute("title")), ["lib/parse", "lib/parse/lexer.go", "lib/parse/parser.go", "lib/parse/parser_test.go"], "Enter opens a folder too");
key(view, rows[5], "Enter");
assert.deepEqual(went, ["lib/parse/parser.go"], "Enter on a file opens it");
key(view, rows[5], "ArrowLeft");
assert.equal(document.activeElement, rows[3], "left on a file steps out to its folder");
key(view, rows[3], "ArrowLeft");
rows = rowsOf(view);
assert.equal(rows[3].getAttribute("aria-expanded"), "false", "left closes an open folder");
assert.equal(kept.get("lib/parse"), false);
assert.equal(key(view, rows[0], "a"), false, "other keys are left alone");

// a search: the matches in their opened folders, and back to what was kept
drawn.draw("print");
assert.deepEqual(rowsOf(view).map((r) => r.getAttribute("title")), ["lib", "lib/print", "lib/print/print.go"]);
assert.equal(drawn.firstFile(), "lib/print/print.go");
drawn.draw("zzz");
assert.deepEqual(rowsOf(view), []);
assert.equal(text(view), "No file has this in its name.");
drawn.draw("");
assert.deepEqual(rowsOf(view).map((r) => r.getAttribute("title")), ["cmd/tool", "docs", "lib", "lib/parse", "lib/print", "go.mod"], "the folders opened before the search are as they were");
rowsOf(view)[0].click();
assert.equal(kept.get("cmd/tool"), true, "a click opens a folder");

// the changed files above a diff use the same tree
assert.equal(changedFiles("pr1", [f("one.go")]), null, "one file needs no list");
const flat = changedFiles("pr1", files.slice(0, 3));
assert.ok(flat.className.includes("flat"));
assert.deepEqual(all(flat, (n) => n.tag === "button").map(text), ["README.md+2 −1", "src/app/ui/Button.tsx+10 −2", "src/app/ui/Card.tsx+5 −5"]);

const tree = changedFiles("pr1", files);
rows = rowsOf(tree);
assert.deepEqual(rows.map(text), ["docs/guide/setup+4 −0", "src+19 −8", "README.md+2 −1"], "folders start closed");
rows[1].click();
assert.equal(state.open["tree:pr1:src"], true, "what is opened stays so on this page");
const redrawn = changedFiles("pr1", files);
assert.deepEqual(rowsOf(redrawn).map((r) => r.getAttribute("title")), ["docs/guide/setup", "src", "src/app/ui", "src/server", "README.md"]);

// a file's name opens its diff
state.open["file:pr1:src/server/main.go"] = false;
state.open["tree:pr1:src/server"] = true;
const button = rowsOf(changedFiles("pr1", files)).find((r) => r.getAttribute("title") === "src/server/main.go");
button.click();
assert.equal(state.open["file:pr1:src/server/main.go"], true);
assert.equal(state.open["at:pr1"], "src/server/main.go", "the file last opened is the one marked");
const marked = rowsOf(changedFiles("pr1", files)).filter((r) => r.className.includes(" on"));
assert.deepEqual(marked.map((r) => r.getAttribute("title")), ["src/server/main.go"]);
assert.equal(marked[0].getAttribute("aria-current"), "true");

// calm: a long chain is shortened in the middle, and one folder over all is said once above
assert.equal(shortName("src/app"), "src/app");
assert.equal(shortName("commonMain/kotlin/com/lantern/client"), "commonMain/…/lantern/client");
const deep = fileTree(["a.kt", "b.kt", "api/c.kt", "model/d.kt", "model/e.kt", "ui/f.kt"].map((n) => f("client/shared/src/" + n)));
assert.equal(loneFolder(deep).path, "client/shared/src");
assert.equal(loneFolder(fileTree(files)), null, "files at the top: no one folder over all");
state.open["tree:pr2:client/shared/src/api"] = true;
const deepFiles = ["a.kt", "b.kt", "api/c.kt", "model/d.kt", "model/e.kt", "ui/f.kt"].map((n) => f("client/shared/src/" + n));
const threads = [{ id: "t1", file: "client/shared/src/model/d.kt" }, { id: "t2", file: "client/shared/src/model/d.kt" }, { id: "t3", file: "client/shared/src/api/c.kt" }];
const talked = [];
const { commentsUnder } = await import("../static/js/work.js");
const pr2 = changedFiles("pr2", deepFiles, { all: h("button", { class: "quiet tree-all" }, "All files"), comments: commentsUnder(threads), onTalk: (path) => talked.push(path) });
const head = all(pr2, (n) => n.className === "tree-head")[0];
assert.equal(text(head), "client/shared/src/All files", "the one folder and All files share the line above");
rows = rowsOf(pr2);
assert.deepEqual(rows.map((r) => r.getAttribute("title")), ["client/shared/src/api", "client/shared/src/api/c.kt", "client/shared/src/model", "client/shared/src/ui", "client/shared/src/a.kt", "client/shared/src/b.kt"]);
assert.deepEqual(rows.map((r) => r.style["--depth"]), ["0", "1", "0", "0", "0", "0"], "the tree starts inside the one folder");
const badges = (r) => all(r, (n) => n.className === "tree-talk").map(text);
assert.deepEqual(rows.map(badges), [["1"], ["1"], ["2"], [], [], []], "open comments are counted on files and on the folders over them");
assert.equal(talkUnder({ kind: "dir", path: "client/shared/src/model" }, new Map([["client/shared/src/model/d.kt", 2], ["client/shared/src/modelx/z.kt", 5]])), 2, "a folder counts only what is under it");
const badge = all(rows[1], (n) => n.className === "tree-talk")[0];
let stopped = false;
for (const fn of badge.on.click) fn({ target: badge, stopPropagation: () => { stopped = true; } });
assert.deepEqual(talked, ["client/shared/src/api/c.kt"], "the count on a file opens its comment");
assert.ok(stopped, "and does not also open the file");
const flatTalk = changedFiles("pr3", files.slice(0, 3), { comments: commentsUnder([{ id: "t9", file: "README.md" }]) });
assert.deepEqual(rowsOf(flatTalk).map(badges), [["1"], [], []]);

console.log("file tree: ok");
