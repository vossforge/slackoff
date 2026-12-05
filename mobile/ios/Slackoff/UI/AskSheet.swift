// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The question about a page asked from that page: a button "Ask" that opens
// the conversation with the assistant on a sheet. The words come from AskPanel.

import SwiftUI

/// The "Ask" button of a page; nil where the panel is not offered.
struct AskButton: View {
    @Environment(Store.self) private var store
    /// home, pulls, projects, errors or system
    var page: String
    // it can be open at the start (-ask yes with -page …), which is how its picture is taken
    @State private var open: Bool

    init(page: String) {
        self.page = page
        let asked = UserDefaults.standard.string(forKey: "ask") == "yes"
        // -page errors (or -errors yes) opens the errors on top of Home
        let named = UserDefaults.standard.string(forKey: "errors") != nil ? "errors" : UserDefaults.standard.string(forKey: "page") ?? "home"
        _open = State(initialValue: asked && named == page)
    }

    var body: some View {
        if let panel = store.askPanel(page) {
            Button { open = true } label: {
                Label(AskPanel.button, systemImage: "sparkles")
                    .font(.system(.subheadline, weight: .semibold))
                    .padding(.horizontal, 14).frame(minHeight: 44)
                    .overlay(Capsule().stroke(Palette.lineStrong))
                    .contentShape(Capsule())
            }
            .buttonStyle(.plain)
            .foregroundStyle(Palette.ink)
            .accessibilityLabel(AskPanel.buttonTitle)
            .sheet(isPresented: $open) { AskSheet(panel: panel) }
        }
    }
}

/// A top page's title, with the button that asks the assistant about the page on its right.
struct PageHeading: View {
    var title: String
    var ask: String

    init(_ title: String, ask: String) { self.title = title; self.ask = ask }

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            Text(title).font(Type.heading).accessibilityAddTraits(.isHeader)
                .frame(maxWidth: .infinity, alignment: .leading)
            AskButton(page: ask)
        }
    }
}

/// The conversation on a sheet: the last turns, and the box to write in.
struct AskSheet: View {
    @Environment(Store.self) private var store
    @Environment(\.dismiss) private var dismiss
    var panel: AskPanel
    @AppStorage("askScope") private var chosen = "general"

    private var scope: String { panel.scopes.contains(chosen) ? chosen : "general" }

    var body: some View {
        let page = store.chat(scope, last: AskPanel.last)
        VStack(spacing: 0) {
            HStack(alignment: .center) {
                if panel.scopes.count > 1 {
                    Segments(label: AskPanel.choiceLabel, options: panel.scopes.map { ($0, AskPanel.name($0)) }, chosen: $chosen)
                } else {
                    Text(panel.title).font(Type.title).accessibilityAddTraits(.isHeader)
                }
                Spacer(minLength: 8)
                Button("Close") { dismiss() }.buttonStyle(PlainButton())
            }
            .padding(.horizontal, 16).padding(.vertical, 12)
            ScrollViewReader { proxy in
                ScrollView {
                    VStack(alignment: .leading, spacing: 14) {
                        ChatTurns(page: page)
                        Color.clear.frame(height: 1).id("end")
                    }
                    .padding(.horizontal, 16).padding(.bottom, 12)
                }
                .scrollDismissesKeyboard(.interactively)
                .onChange(of: page.count, initial: true) { withAnimation { proxy.scrollTo("end", anchor: .bottom) } }
            }
            Composer(placeholder: panel.placeholder(scope), scope: scope) { await store.send(scope, panel.action(scope: scope, text: $0), picker: Picker()) }
                .id(scope)
                .padding(.horizontal, 12).padding(.vertical, 8)
                .background(Palette.surface)
                .overlay(alignment: .top) { Palette.line.frame(height: 1) }
        }
        .background(Palette.paper)
        .presentationDetents([.medium, .large])
        .task(id: scope) { await store.followConversation(scope) }
    }
}
