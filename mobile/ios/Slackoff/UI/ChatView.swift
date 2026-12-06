// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A conversation with the assistant: what was said, the box to write in, and
// the page that is nothing but a conversation. The words come from ChatPage.

import AVFoundation
import PhotosUI
import SwiftUI
import UniformTypeIdentifiers

/// What was said, oldest first; what is still on its way and what the assistant does right now stand at the end.
struct ChatTurns: View {
    @Environment(Store.self) private var store
    var page: ChatPage
    var welcome = "Nothing has been said here yet."

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if page.empty, !page.working, page.background.isEmpty {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Spark()
                    Text(welcome).font(Type.body).foregroundStyle(Palette.soft)
                }
                .padding(.vertical, 8)
            }
            ForEach(Array(page.lines.enumerated()), id: \.offset) { _, line in
                switch line {
                case .day(let name):
                    Text(name).font(Type.small).foregroundStyle(Palette.soft).frame(maxWidth: .infinity)
                case .mine(let quote, let text, let note, let files):
                    VStack(alignment: .trailing, spacing: 3) {
                        VStack(alignment: .leading, spacing: 6) {
                            if !quote.isEmpty { Quote(text: quote).foregroundStyle(Palette.soft) }
                            if !text.isEmpty { Text(text).font(Type.body) }
                            ForEach(files) { FileChip(chip: Attaching.words($0, voiceReady: voiceReady)) }
                        }
                        .padding(.horizontal, 12).padding(.vertical, 9)
                        .background(Palette.raised, in: RoundedRectangle(cornerRadius: 14))
                        Text(note).font(.caption).foregroundStyle(Palette.soft)
                    }
                    .frame(maxWidth: .infinity, alignment: .trailing)
                    .padding(.leading, 40)
                    .accessibilityElement(children: .combine)
                    .accessibilityLabel("You: \(text). \(note)")
                case .event(let text):
                    Text(text).font(Type.small).foregroundStyle(Palette.soft)
                case .answer(let took, let steps, let text, let rest, let note):
                    VStack(alignment: .leading, spacing: 4) {
                        if !took.isEmpty {
                            Fold(took) { ForEach(Array(steps.enumerated()), id: \.offset) { _, step in Text("• " + step).font(Type.small).foregroundStyle(Palette.soft) } }
                        }
                        Text(text.marked).font(Type.body).textSelection(.enabled).frame(maxWidth: .infinity, alignment: .leading)
                        if !rest.isEmpty {
                            Fold(ChatPage.restOfAnswer) { Text(rest.marked).font(Type.body).textSelection(.enabled).frame(maxWidth: .infinity, alignment: .leading) }
                        }
                        Text(note).font(.caption).foregroundStyle(Palette.soft)
                    }
                }
            }
            // work handed to a background agent: the chat stays free, each piece can be stopped on its own
            ForEach(page.background) { run in
                Plate {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Spark()
                        (Text("In the background: ") + Text(run.about).fontWeight(.semibold) + Text(run.text.isEmpty ? "" : " · " + run.text)).font(Type.body)
                    }
                    Button("Stop") { Task { await store.act(Action(type: "assistant.stop", id: run.id)) } }.buttonStyle(PlainButton())
                }
            }
            if page.working {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Spark()
                    Text("Working…").font(Type.body).foregroundStyle(Palette.soft)
                }
                .accessibilityElement(children: .combine)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var voiceReady: Bool { store.snapshot?.capabilities.contains { $0.id == "voice" && $0.state == "ready" } ?? false }
}

/// A file sent along with a message, or waiting to be: what it is and what was heard in it.
struct FileChip: View {
    var chip: Attaching.Chip
    var remove: (() -> Void)?

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                if !chip.busy.isEmpty {
                    Text(chip.busy).font(Type.small).foregroundStyle(Palette.soft)
                } else {
                    (Text(chip.title.isEmpty ? "Picture" : chip.title).fontWeight(.semibold) + Text(chip.detail.isEmpty ? "" : " " + chip.detail).foregroundStyle(Palette.soft))
                        .font(Type.small)
                    if !chip.heard.isEmpty { Text(chip.heard).font(Type.small).foregroundStyle(chip.heardIsQuiet ? Palette.soft : Palette.ink) }
                }
            }
            if let remove {
                Button(action: remove) { Image(systemName: "xmark").font(.caption.weight(.semibold)).frame(width: 32, height: 32) }
                    .buttonStyle(.plain).foregroundStyle(Palette.soft)
                    .accessibilityLabel(Attaching.remove)
            }
        }
        .padding(.horizontal, 10).padding(.vertical, 6)
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
        .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(Palette.line))
    }
}

