// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// "My pull requests" and the changes of one say what the browser client
// says for the same snapshot.

import XCTest
@testable import Slackoff

final class PullsPageTests: XCTestCase {
    private let page = PullsPage(Fixture.snapshot, now: Fixture.now)

    func testTheOpenOnesStandByWhatHappensNext() {
        XCTAssertEqual(page.summary, "5 of 10 wait for you. The rest is with reviewers or the assistant.")
        XCTAssertNil(page.nothing)
        XCTAssertEqual(page.groups.map(\.title), ["Failing checks or a conflict", "Needs you", "Ready to merge", "Waiting for others",
                                                 "The assistant is on it", "Local, not published yet", "Asked for your review"])
        XCTAssertEqual(page.groups.map { $0.rows.map(\.id) }, [
            ["lantern/api#398"],
            ["lantern/api@agent/LAN-204-saved-cards", "lantern/docs@agent/LAN-204-saved-cards", "lantern/web#388"],
            ["lantern/api#405"],
            ["lantern/docs#77", "lantern/api#412"],
            ["lantern/web@agent/LAN-211-guest-checkout", "lantern/search@agent/LAN-219-typos"],
            ["lantern/search@agent/LAN-221-synonyms"],
            ["review:rr2"],
        ])
        XCTAssertEqual(page.groups.map(\.open), [true, true, true, false, false, false, true], "what needs the owner is open from the start")
        XCTAssertEqual(page.groups.map(\.note), ["waits for you", "waits for you", "waits for you", "", "", "", "waits for you"])
        XCTAssertEqual(page.groups.map(\.wrong), [true, false, false, false, false, false, false])
        XCTAssertFalse(page.groups.flatMap(\.rows).contains { $0.id == "lantern/web#371" }, "what is merged is not listed")
    }

    func testARowSaysWhatItIsWhereItLivesAndWhatHappensNext() {
        XCTAssertEqual(page.groups[2].rows[0], PullRow(
            id: "lantern/api#405", title: "Fix the one-cent bug accounting found", badge: "Approved", checks: "✓ checks passed",
            facts: ["lantern/api #405", "code", "updated 1 day ago"], next: "Approved; ready to merge · Mira Okafor approved", to: .changes("lantern/api#405"), out: "https://code.example.test/lantern/api/pull/405",
            keys: [KeyLink(key: "LAN-187", to: .task("LAN-187"), tracker: "https://tracker.example.test/LAN-187")],
            // ready to merge: its button is on the row, the one the page of the pull request has
            merge: Fixture.snapshot.mergeOffer(Fixture.snapshot.pullRequests.first { $0.id == "lantern/api#405" }!)))
        let failing = page.groups[0].rows[0]
        XCTAssertEqual(failing.checks, "✕ checks failing")
        XCTAssertTrue(failing.checksFail)
        XCTAssertTrue(failing.wrong)
        XCTAssertEqual(failing.next, "Checks are failing · Jonas Weber has not answered")
        let local = page.groups[1].rows[0]
        XCTAssertEqual(local.badge, "Local")
        XCTAssertEqual(local.checks, "", "a local branch has no checks to speak of")
        XCTAssertEqual(local.facts, ["lantern/api · local branch", "code", "updated 3 hours ago"])
        XCTAssertEqual(local.keys.first?.to, .task("LAN-204"), "the key leads to its task")
        XCTAssertEqual(page.groups[1].rows[2].next, "Reply to Priya Raman · 6 hours · Tomas Lind has not answered, Priya Raman commented")
        XCTAssertEqual(page.groups[6].rows[0], PullRow(
            id: "review:rr2", title: "Skeleton loaders instead of the eternal spinner",
            facts: ["Elif Kaya", "lantern/web #392", "main ← grid-skeletons", "asked 3 hours ago"], next: "not started", to: .review("rr2"), out: "https://code.example.test/lantern/web/pull/392"))
    }

    func testWhatToBeCarefulAboutIsSaid() {
        let other = PullsPage(Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            pulls[3]["base"] = "release"
            pulls[3]["baseWarning"] = "the base branch is gone"
            tree["pullRequests"] = pulls
        }, now: Fixture.now)
        XCTAssertEqual(other.groups[2].rows[0].warnings, ["merges into release", "the base branch is gone"])

        let empty = PullsPage(Fixture.changed { $0["pullRequests"] = [[String: Any]](); $0["reviewRequests"] = [[String: Any]]() }, now: Fixture.now)
        XCTAssertEqual(empty.nothing, "No open pull requests and nobody is asking for your review.")
        XCTAssertEqual(empty.summary, "")
        let own = PullsPage(Fixture.changed { $0["app"] = ["name": "Slackoff", "mode": "real"] }, now: Fixture.now)
        XCTAssertEqual(own, PullsPage(), "pull requests that were not read are not shown")
    }

    func testAReviewAskedOfTheOwnersTeamWaitsApartAndAFailedReadIsSaid() throws {
        let s = Fixture.changed { tree in
            var asked = tree["reviewRequests"] as! [[String: Any]]
            asked[0]["forTeam"] = true
            tree["reviewRequests"] = asked
            tree["codeHost"] = ["asked": "The reviews asked of you could not be read from GitHub this time."]
        }
        XCTAssertTrue(s.reviewRequests[0].forTeam)
        let page = PullsPage(s, now: Fixture.now)
        let team = try XCTUnwrap(page.groups.first { $0.title == "Asked of your team" })
        XCTAssertEqual(team.note, "your team")
        XCTAssertFalse(team.open, "it waits for nobody in particular")
        XCTAssertTrue(team.rows[0].facts.contains { $0.hasPrefix("asked of your team ") })
        XCTAssertFalse(page.groups.contains { g in g.title == "Asked for your review" && g.rows.contains { $0.id == team.rows[0].id } })
        XCTAssertEqual(page.asked, "The reviews asked of you could not be read from GitHub this time.")
        XCTAssertEqual(HomePage.askedLine(s), "1 asked of your team · The reviews asked of you could not be read from GitHub this time.")
        XCTAssertEqual(HomePage.askedLine(Fixture.snapshot), "")
    }
}

final class ChangesPageTests: XCTestCase {
    private func page(_ id: String, _ s: Snapshot = Fixture.snapshot, changes: Changes? = .files(Fixture.files), showSettled: Bool = false, thread: String? = nil) -> ChangesPage? {
        ChangesPage(s, id: id, changes: changes, showSettled: showSettled, thread: thread, now: Fixture.now)
    }

