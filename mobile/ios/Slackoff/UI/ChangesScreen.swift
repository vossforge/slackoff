// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of a pull request: what it is, whose turn it is, its checks,
// then the code with what was said under its lines. The words come from
// ChangesPage; this draws them and sends what the owner presses.

import SwiftUI
import UIKit

struct ChangesScreen: View {
    @Environment(Store.self) private var store
    @Environment(\.ways) private var ways
    /// The pull request on screen; the others of the same task are one press away.
    @State private var id: String
    /// A comment the page was opened for (a reviewer's, or a note of the owner's): it is shown whatever its state, and scrolled to once.
    @State private var thread: String?
    /// The comment "next ›" went to last.
    @State private var lastNext: String?
    @State private var showSettled = false
    /// The files the owner folded or unfolded; the rest follow the rule of the page.
    @State private var open: [String: Bool] = [:]
    @State private var editing: Spot?
    /// A file picked in the list of files: its diff opens and the page goes to it.
    @State private var goingTo: String?
    @State private var asked: Asked?
    @State private var busy = false
    /// Changes or Tests; the Tests tab can be open at the start (-changesTab tests), which is how its picture is taken.
    @State private var tab = UserDefaults.standard.string(forKey: "changesTab") == "tests" ? "tests" : "changes"
    /// The dialog that asks colleagues for a review; open at the start with -askReview yes.
    @State private var askingReview = UserDefaults.standard.string(forKey: "askReview") == "yes"

    /// The hint on "All files", as the web's title says it.
    static let allFilesTitle = "Every file of the project as this pull request leaves it"

    init(id: String, thread: String? = nil) {
        _id = State(initialValue: id)
        _thread = State(initialValue: thread)
    }

