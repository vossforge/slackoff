// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The projects, one project's page and a note of a project. The words come
// from ProjectsPage and ProjectPage; this draws them.

import SwiftUI

struct ProjectsScreen: View {
    @Environment(Store.self) private var store

    var body: some View {
        let page = store.projects()
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                PageHeading(page.title, ask: "projects")
                if let nothing = page.nothing { Text(nothing).font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 18) }
                ForEach(page.cards) { ProjectCardView(card: $0) }
                if !page.quiet.isEmpty {
                    Fold(page.quietFold) { ForEach(page.quiet) { ProjectCardView(card: $0) } }
                }
                if !page.hidden.isEmpty {
                    Fold(page.hiddenFold) {
                        ForEach(page.hidden) { row in
                            HStack {
                                Text(row.name).font(Type.body).foregroundStyle(Palette.soft)
                                Spacer()
                                Button(ProjectsPage.show) { Task { await store.act(row.show, done: row.done) } }.buttonStyle(PlainButton())
                            }
                        }
                    }
                }
                if page.others {
                    NavigationLink(value: Place.allProjects) {
                        RowCard {
                            HStack {
                                Text("All projects").font(Type.title)
                                Spacer()
                                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Palette.clay).accessibilityHidden(true)
                            }
                        }
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 16).padding(.top, 16).padding(.bottom, 32)
            .frame(maxWidth: 720, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .refreshable { await store.refresh() }
    }
}

/// A project as a card: its name, what waits, how far it is.
private struct ProjectCardView: View {
    var card: ProjectCard

    var body: some View {
        NavigationLink(value: Place.project(card.id)) {
            RowCard {
                Text(card.name).font(.system(.title3, design: .serif, weight: .medium)).multilineTextAlignment(.leading)
                if !card.focus.isEmpty { Text(card.focus).font(Type.body).multilineTextAlignment(.leading) }
                (Text(card.waits ? "● " : "").foregroundStyle(Palette.waiting)
                    + Text(card.waiting).fontWeight(card.waits ? .semibold : .regular).foregroundStyle(card.waits ? Palette.ink : Palette.soft))
                    .font(Type.body).padding(.top, 2)
                ProgressBar(parts: card.parts).accessibilityLabel(card.progress.replacingOccurrences(of: " · ", with: ", "))
                Text(card.progress).font(Type.small).foregroundStyle(Palette.soft).accessibilityHidden(true)
                if !card.meeting.isEmpty { Text(card.meeting).font(Type.small).foregroundStyle(Palette.soft).padding(.top, 2) }
            }
        }
        .buttonStyle(.plain)
    }
}

/// Every project in one line each, with its star.
struct AllProjectsScreen: View {
    @Environment(Store.self) private var store

