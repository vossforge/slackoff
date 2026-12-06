// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A colleague's pull request the owner was asked to review: what it is, what
// the assistant made of it, the code with the comments that are not posted
// yet, and at the bottom edge the ways to send the review. The words come
// from ReviewPage; nothing reaches the code host before the owner's yes.

import SwiftUI

struct ReviewScreen: View {
    @Environment(Store.self) private var store
    @Environment(\.ways) private var ways
    var id: String
    @State private var open: [String: Bool] = [:]
    @State private var editing: Spot?
    @State private var goingTo: String?
    @State private var sending: ReviewPage.Verdict?
    @State private var busy = false

    var body: some View {
        let page = store.review(id)
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    if let page {
                        head(page)
                        code(page)
                    } else {
                        // answered or closed since the way here was shown: no dead end, the way to the code host stays
                        VStack(alignment: .leading, spacing: 6) {
                            Text(ReviewPage.gone).font(Type.body).foregroundStyle(Palette.soft)
                            if let out = store.reviewsSeen[id], let url = URL(string: out.link) { Link(out.label + " ↗", destination: url).font(Type.body).frame(minHeight: 44) }
                        }
                        .padding(.horizontal, 16)
                    }
                }
                .padding(.top, 10).padding(.bottom, 32)
                .frame(maxWidth: 720, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
            // a file picked in the list of files: its diff opens and the page goes to it
            .task(id: goingTo) {
                guard let file = goingTo else { return }
                open[file] = true
                try? await Task.sleep(for: .milliseconds(300))
                if !Task.isCancelled { withAnimation { proxy.scrollTo(Spot.head(file), anchor: .top) } }
                goingTo = nil
            }
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Palette.paper)
        .navigationTitle("Review")
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Palette.paper, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
        .safeAreaInset(edge: .bottom, spacing: 0) { if let page, !page.verdicts.isEmpty { bottom(page) } }
        .task(id: id) { await store.loadChanges(id) }
        // the conversation is read again as soon as the assistant's review changes its state
        .task(id: page?.assistant) { if let page { await store.followConversation(page.scope, fast: 4, slow: 30) } }
        .refreshable {
            await store.refresh()
            await store.loadChanges(id)
        }
        .sheet(item: $sending) { VerdictSheet(id: id, verdict: $0) }
    }

    @ViewBuilder
    private func head(_ page: ReviewPage) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            VStack(alignment: .leading, spacing: 6) {
                Text(page.name).font(Type.small).foregroundStyle(Palette.soft)
                Text(page.title).font(Type.heading).accessibilityAddTraits(.isHeader)
                if !page.explanation.isEmpty { Text(page.explanation).font(Type.body) }
                if let out = page.hostLink, let url = URL(string: out.link) {
                    Link(destination: url) { Label(out.label, systemImage: "arrow.up.right.square") }
                        .font(Type.small.weight(.medium)).tint(Palette.accent).frame(minHeight: 44)
                }
            }
            if !page.description.isEmpty {
                Fold("Description") { Text(page.description.marked).font(Type.body).frame(maxWidth: .infinity, alignment: .leading) }
            }
            if let verdict = page.verdict {
                Plate { Text(verdict).font(Type.body) }
            } else {
                if let asks = page.asks {
                    Plate {
                        (Text("● ").foregroundStyle(Palette.waiting) + Text(asks.who).fontWeight(.semibold) + Text(" · " + asks.note).foregroundStyle(Palette.soft)).font(Type.body)
                    }
                }
                Text("The assistant's review").font(Type.section).accessibilityAddTraits(.isHeader).padding(.top, 6)
                assistant(page)
            }
            if let testing = page.testing {
                // the assistant runs the tests and lint on the head in a folder of its own; nothing is pushed or posted
                Text("Tests").font(Type.section).accessibilityAddTraits(.isHeader).padding(.top, 6)
                Text(Testing.note).font(Type.small).foregroundStyle(Palette.soft)
                if !testing.running.isEmpty {
                    HStack(spacing: 8) {
                        BreathingDot()
                        Text(testing.running).font(Type.body)
                    }
                }
                if let offer = testing.offer {
                    Flow { PickingButton(label: offer.label, primary: offer.primary) { run($0.on(offer.action), done: offer.done) } }.disabled(busy)
                }
                if let report = testing.report { TestReportView(report: report) }
            }
            if !page.whole.isEmpty {
                Text("Comments on the whole pull request").font(Type.section).accessibilityAddTraits(.isHeader).padding(.top, 6)
                ForEach(page.whole) { box in
                    VStack(alignment: .leading, spacing: 8) { DraftView(review: id, box: box) }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(12)
                        .background(Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
                        .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(Palette.lineStrong))
                }
            }
        }
        .padding(.horizontal, 16)
    }

    @ViewBuilder
    private func assistant(_ page: ReviewPage) -> some View {
        switch page.assistant {
        case .fresh:
            Plate {
                Text(ReviewPage.startNote).font(Type.body).foregroundStyle(Palette.soft)
                start(ReviewPage.start, primary: true).padding(.top, 4)
            }
        case .reading:
            Plate {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Spark()
                    Text(ReviewPage.reading).font(Type.body)
                }
                Button("Stop") { run(Action(type: "assistant.stop", id: page.scope)) }.buttonStyle(PlainButton()).disabled(busy).padding(.top, 4)
            }
        case .read(let warnings, let lay, let again):
            ForEach(warnings, id: \.text) { warning in
                Plate(colour: Palette.warnSoft) {
                    Text(warning.text).font(Type.body).foregroundStyle(Palette.warn)
                    start(warning.button, primary: true).padding(.top, 4)
                }
            }
            // what the assistant said, the box to ask it more, and what else can be asked of it, in one box
            VStack(alignment: .leading, spacing: 12) {
                ChatTurns(page: store.chat(page.scope))
                Composer(placeholder: "Ask about this pull request") { await store.send(page.scope, Action(type: "review.ask", id: id, text: $0)) }
                if lay || again {
                    Flow {
                        if lay {
                            Button(ReviewPage.lay) { Task { await store.send(page.scope, Action(type: "review.ask", id: id, text: ReviewPage.layText)) } }
                                .buttonStyle(PlainButton())
                        }
                        if again { start(ReviewPage.again, primary: false) }
                    }
                    .disabled(busy)
                }
            }
            .padding(12)
            .overlay(RoundedRectangle(cornerRadius: 12).stroke(Palette.line))
        }
    }

    @ViewBuilder
    private func start(_ label: String, primary: Bool) -> some View {
        let press = { run(Action(type: "review.start", id: id)) }
        if primary {
            Button(label, action: press).buttonStyle(PrimaryButton()).disabled(busy)
        } else {
            Button(label, action: press).buttonStyle(PlainButton()).disabled(busy)
        }
    }

    @ViewBuilder
    private func code(_ page: ReviewPage) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Changes").font(Type.section).accessibilityAddTraits(.isHeader).padding(.top, 6)
            if !page.files.isEmpty {
                Button(CodePage.allFiles) { ways.go(.code(id, view: .allFiles)) }.buttonStyle(PlainButton()).accessibilityHint(ChangesScreen.allFilesTitle)
            }
            if let none = page.noCode {
                Text(none).font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 12)
            } else if page.files.isEmpty {
                Text("Loading the changes…").font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 12)
            } else {
                ChangedFiles(files: page.files, open: $open) { goingTo = $0 }
            }
        }
        .padding(.horizontal, 16)

        DiffList(files: page.files, marked: { name in page.drafts.contains { $0.file == name } }, open: $open, editing: $editing, writes: page.writing != nil,
                 whole: { ways.go(.code(id, view: .file($0))) }) { spot, here in
            ForEach(page.drafts.filter { $0.file == spot.file && $0.line == spot.line && $0.side == spot.side }) { box in
                UnderLine { DraftView(review: id, box: box) }
            }
            AskedUnder(scope: page.scope, spot: spot)
            if here, let writing = page.writing {
                UnderLine { ReviewLine(review: id, scope: page.scope, spot: spot, writing: writing, close: { editing = nil }) }
            }
        }
    }

    /// The ways to send the review, the one the page expects last; each asks once more before anything is posted.
    private func bottom(_ page: ReviewPage) -> some View {
        Flow {
            ForEach(page.verdicts) { verdict in
                if verdict.primary {
                    Button(verdict.label) { sending = verdict }.buttonStyle(PrimaryButton())
                } else {
                    Button(verdict.label) { sending = verdict }.buttonStyle(PlainButton())
                }
            }
        }
        .bottomBar()
    }

    private func run(_ action: Action, done: String? = nil) {
        busy = true
        Task {
            await store.act(action, done: done)
            busy = false
        }
    }
}

