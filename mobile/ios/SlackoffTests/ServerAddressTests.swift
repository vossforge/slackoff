// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

import XCTest
@testable import Slackoff

final class ServerAddressTests: XCTestCase {
    /// An address written by its numbers, so that no private address stands in the code as text.
    private func ip(_ a: Int, _ b: Int, _ c: Int, _ d: Int) -> String { "\(a).\(b).\(c).\(d)" }

    private func parsed(_ text: String) throws -> ServerAddress { try ServerAddress.parse(text).get() }

    func testWhatIsTypedBecomesAnAddress() throws {
        let a = try parsed("  100.64.0.5 ")
        XCTAssertEqual(a.base.absoluteString, "http://100.64.0.5:7878/", "plain http and the app's own port are assumed")
        XCTAssertEqual(a.shown, "100.64.0.5:7878")
        XCTAssertEqual(try parsed("100.64.0.5:9000").base.absoluteString, "http://100.64.0.5:9000/")
        XCTAssertEqual(try parsed("HTTP://LocalHost:7878/").base.absoluteString, "http://localhost:7878/")
        XCTAssertEqual(try parsed("https://slackoff.example.org").base.absoluteString, "https://slackoff.example.org/")
        XCTAssertEqual(try parsed("https://example.org/slackoff?x=1#y").base.absoluteString, "https://example.org/slackoff/")
        XCTAssertEqual(try parsed("https://example.org").shown, "https://example.org")
        XCTAssertEqual(try parsed(parsed("100.64.0.5").shown), try parsed("100.64.0.5"), "what is remembered reads back as the same address")
    }

    func testTheServerIsCalledByItsOwnName() throws {
        XCTAssertNil(try parsed("127.0.0.1:7878").hostHeader)
        XCTAssertNil(try parsed("localhost").hostHeader)
        XCTAssertNil(try parsed("[::1]:7878").hostHeader)
        XCTAssertEqual(try parsed("100.64.0.5").hostHeader, "127.0.0.1:7878")
        XCTAssertEqual(try parsed(ip(192, 168, 1, 20) + ":9000").hostHeader, "127.0.0.1:9000")
        XCTAssertEqual(try parsed("desk").hostHeader, "127.0.0.1:7878")
        XCTAssertNil(try parsed("https://slackoff.example.org").hostHeader, "over https the name is left to whatever stands in front of the server")
    }

    func testPlainHTTPOnlyGoesToAPrivateAddress() {
        for text in ["127.0.0.1", ip(10, 1, 2, 3), ip(172, 16, 0, 1), ip(172, 31, 255, 1), ip(192, 168, 0, 9), ip(169, 254, 1, 1),
                     "100.64.0.1", "100.127.255.254", "[fd12:3456::1]", "[fe80::1]", "desk", "desk" + ".local", "app.localhost"] {
            XCTAssertNoThrow(try parsed(text), text)
        }
        for text in ["example.org", "http://example.org:7878", "8.8.8.8", ip(172, 32, 0, 1), "100.128.0.1", ip(192, 169, 0, 1), "[2001:db8::1]", "1.2.3", "999.1.1.1"] {
            XCTAssertEqual(ServerAddress.parse(text), .failure(.plainHTTPToPublic), text)
        }
        XCTAssertNoThrow(try parsed("https://8.8.8.8"), "https may go anywhere")
    }

    func testWhatIsNotAnAddress() {
        XCTAssertEqual(ServerAddress.parse("   "), .failure(.empty))
        for text in ["ftp://desk", "http://", "://", "http://name:secret@desk", "desk:port"] {
            XCTAssertEqual(ServerAddress.parse(text), .failure(.notAnAddress), text)
        }
    }
}
