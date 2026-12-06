// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The tabs of Settings and where the old addresses lead. Run by routes_test.go: node web/testdata/routes.mjs.

const { TABS, settingsHref, redirectOf, placeHref, workPlaces } = await import("../static/js/routes.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const leads = (from, to) => check(redirectOf(from) === to, `${from} leads to ${JSON.stringify(redirectOf(from))}, not ${to}`);

check(TABS.map(([id]) => id).join(",") === "connections,scope,behaviour,app", "the four tabs in order");
check(settingsHref("scope") === "#/settings/scope", "a tab without an item");
check(settingsHref("connections", "hosts") === "#/settings/connections?at=hosts", "a tab with an item");

// the old pages are tabs now
leads("#/system", "#/settings/connections");
leads("#/system/", "#/settings/connections");
leads("#/pick", "#/settings/scope");
leads("#/settings", "#/settings/connections");
leads("#/settings/", "#/settings/connections");
leads("#/settings/nonsense", "#/settings/connections");
// what a link asked for to be lit goes along
leads("#/pick?at=repos", "#/settings/scope?at=repos");

// current addresses stay where they are
for (const [id] of TABS) leads("#/settings/" + id, "");
leads("#/settings/scope?at=projects", "");
leads("#/", "");
leads("", "");
leads("#/assistant?at=knowledge", "");
leads("#/task/LAN-1", "");


// the line about the assistant leads where each agent works
const at = (place, to) => check(placeHref(place) === to, `${JSON.stringify(place)} leads to ${placeHref(place)}, not ${to}`);
at({ kind: "task", id: "T-1" }, "#/task/T-1/chat");
at({ kind: "changes", id: "acme/web#4" }, "#/changes/acme%2Fweb%234");
at({ kind: "review", id: "acme/web#5" }, "#/review/acme%2Fweb%235");
at({ kind: "prs" }, "#/prs");
at({ kind: "colleagues" }, "#/?at=colleagues");
at({ kind: "errors" }, "#/errors");
at({ kind: "projects" }, "#/projects");
at({ kind: "project", id: "lantern" }, "#/project/lantern");
at({ kind: "note", project: "lantern", id: "doc-1" }, "#/note/lantern/doc-1");
at({ kind: "assistant" }, "#/assistant");
at({ kind: "knowledge" }, "#/assistant?at=knowledge");
at({ kind: "learned" }, "#/assistant?at=learned");
at({ kind: "app" }, "#/settings/app");
at({ kind: "nonsense" }, "");
at(undefined, "");
const places = workPlaces([
  { id: "task:T-1", text: "Answering", task: "T-1", place: { kind: "task", id: "T-1", name: "T-1" } },
  { id: "task:T-1#bg2", text: "Working", task: "T-1", place: { kind: "task", id: "T-1", name: "T-1" } },
  { id: "read:alerts", text: "Reading the alerts", place: { kind: "errors", name: "Errors" } },
  { id: "old", text: "Something without a place" },
]);
check(JSON.stringify(places) === JSON.stringify([{ href: "#/task/T-1/chat", name: "T-1" }, { href: "#/errors", name: "Errors" }]), "each place once, in order, none without a place: " + JSON.stringify(places));
check(workPlaces(undefined).length === 0, "no agents, no places");

if (failed) { console.log(failed + " failed"); process.exit(1); }
