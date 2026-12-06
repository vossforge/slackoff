// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A task's page and the list of tasks say what the browser client says for
// the same snapshot.

import XCTest
@testable import Slackoff

final class TaskPageTests: XCTestCase {
    private let utc = TimeZone(identifier: "UTC")!

    private func page(_ key: String, _ s: Snapshot = Fixture.snapshot) -> TaskPage? {
        TaskPage(s, key: key, now: Fixture.now, zone: utc)
    }

    private func withTask(_ key: String, _ change: @escaping (inout [String: Any]) -> Void) -> Snapshot {
        Fixture.changed { tree in
            var tasks = tree["tasks"] as! [[String: Any]]
            let i = tasks.firstIndex { $0["key"] as? String == key }!
            change(&tasks[i])
            tree["tasks"] = tasks
        }
    }

    func testTheTicketIsShownShortAndAsWrittenWithItsComments() throws {
        let reading = try XCTUnwrap(page("LAN-204"))
        XCTAssertTrue(reading.readingTicket)
        XCTAssertNil(reading.ticket)
        let p = try XCTUnwrap(TaskPage(Fixture.snapshot, key: "LAN-204", ticket: .read(Fixture.taskExtras.ticket), now: Fixture.now, zone: utc))
        XCTAssertFalse(p.readingTicket)
        XCTAssertFalse(p.ticketFailed)
        // a ticket that could not be read: the task's own words and a way to try again, never an endless wait
        let failed = try XCTUnwrap(TaskPage(Fixture.snapshot, key: "LAN-204", ticket: .failed, now: Fixture.now, zone: utc))
        XCTAssertFalse(failed.readingTicket)
        XCTAssertTrue(failed.ticketFailed)
        XCTAssertNil(failed.ticket)
        XCTAssertFalse(failed.summary.isEmpty)
        XCTAssertEqual(p.ticketTitle, "Ticket")
        XCTAssertEqual(p.tracker, "https://tracker.example.test/LAN-204")
        let ticket = try XCTUnwrap(p.ticket)
        XCTAssertTrue(ticket.hasShort)
        XCTAssertEqual(ticket.what, "Let a returning buyer pay without getting up.")
        XCTAssertEqual(ticket.needed.count, 4)
        XCTAssertTrue(ticket.original.hasPrefix("## Why"))
        XCTAssertEqual(ticket.byline, "Reported by Mira Okafor · 28 Nov")
        XCTAssertEqual(ticket.comments, [TicketText.Comment(id: 0, head: "Tomas Lind · 29 Nov", text: "The provider's sandbox allows 20 requests a second and holds grudges. Cache the list call.")])
        XCTAssertEqual(TaskPage.commentsTitle(1), "Comments (1)")
        XCTAssertEqual(TaskPage.commentPlaceholder("LAN-204"), "Your comment on LAN-204")
        XCTAssertEqual([TaskPage.shortVersion, TaskPage.originalText, TicketText.neededTitle, TaskPage.reply, TaskPage.postInTracker],
                       ["Short version", "Original text", "Must be true when done:", "Reply", "Post in the tracker"])
        XCTAssertEqual(TicketText.posting("Cached.", on: "LAN-204"),
                       Confirm(title: "Post this comment?", lines: ["It will be posted on LAN-204 in the tracker, under your name."], quote: "Cached.", yes: "Post my comment"))
        XCTAssertNil(TaskPage(Fixture.snapshot, key: "LAN-204", ticket: .read(nil), now: Fixture.now, zone: utc)?.ticket, "no ticket: the summary stays")
    }

