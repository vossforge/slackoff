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
    /// The ones the owner closed from the app lately, with why.
    var closedPulls: [PullRequest] = []
    var reviewerThreads: [ReviewerThread] = []
    var questions: [Question] = []
    var outgoingMessages: [OutgoingMessage] = []
    var reviewRequests: [ReviewRequest] = []
    /// The reviews asked of the owner could not be read this time, in words; empty when they were.
    var askedMissing = ""
    var chat = Chat()
    var settings = Settings()
    var capabilities: [Capability] = []
    var derived = Derived()
    var app = AppInfo()
    /// The names of the stages a task goes through, first to last.
    var stages: [String] = []
    var projects: [Project] = []
    /// The projects the owner put away: shown nowhere but in the list they are brought back from.
    var hiddenProjects: [HiddenProject] = []
    /// What the owner wrote under lines of code: notes for the assistant, comments for colleagues.
    var lineNotes: [LineNote] = []
    var repositories: [Repository] = []
    /// What the assistant works on right now, and what it will take up next.
    var agents: [Agent] = []
    var queue: [Queued] = []
    var usage = Usage()
    var waitingAnswers: [WaitingAnswer] = []
    /// What the assistant did, newest first.
    var activity: [Finished] = []
    /// The alerts of the week, the same ones put together.
    var errors = Errors()
    /// The accounts the work runs on, and whether each is signed in.
    var accesses: [Access] = []
    var server = ServerState()
    var cleanup = Cleanup()
    /// What was set up for the owner's own data; empty with the test data.
    var setup = Setup()
    /// Whether the server sent a setup at all: it does with the owner's own data only.
    var hasSetup = false
    /// What the owner gave the assistant to know; nil where nothing can be kept.
    var knowledge: Knowledge?
    /// What the assistant learned from the owner's repositories; nil where the app knows none.
    var learned: Learned?
    /// The scenarios clicked through in the app, by task.
    var uiScenarios: [String: [Scenario]] = [:]
    /// Which blocks the server is reading again now; each fills by itself when its read lands.
    var reading = Reading()
    /// The tracker's address of each ticket a pull request is for that is no task (a task has its own link).
    var ticketLinks: [String: String] = [:]

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        fetchedAt = c.read("fetchedAt", or: "")
        people = c.read("people", or: [])
        tasks = c.read("tasks", or: [])
        pullRequests = c.read("pullRequests", or: [])
        closedPulls = c.read("closedPulls", or: [])
        reviewerThreads = c.read("reviewerThreads", or: [])
        questions = c.read("questions", or: [])
        outgoingMessages = c.read("outgoingMessages", or: [])
        reviewRequests = c.read("reviewRequests", or: [])
        askedMissing = c.read("codeHost", or: CodeHostRead()).asked
        chat = c.read("chat", or: Chat())
        settings = c.read("settings", or: Settings())
        capabilities = c.read("capabilities", or: [])
        derived = c.read("derived", or: Derived())
        app = c.read("app", or: AppInfo())
        stages = c.read("stages", or: [])
        projects = c.read("projects", or: [])
        hiddenProjects = c.read("hiddenProjects", or: [])
        lineNotes = c.read("lineNotes", or: [])
        repositories = c.read("repositories", or: [])
        agents = c.read("assistant", or: Assistant()).agents
        queue = c.read("queue", or: [])
        usage = c.read("usage", or: Usage())
        waitingAnswers = c.read("waitingAnswers", or: [])
        activity = c.read("activity", or: [])
        errors = c.read("errors", or: Errors())
        accesses = c.read("accesses", or: [])
        server = c.read("server", or: ServerState())
        cleanup = c.read("cleanup", or: Cleanup())
        setup = c.read("setup", or: Setup())
        hasSetup = c.contains(Field("setup")) && (try? c.decodeNil(forKey: Field("setup"))) == false
        knowledge = c.read("knowledge", or: nil)
        learned = c.read("learned", or: nil)
        uiScenarios = c.read("uiScenarios", or: [:])
        reading = c.read("reading", or: Reading())
        ticketLinks = c.read("ticketLinks", or: [:])
    }

    private struct Assistant: Decodable {
        var agents: [Agent] = []

        init() {}

        init(from decoder: Decoder) throws {
            agents = try decoder.container(keyedBy: Field.self).read("agents", or: [])
        }
    }

    /// The invented data of the demo, not the owner's own.
    var isDemo: Bool { app.mode == "demo" }
    /// The owner's own data: only what the app really read is shown.
    var isOwn: Bool { app.mode == "real" }
    /// Whether any block is being read again, the chat's own look included.
    var readingAny: Bool { chat.looking || reading.any }

    /// Whether a part of the app has what it needs: always in the demo, by what is connected otherwise.
    func can(_ id: String) -> Bool {
        !isOwn || capabilities.contains { $0.id == id && $0.state == "ready" }
    }
}

/// One thing the app can do with the owner's own data, and whether it has what it needs.
struct Capability: Decodable, Equatable, Sendable {
    var id = ""
    var state = "" // needs, later, ready, optional
    var name = ""
    /// What it needs, or what it does, in words.
    var text = ""
    /// Why, said only when asked.
    var detail = ""
    /// The part it waits for, when only that part's step is missing: "assistant".
    var waits = ""
    /// Where it is set up, as a link of the browser client.
    var link = ""
    /// An action that does the step in one press: "repos.get".
    var act = ""

    init(id: String, state: String, name: String = "", text: String = "", link: String = "", act: String = "") {
        (self.id, self.state, self.name, self.text, self.link, self.act) = (id, state, name, text, link, act)
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        state = c.read("state", or: "")
        name = c.read("name", or: "")
        text = c.read("text", or: "")
        detail = c.read("detail", or: "")
        waits = c.read("waits", or: "")
        link = c.read("link", or: "")
        act = c.read("act", or: "")
    }

    /// How it is shown: a part that needs only another part's step waits.
    var look: String { state == "needs" && !waits.isEmpty ? "waits" : state }
}

struct AppInfo: Decodable, Equatable, Sendable {
    var name = "Slackoff"
    var version = ""
    var mode = ""
    /// Whether the app's own code changed and how putting it in place went; with one's own data only.
    var apply: Applying?

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        name = c.read("name", or: "Slackoff")
        version = c.read("version", or: "")
        mode = c.read("mode", or: "")
        apply = c.read("apply", or: nil)
    }
}

/// The app's own code after a change: changed, applying, failed or rolledBack, and for a failure the step that failed.
struct Applying: Decodable, Equatable, Sendable {
    var state = ""
    /// build, vet or tests
    var step = ""

    init(state: String, step: String = "") {
        (self.state, self.step) = (state, step)
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        state = c.read("state", or: "")
        step = c.read("step", or: "")
    }
}

