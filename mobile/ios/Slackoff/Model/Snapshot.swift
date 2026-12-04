// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the server says at one moment: the facts, and what its rules made of
// them. Only what the app shows is read. A field that is missing, null or of
// another shape is taken as empty, so a newer server never breaks the app.

import Foundation

struct Snapshot: Decodable, Equatable, Sendable {
    var fetchedAt = ""
    var people: [Person] = []
    var tasks: [WorkTask] = []
    var pullRequests: [PullRequest] = []
    var reviewerThreads: [ReviewerThread] = []
    var questions: [Question] = []
    var outgoingMessages: [OutgoingMessage] = []
    var reviewRequests: [ReviewRequest] = []
    var chat = Chat()
    var settings = Settings()
    var capabilities: [Capability] = []
    var derived = Derived()
    var app = AppInfo()
    /// The names of the stages a task goes through, first to last.
    var stages: [String] = []
    var projects: [Project] = []

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        fetchedAt = c.read("fetchedAt", or: "")
        people = c.read("people", or: [])
        tasks = c.read("tasks", or: [])
        pullRequests = c.read("pullRequests", or: [])
        reviewerThreads = c.read("reviewerThreads", or: [])
        questions = c.read("questions", or: [])
        outgoingMessages = c.read("outgoingMessages", or: [])
        reviewRequests = c.read("reviewRequests", or: [])
        chat = c.read("chat", or: Chat())
        settings = c.read("settings", or: Settings())
        capabilities = c.read("capabilities", or: [])
        derived = c.read("derived", or: Derived())
        app = c.read("app", or: AppInfo())
        stages = c.read("stages", or: [])
        projects = c.read("projects", or: [])
    }

    /// The invented data of the demo, not the owner's own.
    var isDemo: Bool { app.mode == "demo" }
    /// The owner's own data: only what the app really read is shown.
    var isOwn: Bool { app.mode == "real" }

    /// Whether a part of the app has what it needs: always in the demo, by what is connected otherwise.
    func can(_ id: String) -> Bool {
        !isOwn || capabilities.contains { $0.id == id && $0.state == "ready" }
    }
}

/// One thing the app can do with the owner's own data, and whether it has what it needs.
struct Capability: Decodable, Equatable, Sendable {
    var id = ""
    var state = "" // needs, later, ready

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        state = c.read("state", or: "")
    }
}

struct AppInfo: Decodable, Equatable, Sendable {
    var name = "Slackoff"
    var version = ""
    var mode = ""

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        name = c.read("name", or: "Slackoff")
        version = c.read("version", or: "")
        mode = c.read("mode", or: "")
    }
}

struct Settings: Decodable, Equatable, Sendable {
    var theme = "system"

    init() {}

    init(from decoder: Decoder) throws {
        theme = try decoder.container(keyedBy: Field.self).read("theme", or: "system")
    }
}

struct Person: Decodable, Equatable, Sendable {
    var id = ""
    var name = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        name = c.read("name", or: "")
    }
}

struct Project: Decodable, Equatable, Sendable {
    var id = ""
    var name = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        name = c.read("name", or: "")
    }
}

/// A task of the owner's work ("Task" alone is taken by the language).
struct WorkTask: Decodable, Equatable, Sendable {
    var key = ""
    var project = ""
    var parentTitle = ""
    var title = ""
    var summary = ""
    var started = false
    var closed = false
    /// Which of the snapshot's stages the task has reached, and when it reached each; empty for a stage not reached.
    var stage = 0
    var stageDates: [String] = []
    var plan = ""
    var tests = "" // passed, failed, pending, or empty
    var notes: [String] = []
    var steps: [Step] = []
    var decisions: [String] = []
    var openItems: [OpenItem] = []
    /// What the assistant does on this task right now, if anything.
    var now: Activity?
    /// Where the task is in a tracker; empty for a task written in the app.
    var link = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        key = c.read("key", or: "")
        project = c.read("project", or: "")
        parentTitle = c.read("parentTitle", or: "")
        title = c.read("title", or: "")
        summary = c.read("summary", or: "")
        started = c.read("started", or: false)
        closed = c.read("closed", or: false)
        stage = c.read("stage", or: 0)
        stageDates = c.read("stageDates", or: [String?]()).map { $0 ?? "" }
        plan = c.read("plan", or: "")
        let checks = c.read("checks", or: Checks())
        tests = checks.tests
        notes = checks.notes
        steps = c.read("steps", or: [])
        decisions = c.read("decisions", or: [])
        openItems = c.read("openItems", or: [])
        now = try? c.decodeIfPresent(Activity.self, forKey: Field("assistantNow"))
        link = c.read("link", or: "")
    }

    private struct Checks: Decodable {
        var tests = ""
        var notes: [String] = []

        init() {}

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            tests = c.read("tests", or: "")
            notes = c.read("notes", or: [])
        }
    }
}

