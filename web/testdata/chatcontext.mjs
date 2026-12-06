// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A chat message opens to the conversation around it, read when it is
// opened: "Reading…" meanwhile, the messages as plain text, and one short
// line with Try again when the read fails. Run by chatcontext_test.go:
// node web/testdata/chatcontext.mjs.

import { check, done, settle, serving, served } from "./page.mjs";

const pages = await import("../static/js/pages.js");
const { newDrawing } = await import("../static/js/parts.js");
const conversation = (c) => { newDrawing(); return pages.conversation(c); }; // one drawing of the page
const { state, setChatPoll } = await import("../static/js/store.js");
setChatPoll(1);

const c = { id: "C0123ABCD/1772358000.000100", who: "Mia Example" };
state.open["chat-context:" + c.id] = true;
const html = "<img src=x onerror=alert(1)>";
let reads = 0, fail = false;
serving((path) => {
  if (!path.startsWith("api/chat?")) return undefined;
  reads++;
  if (fail) return undefined; // the stand-in server answers 404
  if (reads < 3) return { id: c.id, reading: true, messages: [] };
  return { id: c.id, thread: true, messages: [
    { who: "You", mine: true, time: "2026-03-01T09:00:00Z", text: "It is in review." },
    { who: "Mia Example", this: true, time: "2026-03-01T09:40:00Z", text: "Does it go out today?\n" + html },
  ] };
});

let shown = conversation(c);
check(shown.textContent.includes("Reading…"), `while reading: ${shown.textContent}`);
for (let i = 0; i < 20 && state.chats[c.id]?.reading; i++) await settle();
check(reads === 3, `asked ${reads} times`);
check(served.some((s) => s.path === "api/chat?id=C0123ABCD%2F1772358000.000100"), "the id is not sent encoded");
shown = conversation(c);
const lines = shown.querySelectorAll(".chat-line");
check(lines.length === 2, `${lines.length} messages shown`);
check(lines[0].classList.contains("mine") && lines[1].classList.contains("this"), "the owner's own and the message itself are not marked");
check(lines[1].textContent.includes(html) && !shown.querySelector("img"), "the text is not shown as text");

// A failure: one short line, and Try again reads it again from the chat.
fail = true;
state.chats[c.id] = undefined;
conversation(c);
for (let i = 0; i < 20 && !state.chats[c.id]?.error; i++) await settle();
shown = conversation(c);
check(shown.textContent.includes("Could not read the conversation"), `after a failure: ${shown.textContent}`);
fail = false;
reads = 2;
const before = served.length;
shown.querySelector("button").click();
for (let i = 0; i < 20 && !state.chats[c.id]?.messages?.length; i++) await settle();
check(served[before]?.path.endsWith("&fresh=1"), `Try again asked ${served[before]?.path}`);
check(conversation(c).querySelectorAll(".chat-line").length === 2, "Try again did not show the messages");
done();