    func testATaskIsClosedAfterSayingWhatIsLost() throws {
        XCTAssertNil(page("LAN-204")?.close, "a task the server does not let close")
        let safe = withTask("LAN-204") { $0["closing"] = ["safe": true, "text": "Nothing is lost."] }
        XCTAssertEqual(page("LAN-204", safe)?.close, CardButton(label: "Close the task", does: .send(Action(type: "task.close", task: "LAN-204")),
            confirm: Confirm(title: "Close LAN-204?", lines: ["Nothing is lost.", "The task leaves your lists; what was said in its chat stays."], yes: "Close the task"), done: "The task is closed"))
        let losing = withTask("LAN-204") { $0["closing"] = ["safe": false, "text": "Two local branches are deleted."] }
        var lose = Action(type: "task.close", task: "LAN-204")
        lose.mode = "lose"
        XCTAssertEqual(page("LAN-204", losing)?.close, CardButton(label: "Close the task", does: .send(lose),
            confirm: Confirm(title: "Close LAN-204?", lines: ["The task leaves your lists; what was said in its chat stays."], warning: "Two local branches are deleted.", yes: "Close it and lose that work"), done: "The task is closed"))
    }

    func testATaskNotStartedCanBePlannedOvernight() throws {
        let p = try XCTUnwrap(page("LAN-215"))
        XCTAssertEqual(p.night, CardButton(label: "Plan overnight", does: .send(Action(type: "task.night", task: "LAN-215"))))
        XCTAssertNil(p.queuedForNight)
        XCTAssertEqual(TaskPage.nightTitle, "The plan is written in the quiet hours, while Overnight work is on")
        let queued = Fixture.changed { tree in
            tree["queue"] = (tree["queue"] as! [[String: Any]]) + [["text": "Plan it", "when": "overnight", "task": "LAN-215"]]
        }
        let later = try XCTUnwrap(page("LAN-215", queued))
        XCTAssertNil(later.night)
        XCTAssertEqual(later.queuedForNight, "Queued for the night")
    }

    func testThePlanCanBeEditedAndTheDocumentsAreListed() throws {
        let plan = try XCTUnwrap(page("LAN-232"))
        XCTAssertEqual(plan.planEdit, Action(type: "task.plan", task: "LAN-232"))
        XCTAssertTrue(plan.planOpen)
        XCTAssertEqual([TaskPage.editPlan, TaskPage.editPlanNote, TaskPage.savePlan, TaskPage.cancel, TaskPage.planChanged],
                       ["Edit the plan", "Or tell the assistant in the chat what to change.", "Save the plan", "Cancel", "The plan is changed"])
        XCTAssertNil(page("LAN-204")?.planEdit, "past the plan it is not edited")

        let docs = try XCTUnwrap(page("LAN-204")).documents
        XCTAssertEqual(docs.map(\.label), ["internal/pay/token.go", "Saved cards: copy for the buttons", "Saved cards: the API on a napkin", "saved-card-flow.png"])
        XCTAssertEqual(docs[0], TaskDocument(id: 0, label: "internal/pay/token.go", note: "File · 3 Dec", to: nil,
                                             link: "https://code.example.test/shop/blob/main/internal/pay/token.go"))
        XCTAssertEqual(docs[3].note, "Attachment · 28 Nov")
        XCTAssertEqual(TaskPage.documentsTitle, "Documents")
        XCTAssertNotNil(page("LAN-204")?.writeDocument, "a document can be asked for in the demo")
        XCTAssertNotNil(page("LAN-204", Fixture.changed { $0["app"] = ["name": "Slackoff", "mode": "real"] })?.writeDocument, "and with one's own data")
    }

