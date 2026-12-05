// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view: one row per person, facts only. The words come from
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
                    Text(page.top).font(Type.small).foregroundStyle(Palette.soft)
                    if let notRead = page.notRead {
                        Fold(notRead) { ForEach(page.problems, id: \.self) { Text($0).font(Type.small).foregroundStyle(Palette.soft) } }
                    }
                    if let empty = page.empty { EmptyLine(empty) }
                    ForEach(page.rows) { TeamRowView(row: $0) }
                    if let shown = page.shown { WhoIsShown(title: shown, page: page).padding(.top, 8) }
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

/// One person: who, what they finished, and what they work on and what is stuck behind a count.
private struct TeamRowView: View {
    var row: TeamPage.Row

    var body: some View {
        RowCard {
            (Text(row.name).fontWeight(.semibold) + Text(row.login.map { " " + $0 } ?? "").font(Type.small).foregroundStyle(Palette.soft))
                .font(Type.body)
            Text(row.facts).font(Type.small).foregroundStyle(Palette.soft)
            if row.now.isEmpty {
                Text(row.work).font(Type.small).foregroundStyle(Palette.soft).frame(minHeight: 44)
            } else {
                Fold(row.work) { TeamLines(lines: row.now) }
            }
            if let stuck = row.stuckTitle {
                Fold(stuck, wrong: true) { TeamLines(lines: row.stuck) }
            }
        }
    }
}

/// Pull requests, tasks and review requests: what kind, the reference to open, the title, and why it is stuck.
private struct TeamLines: View {
    var lines: [TeamPage.Line]

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            ForEach(lines) { line in
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text(line.kind).font(Type.small).foregroundStyle(Palette.soft)
                    (ref(line) + Text(line.title.isEmpty ? "" : " " + line.title)
                        + Text(line.why.isEmpty ? "" : " · " + line.why).foregroundStyle(Palette.soft))
                        .font(Type.body)
                        .tint(Palette.accent)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
            }
        }
    }

    private func ref(_ line: TeamPage.Line) -> Text {
        guard let link = line.link, let url = URL(string: link) else { return Text(line.ref) }
        var text = AttributedString(line.ref)
        text.link = url
        return Text(text)
    }
}

/// Whom the view shows: everyone, or the logins chosen. Each change is saved and the view read again.
private struct WhoIsShown: View {
    @Environment(Store.self) private var store
    var title: String
    var page: TeamPage

    var body: some View {
        Fold(title) {
            VStack(alignment: .leading, spacing: 0) {
                ForEach(page.picks) { pick in
                    Toggle(isOn: Binding(get: { pick.on }, set: { _ in Task { await store.changeTeam(pick.action) } })) {
                        Text(pick.login).font(Type.body)
                    }
                    .toggleStyle(CheckBox())
                }
                if let everyone = page.everyone {
                    Button(TeamPage.showEveryone) { Task { await store.changeTeam(everyone) } }.buttonStyle(PlainButton()).padding(.top, 4)
                }
            }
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
            Button(TeamPage.open) { ways.team() }.font(Type.body).tint(Palette.accent).frame(minHeight: 44)
        }
    }
}
