// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The picker: which repositories on GitHub and which projects of the
// tracker the owner works on. Each is worked on, among the others, or
// hidden; only the ones worked on are read. The page is built from text
// nodes only.
import { h, ago, link, icon } from "./dom.js";
import { state, act, changed } from "./store.js";
import { part, fold, input } from "./parts.js";
import { grouped } from "./search.js";
import { settingsHref } from "./routes.js";

// How many rows of the others are drawn at once: a search narrows the rest.
const SHOWN = 200;

const set = (scope, item, mode, done) => act({ type: "pick.set", scope, id: item.id, mode }, done);

function row(scope, item) {
  const marks = [item.private ? "private" : null, item.archived ? "archived" : null, item.gone ? "no longer listed" : null].filter(Boolean);
  const buttons = item.state === "working"
    ? [h("button", { class: "subtle", onclick: () => set(scope, item, "other") }, "Move to Other")]
    : item.state === "hidden"
      ? [h("button", { class: "subtle", onclick: () => set(scope, item, "other", item.name + " is among the others again") }, "Un-hide")]
      : [h("button", { onclick: () => set(scope, item, "working") }, "Work on it"), h("button", { class: "subtle", onclick: () => set(scope, item, "hidden", item.name + " is hidden") }, "Hide")];
  return h("article", { class: "row-item small-card" },
    h("div", { class: "grow" }, h("p", { class: "title" }, item.name),
      marks.length ? h("p", { class: "muted small" }, marks.join(" · ")) : null),
    h("div", { class: "actions pair" }, buttons));
}

// What the owner's own activity points at: one line each, its reason after
// the name, and one button that picks it. Nothing is picked without it.
function proposals(scope, list) {
  const items = list.proposals || [];
  if (!items.length) return null;
  return [
    h("h3", {}, "Suggested", h("span", { class: "muted" }, String(items.length))),
    items.map((p) => h("article", { class: "row-item small-card proposal" },
      h("p", { class: "grow title" }, p.name, h("span", { class: "muted small" }, " · " + p.why)),
      h("div", { class: "actions" }, h("button", { onclick: () => set(scope, p, "working", p.name + " is worked on"), "aria-label": "Work on " + p.name }, "Work on it")))),
  ];
}

function rows(scope, items) {
  const out = items.slice(0, SHOWN).map((i) => row(scope, i));
  if (items.length > SHOWN) out.push(h("p", { class: "muted small" }, `${items.length - SHOWN} more. Search to find them.`));
  return out;
}

// One short line; its reason or steps open only on a click of its label.
function oneLine(key, note, cls) {
  const steps = note.steps && note.steps.length ? note.steps : null;
  const body = steps ? () => howSteps(steps) : () => h("p", {}, note.detail);
  return h("div", { class: "one-line " + cls },
    h("span", {}, note.text),
    steps || note.detail ? [h("span", { "aria-hidden": "true" }, " · "), fold(key, note.label || "Details", body, "why")] : null);
}

// Numbered steps, nothing around them; a step may hold one link.
function howSteps(steps) {
  return h("ol", { class: "how-steps" }, steps.map((s) =>
    h("li", {}, s.text, s.link ? link(s.link, s.linkText || s.link) : null, s.after || null)));
}

// When and where from the list was read, and what else is read: one fold, closed until clicked.
function aboutList(scope, list, extra) {
  const said = [list.readAt ? `Listed from ${list.what} ${ago(list.readAt)}.` : null, extra].filter(Boolean);
  return said.length ? fold(`pick:${scope}:about`, "About this list", () => said.map((t) => h("p", {}, t)), "why") : null;
}

// When GitHub listed only the most recent repositories and a search finds
// few of them, GitHub is asked for that search too, once a term, after the
// typing stops; what it finds joins the list. Nothing about it is shown.
const FEW = 5;
const WAIT = 500;
const askedGitHub = new Set();
let askTimer = null;
export function askGitHub() {
  clearTimeout(askTimer);
  askTimer = setTimeout(() => {
    const list = state.snap?.setup?.picks?.repos;
    const query = (state.drafts["pick:repo"] || "").trim();
    const term = query.toLowerCase();
    if (!list || !list.more || term.length < 2 || askedGitHub.has(term)) return;
    const g = grouped(list.items, query, true);
    if (g.working.length + g.other.length + g.hiddenCount >= FEW) return;
    askedGitHub.add(term);
    act({ type: "pick.search", scope: "repo", text: query });
  }, WAIT);
}

