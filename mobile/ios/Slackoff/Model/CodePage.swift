// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The code of a pull request beyond its changes, as the server gives it at
// `api/code`: a whole file, every file of the project, or where a name is
// used. And the same in the browser client's words.

import Foundation

/// What of the code is looked at.
enum CodeView: Hashable, Sendable {
    /// Every file of the project.
    case allFiles
    case file(String)
    /// Where a name is used.
    case word(String)
}

/// What `api/code` answers; only what was asked for is there.
struct Code: Decodable, Equatable, Sendable {
    var files: [String] = []
    var file = ""
    var text = ""
    var word = ""
    var found: [Line] = []
    /// There were more lines than were given.
    var more = false
    /// What the reader should know about what they see.
    var note = ""

    struct Line: Decodable, Equatable, Sendable {
        var file = ""
        var line = 0
        var text = ""

        init(file: String, line: Int, text: String) { (self.file, self.line, self.text) = (file, line, text) }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            file = c.read("file", or: "")
            line = c.read("line", or: 0)
            text = c.read("text", or: "")
        }
    }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        files = c.read("files", or: [])
        file = c.read("file", or: "")
        text = c.read("text", or: "")
        word = c.read("word", or: "")
        found = c.read("found", or: [])
        more = c.read("more", or: false)
        note = c.read("note", or: "")
    }
}

/// The code as far as the phone has read it.
enum CodeRead: Equatable, Sendable {
    case reading
    case read(Code)
    /// What went wrong, in the server's words or the app's.
    case failed(String)
}

/// One view of the code in words.
struct CodePage: Equatable, Sendable {
    var title = ""
    /// "Reading the code…" while it is asked for.
    var reading: String?
    /// What went wrong, as a sentence.
    var problem: String?
    /// The server's word on what is shown.
    var note = ""

    // every file
    var filterPlaceholder = ""
    var files: [FileRow] = []
    var noFile: String?
    var moreFiles: String?

    // one file
    var hint = ""
    var lines: [CodeLine] = []

    // where a name is used
    var summary = ""
    var groups: [Group] = []
    var nothingFound: String?

    struct FileRow: Equatable, Identifiable, Sendable {
        var name: String
        /// Changed by the pull request: the tag "changed".
        var changed: Bool
        var id: String { name }
    }

    struct CodeLine: Equatable, Identifiable, Sendable {
        var number: Int
        var text: String
        /// Changed by this pull request: drawn green.
        var green: Bool
        var id: Int { number }
    }

    struct Group: Equatable, Identifiable, Sendable {
        var file: String
        var changed: Bool
        var lines: [Code.Line]
        var id: String { file }
    }

    static let changedTag = "changed"
    static let reading = "Reading the code…"
    static let findPlaceholder = "Find a name in the project"
    static let findLabel = "Find where this name is used"
    static let allFiles = "All files"
    static let wholeFile = "Whole file"
    /// The rows of the list of files drawn at once; the filter narrows the rest.
    static let mostFiles = 400

    static func title(_ view: CodeView) -> String {
        switch view {
        case .allFiles: allFiles
        case .file(let path): path
        case .word(let word): "Where “\(word)” is used"
        }
    }

    /// The changes of the pull request say which files and which lines it changed.
    init(_ view: CodeView, read: CodeRead, diff: [DiffFile] = [], filter: String = "") {
        title = Self.title(view)
        let changedFiles = Set(diff.map(\.name))
        switch read {
        case .reading:
            reading = Self.reading
        case .failed(let said):
            let words = said.isEmpty ? "The code could not be read" : said
            problem = words.prefix(1).uppercased() + words.dropFirst() + (words.hasSuffix(".") || words.hasSuffix("!") || words.hasSuffix("?") ? "" : ".")
        case .read(let code):
            note = code.note
            switch view {
            case .allFiles:
                filterPlaceholder = "Filter \(code.files.count) files by name"
                let words = filter.lowercased().split(whereSeparator: \.isWhitespace).map(String.init)
                let fits = code.files.filter { f in words.allSatisfy { f.lowercased().contains($0) } }
                let mine = fits.filter { changedFiles.contains($0) }, rest = fits.filter { !changedFiles.contains($0) }
                if fits.isEmpty { noFile = "No file has this in its name." }
                files = mine.map { FileRow(name: $0, changed: true) } + rest.prefix(Self.mostFiles).map { FileRow(name: $0, changed: false) }
                if rest.count > Self.mostFiles { moreFiles = "And \(rest.count - Self.mostFiles) more: type a part of the name to narrow the list." }
            case .file(let path):
                let green = Set(diff.filter { $0.name == path }.flatMap { $0.lines.filter { $0.kind == "add" }.map(\.new) })
                var text = code.text
                if text.hasSuffix("\n") { text.removeLast() }
                lines = text.components(separatedBy: "\n").enumerated().map { CodeLine(number: $0.offset + 1, text: $0.element, green: green.contains($0.offset + 1)) }
                // the web's double-click is a search box on the phone; the sentence names that
                hint = (green.isEmpty ? "" : "Green lines are changed by this pull request. ") + "Type a name above to see where it is used."
            case .word:
                if code.found.isEmpty { nothingFound = "No file of the project has this name in it."; break }
                var order: [String] = [], by: [String: [Code.Line]] = [:]
                for f in code.found {
                    if by[f.file] == nil { order.append(f.file) }
                    by[f.file, default: []].append(Code.Line(file: f.file, line: f.line, text: f.text.trimmingCharacters(in: .whitespaces)))
                }
                let n = code.found.count, m = order.count
                summary = (n == 1 ? "1 line" : "\(n) lines") + " in " + (m == 1 ? "1 file" : "\(m) files")
                    + (code.more ? "; there are more, only the first are shown" : "") + "."
                groups = order.map { Group(file: $0, changed: changedFiles.contains($0), lines: by[$0] ?? []) }
            }
        }
    }
}

extension DiffFile {
    /// The whole file can be read: the pull request leaves it with lines in it.
    var hasWholeFile: Bool { lines.contains { $0.new > 0 } }
}
