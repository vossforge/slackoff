// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Settings: what the app reads, how often, and when it works at night. The
// words come from SettingsPage; this draws them.

import SwiftUI

struct SettingsScreen: View {
    @Environment(Store.self) private var store
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        let page = store.settings
        SubPage(title: SettingsPage.title) {
            if let empty = page.empty {
                (Text(empty) + Text(page.emptyLead).foregroundStyle(Palette.accent)).font(Type.body)
                    .onTapGesture { dismiss() } // Settings lies on top of System
                    .accessibilityAddTraits(.isLink)
            } else {
                Text(page.lead).font(Type.body).foregroundStyle(Palette.soft)
                SectionTitle(SettingsPage.trackerSection).padding(.top, 8) // 24 between the parts of Settings
                TrackerPart(page: page)
                SectionTitle(SettingsPage.errorsSection).padding(.top, 8) // 24 between the parts of Settings
                ErrorsPart(page: page)
                SectionTitle(SettingsPage.nightSection).padding(.top, 8) // 24 between the parts of Settings
                NightPart(page: page)
            }
        }
    }
}

/// A choice of a few, shown as a menu with the chosen one on it.
struct ChoiceMenu: View {
    var label: String
    var choices: [SettingsPage.Choice]
    var chosen: String
    var pick: (String) -> Void

    var body: some View {
        Menu {
            ForEach(choices) { c in
                Button { pick(c.value) } label: {
                    if c.value == chosen { Label(c.name, systemImage: "checkmark") } else { Text(c.name) }
                }
            }
        } label: {
            HStack(spacing: 6) {
                Text(choices.first { $0.value == chosen }?.name ?? chosen).font(Type.body)
                Image(systemName: "chevron.up.chevron.down").font(.caption).accessibilityHidden(true)
            }
            .padding(.horizontal, 12).frame(minHeight: 44)
            .background(Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
            .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(Palette.lineStrong))
        }
        .tint(Palette.ink)
        .accessibilityLabel(label)
    }
}

/// A setting: its name, what it does, and the control.
private struct Setting<Control: View>: View {
    var title: String
    var text: String?
    @ViewBuilder var control: Control

    var body: some View {
        RowCard {
            Text(title).font(Type.title)
            if let text, !text.isEmpty { Text(text).font(Type.small).foregroundStyle(Palette.soft) }
            control.padding(.top, 4)
        }
    }
}

/// A one-line text with a Save of its own.
private struct SavedLine: View {
    @Environment(Store.self) private var store
    var label: String
    var value: String
    var placeholder: String
    var most: Int
    var send: (String) -> Action
    @State private var typed: String?

    var body: some View {
        HStack(spacing: 8) {
            FormField(label: "", placeholder: placeholder, text: Binding { typed ?? value } set: { typed = String($0.prefix(most)) })
                .accessibilityLabel(label)
            Button(SettingsPage.save) {
                Task { if await store.act(send((typed ?? value).trimmed), done: SettingsPage.saved) { typed = nil } }
            }
            .buttonStyle(PlainButton())
        }
    }
}

/// How a connector is added: words, and the commands to type.
private struct HelpSteps: View {
    var steps: [HelpStep]

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            ForEach(Array(steps.enumerated()), id: \.offset) { _, step in
                Text(step.text).font(Type.small).foregroundStyle(Palette.soft)
                if !step.command.isEmpty {
                    Text(step.command).font(.system(.footnote, design: .monospaced)).textSelection(.enabled)
                        .padding(8).frame(maxWidth: .infinity, alignment: .leading)
                        .background(Palette.raised, in: RoundedRectangle(cornerRadius: 8))
                }
            }
        }
    }
}

private struct TrackerPart: View {
    @Environment(Store.self) private var store
    var page: SettingsPage

