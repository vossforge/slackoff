// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// State, the connection to the server, and what is remembered per device.
import { h } from "./dom.js";

export const STALE_AFTER = 15 * 60 * 1000;
const NOTICE_FOR = 5000;
const STALE_REPLY = 60 * 1000; // a snapshot this much behind the one on screen is a late reply, not news

export const state = {
  snap: null,
  offline: false,
  loaded: false,
  notices: [],
  extras: {},   // task key -> { ticket, conversation }
  diffs: {},    // id -> files | "loading" | "failed"
  convs: {},    // scope -> conversation
  notes: {},    // "project/note" -> note | "failed"
  chats: {},    // chat message id -> the messages around it, as last read; only in memory
  team: null,   // the team lead's view as last read, or { failed }
  drafts: {},   // input key -> text being typed
  open: {},     // what is unfolded or opened on the current page
  pending: [],  // messages sent but not yet read back
  session: null, // { mode, onboarded, canConnect, passphraseSet, signedIn }, as the server says
  flow: null,    // the tour and the set-up of one's own data, while it is on screen
};

let rerender = () => {};
export function onChange(f) { rerender = f; }
/** Quiet: nothing the owner did, only fresh data; such a redraw may wait for a text selection to end. */
export function changed(quiet = false) { rerender(quiet); }

// --- remembered per device ---

export const prefs = {
  get(key, fallback) {
    try {
      const v = localStorage.getItem("pref:" + key);
      return v === null ? fallback : JSON.parse(v);
    } catch { return fallback; }
  },
  set(key, value) {
    try { localStorage.setItem("pref:" + key, JSON.stringify(value)); } catch { /* private window */ }
    changed();
  },
};

/** Only the invented data is kept on the device; one's own is never saved in the browser. */
function remember(snap) {
  if (snap.app?.mode !== "demo") return;
  try { localStorage.setItem("snapshot", JSON.stringify(snap)); } catch { /* full or blocked */ }
}

function recall() {
  if (state.session && state.session.mode !== "demo") return null;
  try { return JSON.parse(localStorage.getItem("snapshot")); } catch { return null; }
}

// --- notices ---

export function notice(text, kind = "info", button = null) { // button = { label, run }: one way back, e.g. Undo
  const sheet = kind === "error" ? document.querySelector("dialog.sheet[open]") : null;
  if (sheet) { // an open dialog covers the notices: the refusal is said inside it, where the owner looks
    const said = sheet.querySelector(".said") || h("p", { class: "said warn", role: "alert" });
    said.textContent = text;
    sheet.querySelector(":scope > .row.end").before(said);
    return;
  }
  const n = { text, kind, button, id: Math.random() };
  state.notices.push(n);
  changed();
  setTimeout(() => {
    state.notices = state.notices.filter((x) => x !== n);
    changed();
  }, NOTICE_FOR);
}

// --- reading ---

/** A reply that was on its way while a newer snapshot arrived must not put the old picture back. */
function older(snap) {
  const [shown, shownRest] = moment(state.snap?.fetchedAt), [got, gotRest] = moment(snap?.fetchedAt);
  const behind = shown - got;
  return state.snap?.app?.mode === snap?.app?.mode && (behind > 0 || (behind === 0 && shownRest > gotRest)) && behind < STALE_REPLY;
}

/** A moment as milliseconds and what is left of it in nanoseconds: two snapshots can be less than a millisecond apart. */
function moment(text) {
  const fraction = /\.(\d+)/.exec(text || "")?.[1] || "";
  return [Date.parse(text), Number((fraction + "000000000").slice(3, 9))];
}

// A page opened before the app was updated still runs the old script. It
// takes the new one by itself, and waits while something is being typed.
let version = null, behind = false;

function renew(snap) {
  const now = snap.app?.version;
  if (now && version && now !== version && !behind) {
    behind = true;
    if (typing()) notice("The app was updated. This page reloads when you are done typing.", "info", { label: "Reload now", run: () => location.reload() });
  }
  version = now || version;
  if (behind && !typing()) location.reload();
}

function typing() {
  return Object.values(state.drafts).some((text) => typeof text === "string" && text.trim()) || !!document.querySelector("dialog[open]");
}

function setSnapshot(snap, quiet = false) {
  if (older(snap)) return;
  renew(snap);
  state.snap = snap;
  if (state.session && snap.app?.mode) state.session.mode = snap.app.mode;
  state.offline = false;
  state.loaded = true;
  lastHeard = Date.now();
  remember(snap);
  applyTheme();
  settlePending();
  rereadWatched();
  changed(quiet);
}

export function applyTheme() {
  const theme = state.snap?.settings?.theme || "system";
  if (theme === "system") delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = theme;
}

