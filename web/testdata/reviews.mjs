// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Every way to a review on Home and in the list of pull requests opens that
// review, though its id is a pull request's name (acme/web#392) with a slash
// and a #; each has a small way to the pull request on its code host; and a
// review that went away meanwhile leaves no dead end. Run by
// reviews_test.go: node web/testdata/reviews.mjs.

import { check, done, snapshot, settle } from "./page.mjs";

const now = new Date().toISOString();
const ready = (id, name) => ({ id, name, state: "ready" });
const asked = { id: "example-org/web#392", repo: "example-org/web", number: 392, author: "mia", title: "Skeleton loaders", explanation: "", description: "",
  head: "pay-40", base: "main", status: "new", time: now, drafts: [], verdict: null, link: "https://github.com/example-org/web/pull/392", host: "GitHub", tickets: [] };
Object.assign(snapshot, {
  capabilities: [ready("assistant", "Assistant"), ready("pulls", "Pull requests")],
  repositories: [{ name: "web", kind: "code", defaultBranch: "main" }],
  reviewRequests: [asked],
  pullRequests: [{ id: "example-org/web#7", host: "GitHub", repo: "example-org/web", number: 7, title: "Fix the cart total", task: "", state: "published", base: "main",
    ci: { state: "none", checks: [] }, reviewers: [], updated: now, link: "https://github.com/example-org/web/pull/7" }],
  derived: { home: { count: 1, chat: [], work: [], reviews: [asked.id], questions: [], approvals: [], messages: [], replies: [], merges: [], problems: [], pulls: ["example-org/web#7"], plans: [] },
    prs: { "example-org/web#7": { text: "Waits for you", turn: "mine", group: "mine" } }, tasks: {}, projects: {}, live: { state: "idle" } },
});

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
const open = async (hash) => { location.hash = hash; store.changed(); await settle(); };

for (const page of ["#/", "#/prs"]) {
  await open(page);
  const links = document.querySelectorAll('a[href^="#/review/"]').map((a) => a.getAttribute("href"));
  check(links.length > 0, `${page} has a way to the review`);
  const out = document.querySelectorAll('a[href^="https://github.com/example-org/web/pull/392"]');
  check(out.some((a) => a.textContent === "↗"), `${page}: the review request has a small way to the code host`);
  for (const href of new Set(links)) {
    await open(href);
    const text = document.body.textContent;
    check(text.includes("Skeleton loaders") && !text.includes("no longer"), `${page}: ${href} opens the review, not "${text.slice(0, 80)}"`);
  }
}
await open("#/");
check(document.querySelectorAll('a[href="https://github.com/example-org/web/pull/7"]').some((a) => a.textContent === "↗"), "a pull request on Home has its way to the code host");

// answered on the code host since: the page says so in a line and keeps the way there
store.state.snap.reviewRequests = [];
store.state.snap.derived.home.reviews = [];
await open("#/review/" + encodeURIComponent(asked.id));
const gone = document.body.textContent;
check(gone.includes("It no longer waits for your review."), "a review that went away says so: " + gone.slice(0, 120));
check(document.querySelectorAll('a[href="https://github.com/example-org/web/pull/392"]').length === 1, "and leads to the pull request on its code host");
done();