struct Settings: Decodable, Equatable, Sendable {
    var theme = "system"
    /// The projects the owner starred: "My projects".
    var favourites: [String] = []
    /// An order of tasks once set by hand; kept so older settings still read, but tasks now stand newest first.
    var taskOrder: [String] = []
    /// What runs on a schedule.
    var trackerSync = false
    var overnight = false
    var noCleanup = false
    /// How the assistant should talk to the owner, in the owner's own words.
    var answerStyle = ""
    /// The owner's own rules every agent gets with its work, like a CLAUDE.md of their own.
    var myRules = ""
    /// Where tasks come from: none, github or agent.
    var tracker = ""
    /// The place alerts are read from; empty when they are not read.
    var errorsFrom = ""
    /// The tracker in the owner's words, when it is another one; and its connector's name.
    var trackerAbout = ""
    var trackerConnector = ""
    /// Minutes between readings of the tracker; 0 is the usual 15, -1 only on refresh.
    var trackerEvery = 0
    /// The owner's own rules of which state is which stage, by tracker.
    var trackerStages: [String: [StageRule]] = [:]
    /// Where errors are read from.
    var alertSources: [AlertSource] = []
    /// When the night's work runs, as "HH:MM".
    var quietFrom = ""
    var quietTo = ""
    /// The team lead's view: off unless the owner turns it on.
    var team = TeamSettings()

    init() {}

    private struct Quiet: Decodable {
        var from = ""
        var to = ""

        init() {}

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            from = c.read("from", or: "")
            to = c.read("to", or: "")
        }
    }

    private struct Schedule: Decodable {
        var trackerSync = false
        var overnight = false
        var noCleanup = false

        init() {}

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            trackerSync = c.read("trackerSync", or: false)
            overnight = c.read("overnight", or: false)
            noCleanup = c.read("noCleanup", or: false)
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        theme = c.read("theme", or: "system")
        favourites = c.read("favourites", or: [])
        taskOrder = c.read("taskOrder", or: [])
        let schedule = c.read("schedule", or: Schedule())
        (trackerSync, overnight, noCleanup) = (schedule.trackerSync, schedule.overnight, schedule.noCleanup)
        answerStyle = c.read("answerStyle", or: "")
        myRules = c.read("myRules", or: "")
        tracker = c.read("tracker", or: "")
        errorsFrom = c.read("errorsFrom", or: "")
        trackerAbout = c.read("trackerAbout", or: "")
        trackerConnector = c.read("trackerConnector", or: "")
        trackerEvery = c.read("trackerEvery", or: 0)
        trackerStages = c.read("trackerStages", or: [:])
        alertSources = c.read("alertSources", or: [])
        let quiet = c.read("quietHours", or: Quiet())
        (quietFrom, quietTo) = (quiet.from, quiet.to)
        team = c.read("team", or: TeamSettings())
    }
}

/// The alerts of the last week as the server read them.
/// The blocks being read again: `code` the pull requests and reviews, `tracker`, `chat` and `alerts`.
/// What was read before is shown meanwhile, with a quiet "reading…" beside the block.
struct Reading: Decodable, Equatable, Sendable {
    var code = false
    var tracker = false
    var chat = false
    var alerts = false

    /// The quiet word beside a block whose new read has not landed yet.
    static let mark = " · reading…"

    var any: Bool { code || tracker || chat || alerts }

    init(code: Bool = false, tracker: Bool = false, chat: Bool = false, alerts: Bool = false) {
        (self.code, self.tracker, self.chat, self.alerts) = (code, tracker, chat, alerts)
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        code = c.read("code", or: false)
        tracker = c.read("tracker", or: false)
        chat = c.read("chat", or: false)
        alerts = c.read("alerts", or: false)
    }
}

struct Errors: Decodable, Equatable, Sendable {
    var readAt = ""
    /// Why the alerts could not be read, when they could not.
    var error = ""
    /// Only the newest alerts were read.
    var partial = false
    var groups: [Group] = []

    /// One error, however many times it was raised.
    struct Group: Decodable, Equatable, Sendable {
        var id = ""
        var title = ""
        var text = ""
        var logs = ""
        /// Somebody answered the alert where it was raised.
        var reacted = false
        /// The owner's own mark: on_it, checked, fine (hidden), or none.
        var mark = ""
        var alerts: [Alert] = []
        /// How many alerts came on each day, the newest day first.
        var days: [Day] = []
        /// Where the alerts were read ("#alerts", "Sentry (acme/backend)").
        var source = ""
        /// Who took the error and how, in words ("Anna replied", "Ivan · :eyes:", "You reacted"); empty when the source did not say.
        var taken = ""
        /// What the source said of the error; nil when it said nothing more than the title.
        var detail: Detail?
        /// How the owner's mark stands in the chat, when it is not there as a reaction: "here", only in the app; "left", taken off here, still in the chat.
        var markChat = ""
        /// The owner's own note, kept only in the app.
        var note = ""
        /// The owner's last reply in the thread of the alert.
        var reply = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            id = c.read("id", or: "")
            title = c.read("title", or: "")
            text = c.read("text", or: "")
            logs = c.read("logs", or: "")
            reacted = c.read("reacted", or: false)
            mark = c.read("mark", or: "")
            alerts = c.read("alerts", or: [])
            days = c.read("days", or: [])
            source = c.read("source", or: "")
            detail = c.read("detail", or: nil)
            taken = (c.read("reaction", or: nil) as Reaction?)?.text ?? ""
            markChat = c.read("markChat", or: "")
            note = c.read("note", or: "")
            reply = c.read("reply", or: "")
        }
    }

    /// Who took an error and how, as the server put it in words.
    struct Reaction: Decodable, Equatable, Sendable {
        var text = ""

        init(from decoder: Decoder) throws {
            text = try decoder.container(keyedBy: Field.self).read("text", or: "")
        }
    }

    /// How many alerts of one error came on one day.
    struct Day: Decodable, Equatable, Sendable {
        var day = "" // as 2026-03-01
        var count = 0

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            day = c.read("day", or: "")
            count = c.read("count", or: 0)
        }
    }

    /// What an alert source gave of an error, shown on a tap.
    struct Detail: Decodable, Equatable, Sendable {
        var message = ""
        var stack = ""
        /// file:line or a function
        var place = ""
        var service = ""
        var environment = ""
        var firstSeen = ""
        var lastSeen = ""
        /// As the source counted it; 0 when it did not.
        var count = 0

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            message = c.read("message", or: "")
            stack = c.read("stack", or: "")
            place = c.read("where", or: "")
            service = c.read("service", or: "")
            environment = c.read("environment", or: "")
            firstSeen = c.read("firstSeen", or: "")
            lastSeen = c.read("lastSeen", or: "")
            count = c.read("count", or: 0)
        }
    }

    struct Alert: Decodable, Equatable, Sendable {
        var time = ""
        var link = ""
        /// "C…/ts", the alert's message in the chat; empty when it came from elsewhere.
        var chat = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            time = c.read("time", or: "")
            link = c.read("link", or: "")
            chat = c.read("chat", or: "")
        }
    }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        readAt = c.read("readAt", or: "")
        error = c.read("error", or: "")
        partial = c.read("partial", or: false)
        groups = c.read("groups", or: [])
    }
}

