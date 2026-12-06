// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home, "Waiting for you", as words: which cards there are, in which order,
// and what each one says. The server decides what waits; this only puts it
// into the same words and the same order as the browser client. Nothing here
// draws, so every word can be checked by a test.

import Foundation

struct HomePage: Equatable, Sendable {
    /// An address the app opens outside itself: only a secure one.
    static func secure(_ link: String) -> String { link.hasPrefix("https://") ? link : "" }

    /// What a reviewer asked, on a card: the review's words and the first two conversations, each one short line, and how many more.
    static func asksShort(_ a: ChangesAsk) -> [CardPiece] {
        var out: [CardPiece] = []
        if !a.summary.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { out.append(.quote(oneLine(a.summary))) }
        out += a.threads.prefix(2).map { .said(who: $0.place, text: oneLine($0.comments.first?.text ?? "")) }
        if a.threads.count > 2 { out.append(.muted("\(a.threads.count - 2) more")) }
        return out
    }

    /// Words on one short line: spaces and line breaks become one space, and past 140 characters an ellipsis.
    static func oneLine(_ text: String) -> String {
        let t = text.split(whereSeparator: { $0.isWhitespace || $0.isNewline }).joined(separator: " ")
        return t.count > 140 ? String(t.prefix(139)).trimmingCharacters(in: .whitespaces) + "…" : t
    }
    /// The quiet mark on the one card to do first.
    static let firstMark = "first"

    /// Every block named in one line; empty when nothing waits.
    var summary = ""
    /// What is said instead of the cards when nothing waits.
    var nothing: String?
    /// How fresh the look into the chat is, with the button that looks again.
    var chatLook: ChatLook?
    /// The line about the assistant; nil while it has nothing to say.
    var live: String?
    /// Where the assistant works now: the line leads straight to one, or lists several.
    var places: [WorkPlace] = []
    /// "3 errors nobody took", and the way to them.
    var errors: Lead?
    var sections: [HomeSection] = []
    /// With one's own data: the one short line when the owner must act; nil when all is fine.
    var act: ActLine?
    /// With one's own data, before anything is read: only the heading "Home", the line and the way to the test data.
    var first = false
}

/// "1 thing needs you · Fix": one short line above Home with one's own data, and where its button leads.
struct ActLine: Equatable, Sendable {
    var text: String
    var label: String
    /// Said to a screen reader for the button: "Fix: GitHub".
    var hint: String
    /// The part of the System page it opens: "What works", "Agent", "Code hosts".
    var at: String

    /// What is read from outside: one of them working is enough for the dashboard.
    static let sources = ["pulls", "tracker", "chat", "errors", "tasks"]
    /// Where what works and what does not is listed on the phone.
    static let status = "What works"

    /// The parts set up that do not work, and an agent's sign-in that ended: their names, and where each is mended.
    static func steps(_ s: Snapshot) -> [(name: String, at: String)] {
        let engines = Set(s.setup.engines.map(\.id))
        return s.capabilities.filter { $0.look == "needs" }.map { ($0.name, $0.id == "assistant" ? "Agent" : status) }
            + s.accesses.filter { $0.status == "expired" && engines.contains($0.id) }.map { ($0.name, "Agent") }
    }

    /// `first`: nothing is read yet, so the line says where to begin when nothing else applies.
    init?(_ s: Snapshot, first: Bool) {
        let todo = Self.steps(s)
        if !todo.isEmpty {
            let one = todo.count == 1
            self.init(text: one ? "1 thing needs you" : "\(todo.count) things need you", label: "Fix",
                      hint: one ? "Fix: " + todo[0].name : "Fix in System", at: one ? todo[0].at : Self.status)
            return
        }
        // the code host is connected and no repository is picked: nothing of it can be shown before
        if let pick = s.capabilities.first(where: { $0.id == "pulls" }), pick.state == "optional", pick.link.hasPrefix("#/settings/scope") {
            self.init(text: "Pick the repos you work on", label: "Pick", hint: "Pick the repositories you work on", at: Self.status)
            return
        }
        guard first else { return nil }
        self.init(text: "Connect your code host or tracker", label: "Connect", hint: "Connect a code host or a tracker", at: "Code hosts")
    }

