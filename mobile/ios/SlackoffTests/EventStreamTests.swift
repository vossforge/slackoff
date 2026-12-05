// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

import XCTest
@testable import Slackoff

final class EventStreamTests: XCTestCase {
    func testEventsAsTheServerWritesThem() {
        var parser = EventStreamParser()
        let events = parser.take(Array("retry: 5000\n\nevent: snapshot\ndata: {\"a\":1}\n\n: still here\n\nevent: snapshot\ndata: {\"a\":2}\n\n".utf8))
        XCTAssertEqual(events, [ServerEvent(name: "snapshot", data: "{\"a\":1}"), ServerEvent(name: "snapshot", data: "{\"a\":2}")])
    }

    func testAnEventMayArriveInPieces() {
        var parser = EventStreamParser()
        var events: [ServerEvent] = []
        for piece in ["event: snap", "shot\r\nda", "ta: one\r\ndata: two\r\n", "\r\n", "data: later"] {
            events += parser.take(Array(piece.utf8))
        }
        XCTAssertEqual(events, [ServerEvent(name: "snapshot", data: "one\ntwo")], "an event without its empty line has not ended yet")
    }

    func testAnEventWithoutANameIsAMessage() {
        var parser = EventStreamParser()
        XCTAssertEqual(parser.take(Array("data:x\n\nevent: named\n\ndata: y\n\n".utf8)),
                       [ServerEvent(name: "message", data: "x"), ServerEvent(name: "message", data: "y")],
                       "a name with no data sends nothing and does not stick to the next event")
    }
}
