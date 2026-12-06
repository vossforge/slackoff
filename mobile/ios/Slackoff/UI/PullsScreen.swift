// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// "My pull requests": the open ones by what happens to them next. The words
// come from PullsPage; this draws them.

import SwiftUI

struct PullsScreen: View {
    @Environment(Store.self) private var store

    var body: some View {
        let page = store.pulls
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                VStack(alignment: .leading, spacing: 6) {
                    PageHeading("My pull requests", ask: "pulls")
                    if !page.summary.isEmpty { Text(page.summary).font(Type.body).foregroundStyle(Palette.soft) }
                    if !page.asked.isEmpty { Text(page.asked).font(Type.small).foregroundStyle(Palette.soft) }
                }
                if let nothing = page.nothing { EmptyLine(nothing) }
                ForEach(page.groups) { group in
                    Fold(group.title + " (\(group.rows.count))" + (group.note.isEmpty ? "" : " · " + group.note), open: group.open, wrong: group.wrong) {
                        ByTicket(items: group.rows, ticket: \.ticket) { row in
                            if let to = row.to {
                                NavigationLink(value: to) { PullRowView(row: row) }.buttonStyle(.plain)
                            } else {
                                PullRowView(row: row)
                            }
                        }
                    }
                    .padding(.top, 4)
                }
            }
            .padding(.horizontal, 16).padding(.top, 16).padding(.bottom, 32)
            .frame(maxWidth: 720, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .refreshable { await store.refresh() }
    }
}

private struct PullRowView: View {
    var row: PullRow

    var body: some View {
        RowCard {
            Text(row.title).font(Type.title).multilineTextAlignment(.leading)
            if !row.badge.isEmpty || !row.checks.isEmpty {
                HStack(spacing: 8) {
                    if !row.badge.isEmpty { Pill(text: row.badge) }
                    if !row.checks.isEmpty { Text(row.checks).font(Type.small).foregroundStyle(row.checksFail ? Palette.warn : Palette.soft) }
                }
                .padding(.vertical, 1)
            }
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                KeyLinks(keys: row.keys)
                Text(row.facts.joined(separator: " · ")).font(Type.small).foregroundStyle(Palette.soft).multilineTextAlignment(.leading)
                OutMark(link: row.out)
            }
            ForEach(row.warnings, id: \.self) { Text($0).font(Type.small).foregroundStyle(Palette.warn) }
            Text(row.next).font(Type.body).foregroundStyle(row.wrong ? Palette.warn : Palette.ink).multilineTextAlignment(.leading).padding(.top, 2)
            // ready to merge: the button is on the row, not only on the pull request's page
            if let merge = row.merge { MergeButton(offer: merge).padding(.top, 4) }
        }
    }
}
