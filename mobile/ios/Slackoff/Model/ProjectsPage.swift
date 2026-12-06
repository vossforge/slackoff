// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The projects and one project's page, in the words of the browser client:
// how far each project is, its tasks by stage or by whose turn it is, who the
// owner waits for, and the overview the assistant wrote.

import Foundation

/// Tasks newest first, by the last activity the server worked out ("latest"); a task with no time goes last,
/// and the same moment falls back to the key. The server, the browser and Android sort the same way.
func newestFirst(_ tasks: [WorkTask], _ s: Snapshot) -> [WorkTask] {
    func at(_ t: WorkTask) -> Date { Words.date(s.derived.tasks[t.key]?.latest ?? "") ?? .distantPast }
    return tasks.sorted { a, b in at(a) == at(b) ? a.key < b.key : at(a) > at(b) }
}

struct ProjectsPage: Equatable, Sendable {
    /// "My projects" when some are starred, "Projects" when all are shown, "All projects" for the full list.
    var title = "Projects"
    /// The starred ones are shown: the way to the others is offered.
    var others = false
    var nothing: String?
    var cards: [ProjectCard] = []
    /// The projects with no task and no overview, behind a "+N quiet" fold.
    var quiet: [ProjectCard] = []
    /// The projects the owner put away, behind a "Hidden (N)" fold, each with its way back.
    var hidden: [HiddenRow] = []

    var quietFold: String { "+\(quiet.count) quiet" }
    var hiddenFold: String { "Hidden (\(hidden.count))" }
    static let show = "Show"

    /// A project put away, and what brings it back.
    struct HiddenRow: Equatable, Identifiable, Sendable {
        var id: String
        var name: String
        var show: Action
        var done: String
    }

    init() {}

    /// The starred projects, or all of them while none is starred; with `all`, every project in short.
    init(_ s: Snapshot, all: Bool = false, now: Date, zone: TimeZone = .current) {
        let starred = s.projects.filter { s.settings.favourites.contains($0.id) }
        let shown = all || starred.isEmpty ? s.projects : starred // nothing starred yet: show them all rather than an empty page
        title = all ? "All projects" : starred.isEmpty ? "Projects" : "My projects"
        others = !all && !starred.isEmpty
        if shown.isEmpty { nothing = "No projects yet." }
        let card = { (p: Project) -> ProjectCard in
            let g = s.derived.projects[p.id] ?? Progress()
            var card = ProjectCard(id: p.id, name: p.name, starred: s.settings.favourites.contains(p.id), star: s.starring(p.id))
            if all {
                card.waiting = "\(g.done + g.inReview + g.inProgress + g.notStarted) tasks · \(g.mine) waiting for you"
                return card
            }
            card.focus = p.focus
            card.waits = g.mine > 0
            card.waiting = g.mine > 0 ? "\(g.mine) waiting for you" : "Nothing waits for you"
            card.parts = [g.done, g.inReview, g.inProgress, g.notStarted]
            card.progress = "\(g.done) done · \(g.inReview) in review · \(g.inProgress) in progress · \(g.notStarted) not started"
            if let meeting = p.nextMeeting { card.meeting = "\(meeting.text) · \(Words.day(meeting.time, zone: zone))" }
            return card
        }
        if all {
            cards = shown.map(card)
            return
        }
        cards = shown.filter { !s.isQuiet($0) }.map(card)
        quiet = shown.filter { s.isQuiet($0) }.map(card)
        hidden = s.hiddenProjects.map { h in
            HiddenRow(id: h.id, name: h.name, show: Action(type: "pick.set", id: h.id, mode: "other", scope: "shown"), done: h.name + " is shown again")
        }
    }
}

struct ProjectCard: Equatable, Identifiable, Sendable {
    var id: String
    var name: String
    var focus = ""
    /// "4 waiting for you", or that nothing does.
    var waiting = ""
    var waits = false
    /// Tasks done, in review, in progress and not started: the bar.
    var parts: [Int] = []
    var progress = ""
    var meeting = ""
    var starred = false
    /// What pressing the star sends.
    var star: Action
}

extension Snapshot {
    /// A project with no task and no overview is quiet: it waits behind a fold, out of the way. One the owner's documents tell of is not.
    func isQuiet(_ p: Project) -> Bool {
        let g = derived.projects[p.id] ?? Progress()
        return p.brief == nil && !p.briefWriting && p.known == nil && g.done + g.inReview + g.inProgress + g.notStarted == 0
    }

