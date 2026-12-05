// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The System page: what is connected, the server, what runs on a schedule,
// the settings, and what this phone itself remembers. The words come from
// SystemPage; this draws them.

import SwiftUI

struct SystemScreen: View {
    @Environment(Store.self) private var store

    var body: some View {
        let page = store.system
        ScrollViewReader { proxy in
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                Text("System").font(Type.heading).accessibilityAddTraits(.isHeader).padding(.bottom, 4)
                if let change = page.change {
                    NavigationLink(value: change.to) {
                        RowCard {
                            HStack {
                                VStack(alignment: .leading, spacing: 4) {
                                    Text(change.label).font(Type.title)
                                    Text("Say what should look or work differently.").font(Type.small).foregroundStyle(Palette.soft).multilineTextAlignment(.leading)
                                }
                                Spacer(minLength: 8)
                                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Palette.soft).accessibilityHidden(true)
                            }
                        }
                    }
                    .buttonStyle(.plain)
                }
                if page.own { own(page) } else { test(page) }

                SectionTitle("Theme")
                Segments(label: "Theme", options: SystemPage.themes.map { ($0.0, $0.1) },
                         chosen: Binding(get: { page.theme }, set: { send(Action(type: "settings.update", settings: .init(theme: $0))) }))

                SectionTitle("This phone").id("phone")
                RowCard {
                    Text("This phone reads \(store.address?.shown ?? "").").font(Type.body)
                    Text("Only the address is kept on the phone.").font(Type.small).foregroundStyle(Palette.soft)
                    Flow {
                        Button("Change the address") { store.forget() }.buttonStyle(PlainButton())
                        if page.own {
                            Button("Sign out") { Task { await store.signOut() } }.buttonStyle(PlainButton())
                            Button("Look at the test data") { Task { _ = await store.switchData(to: "demo") } }.buttonStyle(PlainButton())
                        }
                    }
                    .padding(.top, 4)
                }
            }
            .padding(.horizontal, 16).padding(.top, 16).padding(.bottom, 32)
            .frame(maxWidth: 720, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .scrollDismissesKeyboard(.interactively)
        .refreshable { await store.refresh() }
        // a part can be named at the start (-systemPart Schedule): the page opens at it, which is how its pictures are taken
        .task(id: store.loaded) {
            guard store.loaded, let part = UserDefaults.standard.string(forKey: "systemPart") else { return }
            try? await Task.sleep(for: .milliseconds(300))
            proxy.scrollTo(part, anchor: .top)
        }
        }
    }

    // MARK: with the test data

    @ViewBuilder
    private func test(_ page: SystemPage) -> some View {
        SectionTitle("Integrations")
        if page.allConnected {
            Fold("Everything is connected") { ForEach(page.accesses) { AccessRowView(row: $0) } }
        } else {
            ForEach(page.accesses) { AccessRowView(row: $0) }
        }

        SectionTitle("Server")
        facts(page.server)
        if let cleanup = page.cleanup {
            RowCard {
                Text("Conversation cleanup").font(Type.title)
                Text(cleanup.text).font(Type.small).foregroundStyle(Palette.soft)
                Button(cleanup.label) { send(Action(type: "cleanup.run")) }.buttonStyle(PlainButton()).disabled(cleanup.running).padding(.top, 4)
            }
        }

        SectionTitle("Schedule").id("Schedule")
        ForEach(page.schedule) { SwitchRow(row: $0) }

        SectionTitle("Settings")
        if let style = page.answerStyle { AnswerStyleRow(saved: style) }

        SectionTitle("Your own data")
        OwnDataRow(data: page.ownData)
    }

    // MARK: with the owner's own data

    @ViewBuilder
    private func own(_ page: SystemPage) -> some View {
        HStack(alignment: .firstTextBaseline) {
            SectionTitle("Agent")
            Spacer()
            Button("Check again") { send(Action(type: "integration.check"), done: "Checked") }.font(Type.small).tint(Palette.accent)
                .frame(minHeight: 36)
        }
        ForEach(page.agents) { agent in
            RowCard {
                HStack(alignment: .firstTextBaseline) {
                    Text(agent.name).font(Type.title)
                    Spacer(minLength: 8)
                    if !agent.chip.isEmpty { Pill(text: agent.chip) }
                }
                Text(agent.text).font(Type.small).foregroundStyle(Palette.soft)
                if let button = agent.button, case .send(let action) = button.does {
                    Button(button.label) { send(action, done: button.done) }.buttonStyle(PlainButton()).padding(.top, 4)
                }
            }
        }

        SectionTitle("Code hosts")
        ForEach(page.accesses) { AccessRowView(row: $0) }
        Text("A token is entered or changed in the browser, on the computer.").font(Type.small).foregroundStyle(Palette.soft)

        SectionTitle(page.insideTitle)
        Text(page.inside).font(Type.body)

        if let style = page.answerStyle {
            SectionTitle("The assistant")
            AnswerStyleRow(saved: style)
            if !page.models.isEmpty {
                RowCard {
                    Text("Which model does what").font(Type.title)
                    Text("The strongest model thinks, the balanced one builds, the small one does the simple work. What you pick next to a message wins.")
                        .font(Type.small).foregroundStyle(Palette.soft)
                    ForEach(page.models, id: \.self) { Text("• " + $0).font(Type.small) }
                }
            }
            if let shorter = page.shorter { SwitchRow(row: shorter) }
        }

        if let reads = page.reads {
            SectionTitle("What the app reads")
            RowCard {
                Text("Tasks come from").font(Type.title)
                Text("Without a tracker, tasks are not read.").font(Type.small).foregroundStyle(Palette.soft)
                Segments(label: "Tasks come from", options: SystemPage.trackers.map { ($0.0, $0.1) },
                         chosen: Binding(get: { reads.tracker }, set: { send(Action(type: "settings.update", settings: .init(tracker: $0))) }))
                    .padding(.top, 4)
            }
            ErrorsFromRow(saved: reads.errorsFrom)
        }

        SectionTitle("Server")
        facts(page.server)
    }

    private func facts(_ facts: [SystemPage.Fact]) -> some View {
        ForEach(facts) { fact in
            RowCard {
                Text(fact.title).font(Type.title).foregroundStyle(fact.wrong ? Palette.warn : Palette.ink)
                if !fact.text.isEmpty { Text(fact.text).font(Type.small).foregroundStyle(Palette.soft) }
            }
        }
    }

    private func send(_ action: Action, done: String? = nil) {
        Task { await store.act(action, done: done) }
    }
}