    var body: some View {
        Setting(title: SettingsPage.trackerLabel, text: page.trackerNote) {
            ChoiceMenu(label: SettingsPage.trackerLabel, choices: page.trackers, chosen: page.tracker) { send(page.pick(tracker: $0)) }
        }
        if let kind = page.kind {
            if kind.other {
                Setting(title: SettingsPage.whichTracker, text: SettingsPage.whichTrackerNote) {
                    SavedLine(label: SettingsPage.whichTracker, value: page.trackerAbout, placeholder: SettingsPage.whichTrackerPlaceholder, most: 200) { page.about($0) }
                }
            }
            Setting(title: SettingsPage.connectorLabel, text: page.connectorNote) {
                SavedLine(label: "The tracker's connector", value: page.trackerConnector, placeholder: page.connectorPlaceholder, most: 80) { page.connector($0) }
            }
            Setting(title: SettingsPage.howOften, text: SettingsPage.howOftenNote) {
                ChoiceMenu(label: SettingsPage.howOften, choices: SettingsPage.everyChoices, chosen: String(page.every)) { send(page.every(Int($0) ?? 15)) }
            }
            if let warning = page.trackerWarning { Text(warning).font(Type.small).foregroundStyle(Palette.warn) }
            Fold(page.connectTitle) { HelpSteps(steps: page.help) }
            Fold(SettingsPage.stagesTitle) { StagesEditor(page: page).id(page.rules.map(\.state).joined() + kind.id) }
        }
    }

    private func send(_ action: Action) { Task { await store.act(action, done: SettingsPage.saved) } }
}

/// Which state in the tracker is which stage here: the owner's rules, or the usual ones.
private struct StagesEditor: View {
    @Environment(Store.self) private var store
    var page: SettingsPage
    @State private var rules: [StageRule]?

    private var shown: [StageRule] { rules ?? page.rules }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(page.rulesNote).font(Type.small).foregroundStyle(Palette.soft)
            ForEach(Array(shown.enumerated()), id: \.offset) { i, rule in
                HStack(spacing: 6) {
                    FormField(label: "", placeholder: SettingsPage.statePlaceholder,
                              text: Binding { shown.indices.contains(i) ? shown[i].state : "" } set: { v in edit { $0[i].state = String(v.prefix(60)) } })
                        .accessibilityLabel(SettingsPage.stateLabel)
                    ChoiceMenu(label: SettingsPage.stageLabel, choices: page.stages, chosen: String(rule.stage)) { v in edit { $0[i].stage = Int(v) ?? 1 } }
                    Button(SettingsPage.remove) { edit { $0.remove(at: i) } }
                        .font(Type.small).tint(Palette.soft)
                        .accessibilityLabel(SettingsPage.remove + " " + (rule.state.isEmpty ? "this rule" : rule.state))
                }
            }
            Flow {
                Button(SettingsPage.addState) { edit { $0.append(StageRule(state: "", stage: 1)) } }.buttonStyle(PlainButton())
                Button(SettingsPage.saveRules) {
                    guard let action = page.saveRules(shown) else { return }
                    Task { if await store.act(action, done: SettingsPage.rulesSaved) { rules = nil } }
                }
                .buttonStyle(PrimaryButton())
                if page.ownRules, let usual = page.usualRules() {
                    Button(SettingsPage.usualRules) { Task { if await store.act(usual, done: SettingsPage.usualBack) { rules = nil } } }.buttonStyle(PlainButton())
                }
            }
        }
    }

    private func edit(_ change: (inout [StageRule]) -> Void) {
        var r = shown
        change(&r)
        rules = r
    }
}

private struct ErrorsPart: View {
    @Environment(Store.self) private var store
    var page: SettingsPage

    var body: some View {
        Text(SettingsPage.errorsLead).font(Type.small).foregroundStyle(Palette.soft)
        if page.sources.isEmpty {
            EmptyLine(SettingsPage.noSource)
        }
        ForEach(page.sources) { src in
            RowCard {
                HStack(alignment: .firstTextBaseline) {
                    Text(src.name).font(Type.title).frame(maxWidth: .infinity, alignment: .leading)
                    Button(SettingsPage.remove) { Task { await store.act(src.remove, done: SettingsPage.removed) } }.buttonStyle(PlainButton())
                }
                if !src.filter.isEmpty {
                    (Text(SettingsPage.filterShown) + Text(src.filter).font(.system(.footnote, design: .monospaced))).font(Type.small).foregroundStyle(Palette.soft)
                }
                if let connector = src.connector { Text(connector).font(Type.small).foregroundStyle(Palette.soft) }
                if !src.help.isEmpty { Fold(SettingsPage.howToConnect) { HelpSteps(steps: src.help) } }
            }
        }
        if let warning = page.errorsWarning { Text(warning).font(Type.small).foregroundStyle(Palette.warn) }
        if page.canAdd {
            Fold(SettingsPage.addSource, open: page.addOpen) { AddSource(page: page) }
        }
    }
}

