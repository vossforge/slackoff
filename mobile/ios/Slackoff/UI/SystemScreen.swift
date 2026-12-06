// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The System page: what is connected, the server, what runs on a schedule,
// the settings, and what this phone itself remembers. The words come from
// SystemPage; this draws them.

import SwiftUI

struct SystemScreen: View {
    @Environment(Store.self) private var store
    @AppStorage(KnowledgeBox.key) private var knowledgeOpen = false
    /// What works, and the agent's connectors, when they are one quiet line: a link to the part opens it.
    @State private var capsOpen = UserDefaults.standard.string(forKey: "systemPart") == ActLine.status
    @State private var plugsOpen = UserDefaults.standard.string(forKey: "systemPart") == "connectors"

    var body: some View {
        let page = store.system
        ScrollViewReader { proxy in
        ScrollView {
            VStack(alignment: .leading, spacing: 8) {
                PageHeading("System", ask: "system").padding(.bottom, 4)
                if let change = page.change {
                    NavigationLink(value: change.to) {
                        RowCard {
                            HStack {
                                VStack(alignment: .leading, spacing: 4) {
                                    Text(change.label).font(Type.title)
                                    Text("Say what should look or work differently.").font(Type.small).foregroundStyle(Palette.soft).multilineTextAlignment(.leading)
                                }
                                Spacer(minLength: 8)
                                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Palette.clay).accessibilityHidden(true)
                            }
                        }
                    }
                    .buttonStyle(.plain)
                }
                if page.own { own(page) } else { test(page) }

                SectionTitle("Theme")
                Segments(label: "Theme", options: SystemPage.themes.map { ($0.0, $0.1) },
                         chosen: Binding(get: { page.theme }, set: { send(Action(type: "settings.update", settings: .init(theme: $0))) }))

                SectionTitle("Team").id("Team") // -systemPart Team
                TeamSettingsPart()

                SectionTitle("This phone").id("phone")
                RowCard {
                    Text("This phone reads \(store.address?.shown ?? "").").font(Type.body)
                    Text(store.unlockWith.map { "Only the address, the length of the answers and, behind \($0), the passphrase are kept on the phone. Sign out deletes the passphrase." }
                         ?? "Only the address and the length of the answers are kept on the phone.").font(Type.small).foregroundStyle(Palette.soft)
                    if store.notify { Text(NotifyWords.kept).font(Type.small).foregroundStyle(Palette.soft) }
                    Flow {
                        Button("Change the address") { store.forget() }.buttonStyle(PlainButton())
                        if page.own {
                            Button("Sign out") { Task { await store.signOut() } }.buttonStyle(PlainButton())
                            Button("Look at the test data") { Task { _ = await store.switchData(to: "demo") } }.buttonStyle(PlainButton())
                        }
                        if store.unlockWith != nil {
                            Button("Forget the passphrase") { store.forgetPassphrase() }.buttonStyle(PlainButton())
                        }
                    }
                    .padding(.top, 4)
                }
                NotifyRow()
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
        // another page sent the owner here, to one part
        .task(id: store.systemAt) {
            guard let part = store.systemAt else { return }
            if part == ActLine.status { capsOpen = true }
            if part == "connectors" { plugsOpen = true }
            try? await Task.sleep(for: .milliseconds(150))
            withAnimation { proxy.scrollTo(part, anchor: .top) }
            store.systemAt = nil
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

        SectionTitle("Settings").id("Answers")
        if let answers = page.answers { AnswersView(box: answers, saved: page.answerStyle ?? "") }
        MyRulesView(rules: page.myRules)
        parts(page) // as on the web: what the assistant knows comes after how it answers

        SectionTitle("Your own data").id("Your own data")
        OwnDataRow(data: page.ownData)
    }

    // MARK: with the owner's own data

    @ViewBuilder
    private func own(_ page: SystemPage) -> some View {
        // what works and what does not; Home says one line at most. When nothing needs the owner it is one quiet line.
        if !page.works.isEmpty || !page.notSetUp.isEmpty {
            SectionTitle(ActLine.status).id(ActLine.status)
            if page.allWork {
                Fold(SystemPage.allWorkLine, detail: "", open: $capsOpen) {
                    ForEach(page.working) { CapRowView(row: $0) }
                    ForEach(page.offered) { CapRowView(row: $0) }
                    notSetUp(page)
                }
            } else {
                ForEach(page.todo + page.offered) { CapRowView(row: $0) }
                if !page.working.isEmpty {
                    Fold("Works · \(page.working.count)", detail: "", open: $capsOpen) { ForEach(page.working) { CapRowView(row: $0) } }
                }
                notSetUp(page)
            }
        }

        HStack(alignment: .firstTextBaseline) {
            SectionTitle("Agent")
            Spacer()
            Button("Check again") { send(Action(type: "integration.check"), done: "Checked") }.font(Type.small).tint(Palette.accent)
                .frame(minHeight: 44)
        }
        .id("Agent")
        ForEach(page.agents) { agent in
            RowCard {
                HStack(alignment: .firstTextBaseline) {
                    Text(agent.name).font(Type.title)
                    Spacer(minLength: 8)
                    if !agent.chip.isEmpty { Pill(text: agent.chip) }
                }
                Text(agent.text).font(Type.small).foregroundStyle(Palette.soft)
                if let plan = agent.plan {
                    Text("! " + plan.text).font(Type.small).foregroundStyle(Palette.warn)
                    if let url = URL(string: plan.link), !plan.link.isEmpty { Link(destination: url) { Text(plan.label).font(Type.small) } }
                }
                if let button = agent.button, case .send(let action) = button.does {
                    Button(button.label) { send(action, done: button.done) }.buttonStyle(PlainButton()).padding(.top, 4)
                }
            }
        }

        SectionTitle(CodeHost.title).id("Code hosts")
        ForEach(page.codeHosts) { CodeHostView(host: $0) }

        SectionTitle(page.insideTitle).id("connectors")
        // every connector working is one quiet line; one that does not work is shown alone, the others folded
        if let plugs = page.plugs, plugs.fine {
            Fold(plugs.line, detail: "", open: $plugsOpen) {
                ForEach(plugs.working) { PlugRowView(row: $0) }
                Text(page.inside).font(Type.body)
            }
        } else {
            if let plugs = page.plugs {
                if !plugs.note.isEmpty { Text(plugs.note).font(Type.small).foregroundStyle(Palette.warn) }
                ForEach(plugs.broken) { PlugRowView(row: $0) }
                if !plugs.working.isEmpty {
                    Fold(plugs.line, detail: "", open: $plugsOpen) { ForEach(plugs.working) { PlugRowView(row: $0) } }
                }
            }
            Text(page.inside).font(Type.body)
        }

        if let answers = page.answers {
            SectionTitle("The assistant").id("Answers")
            AnswersView(box: answers, saved: page.answerStyle ?? "")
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
        MyRulesView(rules: page.myRules)

        parts(page)

        if let lead = page.readsLead {
            SectionTitle(SystemPage.readsTitle)
            RowCard {
                Text(SystemPage.readsText).font(Type.body)
                NavigationLink(value: lead.to) { Text(lead.label) }.buttonStyle(PlainButton()).padding(.top, 4)
            }
        }

        SectionTitle("Server")
        facts(page.server)
    }

    /// What is not set up, folded.
    @ViewBuilder
    private func notSetUp(_ page: SystemPage) -> some View {
        if !page.notSetUp.isEmpty {
            Fold("Not set up · \(page.notSetUp.count)") { ForEach(page.notSetUp) { CapRowView(row: $0) } }
        }
    }

    /// What the assistant knows and learned, where there is any.
    @ViewBuilder
    private func parts(_ page: SystemPage) -> some View {
        if let knowledge = page.knowledge {
            // one closed line until opened; this phone remembers it, and a problem or a link to it opens it
            let named = UserDefaults.standard.string(forKey: "systemPart") == "Knowledge"
            Fold(KnowledgeBox.title, detail: knowledge.files,
                 open: Binding(get: { knowledgeOpen || knowledge.opensByItself || named }, set: { knowledgeOpen = $0 })) {
                KnowledgeView(box: knowledge)
            }
            .id("Knowledge").padding(.top, 16)
        }
        if let learned = page.learned {
            SectionTitle(LearnedBox.title).id("Learned")
            LearnedView(box: learned)
        }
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

/// One part of the app: its name and state, why on request, and the press or the way that mends it.
/// One connector of the agent: its name, and its state when it does not work.
private struct PlugRowView: View {
    var row: SystemPage.PlugsBox.PlugRow

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(row.name).font(Type.body).frame(maxWidth: .infinity, alignment: .leading)
            if row.word == "Connected" {
                Text("✓").font(Type.small).foregroundStyle(Palette.good).accessibilityLabel(row.word)
            } else {
                Text(row.word).font(Type.small).foregroundStyle(Palette.warn)
            }
        }
    }
}

private struct CapRowView: View {
    @Environment(Store.self) private var store
    @Environment(\.ways) private var ways
    var row: SystemPage.CapRow

    var body: some View {
        RowCard {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(row.name).font(Type.title).frame(maxWidth: .infinity, alignment: .leading)
                switch row.look {
                case "ready": Text("✓").font(Type.small).foregroundStyle(Palette.good).accessibilityLabel(row.mark)
                case "needs": (Text("● ").foregroundStyle(Palette.waiting) + Text(row.mark).fontWeight(.semibold)).font(Type.small)
                default: EmptyView()
                }
            }
            if !row.text.isEmpty { Text(row.text).font(Type.small).foregroundStyle(Palette.soft) }
            if row.look != "ready" && row.look != "needs" { Text(row.mark).font(Type.small).foregroundStyle(Palette.soft).accessibilityLabel(row.mark) }
            if !row.detail.isEmpty { Fold("Why") { Text(row.detail).font(Type.small).foregroundStyle(Palette.soft) } }
            if let button = row.button {
                ActButton(button: button).padding(.top, 4).accessibilityLabel(button.label + ": " + row.name)
            } else if let fix = row.fix {
                Button(fix.label) {
                    if let part = fix.part { ways.system(part) } else { ways.go(.settings) }
                }
                .buttonStyle(PlainButton()).padding(.top, 4)
                .accessibilityLabel(fix.label + ": " + row.name)
            }
        }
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
            .tint(Palette.clay)
        }
    }
}

/// The switch for notifications: a choice of this phone, not of the server.
private struct NotifyRow: View {
    @Environment(Store.self) private var store
    @State private var busy = false

    var body: some View {
        RowCard {
            Toggle(isOn: Binding(get: { store.notify }, set: { on in
                busy = true
                Task { await store.setNotifications(on: on); busy = false }
            })) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(NotifyWords.title).font(Type.title)
                    Text(NotifyWords.note).font(Type.small).foregroundStyle(Palette.soft)
                }
            }
            .tint(Palette.clay)
            .disabled(busy)
            if let problem = store.notifyProblem { Text(problem).font(Type.small).foregroundStyle(Palette.warn) }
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
                        .fieldFrame()
                        .padding(.top, 4)
                }
                if data.needsPassphrase, let way = store.keepWith { KeepToggle(way: way) }
                if let problem { Text(problem).font(Type.small).foregroundStyle(Palette.warn) }
                Flow {
                    if data.needsPassphrase, let way = store.unlockWith {
                        Button(busy ? "One moment…" : "Unlock with " + way) {
                            busy = true
                            Task {
                                problem = await store.switchData(to: "real", unlocking: true)
                                busy = false
                            }
                        }
                        .buttonStyle(PrimaryButton()).disabled(busy)
                    }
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
