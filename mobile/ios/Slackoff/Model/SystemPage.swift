// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The System page in the words of the browser client: what is connected,
// how the server is, what runs on a schedule and the few settings. What is
// set up once (the passphrase, a token) stays on the computer.

import Foundation

struct SystemPage: Equatable, Sendable {
    /// The owner's own data is shown, not the test data.
    var own = false
    /// The way into the conversation about changing the app itself.
    var change: Lead?
    /// The accounts the work runs on: every one with the test data, the code hosts with one's own.
    var accesses: [AccessRow] = []
    /// Nothing asks for a sign-in: the list can stay folded.
    var allConnected = false
    var agents: [AgentRow] = []
    /// What is connected inside the agent and not here: a name for the part, and what to know.
    var insideTitle = ""
    var inside = ""
    var server: [Fact] = []
    var cleanup: Cleaning?
    var schedule: [Switch] = []
    /// How the assistant should talk to the owner; nil where there is no assistant to talk to.
    var answerStyle: String?
    /// The owner's own rules for every agent, read only; changed on the web.
    var myRules = ""
    var models: [String] = []
    var shorter: Switch?
    var reads: Reads?
    /// "Open Settings": what the app reads is chosen there, with one's own data.
    var readsLead: Lead?
    var codeHosts: [CodeHost] = []
    /// What works and what does not, with one's own data: what needs the owner first. Home says one line at most.
    var works: [CapRow] = []
    /// The parts not set up that need nothing from here, and what comes later: folded under "Not set up · N".
    var notSetUp: [CapRow] = []
    /// The agent's connectors, when it said which it has.
    var plugs: PlugsBox?

    /// What needs the owner, or waits for the agent: the only rows shown open.
    var todo: [CapRow] { works.filter { $0.look == "needs" || $0.look == "waits" } }
    /// What is not set up and is done in one press here.
    var offered: [CapRow] { works.filter { $0.look == "optional" } }
    /// What works: folded under "Works · N".
    var working: [CapRow] { works.filter { $0.look == "ready" } }
    /// Nothing needs the owner: the whole part is one quiet line, the list behind it.
    var allWork: Bool { todo.isEmpty && !working.isEmpty }
    static let allWorkLine = "Everything works ✓"

    /// The agent's connectors: all of them working is one quiet line; otherwise only the ones that do not work are open.
    struct PlugsBox: Equatable, Sendable {
        var fine: Bool
        /// "Not signed in", or why the list could not be read; empty when neither.
        var note = ""
        var broken: [PlugRow] = []
        var working: [PlugRow] = []
        /// "3 connected ✓"
        var line: String { "\(working.count) connected ✓" }

        struct PlugRow: Equatable, Identifiable, Sendable {
            var name: String
            /// "Needs a sign-in", "Not answering"
            var word: String
            var id: String { name }
        }

        static let words = ["connected": "Connected", "sign-in": "Needs a sign-in", "failed": "Not answering", "off": "Switched off"]
        static let signedNotes = ["other": "API key: no claude.ai connectors", "none": "Not signed in"]

        init(_ p: Setup.Plugs) {
            let signedIn = p.signed == "claude.ai" || p.signed == "yes"
            let row = { (c: Setup.Plugs.Plug) in
                PlugRow(name: c.name.hasPrefix("claude.ai ") ? String(c.name.dropFirst(10)) : c.name, word: Self.words[c.state] ?? "Listed")
            }
            fine = !p.checking && p.problem.isEmpty && signedIn && !p.list.isEmpty && p.list.allSatisfy { $0.state == "connected" }
            note = !p.problem.isEmpty ? p.problem : Self.signedNotes[p.signed] ?? ""
            broken = p.list.filter { $0.state != "connected" }.map(row)
            working = p.list.filter { $0.state == "connected" }.map(row)
        }
    }
    var knowledge: KnowledgeBox?
    var learned: LearnedBox?
    /// How long the answers are shown, and the owner's words about them.
    var answers: AnswersBox?
    var theme = "system"
    var ownData = OwnData()

    struct AccessRow: Equatable, Identifiable, Sendable {
        var id: String
        var name: String
        /// "Connected", "Expires soon", "Sign-in needed"
        var state: String
        var kind: String // ok, expiring, expired
        var text: String
        var button: CardButton?
    }