    var body: some View {
        let page = store.changes(id, showSettled: showSettled, thread: thread)
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    if let page {
                        head(page)
                        if !page.bare {
                            about(page)
                            if page.tests != nil {
                                Segments(label: "Changes or tests", options: [("changes", ChangesPage.changesTab), ("tests", ChangesPage.testsTab)], chosen: $tab)
                                    .padding(.horizontal, 16)
                            }
                            if let tests = page.tests, tab == "tests" {
                                TestsView(tests: tests).padding(.horizontal, 16)
                            } else {
                                threads(page)
                                code(page)
                            }
                        }
                    } else {
                        Text("This pull request no longer exists.").font(Type.body).foregroundStyle(Palette.soft)
                    }
                }
                .padding(.top, 10).padding(.bottom, 32)
                .frame(maxWidth: 720, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
            // the comment the page was opened for, or one the owner asked to see: its file is unfolded, then it is brought into view
            .task(id: page?.files.isEmpty == false ? thread : nil) {
                guard let thread, let now = store.changes(id, showSettled: showSettled, thread: thread) else { return }
                // the line it stands under is what the page scrolls to: the comment follows right below
                guard let spot = now.threads.first(where: { $0.id == thread }).map({ Spot(file: $0.file, line: $0.line, side: "new") })
                    ?? now.notes.first(where: { $0.id == thread }).map({ Spot(file: $0.file, line: $0.line, side: $0.side) }) else { return }
                open[spot.file] = true
                try? await Task.sleep(for: .milliseconds(400))
                if !Task.isCancelled { withAnimation { proxy.scrollTo(spot.mark, anchor: .top) } }
            }
            .task(id: goingTo) {
                guard let file = goingTo else { return }
                open[file] = true
                try? await Task.sleep(for: .milliseconds(300))
                if !Task.isCancelled { withAnimation { proxy.scrollTo(Spot.head(file), anchor: .top) } }
                goingTo = nil
            }
        }
        .background(Palette.paper)
        .navigationTitle("Changes")
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Palette.paper, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
        .safeAreaInset(edge: .bottom, spacing: 0) { if let page, !page.bare { bottom(page) } }
        .task(id: id) { await store.loadChanges(id) }
        // the questions about a published pull request's lines, task or not, and their answers
        .task(id: page?.onlyLocal == false ? id : nil) { if page?.onlyLocal == false { await store.followConversation(LineAsk.scope(id)) } }
        .refreshable {
            await store.refresh()
            await store.loadChanges(id)
        }
        .sheet(item: $asked) { ConfirmSheet(asked: $0) }
        .sheet(isPresented: $askingReview) {
            if let ask = store.changes(id, showSettled: false, thread: nil)?.askReview { ReviewAskSheet(ask: ask) }
        }
    }

    // MARK: what it is

    @ViewBuilder
    private func head(_ page: ChangesPage) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            // the ticket it is for, quietly: its key to the task and the tracker, and the task's title
            if let ticket = page.ticket {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    KeyLinks(keys: [ticket.key])
                    if !ticket.title.isEmpty { Text(verbatim: "· " + ticket.title).font(Type.small).foregroundStyle(Palette.soft).lineLimit(2) }
                    if !ticket.also.isEmpty {
                        Text("also").font(Type.small).foregroundStyle(Palette.soft)
                        KeyLinks(keys: ticket.also)
                    }
                }
            } else if let task = page.task {
                NavigationLink(value: task.to) { Text(task.label).font(Type.small).multilineTextAlignment(.leading) }.foregroundStyle(Palette.accent)
            }
            Text(page.title).font(Type.heading).accessibilityAddTraits(.isHeader)
            if !page.badge.isEmpty { Pill(text: page.badge) }
            Text(page.name).font(Type.small).foregroundStyle(Palette.soft)
            if !page.baseWarning.isEmpty { Text(page.baseWarning).font(Type.small).foregroundStyle(Palette.warn) }
            if !page.reviewers.isEmpty { Text(page.reviewers).font(Type.small).foregroundStyle(Palette.soft) }
            if !page.bots.isEmpty { Text(verbatim: page.bots).font(Type.small).foregroundStyle(Palette.soft) }
            // merge, fix, push and close in one row under the title; why it cannot be merged said calmly
            ForEach(page.actionNotes, id: \.self) { Text($0).font(Type.small).foregroundStyle(Palette.soft) }
            if !page.actions.isEmpty {
                Flow {
                    ForEach(page.actions, id: \.label) { offer in
                        if offer.picks {
                            PickingButton(label: offer.label, primary: offer.primary) { take(offer, picker: $0) }
                        } else if offer.primary {
                            Button(offer.label) { take(offer) }.buttonStyle(PrimaryButton())
                        } else {
                            Button(offer.label) { take(offer) }.buttonStyle(PlainButton())
                        }
                    }
                }
                .disabled(busy)
            }
            if page.hostLink != nil || page.askReview != nil {
                Flow {
                    if let ask = page.askReview { Button(ask.button) { askingReview = true }.buttonStyle(PlainButton()) }
                    if let out = page.hostLink, let url = URL(string: out.link) {
                        Link(destination: url) { Label(out.label, systemImage: "arrow.up.right.square") }
                            .font(Type.small.weight(.medium)).tint(Palette.accent).frame(minHeight: 44)
                    }
                }
            }
        }
        .padding(.horizontal, 16)

        if !page.siblings.isEmpty {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    ForEach(page.siblings) { other in
                        Button {
                            editing = nil
                            thread = nil
                            id = other.id
                        } label: {
                            HStack(spacing: 6) {
                                Text(other.kind).fontWeight(.semibold)
                                Text(other.repo).foregroundStyle(Palette.soft)
                                if !other.badge.isEmpty { Pill(text: other.badge) }
                            }
                            .font(Type.small)
                            .padding(.horizontal, 12).frame(minHeight: 44)
                            .background(other.current ? Palette.accentSoft : Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
                            .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(other.current ? .clear : Palette.line))
                        }
                        .buttonStyle(.plain)
                        .accessibilityAddTraits(other.current ? .isSelected : [])
                    }
                }
                .padding(.horizontal, 16)
            }
            .accessibilityLabel("Pull requests of this task")
        }

        Group {
            if let publish = page.publish { PublishBox(publish: publish) }
            if let plaque = page.plaque {
                plate(Palette.raised) {
                    Text(plaque.title).font(Type.title)
                    Text(plaque.text).font(Type.body).foregroundStyle(Palette.soft)
                    if plaque.answer { Button("Answer") { ways.home() }.buttonStyle(PrimaryButton()).padding(.top, 4) }
                }
            } else {
                plate(page.wrong ? Palette.warnSoft : Palette.raised) {
                    TurnLine(turn: page.turn, text: page.turnText)
                    if let fix = page.askFix { Button(fix.label) { take(fix) }.buttonStyle(PlainButton()).disabled(busy).padding(.top, 4) }
                }
            }
        }
        .padding(.horizontal, 16)
    }

    /// What a reviewer asked: who and when, their words, and each open conversation with its code; all plain text.
    @ViewBuilder
    private func asked(_ a: ChangesAsked) -> some View {
        Fold("What was asked" + (a.threads.isEmpty ? "" : " · \(a.threads.count)"), open: true) {
            VStack(alignment: .leading, spacing: 6) {
                Text(a.person + " · " + a.time).font(Type.small).foregroundStyle(Palette.soft)
                if let out = a.link, let url = URL(string: out.link) {
                    Link(out.label, destination: url).font(Type.small.weight(.medium)).tint(Palette.accent)
                }
                if !a.summary.isEmpty { Text(verbatim: a.summary).font(Type.body).frame(maxWidth: .infinity, alignment: .leading) }
                ForEach(a.threads) { t in
                    VStack(alignment: .leading, spacing: 4) {
                        if !t.place.isEmpty { Text(verbatim: t.place).font(.system(.footnote, design: .monospaced)).foregroundStyle(Palette.soft) }
                        if !t.code.isEmpty {
                            ScrollView(.horizontal, showsIndicators: false) {
                                Text(verbatim: t.code).font(.system(.footnote, design: .monospaced)).foregroundStyle(Palette.soft).fixedSize()
                                    .padding(.horizontal, 10).padding(.vertical, 6)
                            }
                            .background(Palette.raised, in: RoundedRectangle(cornerRadius: 6))
                        }
                        ForEach(Array(t.comments.enumerated()), id: \.offset) { _, c in
                            Text(c.person + " · " + c.time).font(Type.small).foregroundStyle(Palette.soft)
                            Text(verbatim: c.text).font(Type.body).frame(maxWidth: .infinity, alignment: .leading)
                        }
                        if let out = t.link, let url = URL(string: out.link) {
                            Link(out.label, destination: url).font(Type.small.weight(.medium)).tint(Palette.accent)
                        }
                    }
                    .padding(.top, 8)
                }
            }
        }
    }

    @ViewBuilder
    private func about(_ page: ChangesPage) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            if let a = page.asked { asked(a) }
            if !page.description.isEmpty {
                Fold("Description") { Text(page.description.marked).font(Type.body).frame(maxWidth: .infinity, alignment: .leading) }
            }
            if !page.commits.isEmpty {
                Fold(page.commitsTitle + (page.commitsNote.isEmpty ? "" : " · " + page.commitsNote), open: !page.commitsNote.isEmpty) {
                    ForEach(page.commits) { c in
                        VStack(alignment: .leading, spacing: 2) {
                            Text(c.title).font(Type.body)
                            HStack(spacing: 6) {
                                if let url = URL(string: c.link), !c.link.isEmpty {
                                    Link(c.hash, destination: url).font(Type.small).tint(Palette.accent).accessibilityHint("Opens the commit")
                                } else {
                                    Text(c.hash).font(Type.small).foregroundStyle(Palette.soft)
                                }
                                Text(c.note).font(Type.small).foregroundStyle(Palette.soft)
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    if !page.commitsMore.isEmpty { Text(page.commitsMore).font(Type.small).foregroundStyle(Palette.soft) }
                }
            }
            Fold("Checks · " + page.checksNote, open: page.checksWrong || page.testing?.report != nil, wrong: page.checksWrong, busy: page.checksRunning) {
                if !page.checksEmpty.isEmpty { Text(page.checksEmpty).font(Type.body).foregroundStyle(Palette.soft) }
                ForEach(page.checks) { check in
                    VStack(alignment: .leading, spacing: 2) {
                        (Text(check.glyph + " ").foregroundStyle(check.failed ? Palette.warn : check.state == "passed" ? Palette.good : Palette.soft)
                            + Text(check.name) + Text(" " + check.state).foregroundStyle(Palette.soft)).font(Type.body)
                        if !check.why.isEmpty { Text(check.why).font(Type.small).foregroundStyle(Palette.soft).padding(.leading, 18) }
                    }
                }
                if let tests = page.testsLine { Text(tests).font(Type.body).foregroundStyle(page.testsFailed ? Palette.warn : Palette.soft) }
                if let report = page.testing?.report { TestReportView(report: report) }
            }
        }
        .padding(.horizontal, 16)
    }

    /// Shows a reviewer's open comment in the code.
    private func show(_ line: ThreadLine) {
        thread = nil // so that the same comment can be asked for again
        Task { thread = line.id; open[line.file] = true }
    }

    /// Above the code: how many comments wait for the owner's reply, and each named with who wrote it, in the order of the code.
    /// "see" and "next ›" go to those under a line shown here; one on no line shown here keeps its file and the way to it on the code host.
    @ViewBuilder
    private func threads(_ page: ChangesPage) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            if !page.openThreads.isEmpty {
                let placed = page.openThreads.filter(\.placed)
                HStack(spacing: 10) {
                    Text(page.commentsLine).font(Type.small).foregroundStyle(Palette.soft)
                    if !placed.isEmpty {
                        Button("next ›") {
                            let at = placed.firstIndex { $0.id == lastNext } ?? -1
                            let line = placed[(at + 1) % placed.count]
                            lastNext = line.id
                            show(line)
                        }
                        .font(Type.small.weight(.medium)).tint(Palette.accent)
                        .accessibilityHint("Shows the next open comment in the code")
                    }
                }
                ForEach(placed + page.openThreads.filter { !$0.placed }) { line in
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(verbatim: (line.placed || line.file.isEmpty ? "" : line.file + " · ") + line.text).font(Type.small).lineLimit(2)
                        if line.placed {
                            Button("see") { lastNext = line.id; show(line) }
                                .font(Type.small.weight(.medium)).tint(Palette.accent).buttonStyle(.borderless)
                                .accessibilityHint("Shows this comment in the code")
                        } else if let out = line.link, let url = URL(string: out.link) {
                            Link(out.label, destination: url).font(Type.small.weight(.medium)).tint(Palette.accent)
                        }
                    }
                }
            }
        }
        .padding(.horizontal, 16)
    }

    // MARK: the code

    @ViewBuilder
    private func code(_ page: ChangesPage) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if let none = page.noCode {
                Text(none).font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 12)
            } else if page.files.isEmpty {
                Text("Loading the changes…").font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 12)
            }
            if let hint = page.hint { Text(hint).font(Type.small).foregroundStyle(Palette.soft) }
            if !page.files.isEmpty {
                if !page.settled.isEmpty {
                    Flow {
                        Text(page.settled).font(Type.small).foregroundStyle(Palette.soft)
                        Button(page.settledButton) { showSettled.toggle() }.font(Type.small.weight(.medium)).foregroundStyle(Palette.accent).frame(minHeight: 44)
                    }
                }
                ChangedFiles(files: page.files, open: $open, comments: page.commentCounts,
                             onTalk: { file in if let line = page.openThreads.first(where: { $0.file == file }) { show(line) } },
                             all: { ways.go(.code(page.id, view: .allFiles)) }) { goingTo = $0 }
            }
        }
        .padding(.horizontal, 16)

        DiffList(files: page.files, marked: { name in page.notes.contains { $0.file == name } || page.threads.contains { $0.file == name } },
                 open: $open, editing: $editing, whole: { ways.go(.code(page.id, view: .file($0))) }) { spot, here in
            if spot.side == "new" {
                ForEach(page.threads.filter { $0.file == spot.file && $0.line == spot.line }) { box in
                    UnderLine { ThreadView(box: box, ask: { asked = $0 }, talk: { if case .task(let key)? = page.task?.to { ways.go(.chat(task: key)) } }) }
                }
            }
            ForEach(page.notes.filter { $0.file == spot.file && $0.line == spot.line && $0.side == spot.side }) { box in
                UnderLine { NoteView(box: box) }
            }
            if !page.onlyLocal { AskedUnder(scope: LineAsk.scope(page.id), spot: spot) }
            if here { UnderLine { LineEditor(pr: page.id, spot: spot, editor: page.editor, ask: { asked = $0 }, close: { editing = nil }) } }
        }
    }

    // MARK: what is done to all of it

    private func bottom(_ page: ChangesPage) -> some View {
        Group {
            if !page.bottomNotes.isEmpty || !page.offers.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(page.bottomNotes, id: \.self) { Text($0).font(Type.small).foregroundStyle(Palette.soft) }
                    if !page.offers.isEmpty {
                        Flow {
                            ForEach(page.offers, id: \.label) { offer in
                                if offer.picks {
                                    PickingButton(label: offer.label, primary: offer.primary) { take(offer, picker: $0) }
                                } else if offer.primary {
                                    Button(offer.label) { take(offer) }.buttonStyle(PrimaryButton()).disabled(offer.label == "Approve" && page.approveDisabled)
                                } else {
                                    Button(offer.label) { take(offer) }.buttonStyle(PlainButton())
                                }
                            }
                        }
                        .disabled(busy)
                    }
                }
                .bottomBar()
            }
        }
    }

    /// Does what an offer names: at once, or after the owner's yes to its question.
    private func take(_ offer: Offer, picker: Picker = Picker()) {
        let go = { (why: String) in
            var action = picker.on(offer.action)
            if !why.isEmpty { action.text = why }
            let done = await store.act(action, done: offer.done)
            if done, let then = offer.then { ways.go(then) }
            return done
        }
        if let confirm = offer.confirm {
            asked = Asked(confirm: confirm, run: { await go("") }, runWhy: go)
        } else {
            busy = true
            Task {
                _ = await go("")
                busy = false
            }
        }
    }

    private func plate(_ colour: Color, @ViewBuilder content: () -> some View) -> some View { Plate(colour: colour, content: content) }
}

