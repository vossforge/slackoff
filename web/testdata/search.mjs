// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The picker's search. Run by search_test.go: node web/testdata/search.mjs.

const { words, matches, grouped } = await import("../static/js/search.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };

const items = [
  { id: "example-org/shop", name: "example-org/shop", owner: "example-org", state: "working" },
  { id: "example-org/web-shop", name: "example-org/Web-Shop", owner: "example-org", state: "other" },
  { id: "example-user/notes", name: "example-user/notes", owner: "example-user", state: "other" },
  { id: "example-user/old", name: "example-user/old", owner: "example-user", state: "hidden" },
  { id: "ENG", name: "Engineering", state: "other" },
];

check(words("  Shop  example-ORG/web ").join(",") === "shop,example-org,web", "words: " + words("  Shop  example-ORG/web "));
check(matches(items[0], ""), "an empty search finds everything");
check(matches(items[1], "SHOP web"), "words in any case and order");
check(matches(items[1], "example-org/web"), "owner/name as typed");
check(!matches(items[2], "shop"), "a word that is not there");
check(matches(items[2], "user"), "a word in the owner");
check(matches(items[4], "engin"), "a project without an owner, by name");
check(!matches(items[4], "eng ops"), "every word must be found");

let g = grouped(items, "");
check(g.working.length === 1 && g.working[0].id === "example-org/shop", "worked on: " + JSON.stringify(g.working));
check(g.other.map((i) => i.id).join(",") === "ENG,example-org/web-shop,example-user/notes", "the others, by name: " + g.other.map((i) => i.id));
check(g.hidden.length === 0 && g.hiddenCount === 1, "hidden ones are counted, not shown");
g = grouped(items, "", true);
check(g.hidden.length === 1 && g.hidden[0].id === "example-user/old", "hidden ones when shown");
g = grouped(items, "shop", true);
check(g.working.length === 1 && g.other.length === 1 && g.hidden.length === 0, "a search in every group");
g = grouped(items, "user", true);
check(g.working.length === 0 && g.other.length === 1 && g.hiddenCount === 1, "the hidden count follows the search");
check(grouped(null, "x").other.length === 0, "no list");

if (failed) process.exit(1);
