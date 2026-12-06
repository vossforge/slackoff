// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// 👀 or ⏳ on a message: the owner is on it, the card stays and says so in one
// quiet line; another reaction says what it was. Run by looking_test.go.

import { check, done, snapshot, settle } from "./page.mjs";

const now = new Date().toISOString();
const ready = (id, name) => ({ id, name, state: "ready" });
const msg = (id, who, more) => ({ id, who, kind: "wants_reply", where: "#web", time: now, text: "Can you look at it?", link: "", ...more });
Object.assign(snapshot, {
  capabilities: [ready("assistant", "Assistant"), ready("chat", "Chat")],
  chat: { items: [
    msg("m1", "Elif Kaya", { looking: true }), // 👀 put in the chat itself
    msg("m2", "Viktor Lang", { reaction: "👀", looking: true }), // 👀 from the app
    msg("m3", "Mia Example", {}),
  ], lookedAt: now },
  derived: { home: { count: 3, chat: ["m1", "m2", "m3"], work: [], reviews: [], questions: [], approvals: [], messages: [], replies: [], merges: [], problems: [], pulls: [], plans: [] },
    prs: {}, tasks: {}, projects: {}, live: { state: "idle" } },
});

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
location.hash = "#/";
store.changed();
await settle();

const text = document.body.textContent;
check((text.match(/You're looking 👀/g) || []).length === 2, "both looked-at messages say so once each: " + text.slice(0, 300));
check(!text.includes("You reacted 👀"), "👀 is not told as an answer");
check(text.includes("Mia Example"), "a message without a reaction is shown as before");
done();
