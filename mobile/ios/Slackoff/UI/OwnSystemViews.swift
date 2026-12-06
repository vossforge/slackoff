// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The parts of the System page that belong to one's own data: the code hosts,
// what the assistant knows and learned, and how it answers. The words come
// from SystemParts; this draws them.

import SwiftUI
import UniformTypeIdentifiers

/// A button that sends what it says, asking first where it must.
struct ActButton: View {
    @Environment(Store.self) private var store
    var button: CardButton
    var disabled = false
    @State private var asked: Asked?
    @State private var busy = false

    var body: some View {
        Group {
            if button.primary {
                Button(button.label, action: press).buttonStyle(PrimaryButton())
            } else {
                Button(button.label, action: press).buttonStyle(PlainButton())
            }
        }
        .disabled(disabled || busy)
        .sheet(item: $asked) { ConfirmSheet(asked: $0) }
    }

    private func press() {
        guard case .send(let action) = button.does else { return }
        if let confirm = button.confirm {
            asked = Asked(confirm: confirm) { [store] in await store.act(action, done: button.done) }
        } else {
            busy = true
            Task {
                await store.act(action, done: button.done)
                busy = false
            }
        }
    }
}

/// The text field of a form on the System page.
struct FormField: View {
    var label: String
    var placeholder: String
    @Binding var text: String
    var secret = false

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if !label.isEmpty { Text(label).font(Type.small).foregroundStyle(Palette.soft) }
            Group {
                if secret {
                    SecureField(placeholder, text: $text)
                } else {
                    TextField(placeholder, text: $text)
                }
            }
            .textInputAutocapitalization(.never).autocorrectionDisabled()
            .font(.system(.body)).padding(.horizontal, 12).frame(minHeight: 44)
            .fieldFrame()
            .accessibilityLabel(label.isEmpty ? placeholder : label)
        }
    }
}

/// One code host: its state, the form for a token, and the way to disconnect it.
struct CodeHostView: View {
    @Environment(Store.self) private var store
    var host: CodeHost
    @State private var open = false
    @State private var token = ""
    @State private var address: String?
    @State private var asked: Asked?
    @State private var busy = false

    var body: some View {
        RowCard {
            Text(host.name).font(Type.title)
            Text(host.text).font(Type.small).foregroundStyle(host.warn ? Palette.warn : Palette.soft)
            if host.asking || open {
                form
            } else {
                Flow {
                    Button(host.openLabel) { open = true }.buttonStyle(PlainButton())
                    if host.connected {
                        Button(CodeHost.disconnectLabel) {
                            asked = Asked(confirm: host.disconnect) { [store, host] in await store.act(host.disconnectAction, done: host.disconnectDone) }
                        }
                        .buttonStyle(PlainButton())
                    }
                }
                .padding(.top, 4)
            }
        }
        .sheet(item: $asked) { ConfirmSheet(asked: $0) }
    }

    private var typedAddress: String { address ?? host.address }

    @ViewBuilder private var form: some View {
        if host.asksAddress {
            FormField(label: CodeHost.addressLabel, placeholder: CodeHost.addressPlaceholder,
                      text: Binding { typedAddress } set: { address = String($0.prefix(200)) })
                .padding(.top, 4)
        }
        FormField(label: "", placeholder: host.tokenPlaceholder, text: $token, secret: true)
            .textContentType(.password)
            .padding(.top, 4)
        Button(busy ? "One moment…" : host.connectLabel) {
            guard let action = host.connect(secret: token, address: typedAddress) else { return }
            token = "" // sent once, then forgotten here whatever the answer is
            busy = true
            Task {
                if await store.act(action, done: host.connectDone) {
                    address = nil
                    open = false
                }
                busy = false
            }
        }
        .buttonStyle(PrimaryButton()).disabled(busy || token.trimmed.isEmpty)
        how
        ForEach(host.more, id: \.title) { more in
            Fold(more.title) { Text(more.text).font(Type.small).foregroundStyle(Palette.soft) }
        }
    }

    @ViewBuilder private var how: some View {
        let link = host.id == "gitlab" ? CodeHost.gitlabTokens(typedAddress) : host.howLink
        VStack(alignment: .leading, spacing: 4) {
            Text(host.how).font(Type.small).foregroundStyle(Palette.soft)
            if let link, let url = URL(string: link) {
                Link(host.howLinkLabel, destination: url).font(Type.small).tint(Palette.accent)
            }
            Text(CodeHost.kept.trimmed).font(Type.small).foregroundStyle(Palette.soft)
        }
        .padding(.top, 4)
    }
}

