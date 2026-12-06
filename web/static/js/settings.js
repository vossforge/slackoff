// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Settings: one page with four tabs. Connections: the agent, the code
// hosts, the tracker, where errors come from and the agent's connectors.
// What I work on: the picker. How it works: how often and at night. App &
// account: one's own data, this browser, and Diagnostics folded at the
// bottom. The test data has the same tabs (pages.js).
import { h, link, span } from "./dom.js";
import { state, act, changed, dialog, notice, signOut, followConversation, isOwn } from "./store.js";
import { part, setting, input, command, fold, why, noteLine, box, chat, chatTools, themeSwitch } from "./parts.js";
import { AGENTS, CLAUDE_CONNECTORS, inBox, forTerminal, agentPlugs, plugsFine, agentHelp, connectionsList, tokenForm, isCodeHost, signInBox, planLine } from "./setup.js";
import { answerStyle, myRules, backupRow, demoTabs, diagnostics, lastNight } from "./pages.js";
import { can, capsPart, toDemo } from "./own.js";
import { pickParts } from "./pick.js";
import { TABS, settingsHref } from "./routes.js";
import { teamSettings } from "./team.js";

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
    why("stages:" + kind.id, "A state that is not listed moves nothing; a resolved issue is always released.", "States not listed"),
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
  return [
    setting("Tracker", "",
      select("Tracker", [["none", "No tracker"], ...kinds.map((k) => [k.id, k.id === "other" ? "Another tracker" : k.name])], st.tracker || "none", (v) => save({ tracker: v }))),
    kind?.id === "other" ? setting("Which tracker", "Its name, in your words.",
      line("trackerAbout", "Which tracker", st.trackerAbout, "Shortcut", (v) => save({ trackerAbout: v }), 200)) : null,
    // a tracker the app reads itself asks for its address and a token, not for a connector
    kind?.token ? trackerSite(kind, setup.trackerSite || {}) : null,
    kind && !kind.token ? setting("Its connector", "Optional",
      line("trackerConnector", "The tracker's connector", st.trackerConnector, kind.id === "other" ? "the connector's name" : kind.name.split(" ")[0].toLowerCase(), (v) => save({ trackerConnector: v }), 80)) : null,
    // before a token is saved the form above says all; the note would only repeat it
    kind && !(kind.token && !setup.trackerSite?.connected) ? noteLine(setup.trackerNote) : null,
    // once the tracker is read, how to connect it is no longer needed
    kind && !kind.token && setup.trackerNote ? fold("tracker-connect:" + kind.id, `How to connect it in ${agent}`, () => help("tracker-help:" + kind.id, kind.help)) : null,
    kind ? fold("tracker-stages:" + kind.id, "Stages", () => stagesEditor(kind, st)) : null,
  ];
}

// The address and the token of a tracker the app reads itself (YouTrack), like a code host's row: the form opens
// with a button once it is connected, and at once before that or when the token was refused.
function trackerSite(kind, site) {
  const access = { id: kind.id, name: kind.name, asks: "address", address: site.address || "" };
  const asking = !site.connected || site.refused || state.open["connect:" + kind.id];
  const disconnect = () => dialog(`Disconnect ${kind.name}?`, h("p", {}, `The saved token is deleted from this machine. The token itself stays valid in ${kind.name} until you delete it there.`),
    "Disconnect", () => act({ type: "integration.disconnect", id: kind.id }, kind.name + " is disconnected"));
  const where = (site.address || "").replace(/^https:\/\//, "");
  return h("article", { class: "row-item" },
    h("div", { class: "grow" },
      site.connected ? h("p", { class: "muted" }, [site.account ? "Connected as " + site.account : "Connected", where].filter(Boolean).join(" · ")) : null,
      asking ? tokenForm(access, () => { delete state.open["connect:" + kind.id]; }) : null),
    site.connected ? h("div", { class: "actions" + (asking ? "" : " pair") },
      asking ? null : h("button", { onclick: () => { state.open["connect:" + kind.id] = true; changed(); }, "aria-label": "Change the token for " + kind.name }, "Change token"),
      h("button", { class: "subtle", onclick: disconnect }, "Disconnect")) : null);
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
    why("errors:how", "Errors of the last 7 days are read from each source at most once an hour, one row per error per day.", "How often they are read"),
    all.length < 10 ? fold("source-add", "Add a source", () => addSource(kinds, all)) : null,
  ];
}

const sw = (key, on, label) => h("input", { type: "checkbox", class: "toggle", checked: on, "aria-label": label, onchange: (e) => save({ [key]: e.target.checked }) });