async function getJSON(path) {
  const res = await fetch(path, { headers: { Accept: "application/json" } });
  const body = await res.json().catch(() => ({}));
  if (res.status === 401 && body.error === "login_needed") signedOut();
  if (!res.ok) throw new Error(body.message || "The server did not answer");
  return body;
}

async function post(path, body) {
  const res = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json" },
    body: JSON.stringify(body || {}),
  });
  return [res, await res.json().catch(() => ({}))];
}

// --- the login ---

/** One's own data is on the server and this browser has no login for it. */
/** One's own data, not the test data: only what the app really read is shown. */
export const isOwn = () => state.snap?.app?.mode === "real";
export const needsLogin = () => !!state.session && state.session.mode === "real" && !state.session.signedIn;

export async function loadSession() {
  try {
    const res = await fetch("api/session", { headers: { Accept: "application/json" } });
    if (!res.ok) return false;
    state.session = await res.json();
    return true;
  } catch { return false; }
}

/** The browser lost its login: nothing of one's own data stays on screen. */
function signedOut() {
  if (state.session) state.session.signedIn = false;
  if (!needsLogin()) return;
  if (stream) { stream.close(); stream = null; }
  unwatchAll();
  state.snap = null;
  state.extras = {}; state.convs = {}; state.diffs = {}; state.notes = {};
  changed();
}

/** Choose the passphrase (the first time) or sign in with it. Resolves to "" or to what went wrong. */
export async function signIn(passphrase, first) {
  try {
    const [res, body] = await post(first ? "api/setup" : "api/login", { passphrase });
    if (!res.ok) { await loadSession(); changed(); return body.message || "The server refused this"; }
    await loadSession();
    return "";
  } catch { return "No connection to the server"; }
}

export async function signOut() {
  try { await post("api/logout"); } catch { /* the session check below decides */ }
  await loadSession();
  if (needsLogin()) signedOut(); else changed();
}

/** Read everything again and reopen the stream, after the login or the mode changed. */
export async function enter() {
  await loadSession();
  if (needsLogin()) { signedOut(); return; }
  await refresh();
  connect();
}

export async function refresh() {
  try {
    setSnapshot(await getJSON("api/snapshot"));
  } catch {
    if (needsLogin()) { state.loaded = true; changed(); return; }
    state.offline = true;
    state.loaded = true;
    if (!state.snap) state.snap = recall();
    applyTheme();
    changed();
  }
}

let stream = null, retryIn = 5000, lastHeard = 0;

function connect() {
  if (stream) stream.close();
  stream = new EventSource("api/events");
  stream.addEventListener("snapshot", (e) => {
    retryIn = 5000;
    try { setSnapshot(JSON.parse(e.data), true); } catch { /* a broken frame is skipped */ }
  });
  const mine = stream;
  stream.onerror = async () => {
    if (mine !== stream) return;
    if (mine.readyState !== EventSource.CLOSED) { state.offline = true; changed(); return; } // the browser retries by itself
    // closed for good: either the login is needed now, or the server is away
    const reached = await loadSession();
    if (mine !== stream) return;
    if (reached && needsLogin()) { signedOut(); return; }
    state.offline = true;
    changed();
    // reconnect after 5 seconds, doubling to a minute
    setTimeout(() => { if (mine === stream) connect(); }, retryIn);
    retryIn = Math.min(retryIn * 2, 60000);
  };
}

export async function start() {
  await loadSession();
  if (needsLogin()) { state.loaded = true; changed(); } else { await refresh(); connect(); }
  // if nothing arrived for a minute, ask for the snapshot
  setInterval(() => { if (Date.now() - lastHeard > 60000 && !needsLogin()) refresh(); }, 60000);
  setInterval(changed, 30000); // keeps "5 min ago" honest
}

// --- acting ---

/** Send one action. Resolves to true on success; a refusal is always announced. With limit (ms), an answer that takes longer is given up and said so. */
export function act(action, done, limit = 0) {
  return sent("api/action", { "Content-Type": "application/json" }, JSON.stringify(action), done, limit);
}

/** Apply the assistant's change to the app's own code ("apply"), or forget a failed try ("dismiss"). */
export function applyCode(what) {
  return sent("api/apply", { "Content-Type": "application/json" }, JSON.stringify({ do: what }));
}

/** Give the assistant one file to know: a zip of notes, or a text file. Its name travels in a header, so it is in no address. */
export function giveFile(file) {
  const max = state.snap?.knowledge?.maxUpload;
  if (max && file.size > max) {
    notice(`This file is larger than ${Math.round(max / (1 << 20))} MB`, "error");
    return Promise.resolve(false);
  }
  return sent("api/knowledge", { "Content-Type": "application/octet-stream", "X-File-Name": encodeURIComponent(file.name).slice(0, 200) }, file, "The assistant can search it now");
}