/// Who answers and how hard it thinks: a list of each, for one request; nothing is remembered.
struct PickerSheet: View {
    @Binding var picker: Picker
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 8) {
                Text(Picker.modelTitle).font(Type.title).accessibilityAddTraits(.isHeader)
                ForEach(Picker.models) { choice in radio(choice.name, on: picker.model == choice.value) { picker.model = choice.value } }
                Text(Picker.effortTitle).font(Type.title).accessibilityAddTraits(.isHeader).padding(.top, 8)
                ForEach(Picker.efforts) { choice in radio(choice.name, on: picker.effort == choice.value) { picker.effort = choice.value } }
                Button("Done") { dismiss() }.buttonStyle(PrimaryButton()).padding(.top, 8)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(20)
        }
        .background(Palette.paper)
        .presentationDetents([.medium, .large])
    }

    private func radio(_ name: String, on: Bool, pick: @escaping () -> Void) -> some View {
        Button(action: pick) {
            HStack {
                Text(name).font(Type.body)
                Spacer()
                if on { Image(systemName: "checkmark").foregroundStyle(Palette.accent).accessibilityHidden(true) }
            }
            .frame(minHeight: 44)
            .padding(.horizontal, 12)
            .background(on ? Palette.accentSoft : .clear, in: RoundedRectangle(cornerRadius: Radius.card)) // the chosen one is plain to see
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(on ? [.isSelected] : [])
    }
}

/// The button with the choice of who answers: "Auto" or the model's name.
struct PickerButton: View {
    @Binding var picker: Picker
    @Binding var open: Bool

    var body: some View {
        Button { open = true } label: {
            HStack(spacing: 3) {
                ModelMark(kind: picker.mark)
                Text(picker.short).font(.system(.footnote, weight: picker.chosen ? .semibold : .regular))
                Image(systemName: "chevron.down").font(.system(size: 9, weight: .semibold)).accessibilityHidden(true)
            }
            .padding(.horizontal, 8).frame(height: 34)
            .background(picker.chosen ? Palette.raised : .clear, in: Capsule())
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .foregroundStyle(picker.chosen ? Palette.ink : Palette.soft)
        .accessibilityLabel(picker.label)
        .sheet(isPresented: $open) { PickerSheet(picker: $picker) }
    }
}

/// The mark of who answers, drawn as the web draws it.
struct ModelMark: View {
    var kind: String
    var size: CGFloat = 14

    var body: some View {
        let shape = IconShape(paths: IconPath.drawings[kind] ?? [])
        Group {
            if IconPath.filled.contains(kind) { shape.fill() } else { shape.stroke(style: StrokeStyle(lineWidth: 1.3, lineCap: .round, lineJoin: .round)) }
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }
}

/// A drawing of straight lines on a square of 16, sized to its frame.
struct IconShape: Shape {
    var paths: [String]

