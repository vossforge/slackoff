// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A conversation with the assistant: what was said, the box to write in, and
// the page that is nothing but a conversation. The words come from ChatPage.

import SwiftUI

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
                case .mine(let quote, let text, let note):
                    VStack(alignment: .trailing, spacing: 3) {
                        VStack(alignment: .leading, spacing: 6) {
                            if !quote.isEmpty { Quote(text: quote).foregroundStyle(Palette.soft) }
                            if !text.isEmpty { Text(text).font(Type.body) }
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
                case .answer(let took, let steps, let text, let note):
                    VStack(alignment: .leading, spacing: 4) {
                        if !took.isEmpty {
                            Fold(took) { ForEach(Array(steps.enumerated()), id: \.offset) { _, step in Text("• " + step).font(Type.small).foregroundStyle(Palette.soft) } }
                        }
                        Text(text.marked).font(Type.body).textSelection(.enabled).frame(maxWidth: .infinity, alignment: .leading)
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
}

/// The mark of the assistant.
struct Spark: View {
    var body: some View {
        Image(systemName: "sparkles").font(.footnote.weight(.semibold)).foregroundStyle(Palette.accent).accessibilityHidden(true)
    }
}

/// The box a message to the assistant is written in, with the button that sends it in the same box.
struct Composer: View {
    var placeholder = "Write to the assistant"
    /// Sends the words; says whether the server took them.
    var send: (String) async -> Bool
    @State private var text = ""
    @State private var busy = false

    var body: some View {
        HStack(alignment: .bottom, spacing: 6) {
            TextField(placeholder, text: $text, axis: .vertical)
                .lineLimit(1...6)
                .font(.system(.body))
                .padding(.leading, 12).padding(.vertical, 11)
            Button {
                let words = text.trimmed
                guard !words.isEmpty, !busy else { return }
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
            .opacity(text.trimmed.isEmpty || busy ? 0.5 : 1)
            .disabled(text.trimmed.isEmpty || busy)
            .accessibilityLabel("Send")
        }
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: 12))
        .overlay(RoundedRectangle(cornerRadius: 12).stroke(Palette.lineStrong))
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
    @ViewBuilder var head: Head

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
            Composer(placeholder: placeholder) { await store.send(scope, make($0)) }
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
        let page = store.assistant, looking = store.snapshot?.chat.looking ?? false
        ChatScroll(scope: "general", placeholder: "Ask about your work or about this app",
                   make: { Action(type: "ask", text: $0, scope: "general", page: "Assistant") }) {
            Text("Assistant").font(Type.heading).accessibilityAddTraits(.isHeader)
            VStack(alignment: .leading, spacing: 6) {
                Fold("Working now" + (page.working.isEmpty ? "" : " · \(page.working.count)")) {
                    if page.working.isEmpty { Text("Nothing. The assistant is free.").font(Type.body).foregroundStyle(Palette.soft) }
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
            }
            // what the conversation offers beside itself: read everything again, or start from nothing
            Flow {
                Button(looking ? "Looking, about a minute…" : "Refresh context") { run(Action(type: "context.refresh")) }.disabled(looking || busy)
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
