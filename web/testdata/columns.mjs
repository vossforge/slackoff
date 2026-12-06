// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// How Home lays its groups into columns: as many as the window has room
// for, an empty group giving its room away, a long one flowing on into the
// free columns in order, read top to bottom, then left to right. Run by
// columns_test.go: node web/testdata/columns.mjs.

globalThis.window = globalThis;
globalThis.document = { createElement: () => ({}), querySelector: () => null, documentElement: { dataset: {} } };
globalThis.localStorage = { getItem: () => null, setItem: () => {} };
globalThis.sessionStorage = globalThis.localStorage;
globalThis.location = { hash: "#/" };
globalThis.navigator ||= { platform: "" };

const { homeColumns, spread } = await import("../static/js/pages.js");

let failed = 0;
const check = (ok, what) => { if (!ok) { failed++; console.log("FAIL:", what); } };
const group = (title, n, from = 1) => [{ title }, ...Array.from({ length: n }, (_, i) => ({ card: from + i }))];
const show = (cols) => JSON.stringify(cols.map((c) => c.map((e) => e.card ?? (e.continued ? "~" : "#") + e.title)));
const cards = (cols) => cols.map((c) => c.filter((e) => e.card).map((e) => e.card));

// the room
check(homeColumns(390) === 1 && homeColumns(760) === 1, "a phone has more than one column");
check(homeColumns(800) === 1, "a narrow window does not fit two columns of 300px");
check(homeColumns(1000) === 2, "1000px has not two columns: " + homeColumns(1000));
check(homeColumns(1300) === 3 && homeColumns(2560) === 3, "a wide window has not three columns");
check(homeColumns(undefined) === 1, "no width known is not one column");

// one group, all the cards: it fills every column, in order, the heading once
let laid = spread([group("A", 0), group("B", 0), group("C", 7)], 3);
check(JSON.stringify(cards(laid)) === "[[1,2,3],[4,5],[6,7]]", "one group: " + show(laid));
check(show(laid) === '[["#C",1,2,3],["~C",4,5],["~C",6,7]]', "one group, headings: " + show(laid));

// fewer cards than columns: no empty column with a lone heading
laid = spread([group("C", 2)], 3);
check(JSON.stringify(cards(laid)) === "[[1],[2]]", "two cards: " + show(laid));

// two groups, three columns: the longer takes the free one
laid = spread([group("A", 2), group("C", 6, 3)], 3);
check(JSON.stringify(cards(laid)) === "[[1,2],[3,4,5],[6,7,8]]", "two groups: " + show(laid));

// three groups, three columns: one each, as before
laid = spread([group("A", 1), group("B", 4, 2), group("C", 2, 6)], 3);
check(JSON.stringify(cards(laid)) === "[[1],[2,3,4,5],[6,7]]", "three groups: " + show(laid));

// three groups, two columns: neighbours share, the longest column kept short
laid = spread([group("A", 1), group("B", 2, 2), group("C", 5, 4)], 2);
check(JSON.stringify(cards(laid)) === "[[1,2,3],[4,5,6,7,8]]", "three groups in two: " + show(laid));

// a group with two headings keeps each before its own cards, also when it flows on
laid = spread([[{ title: "Mine" }, { card: 1 }, { card: 2 }, { title: "Reviews" }, { card: 3 }, { card: 4 }]], 2);
check(show(laid) === '[["#Mine",1,2],["#Reviews",3,4]]', "a second heading: " + show(laid));
laid = spread([[{ title: "Mine" }, { card: 1 }, { title: "Reviews" }, { card: 2 }, { card: 3 }, { card: 4 }]], 2);
check(show(laid) === '[["#Mine",1,"#Reviews",2],["~Reviews",3,4]]', "a second heading, flowing on: " + show(laid));

// one column: everything in one list, in order
laid = spread([group("A", 1), group("C", 3, 2)], 1);
check(JSON.stringify(cards(laid)) === "[[1,2,3,4]]", "one column: " + show(laid));
check(spread([group("A", 0)], 3).length === 0, "nothing to show has columns");

if (failed) process.exit(1);
console.log("ok");
