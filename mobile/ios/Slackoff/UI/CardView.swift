// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One card of Home: a mark for where it comes from, what it is in words,
// then the thing itself.

import SwiftUI
import UIKit

struct CardView: View {
    @Environment(Store.self) private var store
    var card: HomeCard
    @State private var answering = false
    @State private var answer = ""
    @State private var busy = false
    @State private var asked: Asked?

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            SourceMark(source: card.source)
            VStack(alignment: .leading, spacing: 4) {
                Text(card.what).font(Type.what).foregroundStyle(card.wrong ? Palette.warn : Palette.ink)
                if !card.facts.isEmpty || !card.out.isEmpty {
                    HStack(alignment: .firstTextBaseline, spacing: 6) {
                        Text(card.facts.joined(separator: " · ")).font(Type.small).foregroundStyle(Palette.soft)
                        OutMark(link: card.out)
                    }
                }
                // the task of the same tracker key: a quiet word among the facts, not one more button
                if let key = card.key {
                    NavigationLink(value: key.to) { Text(key.label).font(Type.small).frame(minHeight: 44, alignment: .leading).contentShape(Rectangle()) }
                        .foregroundStyle(Palette.accent)
                        .accessibilityLabel("Open the task " + key.label)
                }
                ForEach(Array(card.pieces.enumerated()), id: \.offset) { _, piece in
                    self.piece(piece).fixedSize(horizontal: false, vertical: true) // every word is shown: a card grows with its text
                }
                if !card.buttons.isEmpty {
                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: 8) { buttons }
                        VStack(alignment: .leading, spacing: 8) { buttons }
                    }
                    .padding(.top, 6)
                    .disabled(busy)
                }
                if answering, let question = card.buttons.compactMap(\.question).first { ownAnswer(question) }
                if !card.link.isEmpty, let url = URL(string: card.link) {
                    Link(destination: url) { LeadLabel(text: ChatLook.openInChat) }
                        .foregroundStyle(Palette.accent)
                }
                if let talk = card.talk { TalkView(talk: talk) }
                if let lead = card.leads {
                    NavigationLink(value: lead.to) { LeadLabel(text: lead.label) }
                        .foregroundStyle(Palette.accent)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(16)
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
        .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(Palette.line))
        .accessibilityElement(children: .contain)
        .sheet(item: $asked) { ConfirmSheet(asked: $0) }
    }

    @ViewBuilder
    private func piece(_ piece: CardPiece) -> some View {
        switch piece {
        case .title(let text):
            Text(text).font(Type.title).padding(.top, 2)
        case .text(let text):
            Text(text).font(Type.body)
        case .muted(let text):
            Text(text).font(Type.body).foregroundStyle(Palette.soft)
        case .warning(let text):
            Text(text).font(Type.body).foregroundStyle(Palette.warn)
        case .quote(let text):
            Text(text).font(Type.body)
                .padding(.leading, 12).padding(.vertical, 2)
                .overlay(alignment: .leading) { Rectangle().fill(Palette.lineStrong).frame(width: 2) }
                .padding(.vertical, 2)
        case .said(let who, let text):
            (Text(who).fontWeight(.semibold).foregroundStyle(Palette.ink) + Text(": " + text))
                .font(Type.body).foregroundStyle(Palette.soft).lineLimit(1)
        case .more(let summary, let detail):
            Fold(summary) { Text(detail).font(Type.body).foregroundStyle(Palette.soft) }
        case .conversation(let id):
            Fold(ChatRead.title) { ConversationView(id: id) }
        }
    }

    @ViewBuilder
    private var buttons: some View {
        ForEach(card.buttons) { button in
            if button.picks, case .send = button.does {
                PickingButton(label: button.label, primary: button.primary) { press(button, picker: $0) }
            } else if button.primary {
                Button(button.label) { press(button) }.buttonStyle(PrimaryButton())
            } else {
                Button(button.label) { press(button) }.buttonStyle(PlainButton())
            }
        }
    }

    /// The box for an answer in the owner's own words, and the way to be asked later.
    private func ownAnswer(_ question: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            TextField("Your answer", text: $answer, axis: .vertical)
                .font(.system(.body))
                .padding(.horizontal, 12).padding(.vertical, 11)
                .fieldFrame()
            HStack(spacing: 8) {
                Button("Send") { send(Action(type: "question.answer", id: question, answer: answer.trimmed)) }
                    .buttonStyle(PrimaryButton())
                    .disabled(answer.trimmed.isEmpty)
                Button("Ask me tomorrow") { send(Action(type: "question.snooze", id: question, days: 1)) }.buttonStyle(PlainButton())
            }
            .disabled(busy)
        }
        .padding(.top, 4)
    }

    private func press(_ button: CardButton, picker: Picker = Picker()) {
        switch button.does {
        case .send(let chosen):
            let action = picker.on(chosen)
            if let confirm = button.confirm { // it leaves the phone for good: asked once more
                asked = Asked(confirm: confirm) { [store] in await store.act(action, done: button.done) }
            } else {
                send(action, done: button.done)
            }
        case .ownAnswer:
            answering.toggle()
        case .copy(let text):
            UIPasteboard.general.string = text
            store.say("Copied")
        }
    }

    private func send(_ action: Action, done: String? = nil) {
        guard !busy else { return }
        busy = true
        Task {
            await store.act(action, done: done)
            busy = false
        }
    }
}

