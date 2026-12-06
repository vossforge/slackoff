// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A refresh shows what was read before at once; each block still being read
// says so quietly, and fills when its read lands. The same as the browser.

import XCTest
@testable import Slackoff

final class ReadingTests: XCTestCase {
    private func reading(_ blocks: [String: Bool], _ change: (inout [String: Any]) -> Void = { _ in }) -> Snapshot {
        Fixture.changed { tree in
            tree["reading"] = blocks
            change(&tree)
        }
    }

    func testEachBlockBeingReadSaysSoBesideWhatWasReadBefore() {
        let s = reading(["code": true, "tracker": true, "alerts": true])
        XCTAssertEqual(s.reading, Reading(code: true, tracker: true, alerts: true))
        let home = HomePage(s, now: Fixture.now)
        XCTAssertEqual(home.chatLook?.text, "Reading…")
        XCTAssertEqual(home.chatLook?.looking, true)
        let mine = home.sections.first { $0.title == "My pull requests" }
        XCTAssertTrue(mine?.reading == true && mine?.cards.isEmpty == false, "the pull requests read before are shown, and marked")
        XCTAssertEqual(home.sections.first { $0.title == "Colleagues ask" }?.reading, false, "the chat is not read: no mark")
        XCTAssertTrue(PullsPage(s, now: Fixture.now).summary.hasSuffix(Reading.mark))
        XCTAssertTrue(ErrorsPage(s, now: Fixture.now).note.hasSuffix(Reading.mark))
        XCTAssertTrue(ProjectPage(s, id: "checkout", now: Fixture.now)?.facts.contains(ProjectPage.readingTracker) == true)
    }

    func testABlockWithNothingYetWaitsForItsReadInsteadOfSayingNothingNeedsYou() {
        let s = reading(["code": true, "chat": true]) { tree in
            tree["pullRequests"] = [[String: Any]]()
            tree["reviewRequests"] = [[String: Any]]()
            var chat = tree["chat"] as! [String: Any]
            chat["items"] = [[String: Any]]()
            tree["chat"] = chat
        }
        let home = HomePage(s, now: Fixture.now)
        XCTAssertNil(home.nothing, "nothing is said to need the owner while blocks are read")
        XCTAssertTrue(home.sections.contains { $0.title == "Colleagues ask" && $0.reading && $0.cards.isEmpty })
        XCTAssertEqual(PullsPage(s, now: Fixture.now).nothing, "Reading your pull requests…")
    }

    func testWhenEveryReadHasLandedNoBlockSaysReading() {
        let home = HomePage(Fixture.snapshot, now: Fixture.now)
        XCTAssertFalse(home.sections.contains { $0.reading })
        XCTAssertEqual(home.chatLook?.looking, false)
        XCTAssertFalse(ErrorsPage(Fixture.snapshot, now: Fixture.now).note.hasSuffix(Reading.mark))
        XCTAssertEqual(ProjectPage(Fixture.snapshot, id: "checkout", now: Fixture.now)?.facts.contains(ProjectPage.readingTracker), false)
    }
}
