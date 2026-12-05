// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The mark of a choice moves to the option picked, by a click or by the
// arrow keys, and the focus goes with it; a window opened on an option shows
// that one. Checked on the Ask window with the whole app drawn on a small
// stand-in for the page. Run by choices_test.go: node web/testdata/choices.mjs.

import { draw, check, done } from "./page.mjs";

localStorage.setItem("pref:askOpen", "true");
await import("../static/js/app.js");
for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r));
draw();

const options = () => document.querySelectorAll('.ask-panel [role="radio"]');
const named = (text) => options().find((b) => b.textContent === text);
const marked = () => options().filter((b) => b.getAttribute("aria-checked") === "true").map((b) => b.textContent);
const lit = () => options().filter((b) => b.className.split(" ").includes("on")).map((b) => b.textContent);
const stops = () => options().filter((b) => b.getAttribute("tabindex") === "0").map((b) => b.textContent);
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);

if (!document.querySelector(".ask-panel")) { console.log("FAIL: the Ask window is not drawn"); process.exit(1); }
check(same(marked(), ["Ask about work"]) && same(lit(), ["Ask about work"]), `a new window shows work: ${marked()} ${lit()}`);
check(same(stops(), ["Ask about work"]), `one Tab stop, the chosen one: ${stops()}`);

named("Change this app").click();
draw();
check(same(marked(), ["Change this app"]), `a click moves the mark: ${marked()}`);
check(same(lit(), ["Change this app"]), `a click moves the highlight: ${lit()}`);
check(same(stops(), ["Change this app"]), `the Tab stop moves too: ${stops()}`);
check(document.activeElement === named("Change this app"), "the focus stays on the option picked after the redraw");
check(document.querySelector(".ask-panel textarea, .ask-panel [placeholder]")?.getAttribute("placeholder") === "What should be different in this app?", "the chat below is the one about the app");

document.activeElement.fire("keydown", { key: "ArrowLeft" });
draw();
check(same(marked(), ["Ask about work"]) && same(lit(), ["Ask about work"]), `the left arrow moves the mark back: ${marked()} ${lit()}`);
check(document.activeElement === named("Ask about work"), "the focus moves with the arrow");
document.activeElement.fire("keydown", { key: "ArrowLeft" });
draw();
check(same(marked(), ["Change this app"]), `the arrows go round: ${marked()}`);
document.activeElement.fire("keydown", { key: "Home" });
draw();
check(same(marked(), ["Ask about work"]) && document.activeElement === named("Ask about work"), `Home picks the first: ${marked()}`);
const typed = document.activeElement.fire("keydown", { key: "a" });
check(!typed.defaultPrevented, "other keys are left alone");

// closed on the app, opened again: the window shows the app
named("Change this app").click();
draw();
document.querySelectorAll(".ask-panel button").find((b) => b.textContent === "Close").click();
draw();
check(!document.querySelector(".ask-panel"), "the window closes");
document.querySelector(".ask-button").click();
draw();
check(same(marked(), ["Change this app"]) && same(lit(), ["Change this app"]) && same(stops(), ["Change this app"]), `opened again on the app: ${marked()} ${lit()} ${stops()}`);

done();