    var body: some View {
        let page = store.projects(all: true)
        SubPage(title: page.title) {
            if let nothing = page.nothing { Text(nothing).font(Type.body).foregroundStyle(Palette.soft) }
            ForEach(page.cards) { card in
                RowCard {
                    HStack(alignment: .center, spacing: 4) {
                        NavigationLink(value: Place.project(card.id)) {
                            VStack(alignment: .leading, spacing: 4) {
                                Text(card.name).font(Type.title).multilineTextAlignment(.leading)
                                Text(card.waiting).font(Type.small).foregroundStyle(Palette.soft)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        Star(on: card.starred, action: card.star)
                    }
                }
            }
        }
        .refreshable { await store.refresh() }
    }
}

/// The star beside a project's name: filled when the project is one of the favourites.
private struct Star: View {
    @Environment(Store.self) private var store
    var on: Bool
    var action: Action

    var body: some View {
        Button { Task { await store.act(action) } } label: {
            Text(on ? "★" : "☆").font(.system(size: 22)).foregroundStyle(on ? Palette.waiting : Palette.lineStrong)
                .frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(on ? "In your favourites. Press to remove." : "Add to your favourites")
        .accessibilityAddTraits(on ? .isSelected : [])
    }
}

/// How far a project is, as one thin bar: done, in review, in progress, not started.
private struct ProgressBar: View {
    var parts: [Int]
    private static let colours = [Palette.ink, Palette.clay, Palette.soft, Palette.lineStrong]

    var body: some View {
        GeometryReader { box in
            let shown = parts.enumerated().filter { $0.element > 0 }
            let total = CGFloat(max(parts.reduce(0, +), 1)), room = box.size.width - CGFloat(max(shown.count - 1, 0)) * 2
            HStack(spacing: 2) {
                ForEach(shown, id: \.offset) { i, n in
                    Self.colours[min(i, Self.colours.count - 1)].frame(width: max(room * CGFloat(n) / total, 0))
                }
            }
        }
        .frame(height: 6)
        .background(Palette.line)
        .clipShape(Capsule())
        .padding(.top, 6).padding(.bottom, 2)
        .accessibilityElement()
    }
}

struct ProjectScreen: View {
    @Environment(Store.self) private var store
    var id: String
    /// Board, list or overview: kept on the phone, as the browser keeps it.
    @AppStorage("projectView") private var chosen = "board"
    // the document dialog can be open at the start (-writeDocument yes with -project <id>)
    @State private var writing = UserDefaults.standard.string(forKey: "writeDocument") == "yes"
    @State private var picker = Picker()
    @State private var pickerOpen = false
    @State private var asking = false

    var body: some View {
        let page = store.project(id)
        let view = page.map { !$0.hasOverview && chosen == "overview" ? "board" : chosen } ?? "board"
        SubPage(title: "Project") {
            if let page {
                head(page)
                if !page.hasOverview, !page.overviewError.isEmpty { Text(page.overviewError).font(Type.small).foregroundStyle(Palette.soft) }
                switch view {
                case "overview": overview(page)
                case "list": list(page)
                default: board(page)
                }
                if view != "overview" { below(page) }
                documents(page)
            } else {
                Text("This project no longer exists.").font(Type.body).foregroundStyle(Palette.soft)
            }
        }
        .safeAreaInset(edge: .bottom, spacing: 0) { if let page, view != "overview" { NewTaskBar(add: page.add) } }
        .refreshable { await store.refresh() }
        .sheet(isPresented: Binding { writing && page?.writeDocument != nil } set: { writing = $0 }) {
            if let ask = page?.writeDocument { DocumentSheet(ask: ask) }
        }
    }

    @ViewBuilder
    private func head(_ page: ProjectPage) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline, spacing: 2) {
                Text(page.name).font(Type.heading).accessibilityAddTraits(.isHeader)
                Star(on: page.starred, action: page.star)
            }
            if !page.focus.isEmpty { Text(page.focus).font(Type.body) }
            if let source = page.source { SourceLines(source: source) }
            if let deadline = page.deadline {
                HStack(spacing: 8) { // the day as a tag, red when it is two weeks away or closer
                    Text(deadline.date).font(.system(.caption, weight: .semibold))
                        .padding(.horizontal, 8).padding(.vertical, 2)
                        .foregroundStyle(deadline.soon ? .white : Palette.ink)
                        .background(deadline.soon ? Palette.warn : Palette.raised, in: RoundedRectangle(cornerRadius: 6))
                    Text(deadline.left).font(Type.small).fontWeight(deadline.soon ? .semibold : .regular).foregroundStyle(deadline.soon ? Palette.warn : Palette.soft)
                }
                .padding(.top, 2)
                (Text("Deadline: ") + Text(deadline.what).fontWeight(.semibold)).font(Type.body)
            }
            ForEach(page.facts, id: \.self) { Text($0).font(Type.small).foregroundStyle(Palette.soft) }
            if let own = page.ownNote { OwnNoteView(note: own) }
            // the project's own actions in one row under its head: the overview, a document (its form opens on a sheet), and hiding it
            if !page.hasOverview || page.writeDocument != nil || page.hide != nil {
                Flow {
                    if !page.hasOverview { overviewButton(page) }
                    if page.writeDocument != nil { Button(DocumentAsk.open) { writing = true }.buttonStyle(PlainButton()) }
                    if let hide = page.hide {
                        Button(ProjectPage.hideLabel) { Task { await store.act(hide, done: page.name + ProjectPage.hidden) } }.buttonStyle(PlainButton())
                    }
                }
                .padding(.top, 2)
            }
        }
        Segments(label: "How the project is shown",
                 options: [("board", "Board"), ("list", "List")] + (page.hasOverview ? [("overview", "Overview")] : []), chosen: $chosen)
    }

