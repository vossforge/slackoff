// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A colleague's pull request the owner was asked to review, in the words of
// the browser client: what it is, what the assistant made of it, the comments
// that are written and not posted yet, and what the owner can say as a whole.

import Foundation

struct ReviewPage: Equatable, Sendable {
    var id = ""
    /// "lantern/web #392 · by Elif Kaya · main ← grid-skeletons"
    var name = ""
    var title = ""
    var explanation = ""
    var description = ""
    /// "You approved this pull request 5 min ago.": the review is given, nothing more is asked.
    var verdict: String?
    /// With one's own data: who asks and since when, and how a comment is made.
    var asks: Asks?
    var assistant = Assistant.fresh
    /// The conversation about this pull request.
    var scope = ""
    /// Comments that belong to no line of the changes.
    var whole: [DraftBox] = []
    /// Comments under lines of the changes.
    var drafts: [DraftBox] = []
    var files: [DiffFile] = []
    var noCode: String?
    /// What a line of the code opens; nil once the review is given.
    var writing: Writing?
    /// What the owner can say about all of it, least first; the last one is the one the page expects.
    var verdicts: [Verdict] = []
    /// The way to the pull request on its code host; nil without a secure address.
    var hostLink: OutLink?
    /// "Test it" and the assistant's last report on the tests.
    var testing: Testing?
    /// The owner's notes that went with the assistant's review, in one quiet line; empty for none.
    var notesWent = ""

    struct Asks: Equatable, Sendable {
        var who: String
        var note: String
    }

    /// Where the assistant's own review stands.
    enum Assistant: Equatable, Sendable {
        /// Not asked yet.
        case fresh
        /// It is reading the changes.
        case reading
        /// It has read them: what went wrong or changed since, and what can be asked of it now.
        case read(warnings: [Again], lay: Bool, again: Bool)
    }

    /// Something to tell the owner about the assistant's review, with the button that sets it right.
    struct Again: Equatable, Sendable {
        var text: String
        var button: String
    }

    struct DraftBox: Equatable, Identifiable, Sendable {
        var id: String
        var file = ""
        var line = 0
        var side = "new"
        /// "Your comment" or "Drafted by the assistant"
        var by: String
        var text: String
        /// It can still be changed or dropped.
        var open = true
    }

    struct Writing: Equatable, Sendable {
        var placeholder = "Your comment, or a question for the assistant"
        var add = "Add to my review"
        /// The same words as a question for the assistant, whenever the review can still be written.
        var ask = "Ask the assistant"
        var hint = ""
    }

    /// One way to send the review, and the question asked before it goes.
    struct Verdict: Equatable, Identifiable, Sendable {
        var kind: String // comment, changes, approve
        var label: String
        var primary = false
        var title: String
        var line: String
        /// What stands in the note to the author before the owner writes.
        var note = ""
        /// "Include the 2 comments on the code"; empty when there are none.
        var include = ""
        var includes = true
        var yes: String
        var done: String?
        var id: String { kind }
    }

    static let start = "Ask the assistant for a review"
    static let startNote = "The assistant only prepares drafts. Nothing is published without you."
    static let reading = "The assistant is reading the changes…"
    static let lay = "Lay the remarks out by line"
    static let layText = "Lay your remarks out as comments on the lines of the code."
    static let again = "Review again"
    static let gone = "It no longer waits for your review."

