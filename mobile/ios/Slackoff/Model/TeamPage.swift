// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view in the words of the browser client (team.js): one row
// per person with what they work on, what they finished and what is stuck.
// Facts only: no scores and no ranking. It is off unless turned on; off,
// nothing of it is shown or read. The page sends nothing but its settings.

import Foundation

/// The team lead's view as the server keeps it in the settings.
struct TeamSettings: Decodable, Equatable, Sendable {
    var on = false
    /// The logins the view is narrowed to; none is everybody.
    var people: [String] = []
    /// After how many days something is stuck; 0 is the usual 3.
    var stuckDays = 0

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        on = c.read("on", or: false)
        people = c.read("people", or: [])
        stuckDays = c.read("stuckDays", or: 0)
    }
}

/// What `api/team` answers: one row per person, facts only.
struct Team: Decodable, Equatable, Sendable {
    var readAt = ""
    var stuckDays = 3
    /// Where it was read, such as GitHub or YouTrack.
    var from: [String] = []
    /// What could not be read, a sentence each.
    var problems: [String] = []
    var people: [Person] = []
    /// Every login found, for narrowing the view.
    var everyone: [String] = []

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        readAt = c.read("readAt", or: "")
        stuckDays = c.read("stuckDays", or: 3)
        from = c.read("from", or: [])
        problems = c.read("problems", or: [])
        people = c.read("people", or: [])
        everyone = c.read("everyone", or: [])
    }

    struct Person: Decodable, Equatable, Sendable {
        var login = ""
        var name = ""
        /// Open pull requests and tasks in progress.
        var now: [Item] = []
        var merged7 = 0
        var merged30 = 0
        var closed7 = 0
        var closed30 = 0
        /// What waits longer than it should, each with the reason.
        var stuck: [Item] = []

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            login = c.read("login", or: "")
            name = c.read("name", or: "")
            now = c.read("now", or: [])
            merged7 = c.read("merged7", or: 0)
            merged30 = c.read("merged30", or: 0)
            closed7 = c.read("closed7", or: 0)
            closed30 = c.read("closed30", or: 0)
            stuck = c.read("stuck", or: [])
        }
    }

    /// One pull request, task or review request.
    struct Item: Decodable, Equatable, Sendable {
        var kind = "" // pull, task, review
        var title = ""
        var ref = ""
        var link = ""
        var since = ""
        var why = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            kind = c.read("kind", or: "")
            title = c.read("title", or: "")
            ref = c.read("ref", or: "")
            link = c.read("link", or: "")
            since = c.read("since", or: "")
            why = c.read("why", or: "")
        }
    }
}

/// The team view as far as it was read.
enum TeamRead: Equatable, Sendable {
    case read(Team)
    /// It could not be read, and why in the server's words.
    case failed(String)
}

struct TeamPage: Equatable, Sendable {
    static let title = "Team"
    /// "Reading…" until the first answer.
    var reading = false
    var failed: String?
    /// "From GitHub · read 5 min ago · merged and closed: 7 / 30 days · stuck after 3 days"
    var top = ""
    /// "2 not read", and what could not be read.
    var notRead: String?
    var problems: [String] = []
    var rows: [Row] = []
    var empty: String?
    /// "Shown: everyone" or "Shown: 2 of 5"; nil when nobody was found.
    var shown: String?
    var picks: [Pick] = []
    /// "Show everyone", when the view is narrowed.
    var everyone: Action?

    struct Row: Equatable, Identifiable, Sendable {
        var id: String // the login
        var name: String
        /// The login beside the name, when there is a name.
        var login: String?
        /// "Merged 2 / 3 · Closed 1 / 2"
        var facts: String
        /// "2 in work", or "Nothing in work".
        var work: String
        var now: [Line]
        /// "1 stuck"; nil when nothing is.
        var stuckTitle: String?
        var stuck: [Line]
    }

    struct Line: Equatable, Identifiable, Sendable {
        /// PR, Task or Review.
        var kind: String
        var ref: String
        /// Only a secure address is opened.
        var link: String?
        var title: String
        var why: String
        var id: String { kind + ref + why }
    }

    struct Pick: Equatable, Identifiable, Sendable {
        var login: String
        var on: Bool
        /// The view narrowed with this login, or without it.
        var action: Action
        var id: String { login }
    }