/// An approved branch: the words, the command, and the button that copies it.
struct PublishBox: View {
    @Environment(Store.self) private var store
    var publish: Publish

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(publish.words).font(Type.body)
            Text(publish.command).font(.system(.footnote, design: .monospaced)).textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(10).background(Palette.surface, in: RoundedRectangle(cornerRadius: 8))
                .overlay(RoundedRectangle(cornerRadius: 8).stroke(Palette.line))
            if !publish.toPush.isEmpty { Text(publish.toPush).font(Type.small).foregroundStyle(Palette.soft) }
            Button("Copy the command") {
                UIPasteboard.general.string = publish.command
                store.say("Copied")
            }
            .buttonStyle(PlainButton())
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 14).padding(.vertical, 12)
        .background(Palette.raised, in: RoundedRectangle(cornerRadius: 12))
    }
}

/// A reviewer's comment and the ways to answer it.
private struct ThreadView: View {
    @Environment(Store.self) private var store
    var box: ThreadBox
    var ask: (Asked) -> Void
    /// Opens the conversation about the task, where the assistant answers what was handed to it to discuss.
    var talk: () -> Void
    @State private var writing = false
    @State private var text = ""
    @State private var busy = false

    var body: some View {
        // what was said before, from the start of the conversation, then the last word with its buttons
        ForEach(Array(box.earlier.enumerated()), id: \.offset) { _, c in
            Text(verbatim: c.person + " · " + c.time).font(Type.small).foregroundStyle(Palette.soft)
            Text(verbatim: c.text).font(Type.body)
        }
        (Text(box.who).fontWeight(.semibold) + Text(box.when.isEmpty ? "" : " · " + box.when).foregroundStyle(Palette.soft)).font(Type.small)
        Text(box.text).font(Type.body)
        if !box.open {
            Text(box.closed).font(Type.small).foregroundStyle(Palette.soft)
        } else if !box.draft.isEmpty {
            Text(box.draftNote).font(Type.small).foregroundStyle(Palette.soft)
            if writing { InputBox(placeholder: "Your reply", text: $text) } else { Quote(text: box.draft) }
            Flow {
                if writing {
                    Button(box.pushFix ? "Push fix and reply" : "Publish my version") { publish(text.trimmed) }.buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
                } else {
                    Button(box.pushFix ? "Push fix and reply" : "Publish as it is") { publish(box.draft) }.buttonStyle(PrimaryButton())
                }
                Button(writing ? "Cancel editing" : "Edit first") {
                    if !writing { text = box.draft }
                    writing.toggle()
                }
                .buttonStyle(PlainButton())
                Button("Do not reply") { send(Action(type: "thread.skip", id: box.id), nil) }.buttonStyle(PlainButton())
            }
            .disabled(busy)
        } else if writing {
            InputBox(placeholder: box.placeholder, text: $text)
            Flow {
                Button("Publish my reply") { publish(text.trimmed) }.buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
                Button("Cancel") { writing = false }.buttonStyle(PlainButton())
            }
        } else {
            if !box.noDraft.isEmpty { Text(box.noDraft).font(Type.small).foregroundStyle(Palette.soft) }
            Flow {
                if box.replyLabel == "Reply" {
                    Button(box.replyLabel) { writing = true }.buttonStyle(PrimaryButton())
                } else {
                    Button(box.replyLabel) { writing = true }.buttonStyle(PlainButton())
                }
                if box.canHand { // the comment goes to the assistant of the task: to talk it over, or to fix it one of two ways
                    Button("Discuss") { hand("discuss", "The assistant reads it and answers in the task's chat") }.buttonStyle(PlainButton())
                    Button("Fix quickly") { hand("quick", "The assistant fixes it, without the second review") }.buttonStyle(PlainButton())
                    Button("Fix and check") { hand("full", "The assistant fixes it, tests it and has it reviewed") }.buttonStyle(PlainButton())
                }
                if box.canSkip { Button("Do not reply") { send(Action(type: "thread.skip", id: box.id), box.skipDone) }.buttonStyle(PlainButton()) }
            }
            .disabled(busy)
        }
    }

