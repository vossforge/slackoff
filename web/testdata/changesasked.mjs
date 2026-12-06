// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A reviewer asked for changes: Home says what, short (the review's words,
// the first two comments, how many more), and the pull request's page has
// all of it: each open conversation with its place, its code, every comment
// and the way to it on the code host. All of it is plain text. Run by
// changesasked_test.go: node web/testdata/changesasked.mjs.

import { draw, check, done, snapshot, settle } from "./page.mjs";

const at = new Date(Date.now() - 3 * 3600_000).toISOString();
const said = (person, text) => ({ person, text, time: at, link: "https://example.com/c/" + person });
const thread = (n, ...comments) => ({ id: "t" + n, file: "src/cart.go", line: 10 + n, code: "+\ttotal := 0\n+\tfor _, x := range items {", comments, link: "https://example.com/t" + n });
snapshot.pullRequests = [{
  id: "pr-9", host: "GitHub", repo: "example-org/shop", number: 9, title: "Count the cart again", yours: true, state: "changes", link: "https://example.com/pr/9",
  changesAsked: {
    person: "sam-okoro", time: at, summary: "Two things before it goes in.\nSee below.", link: "https://example.com/review/1",
    threads: [thread(1, said("sam-okoro", "Why start from zero here?"), said("ada", "The old total was wrong.")),
      thread(2, said("sam-okoro", "<b>Name</b> this better")), thread(3, said("sam-okoro", "A test, please"))],
  },
}];
snapshot.capabilities.push({ id: "pulls", state: "ready", name: "Pull requests" });
snapshot.derived.prs = { "pr-9": { text: "sam-okoro asked for changes", turn: "mine" } };
snapshot.derived.home = { count: 1, chat: [], work: [], reviews: [], questions: [], approvals: [], messages: [], replies: [], merges: [], problems: [], plans: [], pulls: ["pr-9"], order: [{ kind: "pull", id: "pr-9" }] };

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
location.hash = "#/";
store.changed();
await settle();

const card = document.querySelectorAll(".row-item").find((c) => c.textContent.includes("Count the cart again"));
if (!card) { console.log("FAIL: no card for the pull request", document.body.textContent.slice(0, 400)); process.exit(1); }
const words = card.textContent;
check(words.includes("sam-okoro asked for changes"), "the card says who asked: " + words);
check(words.includes("3 hours ago"), "the card says when: " + words);
check(words.includes("“Two things before it goes in.\nSee below.”"), "the card quotes the review: " + words);
check(words.includes("src/cart.go:11") && words.includes("Why start from zero here?"), "the first comment, with its place: " + words);
check(words.includes("<b>Name</b> this better"), "the second comment, as plain text: " + words);
check(!words.includes("A test, please") && words.includes("1 more"), "the rest is counted, not shown: " + words);
check(!card.querySelector("b"), "nothing a reviewer wrote becomes markup");

location.hash = "#/changes/pr-9";
store.changed();
await settle();

const box = document.querySelectorAll(".group").find((b) => b.textContent.startsWith("What was asked"));
if (!box) { console.log("FAIL: the page has no box for the review", document.body.textContent.slice(0, 400)); process.exit(1); }
const page = box.textContent;
check(page.includes("sam-okoro · 3 hours ago"), "the page says who asked and when: " + page);
check(page.includes("Two things before it goes in.\nSee below."), "the page has the review's words: " + page);
for (const w of ["Why start from zero here?", "The old total was wrong.", "<b>Name</b> this better", "A test, please"]) check(page.includes(w), "the page has every comment: " + w);
check(box.querySelectorAll(".ask-thread").length === 3, "one block for each conversation");
check(box.querySelectorAll("pre")[0]?.textContent === "+\ttotal := 0\n+\tfor _, x := range items {", "the code above the comment, as it is");
const links = box.querySelectorAll("a").map((a) => a.getAttribute("href"));
check(["https://example.com/review/1", "https://example.com/t1", "https://example.com/t3"].every((l) => links.includes(l)), "each conversation links to the code host: " + links);
check(!box.querySelector("b"), "nothing a reviewer wrote becomes markup on the page");

done();