    func testAPlanWaitsForTheOwnersYes() throws {
        let p = try XCTUnwrap(page("LAN-232"))
        XCTAssertEqual(p.crumb, "Checkout rewrite, take 3 › LAN-232 · In progress", "the parent ticket is named only when it says more than the project")
        XCTAssertEqual(p.title, "Remember the delivery address")
        XCTAssertEqual(p.turn, Turn("mine"))
        XCTAssertEqual(p.turn.word, "Your turn")
        XCTAssertEqual(p.lines, ["Read the plan: build it, or say what to change"])
        XCTAssertNil(p.problem)
        XCTAssertEqual(p.button, CardButton(label: "Build this plan", primary: true, does: .send(Action(type: "task.build", task: "LAN-232"))))
        XCTAssertEqual(p.buttonNote, "No code is written before you agree.")
        XCTAssertEqual(p.chat, Lead(label: "Open the chat", to: .chat(task: "LAN-232")))
        XCTAssertEqual(p.stages, ["Plan", "Assistant works", "Your review", "Colleagues' review", "Merge", "Release"])
        XCTAssertEqual(p.stage, 0)
        XCTAssertEqual(p.stageSince, "4 Dec")
        XCTAssertEqual(p.ticketTitle, "Ticket")
        XCTAssertEqual(p.summary, "A returning buyer does not type the street again. Or the city. Or anything.")
        XCTAssertEqual(p.code, [])
        XCTAssertTrue(p.plan.hasPrefix("1. Keep the last three addresses of a buyer, newest first.\n2. Offer them above the form"))
        XCTAssertTrue(p.planOpen, "the plan is what the page is about until it is agreed")
        XCTAssertNil(p.doing)
        XCTAssertEqual(p.did, ["Wrote the plan · done · 1 hour ago", "Read the ticket and the address form · done · 2 hours ago"])
        XCTAssertEqual(p.tests, "The assistant's tests are still running")
    }

    func testWhileTheAssistantWorksThePageSaysWhatItDoes() throws {
        let p = try XCTUnwrap(page("LAN-211"))
        XCTAssertEqual(p.turn.word, "Assistant")
        XCTAssertEqual(p.lines, ["Testing the guest form with emoji in every field · 14 min"])
        XCTAssertNil(p.button, "nothing is asked of the owner")
        XCTAssertEqual(p.stage, 1)
        XCTAssertEqual(p.stageSince, "3 Dec")
        XCTAssertFalse(p.planOpen)
        XCTAssertEqual(p.doing, "Now: Testing the guest form with emoji in every field · 14 min")
        XCTAssertEqual(p.did.first, "Testing the guest form with emoji in every field · working · 14 min ago")
    }

    func testSeveralThingsToDoAreListedAndTheCodeIsNamed() throws {
        let p = try XCTUnwrap(page("LAN-204"))
        XCTAssertEqual(p.lines, ["Review and approve “Pay without finding the wallet”", "Review and approve “Explain saved cards to future us”"])
        XCTAssertNil(p.button)
        XCTAssertEqual(p.code?.first, CodeRow(id: "lantern/api@agent/LAN-204-saved-cards", title: "Pay without finding the wallet", badge: "Local",
                                              name: "lantern/api · local branch", turn: Turn("mine"), text: "Review and approve", reviewers: ""))
        XCTAssertEqual(p.code?.count, 2)
        XCTAssertFalse(p.everythingMerged)
        XCTAssertEqual(p.openItems, ["Question: Hide an expired card, or show it with a tiny tombstone?"])
        XCTAssertFalse(p.blocked)
        XCTAssertEqual(p.decisions, ["Only the last four digits and the brand leave the building"])
        XCTAssertEqual(p.tests, "The assistant's own tests passed")
        XCTAssertEqual(p.notes, ["Ran 42 payment tests; all passed, none were bribed", "Got a card declined in the sandbox, on purpose this time"])
        XCTAssertEqual(p.did.count, 6)
        XCTAssertEqual(p.did.first, "A second model looked for trouble and left disappointed · done · 3 hours ago", "the newest first")
    }

