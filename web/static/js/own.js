// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The pages for one's own data. In this version the app knows the
// connections, lets the owner talk to the chosen agent and says what each
// other part still needs; it shows nothing it has not read.
import { h, span } from "./dom.js";
import { state, act, changed, signOut, dialog, notice, followConversation, taskView, prView, person, isOwn } from "./store.js";
import { section, fold, why, setting, box, chat, chatTools, themeSwitch, turnMark, prName } from "./parts.js";
import { AGENTS, agentHelp, connectionsList, tokenForm, isCodeHost, signInBox } from "./setup.js";
import { knowledge } from "./knowing.js";
import { learned } from "./learning.js";
import { answerStyle } from "./pages.js";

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

const toDemo = () => act({ type: "mode.set", mode: "demo" }).then((ok) => { if (ok) location.hash = "#/"; });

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
  const pickFirst = list.some((c) => c.id === "pulls" && c.state === "optional" && c.link === "#/pick");
  return h("div", {},
    pickFirst ? h("p", { class: "muted pick-first" }, "Pick the repos you work on · ", h("a", { href: "#/pick", "aria-label": "Pick the repositories you work on" }, "Pick")) : null,
    mine.length ? section("Waiting for you", mine) : null,
    h("header", { class: "page-head" },
      h("h1", {}, "Your own data"),
      steps ? h("p", { class: "lead" }, `${steps} ${steps === 1 ? "step" : "steps"} for you`) : null,
      h("div", { class: "row" }, h("a", { class: "button primary", href: "#/system" }, "Connections"), h("button", { onclick: toDemo }, "Test data"))),
    set.length ? section("What the app does", set.map(capRow)) : null,
    unset.length ? fold("caps:unset", `Not set up · ${unset.length}`, () => h("div", {}, unset.map(capRow))) : null);
}

// One part in one line: its name, its state in a few words, and why under Details.
// What works shows only its mark; the word is there for screen readers.
function capRow(c) {
  const look = c.state === "needs" && c.waits ? "waits" : c.state;
  const [glyph, cls, word] = STATE[look] || STATE.later;
  const mark = look === "ready" ? h("span", { class: "turn " + cls, title: word }, h("span", { class: "glyph", "aria-hidden": "true" }, glyph), h("span", { class: "sr-only" }, word))
    : look === "needs" ? h("span", { class: "turn " + cls }, h("span", { class: "glyph", "aria-hidden": "true" }, glyph), " ", word) : h("span", { class: "sr-only" }, word);
  return h("article", { class: "row-item" },
    h("div", { class: "grow" }, h("p", { class: "title" }, c.name), c.text ? h("p", { class: "muted" }, c.text) : null, why("cap:" + c.id, c.detail)),
    h("div", { class: "actions" }, mark,
      c.link && look !== "ready" ? h("a", { class: "quiet-link", href: c.link, "aria-label": (look === "needs" ? "Fix: " : "Set up: ") + c.name }, look === "needs" ? "Fix" : "Set up") : null));
}

const KEY_PLACE = { keychain: "in the system keychain", file: "in the file master.key in the data folder" };

