// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// An opened error says its message once, and the test data's errors say
// all a source can: where, which service, first and last seen. Run by
// errordetail_test.go: node web/testdata/errordetail.mjs.

import { readFileSync } from "node:fs";
import { check, done } from "./page.mjs";

const { errorMessage, errorDetails } = await import("../static/js/pages.js");

// the cases
const line = "ERROR payment: provider call timed out after 10s";
const cases = [
  ["the message is the error's line", line, { message: line, stack: "payments/client.go:88 in Charge" }, "", "payments/client.go:88 in Charge"],
  ["the stack starts with the message", line, { message: line, stack: line + "\n    at charge (pay.js:3:1)" }, "", "    at charge (pay.js:3:1)"],
  ["the stack starts with the line, no message", line, { stack: line + "\n    at charge (pay.js:3:1)" }, "", "    at charge (pay.js:3:1)"],
  ["a message of its own", "payment failed", { message: line, stack: "payments/client.go:88 in Charge" }, line, "payments/client.go:88 in Charge"],
  ["a message of its own, and a stack that starts with it", "payment failed", { message: line, stack: line + "\npayments/client.go:88" }, line, "payments/client.go:88"],
  ["a stack that is only the message", line, { message: line, stack: line + "\n" }, "", ""],
  ["no detail", line, undefined, "", ""],
];
for (const [what, text, d, message, stack] of cases) {
  const got = errorMessage(text, d);
  check(got.message === message && got.stack === stack, `${what}: ${JSON.stringify(got)}`);
}

// the test data's errors, opened
const seed = JSON.parse(readFileSync(new URL("../../internal/mock/seed.json", import.meta.url), "utf8"));
const now = new Date().toISOString();
const groups = JSON.parse(JSON.stringify(seed.errors.groups, (_, v) => (typeof v === "string" && /^@[-+]\d+[mhd]$/.test(v) ? now : v)));
check(groups.length >= 3, "the test data has errors");
const times = (all, part) => all.split(part).length - 1;
for (const g of groups) {
  const text = errorDetails(g).textContent;
  check(times(text, g.text) === 1, `${g.id}: its message is said ${times(text, g.text)} times:\n${text}`);
  for (const k of ["Where", "Service", "Environment", "First seen", "Last seen", "Count"]) check(text.includes(k + ": "), `${g.id}: no ${k}`);
  check(!text.includes("No details from"), `${g.id}: no details`);
}
done();