/** Post something the owner did and take the new snapshot from the answer. */
async function sent(path, headers, body, done, limit = 0) {
  const stop = limit ? new AbortController() : null;
  const timer = stop ? setTimeout(() => stop.abort(), limit) : 0;
  try {
    const res = await fetch(path, { method: "POST", headers: { ...headers, Accept: "application/json" }, body, signal: stop?.signal });
    const answer = await res.json().catch(() => ({}));
    if (res.status === 401 && answer.error === "login_needed") {
      if (state.session) state.session.signedIn = false;
      signedOut();
      notice("Sign in first", "error");
      return false;
    }
    if (!res.ok) {
      notice(answer.message || "The server refused this", "error");
      return false;
    }
    if (typeof answer.open === "string" && answer.open.startsWith("https://")) window.open(answer.open, "_blank", "noopener");
    setSnapshot(answer.snapshot);
    if (done) notice(done);
    return true;
  } catch {
    if (stop?.signal.aborted) {
      notice("The server did not answer in time. It may still finish: reload the page in a moment, and if this keeps happening, restart the app", "error");
      return false;
    }
    state.offline = true;
    notice("No connection to the server; nothing was changed", "error");
    return false;
  } finally {
    clearTimeout(timer);
  }
}

// --- on-demand reads ---

const timers = {}, ticks = {};

/** Read something on demand now and again every `every()` ms while `key` is watched. */
function watch(key, load, every) {
  clearTimeout(timers[key]);
  const tick = async () => {
    clearTimeout(timers[key]);
    await load().catch(() => {}); // a failed read keeps the previous data silently
    if (ticks[key] !== tick) return; // no longer watched
    changed(true);
    clearTimeout(timers[key]);
    timers[key] = setTimeout(tick, every());
  };
  ticks[key] = tick;
  tick();
}

export function unwatchAll() {
  for (const k of Object.keys(timers)) { clearTimeout(timers[k]); delete timers[k]; }
  for (const k of Object.keys(ticks)) delete ticks[k];
}

/** A new snapshot means something happened: read what is on screen again at once. */
function rereadWatched() {
  for (const tick of Object.values(ticks)) tick();
  for (const id of Object.keys(state.diffs)) rereadDiff(id);
}

/** A branch that got a new commit shows it: the old changes stay on screen until the new ones are read. */
async function rereadDiff(id) {
  const tip = tipOf(id);
  if (!tip || tip === diffTips[id] || !Array.isArray(state.diffs[id])) return;
  diffTips[id] = tip;
  try {
    state.diffs[id] = (await getJSON("api/diff?id=" + encodeURIComponent(id))).files;
    changed(true);
  } catch { delete diffTips[id]; /* the next snapshot tries again */ }
}

/** Read the code of a pull request as its latest commit holds it: one file, where a name is used, or with neither the list of files. */
export function loadCode(id, { file, word } = {}) {
  return getJSON("api/code?id=" + encodeURIComponent(id) + (file ? "&file=" + encodeURIComponent(file) : word ? "&word=" + encodeURIComponent(word) : ""));
}

/** Read a task's ticket and conversation now, without waiting for the next look. */
export async function loadExtras(key) {
  try {
    state.extras[key] = await getJSON("api/task?key=" + encodeURIComponent(key));
  } catch (e) {
    if (!state.extras[key] || state.extras[key].failed) state.extras[key] = { failed: true, ticket: null, conversation: null }; // what was read before stays
    throw e;
  }
}

export function watchTask(key) {
  watch("task:" + key, () => loadExtras(key), () => (state.extras[key]?.conversation?.state === "working" ? 4000 : 30000));
}

export function watchConversation(scope, fast = 3000, slow = 20000) {
  watch("conv:" + scope, async () => {
    state.convs[scope] = await getJSON("api/conversation?scope=" + encodeURIComponent(scope));
  }, () => (state.convs[scope]?.state === "working" || state.convs[scope]?.background?.length ? fast : slow)); // work in the background reports here too
}

/** Keep a conversation up to date; asking again while it is watched changes nothing. */
export function followConversation(scope) {
  if (!ticks["conv:" + scope]) watchConversation(scope);
}

const tipOf = (id) => state.snap?.pullRequests?.find((p) => p.id === id)?.tip || state.snap?.reviewRequests?.find((r) => r.id === id)?.headCommit || "";
const diffTips = {}; // id -> the commit its changes were read at

export async function loadDiff(id) {
  if (state.diffs[id] && state.diffs[id] !== "failed") return;
  state.diffs[id] = "loading";
  try {
    diffTips[id] = tipOf(id);
    state.diffs[id] = (await getJSON("api/diff?id=" + encodeURIComponent(id))).files;
  } catch (e) {
    state.diffs[id] = "failed";
    notice("The changes could not be loaded: " + e.message, "error");
  }
  changed();
}