/// The form for one more source of errors.
private struct AddSource: View {
    @Environment(Store.self) private var store
    var page: SettingsPage
    @State private var kindID: String?
    @State private var place = ""
    @State private var filter = ""
    @State private var about = ""
    @State private var connector = ""
    @State private var busy = false

    var body: some View {
        let kind = page.kinds.first { $0.id == kindID } ?? page.kinds.first
        if let kind {
            VStack(alignment: .leading, spacing: 10) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(SettingsPage.kindLabel).font(Type.small).foregroundStyle(Palette.soft)
                    ChoiceMenu(label: "Kind of source", choices: page.kindChoices, chosen: kind.id) { kindID = $0 }
                }
                if !kind.place.isEmpty {
                    FormField(label: kind.place, placeholder: "", text: Binding { place } set: { place = String($0.prefix(120)) })
                    if !kind.placeHint.isEmpty { Text(kind.placeHint).font(Type.small).foregroundStyle(Palette.soft) }
                }
                if kind.filter {
                    FormField(label: SettingsPage.filterLabel, placeholder: SettingsPage.filterPlaceholder, text: Binding { filter } set: { filter = String($0.prefix(500)) })
                    Text(SettingsPage.filterNote).font(Type.small).foregroundStyle(Palette.soft)
                }
                if kind.id == "other" {
                    FormField(label: SettingsPage.whichSource, placeholder: "", text: Binding { about } set: { about = String($0.prefix(200)) })
                    Text(SettingsPage.whichSourceNote).font(Type.small).foregroundStyle(Palette.soft)
                }
                FormField(label: SettingsPage.connectorLabel, placeholder: "", text: Binding { connector } set: { connector = String($0.prefix(80)) })
                Text(SettingsPage.sourceConnectorNote).font(Type.small).foregroundStyle(Palette.soft)
                HelpSteps(steps: kind.help)
                Button(SettingsPage.addThis) {
                    guard let action = page.add(kind: kind.id, place: place, filter: filter, about: about, connector: connector) else { return }
                    busy = true
                    Task {
                        if await store.act(action, done: SettingsPage.added) { place = ""; filter = ""; about = ""; connector = "" }
                        busy = false
                    }
                }
                .buttonStyle(PrimaryButton()).disabled(busy)
            }
        }
    }
}

private struct NightPart: View {
    @Environment(Store.self) private var store
    var page: SettingsPage

    var body: some View {
        toggle(SettingsPage.overnightTitle, SettingsPage.overnightNote, on: page.overnight) { page.night(overnight: $0) }
        toggle(SettingsPage.syncTitle, SettingsPage.syncNote, on: page.trackerSync) { page.night(trackerSync: $0) }
        Setting(title: SettingsPage.quietTitle, text: SettingsPage.quietNote) {
            HStack(spacing: 8) {
                time("Quiet hours start", page.quietFrom) { page.quiet(from: $0) }
                Text(SettingsPage.quietTo).font(Type.body).foregroundStyle(Palette.soft)
                time("Quiet hours end", page.quietTo) { page.quiet(to: $0) }
            }
        }
    }

    private func toggle(_ title: String, _ text: String, on: Bool, _ make: @escaping (Bool) -> Action) -> some View {
        RowCard {
            Toggle(isOn: Binding { on } set: { v in Task { await store.act(make(v), done: SettingsPage.saved) } }) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(title).font(Type.title)
                    Text(text).font(Type.small).foregroundStyle(Palette.soft)
                }
            }
            .tint(Palette.clay)
        }
    }

    /// "22:00" as a time of day that can be picked, sent as "HH:mm".
    private func time(_ label: String, _ value: String, _ make: @escaping (String) -> Action) -> some View {
        DatePicker(label, selection: Binding { Self.date(value) } set: { d in
            let c = Calendar.current.dateComponents([.hour, .minute], from: d)
            let text = String(format: "%02d:%02d", c.hour ?? 0, c.minute ?? 0)
            if text != value { Task { await store.act(make(text), done: SettingsPage.saved) } }
        }, displayedComponents: .hourAndMinute)
        .labelsHidden()
        .accessibilityLabel(label)
    }

    private static func date(_ text: String) -> Date {
        let parts = text.split(separator: ":").compactMap { Int($0) }
        var c = Calendar.current.dateComponents([.year, .month, .day], from: Date(timeIntervalSince1970: 0))
        c.hour = parts.first ?? 0
        c.minute = parts.count > 1 ? parts[1] : 0
        return Calendar.current.date(from: c) ?? Date(timeIntervalSince1970: 0)
    }
}
