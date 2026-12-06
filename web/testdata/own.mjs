// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home for one's own data is the test data's Home once something is read:
// the same dashboard, no list of what works, and at most one short line
// when the owner must act. Before anything is read it is one line and the
// way to the test data. Run by own_test.go: node web/testdata/own.mjs.

class El {
  constructor(tag) { this.tag = tag; this.attrs = new Map(); this.children = []; this.on = {}; this.dataset = {}; this.className = ""; this.style = {}; }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  removeAttribute(k) { this.attrs.delete(k); }
  getAttribute(k) { return this.attrs.get(k) ?? null; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  append(...cs) { this.children.push(...cs); }
  appendChild(c) { this.children.push(c); return c; }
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

const { newDrawing } = await import("../static/js/parts.js");
const { ownHome, capsPart } = await import("../static/js/own.js");
const { state, onChange } = await import("../static/js/store.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const text = (n) => (n == null || n === false ? "" : Array.isArray(n) ? n.map(text).join("") : n.nodeType === 3 ? n.text : (n.children || []).map(text).join(""));
const all = (n, out = []) => { if (Array.isArray(n)) n.forEach((c) => all(c, out)); else if (n?.nodeType === 1) { out.push(n); n.children.forEach((c) => all(c, out)); } return out; };

const now = new Date().toISOString();
onChange(() => {});
state.open = {};
state.drafts = {};
state.session = { mode: "real", onboarded: true, canConnect: true, passphraseSet: true, signedIn: true };

const cap = (id, name, st, more = {}) => ({ id, name, state: st, ...more });
const snap = (caps, home = {}, more = {}) => ({
  app: { mode: "real", name: "SlackOff" },
  capabilities: caps,
  accesses: [],
  setup: { engine: "claude-code", engines: [{ id: "claude-code" }] },
  chat: { items: [], lookedAt: now },
  reviewRequests: [], questions: [], outgoingMessages: [], reviewerThreads: [],
  pullRequests: [{ id: "pr-1", host: "GitHub", repo: "example-org/shop", number: 7, title: "Fix the cart total", task: "" }],
  errors: { groups: [] },
  derived: {
    prs: { "pr-1": { text: "Needs you", turn: "mine" } }, tasks: {}, live: { state: "idle" },
    home: { chat: [], work: [], reviews: [], questions: [], approvals: [], messages: [], replies: [], merges: [], problems: [], pulls: [], plans: [], count: 0, ...home },
  },
  ...more,
});
const draw = () => { newDrawing(); return ownHome(); };
const calm = (said, where) => {
  for (const w of ["Your own data", "What the app does", "Not set up", "No copies on this machine", "-repos", "Details"]) check(!said.includes(w), `${where}: Home says "${w}"`);
};

// 1. fresh setup: nothing is read yet; one line to connect, and the test data
state.snap = snap([cap("assistant", "The assistant", "ready"), cap("pulls", "Pull requests", "optional", { link: "#/settings/connections?at=hosts" }), cap("tasks", "Tasks", "optional")]);
let page = draw(), said = text(page);
calm(said, "fresh");
check(said.includes("Connect your code host or tracker · Connect"), "fresh: no line to connect: " + said);
check(all(page).some((e) => e.tag === "button" && text(e) === "Test data"), "fresh: no way to the test data");
check(!said.includes("Waiting for you"), "fresh: the dashboard is shown with nothing read");

// 2. all connected: the dashboard, filled from what was read; no line, no test data
const ready = [cap("assistant", "The assistant", "ready"), cap("pulls", "Pull requests", "ready"), cap("tasks", "Tasks", "ready"), cap("chat", "Chat", "ready")];
state.snap = snap(ready, { pulls: ["pr-1"], count: 1, order: [{ kind: "pull", id: "pr-1" }] });
page = draw(); said = text(page);
calm(said, "connected");
check(said.includes("Waiting for you"), "connected: not the dashboard: " + said);
check(said.includes("Fix the cart total"), "connected: a pull request that waits is not shown");
check(!all(page).some((e) => e.tag === "a" && (e.getAttribute("href") || "").startsWith("#/task/")), "connected: a pull request no task holds links to a task");
check(!said.includes("Test data"), "connected: the test data is offered on Home");
check(!said.includes("needs you ·") && !said.includes("· Fix"), "connected: a line to act when nothing needs the owner");
check(!said.includes("The assistant asks") && !said.includes("Colleagues ask"), "connected: an empty section is shown");

// Home follows the order the rules gave, not where things come from
state.snap = snap(ready, { pulls: ["pr-1"], merges: ["pr-2"], count: 2, order: [{ kind: "merge", id: "pr-2" }, { kind: "pull", id: "pr-1" }] }, {
  pullRequests: [{ id: "pr-1", host: "GitHub", repo: "example-org/shop", number: 7, title: "Fix the cart total", task: "" },
    { id: "pr-2", host: "GitHub", repo: "example-org/shop", number: 8, title: "Add the coupon field", task: "" }],
});
state.snap.derived.prs["pr-2"] = { text: "Ready to merge", turn: "mine" };
said = text(draw());
check(said.indexOf("Add the coupon field") >= 0 && said.indexOf("Add the coupon field") < said.indexOf("Fix the cart total"), "the order is not followed: " + said);

// 3. one source broken: the dashboard, and one short line to fix it
state.snap = snap([...ready.slice(0, 3), cap("chat", "Chat", "needs", { text: "Slack: sign-in ended", detail: "The token was revoked.", link: "#/settings/connections?at=connectors" })]);
page = draw(); said = text(page);
calm(said, "broken");
check(said.includes("Waiting for you"), "broken: not the dashboard");
check(said.includes("1 thing needs you · Fix"), "broken: no line to fix: " + said);
check(!said.includes("The token was revoked") && !said.includes("Slack: sign-in ended"), "broken: the error is spelled out on Home");
const fix = all(page).find((e) => e.tag === "a" && text(e) === "Fix");
check(fix?.getAttribute("href") === "#/settings/connections?at=connectors", "broken: Fix does not lead to the broken part");

// 4. Settings > Connections lists every part; the reasons stay behind a toggle
const rows = capsPart();
const listed = text(rows);
check(listed.includes("Chat") && listed.includes("Slack: sign-in ended"), "settings: the broken part is not listed");
check(!listed.includes("The token was revoked") || all(rows).some((e) => e.tag === "details"), "settings: a reason is shown without a toggle");
// only what needs the owner is open; what works is one fold, and so is what is not set up
check(listed.includes("Works · 3") && !listed.includes("Pull requests"), "settings: what works is not folded: " + listed);
// nothing needs the owner: one quiet line, the list behind it, and a link to the part opens it
state.snap = snap([...ready, cap("errors", "Errors", "optional")]);
newDrawing();
let quiet = capsPart(), quietSaid = text(quiet);
check(quiet.tag === "details" && !quiet.open && quietSaid === "Everything works ✓", "settings, all fine: not one closed line: " + quietSaid);
state.open = {};
newDrawing();
quiet = capsPart("status"); quietSaid = text(quiet);
check(quiet.open && quietSaid.includes("Pull requests") && quietSaid.includes("Not set up · 1"), "settings, all fine: a link to the part does not open it: " + quietSaid);
state.open = {};

// the agent's connectors: all working is one line; one that fails is shown alone, the working ones folded
const { agentPlugs, plugsFine } = await import("../static/js/setup.js");
const plug = (name, st) => ({ name, state: st });
const plugs = (list, more = {}) => ({ engine: "claude-code", signed: "claude.ai", checked: true, list, ...more });
check(plugsFine(plugs([plug("Slack", "connected"), plug("Linear", "connected")])), "connectors: all working is not fine");
check(!plugsFine(plugs([plug("Slack", "connected"), plug("Linear", "sign-in")])), "connectors: one needing a sign-in is fine");
check(!plugsFine(plugs([plug("Slack", "connected")], { signed: "none" })) && !plugsFine(plugs([])), "connectors: not signed in, or none, is fine");
state.snap = snap(ready, {}, { setup: { engine: "claude-code", engines: [{ id: "claude-code" }], plugs: plugs([plug("Slack", "connected"), plug("Linear", "failed"), plug("Notion", "connected")]) } });
newDrawing();
const plugSaid = text(agentPlugs(undefined, true));
check(plugSaid.includes("Linear") && !plugSaid.includes("Slack") && plugSaid.includes("2 connected ✓"), "connectors: the failing one is not alone: " + plugSaid);
check(text(agentPlugs()).includes("Slack"), "connectors: the full list lost one");

// 5. a message from the chat: always the small × to put it away; a button the app cannot do with the agent's connector is not there
const asks = { id: "C0ACME01/1772366400.000100", kind: "wants_work", who: "Mia Example", where: "#shop", time: now, text: "Can you fix the cart total?", taskTitle: "Fix the cart total" };
const buttons = (p) => all(p).filter((e) => e.tag === "button").map((e) => e.getAttribute("aria-label") || text(e));
state.snap = snap(ready, { chat: [asks.id], count: 1 }, { chat: { items: [asks], lookedAt: now } });
let shown = buttons(draw());
check(shown.includes("Hide this message"), "chat: no × to hide: " + shown);
check(shown.includes("Create a task") && shown.includes("Reply") && shown.includes("React to the message"), "chat: a button is missing: " + shown);
state.snap = snap(ready, { chat: [asks.id], count: 1 }, { chat: { items: [asks], lookedAt: now, cannot: ["reply", "react", "task"] } });
page = draw(); said = text(page); shown = buttons(page);
check(shown.includes("Hide this message"), "chat, cannot: no × to hide: " + shown);
check(!shown.includes("Create a task") && !shown.includes("Reply") && !shown.includes("React to the message") && !shown.includes("Reply with the assistant's help"), "chat, cannot: a button that cannot work is shown: " + shown);
check(!said.includes("not possible"), "chat, cannot: Home says what is not possible: " + said);
// a reaction the connector cannot take off: no Remove, and no picker that would have to replace it
const reacted = { ...asks, reaction: "👀" };
state.open.popup = "react:" + reacted.id;
state.snap = snap(ready, { chat: [asks.id], count: 1 }, { chat: { items: [reacted], lookedAt: now } });
shown = buttons(draw());
check(shown.includes("React to the message") && shown.includes("Remove") && shown.includes("Remove 👀"), "chat: the reaction cannot be taken off: " + shown);
state.snap = snap(ready, { chat: [asks.id], count: 1 }, { chat: { items: [reacted], lookedAt: now, cannot: ["unreact"] } });
shown = buttons(draw());
check(!shown.includes("React to the message") && !shown.includes("Remove") && !shown.includes("Remove 👀"), "chat, cannot unreact: a Remove that cannot work is shown: " + shown);
state.snap = snap(ready, { chat: [asks.id], count: 1 }, { chat: { items: [asks], lookedAt: now, cannot: ["unreact"] } });
shown = buttons(draw());
check(shown.includes("React to the message"), "chat, cannot unreact: a first reaction can still be put on: " + shown);
state.open.popup = null;

// Home keeps its columns by where things come from; inside each, the rules' order, and one quiet "first" on the top one
state.snap = snap(ready, { pulls: ["pr-1"], merges: ["pr-2"], chat: [asks.id], count: 3, order: [{ kind: "chat", id: asks.id }, { kind: "merge", id: "pr-2" }, { kind: "pull", id: "pr-1" }] }, {
  chat: { items: [asks], lookedAt: now },
  pullRequests: [{ id: "pr-1", host: "GitHub", repo: "example-org/shop", number: 7, title: "Fix the cart total", task: "" },
    { id: "pr-2", host: "GitHub", repo: "example-org/shop", number: 8, title: "Add the coupon field", task: "" }],
});
state.snap.derived.prs["pr-2"] = { text: "Ready to merge", turn: "mine" };
page = draw(); said = text(page);
check(all(page).some((e) => e.classList.contains("columns")), "home: the columns are gone: " + said);
check(said.includes("My pull requests") && said.includes("Colleagues ask"), "home: a column has no heading: " + said);
check(said.indexOf("Add the coupon field") < said.indexOf("Fix the cart total"), "home: a column does not follow the rules' order: " + said);
const firsts = all(page).filter((e) => e.classList.contains("first"));
check(firsts.length === 1, "home: not one first mark: " + firsts.length);
check(text(all(page).filter((e) => e.tag === "article" && all(e).includes(firsts[0])).at(-1) || "").includes("Can you fix the cart total"), "home: the first mark is not on the top one");

// on a wide window Home has its columns even when one group has all the
// cards: they flow down the first column, then on into the free ones, in
// the rules' order; an empty group takes no room; a phone keeps one list
{
  const many = Array.from({ length: 7 }, (_, i) => ({ ...asks, id: `C0ACME01/17723664${i}0.000100`, text: `Question number ${i + 1}?` }));
  state.snap = snap(ready, { chat: many.map((c) => c.id), count: 7, order: many.map((c) => ({ kind: "chat", id: c.id })) }, { chat: { items: many, lookedAt: now } });
  const cols = (width) => { globalThis.innerWidth = width; const p = draw(); return all(p).filter((e) => e.classList.contains("home-column")).map((c) => (text(c).match(/Question number \d/g) || []).map((q) => +q.at(-1))); };
  let laid = cols(1440);
  check(JSON.stringify(laid) === "[[1,2,3],[4,5],[6,7]]", "home, one group, wide: not three columns in order: " + JSON.stringify(laid));
  laid = cols(1000);
  check(JSON.stringify(laid) === "[[1,2,3,4],[5,6,7]]", "home, one group, 1000px: not two columns: " + JSON.stringify(laid));
  laid = cols(390);
  check(laid.length === 1 && laid[0].length === 7, "home, phone: not one list: " + JSON.stringify(laid));
  globalThis.innerWidth = 1440;
  page = draw();
  const heads = all(page).filter((e) => e.tag === "h2");
  check(heads.filter((e) => text(e) === "Colleagues ask" && e.getAttribute("aria-hidden") !== "true").length === 1, "home, one group: the heading is said more than once: " + heads.map(text));
  check(!text(page).includes("The assistant asks") || heads.some((e) => text(e) === "The assistant asks" && e.getAttribute("aria-hidden") === "true"), "home, one group: an empty group has a heading");
  check(all(page).filter((e) => e.classList.contains("first")).length === 1, "home, one group: not one first mark");
  delete globalThis.innerWidth;
}

// a reaction takes seconds: the button shows the emoji dimmed and waits; the current one, pressed again, comes off
{
  const posted = [];
  let answer;
  globalThis.fetch = (path, init) => { posted.push(JSON.parse(init.body)); return new Promise((r) => { answer = r; }); };
  const reply = (item) => answer({ status: 200, ok: true, json: async () => ({ snapshot: snap(ready, { chat: [asks.id], count: 1 }, { chat: { items: [item], lookedAt: now } }) }) });
  const reactButton = () => all(draw()).find((e) => e.tag === "button" && e.getAttribute("aria-label") === "React to the message");
  state.snap = snap(ready, { chat: [asks.id], count: 1 }, { chat: { items: [asks], lookedAt: now } });
  state.open.popup = "react:" + asks.id;
  all(draw()).find((e) => e.getAttribute("aria-label") === "React with 👍").on.click[0]();
  let b = reactButton();
  check(posted.at(-1)?.type === "chat.react" && posted.at(-1)?.text === "👍", "react: not sent: " + JSON.stringify(posted));
  check(b.className.includes("pending") && b.getAttribute("disabled") !== null && text(b) === "👍", "react: the button does not show it is under way: " + b.className + " " + text(b));
  reply({ ...asks, reaction: "👍", reactedAt: now });
  await new Promise((r) => setTimeout(r, 0)); await new Promise((r) => setTimeout(r, 0));
  b = reactButton();
  check(!b.className.includes("pending") && text(b) === "👍", "react: after it is done: " + b.className + " " + text(b));
  state.open.popup = "react:" + asks.id;
  const pop = all(draw());
  check(pop.some((e) => e.tag === "button" && text(e) === "Remove"), "react: no Remove in the popup");
  pop.find((e) => e.getAttribute("aria-label") === "Remove 👍").on.click[0]();
  check(posted.at(-1)?.type === "chat.unreact" && posted.at(-1)?.id === asks.id, "react: pressing the current one does not remove it: " + JSON.stringify(posted.at(-1)));
  reply(asks);
  await new Promise((r) => setTimeout(r, 0)); await new Promise((r) => setTimeout(r, 0));
  check(text(reactButton()) === "☺", "react: the removed reaction is still shown");
}

// someone asks the owner to look at their pull request: its link and its ticket, with one quiet mark only when the ticket is the owner's
{
  const review = { id: "C0ACME01/1772366400.000200", kind: "wants_reply", who: "Sam Example", where: "#shop", time: now, text: "Can you look at my PR?",
    prLink: "https://github.com/example-org/web/pull/392", ticket: "PAY-40", ticketLink: "https://example.atlassian.net/browse/PAY-40" };
  state.snap = snap(ready, { chat: [review.id], count: 1 }, { chat: { items: [review], lookedAt: now } });
  page = draw(); said = text(page);
  const links = all(page).filter((e) => e.tag === "a");
  const prLinks = links.filter((e) => e.getAttribute("href") === review.prLink);
  check(prLinks.length === 1 && text(prLinks[0]) === "example-org/web#392", "review: not one link to the pull request: " + prLinks.map(text));
  check(links.some((e) => e.getAttribute("href") === review.ticketLink && text(e) === "PAY-40"), "review: the ticket is not linked");
  check(!said.includes("yours") && !/not (assigned|yours)/i.test(said), "review: a ticket that is not the owner's is marked: " + said);
  calm(said, "review");
  state.snap = snap(ready, { chat: [review.id], count: 1 }, { chat: { items: [{ ...review, ticketMine: true, ticket: "PAY-12" }], lookedAt: now }, tasks: [{ key: "PAY-12", title: "Round the tax" }] });
  page = draw(); said = text(page);
  check(said.includes("PAY-12, yours"), "review: the owner's ticket has no mark: " + said);
  check(all(page).some((e) => e.tag === "a" && e.getAttribute("href") === "#/task/PAY-12"), "review: the owner's ticket does not lead to its task");
}

// 6. a pull request whose branch names a task's tracker key leads to that task, and stays on Home
state.snap = snap(ready, { pulls: ["pr-1"], count: 1 }, { pullRequests: [{ id: "pr-1", host: "GitHub", repo: "example-org/shop", number: 7, title: "Fix the cart total", task: "", key: "PAY-12" }] });
page = draw();
check(all(page).some((e) => e.tag === "a" && e.getAttribute("href") === "#/task/PAY-12" && text(e) === "PAY-12"), "key: the pull request does not lead to its task");
check(text(page).includes("Fix the cart total"), "key: the pull request left Home");

// 7. errors: Home counts only what nobody took; behind a row's fold is what the source gave, or one line that it gave nothing
const { errorDetails } = await import("../static/js/pages.js");
const alert = (t) => ({ time: t, link: "https://acme.sentry.io/issues/4501/" });
const groups = [
  { id: "a1", title: "Invoice creation failed", text: "3 alerts on 2 days, the last on 5 December.", reacted: false, alerts: [alert(now)], source: "Sentry (acme/backend)",
    days: [{ day: "2026-12-05", count: 2 }, { day: "2026-12-04", count: 1 }],
    detail: { message: "ValueError: missing customer address", stack: "app/invoice.py:42 in create", where: "app/invoice.py:42", service: "billing", environment: "production", firstSeen: "2026-12-04T09:00:00Z", lastSeen: "2026-12-05T10:00:00Z", count: 3 } },
  { id: "a2", title: "Cache miss storm", text: "One alert on 5 December.", reacted: true, alerts: [alert(now)], source: "#alerts" },
  { id: "a3", title: "Disk is slow", text: "One alert on 5 December.", reacted: false, mark: "checked", alerts: [alert(now)], source: "#alerts" },
  { id: "a4", title: "Queue is long", text: "One alert on 5 December.", reacted: false, alerts: [alert(now)], source: "#alerts" },
];
state.snap = snap(ready, {}, { errors: { groups } });
said = text(draw());
check(said.includes("2 errors nobody took"), "errors: Home counts errors somebody took: " + said);
const full = text(errorDetails(groups[0]));
for (const w of ["missing customer address", "app/invoice.py:42 in create", "billing", "production", "2026-12-04 09:00 UTC", "2026-12-05 10:00 UTC", "2026-12-05 ×2", "Open in Sentry (acme/backend)"]) check(full.includes(w), `errors: the details lack "${w}"`);
check(!full.includes("No details"), "errors: details there, and still \"No details\"");
check(all(errorDetails(groups[0])).some((e) => e.tag === "a" && e.getAttribute("href") === "https://acme.sentry.io/issues/4501/"), "errors: no link to the source");
check(text(errorDetails(groups[3])).includes("No details from #alerts"), "errors: no line that the source gave no details");

// 8. errors: who took one and how is said in its row; "Taken" when the source did not say
const { errors } = await import("../static/js/pages.js");
groups.push(
  { id: "a5", title: "Login is slow", text: "One alert on 5 December.", reacted: true, alerts: [alert(now)], source: "#alerts", reaction: { by: "Anna", kind: "reply", text: "Anna replied" } },
  { id: "a6", title: "Export failed", text: "One alert on 5 December.", reacted: true, alerts: [alert(now)], source: "#alerts", reaction: { by: "Ivan", kind: "emoji", emoji: ":eyes:", text: "Ivan · :eyes:" } },
  { id: "a7", title: "Webhook retried", text: "One alert on 5 December.", reacted: true, alerts: [alert(now)], source: "Sentry (acme/backend)", reaction: { kind: "resolved", mine: true, text: "You reacted" } });
state.snap = snap(ready, {}, { errors: { groups } });
const errorsPage = text(errors());
for (const w of ["Anna replied", "Ivan · :eyes:", "You reacted", "Taken 4"]) check(errorsPage.includes(w), `errors: the page lacks "${w}": ${errorsPage}`);
check(!errorsPage.includes("Somebody reacted"), "errors: still \"Somebody reacted\"");
check(errorsPage.split("Taken").length - 1 === 2, "errors: \"Taken\" is the filter and the row whose source did not say who");

if (failed) { console.log(failed + " failed"); process.exit(1); }
