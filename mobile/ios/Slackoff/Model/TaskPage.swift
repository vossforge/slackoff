// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A task's page as words. The same sentences as in the browser client, in
// the order a narrow screen shows them.

import Foundation

/// The pull requests of a task, one short line each: on its page, "2 pull requests" over them (or "1 more pull request"
/// when the Code section shows the rest); on its board card only those that wait on the owner, with no count.
struct TaskPullList: Equatable, Sendable {
    var count = ""
    /// One quiet line when the task and its pull requests disagree; empty otherwise.
    var off = ""
    var rows: [Row] = []

    /// `repo` before the number when the task has several repositories, cut short with "…" when long; `name` the
    /// number, or "local branch"; `state` short ("open", "approved", "merged", "Closed: why"), or on a board card
    /// what is wanted (`wrong` when something is wrong); `about` its title, cut short last; `extra` what is to push
    /// and the other tickets it is for. `to` opens the changes in the app when the pull request is there, `out` it
    /// on its code host.
    struct Row: Equatable, Identifiable, Sendable {
        var id: String
        var repo = ""
        var name: String
        var state: String
        var about = ""
        var extra: [String] = []
        var to: Place?
        var out = ""
        /// The Merge button, with its confirm, when it can merge now; nil otherwise.
        var merge: Offer?
        var wrong = false
    }

    init(count: String, off: String = "", rows: [Row]) {
        self.count = count
        self.off = off
        self.rows = rows
    }

    /// On its page: all but those in `skip` (the Code section shows them). Nil when none is left.
    init?(_ s: Snapshot, key: String, skip: Set<String> = []) {
        guard let v = s.derived.tasks[key] else { return nil }
        let pulls = v.pulls.filter { !skip.contains($0.id) }
        off = v.pullsOff
        guard let first = pulls.first else {
            if v.pullsOff.isEmpty { return nil }
            return
        }
        let several = v.repos > 1
        rows = pulls.map { p in
            let pr = s.pullRequests.first { $0.id == p.id }
            return Row(id: p.id, repo: several ? p.repo : "", name: p.number > 0 ? Names.pullNumber(p.number, host: p.host) : several ? "" : "local branch",
                       state: !p.reason.isEmpty ? "Closed: " + p.reason : p.state == "open" && !p.review.isEmpty ? p.review : p.state,
                       about: p.title, extra: [toPushLine(pr?.toPush ?? 0), TicketHead.also(p.also)].filter { !$0.isEmpty },
                       to: pr != nil ? .changes(p.id) : nil, out: HomePage.secure(p.link), merge: pr.flatMap { s.mergeOffer($0) })
        }
        let n = pulls.count
        count = (pulls.count < v.pulls.count ? (n == 1 ? "1 more pull request" : "\(n) more pull requests") : (n == 1 ? "1 pull request" : "\(n) pull requests"))
            + (several || first.repo.isEmpty ? "" : " in " + first.repo)
    }

    /// On its board card: only the pull requests that wait on the owner (to merge, to answer, something wrong), each as
    /// its number and what is wanted. Nil when none does, so a calm card says nothing more.
    init?(board s: Snapshot, key: String) {
        guard let v = s.derived.tasks[key] else { return nil }
        rows = v.pulls.compactMap { p in
            guard let d = s.derived.prs[p.id], d.mergeable || d.turn == "mine" || d.turn == "problem" else { return nil }
            return Row(id: p.id, repo: p.number == 0 && v.repos > 1 ? p.repo : "", name: p.number > 0 ? Names.pullNumber(p.number, host: p.host) : v.repos > 1 ? "" : "local branch",
                       state: d.mergeable ? "ready to merge" : d.text.isEmpty ? p.state : d.text,
                       to: s.pullRequests.contains { $0.id == p.id } ? .changes(p.id) : nil, wrong: d.turn == "problem")
        }
        off = v.pullsOff
        if rows.isEmpty && off.isEmpty { return nil }
    }
}

/// One ticket of the tracker as a card over its pull requests: its key (to the task, when there is one),
/// the task's title, and "2 pull requests".
struct TicketHead: Equatable, Sendable {
    var key: KeyLink
    var title: String
    var count: String

    init(_ s: Snapshot, key: String, count n: Int) {
        self.key = KeyLink(s, key: key) ?? KeyLink(key: key)
        title = s.tasks.first { $0.key == key }?.title ?? ""
        count = Words.plural(n, "1 pull request", "\(n) pull requests")
    }

    /// "also KITE-14", quietly; empty when there is no other ticket.
    static func also(_ others: [String]) -> String { others.isEmpty ? "" : "also " + others.joined(separator: ", ") }