/// An account the work runs on.
struct Access: Decodable, Equatable, Sendable {
    var id = ""
    var name = ""
    var status = "" // ok, expiring, expired
    var expires = ""
    var note = ""
    /// How the sign-in is renewed: in the app, on a page, or with a code on the computer.
    var signIn = ""
    /// Where a code host with an address of its own lives.
    var address = ""
    /// The account a code host is connected as.
    var account = ""
    /// What else a code host asks for besides its token: "address" for one with an address of its own.
    var asks = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        name = c.read("name", or: "")
        account = c.read("account", or: "")
        asks = c.read("asks", or: "")
        status = c.read("status", or: "")
        expires = c.read("expires", or: "")
        note = c.read("note", or: "")
        signIn = c.read("signIn", or: "")
        address = c.read("address", or: "")
    }
}

/// The computer the server runs on.
struct ServerState: Decodable, Equatable, Sendable {
    var freeDiskGb = 0
    /// Where the data comes from, in words.
    var source = ""
    var lastOvernight: Overnight?

    struct Overnight: Decodable, Equatable, Sendable {
        var time = ""
        var ok = false
        var text = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            time = c.read("time", or: "")
            ok = c.read("ok", or: false)
            text = c.read("text", or: "")
        }
    }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        freeDiskGb = c.read("freeDiskGb", or: 0)
        source = c.read("source", or: "")
        lastOvernight = c.read("lastOvernight", or: nil)
    }
}

/// Long conversations with the assistant made shorter.
struct Cleanup: Decodable, Equatable, Sendable {
    var lastRun = ""
    var compacted = 0
    var stillLong = 0
    var running = false

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        lastRun = c.read("lastRun", or: "")
        compacted = c.read("compacted", or: 0)
        stillLong = c.read("stillLong", or: 0)
        running = c.read("running", or: false)
    }
}

/// What was set up for the owner's own data.
struct Setup: Decodable, Equatable, Sendable {
    /// The agent the work runs on; empty until one is chosen.
    var engine = ""
    var engines: [Engine] = []
    /// Where the key of the saved sign-ins is kept: keychain or file.
    var keyPlace = ""
    var models: [ModelUse] = []
    /// What the assistant does on request by rules of its own.
    var skills: [Skill] = []
    /// The trackers tasks can be read from, and the kinds of sources of errors.
    var trackers: [TrackerKind] = []
    var alertKinds: [AlertKind] = []
    /// The repositories and the tracker's projects the owner chose to work on; the test data fills these too.
    var picks: Picks?
    /// What the chosen agent says of its connectors; nil before it was asked.
    var plugs: Plugs?
    /// The app runs in its container.
    var container = false
    /// No folder with the repositories is connected: tasks, conflict fixes and the study have nothing to work in.
    var reposMissing = false

    /// How the agent is signed in, and each connector it lists with its state.
    struct Plugs: Decodable, Equatable, Sendable {
        /// "claude.ai", "yes", "other", "none", or empty when the agent does not say.
        var signed = ""
        var checking = false
        /// The list could not be read.
        var problem = ""
        var list: [Plug] = []

        struct Plug: Decodable, Equatable, Sendable {
            var name = ""
            /// "connected", "sign-in", "failed", "off", or empty when the agent does not say.
            var state = ""

            init(from decoder: Decoder) throws {
                let c = try decoder.container(keyedBy: Field.self)
                name = c.read("name", or: "")
                state = c.read("state", or: "")
            }
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            signed = c.read("signed", or: "")
            checking = c.read("checking", or: false)
            problem = c.read("problem", or: "")
            list = c.read("list", or: [])
        }
    }

    struct Engine: Decodable, Equatable, Sendable {
        var id = ""
        var name = ""
        var installed = false
        var version = ""
        /// It answers and reviews when picked; it changes no files.
        var readsOnly = false
        /// "claude.ai", "other", "yes", "none", or empty while unknown.
        var signed = ""
        /// What keeps it from working, as its last run said; nil while all is fine.
        var plan: Plan?

        init(id: String, name: String, installed: Bool, signed: String = "", plan: Plan? = nil) {
            self.id = id
            self.name = name
            self.installed = installed
            self.signed = signed
            self.plan = plan
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            id = c.read("id", or: "")
            name = c.read("name", or: "")
            installed = c.read("installed", or: false)
            version = c.read("version", or: "")
            readsOnly = c.read("readsOnly", or: false)
            signed = c.read("signed", or: "")
            plan = c.read("plan", or: nil)
        }
    }

    /// What keeps an agent from working: `kind` is limit, plan, credit, key or signin; `until` when a limit resets, a server
    /// time, or empty; `link` the provider's usage or billing page, or empty.
    struct Plan: Decodable, Equatable, Sendable {
        var kind = ""
        var say = ""
        var until = ""
        var fix = ""
        var link = ""
        var label = ""

        init(kind: String, say: String, until: String = "", fix: String = "", link: String = "", label: String = "") {
            (self.kind, self.say, self.until, self.fix, self.link, self.label) = (kind, say, until, fix, link, label)
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            kind = c.read("kind", or: "")
            say = c.read("say", or: "")
            until = c.read("until", or: "")
            fix = c.read("fix", or: "")
            link = c.read("link", or: "")
            label = c.read("label", or: "")
        }
    }

    struct ModelUse: Decodable, Equatable, Sendable {
        var what = ""
        var model = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            what = c.read("what", or: "")
            model = c.read("model", or: "")
        }
    }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        engine = c.read("engine", or: "")
        engines = c.read("engines", or: [])
        keyPlace = c.read("keyPlace", or: "")
        models = c.read("models", or: [])
        skills = c.read("skills", or: [])
        trackers = c.read("trackers", or: [])
        alertKinds = c.read("alertKinds", or: [])
        picks = c.read("picks", or: nil)
        plugs = c.read("plugs", or: nil)
        container = c.read("container", or: false)
        reposMissing = c.read("reposMissing", or: false)
    }
}

/// What the picker shows: the repositories on the code host, and the projects of the chosen tracker.
struct Picks: Decodable, Equatable, Sendable {
    var repos: PickList?
    var projects: PickList?

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        repos = c.read("repos", or: nil)
        projects = c.read("projects", or: nil)
    }
}

/// One list to pick from: each item is worked on, among the others, or hidden; only those worked on are read.
struct PickList: Decodable, Equatable, Sendable {
    var what = "" // where the list comes from: GitHub, Linear
    var unit = "" // what it lists: repositories, teams, boards
    var items: [Item] = []
    var listed = false
    var loading = false
    var readAt = ""
    var problem = ""
    var why = ""
    var fix: [String] = []
    /// The few the owner's own activity points at, each with its reason; nothing is picked before a tap.
    var proposals: [Proposal] = []

