// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the assistant does on request by rules of its own. A skill works on
// one of three things: what the app shows the owner (it starts at once), words
// the owner writes or pastes, or a file the owner gives. The file is kept with
// the rest of what the assistant knows, on this machine, and the question that
// follows names it. Whatever a skill drafts, it sends nothing.
import { h } from "./dom.js";
import { box } from "./parts.js";
import { state, act, giveFile, dialog, notice } from "./store.js";

const skills = () => state.snap?.setup?.skills || [];

/** The record as a file: the chosen one, or the pasted text under a name with today's date. */
function recordOf(file, text) {
  if (file) return file;
  return text.trim() ? new File([text], `meeting-${new Date().toISOString().slice(0, 10)}.txt`, { type: "text/plain" }) : null;
}

function meeting(skill) {
  let file = null;
  const chosen = h("span", { class: "muted small" }, "No file chosen");
  const pick = h("label", { class: "button file" }, "Choose the record",
    h("input", { type: "file", class: "out-of-sight", "aria-label": "Choose the record of the meeting", accept: skill.takes,
      onchange: (e) => { file = e.target.files?.[0] || null; chosen.textContent = file ? file.name : "No file chosen"; } }));
  const pasted = h("textarea", { rows: "5", "aria-label": "The text of the record", placeholder: "…or paste the text of the record here" });
  const who = h("input", { type: "text", id: "record-who", maxlength: "80", placeholder: "As the record names you" });

  const read = async () => {
    const record = recordOf(file, pasted.value);
    if (!record) { notice("Choose the record or paste its text", "error"); return false; }
    const before = new Set((state.snap.knowledge?.archives || []).map((a) => a.id));
    if (!(await giveFile(record))) return false;
    const added = (state.snap.knowledge?.archives || []).find((a) => !before.has(a.id));
    if (!added) return false;
    const name = who.value.trim();
    return act({ type: "ask", scope: "general", page: "Assistant", skill: skill.id,
      text: `Read the meeting record “${added.name}”. It is in the folder “${added.id}” of what I gave you to know.` + (name ? ` In the record I am “${name}”.` : "") });
  };
  dialog(skill.name, h("div", { class: "record" },
    h("p", {}, skill.about),
    h("div", { class: "row" }, pick, chosen),
    pasted,
    h("label", { for: "record-who" }, "Your name in the record", h("span", { class: "muted small" }, " · so that it knows which tasks are yours; may stay empty")),
    who,
    h("p", { class: "muted small" }, "A text transcript, as most meeting tools export it (.vtt, .srt, .txt). Sound and video are not read. The record is kept on this machine with what you gave the assistant to know; remove it on the System page. What the assistant reads goes to its provider.")),
  "Read it", read);
}

const send = (skill, text) => act({ type: "ask", scope: "general", page: "Assistant", skill: skill.id, text });

/** A skill on what the app shows: nothing to give, so it starts on the click. */
const fromWork = (skill) => send(skill, skill.name);

/** A skill on the owner's words: one box to write or paste into. */
function fromText(skill) {
  const words = h("textarea", { rows: "8", maxlength: "20000", "aria-label": skill.asks, placeholder: skill.asks });
  dialog(skill.name, h("div", { class: "record" },
    h("p", {}, skill.about),
    words,
    h("p", { class: "muted small" }, "The answer comes in the chat below. What you write here goes to the assistant's provider.")),
  "Ask", () => {
    const text = words.value.trim();
    if (!text) { notice("Write or paste the text first", "error"); return false; }
    return send(skill, `${skill.name}:\n\n${text}`);
  });
  words.focus();
}

const FILES = { meeting };
const open = (s) => (s.needs === "work" ? fromWork : s.needs === "text" ? fromText : FILES[s.id]);

/** One line per skill, in a box beside the chat they answer in, so the chat itself stays clear. */
export function skillBox() {
  const list = skills().filter(open);
  return list.length ? box("Skills", h("div", { class: "skills" }, list.map((s) => h("button", { title: s.about, onclick: () => open(s)(s) }, s.name))), { key: "skills", count: list.length }) : null;
}