export async function loadNote(project, note) {
  const key = project + "/" + note;
  try {
    state.notes[key] = await getJSON(`api/note?project=${encodeURIComponent(project)}&note=${encodeURIComponent(note)}`);
  } catch {
    state.notes[key] = "failed";
  }
  changed();
}

/**
 * The messages around a waiting chat message, read when the owner opens it.
 * The server reads them from the chat in the background: ask again every two
 * seconds while it says it is reading. A failure is one short line.
 */
export async function loadChat(id, fresh = false) {
  if (state.chats[id]?.loading) return;
  state.chats[id] = { id, reading: true, loading: true, messages: [] };
  const url = "api/chat?id=" + encodeURIComponent(id);
  let got;
  try {
    got = await getJSON(url + (fresh ? "&fresh=1" : ""));
    for (let i = 0; got.reading && i < 120; i++) {
      await new Promise((r) => setTimeout(r, chatPoll));
      got = await getJSON(url);
    }
    if (got.reading) got = { id, error: "Reading took too long", messages: [] };
  } catch (e) {
    got = { id, error: e.message, messages: [] };
  }
  state.chats[id] = got;
  changed();
}
let chatPoll = 2000;
/** For the tests: how long to wait between two asks. */
export function setChatPoll(ms) { chatPoll = ms; }

/** Keep the team lead's view fresh while it is open: read now, then every five minutes. */
export function watchTeam() {
  if (ticks.team) return;
  watch("team", loadTeam, () => 5 * 60 * 1000);
}

/** Read the team lead's view again now, as after a change to who is shown. */
export async function loadTeam() {
  try {
    state.team = await getJSON("api/team");
  } catch (e) {
    state.team = { failed: e.message };
  }
}

// --- messages waiting to be read back ---

const PENDING_FOR = 15 * 60 * 1000;

try { state.pending = JSON.parse(sessionStorage.getItem("pending")) || []; } catch { /* none */ }

function savePending() {
  try { sessionStorage.setItem("pending", JSON.stringify(state.pending)); } catch { /* blocked */ }
}

/** Send a chat message: it shows at once and stays pending until read back. */
export async function send(conv, action) {
  const p = { conv, text: action.text, at: Date.now() };
  state.pending.push(p);
  savePending();
  changed();
  const ok = await act(action);
  if (!ok) {
    state.pending = state.pending.filter((x) => x !== p); // refused: removed at once
    savePending();
    changed();
  }
  return ok;
}

export function conversationOf(conv) {
  return conv.startsWith("task:") ? state.extras[conv.slice(5)]?.conversation : state.convs[conv];
}

function settlePending() {
  const now = Date.now();
  state.pending = state.pending.filter((p) => {
    if (now - p.at > PENDING_FOR) return false;
    const turns = conversationOf(p.conv)?.turns || [];
    const seen = turns.some((t) => t.role === "owner" && t.text === p.text && new Date(t.time).getTime() >= p.at - 60000);
    return !seen;
  });
  savePending();
}

export function pendingFor(conv) {
  settlePending();
  return state.pending.filter((p) => p.conv === conv);
}

// --- lookups ---

export const byId = (list, id, key = "id") => (list || []).find((x) => x[key] === id);
export const person = (id) => byId(state.snap.people, id)?.name || id;
export const task = (key) => byId(state.snap.tasks, key, "key");
export const pr = (id) => byId(state.snap.pullRequests, id);
export const prView = (id) => state.snap.derived.prs[id] || {};
export const taskView = (key) => state.snap.derived.tasks[key] || { actions: [] };

/**
 * Tasks newest first, everywhere they are listed: by when something last
 * happened to each (its latest, worked out by the server: rules/latest.go);
 * one with no time goes last, and tasks of one time go by key. The phones
 * sort the same way.
 */
export function newest(tasks) {
  const at = (t) => Date.parse(taskView(t.key).latest || "") || 0;
  return [...tasks].sort((a, b) => (at(b) - at(a)) || (a.key < b.key ? -1 : a.key > b.key ? 1 : 0));
}
export const prsOf = (key) => state.snap.pullRequests.filter((p) => p.task === key);

/** A modal sheet with Cancel and a yes; d.confirm is the yes, so a form in it can hold it off until it is filled in. */
export function dialog(title, body, confirmLabel, onConfirm, extra) {
  const yes = h("button", { class: "primary", onclick: async () => { if (!yes.disabled && (await onConfirm(d)) !== false) d.close(); } }, confirmLabel);
  const d = h("dialog", { class: "sheet", "aria-label": title },
    h("h2", {}, title), body,
    h("div", { class: "row end" },
      h("button", { onclick: () => d.close() }, "Cancel"),
      yes),
    extra);
  d.confirm = yes;
  d.addEventListener("click", (e) => { if (e.target === d) d.close(); }); // outside activation
  d.addEventListener("close", () => d.remove());
  document.body.append(d);
  d.showModal();
  return d;
}