    /// Puts a project among the favourites, or takes it out.
    func starring(_ id: String) -> Action {
        let now = settings.favourites
        return Action(type: "settings.update", settings: Action.Change(favourites: now.contains(id) ? now.filter { $0 != id } : now + [id]))
    }
}

struct ProjectPage: Equatable, Sendable {
    var id = ""
    var name = ""
    var starred = false
    var star = Action(type: "settings.update")
    var focus = ""
    var deadline: Deadline?
    /// The next meeting and how many notes there are.
    var facts: [String] = []
    /// The tasks by the stage they stand in; a stage with no task is left out.
    var board: [Column] = []
    /// The tasks by whose turn it is, what needs the owner first.
    var list: [Group] = []
    var noTasks: String?
    /// The overview the assistant wrote, when there is one to show at all.
    var hasOverview = false
    var overview: Overview?
    var noOverview = ""
    var waiting: [WaitRow] = []
    var decisions: [String] = []
    var documents: [DocRow] = []
    /// The action a new task is added with; its text is what the owner wrote.
    var add: Action
    /// Having the assistant write a document about the project; nil where the web offers none.
    var writeDocument: DocumentAsk?
    /// "Write overview", or "Refresh" once one is written; empty while it is being written.
    var overviewButton = ""
    /// The assistant is reading the project to write its overview.
    var overviewWriting = false
    /// Why the last overview could not be written, in one quiet line.
    var overviewError = ""
    /// Puts the project away: it leaves every page and is not proposed again.
    var hide: Action?
    /// The owner's own note about the project, shown quietly; nil when no note matches.
    var ownNote: OwnNoteLine?

    /// "Note: projects/shop.md", opened to read, and the notes to choose among when several match.
    struct OwnNoteLine: Equatable, Sendable {
        var label = ""
        var text = ""
        var choices: [Choice] = []
        /// Lets the app find the note again, once the owner chose one.
        var free: Choice?
        var ask: String { label.isEmpty ? "Which note is this project's?" : "Another note" }

        struct Choice: Equatable, Sendable {
            var label: String
            var on = false
            var action: Action
        }

        static let letAppFind = "Let the app find it"
        static let done = "This note goes with the project"

        init?(project: String, note n: Project.OwnNote) {
            if n.path.isEmpty && n.choices.isEmpty { return nil }
            func choose(_ path: String) -> Action { Action(type: "project.note", text: path, scope: project) }
            let offered = n.path.isEmpty || n.chosen || n.choices.count > 1 ? n.choices : []
            label = n.path.isEmpty ? "" : "Note: " + Self.path(n.path)
            text = n.text
            choices = offered.map { Choice(label: $0, on: $0 == n.path, action: choose($0)) }
            free = n.chosen ? Choice(label: Self.letAppFind, action: choose("")) : nil
        }

        /// A note's path without its archive's name in front: "projects/shop.md".
        static func path(_ p: String) -> String {
            p.filter { $0 == "/" }.count >= 2 ? String(p[p.index(after: p.firstIndex(of: "/")!)...]) : p
        }
    }

    /// The owner's notes that went with the assistant's request, in one quiet line; empty for none.
    static func notesWent(_ paths: [String]) -> String {
        paths.isEmpty ? "" : "With your notes: " + paths.joined(separator: ", ")
    }

    /// Where the project was found, said quietly; nil when nothing says.
    var source: Source?

    /// "From the tracker · a document: notes/x.md"; the goal the document gives when the page does not say it already; "People: …"; the tickets it links, one the app has opening its task.
    struct Source: Equatable, Sendable {
        var from = ""
        var goal = ""
        var people = ""
        var tickets: [Ticket] = []
    }

    struct Ticket: Equatable, Sendable {
        var key = ""
        var to: Place?
    }

    static let writeOverviewLabel = "Write overview"
    static let refresh = "Refresh"
    static let writingOverview = "Writing the overview…"
    /// Said among the facts while the tracker is read again.
    static let readingTracker = "Reading the tracker…"
    static let overviewDone = "The assistant is reading the project. Nothing is changed"
    static let hideLabel = "Hide project"
    static let hidden = " is hidden. Projects shows it again"

    /// Asks the assistant to read the project and write its overview, with the model picked; it only reads.
    func writeOverview(_ picker: Picker = Picker()) -> Action {
        picker.on(Action(type: "project.overview", scope: id))
    }

    struct Deadline: Equatable, Sendable {
        var date: String
        var what: String
        var left: String
        /// Two weeks away or closer.
        var soon: Bool
    }