/// An account the work runs on: green when it works, amber when it is about to end, red when it does not work.
private struct AccessRowView: View {
    @Environment(Store.self) private var store
    var row: SystemPage.AccessRow

    var body: some View {
        RowCard {
            Text(row.name).font(Type.title)
            (Text("● ").foregroundStyle(colour) + Text(row.state).fontWeight(.semibold).foregroundStyle(colour)
                + Text(row.text.isEmpty ? "" : " · " + row.text).foregroundStyle(Palette.soft))
                .font(Type.small)
            if let button = row.button, case .send(let action) = button.does {
                Button(button.label) { Task { await store.act(action, done: button.done) } }.buttonStyle(PrimaryButton()).padding(.top, 4)
            }
        }
    }

    private var colour: Color {
        switch row.kind {
        case "ok": Palette.good
        case "expiring": Palette.waiting
        default: Palette.warn
        }
    }
}

private struct SwitchRow: View {
    @Environment(Store.self) private var store
    var row: SystemPage.Switch

    var body: some View {
        RowCard {
            Toggle(isOn: Binding(get: { row.on }, set: { _ in Task { await store.act(row.press) } })) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(row.title).font(Type.title)
                    Text(row.text).font(Type.small).foregroundStyle(Palette.soft)
                }
            }
            .tint(Palette.good)
        }
    }
}

/// How the assistant should talk to the owner, in the owner's own words; it goes along with every request.
private struct AnswerStyleRow: View {
    @Environment(Store.self) private var store
    var saved: String
    @State private var typed: String?