export function ownSystem() {
  const s = state.snap, st = s.settings, setup = s.setup || { engines: [] };
  const check = () => act({ type: "integration.check" }, "Checked");

  // Every agent that is found works: the main one plans and writes, the other reviews it, and one that only
  // reads writes for people. The choice is which one is the main: the tracker, the chat and the rest are connected inside it.
  const main = setup.engines.find((e) => e.id === setup.engine);
  const part = (e) => !e.installed ? "" : e.id === setup.engine ? "Plans and writes the code."
    : e.readsOnly ? "Writes your messages; changes no files."
    : main ? `Reviews what ${main.name} writes.` : "";
  const use = async (e) => {
    if (!(await act({ type: "setup.engine", id: e.id }))) return;
    notice(`${e.name} is the main agent`, "info");
  };
  // one line per agent: found and its version, or not; only the main agent not signed in is a warning
  const agents = setup.engines.map((e) => h("article", { class: "row-item" },
    h("div", { class: "grow" }, h("p", { class: "title" }, e.name),
      e.installed && e.signed === "none" && setup.engine === e.id
        ? h("p", { class: "warn" }, h("span", { class: "state-missing", "aria-hidden": "true" }, "! "), "Not signed in")
        : h("p", { class: "muted" }, !e.installed ? "Not found" : e.signed === "none" ? "Not signed in" : (e.version ? "Version " + e.version : "Found")),
      why("agent:" + e.id, part(e) && e.signed !== "none" ? part(e) : ""),
      e.installed && (e.signed === "none" || e.keySaved) ? signInBox(e.id, { quiet: setup.engine !== e.id }) : null,
      e.installed ? null : fold("help:" + e.id, "How to install", () => agentHelp(e.id))),
    h("div", { class: "actions" }, setup.engine === e.id ? h("span", { class: "chip on" }, "Main")
      : !e.installed || e.readsOnly ? null : h("button", { onclick: () => use(e), "aria-label": `Make ${e.name} the main agent` }, "Make main"))));

  // One row per code host. Its form opens with a button, so the page stays short; a token that ended asks at once.
  const codeHosts = s.accesses.filter(isCodeHost).map((a) => {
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

  const agentName = AGENTS[setup.engine]?.name || "your agent";

  const changing = can("app");
  if (changing) followConversation("app");
  return h("div", {},
    h("header", { class: "page-head" }, h("h1", {}, "System")),
    changing ? box("Change this app", chat("app", (text) => ({ type: "ask", scope: "app", page: "System", text }), { last: 12, placeholder: "What should be different in this app?",
      welcome: "Edits stay on this machine; nothing is published." }),
    { pad: true, note: chatTools("app") }) : null,
    section("Agents", agents, h("div", { class: "row" }, h("button", { onclick: check }, "Check again"))),
    section("Code hosts", codeHosts),
    h("div", { id: "inside" }, section("Tools in " + agentName,
      fold("inside", "What to connect, and how", () => h("div", {},
        h("p", { class: "small" }, `Tracker, chat, mail, calendar and documents are read through ${agentName}'s connectors, set up in ${agentName}.`),
        connectionsList(setup.engine))))),
    s.knowledge ? section("What the assistant knows", knowledge()) : null,
    s.learned ? section("Learned from your repositories", learned()) : null,
    can("assistant") ? section("The assistant",
      answerStyle(st),
      setup.models?.length ? setting("Models", "",
        h("ul", { class: "plain small model-uses" }, setup.models.map((m) => h("li", {}, m.what + ": ", h("strong", {}, m.model))))) : null,
      setting("Shorter conversations", "Long chats continue from a summary.",
        h("input", { type: "checkbox", class: "toggle", checked: !st.schedule?.noCleanup, "aria-label": "Shorter conversations", onchange: (e) => act({ type: "settings.update", settings: { cleanup: e.target.checked } }) }))) : null,
    section("What the app reads",
      h("div", { class: "row" }, h("a", { class: "button", href: "#/pick" }, "Pick repositories"), h("a", { class: "button", href: "#/settings" }, "Settings"))),
    section("Server",
      h("p", { class: "line-item" }, state.offline ? "Not reachable" : "Running", h("span", { class: "muted" }, ` · ${s.server.freeDiskGb} GB free`)),
      why("server:key", "Saved sign-ins are encrypted. Their key is kept " + (KEY_PLACE[setup.keyPlace] || "on this machine") + ".")),
    h("div", { class: "phone-only" }, section("Settings", setting("Theme", "", themeSwitch()))),
    section("This browser", h("div", { class: "row" }, h("button", { onclick: signOut }, "Sign out"), h("button", { onclick: toDemo }, "Test data"))));
}
