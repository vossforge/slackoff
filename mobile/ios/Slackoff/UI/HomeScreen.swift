// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home: "Waiting for you". The words come from HomePage; this draws them.

import SwiftUI

struct HomeScreen: View {
    @Environment(Store.self) private var store

    var body: some View {
        let page = store.home ?? HomePage()
        ScrollViewReader { proxy in
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                HStack {
                    Brand(name: store.snapshot?.app.name ?? "Slackoff")
                    Spacer()
                    if store.snapshot?.isDemo == true {
                        Text("Test data")
                            .font(Type.small).foregroundStyle(Palette.soft)
                            .padding(.horizontal, 10).padding(.vertical, 4)
                            .overlay(Capsule().stroke(Palette.line))
                            .accessibilityHint("Everything you see is invented.")
                    }
                }
                if let live = page.live, !store.offline { LiveLine(text: live) }
                if store.offline { Banner(text: "The server cannot be reached. You are looking at the last saved data.") }
                if let ended = store.snapshot?.endedSignIn { Banner(text: ended + " System shows which, and how to mend it.") }
                if store.isStale {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("This data is old: updated \(store.updated)").font(Type.small).foregroundStyle(Palette.warn)
                        Button("Refresh now") { Task { await store.refresh() } }.buttonStyle(PlainButton())
                    }
                }

                VStack(alignment: .leading, spacing: 6) {
                    Text("Waiting for you").font(Type.heading).accessibilityAddTraits(.isHeader)
                    if !page.summary.isEmpty { Text(page.summary).font(Type.body).foregroundStyle(Palette.soft) }
                    if let look = page.chatLook {
                        HStack(spacing: 8) {
                            if !look.text.isEmpty { Text(look.text).font(Type.small).foregroundStyle(look.wrong ? Palette.warn : Palette.soft) }
                            Button {
                                if case .send(let action) = look.button.does { Task { await store.act(action) } }
                            } label: {
                                Image(systemName: "arrow.clockwise").frame(minWidth: 36, minHeight: 36).contentShape(Rectangle())
                            }
                            .disabled(look.looking)
                            .foregroundStyle(Palette.accent)
                            .accessibilityLabel(look.button.label)
                        }
                    }
                    if let errors = page.errors {
                        NavigationLink(value: errors.to) {
                            Text(errors.label).font(Type.body).underline().foregroundStyle(Palette.accent).frame(minHeight: 32).contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.top, 6)

                if let nothing = page.nothing { Text(nothing).font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 18) }

                ForEach(page.sections) { section in
                    VStack(alignment: .leading, spacing: 8) {
                        if !section.title.isEmpty { Text(section.title).font(Type.section).accessibilityAddTraits(.isHeader).padding(.bottom, 2) }
                        ForEach(section.cards) { CardView(card: $0).id($0.id) }
                    }
                    .padding(.top, 10)
                }

            }
            .padding(.horizontal, 16).padding(.top, 10).padding(.bottom, 32)
            .frame(maxWidth: 720, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .refreshable { await store.refresh() }
        // a card can be named at the start (-card chat:c4): the page opens at it, which is how the pictures of the cards are taken
        .task(id: page.sections.isEmpty) {
            guard !page.sections.isEmpty, let card = UserDefaults.standard.string(forKey: "card") else { return }
            try? await Task.sleep(for: .milliseconds(300))
            proxy.scrollTo(card, anchor: .top)
        }
        }
    }
}

/// One line about the assistant while it works, with a dot that breathes.
private struct LiveLine: View {
    var text: String
    @State private var dim = false

    var body: some View {
        HStack(spacing: 8) {
            Circle().fill(Palette.clay).frame(width: 8, height: 8)
                .opacity(dim ? 0.35 : 1)
                .animation(.easeInOut(duration: 0.8).repeatForever(autoreverses: true), value: dim)
                .onAppear { dim = true }
                .accessibilityHidden(true)
            Text(text).font(.system(.footnote, weight: .medium)).lineLimit(2)
        }
        .padding(.horizontal, 12).padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: 18))
        .overlay(RoundedRectangle(cornerRadius: 18).stroke(Palette.line))
    }
}
