// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The demo's snapshot as the server sent it once (mobile/fixtures), and the
// moment it was taken: with that as "now", every word on Home is known.

import Foundation
import XCTest
@testable import Slackoff

enum Fixture {
    static let json: Data = {
        let url = Bundle(for: HomePageTests.self).url(forResource: "snapshot", withExtension: "json")!
        return try! Data(contentsOf: url)
    }()

    static let snapshot = try! JSONDecoder().decode(Snapshot.self, from: json)
    static let now = Words.date(snapshot.fetchedAt)!

    /// A snapshot that differs from the fixture in what a test needs.
    static func changed(_ change: (inout [String: Any]) -> Void) -> Snapshot {
        var tree = try! JSONSerialization.jsonObject(with: json) as! [String: Any]
        change(&tree)
        return try! JSONDecoder().decode(Snapshot.self, from: JSONSerialization.data(withJSONObject: tree))
    }

    /// The fixture as if it had been read at another moment.
    static func taken(at fetchedAt: String) -> Snapshot {
        changed { $0["fetchedAt"] = fetchedAt }
    }
}
