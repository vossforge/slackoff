// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The errors of the week. The words come from ErrorsPage; this draws them.

import SwiftUI

struct ErrorsScreen: View {
    @Environment(Store.self) private var store
    @State private var filter = "open"
    @State private var words = ""

    var body: some View {
        let page = store.errors(filter: filter, words: words)
        SubPage(title: "Errors") {
            VStack(alignment: .leading, spacing: 6) {
                PageHeading("Errors", ask: "errors")
                if !page.note.isEmpty { Text(page.note).font(Type.body).foregroundStyle(page.failed ? Palette.warn : Palette.soft) }
            }
            if let nothing = page.nothing {
                EmptyLine(nothing)
            } else {
                Segments(label: "Which errors to show", options: page.filters.map { ($0.id, $0.label) }, chosen: $filter, scrolls: true)
                TextField("Filter by words", text: $words)
                    .font(.system(.body)).autocorrectionDisabled().textInputAutocapitalization(.never)
                    .padding(.horizontal, 12).frame(minHeight: 44)
                    .fieldFrame()
                if let none = page.noFit { EmptyLine(none) }
                // an error can be named at the start (-errors yes -errorOpen <id>, or -errorOpen first): its card opens, which is how its picture is taken
                let named = UserDefaults.standard.string(forKey: "errorOpen")
                ForEach(page.rows) { row in ErrorRowView(row: row, open: named == row.id || (named == "first" && row.id == page.rows.first?.id)) }
            }
        }
        .refreshable { await store.refresh() }
    }
}

private struct ErrorRowView: View {
    @Environment(Store.self) private var store
    var row: ErrorRow
    var open = false

    var body: some View {
        RowCard {
            Fold(row.title, open: open) {
                ErrorDetailsView(row: row)
                ErrorWordsView(row: row)
            }
            // the owner's own note, one line under the title; the whole of it when the row is opened
            if let note = row.note { Text("Note: " + note).font(Type.small).foregroundStyle(Palette.soft).lineLimit(1).truncationMode(.tail) }
            HStack(spacing: 8) {
                // a long state is cut short, so the count beside it stays in view
                Text(row.state).font(.system(.caption, weight: .semibold)).lineLimit(1).truncationMode(.tail)
                    .padding(.horizontal, 8).padding(.vertical, 2)
                    .foregroundStyle(colour).overlay(Capsule().stroke(colour))
                    .layoutPriority(0)
                Text(row.times + " · " + row.last).font(Type.small).foregroundStyle(Palette.soft).lineLimit(1).fixedSize().layoutPriority(1)
            }
            if let said = row.markChat { Text(said).font(Type.small).foregroundStyle(Palette.soft) }
            Flow {
                if let again = row.again {
                    Button("Show again") { send(again) }.buttonStyle(PlainButton())
                }
                ForEach(row.marks) { mark in
                    Button { send(mark.action) } label: {
                        Text(mark.label).font(.system(.subheadline, weight: mark.on ? .semibold : .regular))
                            .padding(.horizontal, 12).frame(minHeight: 44)
                            // chosen, it looks like a chosen tab: the soft accent, underlined in clay
                            .background(mark.on ? Palette.accentSoft : Palette.surface)
                            .overlay(alignment: .bottom) { if mark.on { Palette.clay.frame(height: 2) } }
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                            .overlay(RoundedRectangle(cornerRadius: 8).stroke(mark.on ? .clear : Palette.lineStrong))
                    }
                    .foregroundStyle(Palette.ink)
                    .buttonStyle(.plain)
                    .accessibilityAddTraits(mark.on ? .isSelected : [])
                }
            }
            .padding(.top, 4)
            if row.logs != nil || row.alert != nil {
                HStack(spacing: 18) { // where to read more: a link is a word, a button does something
                    if let logs = row.logs.flatMap(URL.init(string:)) { Link("Logs ↗", destination: logs) }
                    if let alert = row.alert.flatMap(URL.init(string:)) { Link("Alert ↗", destination: alert) }
                }
                .font(Type.body).foregroundStyle(Palette.accent).tint(Palette.accent).frame(minHeight: 44)
            }
        }
    }

