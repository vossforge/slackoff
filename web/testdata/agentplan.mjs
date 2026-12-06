// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// An agent its plan keeps from working says so on Settings in one warning
// line, with what to do and where; nothing shows while all is fine. Run by
// agentplan_test.go: node web/testdata/agentplan.mjs.

import { check, done } from "./page.mjs";

const { planLine, planState } = await import("../static/js/setup.js");
const { clock } = await import("../static/js/dom.js");

const soon = new Date(Date.now() + 2 * 3600e3).toISOString();
const text = (el) => el?.textContent ?? "";

check(planLine({ id: "codex", signed: "yes" }) === null, "a warning while all is fine");
const limit = planLine({ id: "codex", signed: "yes", plan: { kind: "limit", say: "Usage limit", until: soon, fix: "It works again after the reset.", link: "https://example.test/usage", label: "Open usage" } });
check(text(limit) === `! Usage limit until ${clock(soon)}. It works again after the reset. Open usage ↗`, `the limit says ${JSON.stringify(text(limit))}`);
check(limit?.attrs?.class === "warn small" || /warn/.test(limit?.className || limit?.getAttribute?.("class") || ""), "the limit is not in the warning style");
const ended = planLine({ id: "claude-code", signed: "claude.ai", plan: { kind: "plan", say: "Subscription ended", fix: "Renew the plan to keep working." } });
check(text(ended) === "! Subscription ended. Renew the plan to keep working.", `the ended plan says ${JSON.stringify(text(ended))}`);
check(planLine({ id: "codex", signed: "yes", plan: { kind: "limit", say: "Usage limit", until: new Date(Date.now() - 60e3).toISOString(), fix: "" } }) === null, "a limit that has reset still warns");
check(planLine({ id: "codex", signed: "none", plan: { kind: "signin", say: "Signed out", fix: "Sign in again." } }) === null, "signed out is said twice");
check(planState({ say: "Out of credits" }) === "Out of credits", "the short state");
done();
