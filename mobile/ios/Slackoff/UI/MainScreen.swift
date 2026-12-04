// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The pages of the app and the bar that leads to them. A page opened from
// another one lies on top of it, with the way back above. The bar is part of
// the screen's bottom edge: nothing floats over what the owner reads.

import SwiftUI
import UIKit

struct MainScreen: View {
    // A page can be named at the start (-page tasks, -task LAN-232), which is how the pictures of the pages are taken.
    @State private var page = UserDefaults.standard.string(forKey: "page") ?? "home"
    @State private var opened: [Place] = UserDefaults.standard.string(forKey: "task").map { [.task($0)] } ?? []
    @State private var openedFromTasks: [Place] = []

    /// The keyboard is up: the bar gives its room to what is being typed.
    @State private var typing = false

    var body: some View {
        VStack(spacing: 0) {
            ZStack { // both pages stay as they were left
                shown("home") { pages($opened) { HomeScreen() } }
                shown("tasks") { pages($openedFromTasks) { TasksScreen() } }
            }
            if !typing {
                HStack(spacing: 0) {
                    tab("home", "Home", "house")
                    tab("tasks", "Tasks", "checklist")
                }
                .background(alignment: .top) { Palette.line.frame(height: 1) }
                .background(Palette.surface.ignoresSafeArea(edges: .bottom))
                .accessibilityElement(children: .contain)
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillShowNotification)) { _ in typing = true }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in typing = false }
    }

    private func shown(_ id: String, @ViewBuilder content: () -> some View) -> some View {
        content().opacity(page == id ? 1 : 0).allowsHitTesting(page == id).accessibilityHidden(page != id)
    }

    private func tab(_ id: String, _ name: String, _ icon: String) -> some View {
        Button {
            if page != id { page = id } else if id == "home" { opened = [] } else { openedFromTasks = [] } // a second press leads to the page's top
        } label: {
            VStack(spacing: 3) {
                Image(systemName: icon).font(.system(size: 21)).accessibilityHidden(true)
                Text(name).font(.caption2.weight(.medium))
            }
            .frame(maxWidth: .infinity, minHeight: 54)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .foregroundStyle(page == id ? Palette.ink : Palette.soft)
        .overlay(alignment: .top) { (page == id ? Palette.clay : .clear).frame(height: 2) }
        .accessibilityAddTraits(page == id ? .isSelected : [])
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
        (Text(turn.glyph + " ").foregroundStyle(mark) + Text(turn.word).fontWeight(.semibold).foregroundStyle(word)
            + Text(text.isEmpty ? "" : "  " + text).foregroundStyle(Palette.soft))
            .font(Type.small)
    }

    // red is for what is wrong; the owner's turn is a quiet word with a yellow mark
    private var mark: Color {
        switch turn.kind {
        case "mine": Palette.waiting
        case "problem": Palette.warn
        default: Palette.soft
        }
    }

    private var word: Color {
        switch turn.kind {
        case "mine": Palette.ink
        case "problem": Palette.warn
        default: Palette.soft
        }
    }
}