/// One thing the assistant did on a task. `state` is working, done, waiting or failed.
struct Step: Decodable, Equatable, Sendable {
    var text = ""
    var state = ""
    var time = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        text = c.read("text", or: "")
        state = c.read("state", or: "")
        time = c.read("time", or: "")
    }
}

/// Something open on a task. `kind` is blocker or question.
struct OpenItem: Decodable, Equatable, Sendable {
    var kind = ""
    var text = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        kind = c.read("kind", or: "")
        text = c.read("text", or: "")
    }
}

struct Activity: Decodable, Equatable, Sendable {
    var text = ""
    var since = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        text = c.read("text", or: "")
        since = c.read("since", or: "")
    }
}

struct PullRequest: Decodable, Equatable, Sendable {
    var id = ""
    var task = ""
    var number = 0 // 0 for a local branch
    var title = ""
    var repo = ""
    var state = ""
    var host = ""
    var checks: [Check] = []
    var reviewers: [Reviewer] = []

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        task = c.read("task", or: "")
        number = c.read("number", or: 0)
        title = c.read("title", or: "")
        repo = c.read("repo", or: "")
        state = c.read("state", or: "")
        host = c.read("host", or: "")
        checks = c.read("ci", or: CI()).checks
        reviewers = c.read("reviewers", or: [])
    }

    private struct CI: Decodable {
        var checks: [Check] = []

        init() {}

        init(from decoder: Decoder) throws {
            checks = try decoder.container(keyedBy: Field.self).read("checks", or: [])
        }
    }
}

struct Check: Decodable, Equatable, Sendable {
    var name = ""
    var state = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        name = c.read("name", or: "")
        state = c.read("state", or: "")
    }
}

struct Reviewer: Decodable, Equatable, Sendable {
    var person = ""
    var verdict = "" // silent, approved, changes, commented

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        person = c.read("person", or: "")
        verdict = c.read("verdict", or: "")
    }
}

struct ReviewerThread: Decodable, Equatable, Sendable {
    var id = ""
    var pr = ""
    var person = ""
    var text = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        pr = c.read("pr", or: "")
        person = c.read("person", or: "")
        text = c.read("text", or: "")
    }
}

struct Question: Decodable, Equatable, Sendable {
    var id = ""
    var task = ""
    var text = ""
    var recommendation = ""
    var reasoning = ""
    var asked = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        task = c.read("task", or: "")
        text = c.read("text", or: "")
        recommendation = c.read("recommendation", or: "")
        reasoning = c.read("reasoning", or: "")
        asked = c.read("asked", or: "")
    }
}

struct OutgoingMessage: Decodable, Equatable, Sendable {
    var id = ""
    var task = ""
    var person = ""
    var channel = ""
    var text = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        task = c.read("task", or: "")
        person = c.read("person", or: "")
        channel = c.read("channel", or: "")
        text = c.read("text", or: "")
    }
}

struct ReviewRequest: Decodable, Equatable, Sendable {
    var id = ""
    var repo = ""
    var number = 0
    var author = ""
    var title = ""
    var explanation = ""
    var time = ""
    var host = ""
    /// The owner has said approve or changes.
    var judged = false

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        judged = (try? c.decodeIfPresent(Empty.self, forKey: Field("verdict"))) != nil
        id = c.read("id", or: "")
        repo = c.read("repo", or: "")
        number = c.read("number", or: 0)
        author = c.read("author", or: "")
        title = c.read("title", or: "")
        explanation = c.read("explanation", or: "")
        time = c.read("time", or: "")
        host = c.read("host", or: "")
    }
}