    /// A reply goes to the code host under the owner's name, so it is asked about once more.
    private func publish(_ reply: String) {
        guard !reply.isEmpty else { return }
        let (id, done, push) = (box.id, box.publishDone, box.pushFix)
        // a reply that speaks of a fix not pushed yet goes out only with that push
        let confirm = push ? Confirm(title: "Push the fix and publish this reply?", lines: box.publishLines, quote: reply, yes: "Push and reply")
            : Confirm(title: "Publish this reply?", lines: box.publishLines, quote: reply, yes: "Publish the reply")
        ask(Asked(confirm: confirm) { [store] in
            await store.act(Action(type: push ? "thread.pushReply" : "thread.publish", id: id, text: reply), done: done)
        })
    }

    private func hand(_ mode: String, _ said: String) {
        send(Action(type: "thread.work", id: box.id, mode: mode), said) { if mode == "discuss" { talk() } }
    }

    private func send(_ action: Action, _ done: String?, then: @escaping () -> Void = {}) {
        busy = true
        Task {
            if await store.act(action, done: done) { then() }
            busy = false
        }
    }
}

/// What the owner wrote under a line: a comment for colleagues, or a dialogue with the assistant.
private struct NoteView: View {
    @Environment(Store.self) private var store
    var box: NoteBox
    @State private var replying = false
    @State private var text = ""
    /// A resolved dialogue is one line until the owner asks for it.
    @State private var seen = false
    @State private var busy = false

