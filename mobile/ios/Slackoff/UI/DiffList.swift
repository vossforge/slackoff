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
/// (`FileTree.walk`). A folder opens and closes on a press; with a keyboard,
/// right opens a folder and left closes it. `after` draws what follows a name
/// (a folder's count, a file's +/− or "changed").
struct FileTreeRows<After: View>: View {
    var rows: [TreeRow]
    var label: String
    var toggle: (TreeRow) -> Void
    var go: (String) -> Void
    @ViewBuilder var after: (TreeRow) -> After

    var body: some View {
        LazyVStack(alignment: .leading, spacing: 0) {
            ForEach(rows) { row in
                Button {
                    if row.folder { toggle(row) } else { go(row.path) }
                } label: {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Image(systemName: "chevron.right").font(.caption2.weight(.semibold)).foregroundStyle(Palette.clay)
                            .rotationEffect(.degrees(row.open ? 90 : 0)).opacity(row.folder ? 1 : 0).accessibilityHidden(true)
                        Text(row.folder ? row.label + "/" : row.label)
                            .font(.system(.footnote, design: .monospaced).weight(row.folder ? .semibold : .regular))
                            .foregroundStyle(row.folder ? Palette.ink : Palette.accent)
                            .lineLimit(1).truncationMode(.middle)
                        after(row)
                    }
                    .padding(.leading, CGFloat(row.depth * 14))
                    .frame(minHeight: 40)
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
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(label)
    }
}

/// A folder's count, quiet.
struct TreeCount: View {
    var row: TreeRow
    var changesOnly = false

    var body: some View {
        Text(row.counted(changesOnly: changesOnly)).font(Type.small).foregroundStyle(Palette.soft).lineLimit(1)
    }
}

/// The changed files above the diff: a few in a flat list, more by folder,
/// closed until opened, a folder with how many files changed under it and its
/// +/−, and one that only holds one folder named with it ("src/app/ui"). What
/// is opened stays so while the page is open (in `open`, under `FileTree.key`).
/// A file goes to its diff.
struct ChangedFiles: View {
    var files: [DiffFile]
    @Binding var open: [String: Bool]
    var go: (String) -> Void

    var body: some View {
        let rows = FileTree.rows(files, open: { open[$0] }, top: FileTree.asTree(files) ? FileTree.of(files) : nil)
        if !rows.isEmpty {
            FileTreeRows(rows: rows, label: "Changed files", toggle: { open[FileTree.key($0.path)] = !$0.open }, go: go) { row in
                if row.folder { TreeCount(row: row, changesOnly: true) }
                Spacer(minLength: 8)
                (Text("+\(row.added)").foregroundStyle(Palette.good) + Text(" −\(row.removed)").foregroundStyle(Palette.warn))
                    .font(.system(.footnote, design: .monospaced))
                    .accessibilityLabel("\(row.added) added, \(row.removed) removed")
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
