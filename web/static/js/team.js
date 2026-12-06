// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view: one card per person with their state in a word or
// two; what they work on and finished is behind Show details. Facts only:
// no scores and no ranking.
// It is off unless turned on in Settings; off, nothing of it is drawn or read.
import { h, ago, link } from "./dom.js";
import { state, act, changed, watchTeam, loadTeam } from "./store.js";
import { setting, why } from "./parts.js";

const STUCK = [[1, "1 day"], [2, "2 days"], [3, "3 days"], [5, "5 days"], [7, "a week"], [14, "2 weeks"]];

export const teamOn = () => !!state.snap?.settings?.team?.on;

const save = (settings) => act({ type: "settings.update", settings }, "Saved").then((ok) => {
  if (ok && state.team) loadTeam().then(() => changed());
  return ok;
});

/** The setting on the App tab: off by default, and how long is stuck once on. */
export function teamSettings() {
  const t = state.snap.settings.team || {};
  const stuck = t.stuckDays || 3;
  return [
    setting("Team view", "For a team lead: what each person works on and what is stuck. Read-only.",
      h("input", { type: "checkbox", class: "toggle", checked: !!t.on, "aria-label": "Team view", onchange: (e) => save({ teamOn: e.target.checked }) })),
    t.on ? setting("Stuck after", "",
      h("select", { "aria-label": "Stuck after", onchange: (e) => save({ teamStuckDays: Number(e.target.value) }) },
        STUCK.map(([v, text]) => h("option", { value: String(v), selected: v === stuck }, text)))) : null,
    t.on ? h("p", {}, h("a", { href: "#/team" }, "Open the team view")) : null,
  ];
}

const ITEM_KIND = { pull: "PR", task: "Task", review: "Review" };
const TONE = { act: "red", nudge: "orange", info: "gray" };

/** A person's state in a word or two: red asks the lead to act, orange to nudge, gray is to know. */
function tag(t) {
  return h("span", { class: "team-tag tag-" + (TONE[t.tone] || "gray") }, t.text);
}

/** What they have open, the stuck first in the server's order, each stuck one with a thin bar of its tone. */
function itemList(p) {
  const same = (a, b) => a.kind === b.kind && a.ref === b.ref;
  const list = [...p.stuck, ...p.now.filter((i) => !p.stuck.some((s) => same(s, i)))];
  if (!list.length) return h("p", { class: "muted small" }, "Nothing open.");
  return h("ul", { class: "plain team-items" }, list.map((i) => {
    const flag = i.draft ? "Draft" : i.approved ? "Approved" : "";
    return h("li", { class: i.tone ? "stuck bar-" + (TONE[i.tone] || "gray") : "" },
      h("div", {}, h("span", { class: "muted small" }, ITEM_KIND[i.kind] || ""), " ", link(i.link, i.ref), i.title ? " " + i.title : "",
        flag ? h("span", { class: "muted small" }, " · " + flag) : null),
      i.why ? h("div", { class: "muted small" }, i.why) : null);
  }));
}

const narrow = () => window.matchMedia?.("(max-width: 760px)").matches;

function card(p) {
  const key = "team:" + p.login;
  const open = !!state.open[key];
  const toggle = () => { state.open[key] = !open; changed(); };
  // On a phone the whole face opens the card; on a wide screen only Show details does.
  const face = h("div", { class: "team-face", onclick: (e) => { if (narrow() && !e.target.closest("a, button")) toggle(); } },
    h("div", { class: "team-name" }, h("strong", {}, p.name || p.login), p.name ? h("span", { class: "muted small" }, p.login) : null,
      h("span", { class: "team-load muted small" }, p.load)),
    p.tags.length ? h("div", { class: "team-tags" }, p.tags.map(tag)) : null);
  return h("article", { class: open ? "team-card open" : "team-card" }, face,
    h("button", { class: "quiet team-more", "aria-expanded": String(open), onclick: toggle }, open ? "Hide details" : "Show details"),
    open ? h("div", { class: "team-details" }, itemList(p),
      h("p", { class: "muted small team-merged" }, `Merged ${p.merged7} in 7 days · ${p.merged30} in 30 days`)) : null);
}

/** Who is shown: one button, the choice in a sheet. */
function filterButton(t) {
  const chosen = state.snap.settings.team?.people || [];
  const all = [...new Set([...t.everyone, ...chosen])];
  if (!all.length) return null;
  const shown = chosen.length || all.length;
  const openSheet = () => {
    const now = state.snap.settings.team?.people || [];
    const d = h("dialog", { class: "sheet team-filter", "aria-label": "Filter team" },
      h("h2", {}, "Filter team"),
      h("ul", { class: "plain team-who-list" }, all.map((login) => h("li", {}, h("label", { class: "row" },
        h("input", { type: "checkbox", checked: !now.length || now.includes(login), onchange: (e) => {
          const cur = state.snap.settings.team?.people || [];
          const base = cur.length ? cur : all;
          const next = e.target.checked ? [...new Set([...base, login])] : base.filter((x) => x !== login);
          save({ teamPeople: next.length === all.length ? [] : next });
        } }), login)))),
      h("div", { class: "row end" }, h("button", { class: "primary", onclick: () => d.close() }, "Done")));
    d.addEventListener("click", (e) => { if (e.target === d) d.close(); });
    d.addEventListener("close", () => d.remove());
    document.body.append(d);
    d.showModal();
  };
  return h("button", { class: "quiet team-filter-button", onclick: openSheet }, `Filter team (${shown}/${all.length})`);
}

function grid(people) {
  return h("div", { class: "team-grid" }, people.map(card));
}

/** The Team page. */
export function teamPage() {
  if (!teamOn()) return h("p", { class: "empty" }, "The team view is off. ", h("a", { href: "#/settings/app?at=team" }, "Turn it on in Settings."));
  watchTeam();
  const t = state.team;
  const head = (side) => h("header", { class: "page-head" }, h("div", { class: "head-line" }, h("h1", {}, "Team"), side));
  if (!t) return h("div", {}, head(null), h("p", { class: "loading", role: "status" }, "Reading…"));
  if (t.failed) return h("div", {}, head(null), h("p", { class: "empty" }, "The team view could not be read. ", t.failed));
  const first = t.people.filter((p) => p.attention), rest = t.people.filter((p) => !p.attention);
  return h("div", { class: "team-page" }, head(filterButton(t)),
    h("p", { class: "muted small" }, (t.from.length ? "From " + t.from.join(", ") + " · " : "") + "read " + ago(t.readAt) +
      ` · stuck after ${t.stuckDays} ${t.stuckDays === 1 ? "day" : "days"}`),
    t.problems.length ? why("team:problems", t.problems.join(" "), `${t.problems.length} not read`) : null,
    first.length ? [h("h2", { class: "team-group" }, "Needs attention"), grid(first)] : null,
    rest.length ? [first.length ? h("h2", { class: "team-group" }, "Everyone else") : null, grid(rest)] : null,
    t.people.length ? null
      : h("p", { class: "empty" }, t.everyone.length ? "Nobody chosen has anything open or done." : "Nobody found yet. Pick the repositories and projects you work on in Settings."));
}
