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

/// A folder of files: `name` is what its row shows, `path` the whole way from
/// the top. Its counts are worked out once, when the tree is built.
struct Folder: Equatable, Sendable {
    var name: String
    var path: String
    var folders: [Folder] = []
    var files: [TreeFile] = []
    let count: Int
    let changed: Int
    let added: Int
    let removed: Int

    init(name: String, path: String, folders: [Folder] = [], files: [TreeFile] = []) {
        (self.name, self.path, self.folders, self.files) = (name, path, folders, files)
        count = files.count + folders.reduce(0) { $0 + $1.count }
        changed = files.reduce(0) { $0 + ($1.changed ? 1 : 0) } + folders.reduce(0) { $0 + $1.changed }
        added = files.reduce(0) { $0 + $1.added } + folders.reduce(0) { $0 + $1.added }
        removed = files.reduce(0) { $0 + $1.removed } + folders.reduce(0) { $0 + $1.removed }
    }
}

/// A file: `name` is its last part, `path` the name it goes by.
struct TreeFile: Equatable, Sendable {
    var name: String
    var path: String
    var added = 0
    var removed = 0
    var changed = false
    /// The path in small letters, for a search; set when the tree is built.
    var low = ""
}

/// A row of a list of files: a folder that folds, or a file that opens. A
/// folder's `count` and `changed` count only what a search kept; a file's
/// `changed` is 1 when it is changed.
struct TreeRow: Equatable, Sendable, Identifiable {
    var depth: Int
    var label: String
    var path: String
    var folder: Bool
    var added: Int
    var removed: Int
    var count = 1
    var open = true
    var changed = 0
    var id: String { (folder ? "dir:" : "file:") + path }

    /// "12 files", and "· 2 changed" when some are and the list is not of changes alone.
    func counted(changesOnly: Bool = false) -> String {
        let files = count == 1 ? "1 file" : "\(count) files"
        return changesOnly || changed == 0 ? files : "\(files) · \(changed) changed"
    }

    /// "src/app/ui/ · 3 files" for a folder of changes; a file is its name.
    var title: String { folder ? "\(label)/ · \(counted(changesOnly: true))" : label }
}

/// What a walk drew: the rows, how many files match, and how many of them the cap left out.
struct TreeRows: Equatable, Sendable {
    var rows: [TreeRow]
    var found: Int
    var more: Int

    /// "And 5 more: …", or nothing.
    var moreWords: String? { more > 0 ? "And \(more) more: type a part of the name to narrow the list." : nil }
    /// The first file drawn, for Return in a search box.
    var firstFile: String? { rows.first { !$0.folder }?.path }
}

/// Files as folders, the one way the app lists files, as the web shows them
/// (web/static/js/filetree.js): the changed files above a diff and every file
/// of a pull request in the code sheet. Folders are closed until opened,
/// folders first and then files, each by name; a folder that only holds one
/// folder is one row with it ("src/app/ui"). A search keeps only the files that
/// match, inside their folders, opened.
enum FileTree {
    /// At or under this many changed files the list above a diff stays flat: a tree would only add rows.
    static let flatUpTo = 5

    static func asTree(_ files: [DiffFile]) -> Bool { files.count > flatUpTo && files.contains { $0.name.contains("/") } }

    /// The key a folder's folding is kept under on the page, apart from the files'.
    static func key(_ path: String) -> String { "tree:" + path }

    /// The words a search is made of: small letters, split at spaces.
    static func words(_ text: String) -> [String] { text.lowercased().split(whereSeparator: \.isWhitespace).map(String.init) }

    /// The changed files of a diff under a top folder with no name, which is never a row of its own.
    static func of(_ files: [DiffFile]) -> Folder {
        build(files.map { TreeFile(name: "", path: $0.name, added: $0.added, removed: $0.removed, changed: true) })
    }

    /// Every file of a project by name, those in `changed` marked.
    static func ofNames(_ files: [String], changed: Set<String> = []) -> Folder {
        build(files.map { TreeFile(name: "", path: $0, changed: changed.contains($0)) })
    }

    private static func build(_ files: [TreeFile]) -> Folder {
        final class Node {
            let name: String, path: String
            var order: [String] = []
            var folders: [String: Node] = [:]
            var files: [TreeFile] = []
            init(_ name: String, _ path: String) { self.name = name; self.path = path }
        }
        let top = Node("", "")
        for var f in files {
            let parts = f.path.split(separator: "/").map(String.init)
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
            f.name = parts.last ?? f.path
            f.low = f.path.lowercased()
            at.files.append(f)
        }
        // by name, small and capital letters alike, sign by sign: the same order as the web and Android
        func byName(_ a: String, _ b: String) -> Bool { Array(a.lowercased().unicodeScalars.map(\.value)).lexicographicallyPrecedes(b.lowercased().unicodeScalars.map(\.value)) }
        func make(_ n: Node) -> Folder {
            var node = n, label = n.name
            // one folder in a folder and nothing else: one row
            while node !== top, node.files.isEmpty, node.order.count == 1, let only = node.folders[node.order[0]] {
                node = only
                label += "/" + only.name
            }
            return Folder(
                name: label, path: node.path,
                folders: node.order.compactMap { node.folders[$0] }.map(make).sorted { byName($0.name, $1.name) },
                files: node.files.sorted { byName($0.name, $1.name) })
        }
        return make(top)
    }