    var body: some View {
        if !box.forReviewers.isEmpty {
            Text(box.forReviewers).font(Type.small).foregroundStyle(Palette.soft)
            Text(box.text).font(Type.body)
        } else if box.resolved, !seen {
            (Text("✓ Resolved").foregroundStyle(Palette.good) + Text(" · " + box.short).foregroundStyle(Palette.soft)).font(Type.small)
            Flow {
                Button("Show") { seen = true }.buttonStyle(PlainButton())
                Button("Reopen") { send(Action(type: "note.reopen", id: box.id), nil) }.buttonStyle(PlainButton())
            }
            .disabled(busy)
        } else {
            ForEach(Array(box.said.enumerated()), id: \.offset) { _, said in
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 4) {
                        if !said.mine { Image(systemName: "sparkles").font(.caption2).foregroundStyle(Palette.accent).accessibilityHidden(true) }
                        (Text(said.who).fontWeight(.semibold) + Text(said.when.isEmpty ? "" : " · " + said.when).foregroundStyle(Palette.soft)).font(Type.small)
                    }
                    Text(said.text).font(Type.body)
                }
            }
            if box.answering { Text("The assistant is answering…").font(Type.small).foregroundStyle(Palette.soft) }
            if replying { InputBox(placeholder: "Your reply", text: $text) }
            Flow {
                if replying {
                    Button("Reply") {
                        let reply = text.trimmed
                        busy = true
                        Task {
                            if await store.act(Action(type: "note.reply", id: box.id, text: reply)) { replying = false; text = "" }
                            busy = false
                        }
                    }
                    .buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
                    Button("Cancel") { replying = false }.buttonStyle(PlainButton())
                } else if box.resolved {
                    Text("✓ Resolved").font(Type.small).foregroundStyle(Palette.good)
                    Button("Reopen") { send(Action(type: "note.reopen", id: box.id), nil) }.buttonStyle(PlainButton())
                    Button("Hide") { seen = false }.buttonStyle(PlainButton())
                } else {
                    Button("Reply") { replying = true }.buttonStyle(PlainButton())
                    Button("Resolve") { send(Action(type: "note.resolve", id: box.id), "Resolved") }.buttonStyle(PlainButton())
                }
            }
            .disabled(busy)
        }
    }

    private func send(_ action: Action, _ done: String?) {
        busy = true
        Task {
            await store.act(action, done: done)
            busy = false
        }
    }
}