    init(text: String, label: String, hint: String, at: String) {
        (self.text, self.label, self.hint, self.at) = (text, label, hint, at)
    }
}

/// The look into the chat, the code host and the tracker: how fresh it is, and the way to look again.
struct ChatLook: Equatable, Sendable {
    /// "Last checked 5 min ago", "Reading…", or the server's line when it is broken: "Team chat: not read"
    var text: String
    /// The last look failed.
    var wrong = false
    /// A look is under way: the button waits.
    var looking = false
    var button: CardButton
    /// When wrong, why in the server's words and what to do, under "Details" as in the browser; empty for none.
    var why = ""

    static let details = "Details"
}

struct HomeSection: Equatable, Identifiable, Sendable {
    var title: String
    var cards: [HomeCard]
    /// Its new read has not landed yet: what was read before is shown, with a quiet "reading…".
    var reading = false
    /// One quiet line under the cards, e.g. "1 asked of your team"; empty for none.
    var quiet = ""
    var id: String { title }
}

/// One thing that waits: what it is in words first, then the thing itself.
struct HomeCard: Equatable, Identifiable, Sendable {
    var id: String
    var source: CardSource
    var what: String
    var facts: [String] = []
    /// Something is wrong here: the only place the card turns red.
    var wrong = false
    var pieces: [CardPiece] = []
    /// What the owner can do right on the card.
    var buttons: [CardButton] = []
    /// Where the card is read and acted on in full.
    var leads: Lead?
    /// For a colleague's message: the ways to answer it.
    var talk: Talk?
    /// The task of the same tracker key, named by its key ("PAY-12"): the two are one piece of work.
    var key: Lead?
    /// The message where it was written, opened outside the app; empty when there is none.
    var link = ""
    /// The pull request on its code host, a small "↗" among the facts; empty when there is none.
    var out = ""
    /// On my pull requests: the ticket it shows under, with the other cards of that ticket next to it; nil for none.
    var ticket: TicketHead?
}

/// A pull request someone asks the owner to look at, and the ticket it is for: one quiet line on the message.
struct Look: Equatable, Sendable {
    /// The pull request's short name (lantern/web#392), opened at `link`; empty when it is the owner's own, which opens in the app.
    var name: String
    var link: String
    /// The tracker's key, opened at `ticketLink` when that is known.
    var ticket = ""
    var ticketLink = ""
    var mine = false

    /// "LAN-240", or "LAN-240, yours".
    var ticketLabel: String { mine ? ticket + ", yours" : ticket }

    /// lantern/web#392 from the pull request's address.
    static func nameOf(_ link: String) -> String {
        guard let m = link.firstMatch(of: /^https:\/\/[^\/]+\/(.+?)\/(?:pull|-\/merge_requests)\/(\d+)/) else { return "Pull request" }
        return "\(m.1)#\(m.2)"
    }
}

/// What the owner can do about a colleague's message, right on its card.
struct Talk: Equatable, Sendable {
    var id: String
    /// "Reply", or "Reply again" after a reply was sent.
    var reply: String
    var placeholder: String
    /// "Goes to #platform as your own message."
    var note: String
    var sent: String
    /// The title the box for a new task starts with; nil when the message asks for no work.
    var task: String?
    var taskDone: String
    /// A reply the assistant wrote, to be changed and sent; `drafting` while it writes.
    var draft = ""
    var drafting = false
    /// The reaction that is on the message already, or empty.
    var reaction = ""
    /// The person's first name, as the card says it.
    var first: String
    /// Said after the card was put away, with the way to bring it back.
    var hidden: String
    /// The owner's pull request the message is about, at the comment it belongs to when that is known.
    var pull: Place?
    /// The pull request the message asks the owner to look at, on the code host, and its ticket.
    var look: Look?
    /// Whether a reply and a reaction can be sent: not where the agent has no tool that sends them,
    /// nor another reaction once one is on that the connector cannot take off.
    var canReply = true
    var canReact = true
    /// Whether the owner's reaction can be taken off: without the tool, there is no Remove.
    var canUnreact = true
    /// Said under the box for a new task.
    var taskNote = "A new task in your tracker, with this message as its description."