    func path(in rect: CGRect) -> Path {
        let scale = min(rect.width, rect.height) / 16
        var path = Path()
        for d in paths {
            for part in IconPath.parts(d) {
                path.addLines(part.points.map { CGPoint(x: rect.minX + $0.x * scale, y: rect.minY + $0.y * scale) })
                if part.closed { path.closeSubpath() }
            }
        }
        return path
    }
}

/// A button that starts the assistant and, joined to it as one control, the choice of who does it:
/// the web's withPicker. The choice shows the model's mark, its short name and ▾, behind a thin line.
/// Filled when it is what the page expects; otherwise outlined like any other button, one border round both halves.
struct WithPicker: View {
    var label: String
    var primary = true
    @Binding var picker: Picker
    @Binding var open: Bool
    var press: () -> Void
    @Environment(\.isEnabled) private var enabled

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: 8)
        HStack(spacing: 0) {
            Button(action: press) {
                Text(label).font(.system(.subheadline, weight: .medium))
                    .padding(.leading, 14).padding(.trailing, 12).frame(minHeight: 44).contentShape(Rectangle())
            }
            (primary ? Color.white.opacity(0.35) : Palette.lineStrong).frame(width: 1)
            Button { open = true } label: {
                HStack(spacing: 5) {
                    if picker.starOnly {
                        // Auto is the accent's star alone; on the filled look the accent would vanish, so it stays white
                        ModelMark(kind: picker.mark, size: 13).foregroundStyle(primary ? Color.white : Palette.accent)
                    } else {
                        ModelMark(kind: picker.mark, size: 13)
                        Text(picker.short).font(.system(.footnote, weight: picker.chosen ? .semibold : .medium))
                    }
                    Text("▾").font(.system(size: 11)).opacity(0.8).accessibilityHidden(true)
                }
                .padding(.leading, 8).padding(.trailing, 9).frame(minHeight: 44).contentShape(Rectangle())
            }
            .accessibilityLabel(picker.joinedLabel)
        }
        .fixedSize()
        .buttonStyle(.plain)
        .foregroundStyle(primary ? Color.white : Palette.ink)
        .background(primary ? Palette.clay : Palette.surface, in: shape)
        .overlay(shape.stroke(primary ? Color.clear : Palette.lineStrong))
        .opacity(enabled ? 1 : 0.5)
        .sheet(isPresented: $open) { PickerSheet(picker: $picker) }
    }
}

/// A button of a list (a card's, a pull request's) that starts the assistant, with its own choice of who does it.
/// The choice goes with this one press and is then forgotten.
struct PickingButton: View {
    var label: String
    var primary = false
    var press: (Picker) -> Void
    @State private var picker = Picker()
    @State private var open = false

    var body: some View {
        WithPicker(label: label, primary: primary, picker: $picker, open: $open) {
            press(picker)
            picker = Picker()
        }
    }
}

/// Records the microphone until it is stopped; the recording is attached like a chosen file.
@MainActor @Observable
final class VoiceRecorder {
    private(set) var on = false
    @ObservationIgnored private var recorder: AVAudioRecorder?
    @ObservationIgnored private var place: URL?

    /// Starts; says why it cannot when it cannot.
    func start() async -> String? {
        guard await AVAudioApplication.requestRecordPermission() else { return "The microphone is not allowed for this app, so nothing was recorded" }
        do {
            let session = AVAudioSession.sharedInstance()
            try session.setCategory(.playAndRecord, mode: .default)
            try session.setActive(true)
            // the app's own temporary folder, which no other app can read; the file is gone once it is taken
            let url = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString + ".m4a")
            let r = try AVAudioRecorder(url: url, settings: [AVFormatIDKey: kAudioFormatMPEG4AAC, AVSampleRateKey: 44_100, AVNumberOfChannelsKey: 1])
            guard r.record() else { return Attaching.notPossible }
            (recorder, place, on) = (r, url, true)
            return nil
        } catch {
            return Attaching.notPossible
        }
    }

    /// Stops and gives the recording; nil when there is none.
    func stop() -> Data? {
        recorder?.stop()
        on = false
        let data = place.flatMap { try? Data(contentsOf: $0) }
        if let place { try? FileManager.default.removeItem(at: place) }
        (recorder, place) = (nil, nil)
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        return data
    }
}

/// The buttons beside the message box: attach a picture or a video, a sound file, or record a voice message.
/// Only with one's own data, and when the app has a place for files.
struct AttachTools: View {
    @Environment(Store.self) private var store
    var scope: String
    @State private var photos: [PhotosPickerItem] = []
    @State private var choosing = false
    @State private var sound = false
    @State private var sheets = false
    @State private var recorder = VoiceRecorder()