    // red is for what nobody looked at yet
    private var colour: Color {
        switch row.kind {
        case "new": Palette.warn
        case "mine": Palette.good
        default: Palette.soft
        }
    }

    private func send(_ action: Action) {
        Task { await store.act(action) }
    }
}

/// The owner's words on an error: a reply in the alert's thread, and a note only they see. Both quiet until pressed.
private struct ErrorWordsView: View {
    @Environment(Store.self) private var store
    var row: ErrorRow
    private enum Writing { case nothing, reply, note }
    @State private var writing = Writing.nothing
    @State private var text = ""
    @State private var busy = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if writing != .note, let note = row.note {
                (Text("Your note: ").foregroundStyle(Palette.soft) + Text(note).foregroundStyle(Palette.ink)).font(Type.body).textSelection(.enabled)
            }
            if let replied = row.replied { Text(replied).font(Type.small).foregroundStyle(Palette.soft) }
            switch writing {
            case .reply:
                box(ErrorRow.replyHint, ErrorRow.replyNote)
                HStack(spacing: 8) {
                    Button("Send") { send(row.replying(text), done: store.snapshot?.isDemo == true ? ErrorRow.replyDemo : ErrorRow.replySent) }
                        .buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
                    Button("Cancel") { close() }.buttonStyle(PlainButton())
                }
                .disabled(busy)
            case .note:
                box(ErrorRow.noteHint, ErrorRow.noteNote)
                HStack(spacing: 8) {
                    Button("Save") { send(row.noting(text)) }.buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
                    if row.note != nil { Button("Delete") { send(row.noting("")) }.buttonStyle(PlainButton()) }
                    Button("Cancel") { close() }.buttonStyle(PlainButton())
                }
                .disabled(busy)
            case .nothing:
                Flow {
                    if let reply = row.reply { Button(reply) { writing = .reply }.buttonStyle(PlainButton()) }
                    Button(row.noteLabel) {
                        text = row.note ?? ""
                        writing = .note
                    }
                    .buttonStyle(PlainButton())
                }
            }
        }
        .padding(.top, 6)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func box(_ placeholder: String, _ note: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            TextField(placeholder, text: $text, axis: .vertical)
                .font(.system(.body)).lineLimit(2...8)
                .padding(.horizontal, 12).padding(.vertical, 11)
                .fieldFrame()
            Text(note).font(Type.small).foregroundStyle(Palette.soft)
        }
    }

    private func close() {
        writing = .nothing
        text = ""
    }

    private func send(_ action: Action, done: String? = nil) {
        guard !busy else { return }
        busy = true
        Task {
            if await store.act(action, done: done) { close() }
            busy = false
        }
    }
}

/// Behind a row's fold: the log line, the days, and what the source gave of the error, or one line that it gave nothing.
private struct ErrorDetailsView: View {
    var row: ErrorRow

    var body: some View {
        let more = row.more
        VStack(alignment: .leading, spacing: 8) {
            Text(row.text).font(Type.body)
            if let days = more.days { fact("Days", days) }
            if !more.message.isEmpty { block(more.message) }
            if !more.stack.isEmpty { block(more.stack) }
            ForEach(more.facts, id: \.label) { fact($0.label, $0.value) }
            if let none = more.none { Text(none).font(Type.body).foregroundStyle(Palette.soft) }
            if let way = more.source, let url = URL(string: way.link) {
                Link(way.label + " ↗", destination: url)
                    .font(Type.body).foregroundStyle(Palette.accent).tint(Palette.accent).frame(minHeight: 44)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func fact(_ label: String, _ value: String) -> some View {
        (Text(label + ": ").foregroundStyle(Palette.soft) + Text(value).foregroundStyle(Palette.ink))
            .font(Type.body).textSelection(.enabled)
    }

    private func block(_ text: String) -> some View {
        Text(text).font(.system(.footnote, design: .monospaced)).textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(10).background(Palette.raised, in: RoundedRectangle(cornerRadius: 8))
    }
}
