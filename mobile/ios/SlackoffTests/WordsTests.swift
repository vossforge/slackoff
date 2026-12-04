// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

import XCTest
@testable import Slackoff

final class WordsTests: XCTestCase {
    private let now = Words.date("2026-03-10T12:00:00Z")!

    func testSpans() {
        XCTAssertEqual(Words.span("2026-03-10T11:59:30Z", now: now), "a moment")
        XCTAssertEqual(Words.span("2026-03-10T11:59:00Z", now: now), "1 min")
        XCTAssertEqual(Words.span("2026-03-10T11:15:00Z", now: now), "45 min")
        XCTAssertEqual(Words.span("2026-03-10T11:00:00Z", now: now), "1 hour")
        XCTAssertEqual(Words.span("2026-03-10T06:10:00Z", now: now), "5 hours")
        XCTAssertEqual(Words.span("2026-03-09T12:00:00Z", now: now), "1 day")
        XCTAssertEqual(Words.span("2026-03-01T12:00:00Z", now: now), "9 days")
    }

    func testAgo() {
        XCTAssertEqual(Words.ago("", now: now), "")
        XCTAssertEqual(Words.ago("not a time", now: now), "")
        XCTAssertEqual(Words.ago("2026-03-10T12:00:20Z", now: now), "just now", "the server's clock may be a little ahead")
        XCTAssertEqual(Words.ago("2026-03-10T11:55:00Z", now: now), "5 min ago")
        XCTAssertEqual(Words.ago("2026-03-12T12:00:00Z", now: now), "in 2 days")
    }

    func testTimesWithAFractionAndAnOffset() {
        XCTAssertEqual(Words.date("2026-03-10T12:00:00.5Z"), now.addingTimeInterval(0.5))
        XCTAssertEqual(Words.date("2026-03-10T14:00:00.250+02:00"), now.addingTimeInterval(0.25))
        XCTAssertNil(Words.date("2026-03-10T12:00:00.Z"))
    }

    func testMomentsLessThanAMillisecondApartAreOrdered() {
        let a = Moment("2026-03-10T12:00:00.763537Z")!, b = Moment("2026-03-10T12:00:00.763538Z")!
        XCTAssertEqual(a.milliseconds, b.milliseconds)
        XCTAssertEqual(a.rest, 537_000)
        XCTAssertLessThan(a, b)
        XCTAssertLessThan(Moment("2026-03-10T12:00:00Z")!, a)
    }
}
