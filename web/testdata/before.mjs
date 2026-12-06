// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A message shows what was said with the person just before it: one quiet
// line, the thread behind a closed toggle, and nothing at all when nothing
// was said. Run by before_test.go: node web/testdata/before.mjs.

import { check, done, snapshot, settle } from "./page.mjs";

const now = new Date().toISOString();
const ready = (id, name) => ({ id, name, state: "ready" });
const msg = (id, who, before) => ({ id, who, kind: "wants_reply", where: "#web", time: now, text: "Can you look at it?", link: "", before });
Object.assign(snapshot, {
  capabilities: [ready("assistant", "Assistant"), ready("chat", "Chat")],
  chat: { items: [
    msg("m1", "Elif Kaya", { you: "Is the PR ready?", asked: true, them: "Almost, the tests run.",
      thread: [{ who: "Elif Kaya", text: "Pushed it." }, { mine: true, text: "Is the PR ready?" }, { who: "Elif Kaya", text: "Almost, the tests run." }] }),
    msg("m2", "Viktor Lang", { you: "Dark mode comes next quarter." }),
    { ...msg("m3", "Mia Example"), count: 3 },
  ], lookedAt: now, more: 4 },
  derived: { home: { count: 3, chat: ["m1", "m2", "m3"], work: [], reviews: [], questions: [], approvals: [], messages: [], replies: [], merges: [], problems: [], pulls: [], plans: [] },
    prs: {}, tasks: {}, projects: {}, live: { state: "idle" } },
});

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
location.hash = "#/";
store.changed();
await settle();

const text = document.body.textContent;
check(text.includes("You asked: Is the PR ready? · They answered: Almost, the tests run."), "the question and its answer are one line: " + text.slice(0, 200));
check(text.includes("You wrote: Dark mode comes next quarter.") && !text.includes("You wrote: Dark mode comes next quarter. · They"), "what the owner wrote, with no answer, is one line");
check((text.match(/You (asked|wrote): /g) || []).length === 2, "a message with nothing before shows nothing");
const folds = document.querySelectorAll("details").filter((d) => d.textContent.includes("You asked:"));
check(folds.length === 1 && !folds[0].open, "the thread is behind one closed toggle");
check(!text.includes("Pushed it."), "the thread is not shown until it is opened");
// messages in a row taken into one say how many, quietly; past the cap, how many more wait
check((text.match(/\d messages(?! from)/g) || []).join() === "3 messages", "three messages in a row say so once: " + text.slice(0, 300));
check(text.includes("· +4 more"), "past the cap the look says how many more wait");
done();
