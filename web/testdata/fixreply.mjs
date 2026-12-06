// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A reply the assistant drafted after a fix never goes out before the fix:
// while the fix is only in the task's folder, the reply says so in a few
// quiet words and its one primary button pushes the fix and posts the reply
// together, after the owner confirms. Once the fix is pushed, the state is
// gone and the reply is published as usual. Run: node web/testdata/fixreply.mjs.

import { check, done, snapshot, settle, serving, served } from "./page.mjs";

const make = document.createElement;
document.createElement = (t) => {
  const e = make(t);
  if (t === "dialog") {
    e.showModal = () => { e.isOpen = true; };
    e.close = () => { e.isOpen = false; document.body.children = document.body.children.filter((c) => c !== e); };
  }
  return e;
};

const at = new Date(Date.now() - 2 * 3600_000).toISOString();
const th = { id: "t-1", pr: "pr-4", person: "sam-okoro", text: "Why round here?", file: "src/cart.go", line: 11, status: "open", time: at,
  link: "https://example.com/c/1", draftReply: "Rounded once, at the end.", fixPending: true, ownerReply: "" };
snapshot.pullRequests = [{ id: "pr-4", host: "GitHub", repo: "example-org/shop", number: 4, title: "Count the cart again", yours: true, state: "changes",
  head: "task/round", task: "T-1", unpublished: "ready", link: "https://example.com/pr/4" }];
snapshot.reviewerThreads = [th];
snapshot.capabilities.push({ id: "pulls", state: "ready", name: "Pull requests" });
snapshot.derived.prs = { "pr-4": { text: "sam-okoro asked for changes", turn: "mine" } };
const diff = { files: [{ name: "src/cart.go", added: 1, removed: 0, lines: [{ kind: "add", old: 0, new: 11, text: "x := 11" }] }] };
serving((path) => (path.startsWith("api/diff") ? diff : path.startsWith("api/conversation") ? { state: "idle", turns: [] } : path.startsWith("api/action") ? {} : undefined));

await import("../static/js/app.js");
const store = await import("../static/js/store.js");
location.hash = "#/changes/pr-4";
store.changed();
await settle();
await settle();

const box = () => document.querySelectorAll(".under.thread").find((b) => b.getAttribute("id") === "thread-t-1");
const buttons = (el) => el?.querySelectorAll("button") || [];
let said = box()?.textContent || "";
check(said.includes("fix not pushed yet"), "the reply does not say its fix is not pushed: " + said);
check(!said.includes("Publish as it is"), "the reply can go out without its fix: " + said);
const primary = buttons(box()).filter((b) => b.className.includes("primary"));
check(primary.length === 1 && primary[0].textContent === "Push fix and reply", "one primary action that pushes and replies: " + primary.map((b) => b.textContent));

const before = served.length;
primary[0]?.click();
await settle();
const sheet = document.querySelectorAll("dialog").at(-1);
check(!!sheet && served.length === before, "pushed without the owner's confirmation");
check(sheet?.textContent.includes("task/round") && sheet?.textContent.includes("Rounded once, at the end."), "the confirmation names the branch and the reply: " + sheet?.textContent);
buttons(sheet).find((b) => b.textContent === "Push and reply")?.click();
await settle();
const sent = served.slice(before).filter((s) => s.body).map((s) => JSON.parse(s.body));
check(sent.some((b) => JSON.stringify(b).includes('"type":"thread.pushReply"') && JSON.stringify(b).includes("Rounded once, at the end.")), "the push and the reply were not asked for together: " + JSON.stringify(sent));
check(!sent.some((b) => JSON.stringify(b).includes("thread.publish")), "the reply was posted on its own: " + JSON.stringify(sent));

// pushed: the quiet state is gone, and the reply is published as usual
snapshot.reviewerThreads = [{ ...th, fixPending: false }];
snapshot.pullRequests = [{ ...snapshot.pullRequests[0], unpublished: "" }];
store.state.snap = snapshot;
store.changed();
await settle();
said = box()?.textContent || "";
check(!said.includes("not pushed") && !said.includes("Push fix"), "the state stays after the push: " + said);
check(buttons(box()).some((b) => b.textContent === "Publish as it is"), "a pushed fix's reply is published as usual: " + said);

done();
