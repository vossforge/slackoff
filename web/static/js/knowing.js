// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the owner gives the assistant to know: archives of their own notes,
// kept as files on this machine, or a folder of notes on this machine that
// is only ever read. Shown at the first start and on the Assistant page.
import { h, ago, md } from "./dom.js";
import { state, act, giveFile, changed, dialog, prefs } from "./store.js";
import { box, input } from "./parts.js";

const KINDS = ".zip,.xlsx,.xlsm,.ods,.xls,.md,.txt,.json,.csv,.tsv,.xml,.html,.yaml,.yml,.sql,.log,text/*,application/zip";
let unpacking = false;

export const size = (n) => (n >= 1 << 20 ? Math.round(n / (1 << 20)) + " MB" : n >= 1024 ? Math.round(n / 1024) + " KB" : n + " bytes");

async function chosen(e) {
  const file = e.target.files?.[0];
  e.target.value = ""; // the same file can be chosen again
  if (!file || unpacking) return;
  if (state.snap?.knowledge?.pretend) { // the test data: the file stays where it is, only its name and size are shown
    await act({ type: "knowledge.try", text: file.name, bytes: file.size }, "With the test data the file is not uploaded");
    return;
  }
  unpacking = true; changed();
  await giveFile(file);
  unpacking = false; changed();
}

/** The button that opens the file chooser: a label, so the real input stays out of sight and still takes the keyboard. */
function chooser(primary) {
  return h("label", { class: "button file" + (primary ? " primary" : "") + (unpacking ? " busy" : "") },
    unpacking ? "Unpacking…" : "Add file",
    h("input", { type: "file", class: "out-of-sight", "aria-label": "Choose a file for the assistant", accept: KINDS, disabled: unpacking, onchange: chosen }));
}

const count = (n, one, many) => `${n} ${n === 1 ? one : many}`;

/** The files of an archive that were not kept, the first few by name with why, the rest counted. */
function leftOut(a) {
  const named = a.left || [];
  if (!named.length) return null;
  const more = a.skipped - named.length;
  return h("ul", { class: "plain small muted left-out" },
    named.map((o) => h("li", {}, h("code", {}, o.name), " · " + o.why)),
    more > 0 ? h("li", {}, `and ${more} more`) : null);
}

const FOLDER = "knowledge:folder";

/** Send the folder typed in, once. */
function connect() {
  const path = (state.drafts[FOLDER] || "").trim();
  if (!path) return;
  act({ type: "knowledge.folder", text: path }, "The folder is connected").then((ok) => { if (ok) { delete state.drafts[FOLDER]; changed(); } });
}

/**
 * A folder of notes on this machine: its path, when it was last read, a
 * way to read it again, and, before one is connected, a field for its path.
 */
function folder(k) {
  const f = k.folder;
  if (!f) {
    return h("form", { class: "row knowledge-folder", onsubmit: (e) => { e.preventDefault(); connect(); } },
      input(FOLDER, { type: "text", class: "grow", "aria-label": "Folder with your notes", placeholder: "Folder with your notes, such as ~/Notes", maxlength: "1000" }, "input"),
      h("button", { type: "button", onclick: connect }, "Connect folder"));
  }
  const a = k.archives.find((x) => x.folder);
  const disconnect = () => dialog("Disconnect this folder?", h("p", {}, "The copy on this machine is deleted. Your folder itself is not touched."),
    "Disconnect", () => act({ type: "knowledge.remove", id: a.id }, "Disconnected"));
  return h("article", { class: "row-item knowledge-folder" },
    h("div", { class: "grow" }, h("p", { class: "title" }, h("code", {}, f.path)),
      h("p", { class: "muted" }, a ? count(a.files, "file", "files") + " · " : "", f.readAt ? "read " + ago(f.readAt) : "not read yet",
        ` · read again every ${f.every} minutes; never changed`,
        a?.skipped ? ` · ${count(a.skipped, "file was", "files were")} left out` : ""),
      a ? leftOut(a) : null,
      f.problem ? h("p", { class: "warn", role: "alert" }, "▲ " + f.problem) : null),
    h("div", { class: "actions" },
      h("button", { disabled: k.syncing || k.reading, onclick: () => act({ type: "knowledge.sync" }) }, k.syncing ? "Reading the folder…" : "Read the folder again"),
      a ? h("button", { onclick: disconnect }, "Disconnect") : null));
}