    struct AgentRow: Equatable, Identifiable, Sendable {
        var id: String
        var name: String
        var text: String
        /// "In use", "Answers when picked", or nothing.
        var chip = ""
        var button: CardButton?
        var plan: PlanLine?
    }

    /// "Usage limit until 14:00. It works again after the reset…", in the warning style, with where to fix it.
    struct PlanLine: Equatable, Sendable {
        var text: String
        var link = ""
        var label = ""

        /// Nil while all is fine, once a limit has reset, or when "Not signed in" says it already.
        static func of(_ e: Setup.Engine, now: Date, zone: TimeZone = .current) -> PlanLine? {
            guard let p = e.plan, !(p.kind == "signin" && e.signed == "none") else { return nil }
            if let until = Words.date(p.until), until <= now { return nil }
            let linked = p.link.hasPrefix("https://")
            return PlanLine(text: state(p, zone: zone) + ". " + p.fix, link: linked ? p.link : "", label: linked ? (p.label.isEmpty ? "Open" : p.label) + " ↗" : "")
        }

        /// The state in a few words: "Usage limit until 14:00".
        static func state(_ p: Setup.Plan, zone: TimeZone = .current) -> String {
            let at = Words.clock(p.until, zone: zone)
            return p.say + (at.isEmpty ? "" : " until " + at)
        }
    }

    /// One part of the app in one line: its name, its state in a few words, why on request, and the way to mend it.
    struct CapRow: Equatable, Identifiable, Sendable {
        var id: String
        var name: String
        var text: String
        var detail: String
        /// needs, waits, ready, later or optional
        var look: String
        /// The words of its mark: "Your step", "Works"; a step shows them, what works only its mark.
        var mark: String
        /// A step done in one press: "Try again".
        var button: CardButton?
        /// Where it is mended or set up on the phone; nil where that is done on the computer.
        var fix: Fix?
    }

    /// "Fix" or "Set up", and where it leads: a part of this page, or Settings.
    struct Fix: Equatable, Sendable {
        var label: String
        var part: String?
    }

    /// The order of the parts: what needs the owner first, then what waits, what works, what comes later, what is not set up.
    static let capOrder = ["needs", "waits", "ready", "later", "optional"]
    private static let capMarks = ["needs": "Your step", "waits": "Waits for the agent", "ready": "Works", "later": "Not in this version yet", "optional": "Not set up"]
    /// The actions a part can be done with in one press: its button, and what is said meanwhile.
    private static let acts = ["repos.get": (label: "Try again", done: "Getting a copy…")]
    /// Where the browser client's links lead on the phone: a part of this page; nil for Settings.
    private static let places: [(link: String, part: String?)] = [
        ("at=agents", "Agent"), ("at=hosts", CodeHost.title), ("at=connectors", "connectors"), ("at=knowledge", "Knowledge"),
        ("at=tracker", nil), ("at=errors", nil), ("at=night", nil),
    ]

    static func capRow(_ c: Capability) -> CapRow {
        let look = c.look
        var row = CapRow(id: c.id, name: c.name, text: c.text, detail: c.detail, look: look, mark: capMarks[look] ?? capMarks["later"]!)
        if let act = acts[c.act] {
            row.button = CardButton(label: act.label, primary: look == "needs", does: .send(Action(type: c.act)), done: act.done)
        } else if look != "ready", !c.link.isEmpty, let place = places.first(where: { c.link.contains($0.link) }) {
            row.fix = Fix(label: look == "needs" ? "Fix" : "Set up", part: place.part)
        }
        return row
    }

    struct Fact: Equatable, Identifiable, Sendable {
        var title: String
        var text = ""
        var wrong = false
        var id: String { title }
    }

    struct Cleaning: Equatable, Sendable {
        var text: String
        var label: String
        var running: Bool
    }

    /// Something that is on or off; a press sends the other state.
    struct Switch: Equatable, Identifiable, Sendable {
        var title: String
        var text: String
        var on: Bool
        var press: Action
        var id: String { title }
    }

    struct Reads: Equatable, Sendable {
        var tracker: String
        var errorsFrom: String
    }

    struct OwnData: Equatable, Sendable {
        var text = ""
        /// "Switch to your own data", when it can be done from the phone.
        var button = ""
        /// The passphrase is asked for first.
        var needsPassphrase = false
        var canSignOut = false
    }

