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

    func testAPlanWaitsForTheOwnersYes() throws {
        let p = try XCTUnwrap(page("LAN-232"))
        XCTAssertEqual(p.crumb, "Checkout rewrite, take 3 › LAN-232", "the parent ticket is named only when it says more than the project")
        XCTAssertEqual(p.title, "Remember the delivery address")
        XCTAssertEqual(p.turn, Turn("mine"))
        XCTAssertEqual(p.turn.word, "Your turn")
        XCTAssertEqual(p.lines, ["Read the plan: build it, or say what to change"])
        XCTAssertNil(p.problem)
        XCTAssertEqual(p.button, CardButton(label: "Build this plan", primary: true, does: .send(Action(type: "task.build", task: "LAN-232"))))
        XCTAssertEqual(p.buttonNote, "No code is written before you agree.")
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

    func testATaskThatWasNotStartedOffersToStart() throws {
        let p = try XCTUnwrap(page("LAN-215"))
        XCTAssertEqual(p.turn.word, "Not started")
        XCTAssertEqual(p.button, CardButton(label: "Start with a plan", primary: true, does: .send(Action(type: "task.start", task: "LAN-215"))))
        XCTAssertEqual(p.buttonNote, "The assistant begins with a plan. You see the plan before any code is written.")
        XCTAssertNil(p.code)
        XCTAssertEqual(p.stages, [])
        XCTAssertNil(page("LAN-999"), "a task that is not there has no page")
    }

    func testTheListOfTasksPutsFirstWhatNeedsTheOwner() {
        let list = TasksPage(Fixture.snapshot, now: Fixture.now)
        XCTAssertEqual(list.sections.map(\.title), ["Checkout rewrite, take 3", "Search that finds things", "Other"])
        XCTAssertEqual(list.sections[0].rows.map(\.key), ["LAN-176", "LAN-204", "LAN-198", "LAN-187", "LAN-232", "LAN-211", "LAN-228", "LAN-215", "LAN-169"])
        XCTAssertFalse(list.sections.flatMap(\.rows).contains { $0.key == "LAN-150" }, "a closed task is not listed")
        XCTAssertEqual(list.sections[0].rows[4], TaskRow(key: "LAN-232", title: "Remember the delivery address", turn: Turn("mine"),
                                                         text: "Read the plan: build it, or say what to change"))
        XCTAssertEqual(list.sections[0].rows[6].text, "Waiting for Jonas Weber · 2 days")
        XCTAssertEqual(list.sections[2].rows.map(\.text), [""], "the word says it all")

        let own = Fixture.changed { $0["app"] = ["name": "Slackoff", "mode": "real"] }
        XCTAssertEqual(TasksPage(own, now: Fixture.now).sections, [], "tasks that were not read are not shown")
    }
}
