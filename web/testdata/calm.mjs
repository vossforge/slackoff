// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The picker's cards are calm: one short line per thing that hides more,
// its steps behind a closed toggle, no paragraphs, and what a link lands on
// fades once and never stays marked. Run by calm_test.go:
// node web/testdata/calm.mjs. A small stand-in for the page is enough.

class El {
  constructor(tag) { this.tag = tag; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; this.offsetWidth = 0; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  append(...cs) { this.children.push(...cs); }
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
  fire(type) { const fs = this.on[type] || []; this.on[type] = []; for (const f of fs) f(); }
}
globalThis.document = { createElement: (t) => new El(t), createElementNS: (_, t) => new El(t), createTextNode: (t) => ({ nodeType: 3, text: t }), querySelector: () => null, documentElement: { dataset: {} }, body: new El("body") };
El.prototype.nodeType = 1;
globalThis.window = globalThis;
globalThis.localStorage = { getItem: () => null, setItem: () => {} };
globalThis.sessionStorage = globalThis.localStorage;
globalThis.location = { hash: "#/settings/scope?at=repos" };
globalThis.navigator ||= { platform: "" };

const { flash } = await import("../static/js/dom.js");
const { newDrawing } = await import("../static/js/parts.js");
const { pickParts } = await import("../static/js/pick.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };

const text = (n) => n.nodeType === 3 ? n.text : (n.children || []).map(text).join("");
const all = (n, out = []) => { if (n.nodeType === 1) { out.push(n); n.children.forEach((c) => all(c, out)); } return out; };

const now = new Date().toISOString();
onChange(() => {});
state.open = {};
state.drafts = {};
state.snap = {
  setup: {
    picks: {
      repos: {
        what: "GitHub", unit: "repositories", listed: true, readAt: now,
        items: [{ id: "example-org/shop", name: "example-org/shop", owner: "example-org", state: "working" }],
        access: [{ text: "1 organisation needs access", label: "How", steps: [
          { text: "On GitHub open ", link: "https://github.com/settings/tokens", linkText: "Settings → Developer settings → Personal access tokens", after: "." },
          { text: "Next to this token, click Configure SSO." },
          { text: "Click Authorize next to example-org." },
          { text: 'Come back and click "Read the list again".' },
        ] }],
      },
      projects: { what: "Linear", unit: "teams", listed: true, readAt: now, items: [], problem: "Linear: not reachable", why: "Linear could not be reached. It is tried again later." },
    },
  },
};

const draw = () => { newDrawing(); return pickParts("repos"); };
const [repos, teams] = draw();
const said = text(repos);

// 1. what a link points at is not marked by drawing it
check(!repos.className.includes("lit") && repos.dataset !== undefined, "the card is drawn marked: " + repos.className);

// 2. one short line, its steps folded away
check(said.includes("1 organisation needs access"), "the line for the organisation is missing");
check(!said.includes("Configure SSO"), "the steps are shown before a click");
check(!said.includes("approve"), "an approval is mentioned that GitHub did not report");
const how = all(repos).find((e) => e.tag === "details" && text(e.children[0]) === "How");
check(how && !how.open, "the steps are not behind a closed How");
// opened, the toggle shows the four numbered steps and nothing around them
state.open["pick:repo:access:1 organisation needs access"] = true;
const [opened] = draw();
const how2 = all(opened).find((e) => e.tag === "details" && text(e.children[0]) === "How");
const body = how2 ? how2.children.slice(1) : [];
const ol = body.find((e) => e.nodeType === 1 && e.tag === "ol");
check(how2?.open && body.length === 1 && ol, "the steps are not one numbered list alone: " + body.map(text).join(" | "));
const items = ol ? ol.children.filter((e) => e.tag === "li").map(text) : [];
check(items.join("\n") === [
  "On GitHub open Settings → Developer settings → Personal access tokens.",
  "Next to this token, click Configure SSO.",
  "Click Authorize next to example-org.",
  'Come back and click "Read the list again".',
].join("\n"), "the steps: " + JSON.stringify(items));
const tokens = ol && all(ol).find((e) => e.tag === "a");
check(tokens && tokens.getAttribute("href") === "https://github.com/settings/tokens" && text(tokens) === "Settings → Developer settings → Personal access tokens", "the first step does not link to the token page");
delete state.open["pick:repo:access:1 organisation needs access"];

// 3. no "Listed from" line and no heading sentence; they are in a fold
check(!said.includes("Listed from"), "Listed from … is still shown");
check(!said.includes("Only what you pick is read"), "the heading sentence is still shown");
const about = all(repos).find((e) => e.tag === "details" && text(e.children[0]) === "About this list");
check(about && !about.open, "the list's details are not one closed, named toggle");
check(!all(repos).some((e) => e.tag === "details" && text(e.children[0]) === "Details"), "a toggle is only called Details");

// 4. the list is read again from one round icon beside the search, named for a screen reader, with no words on it
const again = all(repos).find((e) => e.tag === "button" && e.getAttribute("aria-label") === "Read the list again");
check(again && again.className.includes("icon-button") && again.className.includes("round") && again.getAttribute("title") === "Read the list again" && text(again) === "",
  "the button is not a round icon with a name: " + again?.className + " " + (again && text(again)));
// what is empty is one quiet line
check(all(teams).some((e) => e.tag === "p" && e.className === "empty" && text(e) === "None picked yet"), "an empty list is not one quiet line");

// no paragraph on either card is longer than a short line
for (const card of [repos, teams]) {
  for (const p of all(card).filter((e) => e.tag === "p" || e.tag === "span")) {
    const t = text(p);
    if (!all(p).some((e) => e.tag === "details") && t.length > 60) check(false, "a long text on the card: " + t);
  }
}
// the tracker's card: a short line, its reason behind a toggle
const teamsSaid = text(teams);
check(teamsSaid.includes("Linear: not reachable") && !teamsSaid.includes("tried again"), "the tracker's problem is not one short line");

// the fade is put on once, goes when it ends, and a redraw does not bring it back
const el = new El("section");
flash(el);
check(el.classList.contains("flash"), "a link's target is not shown");
el.fire("animationend");
check(!el.classList.contains("flash"), "the fade stays after it ended");
const [again2] = draw();
check(!again2.className.includes("flash") && !again2.className.includes("lit"), "a redraw marks the card again");

// a list GitHub cut short: a search that finds few asks GitHub, once a
// term, after the typing stops; a whole list, or one that finds enough, never
const { askGitHub } = await import("../static/js/pick.js");
const posted = [];
globalThis.fetch = async (path, init) => { posted.push(JSON.parse(init.body)); return { status: 200, ok: true, json: async () => ({}) }; };
const settle = () => new Promise((r) => setTimeout(r, 700));
const capped = state.snap.setup.picks.repos;
capped.more = true;
for (const q of ["i", "io", "ios"]) { state.drafts["pick:repo"] = q; askGitHub(); }
await settle();
check(posted.length === 1 && posted[0].type === "pick.search" && posted[0].text === "ios" && posted[0].scope === "repo", "the search was not asked once after typing: " + JSON.stringify(posted));
askGitHub();
await settle();
check(posted.length === 1, "the same search was asked twice");
state.drafts["pick:repo"] = "shop";
capped.items = Array.from({ length: 6 }, (_, i) => ({ id: "example-org/shop-" + i, name: "example-org/shop-" + i, owner: "example-org", state: "other" }));
askGitHub();
await settle();
check(posted.length === 1, "a search that found enough was asked of GitHub");
capped.more = false;
state.drafts["pick:repo"] = "android";
askGitHub();
await settle();
check(posted.length === 1, "a whole list was searched on GitHub");
check(!text(draw()[0]).includes("2000") && !text(draw()[0]).includes("first"), "the cap is said");

// proposals from the owner's activity: one line each, its reason after the
// name, and one press that picks it; none is picked by being drawn
state.drafts["pick:repo"] = "";
capped.items = [{ id: "example-org/big", name: "example-org/big", owner: "example-org", state: "other" }];
capped.proposals = [{ id: "example-org/shop", name: "example-org/shop", why: "12 of your PRs in 30 days" }];
posted.length = 0;
const withProposals = draw()[0];
const lines = all(withProposals).filter((e) => e.className.includes("proposal"));
check(lines.length === 1 && text(lines[0]) === "example-org/shop · 12 of your PRs in 30 days" + "Work on it", "a proposal is not one line: " + lines.map(text));
check(lines.length === 1 && all(lines[0]).filter((e) => e.tag === "p").length === 1, "a proposal has more than one line");
check(posted.length === 0, "drawing a proposal picked it: " + JSON.stringify(posted));
const press = lines.length && all(lines[0]).find((e) => e.tag === "button");
press?.on.click?.[0]?.();
await settle();
check(posted.length === 1 && posted[0].type === "pick.set" && posted[0].id === "example-org/shop" && posted[0].mode === "working", "the press did not pick it: " + JSON.stringify(posted));
state.drafts["pick:repo"] = "shop";
check(!all(draw()[0]).some((e) => e.className.includes("proposal")), "proposals are shown while searching");
state.drafts["pick:repo"] = "";
delete capped.proposals;

// what the assistant knows, under the chat: one closed line with the count,
// no help text; opened, the files and a way to add one; the choice is kept
const { knowledgeFold } = await import("../static/js/knowing.js");
const kept = new Map();
globalThis.localStorage.getItem = (k) => kept.get(k) ?? null;
globalThis.localStorage.setItem = (k, v) => kept.set(k, String(v));
state.snap.assistant = { agents: [] };
state.snap.knowledge = { archives: [{ id: "a1", name: "notes.zip", files: 3, bytes: 2048, added: now, skipped: 0 }], maxFile: 16 << 20, maxUpload: 256 << 20 };
const shut = knowledgeFold("");
check(shut.tag === "details" && !shut.open && text(shut.children[0]) === "Knowledge · 1 file" && text(shut) === "Knowledge · 1 file",
  "the knowledge is not one closed line: " + text(shut));
shut.open = true;
shut.fire("toggle");
check(kept.get("pref:knowledgeOpen") === "true", "opening it is not remembered");
const opened2 = knowledgeFold("");
const inside = text(opened2);
check(opened2.open && inside.includes("notes.zip") && inside.includes("Add file"), "opened, the files and Add file are missing: " + inside);
check(!inside.includes(".zip of your notes") && !inside.includes("16 MB") && !inside.includes("Only text files"), "a help text is still shown: " + inside);

if (failed) process.exit(1);
console.log("ok");