    func testWithoutAFolderTheCodeHostsCommitsAreListedNewestFirstEachOpeningTheCommit() throws {
        let saved = "lantern/api@agent/LAN-204-saved-cards"
        let s = Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            pulls[0]["history"] = [
                ["hash": "4567def", "title": "Tidy the card form", "author": "example-login", "time": "2026-12-04T12:57:46Z", "link": "https://code.example.test/lantern/api/commit/4567def"],
                ["hash": "0123abc", "title": "Save a card after paying", "author": "Example Owner", "time": "2026-12-03T13:57:46Z", "link": "javascript:alert(1)"],
            ]
            pulls[0]["historyCount"] = 42
            tree["pullRequests"] = pulls
        }
        let p = try XCTUnwrap(page(saved, s))
        XCTAssertEqual(p.commits, [
            CommitLine(hash: "4567def", title: "Tidy the card form", note: "example-login · " + Words.ago("2026-12-04T12:57:46Z", now: Fixture.now), link: "https://code.example.test/lantern/api/commit/4567def"),
            CommitLine(hash: "0123abc", title: "Save a card after paying", note: "Example Owner · " + Words.ago("2026-12-03T13:57:46Z", now: Fixture.now)),
        ])
        XCTAssertEqual(p.commitsTitle, "42 commits")
        XCTAssertEqual(p.commitsMore, "The latest 2 are shown.")
        XCTAssertEqual(p.commitsNote, "")
    }

    func testTheCommitsNotPushedYetComeFirstAndAreCounted() throws {
        let saved = "lantern/api@agent/LAN-204-saved-cards"
        let s = Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            pulls[0]["commits"] = [
                ["hash": "c3c3c3c", "title": "Keep the card's last four digits", "time": "2026-12-04T12:57:46Z", "unpushed": true],
                ["hash": "b2b2b2b", "title": "Ask before saving a card", "time": "2026-12-04T11:57:46Z", "unpushed": true],
                ["hash": "a1a1a1a", "title": "Save a card after paying", "time": "2026-12-03T13:57:46Z"],
            ]
            pulls[0]["toPush"] = 2
            tree["pullRequests"] = pulls
        }
        let p = try XCTUnwrap(page(saved, s))
        XCTAssertEqual(p.commits, [
            CommitLine(hash: "c3c3c3c", title: "Keep the card's last four digits", note: "not pushed · " + Words.ago("2026-12-04T12:57:46Z", now: Fixture.now), unpushed: true),
            CommitLine(hash: "b2b2b2b", title: "Ask before saving a card", note: "not pushed · " + Words.ago("2026-12-04T11:57:46Z", now: Fixture.now), unpushed: true),
            CommitLine(hash: "a1a1a1a", title: "Save a card after paying", note: Words.ago("2026-12-03T13:57:46Z", now: Fixture.now)),
        ])
        XCTAssertEqual(p.commitsTitle, "3 commits")
        XCTAssertEqual(p.commitsNote, "2 commits to push")
        XCTAssertTrue(p.bottomNotes.contains("2 commits to push"), "\(p.bottomNotes)")

        let plain = try XCTUnwrap(page(saved))
        XCTAssertEqual(plain.commits, [], "a branch whose commits were not read shows none")
        XCTAssertEqual(plain.commitsNote, "")
        XCTAssertFalse(plain.bottomNotes.contains { $0.contains("to push") })
    }

    func testAPublishedPullRequestWithAReviewersComment() throws {
        let p = try XCTUnwrap(page("lantern/web#388"))
        XCTAssertEqual(p.task, Lead(label: "LAN-198 · Autocomplete that knows where you live", to: .task("LAN-198")))
        XCTAssertEqual(p.title, "Autocomplete that knows where you live")
        XCTAssertEqual(p.badge, "Open")
        XCTAssertEqual(p.name, "lantern/web #388 · main ← agent/LAN-198-address-autocomplete")
        XCTAssertEqual(p.reviewers, "Reviewers: Tomas Lind has not answered, Priya Raman commented")
        XCTAssertEqual(p.siblings, [], "the only pull request of its task")
        XCTAssertNil(p.plaque)
        XCTAssertEqual(p.turn, Turn("mine"))
        XCTAssertEqual(p.turnText, "Reply to Priya Raman · 6 hours")
        XCTAssertFalse(p.bare)
        XCTAssertEqual(p.checksNote, "all passed")
        XCTAssertFalse(p.checksWrong)
        XCTAssertEqual(p.checks.first?.state, "passed")
        XCTAssertEqual(p.openThreads, [ThreadLine(id: "t1", file: "checkout/address-form.ts",
                                                 text: "Priya Raman: Why wait 250 ms before suggesting? On fast internet it feels like the form is rethinking its life.",
                                                 line: 14, placed: true,
                                                 link: OutLink(label: "Open on the code host", link: "https://code.example.test/lantern/web/pull/388#discussion-1"))])
        XCTAssertEqual(p.commentsLine, "1 open comment · waiting for your reply")
        XCTAssertEqual(p.files.map(\.name), ["checkout/address-form.ts", "checkout/checkout-page.ts"])
        XCTAssertNil(p.noCode)
        XCTAssertNil(p.hint)
        XCTAssertEqual(p.settled, "1 answered comment is hidden.")
        XCTAssertEqual(p.settledButton, "Show it")

        XCTAssertEqual(p.threads, [ThreadBox(
            id: "t1", file: "checkout/address-form.ts", line: 14, who: "Priya Raman", when: "6 hours ago",
            text: "Why wait 250 ms before suggesting? On fast internet it feels like the form is rethinking its life.", open: true,
            draft: "It is rethinking our invoice: the provider bills per request, and 250 ms cuts requests by about two thirds in our tests. Happy to try 150 ms if that feels better.",
            draftNote: "The assistant drafted this reply:", placeholder: "Your reply to Priya Raman", canSkip: true,
            publishLines: ["It will be posted in the thread on the code host, under your name."])])

        XCTAssertEqual(p.editor, Editor(placeholder: "Your comment, or a question for the assistant", discuss: "Ask the assistant",
                                        comment: "Post on the code host", there: "the code host",
                                        task: "LAN-198", first: "Post on the code host"))
        XCTAssertEqual(p.offers, [], "nothing to approve or merge")
        XCTAssertEqual(p.bottomNotes, [])
    }

    func testWhatIsSettledIsShownOnlyWhenAskedFor() throws {
        let all = try XCTUnwrap(page("lantern/web#388", showSettled: true))
        XCTAssertEqual(all.settled, "1 answered comment is shown.")
        XCTAssertEqual(all.settledButton, "Hide it")
        XCTAssertEqual(all.threads.map(\.id), ["t1", "t2"])
        XCTAssertFalse(all.threads[1].open)
        XCTAssertEqual(all.threads[1].closed, "You already replied: Escape closes it and focus goes back to the field. The laptop is safe.")

        XCTAssertEqual(try XCTUnwrap(page("lantern/web#388", thread: "t2")).threads.map(\.id), ["t1", "t2"], "a link to one comment shows it whatever its state")

        let undrafted = try XCTUnwrap(page("lantern/web#388", Fixture.changed { tree in
            var threads = tree["reviewerThreads"] as! [[String: Any]]
            threads[0]["draftReply"] = ""
            tree["reviewerThreads"] = threads
        }))
        let box = undrafted.threads[0]
        XCTAssertEqual(box.noDraft, "")
        XCTAssertEqual(box.replyLabel, "Reply")
        XCTAssertTrue(box.canHand, "the comment can go to the assistant of the task")
        XCTAssertTrue(box.canSkip, "the test data offers what one's own data offers")
    }

    func testAReplyWhoseFixIsNotPushedGoesOutOnlyWithThePush() throws {
        let pending = try XCTUnwrap(page("lantern/web#388", Fixture.changed { tree in
            var threads = tree["reviewerThreads"] as! [[String: Any]]
            threads[0]["fixPending"] = true
            tree["reviewerThreads"] = threads
        }))
        let box = pending.threads[0]
        XCTAssertTrue(box.pushFix)
        XCTAssertEqual(box.draftNote, "The assistant drafted this reply · fix not pushed yet")
        XCTAssertTrue(box.publishLines.first?.hasPrefix("The fix is pushed to ") == true && box.publishLines.first?.contains("then the reply is posted") == true, "\(box.publishLines)")

        let pushed = try XCTUnwrap(page("lantern/web#388")).threads[0]
        XCTAssertFalse(pushed.pushFix, "the state shows only while it is true")
        XCTAssertFalse(pushed.draftNote.contains("not pushed"))
    }

    func testALocalBranchIsTalkedOverWithTheAssistantAndApproved() throws {
        let p = try XCTUnwrap(page("lantern/api@agent/LAN-204-saved-cards"))
        XCTAssertTrue(p.onlyLocal)
        XCTAssertEqual(p.badge, "Local")
        XCTAssertEqual(p.name, "lantern/api · local branch · main ← agent/LAN-204-saved-cards")
        XCTAssertEqual(p.siblings, [
            Sibling(id: "lantern/api@agent/LAN-204-saved-cards", kind: "Code", repo: "lantern/api", badge: "Local", current: true),
            Sibling(id: "lantern/docs@agent/LAN-204-saved-cards", kind: "Docs", repo: "lantern/docs", badge: "Local", current: false),
        ])
        XCTAssertEqual(p.turnText, "Review and approve")
        XCTAssertEqual(p.checksEmpty, "They start when it is published.")
        XCTAssertEqual(p.checksNote, "start when it is published")
        XCTAssertEqual(p.testsLine, "The assistant's own tests passed")
        XCTAssertEqual(p.description.prefix(18), "Adds saved cards.\n")
        XCTAssertNil(p.hint, "the owner has commented here already")

        XCTAssertEqual(p.notes.map(\.id), ["n2", "n3"])
        XCTAssertEqual(p.notes[0], NoteBox(id: "n2", file: "payments/cards.go", line: 28, side: "new",
                                           text: "A card expires at the end of its month, not on the 1st. Let it live.", said: [
            NoteBox.Said(mine: true, who: "You", when: "1 day ago", text: "A card expires at the end of its month, not on the 1st. Let it live."),
            NoteBox.Said(mine: false, who: "Assistant", when: "1 day ago", text: "Fixed: a card now lives through the last day of its month. Added a test for that final day."),
        ], short: "A card expires at the end of its month, not on the 1st. Let it live."))

        XCTAssertEqual(p.editor, Editor(placeholder: "Your comment, or a question for the assistant",
                                        discuss: "Ask the assistant", comment: "Post on the code host with the branch", commentDone: "Kept. It is posted when you publish this branch",
                                        onlyLocal: true, task: "LAN-204", first: "Ask the assistant"))

        XCTAssertEqual(p.offers, [Offer(label: "Approve", confirm: Confirm(title: "Approve these changes?", lines: [
            "The app pushes nothing. After your yes you get the exact command to publish the branch yourself.",
            "• Pay without finding the wallet — lantern/api, main ← agent/LAN-204-saved-cards",
            "• Explain saved cards to future us — lantern/docs, main ← agent/LAN-204-saved-cards",
        ], yes: "Approve"), action: Action(type: "task.approve", task: "LAN-204"), then: .task("LAN-204"))])
        XCTAssertFalse(p.approveDisabled)
    }

    func testANoteThatIsResolvedOrMeantForColleagues() throws {
        let s = Fixture.changed { tree in
            var notes = tree["lineNotes"] as! [[String: Any]]
            notes[1]["status"] = "resolved"
            notes[2]["status"] = "waiting"
            tree["lineNotes"] = notes
        }
        let p = try XCTUnwrap(page("lantern/api@agent/LAN-204-saved-cards", s))
        XCTAssertEqual(p.settled, "1 resolved comment is hidden.")
        XCTAssertEqual(p.notes.map(\.id), ["n3"])
        XCTAssertEqual(p.notes[0].forReviewers, "For reviewers · posted when you publish this · 1 day ago")
        let all = try XCTUnwrap(page("lantern/api@agent/LAN-204-saved-cards", s, showSettled: true))
        XCTAssertTrue(all.notes[0].resolved)
    }

    func testWithOwnDataApprovingPublishesNothing() throws {
        let own = Fixture.changed { tree in
            tree["app"] = ["name": "Slackoff", "mode": "real"]
            tree["capabilities"] = [["id": "pulls", "state": "ready"], ["id": "tasks", "state": "ready"]]
        }
        let p = try XCTUnwrap(page("lantern/api@agent/LAN-204-saved-cards", own))
        XCTAssertEqual(p.offers, [Offer(label: "Approve", confirm: Confirm(title: "Approve these changes?", lines: [
            "The app pushes nothing. After your yes you get the exact command to publish the branch yourself.",
            "• Pay without finding the wallet — lantern/api, main ← agent/LAN-204-saved-cards",
            "• Explain saved cards to future us — lantern/docs, main ← agent/LAN-204-saved-cards",
        ], yes: "Approve"), action: Action(type: "task.approve", task: "LAN-204"), then: .task("LAN-204"))])
        XCTAssertEqual([p.editor.discuss, p.editor.comment], ["Ask the assistant", "Post on the code host"], "both, always, the assistant first on a local branch")
        XCTAssertEqual(p.editor.first, "Ask the assistant")
        XCTAssertEqual(p.editor.notYet, "This branch is not published yet. Publish it first, then post your comment on the code host.",
                       "a comment cannot wait to be posted with the branch, which the owner publishes: it says why instead")

        let approved = Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            pulls[0]["approved"] = true
            pulls[0]["publish"] = "git push origin agent/LAN-204-saved-cards"
            tree["pullRequests"] = pulls
        }
        let after = try XCTUnwrap(page("lantern/api@agent/LAN-204-saved-cards", approved))
        XCTAssertEqual(after.publish?.words, "You approved “Pay without finding the wallet”. Publishing is yours: run this in a terminal, then open the pull request on the code host.")
        XCTAssertEqual(after.publish?.command, "git push origin agent/LAN-204-saved-cards")
        XCTAssertEqual(after.bottomNotes, ["You approved this; the command to publish it is above."])
        XCTAssertEqual(after.offers, [])
        XCTAssertEqual(TaskPage(approved, key: "LAN-204", now: Fixture.now)?.publishes.map(\.command), ["git push origin agent/LAN-204-saved-cards"])
    }

    /// lantern/web #388 as the owner's own pull request that no task holds, conflicting with main.
    private func ownConflict(_ fix: [String: Any]? = nil) -> Snapshot {
        Fixture.changed { tree in
            tree["app"] = ["name": "Slackoff", "mode": "real"]
            var pulls = tree["pullRequests"] as! [[String: Any]]
            let at = pulls.firstIndex { $0["id"] as? String == "lantern/web#388" }!
            pulls[at]["task"] = ""
            pulls[at]["yours"] = true
            pulls[at]["conflict"] = true
            pulls[at]["head"] = "mia/footer"
            pulls[at]["host"] = "GitHub"
            if let fix { pulls[at]["fix"] = fix }
            tree["pullRequests"] = pulls
        }
    }

    func testALineOfOnesOwnPublishedPullRequestIsPostedOnItsHostOrAskedAboutTaskOrNot() throws {
        let p = try XCTUnwrap(page("lantern/web#388", ownConflict()))
        XCTAssertEqual(p.editor, Editor(placeholder: "Your comment, or a question for the assistant", discuss: "Ask the assistant",
                                        comment: "Post on GitHub", commentDone: "Your comment is posted", there: "GitHub", first: "Post on GitHub"))
    }

    func testAQuestionAboutALineIsQuotedAndStandsWithItsAnswer() {
        XCTAssertEqual(LineAsk.head(file: "src/cart.ts", line: 3, side: "old"), "> src/cart.ts, removed line 3:")
        XCTAssertEqual(LineAsk.quote(file: "src/cart.ts", line: 12, side: "new", code: "  total += tax  ", text: "Why here?"), "> src/cart.ts, line 12: total += tax\nWhy here?")
        XCTAssertEqual(LineAsk.scope("lantern/web#388"), "pr:lantern/web#388")
        let t0 = "2026-12-01T10:00:00Z", now = ISO8601DateFormatter().date(from: "2026-12-01T10:05:00Z")!
        var talk = Conversation()
        talk.state = "working"
        talk.turns = [
            Conversation.Said(role: "owner", text: "> src/cart.ts, line 12: total += tax\nWhy here?", time: t0),
            Conversation.Said(role: "event", text: "Reading", time: t0),
            Conversation.Said(role: "assistant", text: "Because the tax is added once.", time: t0),
            Conversation.Said(role: "owner", text: "> src/cart.ts, line 120: x\nAnd this?", time: t0),
            Conversation.Said(role: "owner", text: "> src/cart.ts, line 12: total += tax\nIs it rounded?", time: t0),
        ]
        let asks = LineAsk.asks(talk, pending: ["> src/cart.ts, line 12: total += tax\nThird?"], file: "src/cart.ts", line: 12, side: "new", now: now)
        XCTAssertEqual(asks.map(\.question), ["Why here?", "Is it rounded?", "Third?"], "line 12, not line 120")
        XCTAssertEqual(asks[0].answer, "Because the tax is added once.")
        XCTAssertEqual(asks[0].whenAsked, "5 min ago")
        XCTAssertEqual(asks[1].status, "The assistant is answering…")
        XCTAssertTrue(asks[2].sending)
        XCTAssertEqual(asks[2].status, "Sending…")
        XCTAssertEqual(LineAsk.asks(talk, pending: [], file: "src/cart.ts", line: 12, side: "old", now: now).count, 0, "a removed line 12 is another line")
    }

    func testTheOwnersOwnConflictedPullRequestIsFixedByTheAssistantAndPushedAfterOneMoreYes() throws {
        let id = "lantern/web#388", asked = "2026-12-04T18:54:50Z"
        let ask = try XCTUnwrap(page(id, ownConflict()))
        XCTAssertEqual(Array(ask.actions.dropLast(2)), [Offer(label: "Fix the conflict", primary: true, action: Action(type: "pr.fixConflicts", pr: id), picks: true)])
        XCTAssertTrue(CardButton(ask.actions[0]).picks, "the choice of who fixes it is on the Home card too")

        let running = try XCTUnwrap(page(id, ownConflict(["asked": asked, "running": true, "stop": "conflict:" + id, "files": ["a.txt", "b.txt", "c.txt"]])))
        // one short line, the files and the time, and Stop; what it does is in its chat
        XCTAssertEqual(Array(running.actions.dropLast(2)), [Offer(label: "Stop", primary: false, action: Action(type: "assistant.stop", id: "conflict:" + id))])
        XCTAssertEqual(running.actionNotes.filter { $0.contains("Resolving") || $0.contains("asked") }, ["Resolving 3 files · 3 min"])
        let slow = try XCTUnwrap(page(id, ownConflict(["asked": "2026-12-04T18:40:50Z", "running": true, "stop": "conflict:" + id])))
        XCTAssertTrue(slow.actionNotes.contains("Taking longer than usual · 17 min"), "\(slow.actionNotes)")
        let stopped = try XCTUnwrap(page(id, ownConflict(["asked": asked, "problem": "Stopped before the conflict was fixed."])))
        XCTAssertTrue(stopped.actionNotes.contains("Stopped before the conflict was fixed."), "\(stopped.actionNotes)")
        XCTAssertEqual(stopped.actions.dropLast(2).map(\.label), ["Try again"])
        let pushed = try XCTUnwrap(page(id, ownConflict(["asked": asked, "pushed": "2026-12-04T18:56:50Z"])))
        XCTAssertTrue(pushed.actionNotes.contains("Pushed · waiting for GitHub to check again"), "\(pushed.actionNotes)")
        XCTAssertEqual(Array(pushed.actions.dropLast(2)), [])

        let ready = try XCTUnwrap(page(id, ownConflict(["asked": asked, "ready": true, "files": ["footer.txt"], "tests": "passed", "diff": "+links"])))
        XCTAssertTrue(ready.actionNotes.contains("Fixed: 1 file resolved, the tests passed"), "\(ready.actionNotes)")
        XCTAssertEqual(Array(ready.actions.dropLast(2)), [Offer(label: "Push the fix", confirm: Confirm(title: "Push the fix?", lines: [
            "Autocomplete that knows where you live — lantern/web #388",
            "Fixed: 1 file resolved, the tests passed.",
            "• footer.txt",
            "It pushes the merge of main into mia/footer to mia/footer only on GitHub, under your name. Never forced, and never to main.",
        ], yes: "Push the fix"), action: Action(type: "pr.pushFix", pr: id), done: "Pushed the fix to mia/footer")])

        let refused = "The push was refused: Permission to lantern/web.git denied to mia-example"
        let again = try XCTUnwrap(page(id, ownConflict(["asked": asked, "ready": true, "files": ["footer.txt"], "tests": "failed", "pushNote": refused])))
        XCTAssertEqual(again.actionNotes.filter { $0.contains("refused") }, [refused], "the refusal is one line")
        XCTAssertEqual(Array(again.actions.dropLast(2)).first?.confirm?.warning, "The tests failed.")

        let failed = try XCTUnwrap(page(id, ownConflict(["asked": asked, "problem": "The assistant did not finish the merge."])))
        XCTAssertTrue(failed.actionNotes.contains("The assistant did not finish the merge."), "\(failed.actionNotes)")
        XCTAssertEqual(Array(failed.actions.dropLast(2)).map(\.label), ["Try again"])
    }

    func testTheReasonForClosingIsAPickTheOtherPullRequestAndOnesOwnWords() {
        let why = Why.close
        XCTAssertEqual(why.reason(pick: "", other: "", words: "  "), "", "no reason, no yes")
        XCTAssertEqual(why.reason(pick: "No longer needed", other: "", words: ""), "No longer needed")
        XCTAssertEqual(why.reason(pick: "Duplicate", other: "", words: " of the old one "), "Duplicate. of the old one")
        XCTAssertEqual(why.reason(pick: "Replaced by another PR", other: " 57 ", words: ""), "Replaced by #57")
        XCTAssertEqual(why.reason(pick: "Replaced by another PR", other: "https://code.example.test/lantern/api/pull/57", words: ""),
                       "Replaced by https://code.example.test/lantern/api/pull/57")
        XCTAssertEqual(why.reason(pick: "Replaced by another PR", other: "", words: ""), "", "replaced by what is asked first")
        XCTAssertEqual(why.reason(pick: "", other: "", words: "Wrong base"), "Wrong base")
    }

    func testThePullRequestsClosedLatelyFoldAwayWithWhy() throws {
        let closed = Fixture.changed { tree in
            tree["closedPulls"] = [["id": "lantern/api#401", "task": "LAN-176", "number": 401, "title": "Send the confirmation twice", "repo": "lantern/api",
                                    "state": "closed", "host": "GitHub", "reviewers": [[String: Any]](), "link": "https://code.example.test/lantern/api/pull/401",
                                    "closeReason": "Replaced by #398", "closedAt": tree["fetchedAt"] as! String]]
        }
        let last = try XCTUnwrap(PullsPage(closed, now: Fixture.now).groups.last)
        XCTAssertEqual(last.title, "Closed lately")
        XCTAssertFalse(last.open, "closed ones wait for nobody")
        let row = try XCTUnwrap(last.rows.first)
        XCTAssertEqual(row.id, "closed:lantern/api#401")
        XCTAssertEqual(row.badge, "Closed")
        XCTAssertEqual(row.next, "Closed: Replaced by #398")
        XCTAssertNil(row.to, "it opens on its code host only")
        XCTAssertEqual(row.out, "https://code.example.test/lantern/api/pull/401")
        XCTAssertFalse(PullsPage(Fixture.snapshot, now: Fixture.now).groups.contains { $0.title == "Closed lately" })
    }

    func testAnOpenPullRequestHasAQuietCloseAtTheEndOfTheRowUnderItsTitleAskedFirst() throws {
        let p = try XCTUnwrap(page("lantern/api#405"))
        XCTAssertEqual(p.actions.map(\.label), ["Merge into main", "Test it", "Close"])
        let close = try XCTUnwrap(p.actions.last)
        XCTAssertFalse(close.primary)
        XCTAssertEqual(close.action, Action(type: "pr.close", pr: "lantern/api#405"))
        let asks = try XCTUnwrap(close.confirm, "Close does not ask first")
        XCTAssertEqual(asks.title, "Close this pull request?")
        XCTAssertEqual(asks.lines.first, "Fix the one-cent bug accounting found — lantern/api #405")
        XCTAssertTrue(asks.lines[1].contains("can be reopened there") && asks.lines[1].contains("is kept"), asks.lines[1])
        XCTAssertEqual(asks.yes, "Close it")
        XCTAssertEqual(asks.why, .close, "Close asks why")
        XCTAssertEqual(asks.why?.question, "Why is it closed?")
        XCTAssertEqual(asks.why?.picks, ["Replaced by another PR", "No longer needed", "Done another way", "Duplicate"])
        XCTAssertEqual(asks.why?.note, "The reason goes to the pull request as your comment.")
        XCTAssertEqual(p.offers, [], "the bottom holds no pull request action")

        let merged = try XCTUnwrap(page("lantern/api#405", Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            pulls[3]["state"] = "merged"
            tree["pullRequests"] = pulls
        }))
        XCTAssertEqual(merged.actions, [])
        XCTAssertEqual(merged.actionNotes, [])
    }

    func testAnApprovedPullRequestIsMergedAfterOneMoreYes() throws {
        let p = try XCTUnwrap(page("lantern/api#405"))
        XCTAssertEqual(p.turnText, "Approved; ready to merge")
        XCTAssertEqual(Array(p.actions.dropLast(2)), [Offer(label: "Merge into main", confirm: Confirm(title: "Merge this pull request?", lines: [
            "Fix the one-cent bug accounting found — lantern/api #405",
            "It merges agent/LAN-187-tax-rounding into main, under your name.",
        ], yes: "Merge into main"), action: Action(type: "pr.merge", pr: "lantern/api#405"), done: "Merged into main")])

        let waits = try XCTUnwrap(page("lantern/docs#77"))
        XCTAssertEqual(Array(waits.actions.dropLast(2)), [])
        XCTAssertEqual(waits.actionNotes, ["Not ready to merge: “Fix the one-cent bug accounting found” must merge first"])
        XCTAssertEqual(waits.turnText, "Approved; “Fix the one-cent bug accounting found” must merge first · “Fix the one-cent bug accounting found” must merge first")

        let elsewhere = try XCTUnwrap(page("lantern/api#405", Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            pulls[3]["base"] = "release"
            pulls[3]["host"] = "GitLab"
            tree["pullRequests"] = pulls
        }))
        XCTAssertEqual(Array(elsewhere.actions.dropLast(2))[0].confirm?.lines[1], "It merges agent/LAN-187-tax-rounding into release on GitLab, under your name.")
        XCTAssertEqual(Array(elsewhere.actions.dropLast(2))[0].confirm?.warning, "Careful: release is not the repository's default branch (main).")
    }

    /// lantern/api #405 as the owner's own data, with what [change] gives it.
    private func ownPull(_ change: @escaping (inout [String: Any]) -> Void) -> Snapshot {
        Fixture.changed { tree in
            tree["app"] = ["name": "Slackoff", "mode": "real"]
            var pulls = tree["pullRequests"] as! [[String: Any]]
            let at = pulls.firstIndex { $0["id"] as? String == "lantern/api#405" }!
            change(&pulls[at])
            tree["pullRequests"] = pulls
        }
    }

    func testFailedChecksAreRunAgainOnTheCodeHostAndTheChecksLinePulsesQuietlyMeanwhile() throws {
        let p = try XCTUnwrap(page("lantern/api#405", ownPull {
            $0["ci"] = ["state": "fail", "again": true, "checks": [["name": "unit tests", "state": "fail"]]]
            $0["host"] = "GitHub"
        }))
        XCTAssertEqual(p.actions.first { $0.label == "Run checks again" },
                       Offer(label: "Run checks again", primary: false, action: Action(type: "pr.rerunChecks", pr: "lantern/api#405"), done: "Asked GitHub to run the checks again"))
        XCTAssertFalse(p.checksRunning)
        XCTAssertTrue(p.checksWrong)

        let passed = try XCTUnwrap(page("lantern/api#405"))
        XCTAssertFalse(passed.actions.contains { $0.label == "Run checks again" }, "passed checks offer a run again")

        let asked = try XCTUnwrap(page("lantern/api#405", ownPull { $0["ci"] = ["state": "fail", "rerunning": true, "checks": [["name": "unit tests", "state": "fail"]]] }))
        XCTAssertFalse(asked.actions.contains { $0.label == "Run checks again" })
        XCTAssertTrue(asked.checksRunning)
        XCTAssertEqual(asked.checksNote, "asked to run again")
        XCTAssertFalse(asked.checksWrong, "checks asked to run again are not shown as wrong")

        let local = try XCTUnwrap(page("lantern/api@agent/LAN-204-saved-cards"))
        XCTAssertNil(local.testing)
        XCTAssertFalse(local.actions.contains { $0.label == "Run checks again" || $0.label == "Test it" })
    }

    func testTheAssistantTestsOnesOwnPullRequestAndItsReportStandsWithTheChecks() throws {
        let p = try XCTUnwrap(page("lantern/api#405"))
        XCTAssertEqual(p.testing?.offer, Offer(label: "Test it", primary: true, action: Action(type: "pr.test", pr: "lantern/api#405"), done: "The assistant is testing it", picks: true))
        XCTAssertNil(p.testing?.report)

        let running = try XCTUnwrap(page("lantern/api#405", ownPull { $0["testing"] = true }))
        XCTAssertNil(running.testing?.offer)
        XCTAssertEqual(running.testing?.running, "Testing…")
        XCTAssertTrue(running.actionNotes.contains("Testing…"), "\(running.actionNotes)")
        XCTAssertFalse(running.actions.contains { $0.action.type == "pr.test" })

        let done = try XCTUnwrap(page("lantern/api#405", ownPull {
            $0["tested"] = ["time": "2026-12-04T18:52:50Z", "commit": "abc123def456", "text": "All pass: make test and make lint."]
        }))
        XCTAssertEqual(done.testing?.offer?.label, "Test it again")
        let report = try XCTUnwrap(done.testing?.report)
        XCTAssertEqual(report.head, "The assistant tested abc123def456 5 min ago")
        XCTAssertEqual(report.text, "All pass: make test and make lint.")
        XCTAssertFalse(report.problem)

        let stopped = try XCTUnwrap(page("lantern/api#405", ownPull {
            $0["tested"] = ["time": "2026-12-04T18:52:50Z", "text": "The tests took longer than 30m0s and were stopped.", "problem": true]
        }))
        XCTAssertEqual(stopped.testing?.report?.problem, true)

        XCTAssertNil(try XCTUnwrap(page("lantern/api#405", ownPull { $0["state"] = "merged" })).testing)
    }

    func testFailingChecksCanBeHandedToTheAssistant() throws {
        let p = try XCTUnwrap(page("lantern/api#398"))
        XCTAssertTrue(p.wrong)
        XCTAssertEqual(p.turn, Turn("problem"))
        XCTAssertEqual(p.checksNote, "1 failing")
        XCTAssertTrue(p.checksWrong)
        XCTAssertEqual(p.checks[0], CheckRow(glyph: "✕", name: "integration tests", state: "failed", failed: true,
                                             why: "TestPaymentTwice: the summary was sent 2 times, want 1. A repeated payment event thanks the buyer again. And again."))
        XCTAssertEqual(p.askFix, Offer(label: "Ask the assistant to fix it", primary: false, action: Action(
            type: "task.message", task: "LAN-176",
            text: "On lantern/api #398 the check “integration tests” fails: TestPaymentTwice: the summary was sent 2 times, want 1. A repeated payment event thanks the buyer again. And again. Find the cause and fix it."),
            done: "Sent to the assistant"))
    }

    func testWhileTheAssistantHasItThePageSaysWhatHappens() throws {
        let fixing = try XCTUnwrap(page("lantern/search@agent/LAN-219-typos"))
        XCTAssertEqual(fixing.plaque, Plaque(title: "The assistant is working on this", text: "Fixing your note in the tokenizer · 4 min"))
        XCTAssertFalse(fixing.bare)
        XCTAssertEqual(fixing.bottomNotes, ["The assistant is still fixing one note."])
        XCTAssertTrue(fixing.approveDisabled, "nothing is approved while a note is being fixed")
        XCTAssertTrue(fixing.notes[0].answering)

        let waiting = try XCTUnwrap(page("lantern/search@agent/LAN-221-synonyms", changes: .loading))
        XCTAssertEqual(waiting.plaque, Plaque(title: "The assistant waits for your answer",
                                              text: "Count plurals as synonyms automatically (laptop, laptops)? Or I keep typing them by hand until I retire.", answer: true))
        XCTAssertTrue(waiting.bare, "nothing is written yet: the plaque is the whole page")

        let queued = try XCTUnwrap(page("lantern/search@agent/LAN-221-synonyms", Fixture.changed { $0["questions"] = [[String: Any]]() }, changes: .files([])))
        XCTAssertEqual(queued.plaque, Plaque(title: "The assistant has this in its queue", text: "Synonyms: carry on once you answer"))

        let idle = try XCTUnwrap(page("lantern/search@agent/LAN-221-synonyms", Fixture.changed { $0["questions"] = [[String: Any]](); $0["queue"] = [[String: Any]]() }, changes: nil))
        XCTAssertEqual(idle.plaque, Plaque(title: "The assistant has not finished this", text: "Last: Waiting for you to rule on plurals · 1 day ago"))
    }

    func testWhatIsNotThere() throws {
        XCTAssertNil(page("lantern/web#999"), "a pull request that is not there has no page")
        XCTAssertEqual(try XCTUnwrap(page("lantern/web#388", changes: .failed)).noCode, "The changes could not be loaded.")
        XCTAssertEqual(try XCTUnwrap(page("lantern/web#388", changes: .files([]))).noCode, "This pull request has no changes to show.")
        XCTAssertNil(try XCTUnwrap(page("lantern/web#388", changes: .loading)).noCode)
        let fresh = try XCTUnwrap(page("lantern/docs@agent/LAN-204-saved-cards"))
        XCTAssertEqual(fresh.hint, "Tap any line to comment on it. The assistant answers under the line.")
        XCTAssertTrue(Fixture.files[0].lines[13].side == "new" && !Fixture.files[0].isTest)
    }

    func testThePullRequestOpensOnItsCodeHost() {
        XCTAssertEqual(page("lantern/web#388")?.hostLink, OutLink(label: "Open on the code host", link: "https://code.example.test/lantern/web/pull/388"))
        XCTAssertNil(page("lantern/api@agent/LAN-204-saved-cards")?.hostLink, "a local branch has no address")
        let github = Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            let i = pulls.firstIndex { $0["id"] as? String == "lantern/web#388" }!
            pulls[i]["host"] = "GitHub"
            pulls[i]["link"] = "https://github.com/a/b/pull/1"
            tree["pullRequests"] = pulls
        }
        XCTAssertEqual(page("lantern/web#388", github)?.hostLink, OutLink(label: "Open on GitHub", link: "https://github.com/a/b/pull/1"))
        let plain = Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            let i = pulls.firstIndex { $0["id"] as? String == "lantern/web#388" }!
            pulls[i]["link"] = "http://code.example.test/x"
            tree["pullRequests"] = pulls
        }
        XCTAssertNil(page("lantern/web#388", plain)?.hostLink, "only a secure address is opened")
    }

    func testSomeoneIsAskedForAReviewOfAPublishedPullRequest() throws {
        let ask = try XCTUnwrap(page("lantern/web#388")?.askReview)
        XCTAssertEqual(ask.button, "Ask someone else")
        XCTAssertEqual(ask.label, "Who should review it")
        XCTAssertEqual(ask.placeholder, "First names or logins")
        XCTAssertEqual(ask.header, "Autocomplete that knows where you live — lantern/web #388")
        XCTAssertEqual(ask.known.map(\.login), ["priya-raman"], "who reviewed in the repository before, but not who stays silent here")
        XCTAssertEqual(ask.known.map(\.name), ["Priya Raman"])
        XCTAssertEqual(ask.note, "They are asked under your name. Nobody is guessed: a name the code host does not know is refused.")
        XCTAssertEqual(ReviewAsk.adding("priya-raman", to: " "), "priya-raman")
        XCTAssertEqual(ReviewAsk.adding("priya-raman", to: "tomas "), "tomas priya-raman")
        XCTAssertNil(ask.action(text: "  "))
        XCTAssertEqual(ask.action(text: " priya-raman "), Action(type: "pr.addReviewers", text: "priya-raman", pr: "lantern/web#388"))
        XCTAssertEqual([ask.title, ReviewAsk.knownTitle, ask.yes, ask.done], ["Ask for a review", "Reviewed here before:", "Ask them", "Asked for a review"])

        let own = try XCTUnwrap(page("lantern/web#388", Fixture.changed { $0["app"] = ["name": "Slackoff", "mode": "real"] })?.askReview)
        XCTAssertEqual(own.label, "Their logins on the code host")
        XCTAssertEqual(own.placeholder, "Logins, separated by spaces")
        XCTAssertNil(page("lantern/api@agent/LAN-204-saved-cards")?.askReview, "not for a local branch")
        XCTAssertNil(page("lantern/web#371")?.askReview, "not for a merged one")
        let alone = Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            let i = pulls.firstIndex { $0["id"] as? String == "lantern/api#412" }!
            pulls[i]["reviewers"] = [[String: Any]]()
            tree["pullRequests"] = pulls
        }
        XCTAssertEqual(page("lantern/api#412", alone)?.askReview?.button, "Ask for a review", "nobody asked yet")
    }

    func testTheTestsOfATaskAreOnTheirOwnTab() throws {
        let tests = try XCTUnwrap(page("lantern/api@agent/LAN-204-saved-cards")?.tests)
        XCTAssertEqual(tests.checksEmpty, "They start when the pull request is published.")
        XCTAssertEqual(tests.own, "The assistant's own tests passed")
        XCTAssertEqual(tests.ownNotes, ["Ran 42 payment tests; all passed, none were bribed", "Got a card declined in the sandbox, on purpose this time"])
        XCTAssertEqual(tests.ownEmpty, "")
        XCTAssertEqual(tests.scenarios.map(\.id), ["s1", "s2"])
        let passed = tests.scenarios[0]
        XCTAssertEqual([passed.glyph, passed.tone], ["✓", "passed"])
        XCTAssertEqual(passed.meta, ["passed 4 hours ago", "Web shop (local)", "The main path of the task."])
        XCTAssertEqual(passed.lastRun.map(\.text), ["Opened the cart", "Chose the saved card", "Confirmed the order"])
        let never = tests.scenarios[1]
        XCTAssertEqual([never.glyph, never.meta[0], never.tone], ["○", "not run yet", "plain"])

        let published = try XCTUnwrap(page("lantern/web#388")?.tests)
        XCTAssertEqual(published.checksEmpty, "")
        XCTAssertFalse(published.checks.isEmpty)
        XCTAssertEqual(published.scenariosEmpty, "No scenarios for this task yet.")
        XCTAssertEqual(published.own, "The assistant's own tests passed")
        let untested = Fixture.changed { tree in
            var tasks = tree["tasks"] as! [[String: Any]]
            let i = tasks.firstIndex { $0["key"] as? String == "LAN-198" }!
            tasks[i]["checks"] = [String: Any]()
            tree["tasks"] = tasks
        }
        XCTAssertEqual(page("lantern/web#388", untested)?.tests?.ownEmpty, "The assistant has not run tests for this task yet.")
        XCTAssertEqual([TestsTab.checksTitle, TestsTab.ownTitle, TestsTab.scenariosTitle], ["Checks on the code host", "The assistant's own tests", "Clicked through in the app"])
        XCTAssertEqual([ChangesPage.changesTab, ChangesPage.testsTab], ["Changes", "Tests"])
    }
    /// A pull request the server calls ready to merge has its Merge button wherever it is shown; one that cannot merge has none.
    func testAReadyPullRequestHasItsMergeButtonWhereverItIsShown() {
        let ready = Fixture.changed { tree in
            tree["pullRequests"] = (tree["pullRequests"] as! [[String: Any]]).map { p in
                var p = p
                if p["id"] as? String == "lantern/api#412" { p["task"] = "" }
                return p
            }
            var d = tree["derived"] as! [String: Any], prs = d["prs"] as! [String: Any], home = d["home"] as! [String: Any]
            for id in ["lantern/api#412", "lantern/api#398"] {
                var v = prs[id] as! [String: Any]
                v["mergeable"] = true
                prs[id] = v
            }
            home["pulls"] = ["lantern/api#412"]
            home["order"] = nil
            d["prs"] = prs
            d["home"] = home
            tree["derived"] = d
        }
        let card = HomePage(ready, now: Fixture.now).sections.flatMap(\.cards).first { $0.id == "pull:lantern/api#412" }
        let merge = card?.buttons.first { $0.label == "Merge into main" }
        XCTAssertEqual(merge?.does, .send(Action(type: "pr.merge", pr: "lantern/api#412")), "a ready pull request no task holds: on its Home card")
        XCTAssertNotNil(merge?.confirm, "asked once more")

        let rows = PullsPage(ready, now: Fixture.now).groups.flatMap(\.rows)
        XCTAssertEqual(rows.first { $0.id == "lantern/api#412" }?.merge?.action.type, "pr.merge")
        XCTAssertNotNil(rows.first { $0.id == "lantern/api#405" }?.merge, "approved and mergeable")
        XCTAssertNil(rows.first { $0.id == "lantern/docs#77" }?.merge, "approved, and the server says it cannot merge")

        let lines = TaskPullList(ready, key: "LAN-176")!.rows
        XCTAssertEqual(lines.first { $0.about == "Order confirmation, sent only once" }?.merge?.action.type, "pr.merge")
        XCTAssertNil(lines.first { $0.about == "Order confirmation page reads the sent flag" }?.merge, "only on the code host")
        XCTAssertNil(TaskPullList(Fixture.snapshot, key: "LAN-176")!.rows.compactMap(\.merge).first)
    }
}

