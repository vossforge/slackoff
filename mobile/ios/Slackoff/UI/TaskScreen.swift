// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One task's page. The words come from TaskPage; this draws them.

import SwiftUI

struct TaskScreen: View {
    @Environment(Store.self) private var store
    var key: String
    @State private var busy = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                if let page = store.task(key) {
                    content(page)
                } else {
                    Text("This task no longer exists.").font(Type.body).foregroundStyle(Palette.soft)
                }
            }
            .padding(.horizontal, 16).padding(.top, 10).padding(.bottom, 32)
            .frame(maxWidth: 720, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .background(Palette.paper)
        .navigationTitle(key)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Palette.paper, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar) // a bar, so that the way back does not float over the page
        .refreshable { await store.refresh() }
    }

    @ViewBuilder
    private func content(_ page: TaskPage) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(page.crumb).font(Type.small).foregroundStyle(Palette.soft)
            Text(page.title).font(Type.heading).accessibilityAddTraits(.isHeader)
        }

        // whose turn it is, what there is to do, and the one button for it, in one box
        if let closed = page.closedNote {
            plate(Palette.raised) { Text(closed).font(Type.body) }
        } else {
            plate(page.turn.kind == "problem" ? Palette.warnSoft : Palette.raised) {
                TurnLine(turn: page.turn)
                ForEach(page.lines, id: \.self) { Text(page.lines.count > 1 ? "• " + $0 : $0).font(Type.body) }
                if let problem = page.problem { Text("▲ " + problem).font(Type.body).foregroundStyle(Palette.warn) }
                if !page.buttonNote.isEmpty { Text(page.buttonNote).font(Type.small).foregroundStyle(Palette.soft) }
                if page.button != nil || page.chat != nil {
                    Flow { // what the page expects, and the way to talk about it, in the box that says whose turn it is
                        if let button = page.button {
                            Button(busy ? "One moment…" : button.label) { press(button) }.buttonStyle(PrimaryButton()).disabled(busy)
                        }
                        if let chat = page.chat { NavigationLink(chat.label, value: chat.to).buttonStyle(PlainButton()) }
                    }
                    .padding(.top, 4)
                }
            }
        }

        ForEach(page.publishes) { PublishBox(publish: $0) }

        if !page.stages.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                StageRail(count: page.stages.count, at: page.stage)
                (Text(page.stages[page.stage]).fontWeight(.semibold) + Text(page.stageSince.isEmpty ? "" : " · " + page.stageSince).foregroundStyle(Palette.soft))
                    .font(Type.body)
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("Stage \(page.stage + 1) of \(page.stages.count): \(page.stages[page.stage])")
        }
        if let drafts = page.draftsNote { Text(drafts).font(Type.body).foregroundStyle(Palette.soft) }

        block(page.ticketTitle) { Text(page.summary).font(Type.body) }

        if let code = page.code {
            block("Code") {
                if code.isEmpty {
                    Text("No code yet.").font(Type.body).foregroundStyle(Palette.soft)
                } else if page.everythingMerged {
                    Fold("Everything is merged") { rows(code) }
                } else {
                    rows(code)
                }
            }
        }

        if !page.openItems.isEmpty {
            Fold("Open questions and blockers (\(page.openItems.count))", open: page.blocked) {
                ForEach(page.openItems, id: \.self) { Text($0).font(Type.body) }
            }
        }
        if !page.plan.isEmpty {
            Fold("Plan", open: page.planOpen) { Text(page.plan).font(Type.body) }
        }
        if !page.decisions.isEmpty {
            Fold("Decisions (\(page.decisions.count))") {
                ForEach(page.decisions, id: \.self) { Text("• " + $0).font(Type.body) }
            }
        }
        if page.code != nil {
            Fold("What the assistant did") {
                if let doing = page.doing { Text(doing).font(Type.body) }
                if let tests = page.tests { Text(tests).font(Type.body).foregroundStyle(page.testsFailed ? Palette.warn : Palette.soft) }
                ForEach(page.notes, id: \.self) { Text("• " + $0).font(Type.body).foregroundStyle(Palette.soft) }
                ForEach(Array(page.did.enumerated()), id: \.offset) { _, line in Text(line).font(Type.body) }
            }
        }
    }

    private func press(_ button: CardButton) {
        guard case .send(let action) = button.does, !busy else { return }
        busy = true
        Task {
            await store.act(action)
            busy = false
        }
    }

    private func plate(_ colour: Color, @ViewBuilder content: () -> some View) -> some View { Plate(colour: colour, content: content) }

    private func block(_ title: String, @ViewBuilder content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).font(Type.section).accessibilityAddTraits(.isHeader)
            content()
        }
        .padding(.top, 6)
    }

    private func rows(_ code: [CodeRow]) -> some View {
        ForEach(code) { row in
            NavigationLink(value: Place.changes(row.id)) {
                RowCard {
                    Text(row.title).font(Type.title).multilineTextAlignment(.leading)
                    Text([row.badge, row.name].filter { !$0.isEmpty }.joined(separator: " · ")).font(Type.small).foregroundStyle(Palette.soft)
                    TurnLine(turn: row.turn, text: row.text).multilineTextAlignment(.leading)
                    if !row.reviewers.isEmpty { Text(row.reviewers).font(Type.small).foregroundStyle(Palette.soft).multilineTextAlignment(.leading) }
                }
            }
            .buttonStyle(.plain)
        }
    }
}

/// The stages as a line with a stop for each: what is behind is filled, a larger dot stands where things are.
private struct StageRail: View {
    var count: Int
    var at: Int

    var body: some View {
        HStack(spacing: 0) {
            ForEach(0..<count, id: \.self) { i in
                if i > 0 { Rectangle().fill(i <= at ? Palette.clay : Palette.lineStrong).frame(height: 2) }
                Circle()
                    .fill(i <= at ? Palette.clay : Palette.paper)
                    .overlay(Circle().stroke(i <= at ? Palette.clay : Palette.lineStrong, lineWidth: 2))
                    .frame(width: i == at ? 14 : 8, height: i == at ? 14 : 8)
            }
        }
        .frame(height: 14)
    }
}