    struct Item: Decodable, Equatable, Sendable {
        var id = ""
        var name = ""
        var owner = ""
        var state = "" // working, other, hidden
        var isPrivate = false
        var archived = false
        var gone = false

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            id = c.read("id", or: "")
            name = c.read("name", or: "")
            owner = c.read("owner", or: "")
            state = c.read("state", or: "")
            isPrivate = c.read("private", or: false)
            archived = c.read("archived", or: false)
            gone = c.read("gone", or: false)
        }
    }

    /// One to work on, and why in one line: "12 of your PRs in 30 days".
    struct Proposal: Decodable, Equatable, Sendable {
        var id = ""
        var name = ""
        var why = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            id = c.read("id", or: "")
            name = c.read("name", or: "")
            why = c.read("why", or: "")
        }
    }

    private struct Step: Decodable {
        var line = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            line = [c.read("text", or: ""), c.read("linkText", or: c.read("link", or: "")), c.read("after", or: "")]
                .filter { !$0.isEmpty }.joined(separator: " ")
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        what = c.read("what", or: "")
        unit = c.read("unit", or: "")
        items = c.read("items", or: [])
        listed = c.read("listed", or: false)
        loading = c.read("loading", or: false)
        readAt = c.read("readAt", or: "")
        problem = c.read("problem", or: "")
        why = c.read("why", or: "")
        fix = c.read("fix", or: [Step]()).map(\.line)
        proposals = c.read("proposals", or: [])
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

/// A project the owner put away.
struct HiddenProject: Decodable, Equatable, Sendable {
    var id = ""
    var name = ""

    init(id: String, name: String) {
        self.id = id
        self.name = name
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        name = c.read("name", or: "")
    }
}

struct Project: Decodable, Equatable, Sendable {
    var id = ""
    var name = ""
    /// What the project is about right now, in one line.
    var focus = ""
    var nextMeeting: Dated?
    var decisionsThisWeek: [Dated] = []
    /// What was written down about the project, to be read in the app.
    var notes: [Note] = []
    /// The overview the assistant wrote from the project's tasks; nil until there is one.
    var brief: Brief?
    /// What there is to read about the project and its open tasks, newest first, as the server gathers it.
    var documents: [Document] = []
    /// The assistant is writing its overview.
    var briefWriting = false
    /// Why the last overview asked for could not be written.
    var briefError = ""
    /// The owner's own note about the project, from the connected notes; nil when none matches.
    var own: OwnNote?

    /// The note the project goes with: the one found or chosen, and the ones to choose among when several match.
    struct OwnNote: Decodable, Equatable, Sendable {
        var path = ""
        var text = ""
        /// The owner chose it on the project page.
        var chosen = false
        var choices: [String] = []

        init(path: String = "", text: String = "", chosen: Bool = false, choices: [String] = []) {
            self.path = path
            self.text = text
            self.chosen = chosen
            self.choices = choices
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            path = c.read("path", or: "")
            text = c.read("text", or: "")
            chosen = c.read("chosen", or: false)
            choices = c.read("choices", or: [])
        }
    }

    /// Where it was found: "tracker", "document", or both.
    var from: [String] = []
    /// What a document of the owner's tells of it; nil when none does.
    var known: Known?

    /// A project as a document the owner gave the assistant tells of it.
    struct Known: Decodable, Equatable, Sendable {
        var name = ""
        var goal = ""
        var file = ""
        var tickets: [String] = []
        var people: [String] = []

        init(name: String = "", goal: String = "", file: String = "", tickets: [String] = [], people: [String] = []) {
            self.name = name
            self.goal = goal
            self.file = file
            self.tickets = tickets
            self.people = people
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            name = c.read("name", or: "")
            goal = c.read("goal", or: "")
            file = c.read("file", or: "")
            tickets = c.read("tickets", or: [])
            people = c.read("people", or: [])
        }
    }

    /// Something with a day: a meeting (`title`), a deadline (`what`), a decision (`text`, with where it was made and why).
    struct Dated: Decodable, Equatable, Sendable {
        var text = ""
        var time = ""
        var source = ""
        var reason = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            text = c.read("text", or: c.read("title", or: c.read("what", or: "")))
            time = c.read("time", or: c.read("date", or: ""))
            source = c.read("source", or: "")
            reason = c.read("reason", or: "")
        }
    }

    struct Note: Decodable, Equatable, Sendable {
        var id = ""
        var title = ""
        var updated = ""
        var task = ""
        /// The assistant is still writing it.
        var writing = false

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            id = c.read("id", or: "")
            title = c.read("title", or: "")
            updated = c.read("updated", or: "")
            task = c.read("task", or: "")
            writing = c.read("writing", or: false)
        }
    }

    struct Brief: Decodable, Equatable, Sendable {
        var generatedAt = ""
        var about = ""
        var ownerPart = ""
        var deadline: Dated?
        var needs: [Need] = []
        var blockers: [Blocker] = []
        var areas: [Area] = []
        var decisions: [Dated] = []
        var documents: [Document] = []

        /// Something the owner owes the project, and where it is done.
        struct Need: Decodable, Equatable, Sendable {
            var text = ""
            var who = ""
            var place = "" // "where": a page of the app, as the browser client names it

            init(from decoder: Decoder) throws {
                let c = try decoder.container(keyedBy: Field.self)
                text = c.read("text", or: "")
                who = c.read("who", or: "")
                place = c.read("where", or: "")
            }
        }

        /// Something somebody else owes the project.
        struct Blocker: Decodable, Equatable, Sendable {
            var text = ""
            var who = ""
            var since = ""
            var reminded = ""

            init(from decoder: Decoder) throws {
                let c = try decoder.container(keyedBy: Field.self)
                text = c.read("text", or: "")
                who = c.read("who", or: "")
                since = c.read("since", or: "")
                reminded = c.read("reminded", or: "")
            }
        }

        struct Area: Decodable, Equatable, Sendable {
            var name = ""
            var parts: [Part] = []

            struct Part: Decodable, Equatable, Sendable {
                var name = ""
                var what = ""
                var state = ""

                init(from decoder: Decoder) throws {
                    let c = try decoder.container(keyedBy: Field.self)
                    name = c.read("name", or: "")
                    what = c.read("what", or: "")
                    state = c.read("state", or: "")
                }
            }

            init(from decoder: Decoder) throws {
                let c = try decoder.container(keyedBy: Field.self)
                name = c.read("name", or: "")
                parts = c.read("parts", or: [])
            }
        }

        struct Document: Decodable, Equatable, Sendable {
            var label = ""
            var link = ""

            init(from decoder: Decoder) throws {
                let c = try decoder.container(keyedBy: Field.self)
                label = c.read("label", or: "")
                link = c.read("link", or: "")
            }
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            generatedAt = c.read("generatedAt", or: "")
            about = c.read("about", or: "")
            ownerPart = c.read("ownerPart", or: "")
            deadline = c.read("deadline", or: nil)
            needs = c.read("needs", or: [])
            blockers = c.read("blockers", or: [])
            areas = c.read("areas", or: [])
            decisions = c.read("decisions", or: [])
            documents = c.read("documents", or: [])
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        name = c.read("name", or: "")
        focus = c.read("focus", or: "")
        nextMeeting = c.read("nextMeeting", or: nil)
        briefWriting = c.read("briefWriting", or: false)
        briefError = c.read("briefError", or: "")
        own = c.read("own", or: nil)
        from = c.read("from", or: [])
        known = c.read("known", or: nil)
        decisionsThisWeek = c.read("decisionsThisWeek", or: [])
        notes = c.read("notes", or: [])
        brief = c.read("brief", or: nil)
        documents = c.read("documents", or: [])
    }
}

