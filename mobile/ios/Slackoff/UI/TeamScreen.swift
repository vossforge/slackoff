// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view: one card per person, its state in a tag or two. The words come from
// TeamPage; this draws them. It sends nothing but its settings.

import SwiftUI

struct TeamScreen: View {
    @Environment(Store.self) private var store
    /// Its page is the one in sight: only then is the view read, now and every five minutes.
    var visible: Bool

    var body: some View {
        let page = store.teamPage
        ScrollView {
            VStack(alignment: .leading, spacing: 8) {
                PageHeading(TeamPage.title, ask: "team").padding(.bottom, 4)
                if page.reading {
                    Text("Reading…").font(Type.body).foregroundStyle(Palette.soft)
                } else if let failed = page.failed {
                    EmptyLine(failed)
                } else {
                    if let filter = page.filter { TeamFilterButton(label: filter, page: page) }
                    Text(page.top).font(Type.small).foregroundStyle(Palette.soft)
                    if let notRead = page.notRead {
                        Fold(notRead) { ForEach(page.problems, id: \.self) { Text($0).font(Type.small).foregroundStyle(Palette.soft) } }
                    }
                    if let empty = page.empty { EmptyLine(empty) }
                    if !page.attention.isEmpty {
                        SectionTitle(TeamPage.attentionTitle)
                        ForEach(page.attention) { TeamCardView(card: $0) }
                        if !page.rest.isEmpty { SectionTitle(TeamPage.restTitle) }
                    }
                    ForEach(page.rest) { TeamCardView(card: $0) }
                }
            }
            .padding(.horizontal, 16).padding(.top, 16).padding(.bottom, 32)
            .frame(maxWidth: 720, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .refreshable { await store.loadTeam() }
        .task(id: visible) {
            guard visible else { return }
            await store.followTeam()
        }
    }
}

/// One person: the name, the load in quiet words and the tags; a tap opens what they work on.
private struct TeamCardView: View {
    var card: TeamPage.Card
    @SceneStorage("team.open") private var opened = ""

    private var open: Bool { opened.split(separator: " ").contains(Substring(card.id)) }

    var body: some View {
        RowCard {
            Button(action: toggle) {
                VStack(alignment: .leading, spacing: 8) {
                    HStack(alignment: .firstTextBaseline) {
                        (Text(card.name).fontWeight(.semibold) + Text(card.login.map { " " + $0 } ?? "").font(Type.small).foregroundStyle(Palette.soft))
                            .font(Type.body)
                        Spacer(minLength: 8)
                        Text(card.load).font(Type.small).foregroundStyle(Palette.soft)
                    }
                    if !card.tags.isEmpty {
                        HStack(spacing: 6) { ForEach(card.tags, id: \.self) { TagPill(tag: $0) } }
                    }
                    Text(open ? TeamPage.hide : TeamPage.show).font(Type.small).foregroundStyle(Palette.soft).frame(minHeight: 28)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityAddTraits(open ? .isSelected : [])
            if open {
                TeamLines(lines: card.lines).padding(.top, 4)
                Text(card.merged).font(Type.small).foregroundStyle(Palette.soft).padding(.top, 8)
            }
        }
    }

    private func toggle() {
        var ids = opened.split(separator: " ").map(String.init)
        if open { ids.removeAll { $0 == card.id } } else { ids.append(card.id) }
        opened = ids.joined(separator: " ")
    }
}

/// A state in a few words: red when to act, orange to nudge, gray to know.
private struct TagPill: View {
    var tag: Team.Tag

    var body: some View {
        let (ink, fill): (Color, Color) = switch tag.tone {
        case "act": (Palette.warn, Palette.warnSoft)
        case "nudge": (Palette.accent, Palette.accentSoft)
        default: (Palette.soft, Palette.raised)
        }
        Text(tag.text).font(Type.small).foregroundStyle(ink)
            .padding(.horizontal, 8).padding(.vertical, 2)
            .background(fill, in: Capsule())
    }
}

/// Pull requests, tasks and review requests: the kind, the reference to open, the title; a stuck one says why and has a thin bar.
private struct TeamLines: View {
    var lines: [TeamPage.Line]

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(lines) { line in
                VStack(alignment: .leading, spacing: 2) {
                    HStack(alignment: .firstTextBaseline, spacing: 6) {
                        Text(line.kind).font(Type.small).foregroundStyle(Palette.soft)
                        (ref(line) + Text(line.title.isEmpty ? "" : " " + line.title)
                            + Text(line.flag.isEmpty ? "" : " · " + line.flag).foregroundStyle(Palette.soft))
                            .font(Type.body)
                            .tint(Palette.accent)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    if !line.why.isEmpty { Text(line.why).font(Type.small).foregroundStyle(Palette.soft) }
                }
                .padding(.leading, line.tone.isEmpty ? 0 : 10)
                .overlay(alignment: .leading) {
                    if let bar = bar(line.tone) { Rectangle().fill(bar).frame(width: 2) }
                }
            }
        }
    }

    private func bar(_ tone: String) -> Color? {
        switch tone {
        case "act": Palette.warn
        case "nudge": Palette.accent
        case "info": Palette.lineStrong
        default: nil
        }
    }

    private func ref(_ line: TeamPage.Line) -> Text {
        guard let link = line.link, let url = URL(string: link) else { return Text(line.ref) }
        var text = AttributedString(line.ref)
        text.link = url
        return Text(text)
    }
}

/// "Filter team (4/5)": a sheet with a box per login. Each change is saved and the view read again.
private struct TeamFilterButton: View {
    @Environment(Store.self) private var store
    var label: String
    var page: TeamPage
    @State private var picking = false

    var body: some View {
        Button(label) { picking = true }.buttonStyle(PlainButton())
            .sheet(isPresented: $picking) {
                NavigationStack {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 0) {
                            ForEach(store.teamPage.picks) { pick in
                                Toggle(isOn: Binding(get: { pick.on }, set: { _ in Task { await store.changeTeam(pick.action) } })) {
                                    Text(pick.login).font(Type.body)
                                }
                                .toggleStyle(CheckBox())
                            }
                            Button(TeamPage.done) { picking = false }.buttonStyle(PrimaryButton()).padding(.top, 16)
                        }
                        .padding(16)
                    }
                    .navigationTitle(TeamPage.filterTitle)
                    .navigationBarTitleDisplayMode(.inline)
                }
                .presentationDetents([.medium, .large])
            }
    }
}

/// A box to tick, with its words beside it.
private struct CheckBox: ToggleStyle {
    func makeBody(configuration: Configuration) -> some View {
        Button { configuration.isOn.toggle() } label: {
            HStack(spacing: 10) {
                Image(systemName: configuration.isOn ? "checkmark.square.fill" : "square")
                    .foregroundStyle(configuration.isOn ? Palette.clay : Palette.soft).accessibilityHidden(true)
                configuration.label.foregroundStyle(Palette.ink)
            }
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(configuration.isOn ? .isSelected : [])
    }
}

/// The setting on the System page: off by default, and once on, how long is stuck and the way to the view.
struct TeamSettingsPart: View {
    @Environment(Store.self) private var store
    @Environment(\.ways) private var ways

    var body: some View {
        let t = store.snapshot?.settings.team ?? TeamSettings()
        RowCard {
            Toggle(isOn: Binding(get: { t.on }, set: { on in Task { await store.changeTeam(TeamPage.turn(on: on)) } })) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(TeamPage.settingTitle).font(Type.title)
                    Text(TeamPage.settingText).font(Type.small).foregroundStyle(Palette.soft)
                }
            }
            .tint(Palette.clay)
        }
        if t.on {
            RowCard {
                Text(TeamPage.stuckTitle).font(Type.title)
                ChoiceMenu(label: TeamPage.stuckTitle, choices: TeamPage.stuckChoices, chosen: TeamPage.stuckShown(t)) { v in
                    Task { await store.changeTeam(TeamPage.stuck(days: Int(v) ?? 3)) }
                }
                .padding(.top, 4)
            }
            Button { ways.team() } label: { LeadLabel(text: TeamPage.open) }.buttonStyle(.plain)
        }
    }
}
