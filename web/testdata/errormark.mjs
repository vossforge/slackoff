// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A mark on an error shows pressed at once, before the server answers; a
// refusal puts it back and says why. Run by errormark_test.go:
// node web/testdata/errormark.mjs.

import { check, done, settle } from "./page.mjs";

const { markError } = await import("../static/js/pages.js");
const { state } = await import("../static/js/store.js");

const group = { id: "fed0c516c509", title: "Database connections run out", text: "", alerts: [{ time: new Date().toISOString() }], mark: "" };
state.snap = { errors: { groups: [group] } };
state.notices = [];

let answer;
globalThis.fetch = (path) => new Promise((resolve) => { answer = resolve; check(path === "api/action", `sent to ${path}`); });

const pressed = markError(group, "on_it");
check(group.mark === "on_it", `before the server answers, the mark is ${JSON.stringify(group.mark)}`);
answer({ ok: false, status: 409, json: async () => ({ message: "This error is not there anymore" }) });
await pressed;
await settle();
check(group.mark === "", `after a refusal, the mark is ${JSON.stringify(group.mark)}`);
check(state.notices.some((n) => n.kind === "error" && n.text === "This error is not there anymore"), `the refusal is not said: ${JSON.stringify(state.notices)}`);
done();
