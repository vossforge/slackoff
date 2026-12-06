// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The pages of the app and the bar that leads to them. A page opened from
// another one lies on top of it, with the way back above. The bar is part of
// the screen's bottom edge: nothing floats over what the owner reads.

import SwiftUI
import UIKit

/// The ways a page can send the owner on: to another page on top of it, or back to Home.
struct Ways: Sendable {
    var go: @MainActor (Place) -> Void = { _ in }
    var home: @MainActor () -> Void = {}
    /// To the System page, at one of its parts.
    var system: @MainActor (String) -> Void = { _ in }
    /// To the team lead's view, when it is on.
    var team: @MainActor () -> Void = {}
    /// Another tab, from its start, with a page opened on it when one is given.
    var tab: @MainActor (String, Place?) -> Void = { _, _ in }
}

extension EnvironmentValues {
    @Entry var ways = Ways()
}

struct MainScreen: View {
    @Environment(Store.self) private var store
    // A page can be named at the start (-page projects, -task LAN-232, -chat LAN-204, -changes <id> -thread <id>, -review <id>,
    // -project <id>, -note <id> with it, -errors yes (-errorOpen <id> or first), -page settings, -ask yes, -wholeFile <path>, -allFiles yes, -changesTab tests or -askReview yes with -changes <id>,
    // -writeDocument yes with -project <id>, -taskPart ticket|plan|close with -task <key>),
    // which is how the pictures of the pages are taken.
    @State private var page = UserDefaults.standard.string(forKey: "page").map { $0 == "settings" ? "system" : $0 == "errors" ? "home" : $0 } ?? (Self.asked("project") != nil ? "projects" : "home")
    @State private var opened: [Place] = Self.asked("task").map { [.task($0)] } ?? Self.asked("chat").map { [.chat(task: $0)] } ?? (Self.asked("errors") == nil && Self.asked("page") != "errors" ? [] : [.errors])
    @State private var openedFromProjects: [Place] = Self.asked("project").map { p in [.project(p)] + (Self.asked("note").map { [.note(project: p, note: $0)] } ?? []) } ?? []
    @State private var openedFromPulls: [Place] = Self.asked("changes").map { id in
        [.changes(id, thread: Self.asked("thread"))] + (Self.asked("wholeFile").map { [.code(id, view: .file($0))] } ?? (Self.asked("allFiles") == "yes" ? [.code(id, view: .allFiles)] : []))
    } ?? Self.asked("review").map { [.review($0)] } ?? []
    @State private var openedFromAssistant: [Place] = []
    @State private var openedFromSystem: [Place] = Self.asked("page") == "settings" ? [.settings] : []
    @State private var openedFromTeam: [Place] = []

    private static func asked(_ name: String) -> String? { UserDefaults.standard.string(forKey: name) }

    /// The keyboard is up: the bar gives its room to what is being typed.
    @State private var typing = false

