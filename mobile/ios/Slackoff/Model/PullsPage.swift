// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// "My pull requests" as words: the open ones by what happens to them next,
// then the reviews colleagues ask for, then the ones closed lately with why. The same blocks, in the same order,
// as the browser client.

import Foundation

struct PullsPage: Equatable, Sendable {
    /// "3 of 9 wait for you. The rest is with reviewers or the assistant."
    var summary = ""
    /// Said instead of the blocks when there is nothing at all.
    var nothing: String?
    var groups: [PullsGroup] = []
    /// The reviews asked of the owner could not be read: one quiet line; empty when they were.
    var asked = ""
}

struct PullsGroup: Equatable, Identifiable, Sendable {
    var title: String
    /// "waits for you", or nothing.
    var note = ""
    var wrong = false
    /// Open from the start: what needs the owner.
    var open = false
    var rows: [PullRow]
    var id: String { title }
}

struct PullRow: Equatable, Identifiable, Sendable {
    var id: String
    var title: String
    /// "Open", "Approved", "Local"; empty when the state says nothing.
    var badge = ""
    /// "✓ checks passed"; empty for a local branch.
    var checks = ""
    var checksFail = false
    var facts: [String] = []
    /// What to be careful about, e.g. "merges into release".
    var warnings: [String] = []
    /// What happens next, and who is waited for.
    var next = ""
    var wrong = false
    var to: Place?
    /// The pull request on its code host, a small "↗" after the facts; empty when there is none.
    var out = ""
    /// The tracker keys it names: each opens it in the tracker, or leads to its task.
    var keys: [KeyLink] = []
    /// The ticket it shows under, with the others of that ticket next to it; nil for none.
    var ticket: TicketHead?
    /// The Merge button, with its confirm, when it can merge now; nil otherwise.
    var merge: Offer?
}

extension Names {
    static let checkStates = ["ok": "checks passed", "fail": "checks failing", "running": "checks running", "none": "no checks", "unknown": "checks not readable"]
    static let checkGlyphs = ["ok": "✓", "fail": "✕", "running": "●", "none": "○", "unknown": "?"]
    static let reviewStates = ["new": "not started", "starting": "the assistant is starting", "working": "the assistant is working",
                               "ready": "the assistant's review is ready", "error": "stopped with an error"]

    /// "main ← feature": the branch it merges into first, as the code host shows it.
    static func branches(base: String, head: String) -> String { "\(base) ← \(head)" }
}

extension Snapshot {
    func defaultBranch(_ repo: String) -> String {
        repositories.first { $0.name == repo }.map(\.defaultBranch).flatMap { $0.isEmpty ? nil : $0 } ?? "main"
    }
}

extension PullsPage {
    private static let groups = [("problem", "Failing checks or a conflict"), ("mine", "Needs you"), ("merge", "Ready to merge"), ("waiting", "Waiting for others"),
                                 ("draft", "Drafts"), ("assistant", "The assistant is on it"), ("local", "Local, not published yet")]
    private static let needsOwner: Set = ["problem", "mine", "merge"]

    init(_ s: Snapshot, now: Date) {
        guard s.can("pulls") else { return }
        let open = s.pullRequests.filter { $0.state != "merged" }
        let order = Self.groups.map(\.0)
        func at(_ p: PullRequest) -> Int { order.firstIndex(of: s.derived.prs[p.id]?.group ?? "") ?? -1 }
        let mine = open.filter { Self.needsOwner.contains(s.derived.prs[$0.id]?.group ?? "") }.count // each pull request counts for itself
        // the pull requests of one ticket together, in the block of the most urgent of them; those for no ticket after
        let parts = TicketHead.group(s, open.filter { at($0) >= 0 }, id: \.id).map { g in
            (key: g.key, items: g.items.enumerated().sorted { (at($0.element), $0.offset) < (at($1.element), $1.offset) }.map(\.element), box: g.items.map(at).min() ?? 0)
        }
        for (i, (group, label)) in Self.groups.enumerated() {
            let here = parts.filter { $0.box == i }
            guard !here.isEmpty else { continue }
            let needs = Self.needsOwner.contains(group)
            let rows = here.flatMap { g -> [PullRow] in
                guard !g.key.isEmpty else { return g.items.map { Self.row($0, s, now) } }
                let head = TicketHead(s, key: g.key, count: g.items.count)
                return g.items.map { p in
                    var r = Self.row(p, s, now)
                    r.ticket = head
                    r.keys = [] // the key is the card's; the row says only what else it is for
                    let also = s.also(p.id, but: g.key)
                    if !also.isEmpty { r.facts.append(also) }
                    return r
                }
            }
            groups.append(PullsGroup(title: label, note: needs ? "waits for you" : "", wrong: group == "problem", open: needs, rows: rows))
        }
        if !open.isEmpty {
            summary = (mine > 0 ? "\(mine) of \(open.count) wait for you." : "None of them waits for you.") + " The rest is with reviewers or the assistant."
        }
        let requests = s.reviewRequests.filter { !$0.forTeam }, team = s.reviewRequests.filter(\.forTeam)
        if !requests.isEmpty {
            let asked = requests.contains { !$0.judged }
            groups.append(PullsGroup(title: "Asked for your review", note: asked ? "waits for you" : "", open: true, rows: requests.map { Self.row($0, s, now) }))
        }
        // asked of a team the owner is in: apart, closed, waiting for nobody in particular
        if !team.isEmpty {
            groups.append(PullsGroup(title: "Asked of your team", note: "your team", rows: team.map { Self.row($0, s, now) }))
        }
        asked = s.askedMissing
        if !s.closedPulls.isEmpty {
            groups.append(PullsGroup(title: "Closed lately", rows: s.closedPulls.map { Self.closedRow($0, s, now) }))
        }
        // what was read before is shown at once; a new read under way says so quietly
        let reading = s.reading.code
        if reading && !summary.isEmpty { summary += Reading.mark }
        if open.isEmpty, s.reviewRequests.isEmpty {
            nothing = reading ? "Reading your pull requests…" : !s.askedMissing.isEmpty ? "No open pull requests." : "No open pull requests and nobody is asking for your review."
        }
    }

