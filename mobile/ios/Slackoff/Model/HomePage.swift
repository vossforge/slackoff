// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home, "Waiting for you", as words: which cards there are, in which order,
// and what each one says. The server decides what waits; this only puts it
// into the same words and the same order as the browser client. Nothing here
// draws, so every word can be checked by a test.

import Foundation

struct HomePage: Equatable, Sendable {
    /// Every block named in one line; empty when nothing waits.
    var summary = ""
    /// What is said instead of the cards when nothing waits.
    var nothing: String?
    /// How fresh the look into the chat is, and whether the last look failed.
    var looked = ""
    var lookFailed = false
    /// The line about the assistant; nil while it has nothing to say.
    var live: String?
    var sections: [HomeSection] = []
}

struct HomeSection: Equatable, Identifiable, Sendable {
    var title: String
    var cards: [HomeCard]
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
}

extension HomePage {
    init(_ s: Snapshot, now: Date) {
        let lists = s.derived.home
        let build = Builder(s: s, now: now)
        let live = s.derived.live
        if live.state == "working" { // an idle assistant needs no line
            self.live = "\(live.text) · \(Words.span(live.since, now: now))" + (live.count > 1 ? " · \(live.count) agents running" : "")
        }
        let idle = "Nothing needs you right now. " + (live.state == "working" ? "The assistant is busy: \(live.text)."
            : live.state == "paused" ? "The assistant is paused." : "The assistant is free.")

        if s.isOwn { // one's own data: one list of what waits, and nothing the app has not read
            let waiting = build.waiting()
            sections = waiting.isEmpty ? [] : [HomeSection(title: "", cards: waiting)]
            nothing = waiting.isEmpty ? idle : nil
            return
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

        let reviews = lists.reviews.compactMap(build.review)
        let colleagues = (lists.chat + lists.work).compactMap(build.chat)

        // The line under the heading names every block, so nothing hides behind "more".
        summary = [
            (assistant.count, "from the assistant"),
            (mine.count, "on my pull requests"),
            (reviews.count, Words.plural(reviews.count, "review request", "review requests")),
            (colleagues.count, Words.plural(colleagues.count, "message from colleagues", "messages from colleagues")),
        ].filter { $0.0 > 0 }.map { "\($0.0) \($0.1)" }.joined(separator: " · ")

        if summary.isEmpty { nothing = idle }

        let chat = s.chat
        lookFailed = !chat.looking && !chat.error.isEmpty
        looked = chat.looking ? "Looking, about a minute…"
            : !chat.error.isEmpty ? "The last look failed: " + chat.error
            : chat.lookedAt.isEmpty ? "" : "Last checked " + Words.ago(chat.lookedAt, now: now)

        // By where it comes from: the assistant, the code host, the chat.
        sections = [
            HomeSection(title: "The assistant asks", cards: assistant),
            HomeSection(title: "My pull requests", cards: mine),
            HomeSection(title: "Your review is asked", cards: reviews),
            HomeSection(title: "Colleagues ask", cards: colleagues),
        ].filter { !$0.cards.isEmpty }
    }
}

private struct Builder {
    let s: Snapshot
    let now: Date

    private static let chatKinds = ["answered_me": " answered you", "wants_work": " asks for work no task covers"]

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

    /// With one's own data: the tasks, the pull requests no task holds and the reviews that wait for the owner.
    func waiting() -> [HomeCard] {
        func row(_ id: String, _ source: CardSource, _ title: String, _ text: String, _ turn: String, leads: Lead? = nil) -> HomeCard {
            HomeCard(id: id, source: source, what: turn == "problem" ? "Problem" : "Your turn", wrong: turn == "problem", pieces: [.title(title), .muted(text)], leads: leads)
        }
        func waits(_ view: TurnView?) -> Bool { view?.turn == "mine" || view?.turn == "problem" }
        var rows: [HomeCard] = []
        if s.can("tasks") {
            rows += s.tasks.compactMap { t in s.derived.tasks[t.key].flatMap { waits($0) ? row("task:" + t.key, .assistant, t.title, $0.text, $0.turn, leads: task(t.key)) : nil } }
        }
        if s.can("pulls") { // both come from the code host
            rows += s.pullRequests.filter { $0.task.isEmpty && $0.state != "merged" }.compactMap { p in
                s.derived.prs[p.id].flatMap { waits($0) ? row("pr:" + p.id, .codeHost(p.host), p.title, "\(name(p)) · \($0.text)", $0.turn) : nil }
            }
            rows += s.reviewRequests.filter { !$0.judged }.map {
                row("review:" + $0.id, .codeHost($0.host), $0.title, "\(name(repo: $0.repo, number: $0.number, host: $0.host)) · \(person($0.author)) asks for your review", "mine")
            }
        }
        return rows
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
        card.leads = task(key)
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
        card.leads = task(p.task)
        return card
    }

    func replies(_ id: String, _ threads: [ReviewerThread]) -> HomeCard? {
        guard let p = pullRequest(id) else { return nil }
        let n = threads.count
        var card = HomeCard(id: "replies:" + id, source: .codeHost(p.host), what: "Needs your reply",
                            facts: [n == 1 ? "1 comment from a reviewer" : "\(n) comments from reviewers", n == 1 ? "a reply is drafted" : "replies are drafted"],
                            pieces: [.title(p.title)])
        card.pieces += threads.prefix(2).map { .said(who: person($0.person), text: $0.text) }
        if n > 2 { card.pieces.append(.muted("and \(n - 2) more \(Words.plural(n - 2, "comment", "comments"))")) }
        card.leads = task(p.task)
        return card
    }

    func merge(_ id: String) -> HomeCard? {
        guard let p = pullRequest(id) else { return nil }
        var card = HomeCard(id: "merge:" + id, source: .codeHost(p.host), what: "Ready to merge",
                            facts: [p.task, name(p)].filter { !$0.isEmpty }, pieces: [.title(p.title)])
        if !p.reviewers.isEmpty {
            card.pieces.append(.muted(s.reviewers(p)))
        }
        card.leads = task(p.task)
        return card
    }

    func review(_ id: String) -> HomeCard? {
        guard let r = s.reviewRequests.first(where: { $0.id == id }) else { return nil }
        var card = HomeCard(id: "review:" + id, source: .codeHost(r.host), what: person(r.author) + " asks for your review",
                            facts: [name(repo: r.repo, number: r.number, host: r.host), Words.ago(r.time, now: now)].filter { !$0.isEmpty },
                            pieces: [.title(r.title)])
        if !r.explanation.isEmpty { card.pieces.append(.muted(r.explanation)) }
        return card
    }

    func chat(_ id: String) -> HomeCard? {
        guard let c = s.chat.items.first(where: { $0.id == id }) else { return nil }
        // the person's own words say what there is to answer; the summary stands in when they are not known
        var card = HomeCard(id: "chat:" + id, source: .chat, what: c.who + (Self.chatKinds[c.kind] ?? " wrote to you"),
                            facts: [c.place, Words.ago(c.time, now: now)].filter { !$0.isEmpty },
                            pieces: [c.quote.isEmpty ? .text(c.text) : .quote(c.quote)])
        if !c.reply.isEmpty { card.pieces.append(.muted("You replied: " + c.reply)) }
        if !c.reaction.isEmpty { card.pieces.append(.muted("You reacted " + c.reaction)) }
        return card
    }
}