    /// Things about pull requests gathered under the first ticket each is for, in the order the first of each
    /// ticket comes; those for no ticket after them, each on its own with an empty key. One for two tickets is
    /// under the first and says "also" the other.
    static func group<T>(_ s: Snapshot, _ items: [T], id: (T) -> String) -> [(key: String, items: [T])] {
        var groups: [(key: String, items: [T])] = [], loose: [(key: String, items: [T])] = []
        for it in items {
            guard let k = s.ticketsOf(id(it)).first else { loose.append(("", [it])); continue }
            if let i = groups.firstIndex(where: { $0.key == k }) { groups[i].items.append(it) } else { groups.append((k, [it])) }
        }
        return groups + loose
    }
}

extension Snapshot {
    /// The tickets a pull request is for, the main one first, as the server read them.
    func ticketsOf(_ id: String) -> [String] { derived.prs[id]?.tickets ?? [] }

    /// What else a pull request shown under `ticket` is for.
    func also(_ id: String, but ticket: String) -> String { TicketHead.also(ticketsOf(id).filter { $0 != ticket }) }
}

/// A tracker key on a pull request: a tap opens it in the `tracker` when it has an address there, else `to` the task in the app.
struct KeyLink: Equatable, Identifiable, Sendable {
    var key: String
    var to: Place?
    var tracker = ""
    var id: String { key }

    init(key: String, to: Place? = nil, tracker: String = "") {
        self.key = key
        self.to = to
        self.tracker = tracker
    }

    /// Nil for no key; `known` when the server matched it to a task.
    init?(_ s: Snapshot, key: String, known: Bool = false) {
        guard !key.isEmpty else { return nil }
        let t = s.tasks.first { $0.key == key }
        let link = t.map(\.link).flatMap { $0.isEmpty ? nil : $0 } ?? s.ticketLinks[key] ?? ""
        self.init(key: key, to: t != nil || known ? .task(key) : nil, tracker: HomePage.secure(link))
    }
}

/// One quiet line atop a pull request: the ticket it is for (`key` to its task, and to the tracker), the task's
/// `title`, and `also` any other ticket.
struct TicketLine: Equatable, Sendable {
    var key: KeyLink
    var title = ""
    var also: [KeyLink] = []

    /// The ticket a pull request is for, or the task that holds it; nil for neither.
    init?(_ s: Snapshot, id: String, task: String) {
        let keys = s.ticketsOf(id)
        guard let k = keys.first ?? (task.isEmpty ? nil : task) else { return nil }
        key = KeyLink(s, key: k, known: k == task) ?? KeyLink(key: k)
        title = s.tasks.first { $0.key == k }?.title ?? ""
        also = keys.filter { $0 != k }.compactMap { KeyLink(s, key: $0) }
    }
}

struct TaskPage: Equatable, Sendable {
    /// The task's pull requests, from every repository; nil for none.
    var pulls: TaskPullList?
    var key = ""
    /// "Checkout rewrite, take 3 › LAN-232"
    var crumb = ""
    var title = ""
    var turn = Turn("idle")
    /// What there is to do, each in a sentence; or the one line about whose turn it is.
    var lines: [String] = []
    /// Where each of the lines is done, when that is another page; as many as there are lines.
    var ways: [Place?] = []
    var problem: String?
    /// Said in place of everything else about a task that was closed before it began.
    var closedNote: String?
    /// The one thing the page expects the owner to do, with a sentence beside it.
    var button: CardButton?
    var buttonNote = ""
    /// The way into the conversation about the task, once the task was started.
    var chat: Lead?
    var stages: [String] = []
    var stage = 0
    /// "4 Dec": when the stage reached was reached, if that is known.
    var stageSince = ""
    var draftsNote: String?
    /// Approved branches the owner publishes with a command of their own.
    var publishes: [Publish] = []
    var ticketTitle = "Ticket"
    var summary = ""
    /// The ticket is being read from the server.
    var readingTicket = false
    /// The ticket could not be read: the summary, then "Could not read the ticket · Try again".
    var ticketFailed = false
    var ticket: TicketText?
    /// The ticket in its tracker; only a secure address is ever opened.
    var tracker: String?
    /// Nil for a task that was not started: it has no code to speak of.
    var code: [CodeRow]?
    var everythingMerged = false
    var openItems: [String] = []
    var blocked = false
    var plan = ""
    var planOpen = false
    /// The plan waits for the owner's yes: it can still be changed by hand. What saving it sends, without the text.
    var planEdit: Action?
    var decisions: [String] = []
    var documents: [TaskDocument] = []
    /// Closing the task, with what would be lost by it said first; nil where a task cannot be closed.
    var close: CardButton?
    /// What the assistant does right now, and the last things it did, newest first.
    var doing: String?
    var did: [String] = []
    var tests: String?
    var testsFailed = false
    var notes: [String] = []
    /// The owner's notes that went with the assistant's work, in one quiet line; empty for none.
    var notesWent = ""
    /// Having the assistant write a document about the task: where the web offers it, and while none is being written.
    var writeDocument: DocumentAsk?
    /// "The assistant is writing “Handover”…" while a document asked for from this page is written.
    var writingDocument: String?
    /// Writing the plan in the quiet hours, before the task is started.
    var night: CardButton?
    /// Said in its place once it is queued.
    var queuedForNight: String?

