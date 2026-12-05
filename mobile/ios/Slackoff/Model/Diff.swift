// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of a pull request as the server gives them at `api/diff`:
// files, and in each the lines that were added, removed or stand around them.

import Foundation

struct Diff: Decodable, Equatable, Sendable {
    var files: [DiffFile] = []

    init(from decoder: Decoder) throws {
        files = try decoder.container(keyedBy: Field.self).decode([DiffFile].self, forKey: Field("files"))
    }
}

struct DiffFile: Decodable, Equatable, Identifiable, Sendable {
    var name = ""
    var added = 0
    var removed = 0
    var lines: [DiffLine] = []
    var id: String { name }

    /// A test is folded until something is said about it: the change itself is read first.
    var isTest: Bool { name.contains("_test.") || name.contains(".test.") || name.contains(".spec.") || ("/" + name).contains("/test/") || ("/" + name).contains("/tests/") }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        name = c.read("name", or: "")
        added = c.read("added", or: 0)
        removed = c.read("removed", or: 0)
        lines = c.read("lines", or: [])
    }
}

/// `kind` is add, del, ctx, or cut for a place where lines were left out.
struct DiffLine: Decodable, Equatable, Sendable {
    var kind = ""
    var old = 0
    var new = 0
    var text = ""

    /// The number a comment on this line is filed under, and on which side of the change.
    var number: Int { kind == "del" ? old : new }
    var side: String { kind == "del" ? "old" : "new" }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        kind = c.read("kind", or: "")
        old = c.read("old", or: 0)
        new = c.read("new", or: 0)
        text = c.read("text", or: "")
    }
}

/// The changes of one pull request, as far as the phone has them.
enum Changes: Equatable, Sendable {
    case loading
    case failed
    case files([DiffFile])
}