    // the stages one under the other, as the browser client stacks them on a narrow screen; a stage with no task is left out
    @ViewBuilder
    private func board(_ page: ProjectPage) -> some View {
        if let none = page.noTasks { EmptyLine(none) }
        ForEach(page.board) { column in
            VStack(alignment: .leading, spacing: 8) {
                (Text(column.name).fontWeight(.semibold) + Text("  \(column.cards.count)").foregroundStyle(Palette.soft)).font(Type.small)
                    .accessibilityAddTraits(.isHeader)
                ForEach(column.cards) { card in
                    NavigationLink(value: Place.task(card.key)) {
                        RowCard {
                            HStack {
                                Text(card.key).font(Type.small).foregroundStyle(Palette.soft)
                                Spacer()
                                if !card.mark.isEmpty {
                                    Text(card.mark).font(Type.small).foregroundStyle(card.wrong ? Palette.warn : Palette.waiting).accessibilityLabel(card.says)
                                }
                            }
                            // a long word (a code name) breaks inside the card instead of being cut
                            Text(card.title).font(Type.title).multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                            if card.wrong {
                                Text(card.says).font(Type.small).foregroundStyle(Palette.warn).multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                            }
                            if let pulls = card.pulls { TaskPullsView(list: pulls, board: true) }
                            if !card.age.isEmpty { Text(card.age).font(Type.small).foregroundStyle(Palette.soft) }
                        }
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.top, 4)
        }
    }

    @ViewBuilder
    private func list(_ page: ProjectPage) -> some View {
        if let none = page.noTasks { EmptyLine(none) }
        ForEach(page.list) { group in
            VStack(alignment: .leading, spacing: 8) {
                TurnLine(turn: group.turn, text: String(group.rows.count)).accessibilityAddTraits(.isHeader)
                ForEach(group.rows) { row in
                    NavigationLink(value: Place.task(row.key)) {
                        RowCard {
                            (Text(row.key + "  ").foregroundStyle(Palette.soft) + Text(row.title).fontWeight(.semibold))
                                .font(Type.body).multilineTextAlignment(.leading)
                            if !row.stage.isEmpty { Pill(text: row.stage).padding(.vertical, 1) }
                            if !row.text.isEmpty { Text(row.text).font(Type.small).foregroundStyle(Palette.soft).multilineTextAlignment(.leading) }
                            if !row.age.isEmpty { Text(row.age).font(Type.small).foregroundStyle(Palette.soft) }
                        }
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.top, 4)
        }
    }

    /// "Write overview", or "Refresh" once one is written, with who writes it; the assistant only reads.
    @ViewBuilder
    private func overviewButton(_ page: ProjectPage) -> some View {
        if !page.overviewButton.isEmpty {
            let go = {
                asking = true
                Task {
                    await store.act(page.writeOverview(picker), done: ProjectPage.overviewDone)
                    picker = Picker()
                    asking = false
                }
            }
            // filled while there is none; once written, Refresh is a quiet outlined one, the choice joined to it all the same
            WithPicker(label: page.overviewButton, primary: page.overviewButton != ProjectPage.refresh, picker: $picker, open: $pickerOpen) { go() }
                .disabled(asking)
        }
    }

    @ViewBuilder
    private func overview(_ page: ProjectPage) -> some View {
        if page.overviewWriting { Text(ProjectPage.writingOverview).font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 4) }
        if !page.overviewError.isEmpty { Text(page.overviewError).font(Type.small).foregroundStyle(Palette.soft) }
        overviewButton(page)
        if let o = page.overview {
            SectionTitle("What it is")
            Text(o.about).font(Type.body)
            Text(o.ownerPart).font(Type.body)
            if !o.blockers.isEmpty {
                SectionTitle("Waiting for others · \(o.blockers.count)")
                ForEach(o.blockers) { WaitRowView(row: $0) }
            }
            if !o.needs.isEmpty {
                SectionTitle("Needs you · \(o.needs.count)")
                ForEach(o.needs) { need in
                    if let to = need.to {
                        NavigationLink(value: to) { NeedRow(need: need) }.buttonStyle(.plain)
                    } else {
                        NeedRow(need: need)
                    }
                }
            }
            if !o.areas.isEmpty {
                SectionTitle("Parts of the project")
                ForEach(o.areas) { area in
                    VStack(alignment: .leading, spacing: 6) {
                        Text(area.name).font(Type.title)
                        ForEach(area.parts) { part in
                            (Text(part.name).fontWeight(.semibold) + Text(" — " + part.text).foregroundStyle(Palette.soft)).font(Type.body)
                        }
                    }
                    .padding(.top, 2)
                }
            }
            if !o.decisions.isEmpty {
                SectionTitle("Decisions")
                ForEach(o.decisions, id: \.self) { Text($0).font(Type.body) }
            }
            Text(o.written).font(Type.small).foregroundStyle(Palette.soft).padding(.top, 6)
        } else if !page.noOverview.isEmpty {
            Text(page.noOverview).font(Type.body).foregroundStyle(Palette.soft).padding(.vertical, 12)
        }
    }

    /// Under the tasks: who the owner waits for, and what was decided lately.
    @ViewBuilder
    private func below(_ page: ProjectPage) -> some View {
        if !page.waiting.isEmpty {
            SectionTitle("Waiting for answers")
            ForEach(page.waiting) { WaitRowView(row: $0) }
        }
        if !page.decisions.isEmpty {
            SectionTitle("Decisions this week")
            ForEach(page.decisions, id: \.self) { Text($0).font(Type.body) }
        }
    }

    @ViewBuilder
    private func documents(_ page: ProjectPage) -> some View {
        if !page.documents.isEmpty {
            SectionTitle("Documents")
            ForEach(page.documents) { doc in
                if let to = doc.to {
                    NavigationLink(value: to) { DocRowView(doc: doc, leads: true) }.buttonStyle(.plain)
                } else if let link = doc.link.flatMap(URL.init(string:)) {
                    Link(destination: link) { DocRowView(doc: doc, leads: true) }.buttonStyle(.plain)
                } else {
                    DocRowView(doc: doc, leads: false)
                }
            }
        }
    }
}

private struct NeedRow: View {
    var need: ProjectPage.Need

    var body: some View {
        RowCard {
            HStack(alignment: .firstTextBaseline) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(need.text).font(Type.body).multilineTextAlignment(.leading)
                    if !need.who.isEmpty { Text(need.who).font(Type.small).foregroundStyle(Palette.soft) }
                }
                Spacer(minLength: 8)
                if need.to != nil { Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Palette.clay).accessibilityHidden(true) }
            }
        }
    }
}

