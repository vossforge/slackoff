// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Files as folders, the one way the app lists files: the changed files above
// a diff and every file of a pull request in the code sheet. The grouping and
// the rows are pure, so they are tested on their own
// (web/testdata/filetree.mjs); treeView draws them and answers the keys.
import { h, icon } from "./dom.js";

/** At or under this many changed files the list above a diff stays flat: a tree would only add rows. */
export const FLAT_UP_TO = 5;

/**
 * Groups files by folder, once. A file is a name ("src/app/main.go") or
 * {name, added, removed, changed}; changedNames, if given, marks files changed
 * by name. A folder is {kind: "dir", name, path, files, dirs, count, changed,
 * added, removed}: name is what its row shows, path the whole way from the top
 * (a key that stays put), count the files under it at any depth, changed how
 * many of them are changed. A file is {kind: "file", name, path, changed,
 * added, removed}. A folder that holds only one folder and no file of its own
 * is one row with the next ("src/app/ui"), as code hosts show it. Folders come
 * first, then files, each by name. The top is a folder with no name; it is
 * never a row of its own.
 */
export function fileTree(files, changedNames = null) {
  const top = dir("", "");
  const byPath = new Map([["", top]]);
  for (const one of files) {
    const f = typeof one === "string" ? { name: one } : one;
    const parts = f.name.split("/").filter(Boolean);
    let at = top;
    for (const part of parts.slice(0, -1)) {
      const path = at.path ? at.path + "/" + part : part;
      let next = byPath.get(path);
      if (!next) { next = dir(part, path); at.dirs.push(next); byPath.set(path, next); }
      at = next;
    }
    at.files.push({
      kind: "file", name: parts.at(-1) || f.name, path: f.name, low: f.name.toLowerCase(),
      changed: Boolean(f.changed || changedNames?.has(f.name)), added: f.added || 0, removed: f.removed || 0,
    });
  }
  // by name, small and capital letters alike, sign by sign: the same order on the phones
  const byName = (a, b) => { const x = a.name.toLowerCase(), y = b.name.toLowerCase(); return x < y ? -1 : x > y ? 1 : 0; };
  const finish = (d) => {
    d.dirs = d.dirs.map((c) => {
      // one folder in a folder and nothing else: one row
      while (!c.files.length && c.dirs.length === 1) {
        const only = c.dirs[0];
        c = { ...only, name: c.name + "/" + only.name };
      }
      return finish(c);
    });
    d.dirs.sort(byName);
    d.files.sort(byName);
    const sum = (pick) => d.files.reduce((n, f) => n + pick(f), 0);
    const under = (k) => d.dirs.reduce((n, c) => n + c[k], 0);
    d.count = d.files.length + under("count");
    d.changed = sum((f) => Number(f.changed)) + under("changed");
    d.added = sum((f) => f.added) + under("added");
    d.removed = sum((f) => f.removed) + under("removed");
    return d;
  };
  return finish(top);
}

/** Whether a list of this many changed files is shown as a tree. */
export const asTree = (files) => files.length > FLAT_UP_TO && files.some((f) => (f.name ?? f).includes("/"));

/** The words a search is made of: lower case, split at spaces. */
export const searchWords = (text) => String(text || "").toLowerCase().split(/\s+/).filter(Boolean);

/**
 * The rows to draw, walking only into open folders, at most `most` of them.
 * Without words a folder is closed until opened (open(path) says true); with
 * words only the files whose whole path holds every word are kept, inside
 * their folders, and those folders are open until closed (open(path) says
 * false). A row is {kind: "dir", depth, name, path, count, changed, added,
 * removed, open} (count and changed then count only what matches) or
 * {kind: "file", depth, name, path, changed, added, removed}. found is how
 * many files match; more is how many of those the cap of `most` left out.
 */
