// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the assistant wrote down after studying the owner's repositories and
// the reviews in them: one note for each repository, and one about how the
// owner writes. The owner starts the study, reads the notes and corrects
// them. Shown on the Assistant page.
import { h, ago, md } from "./dom.js";
import { state, act, changed, dialog } from "./store.js";
import { box, input, isSend, sendKeys, reposNote } from "./parts.js";

/** One note, folded: what it says, and the ways to correct it or have it written again. */
function note(n, studying) {
  const key = "learned:" + n.id, editKey = key + ":edit";
  const close = () => { delete state.open[editKey]; delete state.drafts[key]; changed(); };
  const save = async () => { if (await act({ type: "learn.edit", id: n.id, text: (state.drafts[key] ?? n.text).trim() }, "Saved")) close(); };
  const edit = () => { state.drafts[key] = n.text; state.open[editKey] = true; changed(); };
  const study = () => act({ type: "learn.study", id: n.id });
  const again = () => (n.edited
    ? dialog(`Study “${n.name}” again?`, h("p", {}, "What you wrote here yourself is replaced by what the assistant finds."), "Study again", study)
    : study());
  const body = state.open[editKey]
    ? h("div", { class: "reply-box plan-edit" },
      input(key, { rows: 12, "aria-label": "The note: " + n.name, onkeydown: (e) => { if (isSend(e)) { e.preventDefault(); save(); } } }),
      h("div", { class: "row" }, h("button", { class: "primary", onclick: save }, "Save ", sendKeys()), h("button", { class: "quiet", onclick: close }, "Cancel"),
        h("span", { class: "muted small" }, "Leave it empty to remove the note.")))
    : [n.problem ? h("p", { class: "warn", role: "alert" }, "▲ " + n.problem) : null,
      n.missing ? h("p", { class: "muted small" }, n.missing) : null,
      n.text ? md(n.text) : h("p", { class: "muted" }, "Nothing is written here yet."),
      h("div", { class: "row" }, h("button", { onclick: edit }, n.text ? "Edit" : "Write it myself"),
        studying ? null : h("button", { onclick: again }, n.text ? "Study again" : "Study"))];
  const when = n.at ? (n.edited ? "you wrote this " : "written ") + ago(n.at) : n.problem ? "could not be studied" : "not studied yet";
  return box(n.name, body, { key, open: false, pad: true, note: when });
}

/** The button that starts the study, and the notes once there are any. Where the app knows no repositories, the line that says how to give them. */
export function learned() {
  const le = state.snap?.learned, missing = reposNote("Study my repositories");
  if (!le) return missing;
  const notes = [...le.repos, le.voice, le.chat].filter(Boolean), any = notes.some((n) => n.text || n.problem);
  return h("div", { class: "knowledge" }, missing,
    h("p", { class: "muted" }, "From your code, the review comments on it and your own Slack messages: how the code is written, what reviewers ask for, what not to copy, and how you write. The assistant follows these notes in every task, review and message. Correct them where they are wrong. What it reads goes to its provider, like the rest of its work."),
    le.repos.length || le.studying ? h("div", { class: "row" }, le.studying
      ? [h("span", { class: "working", role: "status" }, h("span", { class: "dot working" }), le.studying),
        h("button", { onclick: () => act({ type: "assistant.stop", id: "learning" }) }, "Stop")]
      : h("button", { class: any ? "" : "primary", onclick: () => act({ type: "learn.study" }) }, any ? "Study everything again" : "Study my repositories and reviews")) : null,
    any || le.studying || !le.repos.length ? notes.map((n) => note(n, !!le.studying)) : null);
}
