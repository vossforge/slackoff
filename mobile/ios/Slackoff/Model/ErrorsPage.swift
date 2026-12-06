// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The errors of the week in the words of the browser client: each error
// once, how often and when it was last raised, whether anybody reacted, and
// the owner's own mark on it.

import Foundation

struct ErrorsPage: Equatable, Sendable {
    /// When the alerts were read, or why they could not be.
    var note = ""
    /// The reading failed: the note is a warning.
    var failed = false
    var nothing: String?
    /// The ways to narrow the list, each with how many errors it holds.
    var filters: [Filter] = []
    var rows: [ErrorRow] = []
    var noFit: String?

    struct Filter: Equatable, Identifiable, Sendable {
        var id: String
        var label: String
    }

    static let filterNames = [("open", "All"), ("new", "Nobody reacted"), ("reacted", "Taken"), ("mine", "With my mark"), ("hidden", "Hidden")]
    private static let marks = [("on_it", "On it", "I am on it"), ("checked", "Checked", "Checked"), ("fine", "Hide", "Fine, hide")]
    private static let states = ["new": "Nobody reacted", "reacted": "Taken", "hidden": "Hidden"]

    init() {}

    init(_ s: Snapshot, filter: String = "open", words: String = "", now: Date) {
        let e = s.errors
        failed = !e.error.isEmpty
        note = (failed ? "The alert channel could not be read: " + e.error : e.readAt.isEmpty ? "" : "Alerts of the last 7 days, read " + Words.ago(e.readAt, now: now))
            + (e.partial ? " Only the newest alerts are shown." : "") + (s.reading.alerts ? Reading.mark : "")
        guard !e.groups.isEmpty else {
            nothing = "No errors this week."
            return
        }
        func state(_ g: Errors.Group) -> String { g.mark == "fine" ? "hidden" : !g.mark.isEmpty ? "mine" : g.reacted ? "reacted" : "new" }
        func fits(_ g: Errors.Group, _ f: String) -> Bool { f == "open" ? state(g) != "hidden" : state(g) == f }
        func latest(_ g: Errors.Group) -> Date { g.alerts.compactMap { Words.date($0.time) }.max() ?? .distantPast }
        filters = Self.filterNames.map { id, label in Filter(id: id, label: "\(label) \(e.groups.filter { fits($0, id) }.count)") }
        let asked = words.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        rows = e.groups.filter { fits($0, filter) && (asked.isEmpty || ($0.title + " " + $0.text).lowercased().contains(asked)) }
            .enumerated().sorted { a, b in // what nobody reacted to comes first, then the newest
                if a.element.reacted != b.element.reacted { return !a.element.reacted }
                let (x, y) = (latest(a.element), latest(b.element))
                return x == y ? a.offset < b.offset : x > y
            }
            .map(\.element).map { g in
                let kind = state(g)
                let last = g.alerts.map(\.time).max { (Words.date($0) ?? .distantPast) < (Words.date($1) ?? .distantPast) } ?? ""
                return ErrorRow(
                    id: g.id, title: g.title, text: g.text, times: "\(g.alerts.count)×", last: Words.ago(last, now: now),
                    state: kind == "mine" ? Self.marks.first { $0.0 == g.mark }?.2 ?? g.mark : kind == "reacted" && !g.taken.isEmpty ? g.taken : Self.states[kind] ?? "", kind: kind,
                    logs: Self.secure(g.logs), alert: Self.secure(g.alerts.first?.link ?? ""),
                    // one press sets a mark, pressing the same one again takes it off
                    marks: kind == "hidden" ? [] : Self.marks.map { mark, label, _ in
                        ErrorRow.Mark(label: label, on: g.mark == mark, action: Action(type: "error.mark", id: g.id, mark: g.mark == mark ? "" : mark))
                    },
                    again: kind == "hidden" ? Action(type: "error.mark", id: g.id, mark: "") : nil,
                    more: Self.details(g))
            }
        if rows.isEmpty { noFit = "Nothing fits this filter." }
    }

    /// What the source told of one error, behind the row's fold: the row itself stays one line.
    static func details(_ g: Errors.Group) -> ErrorRow.Details {
        let from = g.source.isEmpty ? "the source" : g.source
        var more = ErrorRow.Details()
        if g.days.count > 1 { more.days = g.days.map { "\($0.day) ×\($0.count)" }.joined(separator: " · ") }
        if let d = g.detail {
            // the message is shown once: not again in a box when it is the line itself
            let line = { (t: String) in t.trimmingCharacters(in: .whitespacesAndNewlines) }
            more.message = line(d.message) == line(g.text) ? "" : d.message
            more.stack = d.stack
            more.facts = [("Where", d.place), ("Service", d.service), ("Environment", d.environment),
                          ("First seen", utc(d.firstSeen)), ("Last seen", utc(d.lastSeen)), ("Count", d.count > 0 ? String(d.count) : "")]
                .filter { !$0.1.isEmpty }.map { ErrorRow.Fact(label: $0.0, value: $0.1) }
        } else {
            more.none = "No details from " + from
        }
        if let link = secure(g.alerts.first?.link ?? "") { more.source = ErrorRow.Way(label: "Open in " + from, link: link) }
        return more
    }

    /// "2026-12-04 09:00 UTC", as the browser client writes a time of the source.
    static func utc(_ time: String) -> String {
        guard let date = Words.date(time) else { return "" }
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = TimeZone(identifier: "UTC")
        f.dateFormat = "yyyy-MM-dd HH:mm"
        return f.string(from: date) + " UTC"
    }

    /// Only a secure address is ever opened.
    private static func secure(_ link: String) -> String? { link.hasPrefix("https://") ? link : nil }
}

struct ErrorRow: Equatable, Identifiable, Sendable {
    var id: String
    var title: String
    /// The line of the log the alert was raised for.
    var text: String
    /// "3×"
    var times: String
    /// "3 hours ago": when it was last raised.
    var last: String
    /// "Nobody reacted", who took it ("Anna replied", or "Taken"), "Hidden", or the owner's own mark in words.
    var state: String
    var kind: String // new, reacted, mine, hidden
    var logs: String?
    var alert: String?
    var marks: [Mark]
    /// "Show again", for an error the owner hid.
    var again: Action?
    /// What the source gave of the error, shown when the row is opened.
    var more = Details()

    struct Details: Equatable, Sendable {
        /// "2026-12-05 ×2 · 2026-12-04 ×1", when the error came on more than one day.
        var days: String?
        var message = ""
        var stack = ""
        /// Where, service, environment, first and last seen, count: those the source gave.
        var facts: [Fact] = []
        /// "No details from #alerts", when the source gave nothing more than the title.
        var none: String?
        /// "Open in #alerts": the error where it was raised.
        var source: Way?
    }

    struct Fact: Equatable, Sendable {
        var label: String
        var value: String
    }

    struct Way: Equatable, Sendable {
        var label: String
        var link: String
    }

    struct Mark: Equatable, Identifiable, Sendable {
        var label: String
        var on: Bool
        var action: Action
        var id: String { label }
    }
}

extension Snapshot {
    /// "3 errors nobody took": the way from Home to the errors, when some have no reaction and no mark of the owner's.
    var errorsLead: Lead? {
        let n = errors.groups.filter { !$0.reacted && $0.mark.isEmpty }.count
        return n == 0 ? nil : Lead(label: "\(n) \(Words.plural(n, "error", "errors")) nobody took", to: .errors)
    }
}
