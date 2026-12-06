// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A reviewer's open comments stand in the code, at their line, each with
// what was said before it; above the code a quiet list says who wrote what
// and that it waits for the owner's reply, and "next" goes from one to the
// next in the order of the code. A comment on no line shown here keeps its
// file and its link. The file tree gets a count for each
// path. Run by threadsinline_test.go: node web/testdata/threadsinline.mjs.

import { check, done, snapshot, settle, serving } from "./page.mjs";

const at = new Date(Date.now() - 2 * 3600_000).toISOString();
const th = (id, file, line, text, earlier) => ({ id, pr: "pr-4", person: "sam-okoro", text, file, line, status: "open", time: at, link: "https://example.com/c/" + id, draftReply: "", ownerReply: "", earlier });
snapshot.pullRequests = [{ id: "pr-4", host: "GitHub", repo: "example-org/shop", number: 4, title: "Count the cart again", yours: true, state: "changes", link: "https://example.com/pr/4" }];
snapshot.reviewerThreads = [
  th("t-b", "src/tax.go", 3, "And here?"),
  th("t-a2", "src/cart.go", 12, "Still zero?", [{ person: "sam-okoro", text: "Why start from zero?", time: at }, { person: "ada", text: "The old <i>total</i> was wrong.", time: at }]),
  th("t-a1", "src/cart.go", 11, "Name this better"),
  th("t-old", "src/gone.go", 0, "This went away"),
];
snapshot.capabilities.push({ id: "pulls", state: "ready", name: "Pull requests" });
snapshot.derived.prs = { "pr-4": { text: "sam-okoro asked for changes", turn: "mine" } };
const lines = (...n) => n.map((x) => ({ kind: "add", old: 0, new: x, text: "x := " + x }));
const diff = { files: [{ name: "src/cart.go", added: 2, removed: 0, lines: lines(11, 12) }, { name: "src/tax.go", added: 1, removed: 0, lines: lines(3) }] };
serving((path) => (path.startsWith("api/diff") ? diff : path.startsWith("api/conversation") ? { state: "idle", turns: [] } : undefined));

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const work = await import("../static/js/work.js");
location.hash = "#/changes/pr-4";
store.changed();
await settle();
await settle();

const text = document.body.textContent;
const line = document.querySelector(".comments-line");
check(line?.textContent.includes("4 open comments · waiting for your reply"), "it says how many and who waits: " + line?.textContent);
const said = line?.querySelectorAll(".said").map((li) => li.textContent) || [];
check(said.length === 4 && said[0].startsWith("sam-okoro: Name this better") && said[1].startsWith("sam-okoro: Still zero?") && said[2].startsWith("sam-okoro: And here?"),
  "each comment is listed with who wrote it, in the order of the code (lost once, when the list became a count): " + said);
check(line?.querySelectorAll(".said a").some((a) => a.textContent === "see" && a.getAttribute("href") === "#/changes/pr-4?thread=t-a1"), "see goes to the comment in the code");
check(said[3]?.includes("sam-okoro: This went away") && said[3]?.includes("src/gone.go"), "a comment on no shown line keeps its file: " + said[3]);
const boxes = document.querySelectorAll(".under.thread").map((b) => b.getAttribute("id"));
check(["thread-t-a1", "thread-t-a2", "thread-t-b"].every((id) => boxes.includes(id)) && !boxes.includes("thread-t-old"), "each comment under its line: " + boxes);
const a2 = document.querySelectorAll(".under.thread").find((b) => b.getAttribute("id") === "thread-t-a2");
check(a2?.textContent.indexOf("Why start from zero?") < a2?.textContent.indexOf("The old <i>total</i> was wrong.") &&
  a2?.textContent.indexOf("The old <i>total</i> was wrong.") < a2?.textContent.indexOf("Still zero?"), "what was said before, in order, then the last word: " + a2?.textContent);
check(!a2?.querySelector("i"), "nothing a reviewer wrote becomes markup");

const next = line?.querySelectorAll("button").find((b) => b.textContent === "next ›");
const seen = [];
for (let i = 0; i < 4; i++) { next.click(); seen.push(store.state.nextThread["pr-4"]); }
check(seen.join() === "t-a1,t-a2,t-b,t-a1", "next goes through them in the order of the code, then round again: " + seen);

const count = work.commentsUnder(snapshot.reviewerThreads);
check(count("src/cart.go") === 2 && count("src/tax.go") === 1 && count("src") === 4 && count("src/") === 4 && count("lib") === 0, "a count for a file and for a folder");

done();