private struct DocRowView: View {
    var doc: ProjectPage.DocRow
    var leads: Bool

    var body: some View {
        RowCard {
            HStack(alignment: .firstTextBaseline) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(doc.title).font(Type.body).fontWeight(leads ? .semibold : .regular).multilineTextAlignment(.leading)
                    if !doc.note.isEmpty { Text(doc.note).font(Type.small).foregroundStyle(Palette.soft) }
                }
                Spacer(minLength: 8)
                if leads {
                    Image(systemName: doc.link == nil ? "chevron.right" : "arrow.up.right").font(.footnote.weight(.semibold))
                        .foregroundStyle(Palette.soft).accessibilityHidden(true)
                }
            }
        }
    }
}

/// Someone the owner waits for, and the reminder to them: written here, sent on the owner's press.
private struct WaitRowView: View {
    @Environment(Store.self) private var store
    var row: WaitRow
    @State private var writing = false
    @State private var text = ""
    @State private var busy = false

    var body: some View {
        RowCard {
            if let to = row.to, !writing {
                NavigationLink(value: to) { words }.buttonStyle(.plain)
            } else {
                words
            }
            if writing {
                InputBox(placeholder: row.placeholder, text: $text).padding(.top, 4)
                Flow {
                    Button(busy ? "One moment…" : "Send the reminder") { send() }.buttonStyle(PrimaryButton()).disabled(busy || text.trimmed.isEmpty)
                    Button("Cancel") { writing = false }.buttonStyle(PlainButton()).disabled(busy)
                }
                Text(row.note).font(Type.small).foregroundStyle(Palette.soft)
            } else {
                if !row.meta.isEmpty { Text(row.meta).font(Type.small).foregroundStyle(Palette.soft) }
                Button(row.button) {
                    text = row.start
                    writing = true
                }
                .buttonStyle(PlainButton()).padding(.top, 4)
            }
        }
    }

