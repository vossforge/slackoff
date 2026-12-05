// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The pages for one's own data. In this version the app knows the
// connections, lets the owner talk to the chosen agent and says what each
// other part still needs; it shows nothing it has not read.
import { h, span } from "./dom.js";
import { state, act, changed, signOut, dialog, notice, followConversation, taskView, prView, person, isOwn } from "./store.js";
import { section, fold, setting, box, chat, chatTools, themeSwitch, turnMark, prName } from "./parts.js";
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
  const optional = list.some((c) => c.state === "optional");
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
      h("p", { class: "lead" }, steps ? `${steps} ${steps === 1 ? "part needs" : "parts need"} a step from you.`
        : optional ? "Connect what you want to use; everything else is optional." : "Everything that can be connected is connected."),
      h("p", { class: "muted" }, `You can talk to your agent, give it tasks in your repositories, and read, answer, review and merge your pull requests on GitHub or GitLab; reading your tracker and messages arrives version by version. Your tracker, team chat, mail and documents are connected inside ${AGENTS[s.setup?.engine]?.name || "Claude Code or Codex"}, with its own connectors: the System page says which, and how.`),
      h("div", { class: "row" }, h("a", { class: "button primary", href: "#/system" }, "Open the connections"), h("button", { onclick: toDemo }, "Look at the test data"))),
    section("What the app can do for you", list.map((c) => {
      const [glyph, cls, word] = STATE[look(c)] || STATE.later;
      const quiet = c.state === "optional";
      return h("article", { class: "row-item" },
        h("div", { class: "grow" }, h("p", { class: "title" }, c.name), h("p", { class: "muted" }, c.text)),
        h("div", { class: "actions" }, h("span", { class: "turn " + cls }, h("span", { class: "glyph", "aria-hidden": "true" }, glyph), " ", word),
          quiet && c.link ? h("a", { class: "quiet-link", href: c.link }, "Set up") : null));
    })));
}

const KEY_PLACE = { keychain: "in the system keychain", file: "in the file master.key in the data folder" };