function nightPart(st) {
  const time = (key, label, value) => h("input", { type: "time", "aria-label": label, value: value || "", onchange: (e) => save({ [key]: e.target.value }) });
  return [
    setting("Overnight work", "Plans only; nothing is built before your yes.", sw("overnight", !!st.schedule?.overnight, "Overnight work")),
    setting("Read the tracker at night", "", sw("trackerSync", !!st.schedule?.trackerSync, "Read the tracker at night")),
    setting("Quiet hours", "", h("div", { class: "row" }, time("quietFrom", "Quiet hours start", st.quietHours?.from), h("span", { class: "muted" }, "to"), time("quietTo", "Quiet hours end", st.quietHours?.to))),
  ];
}

// --- One's own data, tab by tab ---

const KEY_PLACE = { keychain: "in the system keychain", file: "in the file master.key in the data folder" };

// Every agent that is found works: the main one plans and writes, the other reviews it, and one that only
// reads writes for people. The choice is which one is the main: the tracker, the chat and the rest are connected inside it.
function agentRows(setup) {
  const main = setup.engines.find((e) => e.id === setup.engine);
  const role = (e) => !e.installed ? "" : e.id === setup.engine ? "Plans and writes the code."
    : e.readsOnly ? "Writes your messages; changes no files."
    : main ? `Reviews what ${main.name} writes.` : "";
  const use = async (e) => {
    if (!(await act({ type: "setup.engine", id: e.id }))) return;
    notice(`${e.name} is the main agent`, "info");
  };
  // one line per agent: found and its version, or not; only the main agent not signed in is a warning
  return setup.engines.map((e) => h("article", { class: "row-item" },
    h("div", { class: "grow" }, h("p", { class: "title" }, e.name),
      e.installed && e.signed === "none" && setup.engine === e.id
        ? h("p", { class: "warn" }, h("span", { class: "state-missing", "aria-hidden": "true" }, "! "), "Not signed in")
        : h("p", { class: "muted" }, !e.installed ? "Not found" : e.signed === "none" ? "Not signed in" : (e.version ? "Version " + e.version : "Found")),
      planLine(e),
      why("agent:" + e.id, role(e) && e.signed !== "none" ? role(e) : "", "What it does here"),
      e.installed && (e.signed === "none" || e.keySaved) ? signInBox(e.id, { quiet: setup.engine !== e.id }) : null,
      e.installed ? null : fold("help:" + e.id, "How to install", () => agentHelp(e.id))),
    h("div", { class: "actions" }, setup.engine === e.id ? h("span", { class: "chip on" }, "Main")
      : !e.installed || e.readsOnly ? null : h("button", { onclick: () => use(e), "aria-label": `Make ${e.name} the main agent` }, "Make main"))));
}

