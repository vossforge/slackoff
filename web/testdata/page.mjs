// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A small stand-in for the page, enough to draw the whole app in node:
// importing this module sets it up; then import ../static/js/app.js.
// snapshot is one's own data with only the assistant connected and the app
// able to change itself; a test changes it, and answers more requests with
// serve(path, body) => answer or undefined.

class Text { constructor(t) { this.nodeType = 3; this.data = t; this.parentNode = null; } get textContent() { return this.data; } }
class El {
  constructor(tag) { this.tagName = tag.toUpperCase(); this.nodeType = 1; this.parentNode = null; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; this.style = { setProperty() {}, removeProperty() {} }; this.hidden = false; this.value = ""; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  removeEventListener(type, f) { this.on[type] = (this.on[type] || []).filter((g) => g !== f); }
  append(...cs) { for (const c of cs) { const n = typeof c === "string" ? new Text(c) : c; n.parentNode = this; this.children.push(n); } }
  replaceChildren(...cs) { for (const c of this.children) c.parentNode = null; this.children = []; this.append(...cs); }
  get textContent() { return this.children.map((c) => c.textContent).join(""); }
  get classList() {
    const names = () => this.className.split(/\s+/).filter(Boolean);
    return {
      add: (c) => { if (!names().includes(c)) this.className = [...names(), c].join(" "); },
      remove: (c) => { this.className = names().filter((n) => n !== c).join(" "); },
      contains: (c) => names().includes(c),
      toggle: (c, on) => { if (on ?? !names().includes(c)) this.classList.add(c); else this.classList.remove(c); },
    };
  }
  contains(n) { for (; n; n = n.parentNode) if (n === this) return true; return false; }
  closest(sel) { for (let n = this; n && n.nodeType === 1; n = n.parentNode) if (matches(n, sel)) return n; return null; }
  querySelectorAll(sel) { const out = []; const walk = (n) => { for (const c of n.children) if (c.nodeType === 1) { if (matches(c, sel)) out.push(c); walk(c); } }; walk(this); return out; }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  focus() { document.activeElement = this; }
  setSelectionRange() { throw new Error("a button has no caret"); }
  scrollIntoView() {}
  fire(type, extra = {}) {
    const e = { type, target: this, button: 0, preventDefault() { this.defaultPrevented = true; }, ...extra };
    for (let n = this; n; n = n.parentNode) { e.currentTarget = n; for (const f of n.on[type] || []) f(e); }
    for (const f of document.on[type] || []) f(e);
    return e;
  }
  // a mouse click: the browser focuses the button, then says so
  click() { this.fire("pointerdown"); this.focus(); this.fire("pointerup"); this.fire("click"); }
}
// enough of CSS selectors for the app: tag, .class, [attr] and [attr="value"], several in a row, a list with commas, descendants
// splits at a separator that is not inside quotes
const split = (s, sep) => s.match(new RegExp(`(?:"[^"]*"|[^"${sep}])+`, "g")) || [];
function matches(el, sel) {
  return split(sel, ",").some((s) => {
    const parts = split(s.trim(), "\\s");
    if (!one(el, parts.at(-1))) return false;
    let n = el.parentNode;
    for (let i = parts.length - 2; i >= 0; i--) {
      while (n && !(n.nodeType === 1 && one(n, parts[i]))) n = n.parentNode;
      if (!n) return false;
      n = n.parentNode;
    }
    return true;
  });
}
function one(el, s) {
  const re = /^([a-z]+)|\.([\w-]+)|\[([\w-]+)(?:(\^?=)"?([^"\]]*)"?)?\]/gi;
  for (const m of s.matchAll(re)) {
    if (m[1] && el.tagName !== m[1].toUpperCase()) return false;
    if (m[2] && !el.className.split(/\s+/).includes(m[2])) return false;
    if (m[3]) {
      const v = m[3].startsWith("data-") ? el.dataset[m[3].slice(5)] : el.getAttribute(m[3]);
      if (v == null || (m[4] === "=" && String(v) !== m[5]) || (m[4] === "^=" && !String(v).startsWith(m[5]))) return false;
    }
  }
  return true;
}

const body = new El("body"), root = new El("div");
body.append(root);
globalThis.document = {
  body, on: {}, activeElement: body, documentElement: new El("html"),
  createElement: (t) => new El(t), createElementNS: (_, t) => new El(t), createTextNode: (t) => new Text(t),
  getElementById: (id) => (id === "app" ? root : null), querySelector: (s) => body.querySelector(s), querySelectorAll: (s) => body.querySelectorAll(s),
  addEventListener(t, f) { (this.on[t] ||= []).push(f); }, removeEventListener() {},
  getSelection: () => ({ isCollapsed: true, toString: () => "", removeAllRanges() {} }),
};
globalThis.window = globalThis;
Object.assign(window, { innerWidth: 1300, innerHeight: 900, scrollY: 0, scrollTo() {}, addEventListener() {}, matchMedia: () => ({ matches: false, addEventListener() {} }) });
const kept = new Map();
globalThis.localStorage = { getItem: (k) => kept.get(k) ?? null, setItem: (k, v) => kept.set(k, String(v)), removeItem: (k) => kept.delete(k) };
globalThis.sessionStorage = { getItem: () => null, setItem() {}, removeItem() {} };
globalThis.location = { hash: "#/", href: "http://127.0.0.1/", origin: "http://127.0.0.1" };
globalThis.history = { state: null, replaceState() {} };
globalThis.CSS = { escape: (s) => s };
globalThis.navigator ||= { platform: "" };
globalThis.EventSource = class { close() {} addEventListener() {} };
globalThis.setInterval = () => 0;
let frames = [];
globalThis.requestAnimationFrame = (f) => frames.push(f);
export const draw = () => { while (frames.length) { const fs = frames; frames = []; fs.forEach((f) => f()); } };

// One's own data with only the assistant connected, and the app able to change itself.
export const snapshot = {
  fetchedAt: new Date().toISOString(), app: { name: "Slackoff", version: "dev", mode: "real" },
  capabilities: [{ id: "assistant", state: "ready", name: "Assistant" }, { id: "app", state: "ready", name: "Changing this app" }],
  owner: { name: "", logins: [] }, people: [], repositories: [], projects: [], tasks: [], pullRequests: [], reviewRequests: [], accesses: [], lineNotes: [], reviewerThreads: [],
  questions: [], outgoingMessages: [], waitingAnswers: [], queue: [], activity: [], stages: [],
  chat: { looking: false, items: [] }, assistant: { paused: false, agents: [] }, server: { online: true },
  settings: { theme: "system", favourites: [] }, derived: { home: { count: 0 }, prs: {}, tasks: {}, projects: {}, live: { state: "idle" } },
};
const answer = (b) => ({ ok: true, status: 200, json: async () => b });
export const served = [];
export let serve = () => undefined;
export const serving = (f) => { serve = f; };
globalThis.fetch = async (path, opts) => {
  served.push({ path, body: opts?.body });
  const own = serve(path, opts?.body);
  if (own !== undefined) return answer(own);
  if (path === "api/session") return answer({ mode: "real", signedIn: true, onboarded: true, passphraseSet: true });
  if (path === "api/snapshot") return answer(snapshot);
  if (path.startsWith("api/conversation")) return answer({ state: "idle", turns: [] });
  return { ok: false, status: 404, json: async () => ({}) };
};

export let failed = 0;
export const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
export const settle = async () => { for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r)); draw(); };
export const done = () => { if (failed) process.exit(1); console.log("ok"); process.exit(0); };