/// The questions the owner asked the assistant about one line, each with its answer under it, as the conversation was last read.
struct AskedUnder: View {
    @Environment(Store.self) private var store
    var scope: String
    var spot: Spot

    var body: some View {
        let asks = LineAsk.asks(store.talks[scope], pending: store.pending.filter { $0.scope == scope }.map(\.text),
                                file: spot.file, line: spot.line, side: spot.side, now: store.now)
        ForEach(Array(asks.enumerated()), id: \.offset) { _, a in
            UnderLine {
                (Text(LineAsk.asked).fontWeight(.semibold) + Text(a.whenAsked.isEmpty ? "" : " · " + a.whenAsked).foregroundStyle(Palette.soft)).font(Type.small)
                Text(a.question).font(Type.body)
                HStack(spacing: 4) {
                    Image(systemName: "sparkles").font(.caption2).foregroundStyle(Palette.accent).accessibilityHidden(true)
                    if a.answer.isEmpty {
                        Text(a.status).font(Type.small).foregroundStyle(Palette.soft)
                    } else {
                        Text("The assistant").font(Type.small).fontWeight(.semibold)
                    }
                }
                if !a.answer.isEmpty { MarkdownText(text: a.answer) }
            }
        }
    }
}

/// The box under a line the owner tapped: a comment for the people on the code host, or a question for the assistant.
private struct LineEditor: View {
    @Environment(Store.self) private var store
    var pr: String
    var spot: Spot
    var editor: Editor
    var ask: (Asked) -> Void
    var close: () -> Void
    @State private var text = ""
    @State private var busy = false
    @FocusState private var typing: Bool

