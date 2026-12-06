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

    init(name: String, added: Int = 0, removed: Int = 0, lines: [DiffLine] = []) {
        self.name = name
        self.added = added
        self.removed = removed
        self.lines = lines
    }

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

/// A folder of changed files: `name` is what its row shows, `path` the whole way from the top.
struct Folder: Equatable, Sendable {
    var name: String
    var path: String
    var folders: [Folder] = []
    var files: [TreeFile] = []
    var count: Int { files.count + folders.reduce(0) { $0 + $1.count } }
    var added: Int { files.reduce(0) { $0 + $1.added } + folders.reduce(0) { $0 + $1.added } }
    var removed: Int { files.reduce(0) { $0 + $1.removed } + folders.reduce(0) { $0 + $1.removed } }
}

/// A changed file: `name` is its last part, `path` the name its diff goes by.
struct TreeFile: Equatable, Sendable {
    var name: String
    var path: String
    var added: Int
    var removed: Int
}

/// A row of the list of changed files: a folder that folds, or a file that goes to its diff.
struct TreeRow: Equatable, Sendable, Identifiable {
    var depth: Int
    var label: String
    var path: String
    var folder: Bool
    var added: Int
    var removed: Int
    var count = 1
    var open = true
    var id: String { (folder ? "dir:" : "file:") + path }
    /// "src/app/ui/ · 3 files" for a folder; a file is its name.
    var title: String { folder ? "\(label)/ · \(count == 1 ? "1 file" : "\(count) files")" : label }
}

/// The changed files of a pull request as folders, as the web shows them: one
/// row per folder with how many files changed under it and its +/−, and a
/// folder that only holds one folder is one row with it ("src/app/ui").
enum FileTree {
    /// At or under this many files the list stays flat: a tree would only add rows.
    static let flatUpTo = 5

    static func asTree(_ files: [DiffFile]) -> Bool { files.count > flatUpTo && files.contains { $0.name.contains("/") } }

    /// The key a folder's folding is kept under on the page, apart from the files'.
    static func key(_ path: String) -> String { "tree:" + path }

    /// The files under a top folder with no name, which is never a row of its own.
    static func of(_ files: [DiffFile]) -> Folder {
        final class Node {
            let name: String, path: String
            var order: [String] = []
            var folders: [String: Node] = [:]
            var files: [TreeFile] = []
            init(_ name: String, _ path: String) { self.name = name; self.path = path }
        }
        let top = Node("", "")
        for f in files {
            let parts = f.name.split(separator: "/").map(String.init)
            var at = top
            for part in parts.dropLast() {
                let path = at.path.isEmpty ? part : at.path + "/" + part
                if let next = at.folders[part] { at = next } else {
                    let next = Node(part, path)
                    at.folders[part] = next
                    at.order.append(part)
                    at = next
                }
            }
            at.files.append(TreeFile(name: parts.last ?? f.name, path: f.name, added: f.added, removed: f.removed))
        }
        func build(_ n: Node) -> Folder {
            var node = n, label = n.name
            // one folder in a folder and nothing else: one row
            while node !== top, node.files.isEmpty, node.order.count == 1, let only = node.folders[node.order[0]] {
                node = only
                label += "/" + only.name
            }
            return Folder(
                name: label, path: node.path,
                folders: node.order.compactMap { node.folders[$0] }.map(build).sorted { $0.name.lowercased() < $1.name.lowercased() },
                files: node.files.sorted { $0.name.lowercased() < $1.name.lowercased() })
        }
        return build(top)
    }

    /// The rows to draw: a few files flat by their whole names, more as
    /// folders first and then files, a folded folder's own rows left out.
    /// `open` says whether the owner folded a folder; one not touched is open.
    static func rows(_ files: [DiffFile], open: (String) -> Bool? = { _ in nil }) -> [TreeRow] {
        if files.count < 2 { return [] }
        if !asTree(files) { return files.map { TreeRow(depth: 0, label: $0.name, path: $0.name, folder: false, added: $0.added, removed: $0.removed) } }
        var out: [TreeRow] = []
        func walk(_ d: Folder, _ depth: Int) {
            for c in d.folders {
                let unfolded = open(key(c.path)) ?? true
                out.append(TreeRow(depth: depth, label: c.name, path: c.path, folder: true, added: c.added, removed: c.removed, count: c.count, open: unfolded))
                if unfolded { walk(c, depth + 1) }
            }
            for f in d.files { out.append(TreeRow(depth: depth, label: f.name, path: f.path, folder: false, added: f.added, removed: f.removed)) }
        }
        walk(of(files), 0)
        return out
    }
}