    var body: some View {
        if recorder.on {
            Button {
                if let data = recorder.stop() { Task { await store.attach(data, name: "", kind: "voice", to: scope) } }
            } label: {
                HStack(spacing: 6) {
                    Circle().fill(Palette.warn).frame(width: 8, height: 8).accessibilityHidden(true)
                    Text(Attaching.stop).font(.system(.footnote, weight: .semibold))
                }
                .padding(.horizontal, 10).frame(minHeight: 44)
            }
            .buttonStyle(.plain)
        } else {
            Menu {
                Button("Pictures and videos", systemImage: "photo") { choosing = true }
                Button("Sound files", systemImage: "waveform") { sound = true }
                Button("Spreadsheets", systemImage: "tablecells") { sheets = true }
            } label: {
                Image(systemName: "paperclip").font(.system(size: 16)).frame(width: 40, height: 44).contentShape(Rectangle())
            }
            .accessibilityLabel(Attaching.attach)
            .foregroundStyle(Palette.soft)
            .photosPicker(isPresented: $choosing, selection: $photos, matching: .any(of: [.images, .videos]))
            // one chooser for files, for sound or for spreadsheets
            .fileImporter(isPresented: Binding(get: { sound || sheets }, set: { if !$0 { (sound, sheets) = (false, false) } }),
                          allowedContentTypes: sheets ? Attaching.sheetTypes : [.audio], allowsMultipleSelection: true) { result in
                guard case .success(let urls) = result else { return }
                for url in urls { attachFile(url) }
            }
            .onChange(of: photos) {
                let items = photos
                guard !items.isEmpty else { return }
                photos = []
                for item in items {
                    let kind = item.supportedContentTypes.contains { $0.conforms(to: .image) } ? "picture" : "video"
                    Task {
                        guard let data = try? await item.loadTransferable(type: Data.self) else { store.say(Attaching.notTaken); return }
                        await store.attach(data, name: "", kind: kind, to: scope)
                    }
                }
            }
            Button {
                let voice = store.snapshot?.capabilities.first { $0.id == "voice" }
                guard voice?.state == "ready" else { store.say(voice.map { $0.text.isEmpty ? Attaching.notPossible : $0.text } ?? Attaching.notPossible); return }
                Task { if let why = await recorder.start() { store.say(why) } }
            } label: {
                Image(systemName: "mic").font(.system(size: 16)).frame(width: 40, height: 44).contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .foregroundStyle(Palette.soft)
            .accessibilityLabel(Attaching.record)
        }
    }

    private func attachFile(_ url: URL) {
        let open = url.startAccessingSecurityScopedResource()
        defer { if open { url.stopAccessingSecurityScopedResource() } }
        guard let data = try? Data(contentsOf: url) else { store.say(Attaching.notTaken); return }
        let name = url.lastPathComponent
        Task { await store.attach(data, name: name, kind: Attaching.isTable(name) ? "table" : "voice", to: scope) }
    }
}

/// One line above the input of the chat that changes the app: the app's code changed, and how applying it went.
private struct ApplyLineView: View {
    @Environment(Store.self) private var store
    /// How many turns the chat had when the owner pressed Apply here.
    @State private var pressed: Int?

    var body: some View {
        let turns = store.talks["app"]?.turns.count ?? 0
        if let snapshot = store.snapshot, let line = ApplyLine(snapshot, turns: turns, pressed: pressed) {
            HStack(spacing: 8) {
                Text(line.text).font(Type.small).foregroundStyle(Palette.ink).frame(maxWidth: .infinity, alignment: .leading)
                if let button = line.button {
                    Button(button.label) {
                        Task { if await store.applyCode(button.does), button.does == "apply" { pressed = turns } }
                    }
                    .buttonStyle(PlainButton())
                }
            }
            .padding(.horizontal, 12).padding(.vertical, 6)
            .background(Palette.raised, in: RoundedRectangle(cornerRadius: Radius.card))
            .accessibilityElement(children: .contain)
        }
    }
}

extension Attaching {
    /// The types the file chooser offers for spreadsheets.
    static let sheetTypes: [UTType] = [.spreadsheet, .commaSeparatedText, .tabSeparatedText]
        + tables.compactMap { UTType(filenameExtension: $0) }
}

extension Snapshot {
    /// Files can be sent with a message: with one's own data, when the app has a place for them.
    var canAttach: Bool { isOwn && capabilities.contains { $0.id == "voice" } }
}

/// The mark of the assistant.
struct Spark: View {
    var body: some View {
        Image(systemName: "sparkles").font(.footnote.weight(.semibold)).foregroundStyle(Palette.accent).accessibilityHidden(true)
    }
}

/// The box a message to the assistant is written in, with the button that sends it in the same box.
struct Composer: View {
    @Environment(Store.self) private var store
    var placeholder = "Write to the assistant"
    /// The conversation files go with; nil where none can be sent.
    var scope: String?
    /// The choice of who answers, where it is offered.
    var picker: Binding<Picker>?
    var pickerOpen: Binding<Bool>?
    /// Sends the words; says whether the server took them.
    var send: (String) async -> Bool
    @State private var text = ""
    @State private var busy = false

