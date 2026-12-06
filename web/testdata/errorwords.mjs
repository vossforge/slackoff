// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// An error's row keeps its links in place however long its state is, shows
// the owner's note under the title and says quietly when the mark is only in
// the app; opened, it offers a reply in the alert's thread and a note, both
// behind a quiet press. Run by errorwords_test.go: node web/testdata/errorwords.mjs.

import { readFileSync } from "node:fs";
import { check, done } from "./page.mjs";

const { errors, errorWords } = await import("../static/js/pages.js");
const { state } = await import("../static/js/store.js");
const { newDrawing } = await import("../static/js/parts.js");

const now = new Date().toISOString();
const inChat = { id: "g1", title: "Payment webhook times out", text: "TimeoutError", alerts: [{ time: now, link: "https://chat.example/a", chat: "C0123ABCD/1772360000.000100" }],
  mark: "on_it", markChat: "here", note: "Happens when the provider deploys, every Tuesday around noon, and lasts a while", days: [] };
const elsewhere = { id: "g2", title: "Cart total is negative", text: "ValueError", alerts: [{ time: now, link: "https://sentry.example/1" }], mark: "", reacted: true,
  reaction: { text: "Somebody with a very long name indeed · :white_check_mark: and then some more words" }, days: [] };
state.snap = { app: { mode: "own" }, chat: { cannot: [] }, errors: { readAt: now, groups: [inChat, elsewhere] } };

const texts = (el) => el.querySelectorAll("button").map((b) => b.textContent.trim());
let words = errorWords(inChat);
check(texts(words).includes("Reply in the thread") && texts(words).includes("Edit the note"), "an error raised in the chat: " + texts(words));
check(words.textContent.includes("Your note: " + inChat.note), "the whole note is not shown when opened: " + words.textContent);
check(!texts(errorWords(elsewhere)).some((t) => t.startsWith("Reply")) && texts(errorWords(elsewhere)).includes("Add a note"), "an error from another source: " + texts(errorWords(elsewhere)));
state.snap.chat.cannot = ["reply"];
check(!texts(errorWords(inChat)).some((t) => t.startsWith("Reply")), "a reply without a connector that sends");
state.snap.chat.cannot = [];

// the note opens with its text, to change it or delete it
words.querySelectorAll("button").find((b) => b.textContent.trim() === "Edit the note").click();
check(state.drafts["error-note:g1"] === inChat.note && state.open["error-note:g1"], "the note box does not open with the note");
words = errorWords(inChat);
check(words.querySelector("textarea") && texts(words).includes("Delete"), "the note box: " + texts(words));
state.open["error-note:g1"] = false;

// the row: the state cut short and whole on hover, the note under the title, the mark only here
newDrawing();
const page = errors();
const rows = page.querySelectorAll(".err-row").filter((r) => !r.classList.contains("err-head"));
const row = (id) => rows.find((r) => r.textContent.includes(id === "g1" ? inChat.title : elsewhere.title));
const pill = row("g2").querySelector(".err-state .pill");
check(pill && pill.getAttribute("title") === elsewhere.reaction.text, "a long state has no whole text on hover: " + pill?.getAttribute("title"));
check(row("g1").querySelector(".err-note")?.textContent === "Note: " + inChat.note, "the note is not on the row");
check(row("g1").querySelector(".err-state").textContent.includes("Only in SlackOff"), "the mark only in the app is not said");
check(!row("g2").textContent.includes("Only in SlackOff"), "said where there is no mark");

// the state's cell may shrink and cuts its text: the links beside it stay where they are
const css = readFileSync(new URL("../static/app.css", import.meta.url), "utf8");
const rule = (sel) => (css.match(new RegExp(sel.replace(/[.*]/g, "\\$&") + "\\s*\\{([^}]*)\\}")) || [])[1] || "";
check(rule(".err-state").includes("min-width: 0"), "the state's cell does not shrink");
check(["overflow: hidden", "text-overflow: ellipsis", "max-width: 100%"].every((d) => rule(".err-state .pill").includes(d)), "the state is not cut: " + rule(".err-state .pill"));
done();