// One row per code host. Its form opens with a button, so the tab stays short; a token that ended asks at once, in place.
function hostRows() {
  return state.snap.accesses.filter(isCodeHost).map((a) => {
    const connected = a.status === "ok" || a.status === "expiring", asking = a.status === "expired" || state.open["connect:" + a.id];
    const disconnect = () => dialog(`Disconnect ${a.name}?`, h("p", {}, `The saved token is deleted from this machine. The token itself stays valid on ${a.name} until you delete it there.`),
      "Disconnect", () => act({ type: "integration.disconnect", id: a.id }, a.name + " is disconnected"));
    return h("article", { class: "row-item" },
      h("div", { class: "grow" }, h("p", { class: "title" }, a.name),
        h("p", { class: a.status === "expired" || a.status === "expiring" ? "warn" : "muted" }, a.note, a.status === "expiring" && a.expires ? " · " + span(a.expires) + " left" : "",
          connected && a.address ? " · " + a.address.replace(/^https:\/\//, "") : ""),
        asking ? tokenForm(a, () => { delete state.open["connect:" + a.id]; }) : null),
      // connected, the two buttons stand side by side, the same height; Disconnect is the quieter one
      h("div", { class: "actions" + (connected && !asking ? " pair" : "") }, asking ? null : h("button", { onclick: () => { state.open["connect:" + a.id] = true; changed(); }, "aria-label": (connected ? "Change the token for " : "Connect ") + a.name }, connected ? "Change token" : "Connect"),
        connected ? h("button", { class: "subtle", onclick: disconnect }, "Disconnect") : null));
  });
}

const OWN = {
  connections(lit) {
    const s = state.snap, st = s.settings, setup = s.setup;
    const agent = AGENTS[setup.engine]?.name || "your agent";
    const check = () => act({ type: "integration.check" }, "Checked");
    // the agent's connectors: all of them working is one quiet line, the list and the help behind it; a link to the part opens it
    const plugs = () => [setup.plugs ? agentPlugs(undefined, true) : null,
      fold("inside", "What to connect, and how", () => h("div", {},
        h("p", { class: "small" }, `Tracker, chat, mail, calendar and documents are read through ${agent}'s connectors, set up in ${agent}.`),
        connectionsList(setup.engine)))];
    if (lit === "connectors") state.open["plugs:all"] ??= true;
    return [
      // what works and what does not; Home says one line at most
      part("status", lit, "What works", capsPart(lit)),
      part("agents", lit, "Agent", agentRows(setup), h("div", { class: "row" }, h("button", { onclick: check }, "Check again"))),
      part("hosts", lit, "Code hosts", hostRows()),
      part("tracker", lit, "Task tracker", trackerPart(st, setup, agent)),
      part("errors", lit, "Errors", alertsPart(st, setup)),
      part("connectors", lit, agent + "'s connectors",
        plugsFine(setup.plugs) ? fold("plugs:all", `${setup.plugs.list.length} connected ✓`, () => h("div", {}, plugs()), "quiet-fold") : plugs()),
    ];
  },
  scope(lit) {
    return pickParts(lit);
  },
  behaviour(lit) {
    const s = state.snap, st = s.settings, setup = s.setup;
    const kind = (setup.trackers || []).find((k) => k.id === st.tracker);
    const every = st.trackerEvery === 0 || st.trackerEvery === undefined ? 15 : st.trackerEvery;
    return [
      kind ? part("every", lit, "Schedule", setting("Read the tracker", "", select("How often the tracker is read", EVERY, every, (v) => save({ trackerEvery: Number(v) })))) : null,
      part("night", lit, "At night", nightPart(st),
        s.backup ? setting("Backup", "", sw("backup", !st.schedule?.noBackup, "Backup")) : null),
      can("assistant") ? part("assistant", lit, "The assistant",
        answerStyle(st),
        myRules(st),
        setup.models?.length ? setting("Models", "",
          h("ul", { class: "plain small model-uses" }, setup.models.map((m) => h("li", {}, m.what + ": ", h("strong", {}, m.model))))) : null,
        setting("Shorter conversations", "Long chats continue from a summary.", sw("cleanup", !st.schedule?.noCleanup, "Shorter conversations"))) : null,
    ];
  },
  app(lit) {
    const s = state.snap, setup = s.setup;
    const changing = can("app");
    if (changing) followConversation("app");
    return [
      part("own", lit, "Your own data",
        h("p", { class: "muted" }, state.session?.passphraseSet ? "Behind your passphrase" : "On this machine"),
        state.session?.passphraseSet ? why("own:pass", "Run the app once with -reset-login on this machine, then choose a new one. Your connections are kept.", "Forgot the passphrase?") : null,
        h("div", { class: "row" }, h("button", { onclick: toDemo }, "Switch to test data"), h("button", { onclick: signOut }, "Sign out"))),
      part("browser", lit, "This browser", setting("Theme", "", themeSwitch())),
      part("team", lit, "Team", teamSettings()),
      changing ? box("Change this app", chat("app", (text) => ({ type: "ask", scope: "app", page: "Settings", text }), { last: 12, placeholder: "What should be different in this app?",
        welcome: "Edits stay on this machine; nothing is published." }), { pad: true, note: chatTools("app") }) : null,
      diagnostics(lit, [
        setting(state.offline ? "Not reachable" : "Running", `${s.server.freeDiskGb} GB free`, null),
        why("server:key", "Saved sign-ins are encrypted. Their key is kept " + (KEY_PLACE[setup.keyPlace] || "on this machine") + ".", "Where sign-ins are kept"),
        s.server.lastOvernight ? lastNight(s.server.lastOvernight) : null,
        s.backup ? backupRow(s.backup) : null]),
    ];
  },
};

/** Settings: one page, four tabs with addresses of their own. A link may name an item on its tab (?at=): it is lit, and Home is one click away. */
export function settingsPage(tab, lit) {
  const own = isOwn() && state.snap.setup;
  const tabs = own ? OWN : demoTabs;
  const current = TABS.some(([id]) => id === tab) ? tab : "connections";
  return h("div", {},
    h("header", { class: "page-head" },
      lit ? h("a", { class: "quiet-link back-home", href: "#/" }, "← Home") : null,
      h("h1", {}, "Settings")),
    h("nav", { class: "tabs settings-tabs", "aria-label": "Settings" },
      TABS.map(([id, name]) => h("a", { class: id === current ? "tab on" : "tab", href: settingsHref(id), "aria-current": id === current ? "page" : null, "data-tab": id }, name, id === "connections" ? needsMark() : null))),
    h("div", { class: "settings-tab", "data-tab": current }, tabs[current](lit)));
}

/** The "!" a sign-in that ended puts on Settings and its first tab. */
export function needsMark() {
  return state.snap.accesses.some((a) => a.status === "expired") ? h("span", { class: "count warn", "aria-label": "sign-in needed" }, "!") : null;
}