    /// The reactions the server accepts.
    static let reactions = ["👍", "✅", "👀", "🙏", "❤️"]

    /// What a press on `pressed` in the reactions sends: the current one comes off, another takes its place.
    func choosing(_ pressed: String) -> Action {
        pressed == reaction ? Action(type: "chat.unreact", id: id) : Action(type: "chat.react", id: id, text: pressed)
    }

    /// The reaction button's face. While `sending` is on its way (an empty one: the current one coming off)
    /// it shows that emoji; the button is dimmed meanwhile.
    func face(sending: String? = nil) -> String {
        let shown = sending.map { $0.isEmpty ? reaction : $0 } ?? reaction
        return shown.isEmpty ? "React" : shown
    }
}

extension ChatLook {
    /// What the button does, said to a screen reader.
    static let again = "Read the chat, the code host and the tracker again"
    /// The words of the way to the message where it was written.
    static let openInChat = "Open in the chat"
}

extension HomeCard {
    /// A way on for the card's pull request: its button, or the sentence that says why there is none.
    mutating func add(_ way: WayOn?) {
        switch way {
        case .offer(let offer): buttons.append(CardButton(offer))
        case .note(let note): pieces.append(.muted(note))
        case nil: break
        }
    }

    mutating func add(_ ways: [WayOn]) {
        for way in ways { add(way) }
    }
}

/// Where a card came from.
enum CardSource: Equatable, Sendable {
    case assistant
    case codeHost(String) // the host's name as the server gives it, or empty
    case chat

    var label: String {
        switch self {
        case .assistant: "From the assistant"
        case .codeHost(let host): host.isEmpty ? "From the code host" : "From " + host
        case .chat: "From the chat"
        }
    }
}

enum CardPiece: Equatable, Sendable {
    case title(String)
    case text(String)
    case muted(String)
    case warning(String)
    case quote(String)
    /// One line of what somebody said: the name, then their words.
    case said(who: String, text: String)
    /// A line that opens to say more.
    case more(summary: String, detail: String)
    /// The conversation around a chat message: it opens to the messages, read from the chat when it is opened.
    case conversation(id: String)
}

/// One message of the conversation around a waiting chat message, its text exactly as written.
/// `isThis` is the message that waits for the owner.
struct ChatMessage: Decodable, Equatable, Sendable {
    var who = ""
    var mine = false
    var isThis = false
    var time = ""
    var text = ""

    init(who: String, mine: Bool = false, isThis: Bool = false, time: String, text: String) {
        self.who = who; self.mine = mine; self.isThis = isThis; self.time = time; self.text = text
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        who = c.read("who", or: "")
        mine = c.read("mine", or: false)
        isThis = c.read("this", or: false)
        time = c.read("time", or: "")
        text = c.read("text", or: "")
    }
}

/// The messages around one waiting chat message, oldest first: its thread, or the latest of its conversation.
/// Read from the chat when the owner opens the message, and kept only while the app runs. `reading` while the server still reads them.
struct ChatContext: Decodable, Equatable, Sendable {
    var id = ""
    var reading = false
    var error = ""
    var thread = false
    var messages: [ChatMessage] = []