/// How far a project is: its tasks counted by where they stand, and how many wait for the owner.
struct Progress: Decodable, Equatable, Sendable {
    var done = 0
    var inReview = 0
    var inProgress = 0
    var notStarted = 0
    var mine = 0

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        done = c.read("done", or: 0)
        inReview = c.read("inReview", or: 0)
        inProgress = c.read("inProgress", or: 0)
        notStarted = c.read("notStarted", or: 0)
        mine = c.read("mine", or: 0)
    }
}

/// Somebody the owner asked something, or means to, and has no answer from yet.
struct WaitingAnswer: Decodable, Equatable, Sendable {
    var project = ""
    var task = ""
    var person = ""
    var about = ""
    var since = ""
    var sent = false
    var reminded = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        project = c.read("project", or: "")
        task = c.read("task", or: "")
        person = c.read("person", or: "")
        about = c.read("about", or: "")
        since = c.read("since", or: "")
        sent = c.read("sent", or: false)
        reminded = c.read("reminded", or: "")
    }
}

/// A task of the owner's work ("Task" alone is taken by the language).
struct WorkTask: Decodable, Equatable, Sendable {
    var key = ""
    var project = ""
    var parentTitle = ""
    var title = ""
    var summary = ""
    /// The task's state as the tracker names it, and whom the tracker says it is assigned to.
    var trackerState = ""
    var assignee = ""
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
    /// When the assistant was last asked to fix a conflict of this task's code; empty when it was not.
    var conflictAskedAt = ""
    /// Documents and threads the task goes back to.
    var artefacts: [Artefact] = []
    /// What there is to read about the task, newest first, as the server gathers it.
    var documents: [Document] = []
    /// What closing the task would remove from the computer; nil where a task cannot be closed from the app.
    var closing: Closing?
    /// The owner's notes that went with the assistant's work on it.
    var knowledgeNotes: [String] = []

    struct Artefact: Decodable, Equatable, Sendable {
        var kind = ""
        var label = ""
        var link = ""
        var date = ""
        var mentionedIn = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            kind = c.read("kind", or: "")
            label = c.read("label", or: "")
            link = c.read("link", or: "")
            date = c.read("date", or: "")
            mentionedIn = c.read("mentionedIn", or: "")
        }
    }

    struct Closing: Decodable, Equatable, Sendable {
        /// Nothing would be lost.
        var safe = false
        var text = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            safe = c.read("safe", or: false)
            text = c.read("text", or: "")
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        key = c.read("key", or: "")
        knowledgeNotes = c.read("knowledgeNotes", or: [])
        project = c.read("project", or: "")
        parentTitle = c.read("parentTitle", or: "")
        trackerState = c.read("trackerState", or: "")
        assignee = c.read("assignee", or: "")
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
        conflictAskedAt = c.read("conflictAskedAt", or: "")
        artefacts = c.read("artefacts", or: [])
        documents = c.read("documents", or: [])
        closing = c.read("closing", or: nil)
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

/// The assistant's merge of the fresh base into a pull request's branch, made in a folder of its own.
/// Nothing is pushed until the owner presses "Push the fix". The same of a task's pull request comes
/// from the task's own run, and is never ready there.
struct ConflictFix: Decodable, Equatable, Sendable {
    var asked = ""
    var running = false
    /// What assistant.stop takes to stop it, while it runs.
    var stop = ""
    /// The files whose conflicts it resolves, known once the merge stopped at them.
    var files: [String] = []
    /// "passed", "failed" or "none".
    var tests = ""
    var diff = ""
    /// Why there is no fix, in one sentence.
    var problem = ""
    /// The merge is committed and can be pushed.
    var ready = false
    /// Why the last push was refused, in one line.
    var pushNote = ""
    /// A task's assistant committed the merge, and it waits for its push.
    var committed = false
    /// When the fix was pushed, while the code host still says it conflicts.
    var pushed = ""

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        asked = c.read("asked", or: "")
        running = c.read("running", or: false)
        stop = c.read("stop", or: "")
        files = c.read("files", or: [])
        tests = c.read("tests", or: "")
        diff = c.read("diff", or: "")
        problem = c.read("problem", or: "")
        ready = c.read("ready", or: false)
        pushNote = c.read("pushNote", or: "")
        committed = c.read("committed", or: false)
        pushed = c.read("pushed", or: "")
    }
}

struct PullRequest: Decodable, Equatable, Sendable {
    var id = ""
    var task = ""
    /// The tracker key its branch or title names, when a task has it and does not hold the pull request: the two are one piece of work.
    var key = ""
    var number = 0 // 0 for a local branch
    var title = ""
    var repo = ""
    var state = ""
    var host = ""
    var checks: [Check] = []
    /// What the checks say taken together: ok, fail, running, none, unknown.
    var checksState = ""
    var reviewers: [Reviewer] = []
    /// What automation accounts approved or asked for: no person's review, shown apart and quietly.
    var bots: [Reviewer] = []
    var kind = "" // code, docs, qa
    var head = ""
    var base = ""
    var description = ""
    var updated = ""
    var conflict = false
    /// New commits of a published pull request that wait for the owner's yes: "ready" when they do.
    var unpublished = ""
    var approved = false
    var baseWarning = ""
    /// The owner's own pull request, not the assistant's.
    var yours = false
    /// The commit its changes were last read at; a new one means the changes are to be read again.
    var tip = ""
    /// For an approved branch with the owner's own data: the command that publishes it. The app pushes nothing itself.
    var publish = ""
    /// Its address on the code host; empty for a local branch.
    var link = ""
    /// What the branch's rules say about reviews: "required" when they want one it does not have yet,
    /// "none" when no rule wants one, empty when that is not known.
    var review = ""
    /// The assistant's fix of the merge conflict of a pull request no task holds; nil when none was asked.
    var fix: ConflictFix?
    /// Some checks failed, were cancelled or went stale: they can be run again on the code host.
    var checksAgain = false
    /// The code host was asked to run them again, and they have not started yet.
    var rerunning = false
    /// The assistant is running the tests and lint on its head.
    var testing = false
    /// The assistant's last report on its tests; nil when there is none.
    var tested: TestReport?
    /// Why the owner closed it from the app, and when; empty while it is open.
    var closeReason = ""
    var closedAt = ""
    /// The branch's commits as the local folder holds them, the ones not pushed yet first; empty without a local branch.
    var commits: [Commit] = []
    /// How many of them the code host does not have yet.
    var toPush = 0
    /// Its latest commits as the code host keeps them, newest first; historyCount is how many it has in all.
    var history: [Commit] = []
    var historyCount = 0
    /// What the latest reviewer who asked for changes asked; nil when nobody asks.
    var changesAsked: ChangesAsk?

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        task = c.read("task", or: "")
        key = c.read("key", or: "")
        changesAsked = c.read("changesAsked", or: nil)
        review = c.read("review", or: "")
        number = c.read("number", or: 0)
        title = c.read("title", or: "")
        repo = c.read("repo", or: "")
        state = c.read("state", or: "")
        host = c.read("host", or: "")
        let ci = c.read("ci", or: CI())
        checks = ci.checks
        checksState = ci.state
        checksAgain = ci.again
        rerunning = ci.rerunning
        testing = c.read("testing", or: false)
        tested = c.read("tested", or: nil)
        reviewers = c.read("reviewers", or: [])
        bots = c.read("bots", or: [])
        kind = c.read("kind", or: "")
        head = c.read("head", or: "")
        base = c.read("base", or: "")
        description = c.read("description", or: "")
        updated = c.read("updated", or: "")
        conflict = c.read("conflict", or: false)
        unpublished = c.read("unpublished", or: "")
        approved = c.read("approved", or: false)
        baseWarning = c.read("baseWarning", or: "")
        yours = c.read("yours", or: false)
        tip = c.read("tip", or: "")
        publish = c.read("publish", or: "")
        link = c.read("link", or: "")
        fix = c.read("fix", or: nil)
        closeReason = c.read("closeReason", or: "")
        closedAt = c.read("closedAt", or: "")
        commits = c.read("commits", or: [])
        toPush = c.read("toPush", or: 0)
        history = c.read("history", or: [])
        historyCount = c.read("historyCount", or: 0)
    }

    private struct CI: Decodable {
        var state = ""
        var checks: [Check] = []
        var again = false
        var rerunning = false

        init() {}

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            state = c.read("state", or: "")
            checks = c.read("checks", or: [])
            again = c.read("again", or: false)
            rerunning = c.read("rerunning", or: false)
        }
    }
}

