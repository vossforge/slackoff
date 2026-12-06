// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The code of a pull request beyond its changes: every file of the project,
// one whole file, or where a name is used. The words come from CodePage.

import SwiftUI

struct CodeScreen: View {
    @Environment(Store.self) private var store
    @Environment(\.ways) private var ways
    var id: String
    var view: CodeView
    @State private var filter = ""
    @State private var word = ""
    /// The folders opened or closed while not filtering, and while filtering (gone when the words change).
    @State private var kept: [String: Bool] = [:]
    @State private var searchKept: [String: Bool] = [:]

    var body: some View {
        let searching = !FileTree.words(filter).isEmpty
        let page = store.code(id, view, filter: filter) { searching ? searchKept[$0] : kept[$0] }
        SubPage(title: page.title) {
            if case .allFiles = view {} else {
                Button(CodePage.allFiles) { ways.go(.code(id, view: .allFiles)) }.buttonStyle(PlainButton())
                    .accessibilityHint(ChangesScreen.allFilesTitle)
            }
            if case .file = view { find }
            if case .allFiles = view { find }
            if let reading = page.reading {
                Text(reading).font(Type.body).foregroundStyle(Palette.soft)
            }
            if let problem = page.problem {
                Text(problem).font(Type.body).foregroundStyle(Palette.warn)
            }
            if !page.note.isEmpty { Text(page.note).font(Type.small).foregroundStyle(Palette.soft) }
            switch view {
            case .allFiles: files(page)
            case .file: lines(page)
            case .word: found(page)
            }
        }
        .task(id: view) {
            await store.loadChanges(id) // which files and lines the pull request changed
            await store.loadCode(id, view)
        }
    }

    /// The box a name is typed into, to see where it is used.
    private var find: some View {
        TextField(CodePage.findPlaceholder, text: $word)
            .textInputAutocapitalization(.never).autocorrectionDisabled()
            .font(.system(.body, design: .monospaced))
            .padding(.horizontal, 12).frame(minHeight: 44)
            .fieldFrame()
            .submitLabel(.search)
            .onSubmit {
                let w = word.trimmed
                if !w.isEmpty { ways.go(.code(id, view: .word(w))) }
            }
            .accessibilityLabel(CodePage.findLabel)
    }

    @ViewBuilder private func files(_ page: CodePage) -> some View {
        if page.reading == nil, page.problem == nil {
            TextField(page.filterPlaceholder, text: $filter)
                .textInputAutocapitalization(.never).autocorrectionDisabled()
                .padding(.horizontal, 12).frame(minHeight: 44)
                .fieldFrame()
                .submitLabel(.go)
                .onSubmit { if let f = page.firstFile { ways.go(.code(id, view: .file(f))) } }
                .onChange(of: FileTree.words(filter)) { searchKept = [:] }
            if let none = page.noFile { Text(none).font(Type.body).foregroundStyle(Palette.soft) }
            FileTreeRows(rows: page.files, label: CodePage.allFiles, toggle: { row in
                if FileTree.words(filter).isEmpty { kept[row.path] = !row.open } else { searchKept[row.path] = !row.open }
            }, go: { ways.go(.code(id, view: .file($0))) }) { row in
                if row.folder, !row.open { TreeCount(row: row) }
                if !row.folder, row.changed > 0 {
                    Circle().fill(Palette.good).frame(width: 6, height: 6).accessibilityLabel(CodePage.changedTag)
                }
            }
            if let more = page.moreFiles { Text(more).font(Type.small).foregroundStyle(Palette.soft) }
        }
    }

    @ViewBuilder private func lines(_ page: CodePage) -> some View {
        if !page.lines.isEmpty {
            Text(page.hint).font(Type.small).foregroundStyle(Palette.soft)
            ScrollView(.horizontal) {
                LazyVStack(alignment: .leading, spacing: 0) {
                    ForEach(page.lines) { line in
                        HStack(alignment: .top, spacing: 8) {
                            Text("\(line.number)").foregroundStyle(Palette.soft).frame(minWidth: 34, alignment: .trailing)
                            Text(line.text.isEmpty ? " " : line.text).fixedSize()
                        }
                        .font(.system(.caption, design: .monospaced))
                        .padding(.vertical, 1).padding(.trailing, 8)
                        .background(line.green ? Palette.good.opacity(0.14) : .clear)
                    }
                }
                .textSelection(.enabled)
            }
        }
    }

    @ViewBuilder private func found(_ page: CodePage) -> some View {
        if let none = page.nothingFound { Text(none).font(Type.body).foregroundStyle(Palette.soft) }
        if !page.summary.isEmpty { Text(page.summary).font(Type.body) }
        ForEach(page.groups) { g in
            VStack(alignment: .leading, spacing: 4) {
                Button { ways.go(.code(id, view: .file(g.file))) } label: {
                    HStack(spacing: 8) {
                        Text(g.file).font(.system(.footnote, design: .monospaced, weight: .semibold)).multilineTextAlignment(.leading)
                        if g.changed { Pill(text: CodePage.changedTag) }
                    }
                    .frame(minHeight: 44)
                }
                .buttonStyle(.plain)
                ForEach(Array(g.lines.enumerated()), id: \.offset) { _, l in
                    HStack(alignment: .top, spacing: 8) {
                        Text("\(l.line)").foregroundStyle(Palette.soft).frame(minWidth: 34, alignment: .trailing)
                        Text(l.text).frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .font(.system(.caption, design: .monospaced))
                }
            }
            .padding(.vertical, 4)
        }
    }
}