    struct Column: Equatable, Identifiable, Sendable {
        var name: String
        var cards: [BoardCard]
        var id: String { name }
    }

    /// On the board a task is its key and its name; a mark only where something is wrong or waits for the owner.
    struct BoardCard: Equatable, Identifiable, Sendable {
        var key: String
        var title: String
        var mark = ""
        /// What the mark says, for those who cannot see it.
        var says = ""
        var wrong = false
        /// Its pull requests, from every repository; nil for none.
        var pulls: TaskPullList?
        /// When it last moved, quietly: "2 hours ago".
        var age = ""
        var id: String { key }
    }

    struct Group: Equatable, Identifiable, Sendable {
        var turn: Turn
        var rows: [Row]
        var id: String { turn.kind }
    }

    struct Row: Equatable, Identifiable, Sendable {
        var key: String
        var title: String
        /// The stage the task is at; empty before it was started.
        var stage = ""
        var text = ""
        /// When it last moved, only where the text does not already say how long it waits.
        var age = ""
        var id: String { key }
    }

    struct Overview: Equatable, Sendable {
        var about = ""
        var ownerPart = ""
        var blockers: [WaitRow] = []
        var needs: [Need] = []
        var areas: [Area] = []
        var decisions: [String] = []
        var written = ""
    }

    struct Need: Equatable, Identifiable, Sendable {
        var text: String
        /// "Mira Okafor is waiting"
        var who = ""
        var to: Place?
        var id: String { text }
    }

    struct Area: Equatable, Identifiable, Sendable {
        var name: String
        var parts: [Part]
        var id: String { name }
    }

    struct Part: Equatable, Identifiable, Sendable {
        var name: String
        /// "Pay without hunting for the wallet · in review"
        var text: String
        var id: String { name }
    }

    struct DocRow: Equatable, Identifiable, Sendable {
        var id: String
        var title: String
        var note = ""
        /// A note of the project, read in the app.
        var to: Place?
        /// A document elsewhere; only a secure address is ever opened.
        var link: String?
        var writing = false
    }

    static let newTask = "New task"
    static let newTaskPlaceholder = "What should be done? The first line becomes the title."
    static let newTaskNote = "Nothing starts yet: you start it from the task, and the assistant begins with a plan."
    private static let listOrder = ["mine", "problem", "assistant", "decision", "colleagues", "idle", "not_started"]