/// What a reviewer asked to change, as the code host keeps it: the review's words and the conversations on the code that are not resolved.
struct ChangesAsk: Decodable, Equatable, Sendable {
    var person = ""
    var time = ""
    var summary = ""
    var link = ""
    var threads: [AskThread] = []

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        person = c.read("person", or: "")
        time = c.read("time", or: "")
        summary = c.read("summary", or: "")
        link = c.read("link", or: "")
        threads = (c.read("threads", or: []) as [AskThread]).filter { !$0.comments.isEmpty }
    }
}

/// One open conversation on the code: its place, the lines it is on (each with its mark), and what was said.
struct AskThread: Decodable, Equatable, Sendable {
    var id = ""
    var file = ""
    var line = 0
    var code = ""
    var comments: [AskComment] = []
    var link = ""

    /// "src/cart.go:12", or the file alone when the line is not known.
    var place: String { line > 0 && !file.isEmpty ? "\(file):\(line)" : file }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        file = c.read("file", or: "")
        line = c.read("line", or: 0)
        code = c.read("code", or: "")
        comments = c.read("comments", or: [])
        link = c.read("link", or: "")
    }
}

struct AskComment: Decodable, Equatable, Sendable {
    var person = ""
    var text = ""
    var time = ""
    var link = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        person = c.read("person", or: "")
        text = c.read("text", or: "")
        time = c.read("time", or: "")
        link = c.read("link", or: "")
    }
}

/// What the assistant found when it ran the tests and lint of a pull request's head.
struct TestReport: Decodable, Equatable, Sendable {
    var time = ""
    /// The commit it tested, short.
    var commit = ""
    /// Pass, or what fails and where, in the owner's language.
    var text = ""
    /// It could not test: the text says why.
    var problem = false

    init(time: String = "", commit: String = "", text: String = "", problem: Bool = false) {
        self.time = time
        self.commit = commit
        self.text = text
        self.problem = problem
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        time = c.read("time", or: "")
        commit = c.read("commit", or: "")
        text = c.read("text", or: "")
        problem = c.read("problem", or: false)
    }
}

/// One commit of a branch: its hash shortened, unpushed while only the local folder has it, link the commit on the code host.
struct Commit: Decodable, Equatable, Sendable {
    var hash = ""
    var title = ""
    var time = ""
    var unpushed = false
    var author = ""
    var link = ""

    init(hash: String = "", title: String = "", time: String = "", unpushed: Bool = false, author: String = "", link: String = "") {
        self.hash = hash
        self.title = title
        self.time = time
        self.unpushed = unpushed
        self.author = author
        self.link = link
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        hash = c.read("hash", or: "")
        title = c.read("title", or: "")
        time = c.read("time", or: "")
        unpushed = c.read("unpushed", or: false)
        author = c.read("author", or: "")
        let l: String = c.read("link", or: "")
        link = l.hasPrefix("https://") ? l : ""
    }
}

/// "12 commits": how many a pull request has, the folder's when it holds the branch, else the code host's; empty with none.
func commitCount(_ p: PullRequest) -> String {
    let n = p.commits.isEmpty ? max(p.historyCount, p.history.count) : p.commits.count
    return n == 0 ? "" : n == 1 ? "1 commit" : "\(n) commits"
}

/// "3 commits to push", or empty when nothing waits to be pushed.
func toPushLine(_ n: Int) -> String {
    n <= 0 ? "" : n == 1 ? "1 commit to push" : "\(n) commits to push"
}

struct Check: Decodable, Equatable, Sendable {
    var name = ""
    var state = ""
    /// Why it failed, in the code host's words.
    var detail = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        name = c.read("name", or: "")
        state = c.read("state", or: "")
        detail = c.read("detail", or: "")
    }
}

struct Repository: Decodable, Equatable, Sendable {
    var name = ""
    var defaultBranch = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        name = c.read("name", or: "")
        defaultBranch = c.read("defaultBranch", or: "")
    }
}

/// What the assistant has used: tokens since midnight, and how full each of the agent's limits is.
struct Usage: Decodable, Equatable, Sendable {
    var today = 0
    var limits: [Limit] = []

    struct Limit: Decodable, Equatable, Sendable {
        var name = ""
        var used = 0 // percent
        var resets = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            name = c.read("name", or: "")
            used = c.read("used", or: 0)
            resets = c.read("resets", or: "")
        }
    }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        today = c.read("today", or: 0)
        limits = c.read("limits", or: [])
    }
}

/// Something the assistant finished, for the list of the last day.
struct Finished: Decodable, Equatable, Sendable {
    var text = ""
    var time = ""
    var task = ""
    var kind = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        text = c.read("text", or: "")
        time = c.read("time", or: "")
        task = c.read("task", or: "")
        kind = c.read("kind", or: "")
    }
}

/// One run of the assistant.
struct Agent: Decodable, Equatable, Sendable {
    /// The name it is stopped by: the conversation it answers in, or its own when it works in the background.
    var id = ""
    var task = ""
    var text = ""
    var since = ""
    /// What a background run is about; empty for the one that answers.
    var about = ""
    /// Where its work shows; nil for a place the server does not name.
    var place: AgentPlace?

    init(id: String, task: String = "", text: String = "", place: AgentPlace? = nil) {
        self.id = id
        self.task = task
        self.text = text
        self.place = place
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        place = c.read("place", or: nil)
        id = c.read("id", or: "")
        about = c.read("about", or: "")
        task = c.read("task", or: "")
        text = c.read("text", or: "")
        since = c.read("since", or: "")
    }
}

/// Something the assistant will take up when it gets to it.
struct Queued: Decodable, Equatable, Sendable {
    var task = ""
    var text = ""
    var when = "" // now, background, overnight

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        when = c.read("when", or: "")
        task = c.read("task", or: "")
        text = c.read("text", or: "")
    }
}