    func testAProblemIsSaidOnceAndMergedCodeIsPutAway() throws {
        let failing = try XCTUnwrap(page("LAN-176"))
        XCTAssertEqual(failing.turn.word, "Problem")
        XCTAssertEqual(failing.lines, ["Checks are failing on “Order confirmation, sent only once”"])
        XCTAssertNil(failing.problem, "the line above says it already")
        XCTAssertEqual(failing.code, [CodeRow(id: "lantern/api#398", title: "Order confirmation, sent only once", badge: "Open", name: "lantern/api #398",
                                              turn: Turn("problem"), text: "Checks are failing", reviewers: "Jonas Weber has not answered")])
        XCTAssertEqual(failing.stageSince, "28 Nov")

        let released = try XCTUnwrap(page("LAN-169"))
        XCTAssertTrue(released.everythingMerged)
        XCTAssertEqual(released.code?.first?.text, "Merged")
        XCTAssertEqual(released.did, ["Everything is merged; waiting for the release · waiting · 2 days ago"])

        let unfinished = try XCTUnwrap(page("LAN-211", Fixture.changed { tree in
            var derived = tree["derived"] as! [String: Any], tasks = derived["tasks"] as! [String: Any]
            var view = tasks["LAN-211"] as! [String: Any]
            view["running"] = false
            view["problem"] = "The assistant stopped: the tests did not start"
            tasks["LAN-211"] = view
            derived["tasks"] = tasks
            tree["derived"] = derived
        }))
        XCTAssertEqual(unfinished.problem, "The assistant stopped: the tests did not start")
        XCTAssertNil(unfinished.doing)
        XCTAssertEqual(unfinished.did.first, "Testing the guest form with emoji in every field · unfinished · 14 min ago")
    }

    func testATicketBegunOutsideTheAppGoesOnWhereItIsWithNoPlanToAskFor() throws {
        // the server settles a ticket whose pull request is open: begun, at its stage, in its column
        let begun = Fixture.changed { tree in
            tree["tasks"] = (tree["tasks"] as! [[String: Any]]).map { t in
                guard t["key"] as? String == "LAN-215" else { return t }
                var t = t
                t["started"] = true
                t["stage"] = 3
                return t
            }
            var derived = tree["derived"] as! [String: Any]
            var views = derived["tasks"] as! [String: Any]
            var view = views["LAN-215"] as! [String: Any]
            view["turn"] = "colleagues"
            view["text"] = "Waiting for a review"
            view["column"] = 3
            views["LAN-215"] = view
            derived["tasks"] = views
            tree["derived"] = derived
        }
        let p = try XCTUnwrap(page("LAN-215", begun))
        XCTAssertEqual(p.turn.word, "Colleagues")
        XCTAssertNil(p.button, "no plan is asked for, the code is written")
        XCTAssertNil(p.night)
        XCTAssertNil(p.planEdit)
        XCTAssertFalse(p.planOpen)
        XCTAssertEqual(p.stage, 3)
        XCTAssertEqual(p.stages[p.stage], "Colleagues' review")
    }

    func testATaskThatWasNotStartedOffersToStart() throws {
        let p = try XCTUnwrap(page("LAN-215"))
        XCTAssertEqual(p.turn.word, "Not started")
        XCTAssertEqual(p.button, CardButton(label: "Start with a plan", primary: true, does: .send(Action(type: "task.start", task: "LAN-215"))))
        XCTAssertEqual(p.buttonNote, "The assistant begins with a plan. You see the plan before any code is written.")
        XCTAssertNil(p.code)
        XCTAssertNil(p.chat, "there is nothing to talk about before the task is started")
        XCTAssertEqual(p.stages, [])
        XCTAssertNil(page("LAN-999"), "a task that is not there has no page")
    }

    // A task's pull requests from every repository, as the browser client lists them.

    func testPullRequestsInTwoRepositoriesAreListedByRepositoryUnderOneTask() throws {
        let s = Fixture.snapshot
        XCTAssertEqual(TaskPullList(s, key: "LAN-176"), TaskPullList(count: "2 pull requests", rows: [
            .init(id: "lantern/api#398", repo: "lantern/api", name: "#398", state: "open", about: "Order confirmation, sent only once",
                  to: .changes("lantern/api#398"), out: "https://code.example.test/lantern/api/pull/398"),
            // read from a repository not worked on: there is no page for it in the app, only the code host
            .init(id: "lantern/web#379", repo: "lantern/web", name: "#379", state: "merged", about: "Order confirmation page reads the sent flag",
                  to: nil, out: "https://code.example.test/lantern/web/pull/379"),
        ]), "one short line each, the repository first")
        let one = try XCTUnwrap(TaskPullList(s, key: "LAN-198"))
        XCTAssertEqual(one.count, "1 pull request in lantern/web", "one repository is said once, over the lines")
        XCTAssertEqual(one.rows.map { [$0.repo, $0.name, $0.state] }, [["", "#388", "open"]])
        XCTAssertNil(TaskPullList(s, key: "LAN-215"), "a task with no pull request lists none")
    }

