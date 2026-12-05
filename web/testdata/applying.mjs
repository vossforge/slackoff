// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// When the assistant changed the app's code, the chat that changes the app
// offers to apply it: one line with one button above the input, not a
// banner at the top of the page. After a click it says how it went in a
// few words. Run by choices_test.go: node web/testdata/applying.mjs.

let state;
import { draw, check, done, snapshot, served, serving, settle } from "./page.mjs";

snapshot.app.apply = { state: "changed" };
localStorage.setItem("pref:askOpen", "true");
localStorage.setItem("pref:askScope", JSON.stringify("app"));
// the server answers with what the app shows now: the apply has begun
serving((path, body) => (path === "api/apply" ? { snapshot: { ...state.snap, app: { ...state.snap.app, apply: body.includes("apply") ? { state: "applying" } : null } } } : undefined));
await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const changed = store.changed;
state = store.state;
await settle();

const line = () => document.querySelector(".ask-panel .chat .apply-line");
const buttons = () => line()?.querySelectorAll("button").map((b) => b.textContent) || [];
const redraw = (apply) => { state.snap.app.apply = apply; changed(); draw(); };

if (!document.querySelector(".ask-panel")) { console.log("FAIL: the Ask window is not drawn"); process.exit(1); }
check(!document.querySelectorAll(".banner").some((b) => b.textContent.includes("code changed")), "no banner at the top of the page");
check(line()?.textContent === "The app's code changed" + "Apply" && JSON.stringify(buttons()) === '["Apply"]', `one line, one button: ${line()?.textContent}`);
const chat = document.querySelector(".ask-panel .chat");
const at = (el) => chat.children.indexOf(el);
check(at(line()) >= 0 && at(line()) < at(chat.querySelector(".compose")) && at(line()) > at(chat.querySelector(".turns")), "it is between the answers and the input");

// the chat about work does not offer it
document.querySelectorAll('.ask-panel [role="radio"]').find((b) => b.textContent === "Ask about work").click();
draw();
check(!document.querySelector(".apply-line"), "not in the chat about work");
document.querySelectorAll('.ask-panel [role="radio"]').find((b) => b.textContent === "Change this app").click();
draw();

// Apply: the request goes, then the line says how it goes
line().querySelector("button").click();
await settle();
check(served.some((r) => r.path === "api/apply" && r.body === '{"do":"apply"}'), "Apply asks the server to apply");
redraw({ state: "applying" });
check(line()?.textContent === "Applying…" && buttons().length === 0, `while it applies: ${line()?.textContent}`);
redraw(null);
check(line()?.textContent === "Applied" && buttons().length === 0, `once applied: ${line()?.textContent}`);
// the result goes once the chat goes on
state.convs.app = { state: "done", turns: [{ role: "owner", text: "Thanks", time: new Date().toISOString() }] };
changed(); draw();
check(!line(), "the result goes once the chat goes on");

// a failure: one line, one button that dismisses it
redraw({ state: "failed", step: "tests" });
check(line()?.textContent === "Not applied: the tests failed" + "OK" && JSON.stringify(buttons()) === '["OK"]', `a failure: ${line()?.textContent}`);
line().querySelector("button").click();
await settle();
check(served.some((r) => r.path === "api/apply" && r.body === '{"do":"dismiss"}'), "OK dismisses it");

// nothing to apply, nothing shown
redraw(null);
check(!line(), "nothing to apply: no line");
done();