    private var files: [Attaching] { scope.map { store.attached($0) } ?? [] }
    private var empty: Bool { text.trimmed.isEmpty && files.isEmpty }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            if let scope, !files.isEmpty {
                Flow(spacing: 6) {
                    ForEach(files) { one in
                        FileChip(chip: one.chip(voiceReady: store.snapshot?.can("voice") ?? false)) { Task { await store.detach(one, from: scope) } }
                    }
                }
                .padding([.horizontal, .top], 8)
            }
            HStack(alignment: .bottom, spacing: 2) {
                TextField(placeholder, text: $text, axis: .vertical)
                    .lineLimit(1...6)
                    .font(.system(.body))
                    .padding(.leading, 12).padding(.vertical, 11)
                if let scope, store.snapshot?.canAttach ?? false { AttachTools(scope: scope) }
                if let picker, let pickerOpen { PickerButton(picker: picker, open: pickerOpen) }
                sendButton
            }
        }
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: 12))
        .overlay(RoundedRectangle(cornerRadius: 12).stroke(Palette.lineStrong))
    }

    private var sendButton: some View {
            Button {
                let words = text.trimmed
                guard !empty, !busy else { return }
                text = "" // it shows in the conversation at once
                busy = true
                Task {
                    if !(await send(words)), text.isEmpty { text = words } // refused: the words come back
                    busy = false
                }
            } label: {
                Image(systemName: "arrow.up").font(.system(size: 15, weight: .bold))
                    .frame(width: 34, height: 34)
                    .background(Palette.clay, in: Circle())
                    .foregroundStyle(.white)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .opacity(empty || busy ? 0.5 : 1)
            .disabled(empty || busy)
            .accessibilityLabel("Send")
    }
}

/// A page that is a conversation: what stands above it, what was said, and the box to write in at the bottom edge.
struct ChatScroll<Head: View>: View {
    @Environment(Store.self) private var store
    /// The conversation's name on the server: "general", "task:<key>".
    var scope: String
    var placeholder = "Write to the assistant"
    /// The action a message becomes.
    var make: (String) -> Action
    /// The choice of who answers is open at the start (-picker yes).
    var pickerOpen = false
    @ViewBuilder var head: Head
    @State private var picker = Picker()
    @State private var picking: Bool?

    var body: some View {
        let page = store.chat(scope)
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    head
                    ChatTurns(page: page)
                    Color.clear.frame(height: 1).id("end")
                }
                .padding(.horizontal, 16).padding(.top, 16).padding(.bottom, 12)
                .frame(maxWidth: 720, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
            .scrollDismissesKeyboard(.interactively)
            // the page follows what was said last
            .onChange(of: page.count, initial: true) { withAnimation { proxy.scrollTo("end", anchor: .bottom) } }
        }
        .background(Palette.paper)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            VStack(spacing: 8) {
                if scope == "app" { ApplyLineView() } // the app's new code is applied from the chat that changes it
                Composer(placeholder: placeholder, scope: scope, picker: $picker, pickerOpen: Binding { picking ?? pickerOpen } set: { picking = $0 }) {
                    let taken = await store.send(scope, make($0), picker: picker)
                    if taken { picker = Picker() } // the choice is for one request
                    return taken
                }
            }
                .padding(.horizontal, 12).padding(.vertical, 8)
                .frame(maxWidth: 720)
                .frame(maxWidth: .infinity)
                .background(Palette.surface)
                .overlay(alignment: .top) { Palette.line.frame(height: 1) }
        }
        .task(id: scope) { await store.followConversation(scope) }
    }
}

/// The conversation about one task.
struct TaskChatScreen: View {
    @Environment(Store.self) private var store
    var key: String