struct Chat: Decodable, Equatable, Sendable {
    var lookedAt = ""
    var looking = false
    var error = ""
    var items: [ChatItem] = []

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        lookedAt = c.read("lookedAt", or: "")
        looking = c.read("looking", or: false)
        error = c.read("error", or: "")
        items = c.read("items", or: [])
    }
}

struct ChatItem: Decodable, Equatable, Sendable {
    var id = ""
    var kind = "" // wants_reply, answered_me, wants_work
    var who = ""
    var place = "" // "where" in the server's words
    var time = ""
    var text = ""
    var quote = ""
    var reply = ""
    var reaction = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        kind = c.read("kind", or: "")
        who = c.read("who", or: "")
        place = c.read("where", or: "")
        time = c.read("time", or: "")
        text = c.read("text", or: "")
        quote = c.read("quote", or: "")
        reply = c.read("reply", or: "")
        reaction = c.read("reaction", or: "")
    }
}

/// What the server's rules made of the facts.
struct Derived: Decodable, Equatable, Sendable {
    var home = HomeLists()
    var live = Live()
    var prs: [String: TurnView] = [:]
    var tasks: [String: TurnView] = [:]

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        home = c.read("home", or: HomeLists())
        live = c.read("live", or: Live())
        prs = c.read("prs", or: [:])
        tasks = c.read("tasks", or: [:])
    }
}

/// Everything that waits for the owner, by id, in the server's order.
struct HomeLists: Decodable, Equatable, Sendable {
    var chat: [String] = []
    var work: [String] = []
    var reviews: [String] = []
    var questions: [String] = []
    var approvals: [String] = []
    var messages: [String] = []
    var replies: [String] = []
    var merges: [String] = []
    var problems: [String] = []
    var plans: [String] = []

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        chat = c.read("chat", or: [])
        work = c.read("work", or: [])
        reviews = c.read("reviews", or: [])
        questions = c.read("questions", or: [])
        approvals = c.read("approvals", or: [])
        messages = c.read("messages", or: [])
        replies = c.read("replies", or: [])
        merges = c.read("merges", or: [])
        problems = c.read("problems", or: [])
        plans = c.read("plans", or: [])
    }
}

/// The one line about the assistant.
struct Live: Decodable, Equatable, Sendable {
    var state = "free" // paused, free, working
    var text = ""
    var since = ""
    var count = 0

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        state = c.read("state", or: "free")
        text = c.read("text", or: "")
        since = c.read("since", or: "")
        count = c.read("count", or: 0)
    }
}

/// What the rules say about a task or a pull request: whose turn it is, and why.
struct TurnView: Decodable, Equatable, Sendable {
    var turn = ""
    var text = ""
    /// Since when it has been this way; empty when that says nothing.
    var since = ""
    /// What there is for the owner to do, each in a sentence.
    var actions: [String] = []
    var problem = ""
    /// The assistant is at work on it right now.
    var running = false

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        turn = c.read("turn", or: "")
        text = c.read("text", or: "")
        since = c.read("since", or: "")
        actions = c.read("actions", or: [Todo]()).map(\.text)
        problem = c.read("problem", or: "")
        running = c.read("running", or: false)
    }

    private struct Todo: Decodable {
        var text = ""

        init(from decoder: Decoder) throws {
            text = try decoder.container(keyedBy: Field.self).read("text", or: "")
        }
    }
}

/// Something that is there, whatever it holds.
struct Empty: Decodable {}

/// A field by its name, so that each type reads its fields without a list of its own.
struct Field: CodingKey {
    var stringValue: String
    var intValue: Int? { nil }

    init(_ name: String) { stringValue = name }
    init(stringValue: String) { self.stringValue = stringValue }
    init?(intValue: Int) { nil }
}

extension KeyedDecodingContainer where K == Field {
    /// The value under a name, or the fallback when it is missing, null or of another shape.
    func read<T: Decodable>(_ name: String, or fallback: T) -> T {
        (try? decodeIfPresent(T.self, forKey: Field(name))) ?? fallback
    }
}