/// One's own pull requests by ticket, as the browser client shows them: on Home's pull requests and on the pull
/// requests page, those of one ticket together under its head; one for two tickets under the first, with "also"
/// the other; those for no ticket after, as they are.
final class ByTicketTests: XCTestCase {
    private let s = Fixture.changed { tree in
        func pr(_ id: String, _ title: String, _ state: String = "published") -> [String: Any] {
            let parts = id.split(separator: "#")
            return ["id": id, "repo": String(parts[0]), "number": Int(parts[1])!, "title": title, "state": state, "host": "GitHub", "task": "", "yours": true, "base": "main"]
        }
        func view(_ group: String, _ text: String, _ tickets: [String] = []) -> [String: Any] {
            ["group": group, "text": text, "turn": group == "problem" ? "problem" : "you", "tickets": tickets]
        }
        var task = (tree["tasks"] as! [[String: Any]])[0]
        task["key"] = "KITE-12"
        task["title"] = "Seeking in the player"
        task["link"] = "https://tracker.example.com/browse/KITE-12"
        tree["tasks"] = [task]
        tree["ticketLinks"] = ["KITE-14": "https://tracker.example.com/browse/KITE-14"]
        tree["reviewRequests"] = [[String: Any]]()
        tree["pullRequests"] = [pr("acme/web#1", "Scrubber keeps its place"), pr("acme/api#2", "One seek bar for both"), pr("acme/web#3", "Bump a decoder"),
                                pr("acme/docs#4", "Document the seek bar", "draft"), pr("acme/api#5", "Offline queue")]
        var derived = tree["derived"] as! [String: Any]
        var home = derived["home"] as! [String: Any]
        home["problems"] = ["acme/api#2"]
        home["pulls"] = ["acme/web#1", "acme/web#3", "acme/api#5"]
        home["replies"] = [String]()
        home["merges"] = [String]()
        home["order"] = [[String: Any]]()
        derived["home"] = home
        derived["prs"] = [
            "acme/web#1": view("waiting", "Waits for a review", ["KITE-12"]),
            "acme/api#2": view("problem", "A check fails", ["KITE-12", "KITE-14"]),
            "acme/web#3": view("mine", "Answer a comment"),
            "acme/docs#4": view("draft", "A draft", ["KITE-12"]),
            "acme/api#5": view("waiting", "Waits for a review", ["LOOM-3"]),
        ]
        derived["tasks"] = ["KITE-12": ["pulls": [["id": "acme/api#2", "repo": "acme/api", "number": 2, "title": "One seek bar for both", "state": "open", "also": ["KITE-14"]]]]]
        tree["derived"] = derived
    }

