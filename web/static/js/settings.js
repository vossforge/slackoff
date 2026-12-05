// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Settings: what the app reads, how often, and when it works at night.
// Everything here is read through the agent's own connectors; each part
// says which connector it needs and how it is added.
import { h, link } from "./dom.js";
import { state, act, changed } from "./store.js";
import { section, setting, input, command, fold, why, noteLine } from "./parts.js";
import { AGENTS, CLAUDE_CONNECTORS, inBox, forTerminal, agentPlugs } from "./setup.js";

const EVERY = [[2, "Every 2 minutes"], [5, "Every 5 minutes"], [15, "Every 15 minutes"], [30, "Every 30 minutes"], [60, "Every hour"], [-1, "Only when I press refresh"]];
const save = (settings, done = "Saved") => act({ type: "settings.update", settings }, done);

// The owner's rules being edited, by tracker kind; they are sent on Save.
const editing = {};

function select(label, options, current, onPick, attrs = {}) {
  return h("select", { "aria-label": label, ...attrs, onchange: (e) => onPick(e.target.value) },
    options.map(([v, text]) => h("option", { value: String(v), selected: String(v) === String(current) }, text)));
}

/** How a connector is added, always inside a fold of its own: the plain steps, then the commands for a terminal, folded again when there are plain steps. */
function help(key, steps) {
  const plain = (steps || []).filter((s) => !s.command), typed = (steps || []).filter((s) => s.command);
  const commands = () => h("div", {}, typed.map((s) => [h("p", { class: "muted small" }, s.text), command(inBox(s.command))]));
  return h("div", { class: "help-steps" },
    plain.map((s) => [h("p", { class: "muted small" }, s.text), s.link ? h("p", {}, link(s.link, s.link === CLAUDE_CONNECTORS ? "Open the connectors on claude.ai" : "Open it", { class: "button" })) : null]),
    typed.length && plain.length ? forTerminal(key + ":terminal", "For advanced users: in a terminal", commands) : null,
    typed.length && !plain.length ? commands() : null);
}

/** A one-line text that is sent with its own Save button. */
function line(key, label, value, placeholder, send, max = 120) {
  return h("form", { class: "row", onsubmit: (e) => { e.preventDefault(); send((state.drafts[key] ?? value ?? "").trim()).then((ok) => { if (ok) delete state.drafts[key]; }); } },
    input(key, { type: "text", "aria-label": label, value: value || "", placeholder, maxlength: String(max) }, "input"),
    h("button", {}, "Save"));
}

function stagesEditor(kind, st) {
  const stages = state.snap.stages || [];
  const own = st.trackerStages?.[kind.id];
  const rules = editing[kind.id] || (own || kind.stages || []).map((r) => ({ ...r }));
  const edit = () => { editing[kind.id] = rules; changed(); };
  const send = () => save({ trackerStages: { kind: kind.id, rules: rules.filter((r) => r.state.trim()) } }, "The rules are saved").then((ok) => { if (ok) { delete editing[kind.id]; changed(); } });
  const usual = () => save({ trackerStages: { kind: kind.id } }, "The usual rules are back").then((ok) => { if (ok) { delete editing[kind.id]; changed(); } });
  return h("div", { class: "stage-rules" },
    h("p", { class: "muted small" }, own ? "Your own rules" : `Usual rules for ${kind.name}`),
    why("stages:" + kind.id, "A state that is not listed moves nothing; a resolved issue is always released."),
    h("ul", { class: "plain" }, rules.map((r, i) => h("li", { class: "row" },
      h("input", { type: "text", value: r.state, maxlength: "60", "aria-label": "State in the tracker", placeholder: "State, as the tracker shows it", oninput: (e) => { r.state = e.target.value; editing[kind.id] = rules; } }),
      select("Stage", stages.map((name, n) => [n, `${n} · ${name}`]), r.stage, (v) => { r.stage = Number(v); edit(); }),
      h("button", { type: "button", class: "quiet", "aria-label": "Remove " + (r.state || "this rule"), onclick: () => { rules.splice(i, 1); edit(); } }, "Remove")))),
    h("div", { class: "row" },
      h("button", { type: "button", onclick: () => { rules.push({ state: "", stage: 1 }); edit(); } }, "Add a state"),
      h("button", { type: "button", class: "primary", onclick: send }, "Save the rules"),
      own ? h("button", { type: "button", class: "quiet", onclick: usual }, "Back to the usual rules") : null));
}

function trackerPart(st, setup, agent) {
  const kinds = setup.trackers || [];
  const kind = kinds.find((k) => k.id === st.tracker);
  const every = st.trackerEvery === 0 || st.trackerEvery === undefined ? 15 : st.trackerEvery;
  return [
    setting("Tracker", "",
      select("Tracker", [["none", "No tracker"], ...kinds.map((k) => [k.id, k.id === "other" ? "Another tracker" : k.name])], st.tracker || "none", (v) => save({ tracker: v }))),
    kind?.id === "other" ? setting("Which tracker", "Its name, in your words.",
      line("trackerAbout", "Which tracker", st.trackerAbout, "Shortcut", (v) => save({ trackerAbout: v }), 200)) : null,
    kind ? setting("Its connector", "Optional",
      line("trackerConnector", "The tracker's connector", st.trackerConnector, kind.id === "other" ? "the connector's name" : kind.name.split(" ")[0].toLowerCase(), (v) => save({ trackerConnector: v }), 80)) : null,
    kind ? setting("How often", "", select("How often", EVERY, every, (v) => save({ trackerEvery: Number(v) }))) : null,
    kind ? noteLine(setup.trackerNote) : null,
    // once the tracker is read, how to connect it is no longer needed
    kind && setup.trackerNote ? fold("tracker-connect:" + kind.id, `How to connect it in ${agent}`, () => help("tracker-help:" + kind.id, kind.help)) : null,
    kind ? fold("tracker-stages:" + kind.id, "Stages", () => stagesEditor(kind, st)) : null,
  ];
}