export function treeRows(top, { open = () => undefined, words = [], most = Infinity } = {}) {
  const searching = words.length > 0;
  const fits = (f) => words.every((w) => f.low.includes(w));
  const hits = new Map(); // folder path → [files that fit, of them changed]
  const tally = (d) => {
    let n = 0, c = 0;
    for (const f of d.files) if (fits(f)) { n++; if (f.changed) c++; }
    for (const s of d.dirs) { const [sn, sc] = tally(s); n += sn; c += sc; }
    hits.set(d.path, [n, c]);
    return [n, c];
  };
  const found = searching ? tally(top)[0] : top.count;
  const rows = [];
  let seen = 0; // files drawn, or inside a folder drawn closed
  const walk = (d, depth) => {
    for (const s of d.dirs) {
      if (rows.length >= most) return;
      const [n, c] = searching ? hits.get(s.path) : [s.count, s.changed];
      if (!n) continue;
      const opened = open(s.path) ?? searching;
      rows.push({ kind: "dir", depth, name: s.name, path: s.path, count: n, changed: c, added: s.added, removed: s.removed, open: opened });
      if (opened) walk(s, depth + 1); else seen += n;
    }
    for (const f of d.files) {
      if (rows.length >= most) return;
      if (searching && !fits(f)) continue;
      rows.push({ kind: "file", depth, name: f.name, path: f.path, changed: f.changed, added: f.added, removed: f.removed });
      seen++;
    }
  };
  walk(top, 0);
  return { rows, found, more: Math.max(0, found - seen) };
}

/**
 * The one folder everything is under, when there is one: its name is shown
 * once above the tree ("client/shared/src/"), and the tree starts inside it.
 */
export function loneFolder(top) {
  return !top.files.length && top.dirs.length === 1 ? top.dirs[0] : null;
}

/** A long chain of folders, shortened in the middle: "commonMain/…/lantern/client". The whole is the row's title. */
export function shortName(name) {
  const parts = name.split("/");
  return parts.length > 3 ? `${parts[0]}/…/${parts.at(-2)}/${parts.at(-1)}` : name;
}

/** How many comments wait on a file or under a folder: talk is (path) → count, or a Map of a count per file. */
export function talkUnder(row, talk) {
  if (typeof talk === "function") return talk(row.path);
  if (row.kind !== "dir") return talk.get(row.path) || 0;
  let n = 0;
  for (const [file, k] of talk) if (file.startsWith(row.path + "/")) n += k;
  return n;
}

/** "12 files", and "· 2 changed" when some are and the list is not of changes alone. */
export function folderCount(row, changesOnly = false) {
  const files = row.count === 1 ? "1 file" : row.count + " files";
  return changesOnly || !row.changed ? files : `${files} · ${row.changed} changed`;
}

/**
 * Draws files as a tree that folds, calm: a folder in the reading font, quiet,
 * with a chevron and a folder; a file with a sheet; what is counted small at
 * the right, a folder's only while it is closed (or pointed at). It answers
 * the keys: up and down move, right opens a folder (or steps into it), left
 * closes it (or steps out to its folder), Enter opens a folder or a file. The
 * tree is built once, by the caller; a redraw only walks the open folders.
 *   top:    fileTree(...)
 *   label:  what the tree is, for a screen reader
 *   kept:   {get(path), set(path, open)}: what the reader opened or closed while not searching
 *   go:     (path) → opens a file
 *   file:   (row) → what stands at the right of a file (its +/−, a dot when it is changed)
 *   folder: (row) → what stands at the right of a closed folder
 *   talk:   (path) → open comments on a file or under a folder, drawn as a small count
 *   onTalk: (path) → opens the first comment on a file
 *   at:     () → the file last opened, marked softly
 *   head:   what stands at the right of the line above the tree (a quiet "All files")
 *   most:   rows drawn at most
 *   empty:  said when a search finds nothing
 * When everything is under one folder, its name stands once above the tree.
 * Returns the element; el.draw(text) redraws for a search, el.first() steps
 * into the first row, el.firstFile() is the first file drawn.
 */
