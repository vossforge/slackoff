// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of a pull request, file by file: each file folds, each line can
// be pressed to say something about it, and what was said stands under the
// line it is about. The owner's own changes and a colleague's are drawn alike.

import SwiftUI

/// A line of a file, on one side of the change.
struct Spot: Equatable {
    var file: String
    var line: Int
    var side: String
    var code = ""

    /// The name the line goes by when the page scrolls to it.
    var mark: String { "\(file):\(side):\(line)" }

    /// The name a file's own row goes by, for going to its diff from the list of files.
    static func head(_ file: String) -> String { "head:" + file }
}

/// Files as folders, drawn: the one list of files the app has, for the
/// changed files above a diff and every file in the code sheet
/// (`FileTree.walk`). Calm and compact: a chevron and a folder in the quiet
/// colour, a file plain, a small step in for each level. A folder opens and
/// closes on a press; with a keyboard, right opens a folder and left closes it.
/// `talk` counts the open comments by file: a file or folder with some shows
/// how many, and on a file the count opens them (`onTalk`). The file at `at` is
/// marked softly. `after` draws what stands at the right (+/−, a count).
struct FileTreeRows<After: View>: View {
    var rows: [TreeRow]
    var label: String
    var toggle: (TreeRow) -> Void
    var go: (String) -> Void
    var talk: [String: Int] = [:]
    var onTalk: ((String) -> Void)? = nil
    var at: String? = nil
    @ViewBuilder var after: (TreeRow) -> After

