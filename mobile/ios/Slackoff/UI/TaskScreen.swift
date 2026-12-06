// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One task's page. The words come from TaskPage; this draws them.

import SwiftUI

struct TaskScreen: View {
    @Environment(Store.self) private var store
    var key: String
    @State private var busy = false
    @State private var picker = Picker()
    @State private var picking = false
    @State private var asked: Asked?
    @State private var writing = false
    /// A part can be open at the start (-taskPart ticket|plan|close), which is how its picture is taken.
    @State private var part = UserDefaults.standard.string(forKey: "taskPart")
    @State private var plan: String?
    @AppStorage("ticketShort") private var ticketShort = true

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                if let page = store.task(key) {
                    content(page)
                } else {
                    Text("This task no longer exists.").font(Type.body).foregroundStyle(Palette.soft)
                }
            }
            .padding(.horizontal, 16).padding(.top, 10).padding(.bottom, 32)
            .frame(maxWidth: 720, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .background(Palette.paper)
        .navigationTitle(key)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Palette.paper, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar) // a bar, so that the way back does not float over the page
        .refreshable { await store.refresh() }
        .task(id: key) {
            await store.loadTask(key)
            if part == "plan", let page = store.task(key), page.planEdit != nil { plan = page.plan }
            if part == "close", let close = store.task(key)?.close { ask(close) }
        }
        .sheet(item: $asked) { ConfirmSheet(asked: $0) }
        .sheet(isPresented: $writing) {
            if let ask = store.task(key)?.writeDocument { DocumentSheet(ask: ask) }
        }
    }

    @ViewBuilder
    private func content(_ page: TaskPage) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(page.crumb).font(Type.small).foregroundStyle(Palette.soft)
            Text(page.title).font(Type.heading).accessibilityAddTraits(.isHeader)
            if page.close != nil || page.writeDocument != nil { // the page's own actions, under its head
                Flow {
                    if let close = page.close { Button(close.label) { ask(close) }.buttonStyle(PlainButton()) }
                    if page.writeDocument != nil { Button(DocumentAsk.open) { writing = true }.buttonStyle(PlainButton()) }
                }
                .padding(.top, 4)
            }
            if let w = page.writingDocument { Text(w).font(Type.small).foregroundStyle(Palette.soft).padding(.top, 2) }
        }

        // whose turn it is, what there is to do, and the one button for it, in one box
        if let closed = page.closedNote {
            plate(Palette.raised) { Text(closed).font(Type.body) }
        } else {
            plate(page.turn.kind == "problem" ? Palette.warnSoft : Palette.raised) {
                TurnLine(turn: page.turn)
                ForEach(page.lines, id: \.self) { Text(page.lines.count > 1 ? "• " + $0 : $0).font(Type.body) }
                if let problem = page.problem { Text("▲ " + problem).font(Type.body).foregroundStyle(Palette.warn) }
                if !page.buttonNote.isEmpty { Text(page.buttonNote).font(Type.small).foregroundStyle(Palette.soft) }
                if page.button != nil || page.chat != nil || page.night != nil || page.queuedForNight != nil {
                    Flow { // what the page expects, and the way to talk about it, in the box that says whose turn it is
                        if let button = page.button {
                            WithPicker(label: busy ? "One moment…" : button.label, picker: $picker, open: $picking) { press(button) }.disabled(busy)
                        }
                        if let night = page.night {
                            Button(night.label) { press(night, picked: false) }.buttonStyle(PlainButton()).disabled(busy)
                                .accessibilityHint(TaskPage.nightTitle)
                        }
                        if let queued = page.queuedForNight { Text(queued).font(Type.small).foregroundStyle(Palette.soft) }
                        if let chat = page.chat { NavigationLink(chat.label, value: chat.to).buttonStyle(PlainButton()) }
                    }
                    .padding(.top, 4)
                }
            }
        }

        ForEach(page.publishes) { PublishBox(publish: $0) }

        if !page.stages.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                StageRail(count: page.stages.count, at: page.stage)
                (Text(page.stages[page.stage]).fontWeight(.semibold) + Text(page.stageSince.isEmpty ? "" : " · " + page.stageSince).foregroundStyle(Palette.soft))
                    .font(Type.body)
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("Stage \(page.stage + 1) of \(page.stages.count): \(page.stages[page.stage])")
        }
        if let drafts = page.draftsNote { Text(drafts).font(Type.body).foregroundStyle(Palette.soft) }

        block(page.ticketTitle) { ticket(page) }
        if let pulls = page.pulls { TaskPullsView(list: pulls) }

        if let code = page.code {
            block("Code") {
                if code.isEmpty {
                    Text("No code yet.").font(Type.body).foregroundStyle(Palette.soft)
                } else if page.everythingMerged {
                    Fold("Everything is merged") { rows(code) }
                } else {
                    rows(code)
                }
            }
        }

        if !page.openItems.isEmpty {
            Fold("Open questions and blockers (\(page.openItems.count))", open: page.blocked) {
                ForEach(page.openItems, id: \.self) { Text($0).font(Type.body) }
            }
        }
        if !page.plan.isEmpty {
            Fold("Plan", open: page.planOpen || part == "plan") { planBody(page) }
        }
        if !page.decisions.isEmpty {
            Fold("Decisions (\(page.decisions.count))") {
                ForEach(page.decisions, id: \.self) { Text("• " + $0).font(Type.body) }
            }
        }
        if !page.documents.isEmpty {
            Fold(TaskPage.documentsTitle + " (\(page.documents.count))") {
                ForEach(page.documents) { doc in
                    VStack(alignment: .leading, spacing: 2) {
                        if let to = doc.to {
                            NavigationLink(doc.label, value: to).font(Type.body).tint(Palette.accent)
                        } else if let link = doc.link.flatMap(URL.init(string:)) {
                            Link(doc.label, destination: link).font(Type.body).tint(Palette.accent)
                        } else {
                            Text(doc.label).font(Type.body)
                        }
                        if !doc.note.isEmpty { Text(doc.note).font(Type.small).foregroundStyle(Palette.soft) }
                    }
                    .padding(.vertical, 2)
                }
            }
        }
        if page.code != nil {
            Fold("What the assistant did") {
                if let doing = page.doing { Text(doing).font(Type.body) }
                if let tests = page.tests { Text(tests).font(Type.body).foregroundStyle(page.testsFailed ? Palette.warn : Palette.soft) }
                ForEach(page.notes, id: \.self) { Text("• " + $0).font(Type.body).foregroundStyle(Palette.soft) }
                if !page.notesWent.isEmpty { Text(page.notesWent).font(Type.small).foregroundStyle(Palette.soft) }
                ForEach(Array(page.did.enumerated()), id: \.offset) { _, line in Text(line).font(Type.body) }
            }
        }
    }

    /// The ticket: what the assistant made of it or its own words, who wrote it, and its comments.
    @ViewBuilder
    private func ticket(_ page: TaskPage) -> some View {
        if page.readingTicket {
            Text("Reading the ticket…").font(Type.body).foregroundStyle(Palette.soft)
        } else if let t = page.ticket {
            let short = t.hasShort && ticketShort
            if t.hasShort {
                Segments(label: page.ticketTitle, options: [("short", TaskPage.shortVersion), ("original", TaskPage.originalText)],
                         chosen: Binding { short ? "short" : "original" } set: { ticketShort = $0 == "short" })
            }
            if short {
                Text(t.what).font(Type.body)
                Text(TicketText.neededTitle).font(Type.body).foregroundStyle(Palette.soft)
                ForEach(t.needed, id: \.self) { Text("• " + $0).font(Type.body) }
            } else {
                MarkdownText(text: t.original)
            }
            // who wrote it, and on the same line the way to the tracker, a link in the accent
            (Text(t.byline).foregroundStyle(Palette.soft) + Text(page.tracker.flatMap(URL.init(string:)).map { AttributedString(" · ") + trackerLink($0) } ?? AttributedString()))
                .font(Type.small).tint(Palette.accent)
            if !t.comments.isEmpty {
                Fold(TaskPage.commentsTitle(t.comments.count), open: part == "ticket") {
                    ForEach(t.comments) { CommentView(comment: $0, key: page.key, ask: { asked = $0 }) }
                }
            }
        } else {
            Text(page.summary).font(Type.body)
            if page.ticketFailed {
                HStack(spacing: 4) {
                    Text(TaskPage.ticketFailed + " ·").foregroundStyle(Palette.soft)
                    Button(TaskPage.tryAgain) { Task { await store.loadTask(page.key, again: true) } }.tint(Palette.accent)
                }
                .font(Type.small)
            }
            if let link = page.tracker.flatMap(URL.init(string:)) { Text(trackerLink(link, "Open in the tracker")).font(Type.body).tint(Palette.accent) }
        }
    }

    /// The way to the ticket in the tracker, underlined in the accent so that it reads as a link.
    private func trackerLink(_ url: URL, _ words: String = "open in the tracker") -> AttributedString {
        var link = AttributedString(words)
        link.link = url
        link.foregroundColor = Palette.accent
        link.underlineStyle = .single
        return link
    }

    /// The plan, and while it waits for the owner's yes a way to change it by hand.
    @ViewBuilder
    private func planBody(_ page: TaskPage) -> some View {
        if let edit = page.planEdit, let typed = plan {
            InputBox(placeholder: TaskPage.planLabel, text: Binding { typed } set: { plan = $0 }).accessibilityLabel(TaskPage.planLabel)
            Flow {
                Button(TaskPage.savePlan) {
                    let text = typed.trimmed
                    guard !text.isEmpty else { return }
                    if text == page.plan.trimmed { plan = nil; return }
                    var a = edit
                    a.text = text
                    Task { if await store.act(a, done: TaskPage.planChanged) { plan = nil } }
                }
                .buttonStyle(PrimaryButton())
                Button(TaskPage.cancel) { plan = nil }.buttonStyle(PlainButton())
            }
        } else {
            Text(page.plan.marked).font(Type.body).textSelection(.enabled)
            if page.planEdit != nil {
                Button(TaskPage.editPlan) { plan = page.plan }.buttonStyle(PlainButton()).padding(.top, 4)
                Text(TaskPage.editPlanNote).font(Type.small).foregroundStyle(Palette.soft)
            }
        }
    }

    private func ask(_ button: CardButton) {
        guard case .send(let action) = button.does, let confirm = button.confirm else { return }
        asked = Asked(confirm: confirm) { [store] in await store.act(action, done: button.done) }
    }

    /// The page's button; the choice of who answers goes with it, and is for this one press.
    private func press(_ button: CardButton, picked: Bool = true) {
        guard case .send(let action) = button.does, !busy else { return }
        busy = true
        Task {
            if await store.act(picked ? picker.on(action) : action, done: button.done), picked { picker = Picker() }
            busy = false
        }
    }

    private func plate(_ colour: Color, @ViewBuilder content: () -> some View) -> some View { Plate(colour: colour, content: content) }

    private func block(_ title: String, @ViewBuilder content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).font(Type.section).accessibilityAddTraits(.isHeader)
            content()
        }
        .padding(.top, 6)
    }

    private func rows(_ code: [CodeRow]) -> some View {
        ForEach(code) { row in
            NavigationLink(value: Place.changes(row.id)) {
                RowCard {
                    Text(row.title).font(Type.title).multilineTextAlignment(.leading)
                    Text([row.badge, row.name].filter { !$0.isEmpty }.joined(separator: " · ")).font(Type.small).foregroundStyle(Palette.soft)
                    TurnLine(turn: row.turn, text: row.text).multilineTextAlignment(.leading)
                    if !row.reviewers.isEmpty { Text(row.reviewers).font(Type.small).foregroundStyle(Palette.soft).multilineTextAlignment(.leading) }
                }
            }
            .buttonStyle(.plain)
        }
    }
}

