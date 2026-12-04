// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The pages of the app and the bar that leads to them. A page opened from
// another one lies on top of it, with the way back above.

import SwiftUI

struct MainScreen: View {
    // A page can be named at the start (-page tasks, -task LAN-232), which is how the pictures of the pages are taken.
    @State private var page = UserDefaults.standard.string(forKey: "page") ?? "home"
    @State private var opened: [Place] = UserDefaults.standard.string(forKey: "task").map { [.task($0)] } ?? []
    @State private var openedFromTasks: [Place] = []

    var body: some View {
        TabView(selection: $page) {
            pages($opened) { HomeScreen() }.tabItem { Label("Home", systemImage: "house") }.tag("home")
            pages($openedFromTasks) { TasksScreen() }.tabItem { Label("Tasks", systemImage: "checklist") }.tag("tasks")
        }
    }

    private func pages(_ path: Binding<[Place]>, @ViewBuilder first: () -> some View) -> some View {
        NavigationStack(path: path) {
            first()
                .background(Palette.paper)
                .toolbar(.hidden, for: .navigationBar)
                .navigationDestination(for: Place.self) { place in
                    switch place {
                    case .task(let key): TaskScreen(key: key)
                    }
                }
        }
        .safeAreaInset(edge: .bottom, spacing: 0) { NoticeBar() }
        .toolbarBackground(Palette.paper, for: .tabBar)
    }
}

/// One sentence about what the owner just did. Good news leaves by itself; bad news waits to be read.
private struct NoticeBar: View {
    @Environment(Store.self) private var store

    var body: some View {
        if let notice = store.notice {
            HStack(spacing: 10) {
                Text(notice.text).font(Type.body).frame(maxWidth: .infinity, alignment: .leading)
                Button("Close") { store.dismissNotice() }.buttonStyle(PlainButton())
            }
            .padding(.leading, 16).padding(.trailing, 8).padding(.vertical, 8)
            .background(notice.wrong ? Palette.warnSoft : Palette.raised, in: RoundedRectangle(cornerRadius: 12))
            .overlay(RoundedRectangle(cornerRadius: 12).stroke(notice.wrong ? Palette.warn.opacity(0.3) : Palette.line))
            .padding(.horizontal, 16).padding(.bottom, 8)
            .task(id: notice) {
                guard !notice.wrong else { return }
                try? await Task.sleep(for: .seconds(5))
                if !Task.isCancelled { store.dismissNotice() }
            }
        }
    }
}

/// A line that opens to show what is under it.
struct Fold<Content: View>: View {
    var title: String
    @State private var open: Bool
    private let content: Content

    init(_ title: String, open: Bool = false, @ViewBuilder content: () -> Content) {
        self.title = title
        _open = State(initialValue: open)
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Button { open.toggle() } label: {
                HStack(spacing: 6) {
                    Image(systemName: "chevron.right").font(.caption2.weight(.semibold))
                        .rotationEffect(.degrees(open ? 90 : 0)).accessibilityHidden(true)
                    Text(title).font(Type.body).multilineTextAlignment(.leading)
                }
                .frame(minHeight: 32)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .foregroundStyle(Palette.ink)
            .accessibilityValue(open ? "open" : "closed")
            if open { content }
        }
    }
}

/// Whose turn it is: the mark and the word, then what there is to say about it.
struct TurnLine: View {
    var turn: Turn
    var text = ""

    var body: some View {
        (Text(turn.glyph + " " + turn.word).fontWeight(.semibold).foregroundStyle(colour)
            + Text(text.isEmpty ? "" : "  " + text).foregroundStyle(Palette.soft))
            .font(Type.small)
    }

    private var colour: Color {
        switch turn.kind {
        case "mine": Palette.accent
        case "problem": Palette.warn
        default: Palette.soft
        }
    }
}