/// What the owner wrote under a line. `status` is new, fixed, answered, resolved (a dialogue with the assistant),
/// or posted, waiting (a comment for colleagues).
struct LineNote: Decodable, Equatable, Sendable {
    var id = ""
    var pr = ""
    var file = ""
    var line = 0
    var side = "" // new, old
    var text = ""
    var status = ""
    var time = ""
    var messages: [Message] = []

    struct Message: Decodable, Equatable, Sendable {
        var from = "" // owner, assistant
        var text = ""
        var time = ""

        init(from: String, text: String, time: String) {
            self.from = from; self.text = text; self.time = time
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            from = c.read("from", or: "")
            text = c.read("text", or: "")
            time = c.read("time", or: "")
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        pr = c.read("pr", or: "")
        file = c.read("file", or: "")
        line = c.read("line", or: 0)
        side = c.read("side", or: "")
        text = c.read("text", or: "")
        status = c.read("status", or: "")
        time = c.read("time", or: "")
        messages = c.read("messages", or: [])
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
    var file = ""
    var line = 0
    /// The reply the assistant drafted; nothing is posted before the owner says so.
    var draftReply = ""
    /// The drafted reply speaks of a fix the pull request does not have yet: it goes out only with the push of that fix.
    var fixPending = false
    var ownerReply = ""
    var status = "" // open, published, answered, skipped
    var time = ""
    /// What was said in the conversation before `text`, from its start.
    var earlier: [AskComment] = []
    var link = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        pr = c.read("pr", or: "")
        person = c.read("person", or: "")
        text = c.read("text", or: "")
        file = c.read("file", or: "")
        line = c.read("line", or: 0)
        draftReply = c.read("draftReply", or: "")
        fixPending = c.read("fixPending", or: false)
        ownerReply = c.read("ownerReply", or: "")
        status = c.read("status", or: "")
        time = c.read("time", or: "")
        earlier = c.read("earlier", or: [])
        link = c.read("link", or: "")
    }
}

struct Question: Decodable, Equatable, Sendable {
    var id = ""
    var task = ""
    var text = ""
    var recommendation = ""
    var reasoning = ""
    var asked = ""
    var status = "" // open, answered

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        task = c.read("task", or: "")
        text = c.read("text", or: "")
        recommendation = c.read("recommendation", or: "")
        reasoning = c.read("reasoning", or: "")
        asked = c.read("asked", or: "")
        status = c.read("status", or: "")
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
    /// The pull request on its code host.
    var link = ""
    /// The owner has said approve or changes.
    var judged = false
    /// What the owner said ("approve" or "changes") and when; empty before that.
    var verdict = ""
    var verdictTime = ""
    var head = ""
    var base = ""
    var status = "" // new, starting, working, ready, error
    /// Comments on the code that are written and not posted yet: the owner's own, and what the assistant drafted.
    var drafts: [Draft] = []
    var description = ""
    /// The commit the changes were read at.
    var headCommit = ""
    /// New commits arrived since the assistant read the changes.
    var stale = false
    /// What the assistant would say to the author, should the owner ask for changes.
    var summaryForAuthor = ""
    var tickets: [String] = []
    /// The assistant is running the tests and lint on its head.
    var testing = false
    /// The assistant's last report on its tests; nil when there is none.
    var tested: TestReport?
    /// The owner's notes that went with the assistant's review.
    var knowledgeNotes: [String] = []
    /// Asked of a team the owner is in, not in person: shown quietly, it waits for nobody in particular.
    var forTeam = false

    struct Draft: Decodable, Equatable, Identifiable, Sendable {
        var id = ""
        var file = ""
        var line = 0
        var side = ""
        var text = ""
        /// The owner wrote it; the others were drafted by the assistant.
        var mine = false

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            id = c.read("id", or: "")
            file = c.read("file", or: "")
            line = c.read("line", or: 0)
            side = c.read("side", or: "")
            text = c.read("text", or: "")
            mine = c.read("mine", or: false)
        }
    }

    private struct Verdict: Decodable {
        var kind = ""
        var time = ""

        init() {}

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            kind = c.read("kind", or: "")
            time = c.read("time", or: "")
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        judged = (try? c.decodeIfPresent(Empty.self, forKey: Field("verdict"))) != nil
        let said = c.read("verdict", or: Verdict())
        verdict = said.kind
        verdictTime = said.time
        head = c.read("head", or: "")
        base = c.read("base", or: "")
        status = c.read("status", or: "")
        drafts = c.read("drafts", or: [])
        description = c.read("description", or: "")
        headCommit = c.read("headCommit", or: "")
        stale = c.read("stale", or: false)
        summaryForAuthor = c.read("summaryForAuthor", or: "")
        tickets = c.read("tickets", or: [])
        link = c.read("link", or: "")
        testing = c.read("testing", or: false)
        knowledgeNotes = c.read("knowledgeNotes", or: [])
        tested = c.read("tested", or: nil)
        forTeam = c.read("forTeam", or: false)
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
    /// The error with its link, and whether something is broken; nil from a server that sends only the error.
    var note: Note?
    /// The messages in the order the app ranked them: a question first, the longest-waiting first.
    var items: [ChatItem] = []
    /// What the app cannot do with these messages, so its button is not shown: "reply", "react", "unreact", "task".
    var cannot: [String] = []
    /// How many more messages wait than are shown, past the cap.
    var more = 0

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        more = c.read("more", or: 0)
        lookedAt = c.read("lookedAt", or: "")
        looking = c.read("looking", or: false)
        error = c.read("error", or: "")
        note = c.read("note", or: nil)
        items = c.read("items", or: [])
        cannot = c.read("cannot", or: [])
    }