    /// Nil when the review request is not there any more.
    init?(_ s: Snapshot, id: String, changes: Changes?, now: Date) {
        guard let r = s.reviewRequests.first(where: { $0.id == id }) else { return nil }
        let pr = Names.pullRequest(repo: r.repo, number: r.number, host: r.host), there = r.host.isEmpty ? "the code host" : r.host
        self.id = id
        scope = "review:" + id
        name = ([pr, "by " + s.person(r.author), Names.branches(base: r.base, head: r.head)] + (r.tickets.isEmpty ? [] : [r.tickets.joined(separator: ", ")])).joined(separator: " · ")
        title = r.title
        explanation = r.explanation
        notesWent = ProjectPage.notesWent(r.knowledgeNotes)
        if r.link.hasPrefix("https://") { hostLink = OutLink(label: "Open on " + there, link: r.link) }
        description = s.isOwn ? r.description : ""
        testing = Testing.of(id: r.id, number: r.number, state: "", testing: r.testing, tested: r.tested, now: now)

        if r.judged {
            verdict = (r.verdict == "approve" ? "You approved this pull request " : "You asked for changes ") + Words.ago(r.verdictTime, now: now) + "."
        } else {
            if s.isOwn {
                asks = Asks(who: s.person(r.author) + " asks for your review",
                            note: "asked " + Words.ago(r.time, now: now) + ". Select a line to comment on it; nothing is posted until you send the review.")
            }
            switch r.status {
            case "new": assistant = .fresh
            case "working": assistant = .reading
            default:
                var warnings: [Again] = []
                if r.status == "error" { warnings.append(Again(text: "The assistant did not finish its review.", button: "Try again")) }
                if r.stale {
                    warnings.append(Again(text: "New commits arrived since the assistant read this. Its comments for the earlier commit are held back.", button: "Review the new commits"))
                }
                let ready = r.status == "ready" && !r.stale
                assistant = .read(warnings: warnings, lay: ready && !r.drafts.contains { !$0.mine }, again: ready)
            }
            writing = Writing()
        }

        switch changes {
        case .files(let read):
            files = read
            if read.isEmpty { noCode = "Nothing to show yet." }
        case .failed: noCode = "The changes could not be loaded."
        case .loading, nil: break
        }

        func onLine(_ d: ReviewRequest.Draft) -> Bool {
            !d.file.isEmpty && files.contains { f in f.name == d.file && f.lines.contains { $0.new == d.line } }
        }
        for d in r.drafts {
            let box = DraftBox(id: d.id, file: d.file, line: d.line, side: d.side.isEmpty ? "new" : d.side,
                               by: d.mine ? "Your comment" : "Drafted by the assistant", text: d.text, open: !r.judged)
            if onLine(d) { drafts.append(box) } else { whole.append(box) }
        }

        guard !r.judged, case .files = changes else { return }
        let n = r.drafts.count, done = s.isOwn ? "Your review is posted" : nil
        let include = n == 0 ? "" : n == 1 ? "Include the comment on the code" : "Include the \(n) comments on the code"
        let posted = "Your review of \(pr) will be posted on \(there) under your name."
        if n > 0 {
            verdicts.append(Verdict(kind: "comment", label: n == 1 ? "Post the comment only" : "Post the \(n) comments only", title: "Post your comments?",
                                    line: "Your comments on \(pr) will be posted on \(there) under your name. You neither approve nor request changes yet.",
                                    include: include, yes: "Post the comments", done: done))
        }
        verdicts.append(Verdict(kind: "changes", label: "Request changes", title: "Request changes?", line: posted, note: r.summaryForAuthor,
                                include: include, yes: "Request changes", done: done))
        verdicts.append(Verdict(kind: "approve", label: "Approve", primary: true, title: "Approve this pull request?", line: posted,
                                include: include, includes: false, yes: "Approve", done: done))
    }

    /// What the owner wrote about a line, as a question for the assistant: the line is quoted above the words.
    static func question(file: String, line: Int, code: String, text: String, side: String = "new") -> String {
        LineAsk.quote(file: file, line: line, side: side, code: code, text: text)
    }
}

/// One question about a line and what the assistant said to it.
struct LineAsked: Equatable, Sendable {
    var question: String
    var answer = ""
    var whenAsked = ""
    /// No answer yet.
    var waiting = false
    /// Sent, and the conversation has not read it back yet.
    var sending = false
    /// The words in place of an answer that is not there; empty with an answer.
    var status = ""
}

/// A question to the assistant about one line of a pull request. It goes to the pull request's conversation (or the review's) with the
/// line quoted first, and the page puts the question and its answer back under the line by that quote, as web/static/js/lineask.js does.
enum LineAsk {
    static let asked = "You asked the assistant"

    /// The first words of a question about a line; the same on the web.
    static func head(file: String, line: Int, side: String) -> String {
        "> \(file), \(side == "old" ? "removed line" : "line") \(line):"
    }