    func testHomesPullRequestsAreByTicketAndThoseForNoTicketLast() throws {
        let cards = try XCTUnwrap(HomePage(s, now: Fixture.now).sections.first { $0.title == "My pull requests" }).cards
        XCTAssertEqual(cards.map(\.id), ["problem:acme/api#2", "pull:acme/web#1", "pull:acme/api#5", "pull:acme/web#3"])
        let head = try XCTUnwrap(cards[0].ticket)
        XCTAssertEqual([head.key.key, head.title, head.count], ["KITE-12", "Seeking in the player", "2 pull requests"])
        XCTAssertEqual(cards[1].ticket, head)
        XCTAssertTrue(cards[0].facts.contains("also KITE-14"), "one for two tickets says also the other")
        XCTAssertEqual(cards[2].ticket?.key.key, "LOOM-3")
        XCTAssertNil(cards[3].ticket, "the one for no ticket is as it was")
    }

    func testThePullRequestsPagePutsATicketInTheBlockOfItsMostUrgent() throws {
        let page = PullsPage(s, now: Fixture.now)
        let first = try XCTUnwrap(page.groups.first)
        XCTAssertEqual(first.title, "Failing checks or a conflict")
        XCTAssertEqual(first.rows.map(\.id), ["acme/api#2", "acme/web#1", "acme/docs#4"])
        XCTAssertEqual(first.rows.map(\.next), ["A check fails", "Waits for a review", "A draft"])
        XCTAssertTrue(first.rows.allSatisfy { $0.ticket?.key.key == "KITE-12" && $0.keys.isEmpty })
        XCTAssertTrue(first.rows[0].facts.contains("also KITE-14"))
        XCTAssertFalse(page.groups.contains { $0.title == "Drafts" }, "the draft went with its ticket")
        XCTAssertNil(page.groups.first { $0.title == "Needs you" }?.rows.first?.ticket)
        XCTAssertTrue(page.summary.hasPrefix("2 of 5 wait for you."), page.summary)
    }

