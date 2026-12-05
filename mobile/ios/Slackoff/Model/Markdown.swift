// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The little of Markdown a note is written in, cut into the pieces a page
// shows one under the other: headings, list items, code and paragraphs.
// Anything else stays as it was written.

import Foundation

enum MarkdownBlock: Equatable, Sendable {
    case heading(level: Int, text: String)
    /// A list item with its mark: "•", or the number it was given.
    case item(mark: String, text: String)
    case code(String)
    case text(String)

    static func parse(_ markdown: String) -> [MarkdownBlock] {
        var blocks: [MarkdownBlock] = [], paragraph: [String] = [], code: [String]?
        func endParagraph() {
            if !paragraph.isEmpty { blocks.append(.text(paragraph.joined(separator: " "))) }
            paragraph = []
        }
        for line in markdown.components(separatedBy: "\n") {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("```") {
                if let lines = code {
                    blocks.append(.code(lines.joined(separator: "\n")))
                    code = nil
                } else {
                    endParagraph()
                    code = []
                }
                continue
            }
            if code != nil { code?.append(line); continue }
            if trimmed.isEmpty { endParagraph(); continue }
            let hashes = trimmed.prefix { $0 == "#" }.count
            if (1...6).contains(hashes), trimmed.dropFirst(hashes).hasPrefix(" ") {
                endParagraph()
                blocks.append(.heading(level: hashes, text: trimmed.dropFirst(hashes).trimmingCharacters(in: .whitespaces)))
            } else if let first = trimmed.first, "-*+".contains(first), trimmed.dropFirst().hasPrefix(" ") {
                endParagraph()
                blocks.append(.item(mark: "•", text: trimmed.dropFirst(2).trimmingCharacters(in: .whitespaces)))
            } else if let number = Self.numbered(trimmed) {
                endParagraph()
                blocks.append(.item(mark: number.mark, text: number.text))
            } else {
                paragraph.append(trimmed)
            }
        }
        if let lines = code { blocks.append(.code(lines.joined(separator: "\n"))) } // a fence that was never closed
        endParagraph()
        return blocks
    }

    /// "3. Text" or "3) Text".
    private static func numbered(_ line: String) -> (mark: String, text: String)? {
        let digits = line.prefix { $0.isNumber }
        let rest = line.dropFirst(digits.count)
        guard !digits.isEmpty, digits.count <= 3, let sign = rest.first, sign == "." || sign == ")", rest.dropFirst().hasPrefix(" ") else { return nil }
        return (digits + ".", rest.dropFirst(2).trimmingCharacters(in: .whitespaces))
    }
}
