// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The tabs of Settings and where the old addresses lead. Run by routes_test.go: node web/testdata/routes.mjs.

const { TABS, settingsHref, redirectOf } = await import("../static/js/routes.js");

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

if (failed) { console.log(failed + " failed"); process.exit(1); }