    var body: some View {
        ChatScroll(scope: "task:" + key, make: { Action(type: "task.message", task: key, text: $0) }) {
            if let page = store.task(key) {
                Text(page.title).font(Type.heading).accessibilityAddTraits(.isHeader)
            } else {
                Text("This task no longer exists.").font(Type.body).foregroundStyle(Palette.soft)
            }
        }
        .navigationTitle(key)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Palette.paper, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
    }
}

/// The assistant's own page: what it is busy with, what waits for it and what it has used, then the conversation with it.
struct AssistantScreen: View {
    @Environment(Store.self) private var store
    @State private var asked: Asked?
    @State private var busy = false

    var body: some View {
        let page = store.assistant, looking = store.refreshing // from the press on, not only once the server says so
        ChatScroll(scope: "general", placeholder: AskPanel.askPlaceholder,
                   make: { Action(type: "ask", text: $0, scope: "general", page: "Assistant") }, pickerOpen: UserDefaults.standard.string(forKey: "picker") == "yes") {
            Text("Assistant").font(Type.heading).accessibilityAddTraits(.isHeader)
            VStack(alignment: .leading, spacing: 6) {
                Fold("Working now" + (page.working.isEmpty ? "" : " · \(page.working.count)")) {
                    if page.working.isEmpty { EmptyLine("Nothing. The assistant is free.") }
                    ForEach(page.working) { row($0, "Stop") }
                }
                if !page.queue.isEmpty {
                    Fold("Waiting in the queue · \(page.queue.count)") { ForEach(page.queue) { row($0, "Remove") } }
                }
                if !page.usedToday.isEmpty {
                    Fold("Tokens and limits") {
                        Text(page.usedToday).font(Type.body)
                        ForEach(page.limits) { limit in
                            VStack(alignment: .leading, spacing: 3) {
                                HStack {
                                    Text(limit.name).font(Type.body)
                                    Spacer()
                                    Text("\(limit.used)%").font(Type.title).foregroundStyle(limit.full ? Palette.warn : Palette.ink)
                                }
                                ProgressView(value: Double(min(max(limit.used, 0), 100)), total: 100).tint(limit.full ? Palette.warn : Palette.clay)
                                if !limit.resets.isEmpty { Text(limit.resets).font(Type.small).foregroundStyle(Palette.soft) }
                            }
                            .accessibilityElement(children: .ignore)
                            .accessibilityLabel("\(limit.name): \(limit.used)% used")
                        }
                        if page.noLimits { Text("The agent reports no limits.").font(Type.small).foregroundStyle(Palette.soft) }
                    }
                }
                if !page.done.isEmpty {
                    Fold("Done in the last 24 hours · \(page.done.count)") { ForEach(page.done) { row($0, "") } }
                }
                if !page.skills.isEmpty {
                    Fold(SkillRow.title + " · \(page.skills.count)", open: true) {
                        Flow {
                            ForEach(page.skills) { skill in
                                Button(skill.name) { use(skill) }.disabled(busy).accessibilityHint(skill.about)
                            }
                        }
                        .buttonStyle(PlainButton())
                    }
                }
            }
            // what the conversation offers beside itself: read everything again, or start from nothing
            Flow {
                Button(looking ? "Reading…" : "Refresh context") { Task { await store.refreshContext() } }.disabled(looking || busy)
                Button("New chat") {
                    asked = Asked(confirm: Confirm(title: "Start a new chat?", lines: ["Everything said in this chat is removed. The next question starts from nothing."],
                                                   yes: "Start a new chat")) { [store] in
                        let done = await store.act(Action(type: "conversation.new", scope: "general"))
                        if done { await store.readConversation("general") }
                        return done
                    }
                }
                .disabled(store.chat("general").empty)
            }
            .buttonStyle(PlainButton())
        }
        .sheet(item: $asked) { ConfirmSheet(asked: $0) }
        .sheet(item: $skill) { SkillSheet(skill: $0) }
    }

    @State private var skill: SkillRow?

    /// A skill on work starts at once; one on words or a record asks for them first.
    private func use(_ s: SkillRow) {
        if s.needs == "work", let action = s.action() {
            busy = true
            Task {
                await store.send("general", action)
                busy = false
            }
        } else {
            skill = s
        }
    }