    static let editPlan = "Edit the plan"
    static let editPlanNote = "Or tell the assistant in the chat what to change."
    static let savePlan = "Save the plan"
    static let cancel = "Cancel"
    static let planChanged = "The plan is changed"
    static let planLabel = "The plan"
    static let documentsTitle = "Documents"
    static let shortVersion = "Short version"
    static let ticketFailed = "Could not read the ticket"
    static let tryAgain = "Try again"
    static let originalText = "Original text"
    static let reply = "Reply"
    static let postInTracker = "Post in the tracker"
    static let nightTitle = "The plan is written in the quiet hours, while Overnight work is on"

    /// "Comments (3)"
    static func commentsTitle(_ n: Int) -> String { "Comments (\(n))" }
    static func commentPlaceholder(_ key: String) -> String { "Your comment on " + key }
}

/// The ticket as its tracker has it.
struct TicketText: Equatable, Sendable {
    /// What the assistant made of it: what it is for, and what must be true when it is done.
    var what = ""
    var needed: [String] = []
    var hasShort = false
    /// The ticket's own words, in Markdown.
    var original = ""
    /// "Reported by Mira Okafor · 28 Nov"
    var byline = ""
    var comments: [Comment] = []

    struct Comment: Equatable, Identifiable, Sendable {
        var id: Int
        /// "Tomas Lind · 29 Nov"
        var head: String
        var text: String
    }

    static let neededTitle = "Must be true when done:"

    /// The question asked before a comment is posted in the tracker under the owner's name.
    static func posting(_ text: String, on key: String) -> Confirm {
        Confirm(title: "Post this comment?", lines: ["It will be posted on \(key) in the tracker, under your name."], quote: text, yes: "Post my comment")
    }
}

/// A document or a thread the task goes back to.
struct TaskDocument: Equatable, Identifiable, Sendable {
    var id: Int
    var label: String
    /// "Drive · 29 Nov"
    var note: String
    var to: Place?
    var link: String?
}

/// A pull request of the task.
struct CodeRow: Equatable, Identifiable, Sendable {
    /// The pull request's own id: its changes open from here.
    var id: String
    var title: String
    /// "Draft", "In review", "Local"; empty when the state says nothing.
    var badge: String
    var name: String
    var turn: Turn
    var text: String
    var reviewers: String
}