/** The folders the owner marks as main: they come first, and the assistant reads them in full. */
function mainFolders(k) {
  const all = k.folders || [];
  if (!all.length) return null;
  const main = k.main || [];
  const toggle = (d, on) => {
    const next = on ? [...main, d] : main.filter((m) => m !== d);
    act({ type: "knowledge.main", text: next.join("\n") });
  };
  return box("Main folders", [
    h("p", { class: "muted small" }, "The assistant reads these in full and looks in them first."),
    h("ul", { class: "plain main-folders" }, all.map((d) => h("li", {},
      h("label", {}, h("input", { type: "checkbox", checked: main.includes(d), onchange: (e) => toggle(d, e.target.checked) }), " ", h("code", {}, d)))))],
  { key: "knowledge:main", open: main.length > 0, note: main.length ? count(main.length, "folder", "folders") : "none yet", pad: true });
}

/**
 * The files, the way to add one, and what the assistant took from them.
 * Nothing where nothing can be kept. No help text: the limits are said only
 * when an upload is refused.
 */
export function knowledge() {
  const k = state.snap?.knowledge;
  if (!k) return null;
  const has = k.archives.length > 0;
  const reader = state.snap.assistant.agents.find((g) => g.id === "knowledge");
  const remove = (a) => dialog(`Remove “${a.name}”?`, h("p", {}, "Its files are deleted from this machine, and the assistant no longer searches them."),
    "Remove", () => act({ type: "knowledge.remove", id: a.id }, "Removed"));
  return h("div", { class: "knowledge" },
    folder(k),
    k.archives.filter((a) => !a.folder).map((a) => h("article", { class: "row-item" },
      h("div", { class: "grow" }, h("p", { class: "title" }, a.name),
        h("p", { class: "muted" }, `${k.pretend ? "" : count(a.files, "file", "files") + " · "}${size(a.bytes)} · added ${ago(a.added)}`,
          a.skipped ? ` · ${count(a.skipped, "file was", "files were")} left out` : ""),
        leftOut(a)),
      h("div", { class: "actions" }, h("button", { onclick: () => remove(a) }, "Remove")))),
    h("div", { class: "row" }, chooser(!has),
      !has ? null
        : k.reading ? [h("span", { class: "working", role: "status" }, h("span", { class: "dot working" }), reader?.text || "The assistant is reading"),
          h("button", { onclick: () => act({ type: "assistant.stop", id: "knowledge" }) }, "Stop")]
        : h("button", { class: k.summary && !k.stale ? "" : "primary", onclick: () => act({ type: "knowledge.read" }) }, k.summary ? "Read it again" : "Let the assistant read it")),
    k.problem ? h("p", { class: "warn", role: "alert" }, "▲ " + k.problem) : null,
    mainFolders(k),
    k.summary ? box("What the assistant took from it", [k.stale ? h("p", { class: "warn" }, "The files changed since this was written.") : null, md(k.summary)],
      { key: "knowledge:summary", open: true, note: "written " + ago(k.summaryAt), pad: true }) : null);
}

/**
 * The same, on the Assistant page under the chat: one short line, closed
 * until clicked. Each viewer's choice is kept in this browser; a link to it,
 * or a problem to read, opens it.
 */
export function knowledgeFold(lit) {
  const k = state.snap?.knowledge;
  if (!k) return null;
  const n = k.archives.length;
  const open = lit === "knowledge" || !!k.problem || prefs.get(FOLD, false);
  const d = h("details", { class: "knowledge-fold", open },
    h("summary", {}, "Knowledge", h("span", { class: "muted" }, " · " + (n ? count(n, "file", "files") : "no files yet"))),
    open ? knowledge() : null);
  d.addEventListener("toggle", () => {
    if (d.open !== open) prefs.set(FOLD, d.open); // it draws the page again
  });
  return d;
}
const FOLD = "knowledgeOpen";