    private var words: some View {
        (Text(row.name).fontWeight(.semibold) + Text(": " + row.about)).font(Type.body).multilineTextAlignment(.leading)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func send() {
        var action = row.action
        action.text = text.trimmed
        busy = true
        Task {
            if await store.act(action, done: row.done) { writing = false }
            busy = false
        }
    }
}

/// The bar at the bottom of a project: a new task, in the owner's own words.
private struct NewTaskBar: View {
    @Environment(Store.self) private var store
    var add: Action
    @State private var writing = false
    @State private var text = ""
    @State private var busy = false
    @FocusState private var focused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if writing {
                InputBox(placeholder: ProjectPage.newTaskPlaceholder, text: $text).focused($focused)
                Flow {
                    Button(busy ? "One moment…" : "Add the task") { send() }.buttonStyle(PrimaryButton()).disabled(busy || text.trimmed.isEmpty)
                    Button("Cancel") { writing = false }.buttonStyle(PlainButton()).disabled(busy)
                }
                Text(ProjectPage.newTaskNote).font(Type.small).foregroundStyle(Palette.soft)
            } else {
                Button(ProjectPage.newTask) {
                    writing = true
                    focused = true
                }
                .buttonStyle(PrimaryButton())
            }
        }
        .bottomBar()
    }

    private func send() {
        var action = add
        action.text = text.trimmed
        busy = true
        Task {
            if await store.act(action, done: "The task is added") {
                text = ""
                writing = false
            }
            busy = false
        }
    }
}

/// Something written down about a project, read from the server when the page opens.
struct NoteScreen: View {
    @Environment(Store.self) private var store
    var project: String
    var note: String

    var body: some View {
        let read = store.note(project: project, note: note)
        SubPage(title: "Note") {
            switch read {
            case .opening: Text("Opening…").font(Type.body).foregroundStyle(Palette.soft)
            case .failed: Text("This note could not be read.").font(Type.body).foregroundStyle(Palette.soft)
            case .text(let text):
                Text("Updated " + Words.day(text.updated)).font(Type.small).foregroundStyle(Palette.soft)
                MarkdownText(text: text.markdown)
            }
        }
        .task(id: project + "/" + note) { await store.loadNote(project: project, note: note) }
    }
}

/// Where the project was found, in quiet small lines; a ticket the app has opens its task.
private struct SourceLines: View {
    let source: ProjectPage.Source

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(source.from)
            if !source.goal.isEmpty { Text(source.goal) }
            if !source.people.isEmpty { Text(source.people) }
            if !source.tickets.isEmpty {
                HStack(spacing: 6) {
                    Text("Tickets:")
                    ForEach(source.tickets, id: \.key) { t in
                        if let to = t.to {
                            NavigationLink(value: to) { Text(t.key).foregroundStyle(Palette.accent) }.buttonStyle(.plain)
                        } else {
                            Text(t.key)
                        }
                    }
                }
            }
        }
        .font(Type.small).foregroundStyle(Palette.soft)
    }
}

/// The owner's own note about the project, quiet under its facts: it opens to be read, and the owner picks it when several match.
private struct OwnNoteView: View {
    @Environment(Store.self) private var store
    var note: ProjectPage.OwnNoteLine
    @State private var open = false

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if !note.label.isEmpty {
                Button { open.toggle() } label: {
                    Text((open ? "▾ " : "▸ ") + note.label).font(Type.small).foregroundStyle(Palette.soft)
                }
                .buttonStyle(.plain).frame(minHeight: 44, alignment: .leading)
                .accessibilityValue(open ? "Open" : "Closed")
                if open { MarkdownText(text: note.text) }
            }
            if !note.choices.isEmpty {
                Text(note.ask).font(Type.small).foregroundStyle(Palette.soft)
                Flow {
                    ForEach(note.choices, id: \.label) { c in
                        Button((c.on ? "✓ " : "") + c.label) { Task { await store.act(c.action, done: ProjectPage.OwnNoteLine.done) } }.buttonStyle(PlainButton())
                    }
                    if let free = note.free {
                        Button(free.label) { Task { await store.act(free.action, done: ProjectPage.OwnNoteLine.done) } }.buttonStyle(PlainButton())
                    }
                }
            }
        }
    }
}
