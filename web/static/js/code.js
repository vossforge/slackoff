// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The code of a pull request beyond its changes: a whole file, every file of the project, where a name is used.
import { h, icon, flash } from "./dom.js";
import { state, loadCode } from "./store.js";
import { fileTree, treeView, folderCount } from "./filetree.js";

const NAME = /^[\p{L}\p{N}_$][\p{L}\p{N}_$.-]*$/u;
const MOST_FILES = 400; // rows of the tree drawn at once; the filter narrows the rest
const folded = new Map(); // pull request → the folders opened in its tree, while the page is open

/** The name the reader has just selected, if it is one. */
export function selectedName() {
  const text = String(window.getSelection?.() || "").trim();
  return text.length >= 2 && text.length <= 100 && NAME.test(text) ? text : "";
}

/**
 * Open the code of a pull request in a sheet over the page.
 * first: { file, line } for one file, { word } for where a name is used, nothing for the list of files.
 */
export function openCode(id, first = {}) {
  const diff = Array.isArray(state.diffs[id]) ? state.diffs[id] : [];
  const changedFiles = new Set(diff.map((f) => f.name));
  const changedLines = (file) => new Set(diff.filter((f) => f.name === file).flatMap((f) => f.lines.filter((l) => l.kind === "add").map((l) => l.new)));
  const trail = []; // where the reader has been, for Back
  let now = null, asked = 0;

  const title = h("h2", {}), body = h("div", { class: "code-body", tabindex: "0" }), note = h("p", { class: "muted small code-note" });
  const back = h("button", { class: "quiet", onclick: () => { if (trail.length) show(trail.pop(), true); } }, "Back");
  const find = h("input", { type: "text", placeholder: "Find a name in the project", "aria-label": "Find a name in the project",
    onkeydown: (e) => { if (e.key === "Enter") { e.preventDefault(); look(); } } });
  const look = () => { const word = find.value.trim(); if (word) show({ word }); };
  const d = h("dialog", { class: "sheet code-sheet", "aria-label": "The code of this pull request" },
    h("div", { class: "code-head" }, back, title, h("button", { class: "quiet", onclick: () => d.close() }, "Close")),
    h("div", { class: "code-tools" },
      h("button", { onclick: () => show({}) }, "All files"),
      h("div", { class: "code-find" }, find, h("button", { class: "icon-button", title: "Find where this name is used", "aria-label": "Find where this name is used", onclick: look }, icon("search")))),
    body, note);
  d.addEventListener("click", (e) => { if (e.target === d) d.close(); });
  d.addEventListener("close", () => d.remove());
  body.addEventListener("dblclick", () => { const word = selectedName(); if (word) show({ word }); });

  const fileButton = (file, line, ...inside) => h("button", { class: "code-link", onclick: () => show({ file, line }) }, inside);

  // Every file of the project as folders, closed until opened; while a part of
  // a name is typed, only the files that have it, in their folders, opened.
  // Down from the box steps into the tree; Enter opens the first file found.
  function drawFiles(files) {
    title.textContent = "All files";
    if (!folded.has(id)) folded.set(id, new Map());
    const kept = folded.get(id);
    const tree = treeView({
      top: fileTree(files, changedFiles), label: "All files", most: MOST_FILES, empty: "No file has this in its name.",
      kept: { get: (path) => kept.get(path), set: (path, v) => kept.set(path, v) },
      go: (file) => show({ file, line: 0 }),
      folder: (r) => folderCount(r),
      file: (r) => (r.changed ? h("span", { class: "tree-dot", title: "Changed by the pull request", "aria-label": "changed" }) : null),
    });
    const box = h("input", { type: "text", class: "code-filter", placeholder: `Filter ${files.length} files by name`, "aria-label": "Filter the files by name",
      oninput: (e) => tree.draw(e.target.value),
      onkeydown: (e) => {
        if (e.key === "ArrowDown") { e.preventDefault(); tree.first(); }
        else if (e.key === "Enter") { const file = tree.firstFile(); if (file) { e.preventDefault(); show({ file, line: 0 }); } }
      } });
    body.replaceChildren(box, tree);
    box.focus();
  }

  function drawFile(file, text, line) {
    title.textContent = file;
    const green = changedLines(file), lines = text.replace(/\n$/, "").split("\n");
    let target = null;
    const rows = lines.map((t, i) => {
      const n = i + 1, row = h("div", { class: "code-line" + (green.has(n) ? " add" : "") }, h("span", { class: "num" }, n), h("span", { class: "code" }, t));
      if (n === line) target = row;
      return row;
    });
    body.replaceChildren(
      h("p", { class: "muted small" }, green.size ? "Green lines are changed by this pull request. " : "", "Double-click a name, or type it above, to see where it is used."),
      h("div", { class: "lines whole", role: "table", "aria-label": file }, rows));
    if (target) { target.scrollIntoView({ block: "center" }); flash(target); }
    else body.scrollTop = 0;
  }

  function drawFound(word, found, more) {
    title.textContent = `Where “${word}” is used`;
    if (!found.length) { body.replaceChildren(h("p", { class: "empty" }, "No file of the project has this name in it.")); return; }
    const byFile = new Map();
    for (const f of found) byFile.set(f.file, [...(byFile.get(f.file) || []), f]);
    body.replaceChildren(
      h("p", { class: "muted small" }, `${found.length === 1 ? "1 line" : found.length + " lines"} in ${byFile.size === 1 ? "1 file" : byFile.size + " files"}`, more ? "; there are more, only the first are shown" : "", "."),
      ...[...byFile].map(([file, lines]) => h("div", { class: "code-group" },
        fileButton(file, 0, h("strong", {}, file), changedFiles.has(file) ? h("span", { class: "code-changed" }, "changed") : null),
        lines.map((l) => fileButton(file, l.line, h("span", { class: "num" }, l.line), h("span", { class: "code" }, l.text.trim()))))));
    body.scrollTop = 0;
  }

  async function show(view, goingBack) {
    if (now && !goingBack) trail.push(now);
    now = view;
    back.hidden = !trail.length;
    const mine = ++asked;
    body.replaceChildren(h("p", { class: "loading", role: "status" }, "Reading the code…"));
    try {
      const got = await loadCode(id, view);
      if (mine !== asked) return; // the reader has moved on
      note.textContent = got.note || "";
      if (view.file) drawFile(view.file, got.text || "", view.line);
      else if (view.word) { find.value = view.word; drawFound(view.word, got.found || [], got.more); }
      else drawFiles(got.files || []);
    } catch (e) {
      if (mine !== asked) return;
      title.textContent = view.file || (view.word ? `Where “${view.word}” is used` : "All files");
      const said = e.message || "The code could not be read";
      body.replaceChildren(h("p", { class: "empty" }, said[0].toUpperCase() + said.slice(1) + (/[.!?]$/.test(said) ? "" : ".")));
    }
  }

  document.body.append(d);
  d.showModal();
  show(first, true);
  return d;
}