    /// The rows to draw, walking only into open folders, at most `most` of
    /// them. Without `words` a folder is closed until `open` says true; with
    /// words only the files whose whole path holds every word are kept, inside
    /// their folders, and those are open until `open` says false.
    static func walk(_ top: Folder, open: (String) -> Bool? = { _ in nil }, words: [String] = [], most: Int = .max) -> TreeRows {
        let searching = !words.isEmpty
        func fits(_ f: TreeFile) -> Bool {
            if !searching { return true }
            return words.allSatisfy { f.low.contains($0) }
        }
        var hits: [String: (Int, Int)] = [:]
        func tally(_ d: Folder) -> (Int, Int) {
            var n = 0, c = 0
            for f in d.files where fits(f) { n += 1; if f.changed { c += 1 } }
            for s in d.folders { let (sn, sc) = tally(s); n += sn; c += sc }
            hits[d.path] = (n, c)
            return (n, c)
        }
        let found = searching ? tally(top).0 : top.count
        var out: [TreeRow] = []
        var seen = 0
        func go(_ d: Folder, _ depth: Int) {
            for s in d.folders {
                if out.count >= most { return }
                let (n, c) = searching ? hits[s.path] ?? (0, 0) : (s.count, s.changed)
                if n == 0 { continue }
                let opened = open(s.path) ?? searching
                out.append(TreeRow(depth: depth, label: s.name, path: s.path, folder: true, added: s.added, removed: s.removed, count: n, open: opened, changed: c))
                if opened { go(s, depth + 1) } else { seen += n }
            }
            for f in d.files {
                if out.count >= most { return }
                if !fits(f) { continue }
                out.append(TreeRow(depth: depth, label: f.name, path: f.path, folder: false, added: f.added, removed: f.removed, changed: f.changed ? 1 : 0))
                seen += 1
            }
        }
        go(top, 0)
        return TreeRows(rows: out, found: found, more: max(0, found - seen))
    }

    /// The one folder everything is under, when there is one: its name is said once above the tree, which starts inside it.
    static func lone(_ top: Folder) -> Folder? { top.files.isEmpty && top.folders.count == 1 ? top.folders[0] : nil }

    /// A long chain of folders, shortened in the middle: "commonMain/…/lantern/client".
    static func shortName(_ name: String) -> String {
        let parts = name.split(separator: "/", omittingEmptySubsequences: false).map(String.init)
        return parts.count > 3 ? "\(parts[0])/…/\(parts[parts.count - 2])/\(parts[parts.count - 1])" : name
    }

    /// Open comments on a row: a file's own, a folder's all under it. `talk` counts them by file.
    static func talkUnder(_ row: TreeRow, _ talk: [String: Int]) -> Int {
        if !row.folder { return talk[row.path] ?? 0 }
        return talk.reduce(0) { $0 + ($1.key.hasPrefix(row.path + "/") ? $1.value : 0) }
    }

    /// Comments counted by the file they are on.
    static func talk(_ files: [String]) -> [String: Int] { files.reduce(into: [:]) { $0[$1, default: 0] += 1 } }

    /// The changed files above a diff: a few flat by their whole names, more as
    /// the tree, from inside the one folder over all when there is one (said
    /// once, as `prefix`). `open` says whether the owner opened a folder (under
    /// `key`); `top` is the tree when it was built before.
    static func changedList(_ files: [DiffFile], open: (String) -> Bool? = { _ in nil }, top: Folder? = nil) -> (prefix: String?, rows: [TreeRow]) {
        if files.count < 2 { return (nil, []) }
        if !asTree(files) {
            return (nil, files.map { TreeRow(depth: 0, label: $0.name, path: $0.name, folder: false, added: $0.added, removed: $0.removed, changed: 1) })
        }
        let all = top ?? of(files)
        let one = lone(all)
        return (one.map { $0.path + "/" }, walk(one ?? all, open: { open(key($0)) }).rows)
    }

    static func rows(_ files: [DiffFile], open: (String) -> Bool? = { _ in nil }, top: Folder? = nil) -> [TreeRow] {
        changedList(files, open: open, top: top).rows
    }
}