    var body: some View {
        InputBox(placeholder: editor.placeholder, text: $text).focused($typing).onAppear { typing = true }
            .accessibilityLabel("Comment on line \(spot.line)")
        Flow {
            if !editor.discuss.isEmpty { button(editor.discuss, discuss) }
            if !editor.comment.isEmpty { button(editor.comment, comment) }
            Button("Close", action: close).buttonStyle(PlainButton())
        }
        .disabled(busy)
        if !editor.hint.isEmpty { Text(editor.hint).font(Type.small).foregroundStyle(Palette.soft) }
    }

    @ViewBuilder
    private func button(_ label: String, _ run: @escaping () -> Void) -> some View {
        if label == editor.first {
            Button(label, action: run).buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
        } else {
            Button(label, action: run).buttonStyle(PlainButton()).disabled(text.trimmed.isEmpty)
        }
    }

    private func onLine(_ type: String) -> Action {
        Action(type: type, text: text.trimmed, pr: pr, file: spot.file, line: spot.line, side: spot.side)
    }

    /// With the assistant, task or not: a note under the line on a local branch; once published, a question in the pull request's own
    /// conversation, shown under the line it quotes. The assistant only reads.
    private func discuss() {
        if editor.onlyLocal { return send(onLine("note.add"), nil) }
        let question = Action(type: "pr.ask", text: LineAsk.quote(file: spot.file, line: spot.line, side: spot.side, code: spot.code, text: text.trimmed), pr: pr)
        close()
        Task { [store, pr] in await store.send(LineAsk.scope(pr), question) }
    }

    /// For people: on a local branch it is kept and posted with the branch, or, with one's own data, the page says why it cannot be yet;
    /// once published it goes to the code host after one more yes.
    private func comment() {
        if !editor.notYet.isEmpty { return store.say(editor.notYet, wrong: true) }
        let action = onLine("line.comment"), done = editor.commentDone
        guard !editor.there.isEmpty else { return send(action, done) }
        let confirm = Confirm(title: "Post this comment?", lines: ["It will be posted on \(editor.there) under your name, on line \(spot.line) of \(spot.file)."],
                              quote: text.trimmed, yes: "Post my comment")
        ask(Asked(confirm: confirm) { [store, close] in
            let posted = await store.act(action, done: done)
            if posted { close() }
            return posted
        })
    }

    private func send(_ action: Action, _ done: String?) {
        busy = true
        Task {
            if await store.act(action, done: done) { close() }
            busy = false
        }
    }
}