    /// The whole message: the line quoted with its code, then the question.
    static func quote(file: String, line: Int, side: String, code: String, text: String) -> String {
        "\(head(file: file, line: line, side: side)) \(code.trimmingCharacters(in: .whitespacesAndNewlines).prefix(160))\n\(text)"
    }

    /// The conversation in which a published pull request's lines are asked about, task or not.
    static func scope(_ pr: String) -> String { "pr:" + pr }

    /// The questions asked about one line, oldest first, each with the assistant's answer when it is there: the assistant's words between
    /// the question and the next thing the owner said. `pending` are messages sent and not read back yet.
    static func asks(_ talk: Conversation?, pending: [String], file: String, line: Int, side: String, now: Date) -> [LineAsked] {
        let head = head(file: file, line: line, side: side)
        func question(_ text: String) -> String {
            guard let nl = text.firstIndex(of: "\n") else { return text.trimmingCharacters(in: .whitespacesAndNewlines) }
            return String(text[text.index(after: nl)...]).trimmingCharacters(in: .whitespacesAndNewlines)
        }
        let turns = talk?.turns ?? []
        var out: [LineAsked] = []
        for (i, t) in turns.enumerated() where t.role == "owner" && t.text.hasPrefix(head) {
            var said: [String] = []
            for next in turns[(i + 1)...] {
                if next.role == "owner" { break }
                if next.role == "assistant", !next.text.isEmpty { said.append(next.text) }
            }
            out.append(LineAsked(
                question: question(t.text), answer: said.joined(separator: "\n\n"), whenAsked: Words.ago(t.time, now: now), waiting: said.isEmpty,
                status: !said.isEmpty ? "" : talk?.working == true ? "The assistant is answering…" : "No answer yet."
            ))
        }
        for p in pending where p.hasPrefix(head) {
            out.append(LineAsked(question: question(p), waiting: true, sending: true, status: "Sending…"))
        }
        return out
    }
}

/// What the assistant is busy with, what waits for it and what it has used: beside its chat on the Assistant page.
struct AssistantPage: Equatable, Sendable {
    var working: [Row] = []
    var queue: [Row] = []
    /// "184k tokens used today"; empty when the agent reports nothing.
    var usedToday = ""
    var limits: [Limit] = []
    var noLimits = false
    var done: [Row] = []
    /// The skills the phone can start, in the box "Skills".
    var skills: [SkillRow] = []

    struct Row: Equatable, Identifiable, Sendable {
        var id: String
        var task = ""
        var text: String
        /// What follows in grey: for how long, or when.
        var note = ""
        /// What its button sends, when it has one.
        var action: Action?
    }

    struct Limit: Equatable, Identifiable, Sendable {
        var name: String
        var used: Int
        var full: Bool
        var resets: String
        var id: String { name }
    }

    private static let when = ["now": "Now", "background": "In the background", "overnight": "Overnight"]

    init() {}

    init(_ s: Snapshot, now: Date) {
        skills = SkillRow.of(s)
        working = s.agents.enumerated().map { i, g in
            Row(id: "\(i):" + g.id, task: g.task, text: (g.about.isEmpty ? "" : g.about + " · ") + g.text, note: Words.span(g.since, now: now),
                action: Action(type: "assistant.stop", id: g.id))
        }
        queue = s.queue.enumerated().map { i, q in
            Row(id: "\(i):" + q.task, task: q.task, text: q.text, note: Self.when[q.when] ?? q.when, action: Action(type: "queue.remove", task: q.task, text: q.text))
        }
        if s.usage.today > 0 || !s.usage.limits.isEmpty {
            usedToday = Words.tokens(s.usage.today) + " tokens used today"
            limits = s.usage.limits.map { Limit(name: $0.name, used: $0.used, full: $0.used >= 85, resets: $0.resets.isEmpty ? "" : "starts again " + Words.ago($0.resets, now: now)) }
            noLimits = limits.isEmpty
        }
        done = s.activity.enumerated().compactMap { i, x in
            guard let at = Words.date(x.time), now.timeIntervalSince(at) < 86400 else { return nil }
            return Row(id: "\(i)", task: x.task, text: x.text, note: Words.ago(x.time, now: now) + (x.kind == "sandbox" ? " · sandbox test" : ""))
        }
    }
}