    /// A line about one piece of work, with the way to its task and the button that ends it.
    private func row(_ row: AssistantPage.Row, _ button: String) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            (Text(row.task.isEmpty ? "" : row.task + "  ").foregroundStyle(Palette.soft) + Text(row.text)
                + Text(row.note.isEmpty ? "" : " · " + row.note).foregroundStyle(Palette.soft)).font(Type.body)
            if row.action != nil { // what is done is only read
                Flow {
                    if !row.task.isEmpty { NavigationLink("Open the task", value: Place.task(row.task)) }
                    if let action = row.action { Button(button) { run(action) }.disabled(busy) }
                }
                .buttonStyle(PlainButton())
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 12).padding(.vertical, 10)
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: 12))
        .overlay(RoundedRectangle(cornerRadius: 12).stroke(Palette.line))
    }

    private func run(_ action: Action) {
        busy = true
        Task {
            await store.act(action)
            busy = false
        }
    }
}


/// A skill that works on the owner's words or on a meeting record: the box for them, and the button that asks.
struct SkillSheet: View {
    @Environment(Store.self) private var store
    @Environment(\.dismiss) private var dismiss
    var skill: SkillRow
    @State private var text = ""
    @State private var who = ""
    @State private var chosenName = ""
    @State private var chosenData: Data?
    @State private var choosing = false
    @State private var busy = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text(skill.name).font(Type.heading).accessibilityAddTraits(.isHeader)
                Text(skill.about).font(Type.body)
                if skill.needs == "text" {
                    InputBox(placeholder: skill.asks, text: $text).accessibilityLabel(skill.asks)
                    Text(SkillRow.textNote).font(Type.small).foregroundStyle(Palette.soft)
                } else {
                    HStack(spacing: 10) {
                        Button(SkillRow.chooseRecord) { choosing = true }.buttonStyle(PlainButton())
                        Text(chosenData == nil ? SkillRow.noFile : chosenName).font(Type.small).foregroundStyle(Palette.soft)
                    }
                    InputBox(placeholder: SkillRow.pastePlaceholder, text: $text).accessibilityLabel("The text of the record")
                    (Text(SkillRow.whoLabel) + Text(SkillRow.whoNote).foregroundStyle(Palette.soft)).font(Type.small)
                    TextField(SkillRow.whoPlaceholder, text: $who)
                        .font(.system(.body)).padding(.horizontal, 12).frame(minHeight: 44)
                        .fieldFrame()
                    Text(SkillRow.recordNote).font(Type.small).foregroundStyle(Palette.soft)
                }
                Flow {
                    Button(busy ? "One moment…" : skill.needs == "text" ? SkillRow.ask : SkillRow.readIt) { go() }.buttonStyle(PrimaryButton())
                    Button("Cancel") { dismiss() }.buttonStyle(PlainButton())
                }
                .disabled(busy)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(20)
        }
        .background(Palette.paper)
        .presentationDetents([.large])
        .fileImporter(isPresented: $choosing, allowedContentTypes: [.plainText, .text, .data]) { result in
            guard case .success(let url) = result else { return }
            let open = url.startAccessingSecurityScopedResource()
            defer { if open { url.stopAccessingSecurityScopedResource() } }
            if let data = try? Data(contentsOf: url) { (chosenName, chosenData) = (url.lastPathComponent, data) }
        }
    }

    private func go() {
        if skill.needs == "text" {
            guard let action = skill.action(text: text) else { store.say(SkillRow.writeFirst); return }
            busy = true
            Task {
                if await store.send("general", action) { dismiss() }
                busy = false
            }
            return
        }
        let name: String, data: Data
        if let chosenData {
            (name, data) = (chosenName, chosenData)
        } else if !text.trimmed.isEmpty {
            (name, data) = (SkillRow.pastedName(Date()), Data(text.utf8))
        } else {
            store.say(SkillRow.chooseOrPaste)
            return
        }
        busy = true
        Task {
            defer { busy = false }
            let before = Set(store.snapshot?.knowledge?.archives.map(\.id) ?? [])
            guard await store.giveFile(data, name: name),
                  let added = store.snapshot?.knowledge?.archives.first(where: { !before.contains($0.id) }) else { return }
            if await store.send("general", skill.record(name: added.name, folder: added.id, me: who)) { dismiss() }
        }
    }
}