    init(id: String, reading: Bool = false, error: String = "", thread: Bool = false, messages: [ChatMessage] = []) {
        self.id = id; self.reading = reading; self.error = error; self.thread = thread; self.messages = messages
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        guard c.contains(Field("messages")) else { throw ServerError.notSlackoff }
        id = c.read("id", or: "")
        reading = c.read("reading", or: false)
        error = c.read("error", or: "")
        thread = c.read("thread", or: false)
        messages = c.read("messages", or: [])
    }
}

/// The conversation around a message, as far as the phone has it.
enum ChatRead: Equatable, Sendable {
    case reading
    case failed
    case read(ChatContext)

    static let title = "The conversation"
    static let readingLine = "Reading…"
    static let failedLine = "Could not read the conversation."
    static let again = "Try again"
}

extension HomePage {
    init(_ s: Snapshot, now: Date, refreshing: Bool = false) {
        let lists = s.derived.home
        let build = Builder(s: s, now: now)
        let live = s.derived.live
        errors = s.errorsLead
        if live.state == "working" { // an idle assistant needs no line
            self.live = "\(live.text) · \(Words.span(live.since, now: now))" + (live.count > 1 ? " · \(live.count) agents running" : "")
            places = WorkPlace.of(s.agents)
        }
        let idle = "Nothing needs you right now. " + (live.state == "working" ? "The assistant is busy: \(live.text)."
            : live.state == "paused" ? "The assistant is paused." : "The assistant is free.")

        if s.isOwn { // one's own data: once something is read, the same Home as the test data's; before, one line to set up
            let reading = ActLine.sources.contains { id in s.capabilities.contains { $0.id == id && $0.state == "ready" } }
            first = !reading
            act = ActLine(s, first: first)
            if first {
                errors = nil
                self.live = nil
                places = []
                return
            }
        }

        let assistant = lists.questions.compactMap(build.question)
            + lists.plans.compactMap(build.plan)
            + lists.approvals.compactMap(build.approval)
            + lists.messages.compactMap(build.message)

        // One card for a pull request, however many comments wait on it.
        var waiting: [(pr: String, threads: [ReviewerThread])] = []
        for thread in lists.replies.compactMap({ id in s.reviewerThreads.first { $0.id == id } }) {
            if let i = waiting.firstIndex(where: { $0.pr == thread.pr }) { waiting[i].threads.append(thread) } else { waiting.append((thread.pr, [thread])) }
        }
        var mine: [HomeCard] = []
        for id in lists.problems {
            let threads = waiting.first { $0.pr == id }?.threads
            waiting.removeAll { $0.pr == id }
            if let card = build.problem(id, threads) { mine.append(card) }
        }
        mine += waiting.compactMap { build.replies($0.pr, $0.threads) }
        mine += lists.merges.compactMap(build.merge)
        mine += lists.pulls.compactMap(build.pull)

        let reviews = lists.reviews.compactMap(build.review)
        // in the order the app ranked them: a question first, the longest-waiting first
        let asking = Set(lists.chat + lists.work)
        let colleagues = s.chat.items.map(\.id).filter(asking.contains).compactMap(build.chat)

        // The line under the heading names every block, so nothing hides behind "more".
        summary = [
            (assistant.count, "from the assistant"),
            (mine.count, "on my pull requests"),
            (reviews.count, Words.plural(reviews.count, "review request", "review requests")),
            (colleagues.count, Words.plural(colleagues.count, "message from colleagues", "messages from colleagues")),
        ].filter { $0.0 > 0 }.map { "\($0.0) \($0.1)" }.joined(separator: " · ")

        // each block shows what was read before at once; one still being read says so quietly, and fills when it lands
        let code = s.reading.code, talk = s.reading.chat || s.chat.looking
        if summary.isEmpty && !code && !talk { nothing = idle }

        // only a chat that is set up and broken is named here; one not set up is Settings' business
        let chat = s.chat, warning = chat.warning
        let looking = s.readingAny || refreshing // pressed here: it turns at once, before the server says so
        chatLook = ChatLook(
            text: looking ? "Reading…"
                // the server's own line, as in the browser; an older server sends only its error
                : warning.map { chat.note == nil ? "The last look failed: " + $0 : $0 }
                // past the cap, how many more wait, quietly: they come on a later look
                ?? (chat.lookedAt.isEmpty ? "" : "Last checked " + Words.ago(chat.lookedAt, now: now) + (chat.more > 0 ? " · +\(chat.more) more" : "")),
            wrong: !looking && warning != nil, looking: looking,
            button: CardButton(label: ChatLook.again, does: .send(Action(type: "context.refresh"))),
            why: !looking && warning != nil ? chat.note?.detail ?? "" : "")

        // What to do first comes first in each block: what blocks others, what is broken, what is close
        // to done, then the rest, the longest waiting first. The server ranks it; what it does not
        // name follows in its block's own order. One quiet "first" on the card to do first of all.
        let rank = Dictionary(lists.order.map { ($0.kind == "work" ? "chat" : $0.kind) + ":" + $0.id }.enumerated().map { ($1, $0) }, uniquingKeysWith: min)
        func ranked(_ cards: [HomeCard]) -> [HomeCard] {
            cards.enumerated().map { (at: rank[$1.id] ?? rank.count + $0, card: $1) }.sorted { $0.at < $1.at }.map(\.card)
        }
        let top = (assistant + mine + reviews + colleagues).filter { rank[$0.id] != nil }.min { rank[$0.id]! < rank[$1.id]! }?.id
        func marked(_ cards: [HomeCard]) -> [HomeCard] {
            ranked(cards).map { c in
                var c = c
                if c.id == top { c.facts.append(HomePage.firstMark) }
                return c
            }
        }

        // my pull requests by ticket: the cards of one ticket together under its head, where the most urgent of them
        // would be; each keeps its own rank and mark; those for no ticket after, as they are
        func byTicket(_ cards: [HomeCard]) -> [HomeCard] {
            let pr = { (c: HomeCard) in String(c.id.drop { $0 != ":" }.dropFirst()) }
            let groups = TicketHead.group(s, cards, id: pr)
            return (groups.filter { !$0.key.isEmpty } + groups.filter { $0.key.isEmpty }).flatMap { g -> [HomeCard] in
                guard !g.key.isEmpty else { return g.items }
                let head = TicketHead(s, key: g.key, count: g.items.count)
                return g.items.map { c in
                    var c = c
                    c.ticket = head
                    let also = s.also(pr(c), but: g.key)
                    if !also.isEmpty { c.facts.insert(also, at: c.facts.firstIndex(of: HomePage.firstMark) ?? c.facts.count) }
                    return c
                }
            }
        }

        // By where it comes from: the assistant, the code host, the chat; a phone stacks them.
        sections = [
            HomeSection(title: "The assistant asks", cards: marked(assistant)),
            HomeSection(title: "My pull requests", cards: byTicket(marked(mine)), reading: code),
            HomeSection(title: "Your review is asked", cards: marked(reviews), reading: code, quiet: Self.askedLine(s)),
            HomeSection(title: "Colleagues ask", cards: marked(colleagues), reading: talk),
        ].filter { !$0.cards.isEmpty || !$0.quiet.isEmpty || $0.reading && $0.title != "Your review is asked" }
    }