/// Under a colleague's message: reply in one's own words or with the assistant's help, react, make a task of it, or put the card away.
private struct TalkView: View {
    @Environment(Store.self) private var store
    var talk: Talk
    @State private var open = Open.nothing
    @State private var text = ""
    /// The assistant was asked for a reply: what it writes goes into the box when it arrives.
    @State private var wanted = false
    @State private var busy = false
    /// The reaction on its way ("" while the current one comes off): it goes through the assistant and takes seconds.
    @State private var sending: String?

    private enum Open { case nothing, reply, task, reactions }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let look = talk.look { LookLine(look: look) }
            switch open {
            case .reply:
                InputBox(placeholder: talk.placeholder, text: $text)
                Flow {
                    Button("Send") { send(Action(type: "chat.reply", id: talk.id, text: text.trimmed), done: talk.sent) { close() } }
                        .buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
                    helper
                    Button("Cancel") { close() }.buttonStyle(PlainButton())
                }
                Text(talk.note).font(Type.small).foregroundStyle(Palette.soft)
            case .task:
                InputBox(placeholder: "Title of the new task", text: $text).accessibilityLabel("Title of the new task")
                Flow {
                    Button("Create the task") { send(Action(type: "chat.task", id: talk.id, text: text.trimmed), done: talk.taskDone) { close() } }
                        .buttonStyle(PrimaryButton()).disabled(text.trimmed.isEmpty)
                    Button("Cancel") { close() }.buttonStyle(PlainButton())
                }
                Text(talk.taskNote).font(Type.small).foregroundStyle(Palette.soft)
            case .reactions:
                Flow {
                    ForEach(Talk.reactions, id: \.self) { reaction in
                        Button(reaction) { choose(reaction) }
                            .buttonStyle(PlainButton()).accessibilityLabel(reaction == talk.reaction ? "Remove " + reaction : "React with " + reaction)
                    }
                    if !talk.reaction.isEmpty && talk.canUnreact { Button("Remove") { choose(talk.reaction) }.buttonStyle(PlainButton()) }
                    Button("Cancel") { close() }.buttonStyle(PlainButton())
                }
            case .nothing:
                Flow {
                    if let title = talk.task {
                        Button("Create a task") {
                            text = title
                            open = .task
                        }
                        .buttonStyle(PrimaryButton())
                    }
                    if talk.canReply {
                        Button(talk.reply) {
                            text = ""
                            open = .reply
                        }
                        .buttonStyle(PlainButton())
                        helper
                    }
                    if talk.canReact {
                        Button(talk.face(sending: sending)) { open = .reactions }.buttonStyle(PlainButton())
                            .disabled(sending != nil).opacity(sending != nil ? 0.5 : 1)
                            .accessibilityLabel("React to the message")
                    }
                    if let pull = talk.pull { NavigationLink("Open the pull request", value: pull).buttonStyle(PlainButton()) }
                    Button("Hide") { send(Action(type: "chat.hide", id: talk.id), done: talk.hidden, undo: Action(type: "chat.unhide", id: talk.id)) {} }
                        .buttonStyle(PlainButton()).accessibilityHint("Nothing is needed here")
                }
            }
        }
        .padding(.top, 6)
        .disabled(busy)
        // the reply the assistant was asked for has arrived: it goes into the box, to be changed and sent
        .onChange(of: talk.draft) {
            guard wanted, !talk.draft.isEmpty, !talk.drafting else { return }
            text = talk.draft
            wanted = false
        }
    }

    /// The assistant writes the reply, around the owner's words if there are some; the owner reads it, changes it and sends it.
    private var helper: some View {
        Button {
            wanted = true
            open = .reply
            Task { await store.act(Action(type: "chat.draft", id: talk.id, text: text.trimmed)) }
        } label: {
            HStack(spacing: 6) {
                Spark()
                Text(talk.drafting ? "Writing…" : "Draft it")
            }
        }
        .buttonStyle(PlainButton())
        .disabled(talk.drafting)
        .accessibilityLabel(talk.drafting ? "The assistant is writing the reply" : "Reply with the assistant's help")
    }

    private func close() {
        open = .nothing
        text = ""
        wanted = false
    }

    /// The panel closes at once; the button waits dimmed until the chat took it, and an error is said as one line.
    private func choose(_ pressed: String) {
        guard sending == nil else { return }
        open = .nothing
        sending = pressed == talk.reaction ? "" : pressed
        Task {
            await store.act(talk.choosing(pressed))
            sending = nil
        }
    }

    private func send(_ action: Action, done: String, undo: Action? = nil, then: @escaping () -> Void) {
        busy = true
        Task {
            if await store.act(action, done: done, undo: undo) { then() }
            busy = false
        }
    }
}