/// A comment that is written and not posted yet: the owner's own, or one the assistant drafted.
private struct DraftView: View {
    @Environment(Store.self) private var store
    var review: String
    var box: ReviewPage.DraftBox
    @State private var editing = false
    @State private var text = ""
    @State private var busy = false

    var body: some View {
        if editing {
            InputBox(placeholder: "Your comment", text: $text)
            Flow {
                Button("Save") {
                    send(Action(type: "review.editDraft", id: review, text: text.trimmed, draft: box.id)) { editing = false }
                }
                .buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
                Button("Cancel") { editing = false }.buttonStyle(PlainButton())
            }
            .disabled(busy)
            Text("Posted under your name when you send the review.").font(Type.small).foregroundStyle(Palette.soft)
        } else {
            (Text(box.by).fontWeight(.semibold) + Text(" · not posted yet").foregroundStyle(Palette.soft)).font(Type.small)
            Text(box.text).font(Type.body)
            if box.open {
                Flow {
                    Button("Edit") {
                        text = box.text
                        editing = true
                    }
                    Button("Drop") { send(Action(type: "review.dropDraft", id: review, draft: box.id)) {} }
                }
                .buttonStyle(PlainButton())
                .disabled(busy)
            }
        }
    }

    private func send(_ action: Action, then: @escaping () -> Void) {
        busy = true
        Task {
            if await store.act(action) { then() }
            busy = false
        }
    }
}

