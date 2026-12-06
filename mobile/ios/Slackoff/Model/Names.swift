// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// How things are called on every page: a person, a pull request, whose turn
// it is. The same words as in the browser client.

import Foundation

enum Names {
    static let verdicts = ["silent": "has not answered", "approved": "approved", "changes": "asked for changes", "commented": "commented"]
    static let tests = ["passed": "The assistant's own tests passed", "failed": "The assistant's own tests failed", "pending": "The assistant's tests are still running"]
    static let states = ["draft": "Draft", "open": "Open", "published": "Open", "in_review": "In review", "changes": "Changes requested",
                         "approved": "Approved", "merged": "Merged", "closed": "Closed"]

    /// A pull request's name the way its code host writes it.
    static func pullRequest(repo: String, number: Int, host: String) -> String {
        number == 0 ? "\(repo) · local branch" : "\(repo) \(host == "GitLab" ? "!" : "#")\(number)"
    }

    static func pullRequest(_ p: PullRequest) -> String { pullRequest(repo: p.repo, number: p.number, host: p.host) }

    /// "#12", "!12" or "local branch": a pull request's name under its repository, where that is said already.
    static func pullNumber(_ number: Int, host: String) -> String {
        number == 0 ? "local branch" : "\(host == "GitLab" ? "!" : "#")\(number)"
    }

    /// Where a pull request's name is among a line of facts ("acme/web #12", "acme/web · local branch", "#12"), for its
    /// small "↗" to the code host to stay right beside it; the last fact when no name is among them.
    static func nameAt(_ facts: [String]) -> Int {
        facts.firstIndex { $0.wholeMatch(of: pullName) != nil } ?? facts.count - 1
    }

    nonisolated(unsafe) private static let pullName = /(\S+ )?[#!]\d+|(\S+ · )?local branch/
}

extension Snapshot {
    func person(_ id: String) -> String {
        people.first { $0.id == id }?.name ?? id
    }

    /// "Mira Okafor approved, Tomas Lind has not answered"
    func reviewers(_ p: PullRequest) -> String {
        p.reviewers.map { person($0.person) + " " + (Names.verdicts[$0.verdict] ?? $0.verdict) }.joined(separator: ", ")
    }
}

/// Whose turn it is, as a mark and a word.
struct Turn: Equatable, Sendable {
    var kind: String
    var glyph: String
    var word: String

    private static let all = [
        "mine": ("●", "Your turn"), "assistant": ("◐", "Assistant"), "colleagues": ("○", "Colleagues"), "decision": ("◇", "Decision"),
        "problem": ("▲", "Problem"), "not_started": ("·", "Not started"), "idle": ("–", "Idle"), "done": ("✓", "Done"),
    ]
    /// What is broken or waits for the owner comes first, what nobody has to touch last.
    static let order = ["problem", "mine", "decision", "assistant", "colleagues", "not_started", "idle", "done"]

    init(_ kind: String) {
        let known = Self.all[kind] != nil ? kind : "idle"
        self.kind = known
        (glyph, word) = Self.all[known] ?? ("–", "Idle")
    }

    /// "Waiting for Tomas Lind · 2 days": what stands after the word, or nothing when the word says it all.
    static func line(_ view: TurnView, now: Date) -> String {
        (view.text == Turn(view.turn).word ? "" : view.text) + (view.since.isEmpty ? "" : " · " + Words.span(view.since, now: now))
    }
}
