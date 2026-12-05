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
                Text("Errors").font(Type.heading).accessibilityAddTraits(.isHeader)
                if !page.note.isEmpty { Text(page.note).font(Type.body).foregroundStyle(page.failed ? Palette.warn : Palette.soft) }
            }
            if let nothing = page.nothing {
                Text(nothing).font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 18)
            } else {
                Segments(label: "Which errors to show", options: page.filters.map { ($0.id, $0.label) }, chosen: $filter)
                TextField("Filter by words", text: $words)
                    .font(.system(.body)).autocorrectionDisabled().textInputAutocapitalization(.never)
                    .padding(.horizontal, 12).frame(minHeight: 44)
                    .background(Palette.surface, in: RoundedRectangle(cornerRadius: 10))
                    .overlay(RoundedRectangle(cornerRadius: 10).stroke(Palette.lineStrong))
                if let none = page.noFit { Text(none).font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 12) }
                ForEach(page.rows) { ErrorRowView(row: $0) }
            }
        }
        .refreshable { await store.refresh() }
        .overlay(alignment: .bottomTrailing) { AskButton(page: "errors") }
    }
}

private struct ErrorRowView: View {
    @Environment(Store.self) private var store
    var row: ErrorRow

    var body: some View {
        RowCard {
            Fold(row.title) {
                Text(row.text).font(.system(.footnote, design: .monospaced)).textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10).background(Palette.raised, in: RoundedRectangle(cornerRadius: 8))
            }
            HStack(spacing: 8) {
                Text(row.state).font(.system(.caption, weight: .semibold))
                    .padding(.horizontal, 8).padding(.vertical, 2)
                    .foregroundStyle(colour).overlay(Capsule().stroke(colour))
                Text(row.times + " · " + row.last).font(Type.small).foregroundStyle(Palette.soft)
            }
            Flow {
                if let again = row.again {
                    Button("Show again") { send(again) }.buttonStyle(PlainButton())
                }
                ForEach(row.marks) { mark in
                    Button { send(mark.action) } label: {
                        Text(mark.label).font(.system(.subheadline, weight: mark.on ? .semibold : .regular))
                            .padding(.horizontal, 12).frame(minHeight: 40)
                            .background(mark.on ? Palette.raised : Palette.surface, in: RoundedRectangle(cornerRadius: 8))
                            .overlay(RoundedRectangle(cornerRadius: 8).stroke(mark.on ? Palette.ink : Palette.lineStrong))
                    }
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
                .font(Type.body).tint(Palette.accent).frame(minHeight: 36)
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
