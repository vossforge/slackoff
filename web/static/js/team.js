// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view: one row per person with what they work on, what
// they finished and what is stuck. Facts only: no scores and no ranking.
// It is off unless turned on in Settings; off, nothing of it is drawn or read.
import { h, ago, link } from "./dom.js";
import { state, act, changed, watchTeam, loadTeam } from "./store.js";
import { setting, fold, why } from "./parts.js";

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

function items(list) {
  return h("ul", { class: "plain team-items" }, list.map((i) => h("li", {},
    h("span", { class: "muted small" }, ITEM_KIND[i.kind] || ""), " ",
    link(i.link, i.ref), i.title ? " " + i.title : "", i.why ? h("span", { class: "muted" }, " · " + i.why) : null)));
}

function row(p) {
  const key = "team:" + p.login;
  return h("li", { class: "team-row" },
    h("div", { class: "team-who" }, h("strong", {}, p.name || p.login), p.name ? h("span", { class: "muted small" }, " " + p.login) : null),
    h("div", { class: "team-facts muted small" },
      `Merged ${p.merged7} / ${p.merged30} · Closed ${p.closed7} / ${p.closed30}`),
    p.now.length ? fold(key + ":now", `${p.now.length} in work`, () => items(p.now), "team-fold") : h("span", { class: "muted small team-fold" }, "Nothing in work"),
    p.stuck.length ? fold(key + ":stuck", `${p.stuck.length} stuck`, () => items(p.stuck), "team-fold stuck") : null);
}

function whoIsShown(t) {
  const chosen = state.snap.settings.team?.people || [];
  const all = [...new Set([...t.everyone, ...chosen])];
  if (!all.length) return null;
  const pick = (login, on) => save({ teamPeople: on ? [...chosen, login] : chosen.filter((x) => x !== login) });
  return fold("team:who", chosen.length ? `Shown: ${chosen.length} of ${all.length}` : "Shown: everyone", () => h("div", {},
    h("ul", { class: "plain team-who-list" }, all.map((login) => h("li", {}, h("label", { class: "row" },
      h("input", { type: "checkbox", checked: chosen.includes(login), onchange: (e) => pick(login, e.target.checked) }), login)))),
    chosen.length ? h("button", { class: "quiet", onclick: () => save({ teamPeople: [] }) }, "Show everyone") : null));
}

/** The Team page. */
export function teamPage() {
  if (!teamOn()) return h("p", { class: "empty" }, "The team view is off. ", h("a", { href: "#/settings/app?at=team" }, "Turn it on in Settings."));
  watchTeam();
  const t = state.team;
  const head = h("header", { class: "page-head" }, h("h1", {}, "Team"));
  if (!t) return h("div", {}, head, h("p", { class: "loading", role: "status" }, "Reading…"));
  if (t.failed) return h("div", {}, head, h("p", { class: "empty" }, "The team view could not be read. ", t.failed));
  return h("div", {}, head,
    h("p", { class: "muted small" }, (t.from.length ? "From " + t.from.join(", ") + " · " : "") + "read " + ago(t.readAt) +
      ` · merged and closed: 7 / 30 days · stuck after ${t.stuckDays} ${t.stuckDays === 1 ? "day" : "days"}`),
    t.problems.length ? why("team:problems", t.problems.join(" "), `${t.problems.length} not read`) : null,
    t.people.length ? h("ul", { class: "plain team-rows" }, t.people.map(row))
      : h("p", { class: "empty" }, t.everyone.length ? "Nobody chosen has anything open or done." : "Nobody found yet. Pick the repositories and projects you work on in Settings."),
    whoIsShown(t));
}