    static let trackers = [("none", "No tracker"), ("github", "GitHub issues"), ("agent", "The tracker in my agent")]
    static let themes = [("system", "As the phone"), ("light", "Light"), ("dark", "Dark")]
    static let changePlaceholder = "What should be different in this app?"
    static let changeWelcome = "Say what should look or work differently. The assistant edits the app, runs its tests and saves the change on this machine. It never publishes anything."
    static let stylePlaceholder = "In your own words. For example: the answer first, in plain words, details after. Do not ask yes-or-no questions: recommend and carry on."
    private static let states = ["ok": "Connected", "expiring": "Expires soon", "expired": "Sign-in needed"]
    private static let rank = ["expired": 0, "expiring": 1, "ok": 2]
    private static let codeHosts: Set<String> = ["github", "gitlab"]
    private static let keyPlaces = ["keychain": "in the system keychain", "file": "in the file master.key in the data folder"]

    init() {}

    static let readsTitle = "What the app reads"
    static let readsText = "Your tracker, how often it is read, your sources of errors and the quiet hours are chosen in Settings."

    init(_ s: Snapshot, session: SessionInfo?, offline: Bool, now: Date, full: Bool = true) {
        own = s.isOwn
        theme = s.settings.theme
        if s.can("app") { change = Lead(label: "Change this app", to: .appChat) }
        func setting(_ c: Action.Change) -> Action { Action(type: "settings.update", settings: c) }

        guard own else {
            accesses = s.accesses.enumerated().sorted { a, b in
                let (x, y) = (Self.rank[a.element.status] ?? 3, Self.rank[b.element.status] ?? 3)
                return x == y ? a.offset < b.offset : x < y
            }.map(\.element).map { a in
                AccessRow(id: a.id, name: a.name, state: Self.states[a.status] ?? a.status, kind: a.status,
                          text: [a.status == "expiring" && !a.expires.isEmpty ? Words.span(a.expires, now: now) + " left" : "", a.note].filter { !$0.isEmpty }.joined(separator: " · "),
                          button: a.status == "ok" ? nil : CardButton(label: "Sign in to " + a.name, primary: true, does: .send(Action(type: "access.signIn", id: a.id)), done: "Signed in to " + a.name))
            }
            allConnected = s.accesses.allSatisfy { $0.status == "ok" }
            server = [Fact(title: offline ? "Not reachable" : "Running", text: "\(s.server.freeDiskGb) GB free · data: \(s.server.source)", wrong: offline)]
            if let last = s.server.lastOvernight {
                server.append(Fact(title: "Last overnight run", text: Words.ago(last.time, now: now) + (last.ok ? ": " : ", failed: ") + last.text, wrong: !last.ok))
            }
            cleanup = Cleaning(
                text: "Long chats with the assistant are replaced by a short summary, so answers stay quick and cost fewer tokens. Code and tickets are not touched. "
                    + (s.cleanup.lastRun.isEmpty ? "Has not run yet" : "Last ran " + Words.ago(s.cleanup.lastRun, now: now))
                    + " · \(s.cleanup.compacted) made shorter · \(s.cleanup.stillLong) still long",
                label: s.cleanup.running ? "Cleaning…" : "Clean now", running: s.cleanup.running)
            let st = s.settings
            schedule = [
                Switch(title: "Sync with the tracker", text: "Tasks and their states are read again on a schedule.", on: st.trackerSync, press: setting(.init(trackerSync: !st.trackerSync))),
                Switch(title: "Overnight work", text: "Tasks you marked for the night are taken while you are away.", on: st.overnight, press: setting(.init(overnight: !st.overnight))),
                Switch(title: "Nightly conversation cleanup", text: "Long chats with the assistant are replaced by a short summary every night.", on: !st.noCleanup, press: setting(.init(cleanup: st.noCleanup))),
            ]
            answerStyle = st.answerStyle
            myRules = st.myRules
            answers = AnswersBox(full: full, style: st.answerStyle)
            if let k = s.knowledge { knowledge = KnowledgeBox(k, s, now: now) }
            learned = LearnedBox.of(s, now: now)
            if !(session?.canConnect ?? false) {
                ownData.text = "This run of the app keeps nothing, so it shows the test data only. Start it without -memory to connect your own accounts."
            } else if session?.passphraseSet ?? false {
                ownData = OwnData(text: "Your connections are kept behind your passphrase.", button: "Switch to your own data",
                                  needsPassphrase: !(session?.signedIn ?? false), canSignOut: session?.signedIn ?? false)
            } else {
                ownData.text = "Connect the agent your work runs on and your own accounts. The test data stays available. The first set-up is done in the browser, on the computer."
            }
            return
        }

        agents = s.setup.engines.map { e in
            var row = AgentRow(id: e.id, name: e.name, text: e.installed ? "Found on this machine" + (e.version.isEmpty ? "" : ", version " + e.version) : "Not found on this machine")
            row.plan = PlanLine.of(e, now: now)
            if s.setup.engine == e.id {
                row.chip = "In use"
            } else if e.installed, e.readsOnly {
                row.chip = "Answers when picked"
            } else if e.installed {
                row.button = CardButton(label: "Use this one", does: .send(Action(type: "setup.engine", id: e.id)), done: e.name + " is in use now")
            }
            return row
        }
        accesses = s.accesses.filter { Self.codeHosts.contains($0.id) }.map { a in
            let connected = a.status == "ok" || a.status == "expiring"
            return AccessRow(id: a.id, name: a.name, state: Self.states[a.status] ?? a.status, kind: a.status,
                             text: a.note + (a.status == "expiring" && !a.expires.isEmpty ? " " + Words.span(a.expires, now: now) + " left." : "")
                                 + (connected && !a.address.isEmpty ? " At " + (a.address.hasPrefix("https://") ? String(a.address.dropFirst(8)) : a.address) + "." : ""))
        }
        let agent = s.setup.engines.first { $0.id == s.setup.engine }?.name ?? "your agent"
        insideTitle = "Connect your tools inside " + agent
        myRules = s.settings.myRules
        inside = "The app reads your tracker, team chat, mail, calendar and documents through \(agent)'s own connectors. They are connected in \(agent), not here: what is not connected there is not read."
        if s.can("assistant") {
            answerStyle = s.settings.answerStyle
            models = s.setup.models.map { $0.what + ": " + $0.model }
            answers = AnswersBox(full: full, style: s.settings.answerStyle)
            shorter = Switch(title: "Shorter conversations",
                             text: "When a chat with the assistant grows long, it continues from a short summary: answers stay quick and cost fewer tokens. What you see in the chat stays.",
                             on: !s.settings.noCleanup, press: setting(.init(cleanup: s.settings.noCleanup)))
        }
        reads = Reads(tracker: s.settings.tracker.isEmpty ? "none" : s.settings.tracker, errorsFrom: s.settings.errorsFrom)
        readsLead = Lead(label: "Open Settings", to: .settings)
        codeHosts = s.accesses.filter { CodeHost.ids.contains($0.id) }.map { CodeHost($0, now: now) }
        let caps = s.capabilities.enumerated().sorted { a, b in
            let (x, y) = (Self.capOrder.firstIndex(of: a.element.look) ?? 3, Self.capOrder.firstIndex(of: b.element.look) ?? 3)
            return x == y ? a.offset < b.offset : x < y
        }.map(\.element)
        works = caps.filter { ($0.state != "optional" || !$0.act.isEmpty) && $0.look != "later" }.map(Self.capRow)
        notSetUp = caps.filter { ($0.state == "optional" && $0.act.isEmpty) || $0.look == "later" }.map(Self.capRow)
        plugs = s.setup.plugs.map(PlugsBox.init)
        if let k = s.knowledge { knowledge = KnowledgeBox(k, s, now: now) }
        learned = LearnedBox.of(s, now: now)
        server = [Fact(title: offline ? "Not reachable" : "Running", text: "\(s.server.freeDiskGb) GB free", wrong: offline),
                  Fact(title: "Saved sign-ins are encrypted.", text: "Their key is kept " + (Self.keyPlaces[s.setup.keyPlace] ?? "on this machine") + ".")]
    }
}

extension Snapshot {
    /// What Home says when a sign-in has ended, and the way to mend it.
    var endedSignIn: String? {
        let expired = accesses.filter { $0.status == "expired" }
        guard let first = expired.first else { return nil }
        if isOwn { return first.note }
        return expired.count == 1 ? "The sign-in to \(first.name) has ended." : "Some sign-ins have ended."
    }
}