    var body: some View {
        VStack(spacing: 0) {
            ZStack { // every page stays as it was left
                shown("home") { pages($opened) { HomeScreen() } }
                shown("pulls") { pages($openedFromPulls) { PullsScreen() } }
                shown("projects") { pages($openedFromProjects) { ProjectsScreen() } }
                if canAsk { shown("assistant") { pages($openedFromAssistant) { AssistantScreen() } } }
                if teamOn { shown("team") { pages($openedFromTeam) { TeamScreen(visible: page == "team") } } }
                shown("system") { pages($openedFromSystem) { SystemScreen() } }
            }
            if !typing {
                HStack(spacing: 0) {
                    tab("home", "Home", "house")
                    // a short name: six of them fit side by side on the smallest phone
                    if store.snapshot?.can("pulls") ?? false { tab("pulls", "Pulls", "arrow.triangle.branch") }
                    tab("projects", "Projects", "square.grid.2x2")
                    if canAsk { tab("assistant", "Assistant", "sparkles") }
                    if teamOn { tab("team", "Team", "person.2") }
                    tab("system", "System", "slider.horizontal.3", mark: store.snapshot?.endedSignIn != nil)
                }
                .background(alignment: .top) { Palette.line.frame(height: 1) }
                .background(Palette.surface.ignoresSafeArea(edges: .bottom))
                .accessibilityElement(children: .contain)
            }
        }
        // a tapped notification opens its page on top of Home, also when it was tapped before the sign-in
        .task(id: store.opening) {
            guard let asked = store.opening else { return }
            page = "home"
            opened = asked.place.map { [$0] } ?? []
            store.opened()
        }
        // turned off, the team view leaves the bar; whoever was on it is back at Home
        .onChange(of: teamOn) { _, on in if !on && page == "team" { page = "home"; openedFromTeam = [] } }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillShowNotification)) { _ in typing = true }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in typing = false }
    }

    /// The assistant has a page when there is one to talk to: always in the demo, by what is connected otherwise.
    private var canAsk: Bool { store.snapshot?.can("assistant") ?? false }

    /// The team lead's view has a page only while it is turned on.
    private var teamOn: Bool { store.snapshot?.teamOn ?? false }

    private func shown(_ id: String, @ViewBuilder content: () -> some View) -> some View {
        content().opacity(page == id ? 1 : 0).allowsHitTesting(page == id).accessibilityHidden(page != id)
    }

    private func tab(_ id: String, _ name: String, _ icon: String, mark: Bool = false) -> some View {
        Button {
            if page != id { page = id } else { path(id).wrappedValue = [] } // a second press leads to the page's top
        } label: {
            VStack(spacing: 3) {
                Image(systemName: icon).font(.system(size: 21)).frame(height: 26).accessibilityHidden(true) // one height for every icon, so the names stand in a line
                    .overlay(alignment: .topTrailing) { // a sign-in has ended
                        if mark { Circle().fill(Palette.warn).frame(width: 8, height: 8).offset(x: 6, y: -2) }
                    }
                Text(name).font(.caption2.weight(.medium)).lineLimit(1).minimumScaleFactor(0.8)
            }
            .padding(.horizontal, 8).padding(.vertical, 4)
            .background(page == id ? Palette.accentSoft : .clear, in: RoundedRectangle(cornerRadius: Radius.card)) // the page one is on
            .frame(maxWidth: .infinity, minHeight: 54)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .foregroundStyle(page == id ? Palette.ink : Palette.soft)
        .accessibilityAddTraits(page == id ? .isSelected : [])
        .accessibilityValue(mark ? "sign-in needed" : "")
    }

    private func path(_ id: String) -> Binding<[Place]> {
        id == "home" ? $opened : id == "pulls" ? $openedFromPulls : id == "assistant" ? $openedFromAssistant : id == "system" ? $openedFromSystem : id == "team" ? $openedFromTeam : $openedFromProjects
    }

    /// A section's pages, one on top of another.
    private func pages(_ path: Binding<[Place]>, @ViewBuilder first: () -> some View) -> some View {
        NavigationStack(path: path) {
            first()
                .background(Palette.paper)
                .toolbar(.hidden, for: .navigationBar)
                .navigationDestination(for: Place.self) { place in
                    switch place {
                    case .task(let key): TaskScreen(key: key)
                    case .changes(let id, let thread): ChangesScreen(id: id, thread: thread)
                    case .review(let id): ReviewScreen(id: id)
                    case .chat(let key): TaskChatScreen(key: key)
                    case .project(let id): ProjectScreen(id: id)
                    case .allProjects: AllProjectsScreen()
                    case .note(let project, let note): NoteScreen(project: project, note: note)
                    case .errors: ErrorsScreen()
                    case .appChat: AppChatScreen()
                    case .settings: SettingsScreen()
                    case .code(let id, let view): CodeScreen(id: id, view: view)
                    }
                }
        }
        // what scrolls up goes under a strip of the page's colour, not under the clock
        .overlay(alignment: .top) { Color.clear.frame(height: 0).background(Palette.paper.ignoresSafeArea(edges: .top)) }
        .environment(\.ways, Ways(go: { path.wrappedValue.append($0) }, home: { page = "home"; opened = [] },
                                   system: { part in page = "system"; openedFromSystem = []; store.systemAt = part },
                                   team: { page = "team"; openedFromTeam = [] },
                                   tab: { id, to in page = id; self.path(id).wrappedValue = to.map { [$0] } ?? [] }))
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
                if let undo = notice.undo { Button("Undo") { Task { await store.act(undo) } }.buttonStyle(PlainButton()) }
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

/// A line that opens to show what is under it. Its chevron wears the clay.
struct Fold<Content: View>: View {
    var title: String
    /// Said after the title in a quieter colour: "Knowledge · 2 files".
    var detail = ""
    var wrong = false
    /// Something runs that the title is about: a dot breathes beside it.
    var busy = false
    /// Where it is kept open or closed beyond this view, if anywhere.
    private var kept: Binding<Bool>?
    @State private var own: Bool
    private let content: Content

    init(_ title: String, open: Bool = false, wrong: Bool = false, busy: Bool = false, @ViewBuilder content: () -> Content) {
        self.title = title
        self.wrong = wrong
        self.busy = busy
        _own = State(initialValue: open)
        self.content = content()
    }

    /// A fold whose state is kept elsewhere: on the device, for one.
    init(_ title: String, detail: String, open: Binding<Bool>, @ViewBuilder content: () -> Content) {
        self.title = title
        self.detail = detail
        kept = open
        _own = State(initialValue: false)
        self.content = content()
    }

    private var open: Bool { kept?.wrappedValue ?? own }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Button { if let kept { kept.wrappedValue.toggle() } else { own.toggle() } } label: {
                HStack(spacing: 6) {
                    Image(systemName: "chevron.right").font(.caption2.weight(.semibold)).foregroundStyle(Palette.clay)
                        .rotationEffect(.degrees(open ? 90 : 0)).accessibilityHidden(true)
                    if busy { BreathingDot() }
                    (Text(title).fontWeight(detail.isEmpty ? .regular : .semibold)
                        + Text(detail.isEmpty ? "" : " · " + detail).foregroundStyle(Palette.soft))
                        .font(Type.body).multilineTextAlignment(.leading)
                }
                .frame(minHeight: 44)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .foregroundStyle(wrong ? Palette.warn : Palette.ink)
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
