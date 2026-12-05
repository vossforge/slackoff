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

    /// The changes of the demo's pull request lantern/web#388, as the server sent them once.
    static let diffJSON: Data = try! Data(contentsOf: Bundle(for: HomePageTests.self).url(forResource: "diff", withExtension: "json")!)
    static let files = try! JSONDecoder().decode(Diff.self, from: diffJSON).files

    /// What the demo says about the task LAN-204 at `api/task`, and its conversation with the assistant.
    static let taskJSON: Data = try! Data(contentsOf: Bundle(for: HomePageTests.self).url(forResource: "task", withExtension: "json")!)
    static let taskExtras = try! JSONDecoder().decode(TaskExtras.self, from: taskJSON)
    static let taskTalk = taskExtras.conversation
    /// The demo's general conversation, as `api/conversation` gave it once.
    static let talkJSON: Data = try! Data(contentsOf: Bundle(for: HomePageTests.self).url(forResource: "conversation", withExtension: "json")!)
    static let talk = try! JSONDecoder().decode(Conversation.self, from: talkJSON)

    /// A note of the demo's project "checkout", as `api/note` gave it once.
    static let noteJSON: Data = try! Data(contentsOf: Bundle(for: HomePageTests.self).url(forResource: "note", withExtension: "json")!)
    static let note = try! JSONDecoder().decode(NoteText.self, from: noteJSON)

    /// A snapshot of one's own data (mobile/fixtures/snapshot-own.json): the settings, the code hosts, what the assistant knows and learned.
    static let ownJSON: Data = try! Data(contentsOf: Bundle(for: HomePageTests.self).url(forResource: "snapshot-own", withExtension: "json")!)
    static let own = try! JSONDecoder().decode(Snapshot.self, from: ownJSON)

    /// One's own data that differs in what a test needs.
    static func ownChanged(_ change: (inout [String: Any]) -> Void) -> Snapshot {
        var tree = try! JSONSerialization.jsonObject(with: ownJSON) as! [String: Any]
        change(&tree)
        return try! JSONDecoder().decode(Snapshot.self, from: JSONSerialization.data(withJSONObject: tree))
    }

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