    static let kinds = ["pull": "PR", "task": "Task", "review": "Review"]
    static let showEveryone = "Show everyone"
    static let off = "The team view is off."

    // the words of the setting on the System page
    static let settingTitle = "Team view"
    static let settingText = "For a team lead: what each person works on and what is stuck. Read-only."
    static let stuckTitle = "Stuck after"
    static let open = "Open the team view"
    static let stuckChoices = [SettingsPage.Choice(value: "1", name: "1 day"), SettingsPage.Choice(value: "2", name: "2 days"), SettingsPage.Choice(value: "3", name: "3 days"),
                               SettingsPage.Choice(value: "5", name: "5 days"), SettingsPage.Choice(value: "7", name: "a week"), SettingsPage.Choice(value: "14", name: "2 weeks")]

    init() {}

    init(_ read: TeamRead?, settings: TeamSettings, now: Date) {
        guard let read else {
            reading = true
            return
        }
        guard case .read(let t) = read else {
            if case .failed(let why) = read { failed = "The team view could not be read. " + why }
            return
        }
        top = (t.from.isEmpty ? "" : "From " + t.from.joined(separator: ", ") + " · ") + "read " + Words.ago(t.readAt, now: now)
            + " · merged and closed: 7 / 30 days · stuck after \(t.stuckDays) \(Words.plural(t.stuckDays, "day", "days"))"
        if !t.problems.isEmpty {
            notRead = "\(t.problems.count) not read"
            problems = t.problems
        }
        rows = Self.sorted(t.people).map { p in
            Row(id: p.login, name: p.name.isEmpty ? p.login : p.name, login: p.name.isEmpty ? nil : p.login,
                facts: "Merged \(p.merged7) / \(p.merged30) · Closed \(p.closed7) / \(p.closed30)",
                work: p.now.isEmpty ? "Nothing in work" : "\(p.now.count) in work", now: p.now.map(Self.line),
                stuckTitle: p.stuck.isEmpty ? nil : "\(p.stuck.count) stuck", stuck: p.stuck.map(Self.line))
        }
        if rows.isEmpty {
            empty = t.everyone.isEmpty ? "Nobody found yet. Pick the repositories and projects you work on in Settings." : "Nobody chosen has anything open or done."
        }
        let chosen = settings.people
        var all: [String] = []
        for login in t.everyone + chosen where !all.contains(login) { all.append(login) }
        guard !all.isEmpty else { return }
        shown = Self.shownLabel(chosen: chosen.count, of: all.count)
        picks = all.map { login in
            let on = chosen.contains(login)
            return Pick(login: login, on: on, action: Self.people(on ? chosen.filter { $0 != login } : chosen + [login]))
        }
        if !chosen.isEmpty { everyone = Self.people([]) }
    }

    /// "Shown: everyone", or "Shown: 2 of 5" when the view is narrowed.
    static func shownLabel(chosen: Int, of all: Int) -> String {
        chosen == 0 ? "Shown: everyone" : "Shown: \(chosen) of \(all)"
    }

    /// By name, or by login where there is no name; no ranking.
    static func sorted(_ people: [Team.Person]) -> [Team.Person] {
        people.sorted { a, b in
            let (x, y) = (a.name.isEmpty ? a.login : a.name, b.name.isEmpty ? b.login : b.name)
            let order = x.localizedCaseInsensitiveCompare(y)
            return order == .orderedSame ? a.login < b.login : order == .orderedAscending
        }
    }

    private static func line(_ i: Team.Item) -> Line {
        Line(kind: kinds[i.kind] ?? "", ref: i.ref, link: i.link.hasPrefix("https://") ? i.link : nil, title: i.title, why: i.why)
    }

    // what the controls send: only settings
    static func people(_ logins: [String]) -> Action { SettingsPage.update(.init(teamPeople: logins)) }
    static func turn(on: Bool) -> Action { SettingsPage.update(.init(teamOn: on)) }
    static func stuck(days: Int) -> Action { SettingsPage.update(.init(teamStuckDays: days)) }
    /// The days chosen now: 0 stands for the usual 3.
    static func stuckShown(_ s: TeamSettings) -> String { String(s.stuckDays == 0 ? 3 : s.stuckDays) }
}

extension Snapshot {
    /// The team view is on: it has its page in the bar.
    var teamOn: Bool { settings.team.on }
}
