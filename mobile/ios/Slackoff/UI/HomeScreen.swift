// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home: "Waiting for you". The words come from HomePage; this draws them.

import SwiftUI

struct HomeScreen: View {
    @Environment(Store.self) private var store
    @Environment(\.ways) private var ways

    var body: some View {
        let page = store.home ?? HomePage()
        ScrollViewReader { proxy in
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                HStack {
                    Brand(name: store.snapshot?.app.name ?? "Slackoff")
                    Spacer()
                    if store.snapshot?.isDemo == true {
                        // one's own data is set up: the way back, always in sight
                        if let said = store.session, said.canConnect, said.passphraseSet {
                            Button("Back to my data") {
                                if said.signedIn { Task { if let problem = await store.switchData(to: "real") { store.say(problem) } } }
                                else { ways.system("Your own data") }
                            }
                            .buttonStyle(PlainButton())
                        }
                        Text("Test data")
                            .font(Type.small).foregroundStyle(Palette.soft)
                            .padding(.horizontal, 10).padding(.vertical, 4)
                            .overlay(Capsule().stroke(Palette.line))
                            .accessibilityHint("Everything you see is invented.")
                    }
                }
                if let live = page.live, !store.offline { LiveLine(text: live, places: page.places) }
                if store.offline { Banner(text: "The server cannot be reached. You are looking at the last saved data.") }
                if store.snapshot?.isDemo == true, let ended = store.snapshot?.endedSignIn { Banner(text: ended + " System shows which, and how to mend it.") }
                if store.isStale {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("This data is old: updated \(store.updated)").font(Type.small).foregroundStyle(Palette.warn)
                        Button("Refresh now") { Task { await store.refresh() } }.buttonStyle(PlainButton())
                    }
                }

                // one's own data: at most one short line, only when the owner must act
                if let act = page.act { ActLineView(line: act) }
                if page.first {
                    PageHeading("Home", ask: "home")
                    Button("Test data") { Task { _ = await store.switchData(to: "demo") } }.buttonStyle(PlainButton())
                } else {
                VStack(alignment: .leading, spacing: 6) {
                    PageHeading("Waiting for you", ask: "home")
                    if !page.summary.isEmpty { Text(page.summary).font(Type.body).foregroundStyle(Palette.soft) }
                    if let look = page.chatLook {
                        HStack(spacing: 8) {
                            if !look.text.isEmpty { Text(look.text).font(Type.small).foregroundStyle(look.wrong ? Palette.warn : Palette.soft) }
                            Button {
                                Task { await store.refreshContext() }
                            } label: {
                                Spinning(on: look.looking) { Image(systemName: "arrow.clockwise") }.frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
                            }
                            .disabled(look.looking)
                            .foregroundStyle(Palette.accent)
                            .accessibilityLabel(look.button.label)
                        }
                        // why, and what to do, folded as in the browser
                        if !look.why.isEmpty {
                            Fold(ChatLook.details) { Text(look.why).font(Type.small).foregroundStyle(Palette.soft) }
                        }
                    }
                    if let errors = page.errors {
                        NavigationLink(value: errors.to) {
                            Text(errors.label).font(Type.body).underline().foregroundStyle(Palette.accent).frame(minHeight: 44).contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.top, 6)

                if let nothing = page.nothing { EmptyLine(nothing) }

                ForEach(page.sections) { section in
                    VStack(alignment: .leading, spacing: 8) {
                        if !section.title.isEmpty { Text(section.title + (section.reading ? Reading.mark : "")).font(Type.section).accessibilityAddTraits(.isHeader).padding(.bottom, 2) }
                        ByTicket(items: section.cards, ticket: \.ticket) { CardView(card: $0).id($0.id) }
                        if !section.quiet.isEmpty { Text(section.quiet).font(Type.small).foregroundStyle(Palette.soft) }
                    }
                    .padding(.top, 10)
                }
                }

            }
            .padding(.horizontal, 16).padding(.top, 10).padding(.bottom, 32)
            .frame(maxWidth: 720, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .refreshable { await store.refresh() }
        // a card can be named at the start (-card chat:c4, or work:c3 as the server's order names it): the page opens at it,
        // which is how the pictures of the cards are taken
        .task(id: page.sections.isEmpty) {
            guard !page.sections.isEmpty, let card = UserDefaults.standard.string(forKey: "card") else { return }
            try? await Task.sleep(for: .milliseconds(300))
            proxy.scrollTo(card.hasPrefix("work:") ? "chat:" + card.dropFirst(5) : card, anchor: .top)
        }
        }
    }
}

/// "1 thing needs you · Fix": the one line above Home with one's own data, and its way to the System page.
private struct ActLineView: View {
    @Environment(\.ways) private var ways
    var line: ActLine

    var body: some View {
        HStack(spacing: 4) {
            Text(line.text + " ·").font(Type.body).foregroundStyle(Palette.soft)
            Button(line.label) { ways.system(line.at) }
                .font(Type.body).foregroundStyle(Palette.accent)
                .frame(minHeight: 44).contentShape(Rectangle())
                .accessibilityLabel(line.hint)
        }
        .accessibilityElement(children: .contain)
    }
}

/// One line about the assistant while it works, with a dot that breathes. A tap leads
/// where it works: straight there from one place, through a short list of places from several.
private struct LiveLine: View {
    var text: String
    var places: [WorkPlace]
    @Environment(\.ways) private var ways
    @State private var dim = false

    var body: some View {
        if places.count > 1 {
            Menu {
                ForEach(places, id: \.self) { p in Button(p.name) { ways.tab(p.tab, p.to) } }
            } label: { line }
            .accessibilityHint("Shows where it works")
        } else if let p = places.first {
            Button { ways.tab(p.tab, p.to) } label: { line }
                .buttonStyle(.plain)
                .accessibilityHint("Opens " + p.name)
        } else {
            line
        }
    }

    private var line: some View {
        HStack(spacing: 8) {
            Circle().fill(Palette.clay).frame(width: 8, height: 8)
                .opacity(dim ? 0.35 : 1)
                .animation(.easeInOut(duration: 0.8).repeatForever(autoreverses: true), value: dim)
                .onAppear { dim = true }
                .accessibilityHidden(true)
            Text(text).font(.system(.footnote, weight: .medium)).lineLimit(2).multilineTextAlignment(.leading).foregroundStyle(Palette.ink)
        }
        .padding(.horizontal, 12).padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
        .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(Palette.line))
    }
}

/// Slow work under way: what is inside turns, as in the browser.
struct Spinning<Content: View>: View {
    let on: Bool
    @ViewBuilder let content: () -> Content
    @State private var turn = 0.0

    var body: some View {
        content()
            .rotationEffect(.degrees(turn))
            .onAppear { start(on) }
            .onChange(of: on) { _, now in start(now) }
    }

    private func start(_ on: Bool) {
        if on {
            withAnimation(.linear(duration: 1).repeatForever(autoreverses: false)) { turn = 360 }
        } else {
            withAnimation(.default) { turn = 0 }
        }
    }
}