    /// Nil when the project is not there any more.
    init?(_ s: Snapshot, id: String, now: Date, zone: TimeZone = .current) {
        guard let p = s.projects.first(where: { $0.id == id }) else { return nil }
        self.id = id
        name = p.name
        starred = s.settings.favourites.contains(id)
        star = s.starring(id)
        focus = p.focus
        source = Self.source(s, p)
        add = Action(type: "task.add", scope: id)
        if let d = p.brief?.deadline, let date = Words.date(d.time) {
            deadline = Deadline(date: Words.day(d.time, zone: zone), what: d.text, left: Words.ago(d.time, now: now), soon: date.timeIntervalSince(now) <= 14 * 86400)
        }
        if let meeting = p.nextMeeting { facts.append("\(meeting.text) · \(Words.day(meeting.time, zone: zone))") }
        if !p.notes.isEmpty { facts.append("\(p.notes.count) knowledge notes") }
        if s.reading.tracker { facts.append(Self.readingTracker) }

        let tasks = newestFirst(s.tasks.filter { $0.project == id }, s)
        func view(_ t: WorkTask) -> TurnView { s.derived.tasks[t.key] ?? TurnView() }

        let columns = ["Not started"] + s.stages.dropFirst()
        board = columns.enumerated().compactMap { i, name in
            let cards = tasks.filter { view($0).column == i }.map { t -> BoardCard in
                let v = view(t), wrong = v.turn == "problem" ? v.text : v.problem
                let pulls = TaskPullList(board: s, key: t.key), age = Words.ago(v.latest, now: now)
                if !wrong.isEmpty { return BoardCard(key: t.key, title: t.title, mark: "▲", says: wrong, wrong: true, pulls: pulls, age: age) }
                return v.turn == "mine" ? BoardCard(key: t.key, title: t.title, mark: "●", says: "Your turn: " + v.text, pulls: pulls, age: age) : BoardCard(key: t.key, title: t.title, pulls: pulls, age: age)
            }
            return cards.isEmpty ? nil : Column(name: name, cards: cards)
        }
        list = Self.listOrder.compactMap { turn in
            let rows = tasks.filter { view($0).turn == turn }.map { t -> Row in
                let v = view(t)
                return Row(key: t.key, title: t.title, stage: t.started && s.stages.indices.contains(t.stage) ? s.stages[t.stage] : "",
                           text: v.text + (v.since.isEmpty ? "" : " · " + Words.span(v.since, now: now)),
                           age: v.since.isEmpty ? Words.ago(v.latest, now: now) : "")
            }
            return rows.isEmpty ? nil : Group(turn: Turn(turn), rows: rows)
        }
        if tasks.isEmpty { noTasks = "No tasks yet. Write the first one: say what should be done, in your own words." }

        let demo = s.isDemo
        func wait(who: String, name: String, about: String, reminded: String, meta: String, to: Place?) -> WaitRow {
            let first = name.split(separator: " ").first.map(String.init) ?? name
            return WaitRow(who: who, name: name, about: about, meta: reminded.isEmpty ? meta : "reminded " + Words.ago(reminded, now: now),
                           button: reminded.isEmpty ? "Remind" : "Remind again", to: to,
                           start: "Hi \(first), a reminder: \(about). Is there any news?", placeholder: "Your reminder to " + first,
                           note: "Goes to \(first) as your own message.", action: Action(type: "remind", id: who, scope: id, about: about),
                           done: demo ? "With the test data nothing is really sent" : "The reminder is sent")
        }
        waiting = s.waitingAnswers.filter { $0.project == id }.map { w in
            wait(who: w.person, name: s.person(w.person), about: w.about, reminded: w.reminded,
                 meta: (w.task.isEmpty ? "" : w.task + " · ") + Words.span(w.since, now: now) + " · " + (w.sent ? "asked" : "not asked yet"),
                 to: w.task.isEmpty ? nil : .task(w.task))
        }
        decisions = p.decisionsThisWeek.prefix(3).map { $0.text + ($0.source.isEmpty ? "" : " · " + $0.source) }

        // one's own projects have no overview until something writes one; documents can be asked for in both
        hasOverview = !s.isOwn || p.brief != nil || p.briefWriting
        writeDocument = DocumentAsk(project: id)
        overviewButton = p.briefWriting ? "" : p.brief != nil ? Self.refresh : Self.writeOverviewLabel
        overviewWriting = p.briefWriting
        overviewError = p.briefError
        hide = Action(type: "pick.set", id: id, mode: "hidden", scope: "shown")
        ownNote = p.own.flatMap { OwnNoteLine(project: id, note: $0) }
        if let b = p.brief {
            overview = Overview(
                about: b.about, ownerPart: b.ownerPart,
                blockers: b.blockers.map { wait(who: $0.who, name: $0.who, about: $0.text, reminded: $0.reminded, meta: $0.since.isEmpty ? "" : "since " + Words.day($0.since, zone: zone), to: nil) },
                needs: b.needs.map { Need(text: $0.text, who: $0.who.isEmpty ? "" : $0.who + " is waiting", to: Self.place($0.place)) },
                areas: b.areas.map { a in Area(name: a.name, parts: a.parts.map { Part(name: $0.name, text: $0.what + " · " + $0.state.replacingOccurrences(of: "_", with: " ")) }) },
                decisions: b.decisions.map { $0.text + ($0.reason.isEmpty ? "" : " — " + $0.reason) + ($0.source.isEmpty ? "" : " · " + $0.source) },
                written: "Written " + Words.ago(b.generatedAt, now: now))
        } else if !p.briefWriting {
            noOverview = p.notes.isEmpty ? "No overview yet. With your agents connected, one can be written from this project's tasks." : "No overview has been written yet."
        }
        // one list of what there is to read, whatever the source, as the server gathers it; a note being written says so
        documents = p.documents.map { d in
            DocRow(id: "doc:" + d.link, title: d.name,
                   note: [Document.kindWord(d.kind), d.task, d.date.isEmpty ? "" : Words.day(d.date, zone: zone)].filter { !$0.isEmpty }.joined(separator: " · "),
                   to: ProjectPage.place(d.link), link: d.link.hasPrefix("https://") ? d.link : nil)
        } + p.notes.filter(\.writing).map { n in DocRow(id: "note:" + n.id, title: n.title, note: DocumentAsk.writing, writing: true) }
    }

