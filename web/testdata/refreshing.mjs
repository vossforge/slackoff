// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The refresh button spins the moment it is pressed, not only once the
// server says it is reading again; it stops when the reading is over or
// when the server refuses. Run by choices_test.go: node web/testdata/refreshing.mjs.

import { check, done, snapshot, serving, settle } from "./page.mjs";

const store = await import("../static/js/store.js");
const { refreshButton } = await import("../static/js/parts.js");
const { state } = store;
state.snap = structuredClone(snapshot);

// the server answers when the test says so, with chat.looking as given, or refuses
let reply = null;
serving((path) => (path === "api/action" ? new Promise((r) => { reply = r; }) : undefined));
const answered = async (looking) => { reply({ snapshot: { ...state.snap, chat: { ...state.snap.chat, looking } } }); await settle(); };
const spinning = () => refreshButton().className.includes("spinning");

// pressed: it spins before the server has answered
refreshButton().on.click[0]();
check(spinning(), "it spins at once");
check(refreshButton("Refresh context").textContent === "Reading…", "the words say it is reading");
// the server says it is reading: it goes on spinning until the reading is over
await answered(true);
check(spinning(), "it spins while the server reads");
state.snap.chat.looking = false;
check(!spinning(), "it stops once the reading is over");
// any block still read keeps it spinning; each block says so itself
const { readingNow, readingMark } = await import("../static/js/parts.js");
state.snap.reading = { tracker: true };
check(spinning() && readingNow("tracker") && !readingNow("code"), "the tracker still reads");
check(readingMark("tracker")?.textContent.includes("reading…") && readingMark("code") == null, "only the block being read says reading…");
state.snap.reading = {};
check(!spinning(), "it stops once every block has landed");

// the reading was over by the time the server answered: it stops
refreshButton().on.click[0]();
check(spinning(), "it spins again at once");
await answered(false);
check(!spinning(), "it stops when the answer says the reading is over");

// the server refuses: it stops, and the error is said as before
serving((path) => (path === "api/action" ? undefined : undefined));
refreshButton().on.click[0]();
check(spinning(), "it spins before the refusal");
await settle();
check(!spinning(), "it stops when the server refuses");
check(state.notices.some((n) => n.kind === "error" || n.type === "error" || JSON.stringify(n).includes("refused")), `the error is said: ${JSON.stringify(state.notices)}`);

done();