/// The pull request a colleague asks the owner to look at, and its ticket: one quiet line, both open on the web.
private struct LookLine: View {
    var look: Look

    var body: some View {
        Flow {
            if let url = URL(string: look.link), !look.link.isEmpty {
                Link(destination: url) { Text(look.name).underline() }
                    .foregroundStyle(Palette.accent)
                    .accessibilityLabel("Open the pull request " + look.name)
            }
            if !look.ticket.isEmpty {
                if let url = URL(string: look.ticketLink), !look.ticketLink.isEmpty {
                    Link(destination: url) { Text(look.ticket) }
                        .foregroundStyle(Palette.accent)
                        .accessibilityLabel("Open the ticket " + look.ticket)
                } else {
                    Text(look.ticket).foregroundStyle(Palette.soft)
                }
                if look.mine { Text(", yours").foregroundStyle(Palette.soft).accessibilityLabel("assigned to you") }
            }
        }
        .font(Type.small)
        .frame(minHeight: 44, alignment: .leading)
    }
}

private extension CardButton {
    /// The question this button opens the answer box for, if that is what it does.
    var question: String? {
        if case .ownAnswer(let id) = does { id } else { nil }
    }
}

/// A small mark saying where a card came from.
private struct SourceMark: View {
    var source: CardSource

    var body: some View {
        Image(systemName: symbol)
            .font(.system(size: 12, weight: .semibold))
            .frame(width: 24, height: 24)
            .foregroundStyle(source == .assistant ? Palette.accent : Palette.ink)
            .background(source == .assistant ? Palette.accentSoft : Palette.raised, in: RoundedRectangle(cornerRadius: 7))
            .accessibilityLabel(source.label)
    }

    private var symbol: String {
        switch source {
        case .assistant: "sparkles"
        case .codeHost: "arrow.triangle.branch"
        case .chat: "bubble.left"
        }
    }
}

/// The words of a link to go on with, and an arrow: the same on every card and page.
struct LeadLabel: View {
    var text: String

    var body: some View {
        HStack(spacing: 6) {
            Text(text)
            Image(systemName: "arrow.right").font(.caption.weight(.semibold)).accessibilityHidden(true)
        }
        .font(.system(.subheadline, weight: .medium))
        .foregroundStyle(Palette.accent)
        .frame(minHeight: 44)
        .contentShape(Rectangle())
    }
}

/// A small "↗" to a pull request on its code host, among the facts; nothing without an address.
struct OutMark: View {
    var link: String
    var label = "Open on the code host"

    var body: some View {
        if !link.isEmpty, let url = URL(string: link) {
            Link("↗", destination: url).font(Type.small.weight(.semibold)).tint(Palette.accent)
                .frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
                .accessibilityLabel(label)
        }
    }
}

/// Tracker keys: each leads to its task in the app, and a small "↗" opens it in the tracker.
struct KeyLinks: View {
    var keys: [KeyLink]
    @Environment(\.ways) private var ways

    var body: some View {
        ForEach(keys) { k in
            if let to = k.to {
                Button(k.key) { ways.go(to) }.font(Type.small).tint(Palette.accent).buttonStyle(.borderless)
            } else {
                Text(k.key).font(Type.small).foregroundStyle(Palette.soft)
            }
            OutMark(link: k.tracker, label: "Open \(k.key) in the tracker")
        }
    }
}

/// One ticket's head over its pull requests: the key (to its task), the task's title, and how many.
struct TicketHeadView: View {
    var head: TicketHead

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 6) {
            KeyLinks(keys: [head.key])
            if !head.title.isEmpty { Text(head.title).font(Type.title).lineLimit(2) }
            Text(head.count).font(Type.small).foregroundStyle(Palette.soft)
        }
        .padding(.horizontal, 4)
    }
}

