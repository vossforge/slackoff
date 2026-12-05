// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The picker: which repositories on GitHub and which projects of the
// tracker the owner works on. Each is worked on, among the others, or
// hidden; only the ones worked on are read. The page is built from text
// nodes only.
import { h, ago } from "./dom.js";
import { state, act, changed } from "./store.js";
import { section, fold, input } from "./parts.js";
import { grouped } from "./search.js";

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

function rows(scope, items) {
  const out = items.slice(0, SHOWN).map((i) => row(scope, i));
  if (items.length > SHOWN) out.push(h("p", { class: "muted small" }, `${items.length - SHOWN} more. Search to find them.`));
  return out;
}

// One list: its search, what it is worked on, the others folded, the hidden ones when asked.
function pickList(scope, list, { unit, empty }) {
  const key = "pick:" + scope;
  const query = state.drafts[key] || "";
  const showHidden = !!state.open[key + ":hidden"];
  const g = grouped(list.items, query, showHidden);
  const refresh = h("button", { class: "quiet", disabled: list.loading, onclick: () => act({ type: "pick.list", scope }) }, list.loading ? "Reading the list…" : "Read the list again");
  const status = list.loading && !list.listed ? `Reading the ${unit} from ${list.what}…`
    : list.readAt ? `Listed from ${list.what} ${ago(list.readAt)}.` : `The ${unit} of ${list.what} are not listed yet.`;
  const others = g.other.length ? rows(scope, g.other) : [h("p", { class: "muted small" }, query ? "Nothing among the others matches." : `No other ${unit}.`)];
  return [
    h("p", { class: "muted small" }, status),
    list.problem ? h("p", { class: "warn" }, list.problem) : null,
    (list.access || []).map((a) => h("p", { class: "muted small" }, a)),
    h("div", { class: "row" },
      input(key, { type: "search", placeholder: `Search ${unit} by name or owner`, "aria-label": `Search ${unit}`, oninput: () => changed(true) }, "input"),
      refresh),
    h("h3", {}, "Working on", h("span", { class: "muted" }, String(g.working.length))),
    g.working.length ? rows(scope, g.working) : h("p", { class: "muted" }, query ? "None that you work on matches." : empty),
    // while searching the others open by themselves, so a match is seen at once
    query ? [h("h3", {}, "Other", h("span", { class: "muted" }, String(g.other.length))), others]
      : fold(key + ":other", `Other (${g.other.length})`, () => others),
    g.hiddenCount || showHidden ? h("label", { class: "row small" },
      h("input", { type: "checkbox", checked: showHidden, onchange: (e) => { state.open[key + ":hidden"] = e.target.checked; changed(); } }),
      `Show hidden (${g.hiddenCount})`) : null,
    showHidden ? rows(scope, g.hidden) : null,
  ];
}

export function pickPage() {
  const s = state.snap, picks = s.setup?.picks || {};
  const projects = picks.projects;
  // the tracker's projects are listed once by themselves, the first time the page is opened
  if (projects && !projects.listed && !projects.loading && !projects.problem && !state.open["pick:project:asked"]) {
    state.open["pick:project:asked"] = true;
    act({ type: "pick.list", scope: "project" });
  }
  const unit = projects?.unit || "projects";
  return h("div", {},
    h("header", { class: "page-head" }, h("h1", {}, "What you work on")),
    h("p", {}, "Pick the repositories and projects you work on. Only those are read: their pull requests, the reviews asked in them, and the tracker's tasks in them. Everything starts among the others, so nothing is read until you pick. Hide what you never want to see in the list."),
    section("Repositories on GitHub",
      picks.repos ? pickList("repo", picks.repos, { unit: "repositories", empty: "Pick the repositories you work on from the others below." })
        : [h("p", { class: "muted" }, "Connect GitHub to list the repositories your token can see."), h("div", { class: "row" }, h("a", { class: "button", href: "#/system" }, "Open System"))],
      h("p", { class: "muted small" }, "A git folder the app was started with (its -repos option) is used as well.")),
    section(projects ? `${unit[0].toUpperCase() + unit.slice(1)} in ${projects.what}` : "Projects in your tracker",
      projects ? pickList("project", projects, { unit, empty: `Pick the ${unit} you work on from the others below.` })
        : [h("p", { class: "muted" }, "Choose your tracker in Settings to pick its projects."), h("div", { class: "row" }, h("a", { class: "button", href: "#/settings" }, "Open Settings"))]));
}