// One list: its search, what it is worked on, the others folded, the hidden ones when asked.
function pickList(scope, list, { unit, empty }) {
  const key = "pick:" + scope;
  const query = state.drafts[key] || "";
  const showHidden = !!state.open[key + ":hidden"];
  const g = grouped(list.items, query, showHidden);
  // one round mark beside the search; its name is said on hover and to a screen reader
  const again = list.loading ? "Reading the list…" : "Read the list again";
  const refresh = h("button", { class: "icon-button round" + (list.loading ? " spinning" : ""), title: again, "aria-label": again, disabled: list.loading, onclick: () => act({ type: "pick.list", scope }) }, icon("refresh"));
  // only a state worth a line is said: a read under way, or nothing listed yet
  const status = list.loading && !list.listed ? `Reading the ${unit} from ${list.what}…`
    : !list.listed && !list.problem ? "Not listed yet" : "";
  const others = g.other.length ? rows(scope, g.other) : [h("p", { class: "empty" }, query ? "Nothing among the others matches." : `No other ${unit}.`)];
  return [
    status ? h("p", { class: "muted small" }, status) : null,
    list.problem ? oneLine(`${key}:problem`, list.fix && list.fix.length
      ? { text: list.problem, steps: list.fix, label: "How" }
      : { text: list.problem, detail: list.why, label: "Details" }, "warn") : null,
    (list.access || []).map((a) => oneLine(`${key}:access:${a.text}`, a, "muted small")),
    h("div", { class: "row search-row" },
      input(key, { type: "search", placeholder: `Search ${unit} by name or owner`, "aria-label": `Search ${unit}`, oninput: () => { changed(true); if (scope === "repo") askGitHub(); } }, "input"),
      refresh),
    query ? null : proposals(scope, list),
    h("h3", {}, "Working on", h("span", { class: "muted" }, String(g.working.length))),
    g.working.length ? rows(scope, g.working) : h("p", { class: "empty" }, query ? "None that you work on matches." : empty),
    // while searching the others open by themselves, so a match is seen at once
    query ? [h("h3", {}, "Other", h("span", { class: "muted" }, String(g.other.length))), others]
      : fold(key + ":other", `Other (${g.other.length})`, () => others),
    g.hiddenCount || showHidden ? h("label", { class: "row small" },
      h("input", { type: "checkbox", checked: showHidden, onchange: (e) => { state.open[key + ":hidden"] = e.target.checked; changed(); } }),
      `Show hidden (${g.hiddenCount})`) : null,
    showHidden ? rows(scope, g.hidden) : null,
  ];
}

/** The tab "What I work on" of Settings: the repositories, then the tracker's projects. */
export function pickParts(lit) {
  const s = state.snap, picks = s.setup?.picks || {};
  const projects = picks.projects;
  // the tracker's projects are listed once by themselves, the first time the page is opened
  if (projects && !projects.listed && !projects.loading && !projects.problem && !state.open["pick:project:asked"]) {
    state.open["pick:project:asked"] = true;
    act({ type: "pick.list", scope: "project" });
  }
  const unit = projects?.unit || "projects";
  return [
    part("repos", lit, "Repositories on GitHub",
      picks.repos ? [pickList("repo", picks.repos, { unit: "repositories", empty: "None picked yet" }),
        aboutList("repo", picks.repos, "A git folder the app was started with (its -repos option) is read as well.")]
        : h("p", { class: "muted" }, "GitHub: not connected · ", h("a", { href: settingsHref("connections", "hosts"), "aria-label": "Connect GitHub" }, "Connect"))),
    part("projects", lit, projects ? `${unit[0].toUpperCase() + unit.slice(1)} in ${projects.what}` : "Projects in your tracker",
      projects ? [pickList("project", projects, { unit, empty: "None picked yet" }), aboutList("project", projects)]
        : h("p", { class: "muted" }, "No tracker · ", h("a", { href: settingsHref("connections", "tracker"), "aria-label": "Choose a tracker" }, "Choose")))];
}