export function ownSystem() {
  const s = state.snap, st = s.settings, setup = s.setup || { engines: [] };
  const check = () => act({ type: "integration.check" }, "Checked");

  // Every agent that is found works: the main one plans and writes, the other reviews it, and one that only
  // reads writes for people. The choice is which one is the main: the tracker, the chat and the rest are connected inside it.
  const main = setup.engines.find((e) => e.id === setup.engine);
  const part = (e) => !e.installed ? "" : e.id === setup.engine ? "plans and writes the code"
    : e.readsOnly ? "writes your messages for people and answers when you pick it; it changes no files"
    : main ? `reviews what ${main.name} writes` : "";
  const use = async (e) => {
    if (!(await act({ type: "setup.engine", id: e.id }))) return;
    notice(`${e.name} is the main agent now. Next, connect your tracker, chat and mail inside ${e.name}`, "info",
      { label: "Show how", run: () => document.getElementById("inside")?.scrollIntoView({ behavior: "smooth", block: "start" }) });
  };
  const agents = setup.engines.map((e) => h("article", { class: "row-item" },
    h("div", { class: "grow" }, h("p", { class: "title" }, e.name),
      h("p", { class: "muted" }, e.installed ? "Found on this machine" + (e.version ? ", version " + e.version : "") : "Not found on this machine"),
      // only the main agent has to be signed in: another one says so calmly, with a plain button
      e.installed && e.signed === "none" ? (setup.engine === e.id
        ? h("p", { class: "warn" }, h("span", { class: "state-missing" }, "! "), "Installed, but not signed in.")
        : h("p", { class: "muted" }, "Not signed in.")) : null,
      part(e) && e.signed !== "none" ? h("p", { class: "small" }, "It " + part(e) + ".") : null,
      e.installed && (e.signed === "none" || e.keySaved) ? signInBox(e.id, { quiet: setup.engine !== e.id }) : null,
      e.installed ? null : fold("help:" + e.id, "How to install it", () => agentHelp(e.id))),
    h("div", { class: "actions" }, setup.engine === e.id ? h("span", { class: "chip on" }, "Main agent")
      : !e.installed || e.readsOnly ? null : h("button", { onclick: () => use(e) }, "Make it the main one"))));

  // One row per code host. Its form opens with a button, so the page stays short; a token that ended asks at once.
  const codeHosts = s.accesses.filter(isCodeHost).map((a) => {
    const connected = a.status === "ok" || a.status === "expiring", asking = a.status === "expired" || state.open["connect:" + a.id];
    const disconnect = () => dialog(`Disconnect ${a.name}?`, h("p", {}, `The saved token is deleted from this machine. The token itself stays valid on ${a.name} until you delete it there.`),
      "Disconnect", () => act({ type: "integration.disconnect", id: a.id }, a.name + " is disconnected"));
    return h("article", { class: "row-item" },
      h("div", { class: "grow" }, h("p", { class: "title" }, a.name),
        h("p", { class: a.status === "expired" || a.status === "expiring" ? "warn" : "muted" }, a.note, a.status === "expiring" && a.expires ? " " + span(a.expires) + " left." : "",
          connected && a.address ? " At " + a.address.replace(/^https:\/\//, "") + "." : ""),
        asking ? tokenForm(a, () => { delete state.open["connect:" + a.id]; }) : null),
      // connected, the two buttons stand side by side, the same height; Disconnect is the quieter one
      h("div", { class: "actions" + (connected && !asking ? " pair" : "") }, asking ? null : h("button", { onclick: () => { state.open["connect:" + a.id] = true; changed(); } }, connected ? "Change the token" : "Connect " + a.name),
        connected ? h("button", { class: "subtle", onclick: disconnect }, "Disconnect") : null));
  });

  const agentName = AGENTS[setup.engine]?.name || "your agent";

  const changing = can("app");
  if (changing) followConversation("app");
  return h("div", {},
    h("header", { class: "page-head" }, h("h1", {}, "System")),
    changing ? box("Change this app", chat("app", (text) => ({ type: "ask", scope: "app", page: "System", text }), { last: 12, placeholder: "What should be different in this app?",
      welcome: "Say what should look or work differently. The assistant edits the app's code, runs its tests and saves the change on this machine. It never publishes anything." }),
    { pad: true, note: chatTools("app") }) : null,
    section("Agents", agents, h("div", { class: "row" }, h("button", { onclick: check }, "Check again"))),
    section("Code hosts", codeHosts),
    h("div", { id: "inside" }, section("Connect your tools inside " + agentName,
      h("p", {}, `The app reads your tracker, team chat, mail, calendar and documents through ${agentName}'s own connectors. They are connected in ${agentName}, not here: what is not connected there is not read.`),
      fold("inside", "What to connect, and how", () => connectionsList(setup.engine)))),
    s.knowledge ? section("What the assistant knows about your work", knowledge()) : null,
    s.learned ? section("What the assistant learned from your repositories", learned()) : null,
    can("assistant") ? section("The assistant",
      answerStyle(st),
      setup.models?.length ? setting("Which model does what", "The strongest model thinks, the balanced one builds, the small one does the simple work. What you pick next to a message wins.",
        h("ul", { class: "plain small model-uses" }, setup.models.map((m) => h("li", {}, m.what + ": ", h("strong", {}, m.model))))) : null,
      setting("Shorter conversations", "When a chat with the assistant grows long, it continues from a short summary: answers stay quick and cost fewer tokens. What you see in the chat stays.",
        h("input", { type: "checkbox", class: "toggle", checked: !st.schedule?.noCleanup, "aria-label": "Shorter conversations", onchange: (e) => act({ type: "settings.update", settings: { cleanup: e.target.checked } }) }))) : null,
    section("What the app reads",
      h("p", {}, "Only the repositories and the tracker's projects you work on are read; pick them from searchable lists. Your tracker, how often it is read, your sources of errors and the quiet hours are chosen in Settings."),
      h("div", { class: "row" }, h("a", { class: "button", href: "#/pick" }, "Pick what you work on"), h("a", { class: "button", href: "#/settings" }, "Open Settings"))),
    section("Server",
      h("p", { class: "line-item" }, state.offline ? "Not reachable" : "Running", h("span", { class: "muted" }, ` · ${s.server.freeDiskGb} GB free`)),
      h("p", { class: "line-item" }, "Saved sign-ins are encrypted. ", h("span", { class: "muted" }, "Their key is kept " + (KEY_PLACE[setup.keyPlace] || "on this machine") + "."))),
    h("div", { class: "phone-only" }, section("Settings", setting("Theme", "Light, dark, or whatever the device uses.", themeSwitch()))),
    section("This browser", h("div", { class: "row" }, h("button", { onclick: signOut }, "Sign out"), h("button", { onclick: toDemo }, "Look at the test data"))));
}