    /// The page of the app an address of the browser client names, as far as the app has it.
    static func place(_ address: String) -> Place? {
        let parts = address.split(separator: "/").map(String.init)
        guard parts.count >= 3, parts[0] == "#" else { return nil }
        switch parts[1] {
        case "task": return parts.count > 3 && parts[3] == "chat" ? .chat(task: parts[2]) : .task(parts[2])
        case "changes": return .changes(parts[2].removingPercentEncoding ?? parts[2])
        case "review": return .review(parts[2].removingPercentEncoding ?? parts[2])
        case "project": return .project(parts[2])
        case "note": return parts.count > 3 ? .note(project: parts[2], note: parts[3]) : nil
        default: return nil
        }
    }
}

/// Asking the assistant for a document about a project or one of its tasks. It lands in the project's notes; nothing is published.
struct DocumentAsk: Equatable, Sendable {
    var project: String
    /// Empty for the project as a whole.
    var task = ""

    struct Kind: Equatable, Identifiable, Sendable {
        var id: String
        var name: String
        var hint: String
    }

    static let kinds = [
        Kind(id: "summary", name: "Summary", hint: "Who is it for, and how long?"),
        Kind(id: "design", name: "Design note", hint: "What should it explain or decide?"),
        Kind(id: "release", name: "Release notes", hint: "Since when, and for whom?"),
        Kind(id: "handover", name: "Handover", hint: "Who takes it over?"),
        Kind(id: "other", name: "Something else", hint: "What should the document be about?"),
    ]
    static let open = "Write a document"
    static let kindLabel = "Which document"
    static let textLabel = "What should be in it"
    static let note = "Saved in this project's notes on this machine. Nothing is published."
    static let yes = "Write it"
    static let cancel = "Cancel"
    static let done = "The assistant is writing it. It appears in the project's notes"
    /// After a note that is being written.
    static let writing = "the assistant is writing it…"

    var title: String { task.isEmpty ? "A document about this project" : "A document about this task" }

    /// What the box asks for, by the kind chosen; only "Something else" needs words.
    static func placeholder(_ kind: String) -> String {
        let k = kinds.first { $0.id == kind } ?? kinds[0]
        return k.hint + (k.id == "other" ? "" : " (optional)")
    }

    /// Nil when "Something else" was chosen without saying what.
    func action(kind: String, text: String, model: String = "", effort: String = "") -> Action? {
        let words = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if kind == "other", words.isEmpty { return nil }
        var a = Action(type: "document.write", task: task, text: words, mode: kind, scope: project)
        a.model = model.isEmpty ? nil : model
        a.effort = effort.isEmpty ? nil : effort
        return a
    }
}

/// Someone the owner waits for: who, about what, and the way to remind them in one's own words.
struct WaitRow: Equatable, Identifiable, Sendable {
    var who: String
    var name: String
    var about: String
    /// For how long, or when they were last reminded.
    var meta = ""
    var button = "Remind"
    /// The task it is about, when there is one.
    var to: Place?
    /// What the reminder starts with; the owner changes it as they like.
    var start = ""
    var placeholder = ""
    var note = ""
    /// The reminder without its words.
    var action: Action
    var done = ""
    var id: String { who + ":" + about }
}

/// A note of a project as the server gives it at `api/note`.
struct NoteText: Decodable, Equatable, Sendable {
    var title = ""
    var updated = ""
    var markdown = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        guard c.contains(Field("markdown")) else { throw ServerError.notSlackoff }
        title = c.read("title", or: "")
        updated = c.read("updated", or: "")
        markdown = c.read("markdown", or: "")
    }
}

/// A note of a project, as far as the phone has it.
enum NoteRead: Equatable, Sendable {
    case opening
    case failed
    case text(NoteText)
}

extension ProjectPage {
    /// Where a project was found: the tracker, a document of the owner's, or both; then what the document tells that the page does not.
    static func source(_ s: Snapshot, _ p: Project) -> Source? {
        let k = p.known
        if p.from.isEmpty && k == nil { return nil }
        var parts: [String] = []
        if p.from.contains("tracker") { parts.append("the tracker") }
        if p.from.contains("document") || k != nil { parts.append((k?.file ?? "").isEmpty ? "a document" : "a document: " + k!.file) }
        let goal = k?.goal ?? ""
        let people = k?.people ?? []
        return Source(
            from: "From " + parts.joined(separator: " · "),
            goal: goal == p.focus ? "" : goal,
            people: people.isEmpty ? "" : "People: " + people.joined(separator: ", "),
            tickets: (k?.tickets ?? []).map { key in Ticket(key: key, to: s.tasks.contains { $0.key == key } ? .task(key) : nil) }
        )
    }
}