    private static func row(_ p: PullRequest, _ s: Snapshot, _ now: Date) -> PullRow {
        let v = s.derived.prs[p.id] ?? TurnView()
        let checks = Names.checkStates[p.checksState] != nil ? p.checksState : "none"
        var row = PullRow(id: p.id, title: p.title, badge: p.number == 0 ? "Local" : Names.states[p.state] ?? "", to: .changes(p.id))
        row.out = HomePage.secure(p.link)
        if p.number != 0 {
            row.checks = (Names.checkGlyphs[checks] ?? "") + " " + (Names.checkStates[checks] ?? "")
            row.checksFail = checks == "fail"
        }
        row.facts = [Names.pullRequest(p), p.yours ? "" : p.kind, "updated " + Words.ago(p.updated, now: now), toPushLine(p.toPush)].filter { !$0.isEmpty }
        row.keys = [KeyLink(s, key: p.task.isEmpty ? p.key : p.task, known: true)].compactMap { $0 }
        if !p.base.isEmpty, p.base != s.defaultBranch(p.repo) { row.warnings.append("merges into " + p.base) }
        if !p.baseWarning.isEmpty { row.warnings.append(p.baseWarning) }
        let who = s.reviewers(p)
        row.next = v.text + (v.since.isEmpty ? "" : " · " + Words.span(v.since, now: now)) + (who.isEmpty ? "" : " · " + who)
        row.wrong = v.turn == "problem"
        row.merge = s.mergeOffer(p)
        return row
    }

    /// One the owner closed from the app lately: why, and when; it opens on its code host only.
    private static func closedRow(_ p: PullRequest, _ s: Snapshot, _ now: Date) -> PullRow {
        var row = PullRow(id: "closed:" + p.id, title: p.title, badge: Names.states[p.state] ?? "")
        row.out = HomePage.secure(p.link)
        row.facts = [Names.pullRequest(p), p.closedAt.isEmpty ? "" : "closed " + Words.ago(p.closedAt, now: now)].filter { !$0.isEmpty }
        row.keys = [KeyLink(s, key: p.task.isEmpty ? p.key : p.task, known: true)].compactMap { $0 }
        row.next = p.closeReason.isEmpty ? "" : "Closed: " + p.closeReason
        return row
    }

    private static func row(_ r: ReviewRequest, _ s: Snapshot, _ now: Date) -> PullRow {
        var row = PullRow(id: "review:" + r.id, title: r.title, to: .review(r.id))
        row.out = HomePage.secure(r.link)
        row.keys = r.tickets.compactMap { KeyLink(s, key: $0) }
        row.facts = [s.person(r.author), Names.pullRequest(repo: r.repo, number: r.number, host: r.host), Names.branches(base: r.base, head: r.head),
                     (r.forTeam ? "asked of your team " : "asked ") + Words.ago(r.time, now: now)]
        row.next = r.judged ? (r.verdict == "approve" ? "You approved it " : "You asked for changes ") + Words.ago(r.verdictTime, now: now)
            : !r.drafts.isEmpty ? (r.drafts.count == 1 ? "One comment is not posted yet" : "\(r.drafts.count) comments are not posted yet")
            : r.forTeam && r.status == "new" ? "Your team's review"
            : s.isOwn ? "Waits for your review" : Names.reviewStates[r.status] ?? r.status
        return row
    }
}