/// What is known of the pull request's tests: on the code host, the assistant's own, and clicked through in the app.
private struct TestsView: View {
    var tests: TestsTab

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            RowCard {
                Text(TestsTab.checksTitle).font(Type.title)
                if !tests.checksEmpty.isEmpty { Text(tests.checksEmpty).font(Type.body).foregroundStyle(Palette.soft) }
                ForEach(tests.checks) { check in
                    VStack(alignment: .leading, spacing: 2) {
                        (Text(check.glyph + " ").foregroundStyle(check.failed ? Palette.warn : check.state == "passed" ? Palette.good : Palette.soft)
                            + Text(check.name) + Text(" " + check.state).foregroundStyle(Palette.soft)).font(Type.body)
                        if !check.why.isEmpty { Text(check.why).font(Type.small).foregroundStyle(Palette.soft).padding(.leading, 18) }
                    }
                }
            }
            RowCard {
                Text(TestsTab.ownTitle).font(Type.title)
                if let own = tests.own {
                    Text(own).font(Type.body).foregroundStyle(tests.ownFailed ? Palette.warn : Palette.ink)
                    ForEach(tests.ownNotes, id: \.self) { Text("• " + $0).font(Type.small).foregroundStyle(Palette.soft) }
                } else {
                    Text(tests.ownEmpty).font(Type.body).foregroundStyle(Palette.soft)
                }
            }
            RowCard {
                Text(TestsTab.scenariosTitle + (tests.scenarios.isEmpty ? "" : " (\(tests.scenarios.count))")).font(Type.title)
                if !tests.scenariosEmpty.isEmpty { Text(tests.scenariosEmpty).font(Type.body).foregroundStyle(Palette.soft) }
                ForEach(tests.scenarios) { ScenarioView(row: $0) }
            }
        }
    }
}

private struct ScenarioView: View {
    var row: TestsTab.ScenarioRow

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(row.glyph).foregroundStyle(colour(row.tone)).accessibilityHidden(true)
                Text(row.title).font(Type.body.weight(.semibold))
            }
            Text(row.meta.joined(separator: " · ")).font(Type.small).foregroundStyle(Palette.soft)
            if !row.error.isEmpty { Text(row.error).font(Type.small).foregroundStyle(Palette.warn) }
            Fold(TestsTab.stepsTitle) {
                ForEach(Array(row.steps.enumerated()), id: \.offset) { Text("\($0.offset + 1). " + $0.element).font(Type.body) }
                Text(TestsTab.expectedTitle).font(Type.small).foregroundStyle(Palette.soft)
                ForEach(row.expected, id: \.self) { Text("• " + $0).font(Type.body) }
                if !row.lastRun.isEmpty {
                    Text(TestsTab.lastRunTitle).font(Type.small).foregroundStyle(Palette.soft)
                    ForEach(Array(row.lastRun.enumerated()), id: \.offset) { _, step in
                        (Text(step.ok ? "✓" : "✕").foregroundStyle(step.ok ? Palette.good : Palette.warn) + Text(" " + step.text)).font(Type.body)
                    }
                }
            }
        }
        .padding(.vertical, 6)
    }

    private func colour(_ tone: String) -> Color {
        switch tone {
        case "passed": Palette.good
        case "failed": Palette.warn
        case "running": Palette.accent
        default: Palette.soft
        }
    }
}

/// Asking colleagues for a review, under the owner's name.
private struct ReviewAskSheet: View {
    @Environment(Store.self) private var store
    @Environment(\.dismiss) private var dismiss
    var ask: ReviewAsk
    @State private var text = ""
    @State private var busy = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text(ask.title).font(Type.heading).accessibilityAddTraits(.isHeader)
                Text(ask.header).font(Type.body.weight(.semibold))
                FormField(label: ask.label, placeholder: ask.placeholder, text: Binding { text } set: { text = String($0.prefix(300)) })
                if !ask.known.isEmpty {
                    Flow {
                        Text(ReviewAsk.knownTitle).font(Type.small).foregroundStyle(Palette.soft)
                        ForEach(ask.known) { who in
                            Button(who.name) { text = ReviewAsk.adding(who.login, to: text) }.buttonStyle(PlainButton())
                        }
                    }
                }
                Text(ask.note).font(Type.small).foregroundStyle(Palette.soft)
                Flow {
                    Button(busy ? "One moment…" : ask.yes) {
                        guard let action = ask.action(text: text) else { return }
                        busy = true
                        Task {
                            if await store.act(action, done: ask.done) { dismiss() }
                            busy = false
                        }
                    }
                    .buttonStyle(PrimaryButton()).disabled(busy || ask.action(text: text) == nil)
                    Button("Cancel") { dismiss() }.buttonStyle(PlainButton())
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(20)
        }
        .background(Palette.paper)
        .presentationDetents([.medium, .large])
    }
}