    var body: some View {
        RowCard {
            Text("How the assistant answers").font(Type.title)
            if let typed {
                InputBox(placeholder: SystemPage.stylePlaceholder, text: Binding(get: { typed }, set: { self.typed = String($0.prefix(2000)) })).padding(.top, 4)
                Flow {
                    Button("Save") {
                        Task { if await store.act(Action(type: "settings.update", settings: .init(answerStyle: typed.trimmed)), done: "Saved") { self.typed = nil } }
                    }
                    .buttonStyle(PrimaryButton()).disabled(typed.trimmed == saved)
                    Button("Discard") { self.typed = nil }.buttonStyle(PlainButton())
                }
            } else {
                Text(saved.trimmed.isEmpty ? "Nothing in your own words yet" : "In your words: “\(saved.trimmed)”").font(Type.small).foregroundStyle(Palette.soft).lineLimit(3)
                Button("Change") { typed = saved }.buttonStyle(PlainButton()).padding(.top, 4)
            }
        }
    }
}

private struct ErrorsFromRow: View {
    @Environment(Store.self) private var store
    var saved: String
    @State private var typed: String?

    var body: some View {
        RowCard {
            Text("Errors are read from").font(Type.title)
            Text("Name the place, such as the alerts channel of your team chat. Leave it empty and errors are not read.").font(Type.small).foregroundStyle(Palette.soft)
            TextField("The alerts channel", text: Binding(get: { typed ?? saved }, set: { typed = String($0.prefix(120)) }))
                .font(.system(.body)).padding(.horizontal, 12).frame(minHeight: 44)
                .background(Palette.surface, in: RoundedRectangle(cornerRadius: 10))
                .overlay(RoundedRectangle(cornerRadius: 10).stroke(Palette.lineStrong))
                .padding(.top, 4)
            Button("Save") {
                Task { if await store.act(Action(type: "settings.update", settings: .init(errorsFrom: (typed ?? saved).trimmed)), done: "Saved") { typed = nil } }
            }
            .buttonStyle(PlainButton()).disabled((typed ?? saved).trimmed == saved)
        }
    }
}

/// The way from the test data to the owner's own, where the phone can take it.
private struct OwnDataRow: View {
    @Environment(Store.self) private var store
    var data: SystemPage.OwnData
    @State private var passphrase = ""
    @State private var problem: String?
    @State private var busy = false

    var body: some View {
        RowCard {
            Text(data.text).font(Type.body)
            if !data.button.isEmpty {
                if data.needsPassphrase {
                    SecureField("Passphrase", text: $passphrase)
                        .textContentType(.password)
                        .font(.system(.body)).padding(.horizontal, 12).frame(minHeight: 44)
                        .background(Palette.surface, in: RoundedRectangle(cornerRadius: 10))
                        .overlay(RoundedRectangle(cornerRadius: 10).stroke(Palette.lineStrong))
                        .padding(.top, 4)
                }
                if let problem { Text(problem).font(Type.small).foregroundStyle(Palette.warn) }
                Flow {
                    Button(busy ? "One moment…" : data.button) {
                        busy = true
                        Task {
                            problem = await store.switchData(to: "real", passphrase: data.needsPassphrase ? passphrase : nil)
                            passphrase = ""
                            busy = false
                        }
                    }
                    .buttonStyle(PrimaryButton()).disabled(busy || data.needsPassphrase && passphrase.isEmpty)
                    if data.canSignOut { Button("Sign out") { Task { await store.signOut() } }.buttonStyle(PlainButton()) }
                }
                .padding(.top, 4)
            }
        }
    }
}

/// The conversation about changing the app itself.
struct AppChatScreen: View {
    @Environment(Store.self) private var store

    var body: some View {
        ChatScroll(scope: "app", placeholder: SystemPage.changePlaceholder, make: { Action(type: "ask", text: $0, scope: "app", page: "System") }) {
            Text("Change this app").font(Type.heading).accessibilityAddTraits(.isHeader)
            if store.chat("app").empty { Text(SystemPage.changeWelcome).font(Type.body).foregroundStyle(Palette.soft) }
        }
        .navigationTitle("System")
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Palette.paper, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
    }
}