    /// Home's quiet word under the reviews asked of the owner: the ones asked of a team the owner is in, which wait
    /// for nobody in particular, and the reviews that could not be read, so none is not taken for nothing.
    static func askedLine(_ s: Snapshot) -> String {
        let team = s.reviewRequests.filter { $0.forTeam && !$0.judged }.count
        return [team == 0 ? "" : "\(team) asked of your team", s.askedMissing].filter { !$0.isEmpty }.joined(separator: " · ")
    }
}

private struct Builder {
    let s: Snapshot
    let now: Date

    private static let chatKinds = ["answered_me": " answered you", "wants_work": " asks for work no task covers"]
    /// The quiet line on a message the owner marked 👀 or ⏳: it still waits.
    static let looking = "You're looking 👀"

    /// The owner's reaction in one quiet line: "You're looking 👀" while they are on it, else "You reacted ✅".
    static func reacted(_ c: ChatItem) -> String? {
        c.looking ? looking : c.reaction.isEmpty ? nil : "You reacted " + c.reaction
    }

    func person(_ id: String) -> String { s.person(id) }

    func pullRequest(_ id: String) -> PullRequest? {
        s.pullRequests.first { $0.id == id }
    }

    func name(repo: String, number: Int, host: String) -> String { Names.pullRequest(repo: repo, number: number, host: host) }

