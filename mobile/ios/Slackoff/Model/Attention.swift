// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What waits for the owner now, as the server tells it at `api/attention`:
// one line per thing, in generic words, and where tapping it leads. This is
// what a notification on the phone says; it never names a title.

import Foundation

/// One thing that waits for the owner.
struct AttentionItem: Decodable, Equatable, Sendable {
    /// Stays the same for as long as the thing waits, such as "review:r1".
    var id: String
    /// What sort of thing it is: "review", "changes", "task" and so on.
    var kind: String
    /// Generic words, such as "Your review is asked".
    var text: String
    /// Where it opens: "task:<key>", "changes:<id>", "review:<id>" or "home".
    var open: String

    init(id: String, kind: String = "", text: String, open: String = "home") {
        self.id = id
        self.kind = kind
        self.text = text
        self.open = open
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        kind = c.read("kind", or: "")
        text = c.read("text", or: "")
        open = c.read("open", or: "home")
    }

    /// The page a notification opens; nil means Home.
    var place: Place? { Self.place(open) }

    /// "review:r1" is the review r1; "home", and what this app does not know, is Home.
    static func place(_ open: String) -> Place? {
        func after(_ prefix: String) -> String? {
            guard open.hasPrefix(prefix) else { return nil }
            let rest = String(open.dropFirst(prefix.count))
            return rest.isEmpty ? nil : rest
        }
        if let key = after("task:") { return .task(key) }
        if let id = after("changes:") { return .changes(id) }
        if let id = after("review:") { return .review(id) }
        return nil
    }
}

/// The answer of `api/attention`.
struct Attention: Decodable, Equatable, Sendable {
    var mode = "demo"
    var items: [AttentionItem] = []

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        guard c.contains(Field("items")) else { throw ServerError.notSlackoff }
        mode = c.read("mode", or: "demo")
        // a thing without an id cannot be told apart from the next one, so it is left out
        items = c.read("items", or: [AttentionItem]()).filter { !$0.id.isEmpty }
    }
}

/// What the server says when it registers this phone: the device's id, and the key that names it from now on.
struct Registered: Decodable, Equatable, Sendable {
    var id: String
    /// Given only when a new device is registered.
    var key: String?

    init(id: String, key: String? = nil) {
        self.id = id
        self.key = key
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        guard c.contains(Field("id")) else { throw ServerError.notSlackoff }
        id = c.read("id", or: "")
        let key: String = c.read("key", or: "")
        self.key = key.isEmpty ? nil : key
    }
}

/// The words of the notifications switch on the System page, under "This phone".
enum NotifyWords {
    static let title = "Tell me when something new waits for me"
    static let note = "The phone asks the server every so often; the notification names only what kind of thing waits, never its title."
    /// Added to what the phone keeps, while notifications are on.
    static let kept = "With notifications on, the phone also keeps the key the server knows it by."
}