/// What the owner gave the assistant to know: the archives, the reading and its summary.
struct KnowledgeView: View {
    @Environment(Store.self) private var store
    var box: KnowledgeBox
    @State private var choosing = false
    @State private var unpacking = false

    var body: some View {
        RowCard {
            if box.archives.isEmpty && box.folder == nil { EmptyLine(box.files) }
            if let f = box.folder {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(f.path).font(Type.title).textSelection(.enabled)
                        Text(f.text).font(Type.small).foregroundStyle(Palette.soft)
                        if let main = f.main { Text(main).font(Type.small).foregroundStyle(Palette.soft) }
                        if let syncing = f.syncing { Text(syncing).font(Type.small).foregroundStyle(Palette.soft) }
                        if let problem = f.problem { Text(problem).font(Type.small).foregroundStyle(Palette.warn) }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    if let disconnect = f.disconnect { ActButton(button: disconnect) }
                }
                .padding(.top, 6)
                if let sync = f.sync { ActButton(button: sync).padding(.top, 4) }
            }
            ForEach(box.archives) { a in
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(a.name).font(Type.title)
                        Text(a.text).font(Type.small).foregroundStyle(Palette.soft)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    ActButton(button: a.remove)
                }
                .padding(.top, 6)
            }
            Flow {
                Button(unpacking ? KnowledgeBox.unpacking : KnowledgeBox.choose) { choosing = true }
                    .buttonStyle(ChoiceStyle(primary: box.chooseFirst)).disabled(unpacking)
                if let read = box.read { ActButton(button: read) }
                if box.reading != nil {
                    Button(KnowledgeBox.stop) { Task { await store.act(Action(type: "assistant.stop", id: "knowledge")) } }.buttonStyle(PlainButton())
                }
            }
            .padding(.top, box.archives.isEmpty ? 8 : 24)
            if let reading = box.reading { Text(reading).font(Type.small).foregroundStyle(Palette.soft) }
            if let problem = box.problem { Text(problem).font(Type.small).foregroundStyle(Palette.warn) }
            if let summary = box.summary {
                VStack(alignment: .leading, spacing: 4) {
                    Text(KnowledgeBox.summaryTitle).font(Type.title)
                    Text(summary.marked).font(Type.body).textSelection(.enabled)
                    Text(box.summaryNote).font(Type.small).foregroundStyle(Palette.soft)
                    if let stale = box.stale { Text(stale).font(Type.small).foregroundStyle(Palette.warn) }
                }
                .padding(.top, 8)
            }
        }
        .fileImporter(isPresented: $choosing, allowedContentTypes: [.zip, .text, .plainText] + Attaching.sheetTypes + [.data]) { result in
            guard case .success(let url) = result else { return }
            take(url)
        }
    }

    private func take(_ url: URL) {
        let open = url.startAccessingSecurityScopedResource()
        defer { if open { url.stopAccessingSecurityScopedResource() } }
        let name = url.lastPathComponent
        if box.pretend {
            // with the test data only the name and size are told
            let bytes = (try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0
            Task { await store.act(KnowledgeBox.trying(name: name, bytes: bytes), done: KnowledgeBox.pretendDone) }
            return
        }
        guard let data = try? Data(contentsOf: url) else { return }
        unpacking = true
        Task {
            await store.giveFile(data, name: name)
            unpacking = false
        }
    }
}

/// A button filled when it is the one the page expects.
private struct ChoiceStyle: ButtonStyle {
    var primary: Bool

    @ViewBuilder func makeBody(configuration: Configuration) -> some View {
        if primary { PrimaryButton().makeBody(configuration: configuration) } else { PlainButton().makeBody(configuration: configuration) }
    }
}

/// What the assistant learned from the repositories: the study and its notes, which the owner can correct.
struct LearnedView: View {
    @Environment(Store.self) private var store
    var box: LearnedBox

    var body: some View {
        RowCard {
            if let missing = box.missing { Text("▲ " + missing).font(Type.body).foregroundStyle(Palette.warn) }
            Text(box.lead).font(Type.body)
            if let studying = box.studying {
                Text(studying).font(Type.small).foregroundStyle(Palette.soft)
                Button(LearnedBox.stop) { Task { await store.act(Action(type: "assistant.stop", id: "learning")) } }.buttonStyle(PlainButton())
            }
            if let study = box.study { ActButton(button: study).padding(.top, 4) }
        }
        ForEach(box.notes) { LearnedNoteView(note: $0) }
    }
}