function sourceRow(src, kinds, all, note) {
  const kind = kinds.find((k) => k.id === src.kind);
  const name = src.kind === "other" ? src.about : [kind?.name || src.kind, src.place].filter(Boolean).join(": ");
  const remove = () => save({ alertSources: all.filter((s) => s.id !== src.id) }, "Removed");
  return h("article", { class: "row-item" },
    h("div", { class: "grow" }, h("p", { class: "title" }, name),
      src.filter ? h("p", { class: "muted small" }, "Filter: ", h("code", {}, src.filter)) : null,
      src.connector ? h("p", { class: "muted small" }, "Connector: " + src.connector) : null,
      noteLine(note),
      kind && note ? fold("source-connect:" + src.id, "How to connect", () => help("source-help:" + src.id, kind.help)) : null),
    h("div", { class: "actions" }, h("button", { onclick: remove }, "Remove")));
}

function addSource(kinds, all) {
  const kindID = state.drafts["source:kind"] || kinds[0]?.id;
  const kind = kinds.find((k) => k.id === kindID);
  if (!kind) return null;
  const take = (k) => (state.drafts["source:" + k] || "").trim();
  const send = async (e) => {
    e.preventDefault();
    const src = { kind: kind.id, place: take("place"), connector: take("connector") };
    if (kind.filter) src.filter = take("filter");
    if (kind.id === "other") src.about = take("about");
    if (await save({ alertSources: [...all, src] }, "Added")) {
      for (const k of ["place", "connector", "filter", "about"]) delete state.drafts["source:" + k];
      changed();
    }
  };
  const plugs = state.snap.setup?.plugs, known = !!plugs?.checked && !plugs.problem && !plugs.checking;
  const agent = AGENTS[plugs?.engine]?.name || "Your agent";
  const text = (key, label, attrs) => input("source:" + key, { type: "text", "aria-label": label, ...attrs }, "input");
  return h("form", { class: "add-source", onsubmit: send },
    h("div", { class: "form-rows" },
      setting("Kind", null, select("Kind of source", kinds.map((k) => [k.id, k.id === "other" ? "Another source" : k.name]), kind.id, (v) => { state.drafts["source:kind"] = v; changed(); })),
      kind.place ? setting(kind.place, null, text("place", kind.place, { maxlength: "120", placeholder: kind.placeHint || "" })) : null,
      kind.filter ? setting("Filter", "Optional",
        text("filter", "Filter", { maxlength: "500", placeholder: 'resource.type="k8s_container"' })) : null,
      kind.id === "other" ? setting("Which source", "Where the errors are, in your words.", text("about", "Which source", { maxlength: "200" })) : null),
    fold("source-more", "More options", () => h("div", { class: "form-rows" },
      setting("Its connector", "Optional", text("connector", "Its connector", { maxlength: "80", placeholder: kind.service ? kind.service.split(" ")[0].toLowerCase() : "the connector's name" }))), "quiet-fold"),
    h("div", { class: "row end" }, h("button", { class: "primary" }, "Add")),
    kind.connected ? null : h("div", { class: "form-note" },
      known && kind.service ? h("p", { class: "muted small" }, `${kind.service}: not in ${agent}`) : null,
      fold("source-new:" + kind.id, "How to connect", () => help("source-new-help:" + kind.id, kind.help), "quiet-fold")));
}

function alertsPart(st, setup) {
  const kinds = setup.alertKinds || [];
  const all = st.alertSources || [];
  const notes = setup.sourceNotes || {};
  return [
    all.length ? all.map((src) => sourceRow(src, kinds, all, notes[src.id])) : h("p", { class: "empty" }, "No sources"),
    why("errors:how", "Errors of the last 7 days are read from each source at most once an hour, one row per error per day."),
    all.length < 10 ? fold("source-add", "Add a source", () => addSource(kinds, all)) : null,
  ];
}

function nightPart(st) {
  const sw = (key, on, label) => h("input", { type: "checkbox", class: "toggle", checked: on, "aria-label": label, onchange: (e) => save({ [key]: e.target.checked }) });
  const time = (key, label, value) => h("input", { type: "time", "aria-label": label, value: value || "", onchange: (e) => save({ [key]: e.target.value }) });
  return [
    setting("Overnight work", "Plans only; nothing is built before your yes.", sw("overnight", !!st.schedule?.overnight, "Overnight work")),
    setting("Read the tracker at night", "", sw("trackerSync", !!st.schedule?.trackerSync, "Read the tracker at night")),
    setting("Quiet hours", "", h("div", { class: "row" }, time("quietFrom", "Quiet hours start", st.quietHours?.from), h("span", { class: "muted" }, "to"), time("quietTo", "Quiet hours end", st.quietHours?.to))),
  ];
}

export function settingsPage() {
  const s = state.snap, st = s.settings, setup = s.setup || {};
  const agent = AGENTS[setup.engine]?.name || "your agent";
  if (!s.setup) return h("div", {}, h("header", { class: "page-head" }, h("h1", {}, "Settings")),
    h("p", { class: "empty" }, "Only for your own data. ", h("a", { href: "#/system" }, "System")));
  return h("div", {},
    h("header", { class: "page-head" }, h("h1", {}, "Settings")),
    setup.plugs ? h("div", { id: "agent-plugs" }, section(agent + "'s connectors", agentPlugs())) : null,
    section("Tracker", trackerPart(st, setup, agent)),
    section("Errors", alertsPart(st, setup)),
    section("At night", nightPart(st)));
}