export function treeView({ top, label, kept, go, file = () => null, folder = () => null, talk = () => 0, onTalk = null, at = () => null, head = null, most = Infinity, empty = "" }) {
  let words = [], searchOpen = new Map(), focusPath = null;
  const lone = loneFolder(top), inner = lone || top;
  const el = h("div", { class: "file-tree" });
  const list = h("div", { class: "tree-list", role: "tree", "aria-label": label });
  const opened = (path) => (words.length ? searchOpen.get(path) : kept.get(path));
  const setOpen = (path, v) => { if (words.length) searchOpen.set(path, v); else kept.set(path, v); };
  let items = [];
  const badge = (r) => {
    const n = talkUnder(r, talk);
    if (!n) return null;
    const words = n === 1 ? "1 open comment" : `${n} open comments`;
    return h("span", { class: "tree-talk", title: words, "aria-label": words,
      onclick: r.kind === "file" && onTalk ? (e) => { e.stopPropagation(); onTalk(r.path); } : null }, icon("chat"), String(n));
  };

  const draw = (focus = false) => {
    const { rows, more } = treeRows(inner, { open: opened, words, most });
    const here = at();
    items = rows.map((r) => {
      const isDir = r.kind === "dir";
      const row = h("button", {
        class: "tree-row " + (isDir ? "tree-dir" : "tree-file") + (!isDir && r.path === here ? " on" : ""),
        role: "treeitem", tabindex: "-1", title: r.path, "aria-level": String(r.depth + 1),
        "aria-expanded": isDir ? String(r.open) : null, "aria-current": !isDir && r.path === here ? "true" : null,
        onclick: () => { focusPath = r.path; if (isDir) { setOpen(r.path, !r.open); draw(true); } else go(r.path); },
      },
      h("span", { class: "tree-chevron", "aria-hidden": "true" }, isDir ? icon("chev") : null),
      h("span", { class: "tree-icon", "aria-hidden": "true" }, icon(isDir ? "folder" : "file")),
      h("span", { class: "tree-name" }, isDir ? shortName(r.name) : r.name),
      badge(r),
      h("span", { class: "tree-stat" }, isDir ? folder(r) : file(r)));
      row.style.setProperty("--depth", String(r.depth)); // not an attribute: the page's policy refuses inline styles
      row.treeRow = r;
      return row;
    });
    const focusAt = items.find((i) => i.treeRow.path === focusPath) || items[0];
    focusAt?.setAttribute("tabindex", "0");
    list.replaceChildren(...[
      !rows.length && empty ? h("p", { class: "empty" }, empty) : null,
      ...items,
      more ? h("p", { class: "muted small" }, `And ${more} more: type a part of the name to narrow the list.`) : null,
    ].filter(Boolean));
    if (focus) focusAt?.focus?.();
  };

  list.addEventListener("keydown", (e) => {
    const i = items.indexOf(e.target);
    if (i < 0) return;
    const r = items[i].treeRow;
    const move = (j) => {
      const t = items[Math.max(0, Math.min(items.length - 1, j))];
      items[i].setAttribute("tabindex", "-1");
      t.setAttribute("tabindex", "0");
      focusPath = t.treeRow.path;
      t.focus?.();
    };
    const parent = () => { for (let j = i - 1; j >= 0; j--) if (items[j].treeRow.depth < r.depth) return j; return -1; };
    if (e.key === "ArrowDown") move(i + 1);
    else if (e.key === "ArrowUp") move(i - 1);
    else if (e.key === "Home") move(0);
    else if (e.key === "End") move(items.length - 1);
    else if (e.key === "ArrowRight") {
      if (r.kind !== "dir") return;
      if (r.open) move(i + 1); else { focusPath = r.path; setOpen(r.path, true); draw(true); }
    } else if (e.key === "ArrowLeft") {
      if (r.kind === "dir" && r.open) { focusPath = r.path; setOpen(r.path, false); draw(true); }
      else { const j = parent(); if (j >= 0) move(j); }
    } else if (e.key === "Enter") items[i].click();
    else return;
    e.preventDefault();
  });

  el.draw = (text) => {
    const next = searchWords(text);
    if (next.join(" ") !== words.join(" ")) { words = next; searchOpen = new Map(); focusPath = null; }
    draw();
  };
  el.first = () => { const t = items[0]; if (t) { focusPath = t.treeRow.path; t.setAttribute("tabindex", "0"); t.focus?.(); } };
  el.firstFile = () => items.find((i) => i.treeRow.kind === "file")?.treeRow.path;
  draw();
  el.replaceChildren(...[
    lone || head ? h("div", { class: "tree-head" }, lone ? h("span", { class: "tree-prefix", title: lone.path }, lone.path + "/") : h("span", {}), head) : null,
    list,
  ].filter(Boolean));
  return el;
}

function dir(name, path) {
  return { kind: "dir", name, path, files: [], dirs: [], count: 0, changed: 0, added: 0, removed: 0 };
}