    func name(_ p: PullRequest) -> String { Names.pullRequest(p) }

    /// The way into a task, for a card that belongs to one.
    func task(_ key: String, _ label: String = "Open the task") -> Lead? {
        key.isEmpty || !s.tasks.contains { $0.key == key } ? nil : Lead(label: label, to: .task(key))
    }

    /// A pull request no task holds that waits for the owner: what it needs, and the way to it.
    func pull(_ id: String) -> HomeCard? {
        guard let p = pullRequest(id) else { return nil }
        // a task of the same tracker key is the same piece of work: its key leads there
        let a = p.changesAsked, when = a.map { Words.ago($0.time, now: now) } ?? ""
        var card = HomeCard(id: "pull:" + id, source: .codeHost(p.host), what: s.derived.prs[id]?.text ?? "",
                        facts: [name(p)] + (when.isEmpty ? [] : [when]), pieces: [.title(p.title)] + (a.map(HomePage.asksShort) ?? []), leads: Lead(label: "Open the pull request", to: .changes(id)),
                        key: p.key.isEmpty ? nil : Lead(label: p.key, to: .task(p.key)), out: HomePage.secure(p.link))
        // ready to merge: the button is here, not only on the pull request's page
        card.add(s.mergeOffer(p).map(WayOn.offer))
        return card
    }

    func question(_ id: String) -> HomeCard? {
        guard let q = s.questions.first(where: { $0.id == id }) else { return nil }
        let old = Words.date(q.asked).map { now.timeIntervalSince($0) > 86400 } ?? false
        var card = HomeCard(id: "question:" + q.id, source: .assistant, what: "A question",
                            facts: [q.task] + (old ? ["open for " + Words.span(q.asked, now: now)] : []), pieces: [.title(q.text)])
        if !q.recommendation.isEmpty { card.pieces.append(.more(summary: "The assistant suggests: " + q.recommendation, detail: q.reasoning)) }
        func answer(_ a: String) -> Deed { .send(Action(type: "question.answer", id: q.id, answer: a)) }
        card.buttons = [
            CardButton(label: "Yes", primary: q.recommendation == "yes", does: answer("yes")),
            CardButton(label: "No", primary: q.recommendation == "no", does: answer("no")),
            CardButton(label: "Another answer", does: .ownAnswer(question: q.id)),
        ]
        card.leads = task(q.task)
        return card
    }