    /// The state of the look into the chat in a few words; `broken` when something is wrong.
    struct Note: Decodable, Equatable, Sendable {
        var text = ""
        var detail = ""
        var broken = false

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            text = c.read("text", or: "")
            detail = c.read("detail", or: "")
            broken = c.read("broken", or: false)
        }
    }

    /// The warning about the chat, shown only when the server's note shows one: a chat that is not set up is Settings' business.
    var warning: String? {
        if let note { return note.broken && !note.text.isEmpty ? note.text : nil }
        return error.isEmpty ? nil : error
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
    /// The owner marked it 👀 or ⏳: on it, the answer still owed.
    var looking = false
    /// The title the assistant suggests for a task made from the message.
    var taskTitle = ""
    /// Where the message stands in the chat.
    var link = ""
    /// The owner's pull request the message is about, and the reviewer's comment it belongs to, when known.
    var pr = ""
    var prThread = ""
    /// The address of the pull request the message asks the owner to look at, the owner's own or someone else's.
    var prLink = ""
    /// The ticket that pull request is for, by its tracker key; where it is read, and whether it is assigned to the owner.
    var ticket = ""
    var ticketLink = ""
    var ticketMine = false
    /// A reply the assistant wrote for the owner to change and send; `drafting` while it writes.
    var draft = ""
    var drafting = false
    /// The task the message is about, by its tracker key, or the task made of it.
    var task = ""
    /// What was said with the person just before the message, in one line, and its thread one message to a line; empty when nothing was.
    var before = ""
    var beforeThread = ""
    /// How many messages in a row from the person this one stands for, when more than one.
    var count = 0

    /// The exchange just before a message, as the server sends it.
    private struct Before: Decodable {
        struct Line: Decodable { var mine: Bool?; var who: String?; var text: String? }
        var you: String?
        var asked: Bool?
        var them: String?
        var thread: [Line]?
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        task = c.read("task", or: "")
        count = c.read("count", or: 0)
        taskTitle = c.read("taskTitle", or: "")
        link = c.read("link", or: "")
        pr = c.read("pr", or: "")
        prThread = c.read("prThread", or: "")
        prLink = c.read("prLink", or: "")
        ticket = c.read("ticket", or: "")
        ticketLink = c.read("ticketLink", or: "")
        ticketMine = c.read("ticketMine", or: false)
        draft = c.read("draft", or: "")
        drafting = c.read("drafting", or: false)
        id = c.read("id", or: "")
        kind = c.read("kind", or: "")
        who = c.read("who", or: "")
        place = c.read("where", or: "")
        time = c.read("time", or: "")
        text = c.read("text", or: "")
        quote = c.read("quote", or: "")
        reply = c.read("reply", or: "")
        reaction = c.read("reaction", or: "")
        looking = c.read("looking", or: false)
        // "You asked: … · They answered: …", and the thread when it is more than that one line
        if let b = c.read("before", or: Before?.none), let you = b.you, !you.isEmpty {
            before = (b.asked == true ? "You asked: " : "You wrote: ") + you + ((b.them ?? "").isEmpty ? "" : " · They answered: " + b.them!)
            let lines = (b.thread ?? []).map { l in
                (l.mine == true ? "You" : String(((l.who ?? "").isEmpty ? who : l.who!).split(separator: " ").first ?? "")) + ": " + (l.text ?? "")
            }
            beforeThread = lines.count < 2 ? "" : lines.joined(separator: "\n")
        }
    }
}

/// What the server's rules made of the facts.
struct Derived: Decodable, Equatable, Sendable {
    var home = HomeLists()
    var live = Live()
    var prs: [String: TurnView] = [:]
    var tasks: [String: TurnView] = [:]
    var projects: [String: Progress] = [:]

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        home = c.read("home", or: HomeLists())
        live = c.read("live", or: Live())
        prs = c.read("prs", or: [:])
        tasks = c.read("tasks", or: [:])
        projects = c.read("projects", or: [:])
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
    /// Pull requests no task holds that wait for the owner.
    var pulls: [String] = []
    /// All of the above in the order to do them: what blocks others, what is broken, what is close to done, then the rest.
    var order: [Ranked] = []

    /// One thing on Home: the list it comes from (chat, work, review, replies, problem, merge, pull, approval, plan,
    /// question or message) and its id; for replies, the pull request they are on.
    struct Ranked: Decodable, Equatable, Sendable {
        var kind = ""
        var id = ""

        init(kind: String, id: String) { (self.kind, self.id) = (kind, id) }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            kind = c.read("kind", or: "")
            id = c.read("id", or: "")
        }
    }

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
        pulls = c.read("pulls", or: [])
        order = c.read("order", or: [])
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
/// One pull request of a task, as the server lists it: from any code host and repository.
struct TaskPull: Decodable, Equatable, Sendable {
    var id = ""
    var repo = ""
    var number = 0
    var title = ""
    /// open, draft, merged or closed.
    var state = ""
    /// "approved", "changes asked", "review needed", or empty.
    var review = ""
    var link = ""
    var host = ""
    /// Why a closed one was closed, when the app closed it.
    var reason = ""
    /// The other tickets it is for, besides this task's.
    var also: [String] = []

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        reason = c.read("reason", or: "")
        repo = c.read("repo", or: "")
        number = c.read("number", or: 0)
        title = c.read("title", or: "")
        state = c.read("state", or: "")
        review = c.read("review", or: "")
        link = c.read("link", or: "")
        host = c.read("host", or: "")
        also = c.read("also", or: [])
    }
}

struct TurnView: Decodable, Equatable, Sendable {
    var turn = ""
    var text = ""
    /// Since when it has been this way; empty when that says nothing.
    var since = ""
    /// What there is for the owner to do, each in a sentence.
    var actions: [String] = []
    /// The same, with where each is done.
    var todos: [Todo] = []
    var problem = ""
    /// The assistant is at work on it right now.
    var running = false
    /// For a pull request: which block of the list it belongs to, whether it can be merged now, and why not.
    var group = ""
    var mergeable = false
    var mergeBlock = ""
    /// Notes of the owner's that the assistant has not dealt with yet.
    var unfixedNotes = 0
    /// For a task: the column of the board it stands in, "Not started" first.
    var column = 0
    /// For a task: its pull requests from every code host and repository, how many repositories, and when they disagree with it.
    var pulls: [TaskPull] = []
    var repos = 0
    var pullsOff = ""
    /// For a pull request: the tracker tickets it is for, the main one first (from its task, branch, title, description and commits).
    var tickets: [String] = []
    /// For a task: its last activity (an update, an assistant turn, a new pull request or comment), or when it was made.
    var latest = ""

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        turn = c.read("turn", or: "")
        text = c.read("text", or: "")
        since = c.read("since", or: "")
        todos = c.read("actions", or: [])
        actions = todos.map(\.text)
        problem = c.read("problem", or: "")
        running = c.read("running", or: false)
        group = c.read("group", or: "")
        mergeable = c.read("mergeable", or: false)
        mergeBlock = c.read("mergeBlock", or: "")
        unfixedNotes = c.read("unfixedNotes", or: 0)
        column = c.read("column", or: 0)
        pulls = c.read("pulls", or: [])
        repos = c.read("repos", or: 0)
        pullsOff = c.read("pullsOff", or: "")
        tickets = c.read("tickets", or: [])
        latest = c.read("latest", or: "")
    }

    struct Todo: Decodable, Equatable, Sendable {
        var kind = "" // review, merge, publish, changes, reply, chat, plan, answer
        var text = ""
        var pr = ""
        /// The comment a reply is owed to.
        var ref = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            kind = c.read("kind", or: "")
            text = c.read("text", or: "")
            pr = c.read("pr", or: "")
            ref = c.read("ref", or: "")
        }
    }
}

/// Something that is there, whatever it holds.
struct Empty: Decodable {}

/// What the snapshot says of reading the code host that the pages use.
struct CodeHostRead: Decodable {
    var asked = ""

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        asked = c.read("asked", or: "")
    }
}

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

/// Something to read about a project or a task: a Drive file, a ticket's attachment, a file of the code, a note, a page.
struct Document: Decodable, Equatable, Sendable {
    /// drive, attachment, file, note or link.
    var kind = ""
    var name = ""
    /// A page of the app (#/...) or the address where it lives.
    var link = ""
    var date = ""
    /// The task it belongs to, on a project's list.
    var task = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        kind = c.read("kind", or: "")
        name = c.read("name", or: "")
        link = c.read("link", or: "")
        date = c.read("date", or: "")
        task = c.read("task", or: "")
    }

    /// The word for a kind, as the page says it.
    static func kindWord(_ kind: String) -> String {
        switch kind {
        case "drive": return "Drive"
        case "attachment": return "Attachment"
        case "file": return "File"
        case "note": return "Note"
        default: return "Link"
        }
    }
}
