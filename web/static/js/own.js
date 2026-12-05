// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home for one's own data. In this version the app knows the connections,
// lets the owner talk to the chosen agent and says what each other part
// still needs; it shows nothing it has not read. Where each part is set up
// is a tab of Settings (settings.js).
import { h } from "./dom.js";
import { state, act, taskView, prView, person, isOwn } from "./store.js";
import { section, fold, why, turnMark, prName } from "./parts.js";
import { settingsHref } from "./routes.js";

const STATE = {
  needs: ["●", "turn-mine", "Your step"],
  waits: ["…", "turn-idle", "Waits for the agent"],
  optional: ["○", "turn-idle", "Not set up"],
  later: ["–", "turn-idle", "Not in this version yet"],
  ready: ["✓", "turn-done", "Works"],
};
// The section of the app each ability opens.
const SECTION = { prs: "pulls", projects: "tasks", assistant: "assistant", errors: "errors" };

const ability = (id) => (state.snap.capabilities || []).find((c) => c.id === id);

/** A section is shown when its data can be read: always in the demo, by connection otherwise. */
export function shown(sectionId) {
  if (!isOwn() || !SECTION[sectionId]) return true;
  return ability(SECTION[sectionId])?.state === "ready";
}

/** Whether something works: always in the demo, by what is connected otherwise. */
export const can = (id) => !isOwn() || ability(id)?.state === "ready";

export const toDemo = () => act({ type: "mode.set", mode: "demo" }).then((ok) => { if (ok) location.hash = "#/"; });

export function ownHome() {
  const s = state.snap;
  // only the main agent, and a part the owner chose that does not work, is a step; a part waiting for the agent is not
  // one more, and one not set up is optional. What works comes first, then the steps, then what waits, then the optional.
  const look = (c) => c.state === "needs" && c.waits ? "waits" : c.state;
  const ORDER = ["ready", "needs", "waits", "later", "optional"];
  const list = (s.capabilities || []).map((c, i) => [c, i])
    .sort(([a, i], [b, j]) => (ORDER.indexOf(look(a)) - ORDER.indexOf(look(b))) || i - j).map(([c]) => c);
  const steps = list.filter((c) => look(c) === "needs").length;
  // what is not set up is optional: it waits folded away, not on the page
  const set = list.filter((c) => c.state !== "optional"), unset = list.filter((c) => c.state === "optional");
  // what waits for the owner in the tasks comes first; the rest of the page is about what is connected
  const waits = (v) => v.turn === "mine" || v.turn === "problem";
  const row = (href, title, text, turn) => h("a", { class: "row-item", href },
    h("div", { class: "grow" }, h("p", { class: "title" }, title), h("p", { class: "muted" }, text)), h("div", { class: "actions" }, turnMark(turn)));
  const hosted = shown("prs");
  const mine = [
    ...(shown("projects") ? s.tasks.map((t) => [t, taskView(t.key)]).filter(([, v]) => waits(v)).map(([t, v]) => row("#/task/" + t.key, t.title, v.text, v.turn)) : []),
    // pull requests no task holds, and the reviews asked of the owner: both come from the code host
    ...(hosted ? s.pullRequests.filter((p) => !p.task && p.state !== "merged").map((p) => [p, prView(p.id)]).filter(([, v]) => waits(v))
      .map(([p, v]) => row("#/changes/" + encodeURIComponent(p.id), p.title, `${prName(p)} · ${v.text}`, v.turn)) : []),
    ...(hosted ? s.reviewRequests.filter((r) => !r.verdict).map((r) => row("#/review/" + encodeURIComponent(r.id), r.title, `${prName(r)} · ${person(r.author)} asks for your review`, "mine")) : []),
  ];
  // GitHub is connected and no repository is picked yet: nothing of it is shown, only this one calm line
  const pickFirst = list.find((c) => c.id === "pulls" && c.state === "optional" && c.link?.startsWith(settingsHref("scope")));
  return h("div", {},
    pickFirst ? h("p", { class: "muted pick-first" }, "Pick the repos you work on · ", h("a", { href: pickFirst.link, "aria-label": "Pick the repositories you work on" }, "Pick")) : null,
    mine.length ? section("Waiting for you", mine) : null,
    h("header", { class: "page-head" },
      h("h1", {}, "Your own data"),
      steps ? h("p", { class: "lead" }, `${steps} ${steps === 1 ? "step" : "steps"} for you`) : null,
      h("div", { class: "row" }, h("a", { class: "button primary", href: settingsHref("connections") }, "Connections"), h("button", { onclick: toDemo }, "Test data"))),
    set.length ? section("What the app does", set.map(capRow)) : null,
    unset.length ? fold("caps:unset", `Not set up · ${unset.length}`, () => h("div", {}, unset.map(capRow))) : null);
}

// One part in one line: its name, its state in a few words, and why under Details.
// What works shows only its mark; the word is there for screen readers.
export function capRow(c) {
  const look = c.state === "needs" && c.waits ? "waits" : c.state;
  const [glyph, cls, word] = STATE[look] || STATE.later;
  const mark = look === "ready" ? h("span", { class: "turn " + cls, title: word }, h("span", { class: "glyph", "aria-hidden": "true" }, glyph), h("span", { class: "sr-only" }, word))
    : look === "needs" ? h("span", { class: "turn " + cls }, h("span", { class: "glyph", "aria-hidden": "true" }, glyph), " ", word) : h("span", { class: "sr-only" }, word);
  return h("article", { class: "row-item" },
    h("div", { class: "grow" }, h("p", { class: "title" }, c.name), c.text ? h("p", { class: "muted" }, c.text) : null, why("cap:" + c.id, c.detail)),
    h("div", { class: "actions" }, mark,
      c.link && look !== "ready" ? h("a", { class: "quiet-link", href: c.link, "aria-label": (look === "needs" ? "Fix: " : "Set up: ") + c.name }, look === "needs" ? "Fix" : "Set up") : null));
}