private struct LearnedNoteView: View {
    @Environment(Store.self) private var store
    var note: LearnedBox.NoteRow
    @State private var typed: String?

    var body: some View {
        RowCard {
            HStack(alignment: .firstTextBaseline) {
                Text(note.name).font(Type.title)
                Spacer(minLength: 8)
                Text(note.when).font(Type.small).foregroundStyle(Palette.soft)
            }
            if let problem = note.problem { Text(problem).font(Type.small).foregroundStyle(Palette.warn) }
            if let missing = note.missing { Text(missing).font(Type.small).foregroundStyle(Palette.soft) }
            if let typed {
                InputBox(placeholder: note.name, text: Binding { typed } set: { self.typed = $0 })
                Text(LearnedBox.emptyNote).font(Type.small).foregroundStyle(Palette.soft)
                Flow {
                    Button(LearnedBox.save) {
                        Task { if await store.act(note.save(typed), done: LearnedBox.saved) { self.typed = nil } }
                    }
                    .buttonStyle(PrimaryButton())
                    Button(LearnedBox.cancel) { self.typed = nil }.buttonStyle(PlainButton())
                }
            } else {
                if let empty = note.empty {
                    Text(empty).font(Type.small).foregroundStyle(Palette.soft)
                } else {
                    Text(note.text.marked).font(Type.body).textSelection(.enabled)
                }
                Flow {
                    Button(note.editLabel) { typed = note.text }.buttonStyle(PlainButton())
                    if let again = note.again { ActButton(button: again) }
                }
                .padding(.top, 4)
            }
        }
    }
}

/// How the assistant answers: the length of the answers, kept on this phone, and the owner's own words.
struct AnswersView: View {
    @Environment(Store.self) private var store
    var box: AnswersBox
    var saved: String
    @State private var open = false
    @State private var typed: String?

    var body: some View {
        @Bindable var store = store
        RowCard {
            HStack(alignment: .firstTextBaseline) {
                Text(AnswersBox.title).font(Type.title)
                Spacer(minLength: 8)
                if open || changed {
                    Button(AnswersBox.done) { open = false }.font(Type.small).tint(Palette.accent).frame(minHeight: 44)
                }
            }
            if !open && !changed {
                Text(box.summary).font(Type.small).foregroundStyle(Palette.soft).lineLimit(3)
                Button(AnswersBox.change) { open = true }.buttonStyle(PlainButton()).padding(.top, 4)
            } else {
                Segments(label: AnswersBox.lengthLabel, options: [("short", AnswersBox.short), ("long", AnswersBox.detailed)],
                         chosen: Binding { store.fullAnswers ? "long" : "short" } set: { store.fullAnswers = $0 == "long" })
                Text(AnswersBox.note).font(Type.small).foregroundStyle(Palette.soft)
                InputBox(placeholder: SystemPage.stylePlaceholder, text: Binding { typed ?? saved } set: { typed = String($0.prefix(2000)) })
                    .padding(.top, 4)
                if changed {
                    Flow {
                        Button("Save") {
                            Task { if await store.act(Action(type: "settings.update", settings: .init(answerStyle: (typed ?? "").trimmed)), done: "Saved") { typed = nil } }
                        }
                        .buttonStyle(PrimaryButton())
                        Button("Discard") { typed = nil }.buttonStyle(PlainButton())
                    }
                }
            }
        }
    }

    private var changed: Bool { typed.map { $0.trimmed != saved } ?? false }
}

/// The owner's own rules for every agent: read here, written on the web.
struct MyRulesView: View {
    var rules: String
    @State private var open = false

    var body: some View {
        let any = !rules.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        RowCard {
            HStack {
                Text(MyRules.title).font(Type.title)
                Spacer()
                if any { Button(open ? "Done" : "Show") { open.toggle() }.buttonStyle(PlainButton()) }
            }
            Text(MyRules.line(rules)).font(Type.small).foregroundStyle(Palette.soft)
            if open, any { Text(rules.trimmingCharacters(in: .whitespacesAndNewlines)).font(Type.body) }
        }
    }
}