    func testAPullRequestClosedFromTheAppSaysWhyOnItsTask() throws {
        let closed = Fixture.changed { tree in
            var derived = tree["derived"] as! [String: Any]
            var tasks = derived["tasks"] as! [String: Any]
            var task = tasks["LAN-198"] as! [String: Any]
            task["pulls"] = [["id": "lantern/web#370", "repo": "lantern/web", "number": 370, "title": "Old", "state": "closed", "reason": "No longer needed"]]
            tasks["LAN-198"] = task
            derived["tasks"] = tasks
            tree["derived"] = derived
        }
        XCTAssertEqual(TaskPullList(closed, key: "LAN-198")?.rows.first?.state, "Closed: No longer needed")
    }

    func testTheMarkComesOnlyWhereTheTaskAndItsPullRequestsDisagree() {
        XCTAssertEqual(TaskPullList(Fixture.snapshot, key: "LAN-169")?.off, "All merged, the task is not done")
        XCTAssertEqual(TaskPullList(Fixture.snapshot, key: "LAN-176")?.off, "")
    }

    func testTheTaskPageSaysTheTrackerStateAndTheAssigneeAndItsPullRequests() throws {
        let p = try XCTUnwrap(page("LAN-176"))
        XCTAssertEqual(p.crumb, "Checkout rewrite, take 3 › LAN-176 · In review · Demo Owner")
        XCTAssertEqual(p.tracker, "https://tracker.example.test/LAN-176", "its key in the crumb opens the ticket in the tracker")
        // over its Code section only the pull requests the Code section does not show
        XCTAssertEqual(p.pulls?.count, "1 more pull request")
        XCTAssertEqual(p.pulls?.rows.map(\.name), ["#379"])
        XCTAssertNil(try XCTUnwrap(page("LAN-187")).pulls, "all of them in Code: nothing over it")
        // a board card names only those that wait on the owner: its number and what is wanted
        let cards = Dictionary(uniqueKeysWithValues: (ProjectPage(Fixture.snapshot, id: "checkout", now: Fixture.now, zone: utc)?.board.flatMap(\.cards) ?? []).map { ($0.key, $0) })
        XCTAssertEqual(cards["LAN-176"]?.pulls?.rows, [.init(id: "lantern/api#398", name: "#398", state: "Checks are failing", to: .changes("lantern/api#398"), wrong: true)])
        XCTAssertEqual(cards["LAN-187"]?.pulls?.rows.map { [$0.name, $0.state] }, [["#405", "ready to merge"]])
        XCTAssertEqual(cards["LAN-204"]?.pulls?.rows.map(\.repo), ["lantern/api", "lantern/docs"], "local branches in two repositories are named by repository")
        XCTAssertNil(cards["LAN-228"]?.pulls, "a calm card says nothing of them")
        XCTAssertEqual(cards["LAN-176"]?.pulls?.count, "")
    }

    func testAKeyLeadsToItsTaskAndToTheTracker() {
        XCTAssertEqual(KeyLink(Fixture.snapshot, key: "LAN-176"), KeyLink(key: "LAN-176", to: .task("LAN-176"), tracker: "https://tracker.example.test/LAN-176"))
        XCTAssertEqual(KeyLink(Fixture.snapshot, key: "OPS-9"), KeyLink(key: "OPS-9"), "a key no task of the app has is only named")
    }
}
