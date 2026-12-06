// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Without a folder of repositories, the pages that need one say so in one
// calm line with how to give it: the tasks, a conflict fix, the study of the
// repositories. The first start asks for the folder once: in the container it
// shows the compose line, on a machine of its own it takes the path. My rules
// sit next to the answer style, as one line until opened, and save as
// settings. Run by reposrules_test.go: node web/testdata/reposrules.mjs.

class El {
  constructor(tag) { this.tag = tag; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; this.style = {}; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  append(...cs) { this.children.push(...cs); }
  replaceChildren(...cs) { this.children = [...cs]; }
  appendChild(c) { this.children.push(c); return c; }
  remove() { document.body.children = document.body.children.filter((c) => c !== this); }
  showModal() { this.open = true; }
  close() { this.open = false; this.remove(); }
  get open() { return this.attrs.has("open"); }
  set open(v) { if (v) this.attrs.set("open", ""); else this.attrs.delete("open"); }
  get classList() {
    const names = () => this.className.split(/\s+/).filter(Boolean);
    return {
      add: (c) => { if (!names().includes(c)) this.className = [...names(), c].join(" "); },
      remove: (c) => { this.className = names().filter((n) => n !== c).join(" "); },
      contains: (c) => names().includes(c),
    };
  }
}
globalThis.document = { createElement: (t) => new El(t), createElementNS: (_, t) => new El(t), createTextNode: (t) => ({ nodeType: 3, text: t }), querySelector: () => null, documentElement: { dataset: {} }, body: new El("body") };
El.prototype.nodeType = 1;
globalThis.window = globalThis;
globalThis.localStorage = { getItem: () => null, setItem: () => {} };
globalThis.sessionStorage = globalThis.localStorage;
globalThis.location = { hash: "#/" };
globalThis.navigator ||= { platform: "" };
globalThis.setTimeout = () => 0;


let sent = [];
globalThis.fetch = async (path, req) => { sent.push(JSON.parse(req.body)); return { ok: true, status: 200, json: async () => ({ snapshot: state.snap }) }; };

const { reposNote, conflictControl } = await import("../static/js/parts.js");
const { learned } = await import("../static/js/learning.js");
const { flowScreen } = await import("../static/js/setup.js");
const { myRules, answerStyle } = await import("../static/js/pages.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const text = (n) => (n == null || n === false ? "" : Array.isArray(n) ? n.map(text).join("") : n.nodeType === 3 ? n.text : (n.children || []).map(text).join(""));
const all = (n, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, out)); else if (n?.nodeType === 1) { out.push(n); n.children.forEach((c) => all(c, out)); } return out; };
const button = (n, label) => all(n).find((e) => e.tag === "button" && text(e) === label);
const press = async (b) => { for (const f of b.on.click || []) await f({ preventDefault() {} }); };

onChange(() => {});
state.open = {}; state.drafts = {}; state.notices = [];
state.session = { mode: "real", onboarded: true, signedIn: true };
state.snap = { app: { name: "SlackOff" }, people: [], setup: { reposMissing: true, container: true }, settings: { answerStyle: "", myRules: "" } };

// 1. in the container: the line says what does not work and how to mount the folder; nothing to press
let n = reposNote("Tasks");
check(text(n).includes("No folder with your repositories is connected. Tasks won't work without it."), "the line: " + text(n));
check(text(n).includes("compose.yaml") && text(n).includes("docker compose up -d") && !button(n, "Name the folder"), "the container's way: " + text(n));
check(!n.className.includes("warn") && !all(n).some((e) => (e.className || "").includes("warn")), "the line is loud");
const conflicted = { id: "example-org/shop#9", conflict: true, task: "" };
check(text(conflictControl(conflicted)).includes("Conflict fixes won't work"), "the conflict fix: " + text(conflictControl(conflicted)));
check(!button(conflictControl(conflicted), "Fix the conflict"), "a fix is offered that cannot work");
check(text(learned()).includes("Study my repositories won't work"), "the study: " + text(learned()));

// 2. on a machine of its own: a button names the folder, in the first start's step
state.snap.setup.container = false;
n = reposNote("Tasks");
check(text(n).includes("-repos") && !text(n).includes("compose.yaml"), "the machine's way: " + text(n));
await press(button(n, "Name the folder"));
check(state.flow?.step === "repos" && state.flow.alone, "the step did not open: " + JSON.stringify(state.flow));
let screen = flowScreen();
check(text(screen).includes("Your repositories") && button(screen, "Use this folder") && button(screen, "Later") && !button(screen, "Back"), "the step: " + text(screen));
state.drafts.reposPath = " ~/code ";
await press(button(flowScreen(), "Use this folder"));
check(sent.length === 1 && sent[0].type === "setup.repos" && sent[0].text === "~/code", "sent " + JSON.stringify(sent));
check(state.flow === null, "the step stayed open");

// in the container the first start shows the line to add, and Done goes on
state.snap.setup.container = true;
state.flow = { step: "repos", agent: "claude-code" };
screen = flowScreen();
check(text(screen).includes("- ~/code:/repos") && text(screen).includes("docker compose up -d") && !button(screen, "Use this folder"), "the container's step: " + text(screen));
await press(button(screen, "Done"));
check(state.flow.step === "connect", "Done went to " + state.flow.step);

// 3. with the folder there is no line anywhere
state.snap.setup.reposMissing = false;
check(reposNote("Tasks") === null && learned() === null, "a line with the folder there");
check(!!button(conflictControl(conflicted), "Fix the conflict"), "no fix with the folder there");

// 4. My rules: one line until opened, next to the answer style, saved as a setting
sent = [];
let row = myRules(state.snap.settings);
check(text(row).includes("My rules") && text(row).includes("None yet"), "My rules, empty: " + text(row));
state.snap.settings.myRules = "Tests go next to the code.\n\nNever change generated files.";
row = myRules(state.snap.settings);
check(text(row).includes("2 lines"), "My rules, two: " + text(row));
await press(button(row, "Change"));
row = myRules(state.snap.settings);
const box = all(row).find((e) => e.tag === "textarea");
check(box && box.attrs.get("aria-label") === "My rules for every agent" && box.attrs.get("maxlength") === "6000", "the box: " + text(row));
state.drafts.myRules = "  Answer in English.  ";
await press(button(myRules(state.snap.settings), "Save ⌘↵") || all(myRules(state.snap.settings)).find((e) => e.tag === "button" && text(e).startsWith("Save")));
check(sent.length === 1 && sent[0].type === "settings.update" && sent[0].settings.myRules === "Answer in English." && !("answerStyle" in sent[0].settings), "saved " + JSON.stringify(sent));
check(!text(answerStyle(state.snap.settings)).includes("My rules"), "the answer style holds the rules too");

if (failed) { console.log(failed + " failed"); process.exit(1); }
console.log("ok");