/// A list of things about pull requests, those of one ticket together as one card under the ticket's head
/// (the model puts them next to each other); the rest as they are.
struct ByTicket<Item: Identifiable, Content: View>: View {
    var items: [Item]
    var ticket: (Item) -> TicketHead?
    @ViewBuilder var content: (Item) -> Content

    private struct Run: Identifiable {
        var id: String
        var head: TicketHead?
        var items: [Item]
    }

    private var runs: [Run] {
        var out: [Run] = []
        for it in items {
            let head = ticket(it)
            if let head, let last = out.last, last.head?.key.key == head.key.key {
                out[out.count - 1].items.append(it)
            } else {
                out.append(Run(id: head.map { "ticket:" + $0.key.key } ?? "\(it.id)", head: head, items: [it]))
            }
        }
        return out
    }

    var body: some View {
        ForEach(runs) { run in
            if let head = run.head {
                VStack(alignment: .leading, spacing: 8) {
                    TicketHeadView(head: head)
                    ForEach(run.items) { content($0) }
                }
                .padding(8)
                .overlay(RoundedRectangle(cornerRadius: 10).stroke(Palette.line))
            } else {
                ForEach(run.items) { content($0) }
            }
        }
    }
}

/// A task's pull requests, from every repository: "2 pull requests · 2 repos", grouped by repository when there are several.
struct TaskPullsView: View {
    var list: TaskPullList
    @Environment(\.ways) private var ways

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(list.count + (list.off.isEmpty ? "" : " · " + list.off)).font(Type.small).foregroundStyle(Palette.soft)
            ForEach(list.groups) { g in
                if !g.repo.isEmpty { Text(g.repo).font(Type.small).foregroundStyle(Palette.soft).padding(.top, 4) }
                ForEach(g.rows) { r in
                    HStack(alignment: .firstTextBaseline, spacing: 6) {
                        VStack(alignment: .leading, spacing: 0) {
                            if let to = r.to {
                                Button(r.title) { ways.go(to) }.font(Type.body).tint(Palette.accent).buttonStyle(.borderless).multilineTextAlignment(.leading)
                            } else {
                                Text(r.title).font(Type.body).multilineTextAlignment(.leading)
                            }
                            Text(r.facts).font(Type.small).foregroundStyle(Palette.soft)
                        }
                        OutMark(link: r.out)
                    }
                    if let merge = r.merge { MergeButton(offer: merge).padding(.vertical, 2) }
                }
            }
        }
        .padding(.vertical, 4)
    }
}

/// The conversation around a chat message, read from the chat when it is opened: the messages as plain text,
/// the owner's own marked, the message itself standing out. A quiet line while it is read, one if it fails.
private struct ConversationView: View {
    let id: String
    @Environment(Store.self) private var store

    var body: some View {
        Group {
            switch store.around(id) {
            case .reading:
                Text(ChatRead.readingLine).font(Type.small).foregroundStyle(Palette.soft)
            case .failed:
                HStack(spacing: 8) {
                    Text(ChatRead.failedLine).font(Type.small).foregroundStyle(Palette.soft)
                    Button(ChatRead.again) { Task { await store.loadChat(id, fresh: true) } }.buttonStyle(PlainButton())
                }
            case .read(let context):
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(Array(context.messages.enumerated()), id: \.offset) { _, m in
                        VStack(alignment: .leading, spacing: 2) {
                            Text((m.mine ? "You" : m.who) + " · " + Words.ago(m.time, now: store.now)).font(Type.small).foregroundStyle(Palette.soft)
                            Text(verbatim: m.text).font(Type.body).foregroundStyle(Palette.ink).textSelection(.enabled)
                        }
                        .padding(.leading, 10)
                        .overlay(alignment: .leading) { Rectangle().fill(m.isThis ? Palette.clay : m.mine ? Palette.lineStrong : .clear).frame(width: 2) }
                    }
                }
            }
        }
        .task(id: id) { await store.loadChat(id) }
    }
}

/// The Merge button of a pull request that can merge now, where it is listed: asked once more, then sent.
struct MergeButton: View {
    @Environment(Store.self) private var store
    var offer: Offer
    @State private var asked: Asked?

    var body: some View {
        Button(offer.label) {
            let run = { [store, offer] in await store.act(offer.action, done: offer.done) }
            if let confirm = offer.confirm { asked = Asked(confirm: confirm, run: run) } else { Task { _ = await run() } }
        }
        .buttonStyle(PrimaryButton())
        .sheet(item: $asked) { ConfirmSheet(asked: $0) }
    }
}