    /// A plan the assistant wrote and builds only on the owner's yes.
    func plan(_ key: String) -> HomeCard? {
        guard let t = s.tasks.first(where: { $0.key == key }) else { return nil }
        let steps = t.plan.split(separator: "\n").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        var card = HomeCard(id: "plan:" + key, source: .assistant, what: "A plan to approve", facts: [key], pieces: [.title(t.title)])
        if let first = steps.first {
            let unnumbered = first.replacing(/^\d+[.)]\s*/, with: "")
            card.pieces.append(.muted((steps.count == 1 ? "" : "\(steps.count) steps, first: ") + unnumbered))
        }
        card.leads = task(key, "Read the plan") // the yes is given on the task's page, where the whole plan is
        return card
    }

    func approval(_ key: String) -> HomeCard? {
        guard let t = s.tasks.first(where: { $0.key == key }) else { return nil }
        var card = HomeCard(id: "approval:" + key, source: .assistant, what: "Ready for your review", facts: [key], pieces: [.title(t.title)])
        if let words = Names.tests[t.tests] { card.pieces.append(t.tests == "failed" ? .warning(words) : .muted(words)) }
        // what is approved is read first: the way leads to the changes that are ready
        card.leads = s.pullRequests.first { $0.task == key && $0.state == "ready" }.map { Lead(label: "See the changes", to: .changes($0.id)) }
        return card
    }

    func message(_ id: String) -> HomeCard? {
        guard let m = s.outgoingMessages.first(where: { $0.id == id }) else { return nil }
        let chat = m.channel == "chat"
        return HomeCard(id: "message:" + m.id, source: chat ? .chat : .codeHost(""), what: "A message for " + person(m.person),
                        facts: [chat ? "to send in the chat" : "to send on the code host", m.task], pieces: [.quote(m.text)],
                        buttons: [CardButton(label: "Copy", does: .copy(m.text)),
                                  CardButton(label: "I sent it", primary: true, does: .send(Action(type: "message.sent", id: m.id)))],
                        leads: task(m.task))
    }

    /// A pull request that cannot go on as it is: failing checks or a conflict.
    func problem(_ id: String, _ threads: [ReviewerThread]?) -> HomeCard? {
        guard let p = pullRequest(id) else { return nil }
        var card = HomeCard(id: "problem:" + id, source: .codeHost(p.host), what: s.derived.prs[id]?.text ?? "",
                            facts: [p.task, name(p)].filter { !$0.isEmpty }, wrong: true, pieces: [.title(p.title)])
        let failed = p.checks.filter { $0.state == "fail" }.map(\.name)
        if !failed.isEmpty { card.pieces.append(.muted("Failed: " + failed.joined(separator: ", "))) }
        if let threads {
            card.pieces.append(.muted(threads.count == 1 ? "1 comment from a reviewer also waits for your reply."
                : "\(threads.count) comments from reviewers also wait for your reply."))
        }
        card.add(s.fixingConflict(p, now: now))
        card.leads = Lead(label: "Open the pull request", to: .changes(id))
        card.out = HomePage.secure(p.link)
        return card
    }

    func replies(_ id: String, _ threads: [ReviewerThread]) -> HomeCard? {
        guard let p = pullRequest(id) else { return nil }
        let n = threads.count
        var card = HomeCard(id: "replies:" + id, source: .codeHost(p.host), what: "Needs your reply",
                            facts: [name(p), n == 1 ? "1 comment from a reviewer" : "\(n) comments from reviewers", n == 1 ? "a reply is drafted" : "replies are drafted"],
                            pieces: [.title(p.title)])
        card.pieces += threads.prefix(2).map { .said(who: person($0.person), text: $0.text) }
        if n > 2 { card.pieces.append(.muted("and \(n - 2) more \(Words.plural(n - 2, "comment", "comments"))")) }
        card.leads = Lead(label: n == 1 ? "Open the reply" : "Open the replies", to: .changes(id, thread: threads.first?.id))
        card.out = HomePage.secure(p.link)
        return card
    }

    func merge(_ id: String) -> HomeCard? {
        guard let p = pullRequest(id) else { return nil }
        var card = HomeCard(id: "merge:" + id, source: .codeHost(p.host), what: "Ready to merge",
                            facts: [p.task, name(p)].filter { !$0.isEmpty }, pieces: [.title(p.title)])
        if !p.reviewers.isEmpty {
            card.pieces.append(.muted(s.reviewers(p)))
        }
        card.add(s.merging(p)) // merging is asked once more, with what merges into what
        card.add(s.fixingConflict(p, now: now))
        card.leads = Lead(label: "Open the pull request", to: .changes(id))
        card.out = HomePage.secure(p.link)
        return card
    }

    func review(_ id: String) -> HomeCard? {
        guard let r = s.reviewRequests.first(where: { $0.id == id }) else { return nil }
        var card = HomeCard(id: "review:" + id, source: .codeHost(r.host), what: person(r.author) + " asks for your review",
                            facts: [name(repo: r.repo, number: r.number, host: r.host), Words.ago(r.time, now: now)].filter { !$0.isEmpty },
                            pieces: [.title(r.title)])
        if !r.explanation.isEmpty { card.pieces.append(.muted(r.explanation)) }
        card.leads = Lead(label: "Open the review", to: .review(id))
        card.out = HomePage.secure(r.link)
        return card
    }

    func chat(_ id: String) -> HomeCard? {
        guard let c = s.chat.items.first(where: { $0.id == id }) else { return nil }
        // the person's own words say what there is to answer; the summary stands in when they are not known
        var card = HomeCard(id: "chat:" + id, source: .chat, what: c.who + (Self.chatKinds[c.kind] ?? " wrote to you"),
                            facts: [c.place, Words.ago(c.time, now: now), c.count > 1 ? "\(c.count) messages" : ""].filter { !$0.isEmpty },
                            pieces: [c.quote.isEmpty ? .text(c.text) : .quote(c.quote)])
        // what was said with them just before: one quiet line, the thread behind it
        if !c.before.isEmpty { card.pieces.append(c.beforeThread.isEmpty ? .muted(c.before) : .more(summary: c.before, detail: c.beforeThread)) }
        card.pieces.append(.conversation(id: c.id))
        if !c.reply.isEmpty { card.pieces.append(.muted("You replied: " + c.reply)) }
        if let reacted = Self.reacted(c) { card.pieces.append(.muted(reacted)) }
        let first = c.who.split(separator: " ").first.map(String.init) ?? c.who, demo = s.isDemo
        // what the app cannot do with these messages has no button: no tool sends it
        let pull = pullRequest(c.pr).map { Place.changes($0.id, thread: s.reviewerThreads.first { $0.id == c.prThread }?.id) }
        let cannot = s.chat.cannot, wantsWork = c.kind == "wants_work" && c.task.isEmpty && !cannot.contains("task")
        card.talk = Talk(id: c.id, reply: c.reply.isEmpty ? "Reply" : "Reply again", placeholder: "Your reply to " + first,
                         note: "Goes to \(c.place) as your own message.", sent: demo ? "With the test data nothing is really sent" : "Your reply is sent",
                         task: wantsWork ? c.taskTitle : nil, taskDone: demo ? "The task is created in the test data" : "The task is created",
                         draft: c.draft, drafting: c.drafting, reaction: c.reaction, first: first,
                         hidden: "Hidden. It comes back if \(first) writes again",
                         pull: pull, look: look(c, own: pull != nil),
                         canReply: !cannot.contains("reply"), canReact: !cannot.contains("react") && (!cannot.contains("unreact") || c.reaction.isEmpty),
                         canUnreact: !cannot.contains("unreact"),
                         taskNote: demo ? "A new task in your tracker, with this message as its description." : "A new task, with this message as its description.")
        if !c.task.isEmpty { card.key = Lead(label: c.task, to: .task(c.task)) }
        // the ticket of the pull request, when it is the owner's task, opens there
        else if c.ticketMine, let lead = task(c.ticket, "Open " + c.ticket) { card.leads = lead }
        card.link = c.link
        return card
    }

    /// The pull request a message asks the owner to look at, and its ticket; the owner's own pull request opens in the app instead.
    private func look(_ c: ChatItem, own: Bool) -> Look? {
        let link = !own && c.prLink.hasPrefix("https://") ? c.prLink : ""
        if link.isEmpty && c.ticket.isEmpty { return nil }
        return Look(name: link.isEmpty ? "" : Look.nameOf(link), link: link, ticket: c.ticket,
                    ticketLink: c.ticketLink.hasPrefix("https://") ? c.ticketLink : "", mine: c.ticketMine)
    }
}
