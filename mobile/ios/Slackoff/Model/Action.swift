// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the owner can do from a page: a button in words, and what pressing
// it means. Nothing is sent before the owner presses.

import Foundation

/// One thing the owner did, as the server takes it at `api/action`. Only what is set travels.
struct Action: Encodable, Equatable, Sendable {
    var type: String
    var id: String?
    var task: String?
    var answer: String?
    var days: Int?
}

/// A page the app can open from another one.
enum Place: Hashable, Sendable {
    case task(String)
}

/// What pressing a button means.
enum Deed: Equatable, Sendable {
    /// Goes to the server at once.
    case send(Action)
    /// Opens a box for an answer in the owner's own words to this question.
    case ownAnswer(question: String)
    /// Puts a text where the owner can paste it from.
    case copy(String)
}

struct CardButton: Equatable, Identifiable, Sendable {
    var label: String
    /// The one the page expects: it is filled.
    var primary = false
    var does: Deed
    var id: String { label }
}

/// The way from a card into the thing it is about, named in words.
struct Lead: Equatable, Sendable {
    var label: String
    var to: Place
}