    var body: some View {
        // a flat list has no folder, so no room is kept for a chevron
        let folders = rows.contains { $0.folder }
        LazyVStack(alignment: .leading, spacing: 0) {
            ForEach(rows) { row in
                let here = !row.folder && row.path == at
                HStack(spacing: 6) {
                    Button {
                        if row.folder { toggle(row) } else { go(row.path) }
                    } label: {
                        HStack(spacing: 6) {
                            if folders {
                                Image(systemName: "chevron.right").font(.system(size: 9, weight: .semibold)).foregroundStyle(Palette.soft)
                                    .rotationEffect(.degrees(row.open ? 90 : 0)).opacity(row.folder ? 1 : 0).frame(width: 10)
                                    .accessibilityHidden(true)
                            }
                            Image(systemName: row.folder ? "folder" : "doc").font(.system(size: 12)).foregroundStyle(Palette.soft)
                                .frame(width: 16).accessibilityHidden(true)
                            name(row)
                            Spacer(minLength: 0)
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityValue(row.folder ? (row.open ? "open" : "closed") : "")
                    .onKeyPress(.rightArrow) {
                        guard row.folder, !row.open else { return .ignored }
                        toggle(row)
                        return .handled
                    }
                    .onKeyPress(.leftArrow) {
                        guard row.folder, row.open else { return .ignored }
                        toggle(row)
                        return .handled
                    }
                    let n = FileTree.talkUnder(row, talk)
                    if n > 0 { TalkCount(n: n, press: row.folder ? nil : onTalk.map { f in { f(row.path) } }) }
                    after(row)
                }
                .padding(.leading, CGFloat(4 + row.depth * 14)).padding(.trailing, 6)
                .frame(minHeight: 36)
                .background(here ? Palette.accentSoft : .clear, in: RoundedRectangle(cornerRadius: 6))
                .overlay(alignment: .leading) { if here { Rectangle().fill(Palette.accent).frame(width: 2).padding(.vertical, 4) } }
                .accessibilityAddTraits(here ? .isSelected : [])
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(label)
    }

    /// A folder by its (shortened) name, quiet; a file plain, and in a flat list its folders quiet before it.
    private func name(_ row: TreeRow) -> some View {
        let text: Text
        if row.folder {
            text = Text(FileTree.shortName(row.label)).foregroundStyle(Palette.soft)
        } else if let cut = row.label.lastIndex(of: "/") {
            text = Text(row.label[...cut]).foregroundStyle(Palette.soft) + Text(row.label[row.label.index(after: cut)...]).foregroundStyle(Palette.ink)
        } else {
            text = Text(row.label).foregroundStyle(Palette.ink)
        }
        return text.font(Type.small).lineLimit(1).truncationMode(.middle)
    }
}

/// How many open comments are on a file or under a folder: a small bubble; on a file it opens them.
struct TalkCount: View {
    var n: Int
    var press: (() -> Void)?

    var body: some View {
        let pill = HStack(spacing: 3) {
            Image(systemName: "bubble.left").font(.system(size: 9, weight: .semibold))
            Text("\(n)").font(.system(.caption2, weight: .semibold)).monospacedDigit()
        }
        .foregroundStyle(Palette.accent)
        .padding(.horizontal, 6).padding(.vertical, 1)
        .background(Palette.accentSoft, in: Capsule())
        let words = n == 1 ? "1 open comment" : "\(n) open comments"
        if let press {
            Button(action: press) { pill.frame(minHeight: 32).contentShape(Rectangle()) }.buttonStyle(.plain)
                .accessibilityLabel(words).accessibilityHint("Shows the comment in the code")
        } else {
            pill.accessibilityElement(children: .ignore).accessibilityLabel(words)
        }
    }
}

/// A folder's count, quiet and small.
struct TreeCount: View {
    var row: TreeRow
    var changesOnly = false

    var body: some View {
        Text(row.counted(changesOnly: changesOnly)).font(.caption2).monospacedDigit().foregroundStyle(Palette.soft).lineLimit(1)
    }
}

/// +/− small, at the right, in a column.
struct TreeStat: View {
    var added: Int
    var removed: Int

    var body: some View {
        (Text("+\(added)").foregroundStyle(Palette.good) + Text(" −\(removed)").foregroundStyle(Palette.warn))
            .font(.caption2).monospacedDigit().lineLimit(1)
            .accessibilityLabel("\(added) added, \(removed) removed")
    }
}

/// The changed files above the diff, calm: a line with the one folder over all
/// (when there is one) said once and a quiet "All files" (`all`); then a few
/// files flat, or more by folder, closed until opened, a closed folder with its
/// +/−. What is opened stays so while the page is open (in `open`, under
/// `FileTree.key`). A file goes to its diff and stays marked softly. `comments`
/// counts the reviewers' open comments by file (`ChangesPage.commentCounts`): a
/// file or folder says how many, and on a file the count opens the first (`onTalk`).
struct ChangedFiles: View {
    var files: [DiffFile]
    @Binding var open: [String: Bool]
    var comments: [String: Int] = [:]
    var onTalk: ((String) -> Void)? = nil
    var all: (() -> Void)? = nil
    var go: (String) -> Void
    @State private var at: String?

    var body: some View {
        let list = FileTree.changedList(files, open: { open[$0] }, top: FileTree.asTree(files) ? FileTree.of(files) : nil)
        VStack(alignment: .leading, spacing: 2) {
            if list.prefix != nil || all != nil {
                HStack(spacing: 8) {
                    if let prefix = list.prefix {
                        Text(prefix).font(.system(.caption, design: .monospaced)).foregroundStyle(Palette.soft)
                            .lineLimit(1).truncationMode(.head)
                    }
                    Spacer(minLength: 8)
                    if let all {
                        Button(CodePage.allFiles, action: all).font(Type.small).foregroundStyle(Palette.accent)
                            .frame(minHeight: 36).buttonStyle(.plain)
                            .accessibilityHint(ChangesScreen.allFilesTitle)
                    }
                }
            }
            if !list.rows.isEmpty {
                FileTreeRows(rows: list.rows, label: "Changed files", toggle: { open[FileTree.key($0.path)] = !$0.open },
                             go: { at = $0; go($0) }, talk: comments, onTalk: onTalk, at: at) { row in
                    // an open folder's counts are those of its rows
                    if !row.folder || !row.open { TreeStat(added: row.added, removed: row.removed) }
                }
            }
        }
    }
}

struct DiffList<Under: View>: View {
    var files: [DiffFile]
    /// Whether something is said in a file: a test is folded until then.
    var marked: (String) -> Bool
    /// The files the owner folded or unfolded; the rest follow the rule above.
    @Binding var open: [String: Bool]
    /// The line whose box for a new comment is open.
    @Binding var editing: Spot?
    /// Whether a line can be pressed at all.
    var writes = true
    /// Opens the whole of a file, as the pull request leaves it; nil where the code cannot be read.
    var whole: ((String) -> Void)? = nil
    /// What stands under a line; the flag says that the line's own box is open.
    @ViewBuilder var under: (Spot, Bool) -> Under

    var body: some View {
        ForEach(files) { file in
            let unfolded = open[file.name] ?? (!file.isTest || marked(file.name))
            VStack(alignment: .leading, spacing: 0) {
                HStack(alignment: .center, spacing: 8) {
                    Button { open[file.name] = !unfolded } label: {
                        HStack(alignment: .firstTextBaseline, spacing: 8) {
                            Image(systemName: "chevron.right").font(.caption2.weight(.semibold)).foregroundStyle(Palette.clay).rotationEffect(.degrees(unfolded ? 90 : 0)).accessibilityHidden(true)
                            Text(file.name).font(.system(.footnote, design: .monospaced).weight(.semibold)).multilineTextAlignment(.leading)
                            Spacer(minLength: 8)
                            (Text("+\(file.added)").foregroundStyle(Palette.good) + Text(" −\(file.removed)").foregroundStyle(Palette.warn))
                                .font(.system(.footnote, design: .monospaced))
                                .accessibilityLabel("\(file.added) added, \(file.removed) removed")
                        }
                        .frame(minHeight: 44)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(Palette.ink)
                    .accessibilityValue(unfolded ? "open" : "closed")
                    if let whole, file.hasWholeFile {
                        Button(CodePage.wholeFile) { whole(file.name) }
                            .font(Type.small.weight(.medium)).foregroundStyle(Palette.accent).frame(minHeight: 44)
                            .accessibilityHint(file.name)
                    }
                }
                .padding(.horizontal, 16)
                .background(Palette.raised)
                if unfolded {
                    if file.lines.count > 400 { LazyVStack(alignment: .leading, spacing: 0) { lines(file) } } else { lines(file) }
                }
            }
            .overlay(alignment: .top) { Palette.line.frame(height: 1) }
            .overlay(alignment: .bottom) { Palette.line.frame(height: 1) }
            .id(Spot.head(file.name))
        }
    }

    @ViewBuilder
    private func lines(_ file: DiffFile) -> some View {
        ForEach(Array(file.lines.enumerated()), id: \.offset) { _, line in
            if line.kind == "cut" {
                Text("⋯ " + line.text).font(.system(.caption, design: .monospaced)).foregroundStyle(Palette.soft)
                    .padding(.horizontal, 16).padding(.vertical, 6).frame(maxWidth: .infinity, alignment: .leading).background(Palette.raised.opacity(0.5))
            } else {
                let spot = Spot(file: file.name, line: line.number, side: line.side, code: line.text)
                let here = editing?.file == spot.file && editing?.line == spot.line && editing?.side == spot.side
                Button { editing = here ? nil : spot } label: {
                    HStack(alignment: .firstTextBaseline, spacing: 0) {
                        Text(String(line.number)).foregroundStyle(Palette.soft).frame(width: 34, alignment: .trailing)
                        Text(line.kind == "add" ? "+" : line.kind == "del" ? "−" : " ").foregroundStyle(Palette.soft).frame(width: 16)
                        Text(line.text.isEmpty ? " " : line.text).foregroundStyle(Palette.ink).multilineTextAlignment(.leading).frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .font(.system(size: 12, design: .monospaced))
                    .padding(.vertical, 2).padding(.trailing, 8)
                    .background(line.kind == "add" ? Palette.added : line.kind == "del" ? Palette.removed : Palette.paper)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .allowsHitTesting(writes)
                .accessibilityLabel("Line \(line.number): \(line.text)")
                .accessibilityHint(writes ? "Comment on it" : "")
                .id(spot.mark)

                under(spot, here)
            }
        }
    }
}

/// What stands under a line of code: set in from the numbers, in a box of its own.
struct UnderLine<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 8) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
            .background(Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
            .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(Palette.lineStrong))
            .shadow(color: .black.opacity(0.10), radius: 6, y: 3) // it lies on top of the code, not in it
            .padding(.leading, 16).padding(.trailing, 12).padding(.vertical, 6)
    }
}