    func testAPullRequestOpenedFromTheListNamesItsTicketAtItsTop() throws {
        let line = try XCTUnwrap(ChangesPage(s, id: "acme/api#2", changes: .files([]), now: Fixture.now)?.ticket)
        XCTAssertEqual(line.key, KeyLink(key: "KITE-12", to: .task("KITE-12"), tracker: "https://tracker.example.com/browse/KITE-12"))
        XCTAssertEqual(line.title, "Seeking in the player")
        XCTAssertEqual(line.also, [KeyLink(key: "KITE-14", tracker: "https://tracker.example.com/browse/KITE-14")], "a ticket that is no task opens in the tracker")
        let other = try XCTUnwrap(ChangesPage(s, id: "acme/api#5", changes: .files([]), now: Fixture.now)?.ticket)
        XCTAssertEqual([other.key.key, other.title, other.key.tracker], ["LOOM-3", "", ""])
        XCTAssertNil(ChangesPage(s, id: "acme/web#3", changes: .files([]), now: Fixture.now)?.ticket)
    }

    func testATasksPullRequestNamesTheOtherTicketsItIsFor() {
        let row = TaskPullList(s, key: "KITE-12")?.rows.first
        XCTAssertEqual([row?.name, row?.state], ["#2", "open"])
        XCTAssertEqual(row?.extra, ["also KITE-14"])
    }
}
