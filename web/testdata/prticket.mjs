// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A pull request opened from the list says on one quiet line at its top the
// ticket it is for: the key, to its task in the app when it has one, a "↗" to
// the tracker, and the task's title. A ticket that is no task still opens in
// the tracker. Run by prticket_test.go: node web/testdata/prticket.mjs.

import { check, done, snapshot, settle, serving } from "./page.mjs";

snapshot.capabilities.push({ id: "pulls", state: "ready", name: "Pull requests" });
snapshot.tasks = [{ key: "SHOP-7", project: "shop", title: "Round the tax", stage: 3, link: "https://tracker.example.com/browse/SHOP-7" }];
snapshot.pullRequests = [
  { id: "pr-4", host: "GitHub", repo: "example-org/shop", number: 4, title: "Round the tax at the end", yours: true, state: "open", task: "SHOP-7", link: "https://example.com/pr/4" },
  { id: "pr-5", host: "GitHub", repo: "example-org/shop", number: 5, title: "OPS-3: tidy the logs", yours: true, state: "open", link: "https://example.com/pr/5" },
  { id: "pr-6", host: "GitHub", repo: "example-org/shop", number: 6, title: "Tidy", yours: true, state: "open", link: "https://example.com/pr/6" },
];
snapshot.ticketLinks = { "OPS-3": "https://tracker.example.com/browse/OPS-3" };
snapshot.derived.prs = { "pr-4": { turn: "mine", text: "", tickets: ["SHOP-7", "OPS-3"] }, "pr-5": { turn: "mine", text: "", tickets: ["OPS-3"] }, "pr-6": { turn: "mine", text: "" } };
snapshot.derived.tasks = { "SHOP-7": { turn: "mine", column: 3, text: "", actions: [], pulls: [] } };
serving((path) => (path.startsWith("api/diff") ? { files: [] } : path.startsWith("api/conversation") ? { state: "idle", turns: [] } : undefined));

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const open = async (id) => { location.hash = "#/changes/" + id; store.changed(); await settle(); await settle(); return document.querySelector(".ticket-line"); };

let line = await open("pr-4");
const links = line?.querySelectorAll("a").map((a) => a.textContent + " " + a.getAttribute("href")) || [];
check(line?.textContent.startsWith("SHOP-7") && line?.textContent.includes("· Round the tax"), "the ticket and its title head the page: " + line?.textContent);
check(links.includes("SHOP-7 https://tracker.example.com/browse/SHOP-7") && !links.some((l) => l.startsWith("↗")), "the key itself opens the tracker, no ↗ beside it: " + links);
check(/also\s+OPS-3/.test(line?.textContent || ""), "another ticket it is for is named: " + line?.textContent);

line = await open("pr-5");
const out = line?.querySelectorAll("a").map((a) => a.getAttribute("href")) || [];
check(line?.textContent.startsWith("OPS-3") && out.includes("https://tracker.example.com/browse/OPS-3") && !out.includes("#/task/OPS-3"),
  "a ticket that is no task opens in the tracker only: " + line?.textContent + " " + out);

check(!(await open("pr-6")), "a pull request for no ticket has no such line");
done();