/// The stages as a line with a stop for each: what is behind is filled, a larger dot stands where things are.
private struct StageRail: View {
    var count: Int
    var at: Int

    var body: some View {
        HStack(spacing: 0) {
            ForEach(0..<count, id: \.self) { i in
                if i > 0 { Rectangle().fill(i <= at ? Palette.clay : Palette.lineStrong).frame(height: 2) }
                Circle()
                    .fill(i <= at ? Palette.clay : Palette.paper)
                    .overlay(Circle().stroke(i <= at ? Palette.clay : Palette.lineStrong, lineWidth: 2))
                    .frame(width: i == at ? 14 : 8, height: i == at ? 14 : 8)
            }
        }
        .frame(height: 14)
    }
}

/// A comment in the tracker; the owner can answer it in person, after one confirmation.
private struct CommentView: View {
    @Environment(Store.self) private var store
    var comment: TicketText.Comment
    var key: String
    var ask: (Asked) -> Void
    @State private var reply: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(comment.head).font(Type.small).fontWeight(.semibold)
            Text(comment.text).font(Type.body)
            if let typed = reply {
                InputBox(placeholder: TaskPage.commentPlaceholder(key), text: Binding { typed } set: { reply = $0 })
                Flow {
                    Button(TaskPage.postInTracker) {
                        let text = typed.trimmed
                        guard !text.isEmpty else { return }
                        ask(Asked(confirm: TicketText.posting(text, on: key)) { [store, key] in
                            let ok = await store.act(Action(type: "ticket.comment", task: key, text: text))
                            if ok {
                                reply = nil
                                await store.loadTask(key, again: true)
                            }
                            return ok
                        })
                    }
                    .buttonStyle(PrimaryButton()).disabled(typed.trimmed.isEmpty)
                    Button(TaskPage.cancel) { reply = nil }.buttonStyle(PlainButton())
                }
            } else {
                Button(TaskPage.reply) { reply = "" }.buttonStyle(PlainButton())
            }
        }
        .padding(.vertical, 4)
    }
}
