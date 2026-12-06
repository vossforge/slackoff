// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home for one's own data. Once the main agent works and one source is
// read, it is the same Home as the test data's, filled from what was read;
// before that, one line says what to set up. What works and what does not
// is listed in Settings, under Connections (capRows); Home says at most one
// short line, and only when the owner must act.
import { h } from "./dom.js";
import { state, act, isOwn } from "./store.js";
import { fold, why } from "./parts.js";
import { home } from "./pages.js";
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
// What is read from outside: one of them working is enough for the dashboard.
const SOURCES = ["pulls", "tracker", "chat", "errors", "tasks"];

const ability = (id) => (state.snap.capabilities || []).find((c) => c.id === id);
const look = (c) => (c.state === "needs" && c.waits ? "waits" : c.state);

/** A section is shown when its data can be read: always in the demo, by connection otherwise. */
export function shown(sectionId) {
  if (!isOwn() || !SECTION[sectionId]) return true;
  return ability(SECTION[sectionId])?.state === "ready";
}

/** Whether something works: always in the demo, by what is connected otherwise. */
export const can = (id) => !isOwn() || ability(id)?.state === "ready";

export const toDemo = () => act({ type: "mode.set", mode: "demo" }).then((ok) => { if (ok) location.hash = "#/"; });

/** Something is read: Home is the dashboard. */
const reading = () => SOURCES.some((id) => ability(id)?.state === "ready");

// An agent's sign-in that ended; a code host's is the pull requests' step already.
const ended = () => state.snap.accesses.filter((a) => a.status === "expired" && (state.snap.setup?.engines || []).some((e) => e.id === a.id));

/** What the owner must do now: the parts set up that do not work, and a sign-in that ended. */
export function steps() {
  const caps = (state.snap.capabilities || []).filter((c) => look(c) === "needs")
    .map((c) => ({ name: c.name, href: c.link || settingsHref("connections", c.id === "assistant" ? "agents" : "status") }));
  return [...caps, ...ended().map((a) => ({ name: a.name, href: settingsHref("connections", "agents") }))];
}

/** One short line, only when the owner must act: "1 thing needs you · Fix". Nothing when all is fine. */
function actLine(fresh) {
  const todo = steps();
  const line = (text, href, label, aria) => h("p", { class: "muted act-line", role: "status" }, text + " · ", h("a", { href, "aria-label": aria }, label));
  if (todo.length) {
    return line(`${todo.length} ${todo.length === 1 ? "thing needs" : "things need"} you`, todo.length === 1 ? todo[0].href : settingsHref("connections", "status"), "Fix",
      todo.length === 1 ? "Fix: " + todo[0].name : "Fix in Settings");
  }
  // GitHub is connected and no repository is picked: nothing of it can be shown before
  const pick = ability("pulls");
  if (pick?.state === "optional" && pick.link?.startsWith(settingsHref("scope"))) return line("Pick the repos you work on", pick.link, "Pick", "Pick the repositories you work on");
  return fresh ? line("Connect your code host or tracker", settingsHref("connections", "hosts"), "Connect", "Connect a code host or a tracker") : null;
}

export function ownHome() {
  // something is read: the same Home as the test data's, and no way to it from here
  if (reading()) return h("div", {}, actLine(false), home());
  // nothing is read yet: one line to set up, and the test data to look around meanwhile
  return h("div", {},
    h("header", { class: "page-head" }, h("h1", {}, "Home")),
    actLine(true),
    h("div", { class: "row" }, h("button", { onclick: toDemo }, "Test data")));
}

/**
 * Every part, in Settings under Connections. When nothing needs the owner it is one quiet line, the list behind it;
 * otherwise only what needs them is open, what works is folded, and so is what is not set up.
 * A link to this part (lit "status") opens the fold.
 */
export function capsPart(lit) {
  const ORDER = ["needs", "waits", "ready", "later", "optional"];
  const list = (state.snap.capabilities || []).map((c, i) => [c, i])
    .sort(([a, i], [b, j]) => (ORDER.indexOf(look(a)) - ORDER.indexOf(look(b))) || i - j).map(([c]) => c);
  const todo = list.filter((c) => look(c) === "needs" || look(c) === "waits"), works = list.filter((c) => look(c) === "ready");
  const offered = list.filter((c) => c.state === "optional" && c.act), unset = list.filter((c) => (c.state === "optional" && !c.act) || look(c) === "later");
  const notSet = unset.length ? fold("caps:unset", `Not set up · ${unset.length}`, () => h("div", {}, unset.map(capRow))) : null;
  if (lit === "status") state.open["caps:works"] ??= true; // a link to it opens it
  if (!todo.length && works.length) {
    return fold("caps:works", "Everything works ✓", () => h("div", {}, works.map(capRow), offered.map(capRow), notSet), "quiet-fold");
  }
  return [todo.map(capRow), offered.map(capRow),
    works.length ? fold("caps:works", `Works · ${works.length}`, () => h("div", {}, works.map(capRow))) : null, notSet];
}

// A copy is made without a step of the owner's; only one that failed has a button.
const ACT = { "repos.get": [["Try again", "Getting a copy…"], ["Try again", "Getting a copy…"]] };

// One part in one line: its name, its state in a few words, and why behind a toggle.
// What works shows only its mark; the word is there for screen readers.
export function capRow(c) {
  const seen = look(c);
  const [glyph, cls, word] = STATE[seen] || STATE.later;
  const mark = seen === "ready" ? h("span", { class: "turn " + cls, title: word }, h("span", { class: "glyph", "aria-hidden": "true" }, glyph), h("span", { class: "sr-only" }, word))
    : seen === "needs" ? h("span", { class: "turn " + cls }, h("span", { class: "glyph", "aria-hidden": "true" }, glyph), " ", word) : h("span", { class: "sr-only" }, word);
  const labels = ACT[c.act]?.[seen === "needs" ? 1 : 0];
  return h("article", { class: "row-item", "data-at": "cap:" + c.id },
    h("div", { class: "grow" }, h("p", { class: "title" }, c.name), c.text ? h("p", { class: "muted" }, c.text) : null, why("cap:" + c.id, c.detail)),
    h("div", { class: "actions" }, mark,
      labels ? h("button", { onclick: () => act({ type: c.act }, labels[1]), "aria-label": labels[0] + ": " + c.name }, labels[0])
        : c.link && seen !== "ready" ? h("a", { class: "quiet-link", href: c.link, "aria-label": (seen === "needs" ? "Fix: " : "Set up: ") + c.name }, seen === "needs" ? "Fix" : "Set up") : null));
}