/// The box under a line the owner pressed: a comment for the review, or the same words as a question for the assistant.
private struct ReviewLine: View {
    @Environment(Store.self) private var store
    var review: String
    var scope: String
    var spot: Spot
    var writing: ReviewPage.Writing
    var close: () -> Void
    @State private var text = ""
    @State private var busy = false
    @FocusState private var typing: Bool

    var body: some View {
        InputBox(placeholder: writing.placeholder, text: $text).focused($typing).onAppear { typing = true }
            .accessibilityLabel("Comment on line \(spot.line)")
        Flow {
            Button(writing.add) {
                run { await store.act(Action(type: "review.comment", id: review, text: text.trimmed, file: spot.file, line: spot.line, side: spot.side)) }
            }
            .buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
            if !writing.ask.isEmpty {
                Button(writing.ask) {
                    let question = ReviewPage.question(file: spot.file, line: spot.line, code: spot.code, text: text.trimmed, side: spot.side)
                    run { await store.send(scope, Action(type: "review.ask", id: review, text: question)) }
                }
                .buttonStyle(PlainButton()).disabled(text.trimmed.isEmpty)
            }
            Button("Close", action: close).buttonStyle(PlainButton())
        }
        .disabled(busy)
        if !writing.hint.isEmpty { Text(writing.hint).font(Type.small).foregroundStyle(Palette.soft) }
    }

    private func run(_ what: @escaping () async -> Bool) {
        busy = true
        Task {
            if await what() { close() }
            busy = false
        }
    }
}

/// The question before a review is sent: what will be posted and where, a note to the author, and whether the comments on the code go with it.
private struct VerdictSheet: View {
    @Environment(Store.self) private var store
    @Environment(\.dismiss) private var dismiss
    var id: String
    var verdict: ReviewPage.Verdict
    @State private var note: String
    @State private var includes: Bool
    @State private var busy = false

    init(id: String, verdict: ReviewPage.Verdict) {
        self.id = id
        self.verdict = verdict
        _note = State(initialValue: verdict.note)
        _includes = State(initialValue: verdict.includes)
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text(verdict.title).font(Type.heading).accessibilityAddTraits(.isHeader)
                Text(verdict.line).font(Type.body)
                Text("A note to the author (optional)").font(Type.small).foregroundStyle(Palette.soft)
                InputBox(placeholder: "", text: $note).accessibilityLabel("A note to the author")
                if !verdict.include.isEmpty { Toggle(verdict.include, isOn: $includes).font(Type.body).tint(Palette.clay) }
                Flow {
                    Button(busy ? "One moment…" : verdict.yes) {
                        busy = true
                        Task {
                            let action = Action(type: "review.submit", id: id, text: note.trimmed, verdict: verdict.kind, includeDrafts: !verdict.include.isEmpty && includes)
                            let done = await store.act(action, done: verdict.done)
                            busy = false
                            if done { dismiss() }
                        }
                    }
                    .buttonStyle(PrimaryButton())
                    Button("Cancel") { dismiss() }.buttonStyle(PlainButton())
                }
                .disabled(busy)
                .padding(.top, 4)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(20)
        }
        .background(Palette.paper)
        .presentationDetents([.medium, .large])
    }
}
