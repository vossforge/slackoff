// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A review asked of a team the owner is in is shown apart and quietly: on
// Home only as "1 asked of your team", in the list of pull requests in its
// own closed "Asked of your team" fold, marked "your team". Reviews that
// could not be read say so in one calm line, not as none. Run by
// askedteam_test.go: node web/testdata/askedteam.mjs.

import { check, done, snapshot, settle } from "./page.mjs";

const now = new Date().toISOString();
const ask = (n, title, extra = {}) => ({ id: "example-org/web#" + n, repo: "example-org/web", number: n, author: "mia", title, explanation: "", description: "",
  head: "b" + n, base: "main", status: "new", time: now, drafts: [], verdict: null, link: "https://github.com/example-org/web/pull/" + n, host: "GitHub", tickets: [], ...extra });
const mine = ask(392, "Skeleton loaders"), team = ask(393, "Rename the cart", { forTeam: true });
Object.assign(snapshot, {
  capabilities: [{ id: "assistant", state: "ready", name: "Assistant" }, { id: "pulls", state: "ready", name: "Pull requests" }],
  reviewRequests: [mine, team],
  codeHost: { readAt: now, names: "GitHub" },
  derived: { home: { count: 1, chat: [], work: [], reviews: [mine.id], questions: [], approvals: [], messages: [], replies: [], merges: [], problems: [], pulls: [], plans: [] },
    prs: {}, tasks: {}, projects: {}, live: { state: "idle" } },
});

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const open = async (hash) => { location.hash = hash; store.changed(); await settle(); return document.body.textContent; };

let text = await open("#/");
check(text.includes("Skeleton loaders") && !text.includes("Rename the cart"), "Home shows the review asked in person, not the team's as a card: " + text.slice(0, 400));
const line = document.querySelector(".asked-line");
check(line?.textContent === "1 asked of your team" && line.querySelector("a")?.getAttribute("href") === "#/prs", "the team's are one quiet way to the list: " + line?.textContent);

text = await open("#/prs");
const folds = document.querySelectorAll("details").map((d) => d.querySelector("summary")?.textContent || "");
check(folds.some((f) => f.includes("Asked for your review") && f.includes("1")), "the review asked in person has its own block: " + folds);
check(folds.some((f) => f.includes("Asked of your team") && f.includes("your team")), "the team's wait in their own fold: " + folds);
store.state.open["prs:team"] = true;
text = await open("#/prs");
check(text.includes("Rename the cart") && text.includes("asked of your team") && text.includes("Your team's review"), "opened, it is marked as the team's: " + text);

store.state.snap.reviewRequests = [];
store.state.snap.derived.home.reviews = [];
store.state.snap.codeHost.asked = "The reviews asked of you could not be read from GitHub this time.";
text = await open("#/prs");
check(text.includes("could not be read from GitHub") && !text.includes("nobody is asking for your review"), "a read that failed says so, and does not say nobody asks: " + text);
text = await open("#/");
check(text.includes("Your review is asked") && text.includes("could not be read from GitHub"), "Home says it under the reviews' heading: " + text.slice(0, 400));
done();
