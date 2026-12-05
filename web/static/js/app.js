// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The application frame: navigation, the live line, banners, and the router.
import { h, ago, span, icon, flash } from "./dom.js";
import { state, onChange, start, refresh, prefs, STALE_AFTER, unwatchAll, changed, needsLogin, notice, act, followConversation, isOwn, applyCode } from "./store.js";
import { home, pulls, projects, project, note, assistant, assistantNotes, errors, accessButton } from "./pages.js";
import { taskPage, taskChatPage, changesPage, reviewPage } from "./work.js";
import { logo, themeSwitch, chat, chatTools, radios, newDrawing } from "./parts.js";
import { flowScreen, loginScreen, firstFlow, openTour, openOwnData, isCodeHost } from "./setup.js";
import { shown, can, ownHome } from "./own.js";
import { searchButton, listenForPalette } from "./palette.js";
import { settingsPage, needsMark } from "./settings.js";
import { redirectOf, settingsHref } from "./routes.js";

const root = document.getElementById("app");
const PHONE = 760;

function route() {
  const [path, qs] = (location.hash.replace(/^#\/?/, "") || "").split("?");
  const parts = path.split("/").filter(Boolean).map(decodeURIComponent);
  return { parts, query: Object.fromEntries(new URLSearchParams(qs || "")) };
}

// The section each address belongs to. Changes are a task's local branch or a pull request read from the code host: either opens them.
const SECTION_OF = { prs: ["prs"], changes: ["projects", "prs"], review: ["prs"], projects: ["projects"], project: ["projects"], note: ["projects"], task: ["projects"], assistant: ["assistant"], errors: ["errors"] };

function page(r) {
  const [a, b, c] = r.parts;
  if (a === "settings") return ["settings", settingsPage(b, r.query.at)];
  if (isOwn()) {
    // one's own data: only the sections that can be read are open; what the assistant knows is the owner's from the start
    const s = state.snap;
    if (a === "assistant" && !shown("assistant") && (s.knowledge || s.learned)) return ["assistant", assistantNotes(r.query.at)];
    if (!a || !(SECTION_OF[a] || [a]).some(shown)) return ["home", ownHome()];
  }
  switch (a) {
    case undefined: return ["home", home()];
    case "prs": return ["prs", pulls()];
    case "projects": return ["projects", projects(b === "all")];
    case "project": return ["projects", project(b)];
    case "note": return ["projects", note(b, c)];
    case "task": return ["projects", c === "chat" ? taskChatPage(b) : taskPage(b)];
    case "changes": return ["prs", changesPage(b, r.query)];
    case "review": return ["prs", reviewPage(b)];
    case "assistant": return ["assistant", assistant(r.query.at)];
    case "errors": return ["errors", errors()];
    default: return ["", h("p", { class: "empty" }, "There is no such page. ", h("a", { href: "#/" }, "Go to the start."))];
  }
}

// Pages that are reached from another page get a way back.
const DEEP = new Set(["task", "changes", "review", "note"]);

function backButton() {
  return h("button", { class: "quiet back", onclick: () => { if (history.length > 1) history.back(); else location.hash = "#/"; } }, "← Back");
}

function liveLine() {
  const s = state.snap, live = s.derived.live;
  if (!shown("assistant")) return h("div", { class: "live" }, state.offline ? h("span", { class: "live-line" }, h("span", { class: "dot off", "aria-hidden": "true" }), "No connection to the server") : null);
  if (!state.offline && live.state !== "working") return h("div", { class: "live" }); // an idle assistant needs no line
  const text = state.offline ? "No connection to the server"
    : live.state === "paused" ? "The assistant is paused"
      : live.state === "free" ? "The assistant is free"
        : `${live.text} · ${span(live.since)}` + (live.count > 1 ? ` · ${live.count} agents running` : "");
  const open = state.open.live;
  return h("div", { class: "live" + (state.offline ? " off" : "") },
    h("button", { class: "live-line", "aria-expanded": String(!!open), onclick: () => { state.open.live = !open; changed(); } },
      h("span", { class: "dot " + (state.offline ? "off" : live.state), "aria-hidden": "true" }), text),
    open ? h("div", { class: "live-list" }, !s.assistant.agents.length ? h("p", { class: "muted" }, "Nothing is running.")
      : s.assistant.agents.map((g) => h("a", { href: g.task ? `#/task/${g.task}/chat` : g.id === "general" ? "#/assistant" : settingsHref("connections", "agents"), onclick: () => { state.open.live = false; } },
        g.task ? g.task + " · " : "", g.text, h("span", { class: "muted" }, " · " + span(g.since))))) : null);
}

function freshness(phone) {
  const at = new Date(state.snap.fetchedAt).getTime();
  const stale = Date.now() - at > STALE_AFTER;
  if (phone && !stale) return null;
  return h("p", { class: "fresh" + (stale ? " stale" : "") }, stale ? "This data is old: updated " : "Updated ", ago(state.snap.fetchedAt), " ",
    stale ? h("button", { onclick: refresh }, "Refresh now") : null);
}

// Always in the corner while the test data is shown: what it is, and the two things to do with it.
function testInfo() {
  return h("div", { class: "info" },
    h("button", { class: "info-button", "aria-label": "About the test data" }, "!"),
    h("div", { class: "info-pop" },
      h("p", {}, h("strong", {}, "Test data")),
      h("p", { class: "muted" }, "Everything you see is invented. Nothing leaves this machine."),
      h("div", { class: "row" },
        h("button", { onclick: () => act({ type: "demo.reset" }, "The test data is back to its start") }, "Reset the test data"),
        h("button", { onclick: openTour }, "Show the tour again"))));
}

// While the test data is shown and one's own is set up: the way back, always in sight.
const backToOwn = () => (state.session?.canConnect && state.session?.passphraseSet
  ? h("button", { class: "back-own", onclick: openOwnData }, "Back to my data") : null);
const testCorner = () => [backToOwn(), testInfo()];

const PAGE_NAME = { home: "Home", prs: "My pull requests", projects: "Projects", errors: "Errors", settings: "Settings" };

// The assistant is one click away on every page that has no chat of its own.
// Only the page's name goes along with a question, never what is on the page.
// The panel is moved by its head and stretched by its corner; this device remembers where it was put.
const ASK_START = { right: 20, bottom: 20, w: 400, h: 520 }, ASK_MIN = { w: 320, h: 360 };
let askMoving = null;

function placeAsk(el, b) {
  const w = Math.min(Math.max(b.w, ASK_MIN.w), window.innerWidth - 16), ht = Math.min(Math.max(b.h, ASK_MIN.h), window.innerHeight - 16);
  const right = Math.min(Math.max(b.right, 8), window.innerWidth - w - 8), bottom = Math.min(Math.max(b.bottom, 8), window.innerHeight - ht - 8);
  Object.assign(el.style, { width: w + "px", height: ht + "px", right: right + "px", bottom: bottom + "px" });
  return { right, bottom, w, h: ht };
}

function grabAsk(e, sizing) {
  if (e.button !== 0 || (!sizing && e.target.closest("button"))) return;
  e.preventDefault();
  const from = askMoving || prefs.get("askBox", ASK_START), x = e.clientX, y = e.clientY;
  const move = (m) => {
    const dx = m.clientX - x, dy = m.clientY - y;
    const to = sizing ? { ...from, w: from.w - dx, h: from.h - dy } : { ...from, right: from.right - dx, bottom: from.bottom - dy };
    const el = document.querySelector(".ask-panel");
    if (el) askMoving = placeAsk(el, to);
  };
  const drop = () => {
    document.removeEventListener("pointermove", move);
    document.removeEventListener("pointerup", drop);
    const kept = askMoving;
    askMoving = null;
    if (kept) prefs.set("askBox", kept);
  };
  document.addEventListener("pointermove", move);
  document.addEventListener("pointerup", drop);
}

function askPanel(current, r, phone) {
  if (!shown("assistant") || current === "assistant" || r.parts[0] === "task") return null;
  if (!prefs.get("askOpen", false)) return h("button", { class: "ask-button", title: "Ask the assistant", onclick: () => prefs.set("askOpen", true) }, icon("spark"), h("span", { class: "label" }, "Ask"));
  const changing = can("app"); // with one's own data only when the app knows where its code is
  const scope = changing && prefs.get("askScope", "general") === "app" ? "app" : "general"; // a question about the work, or a change to the app itself
  followConversation(scope);
  const el = h("aside", { class: "ask-panel", "aria-label": "Ask the assistant" },
    phone ? null : h("span", { class: "ask-size", title: "Drag to stretch", onpointerdown: (e) => grabAsk(e, true) }),
    h("div", { class: "row between ask-head", title: phone ? null : "Drag to move", onpointerdown: phone ? null : (e) => grabAsk(e, false) },
      changing ? radios("What to talk about", [["general", "Ask about work"], ["app", "Change this app"]], scope, (v) => prefs.set("askScope", v)) : h("strong", {}, "Ask the assistant"),
      h("span", { class: "row" }, chatTools(scope), h("button", { class: "quiet", onclick: () => prefs.set("askOpen", false) }, "Close"))),
    chat(scope, (text) => ({ type: "ask", scope, page: PAGE_NAME[current] || "Home", text }), { last: 8, placeholder: scope === "app" ? "What should be different in this app?" : "Ask about your work or about this app" }));
  if (!phone) placeAsk(el, askMoving || prefs.get("askBox", ASK_START));
  return el;
}

function nav(current, r, phone) {
  const s = state.snap;
  // the project the owner is in: its own page, or a task of it
  const [kind, id] = r.parts, inProject = kind === "project" ? id : kind === "task" ? s.tasks.find((t) => t.key === id)?.project : kind === "note" ? id : "";
  const fav = s.projects.filter((p) => s.settings.favourites.includes(p.id));
  const sub = !phone && (fav.some((p) => p.id === inProject) || (kind === "projects" && id === "all")); // a line under "Projects" carries the highlight
  const here = (on) => (on ? "page" : null);
  const item = (id, href, label, extra) => (shown(id) ? h("a", { href, class: "nav-item", "aria-current": here(current === id && !(id === "projects" && sub)) }, label, extra) : null);
  const count = s.derived.home.count ? h("span", { class: "count", "aria-label": s.derived.home.count + " waiting" }, s.derived.home.count) : null;
  if (phone) {
    // on a phone the sections are pictures: five words do not fit in one row
    const tab = (id, href, label, picture, extra) => (shown(id) ? h("a", { href, class: "nav-item", title: label, "aria-label": label, "aria-current": here(current === id) }, icon(picture), extra) : null);
    return h("nav", { class: "tabbar", "aria-label": "Sections" },
      tab("home", "#/", "Home", "home", count), tab("prs", "#/prs", "My pull requests", "pr"), tab("projects", "#/projects", "Projects", "projects"),
      tab("assistant", "#/assistant", "Assistant", "spark"), tab("settings", settingsHref("connections"), "Settings", "sliders", needsMark()));
  }
  return h("nav", { class: "rail", "aria-label": "Sections" },
    logo(s.app.name),
    item("home", "#/", "Home", count), item("prs", "#/prs", "My pull requests"), item("projects", "#/projects", "Projects"),
    !shown("projects") ? null : h("div", { class: "sub" }, fav.map((p) => h("a", { href: "#/project/" + p.id, class: "nav-item", "aria-current": here(p.id === inProject) }, p.name)),
      h("a", { href: "#/projects/all", class: "nav-item muted", "aria-current": here(kind === "projects" && id === "all") }, "All projects")),
    item("assistant", "#/assistant", "Assistant"), item("errors", "#/errors", "Errors"), item("settings", settingsHref("connections"), "Settings", needsMark()),
    h("div", { class: "rail-foot" }, searchButton(), h("div", { class: "rail-row" }, themeSwitch())));
}

// Where a sign-in that ended is made again: a code host's token, or the agent's sign-in.
const fixOf = (a) => settingsHref("connections", !isOwn() || isCodeHost(a) ? "hosts" : "agents");

function banners(current) {
  const s = state.snap, out = [];
  if (state.offline) out.push(h("div", { class: "banner warn", role: "status" }, "Offline · last saved data"));
  const expired = s.accesses.filter((a) => a.status === "expired");
  if (isOwn() && s.app.apply) out.push(applyLine(s.app.apply));
  // one's own data: Home's one line says what needs the owner, a sign-in that ended among it
  if (!isOwn() && expired.length && current === "home")
    out.push(h("div", { class: "banner warn" }, h("span", {}, expired.length === 1 ? `${expired[0].name}: sign-in ended` : "Sign-ins ended"), " ",
      expired.map((a) => (a.signIn === "app" ? accessButton(a) : h("a", { class: "button", href: fixOf(a), "aria-label": "Fix " + a.name }, "Fix " + a.name)))));
  return out;
}

// One line when the assistant changed the app's own code: the owner applies it.
const FAILED = { build: "it did not build", vet: "the checks failed", tests: "the tests failed" };
function applyLine(a) {
  const press = (label, what) => h("button", { class: "button", onclick: () => applyCode(what) }, label);
  const [text, ...buttons] =
    a.state === "applying" ? ["Applying the app's code…"]
      : a.state === "failed" ? [`Not applied: ${FAILED[a.step] || "it failed"}`, press("Apply", "apply"), press("Dismiss", "dismiss")]
        : a.state === "rolledBack" ? ["The new code did not start · rolled back", press("OK", "dismiss")]
          : ["The app's code changed", press("Apply", "apply")];
  return h("div", { class: "banner with-action", role: "status" }, h("span", { class: "grow" }, text), ...buttons);
}

let lastHash = null;

const notices = () => h("div", { class: "notices", role: "status", "aria-live": "polite" }, state.notices.map((n) => h("p", { class: "notice " + n.kind }, n.text,
  n.button ? h("button", { class: "notice-button", onclick: () => { state.notices = state.notices.filter((x) => x !== n); n.button.run(); } }, n.button.label) : null)));

/** Redraw a screen that has fields, keeping what is focused. */
function screen(body) {
  const active = document.activeElement?.dataset?.key;
  root.replaceChildren(body, notices());
  const el = active && document.querySelector(`[data-key="${CSS.escape(active)}"]`);
  if (el) el.focus({ preventScroll: true }); else if (lastScreen !== body.dataset.screen) document.querySelector("[autofocus]")?.focus({ preventScroll: true });
  lastScreen = body.dataset.screen;
  lastHash = null;
  document.title = "Slackoff";
}

let lastScreen = "";
let focusNext = null; // a message box to put the caret into after the next redraw

function render() {
  if (!state.loaded) return;
  newDrawing();
  const se = state.session;
  if (se && !state.flow && !se.onboarded && !needsLogin()) state.flow = firstFlow();
  if (state.flow) {
    const key = state.flow.step + ":" + (state.flow.scene ?? "");
    // A picture of the tour plays once: data arriving in the background must not start it again.
    if (state.flow.step === "tour" && key === lastScreen && document.querySelector(".tour")) return;
    const el = flowScreen(); el.dataset.screen = key; screen(el); return;
  }
  if (needsLogin()) { const el = loginScreen(); el.dataset.screen = "login"; screen(el); return; }
  lastScreen = "";
  if (!state.snap) {
    root.replaceChildren(h("main", { class: "main" }, h("div", { class: "banner warn" }, "The server cannot be reached and nothing was saved on this device yet."),
      h("p", { class: "empty" }, "Nothing to show."), h("button", { onclick: refresh }, "Try again")));
    return;
  }
  const phone = window.innerWidth <= PHONE;
  // an old address (the System page, the picker, Settings without a tab) is replaced by its tab, so Back does not return to it
  const old = redirectOf(location.hash);
  if (old) history.replaceState(history.state, "", old);
  const r = route(), navigated = location.hash !== lastHash;
  if (navigated) { state.open = {}; state.watching = null; state.scrolled = null; unwatchAll(); }

  // keep what the owner is typing, and where they are, across a redraw
  const active = document.activeElement?.dataset?.key, sel = active ? [document.activeElement.selectionStart, document.activeElement.selectionEnd] : null;
  const scroll = window.scrollY;
  const sticky = [...document.querySelectorAll("[data-stick]")].map((el) => [el.dataset.stick, el.scrollHeight - el.scrollTop - el.clientHeight < 40]);

  const [current, body] = page(r);
  root.replaceChildren(...[
    h("div", { class: phone ? "frame phone" : "frame" },
      phone ? null : nav(current, r, false),
      h("div", { class: "main-wrap" },
        h("div", { class: "topline" }, phone ? h("div", { class: "row between phone-head" }, logo(state.snap.app.name), h("span", { class: "row" }, searchButton(), isOwn() ? null : testCorner())) : null, liveLine(),
          phone ? freshness(true) : h("div", { class: "top-side" }, freshness(false), isOwn() ? null : testCorner())),
        banners(current),
        h("main", { class: "main", id: "main" }, DEEP.has(r.parts[0]) ? backButton() : null, body)),
      phone ? nav(current, r, true) : null),
    askPanel(current, r, phone),
    notices()].filter(Boolean)); // no panel on some pages, and nothing must be drawn for it

  if (active) {
    const el = document.querySelector(`[data-key="${CSS.escape(active)}"]`);
    if (el) { el.focus({ preventScroll: true }); try { el.setSelectionRange(sel[0], sel[1]); } catch { /* selects have no caret */ } }
  } else if (!navigated) {
    document.querySelector("[autofocus]")?.focus({ preventScroll: true });
  }
  if (focusNext) {
    const el = document.querySelector(`[data-key="${CSS.escape(focusNext)}"]`);
    focusNext = null;
    if (el) { el.focus({ preventScroll: true }); el.setSelectionRange(el.value.length, el.value.length); }
  }
  for (const el of document.querySelectorAll("[data-stick]")) {
    const was = sticky.find(([k]) => k === el.dataset.stick);
    if (!was || was[1]) el.scrollTop = el.scrollHeight; // chats stay at their newest message
  }
  window.scrollTo(0, navigated ? 0 : scroll);
  // a link that names an item (a "Fix" on Home, a banner) lands on it, which fades in once: a redraw does not show it again
  const lit = navigated && r.query.at && document.querySelector(`[data-at="${CSS.escape(r.query.at)}"]`);
  if (lit) { lit.scrollIntoView({ block: "start" }); flash(lit); }
  lastHash = location.hash;
  document.title = s_title(current);
}

function s_title(current) {
  const n = state.snap.derived.home.count;
  return (n ? `(${n}) ` : "") + state.snap.app.name;
}

// Fresh data must not wipe out a text selection: such a redraw waits until the selection is gone.
const selecting = () => { const s = document.getSelection(); return !!s && !s.isCollapsed && root.contains(s.anchorNode); };
let queued = false, held = false;
onChange((quiet) => {
  if (quiet && selecting()) { held = true; return; }
  held = false;
  if (queued) return;
  queued = true;
  requestAnimationFrame(() => { queued = false; render(); });
});

// Select any text on a page and ask about it: the selection lands in the message box as a quote.
const askAbout = h("button", { class: "ask-about", hidden: true, onpointerdown: (e) => e.preventDefault(), onclick: quoteSelection }, icon("spark"), "Ask about this");
document.body.append(askAbout);

function offerAskAbout() {
  const s = document.getSelection(), text = s && !s.isCollapsed ? s.toString().trim() : "";
  if (!text || state.flow || !state.snap || window.innerWidth <= PHONE || !shown("assistant") || !document.getElementById("main")?.contains(s.anchorNode)) { askAbout.hidden = true; return; }
  const at = s.getRangeAt(0).getBoundingClientRect();
  askAbout.hidden = false;
  Object.assign(askAbout.style, { left: Math.max(8, Math.min(at.right - 60, window.innerWidth - 170)) + "px", top: Math.min(at.bottom + 6, window.innerHeight - 44) + "px" });
}

function quoteSelection() {
  const text = document.getSelection().toString().trim().slice(0, 1500), r = route();
  // a task and the Assistant page have their own chat; everywhere else the Ask panel opens
  const conv = r.parts[0] === "task" ? "task:" + r.parts[1] : r.parts[0] === "assistant" || prefs.get("askScope", "general") !== "app" || !can("app") ? "general" : "app";
  const key = "chat:" + conv;
  state.drafts[key] = text.split(/\n+/).map((line) => "> " + line).join("\n") + "\n\n" + (state.drafts[key] || "");
  focusNext = key;
  document.getSelection().removeAllRanges();
  askAbout.hidden = true;
  if (r.parts[0] === "assistant") changed(); // its chat is already on the page
  else prefs.set(r.parts[0] === "task" ? "chatOpen" : "askOpen", true);
}
document.addEventListener("pointerup", () => setTimeout(offerAskAbout));
document.addEventListener("selectionchange", () => {
  if (selecting()) return;
  askAbout.hidden = true;
  if (held) changed();
});
window.addEventListener("scroll", () => { if (!askAbout.hidden) offerAskAbout(); }, { passive: true });
window.addEventListener("hashchange", render);
window.addEventListener("resize", () => { const phone = window.innerWidth <= PHONE; if (phone !== state.phone) { state.phone = phone; render(); } });
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape" || !(state.open.live || state.open.popup)) return;
  state.open.live = false; state.open.popup = null; changed();
});
// A pop-up closes when something outside it is activated.
document.addEventListener("click", (e) => {
  if (state.open.popup && !e.target.closest?.("[data-popup]")) { state.open.popup = null; changed(); }
});
// The test data points at invented pages; say so instead of opening an empty tab.
document.addEventListener("click", (e) => {
  const a = e.target.closest?.("a[href^='https://']");
  if (!a || !new URL(a.href).hostname.endsWith(".example.test")) return;
  e.preventDefault();
  notice("This link belongs to the test data. With your own accounts it opens the real page.");
});
listenForPalette();
start();