extension TaskPage {
    /// Nil when the task is not there any more.
    init?(_ s: Snapshot, key: String, ticket read: TicketRead? = nil, now: Date, zone: TimeZone = .current) {
        guard let t = s.tasks.first(where: { $0.key == key }) else { return nil }
        let view = s.derived.tasks[key] ?? TurnView()
        let project = s.projects.first { $0.id == t.project }?.name ?? "Project"
        self.key = key
        crumb = "\(project) › \(key)" + (t.parentTitle.isEmpty || t.parentTitle == project ? "" : " · " + t.parentTitle)
            + [t.trackerState, t.assignee.isEmpty ? "" : s.person(t.assignee)].filter { !$0.isEmpty }.map { " · " + $0 }.joined()
        pulls = TaskPullList(s, key: key)
        title = t.title
        ticketTitle = t.link.isEmpty ? "The task" : "Ticket" // written in the app: there is no tracker to open
        summary = t.summary
        tracker = t.link.hasPrefix("https://") ? t.link : nil
        readingTicket = read == nil
        ticketFailed = read == .failed
        if case .read(let ticket?) = read {
            self.ticket = TicketText(
                what: ticket.short?.what ?? "", needed: ticket.short?.needed ?? [], hasShort: ticket.short != nil, original: ticket.description,
                byline: (t.link.isEmpty ? "Written by you" : "Reported by " + s.person(ticket.reporter)) + " · " + Words.day(ticket.created, zone: zone),
                comments: ticket.comments.enumerated().map { i, c in
                    TicketText.Comment(id: i, head: s.person(c.who) + " · " + Words.day(c.time, zone: zone), text: c.text)
                })
        }
        if let closing = t.closing {
            var action = Action(type: "task.close", task: key)
            if !closing.safe { action.mode = "lose" }
            close = CardButton(label: "Close the task", does: .send(action), confirm: Confirm(
                title: "Close \(key)?", lines: (closing.safe ? [closing.text] : []) + ["The task leaves your lists; what was said in its chat stays."],
                warning: closing.safe ? "" : closing.text, yes: closing.safe ? "Close the task" : "Close it and lose that work"), done: "The task is closed")
        }

        let writing = s.projects.first { $0.id == t.project }?.notes.first { $0.writing && $0.task == key }
        if t.started {
            if let w = writing {
                writingDocument = "The assistant is writing “\(w.title)”…"
            } else {
                writeDocument = DocumentAsk(project: t.project, task: key)
            }
        }

        guard t.started else {
            turn = Turn("not_started")
            if t.closed {
                closedNote = "You closed this task before it was started."
            } else {
                problem = ReposNote.of(s, "Tasks")
                button = CardButton(label: "Start with a plan", primary: true, does: .send(Action(type: "task.start", task: key)))
                buttonNote = "The assistant begins with a plan. You see the plan before any code is written."
                if s.queue.contains(where: { $0.task == key && $0.when == "overnight" }) {
                    queuedForNight = "Queued for the night"
                } else {
                    night = CardButton(label: "Plan overnight", does: .send(Action(type: "task.night", task: key)))
                }
            }
            return
        }

        chat = Lead(label: "Open the chat", to: .chat(task: key))
        turn = Turn(view.turn)
        lines = view.actions.isEmpty ? [view.text + (view.since.isEmpty ? "" : " · " + Words.span(view.since, now: now))] : view.actions
        ways = view.todos.map { todo in
            switch todo.kind {
            case "review", "merge", "publish", "changes": todo.pr.isEmpty ? nil : .changes(todo.pr)
            case "reply": todo.pr.isEmpty ? nil : .changes(todo.pr, thread: todo.ref.isEmpty ? nil : todo.ref)
            case "chat": .chat(task: key)
            default: nil // the plan stands on this very page, a question is answered on Home
            }
        }
        if ways.count != lines.count { ways = lines.map { _ in nil } }
        if !view.problem.isEmpty, view.problem != view.text, !view.actions.contains(view.problem) { problem = view.problem }

        if t.stage == 0, !view.running {
            if t.plan.isEmpty { // a first try that got no plan: asking again is one button
                button = CardButton(label: "Ask for the plan again", primary: true, does: .send(Action(type: "task.start", task: key)))
            } else { // the owner's yes to the plan: no code is written before it
                button = CardButton(label: "Build this plan", primary: true, does: .send(Action(type: "task.build", task: key)))
                buttonNote = "No code is written before you agree."
            }
        }

        stages = s.stages
        stage = min(max(t.stage, 0), max(s.stages.count - 1, 0))
        stageSince = t.stageDates.indices.contains(stage) ? Words.day(t.stageDates[stage], zone: zone) : ""
        let pulls = s.pullRequests.filter { $0.task == key }
        if t.stage == 1, pulls.contains(where: { $0.state == "draft" && $0.number > 0 }) {
            draftsNote = "Still at “Assistant works” because some pull requests are drafts on the code host."
        }

        publishes = pulls.compactMap(Publish.init)

        code = pulls.map { p in
            let v = s.derived.prs[p.id] ?? TurnView()
            return CodeRow(id: p.id, title: p.title, badge: p.number == 0 ? "Local" : Names.states[p.state] ?? "", name: Names.pullRequest(p),
                           turn: Turn(v.turn), text: Turn.line(v, now: now), reviewers: s.reviewers(p))
        }
        self.pulls = TaskPullList(s, key: key, skip: Set(pulls.map(\.id))) // the Code section shows these: only the others are listed over it
        everythingMerged = !pulls.isEmpty && pulls.allSatisfy { $0.state == "merged" }

        let blockers = t.openItems.filter { $0.kind == "blocker" }
        openItems = blockers.map { "Blocker: " + $0.text } + t.openItems.filter { $0.kind != "blocker" }.map { "Question: " + $0.text }
        blocked = !blockers.isEmpty
        plan = t.plan
        planOpen = t.stage == 0
        if t.stage == 0, !view.running, !t.plan.isEmpty { planEdit = Action(type: "task.plan", task: key) }
        decisions = t.decisions
        documents = t.documents.enumerated().map { i, d in
            TaskDocument(id: i, label: d.name,
                         note: [Document.kindWord(d.kind), d.date.isEmpty ? "" : Words.day(d.date, zone: zone)].filter { !$0.isEmpty }.joined(separator: " · "),
                         to: ProjectPage.place(d.link), link: d.link.hasPrefix("https://") ? d.link : nil)
        }

        if let activity = t.now, view.running { doing = "Now: \(activity.text) · \(Words.span(activity.since, now: now))" }
        did = t.steps.suffix(6).reversed().map { step in
            let state = step.state == "working" && !view.running ? "unfinished" : step.state
            return "\(step.text) · \(state) · \(Words.ago(step.time, now: now))"
        }
        tests = Names.tests[t.tests]
        testsFailed = t.tests == "failed"
        notes = t.notes
        notesWent = ProjectPage.notesWent(t.knowledgeNotes)
    }
}
