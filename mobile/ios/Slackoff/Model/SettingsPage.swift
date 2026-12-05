// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Settings: what the app reads, how often, and when it works at night. In the
// words of the browser client (settings.js). Everything is read through the
// agent's own connectors; each part says which connector it needs.

import Foundation

struct SettingsPage: Equatable, Sendable {
    static let title = "Settings"
    var lead = ""
    var agent = "your agent"
    /// What I work on: the repositories and the tracker's projects to pick from; nil where the server sends none.
    var workOn: [WorkOnPart]?

    // Tasks from your tracker
    var tracker = "none"
    var trackers: [Choice] = []
    var kind: Kind?
    var trackerAbout = ""
    var trackerConnector = ""
    var connectorPlaceholder = ""
    var every = 15
    /// "Tasks and their states are read from it through …'s connector, and only read."
    var trackerNote = ""
    var connectorNote = ""
    /// What the tracker capability lacks, in its own words.
    var trackerWarning: String?
    var connectTitle = ""
    var help: [HelpStep] = []
    // Which state is which stage
    var ownRules = false
    var rulesNote = ""
    var rules: [StageRule] = []
    var stages: [Choice] = []

    // Errors
    var sources: [SourceRow] = []
    var errorsWarning: String?
    var canAdd = false
    var addOpen = false
    var kinds: [AlertKind] = []
    var kindChoices: [Choice] = []

    // At night
    var overnight = false
    var trackerSync = false
    var quietFrom = ""
    var quietTo = ""

    struct Choice: Equatable, Identifiable, Sendable {
        var value: String
        var name: String
        var id: String { value }
    }

    struct Kind: Equatable, Sendable {
        var id: String
        var name: String
        var other: Bool { id == "other" }
    }

    struct SourceRow: Equatable, Identifiable, Sendable {
        var id: String
        var name: String
        var filter: String
        /// "Through the connector …"
        var connector: String?
        var help: [HelpStep]
        var remove: Action
    }

    // the words of the tracker
    static let trackerSection = "Tasks from your tracker"
    static let trackerLabel = "Tracker"
    static let whichTracker = "Which tracker"
    static let whichTrackerNote = "In your own words, such as its name. The agent looks for its connector by these words."
    static let whichTrackerPlaceholder = "Shortcut"
    static let connectorLabel = "Its connector"
    static let howOften = "How often"
    static let howOftenNote = "While the app is open. Refresh always reads at once."
    static let everyChoices = [Choice(value: "2", name: "Every 2 minutes"), Choice(value: "5", name: "Every 5 minutes"), Choice(value: "15", name: "Every 15 minutes"),
                               Choice(value: "30", name: "Every 30 minutes"), Choice(value: "60", name: "Every hour"), Choice(value: "-1", name: "Only when I press refresh")]
    static let stagesTitle = "Which state is which stage"
    static let statePlaceholder = "State, as the tracker shows it"
    static let stateLabel = "State in the tracker"
    static let stageLabel = "Stage"
    static let addState = "Add a state"
    static let saveRules = "Save the rules"
    static let usualRules = "Back to the usual rules"
    static let rulesSaved = "The rules are saved"
    static let usualBack = "The usual rules are back"
    static let save = "Save"
    static let filterShown = "Filter: "
    static let saved = "Saved"
    static let remove = "Remove"

    // the words of the errors
    static let errorsSection = "Errors"
    static let errorsLead = "Errors of the last 7 days are read from each source at most once an hour, and grouped into one row per error per day. Add as many sources as you use."
    static let noSource = "No source yet: errors are not read."
    static let addSource = "Add a source"
    static let kindLabel = "Kind"
    static let filterLabel = "Filter"
    static let filterNote = "Optional. Only entries of severity ERROR or worse are read; this narrows them further."
    static let filterPlaceholder = "resource.type=\"k8s_container\""
    static let whichSource = "Which source"
    static let whichSourceNote = "In your own words: where the errors are, and how they look."
    static let sourceConnectorNote = "Optional: the connector's name, when it is not found by the kind's name."
    static let addThis = "Add this source"
    static let added = "Added"
    static let removed = "Removed"
    static let howToConnect = "How to connect it"
    static let mostSources = 10

    // the words of the night
    static let nightSection = "At night"
    static let overnightTitle = "Overnight work"
    static let overnightNote = "The tasks you queue for the night get their plans written in the quiet hours. Nothing is built before your yes."
    static let syncTitle = "Read the tracker at night"
    static let syncNote = "The tracker is read in the quiet hours too."
    static let quietTitle = "Quiet hours"
    static let quietNote = "When the night's work runs."
    static let quietTo = "to"

    private var allSources: [AlertSource] = []

    init(_ s: Snapshot) {
        let st = s.settings, setup = s.setup
        // the test data has the same page, filled from what its snapshot sends; a part with nothing yet says so
        agent = setup.engines.first { $0.id == setup.engine }?.name ?? "your agent"
        lead = "Your tracker and your sources of errors are read through \(agent)'s own connectors, and only read. A part whose connector is missing says what to add and how."

        workOn = WorkOnPart.parts(s)

        trackerNote = "Tasks and their states are read from it through \(agent)'s connector, and only read."
        connectorNote = "The connector's name as \(agent) lists it. Leave it empty and it is found by the tracker's name."
        tracker = st.tracker.isEmpty ? "none" : st.tracker
        trackers = [Choice(value: "none", name: "No tracker")] + setup.trackers.map { Choice(value: $0.id, name: $0.id == "other" ? "Another tracker" : $0.name) }
        if let k = setup.trackers.first(where: { $0.id == st.tracker }) {
            kind = Kind(id: k.id, name: k.name)
            trackerAbout = st.trackerAbout
            trackerConnector = st.trackerConnector
            connectorPlaceholder = k.id == "other" ? "the connector's name" : (k.name.split(separator: " ").first.map(String.init) ?? "").lowercased()
            every = st.trackerEvery == 0 ? 15 : st.trackerEvery
            if let task = s.capabilities.first(where: { $0.id == "tasks" }), task.state == "needs", !task.text.isEmpty { trackerWarning = task.text }
            connectTitle = "How to connect \(k.id == "other" ? "your tracker" : k.name) in \(agent)"
            help = k.help
            let own = st.trackerStages[k.id]
            ownRules = own != nil
            rules = own ?? k.stages
            rulesNote = (own != nil ? "Your own rules." : "The usual rules for \(k.name).") + " A state that is not listed moves nothing; a resolved issue is always released."
            stages = s.stages.enumerated().map { Choice(value: String($0.offset), name: "\($0.offset) · \($0.element)") }
        }

        kinds = setup.alertKinds
        kindChoices = kinds.map { Choice(value: $0.id, name: $0.id == "other" ? "Another source" : $0.name) }
        allSources = st.alertSources
        sources = st.alertSources.map { src in
            let k = kinds.first { $0.id == src.kind }
            let name = src.kind == "other" ? src.about : [k?.name ?? src.kind, src.place].filter { !$0.isEmpty }.joined(separator: ": ")
            return SourceRow(id: src.id, name: name, filter: src.filter, connector: src.connector.isEmpty ? nil : "Through the connector " + src.connector,
                             help: k?.help ?? [], remove: Self.update(.init(alertSources: st.alertSources.filter { $0.id != src.id })))
        }
        if let errors = s.capabilities.first(where: { $0.id == "errors" }), errors.state == "needs", !st.alertSources.isEmpty { errorsWarning = errors.text }
        canAdd = st.alertSources.count < Self.mostSources && !kinds.isEmpty
        addOpen = st.alertSources.isEmpty

        overnight = st.overnight
        trackerSync = st.trackerSync
        quietFrom = st.quietFrom
        quietTo = st.quietTo
    }

    static func update(_ c: Action.Change) -> Action { Action(type: "settings.update", settings: c) }

    // what each control sends
    func pick(tracker id: String) -> Action { Self.update(.init(tracker: id)) }
    func about(_ text: String) -> Action { Self.update(.init(trackerAbout: text.trimmingCharacters(in: .whitespacesAndNewlines))) }
    func connector(_ text: String) -> Action { Self.update(.init(trackerConnector: text.trimmingCharacters(in: .whitespacesAndNewlines))) }
    func every(_ minutes: Int) -> Action { Self.update(.init(trackerEvery: minutes)) }
    /// The rules as edited; a rule without a state is left out.
    func saveRules(_ edited: [StageRule]) -> Action? {
        guard let k = kind else { return nil }
        return Self.update(.init(trackerStages: .init(kind: k.id, rules: edited.filter { !$0.state.trimmingCharacters(in: .whitespaces).isEmpty })))
    }
    func usualRules() -> Action? { kind.map { Self.update(.init(trackerStages: .init(kind: $0.id))) } }

    /// The source to add, from the form; what the kind does not take is left out.
    func add(kind id: String, place: String = "", filter: String = "", about: String = "", connector: String = "") -> Action? {
        guard let k = kinds.first(where: { $0.id == id }) ?? kinds.first else { return nil }
        let t = { (s: String) in s.trimmingCharacters(in: .whitespacesAndNewlines) }
        let src = AlertSource(kind: k.id, place: t(place), filter: k.filter ? t(filter) : "", connector: t(connector), about: k.id == "other" ? t(about) : "")
        return Self.update(.init(alertSources: allSources + [src]))
    }

    func night(overnight on: Bool) -> Action { Self.update(.init(overnight: on)) }
    func night(trackerSync on: Bool) -> Action { Self.update(.init(trackerSync: on)) }
    func quiet(from: String) -> Action { Self.update(.init(quietFrom: from)) }
    func quiet(to: String) -> Action { Self.update(.init(quietTo: to)) }
}

/// One list of "What I work on" (pick.js): the repositories on the code host, or the tracker's projects.
/// Each is worked on, among the others, or hidden; only the ones worked on are read.
struct WorkOnPart: Equatable, Identifiable, Sendable {
    /// What the server calls the list: "repo" or "project".
    var id: String
    var title: String
    var list: PickList?
    /// Said where there is no list: "GitHub: not connected", "No tracker".
    var missing = ""
    /// Only a state worth a line: a read under way, or nothing listed yet.
    var status: String?
    var problem: String?
    /// The problem's reason, or its numbered steps.
    var why: String?
    var unit = ""
    var again: CardButton?

    static let title = "What I work on"
    static let suggested = "Suggested"
    static let working = "Working on"
    static let other = "Other"
    static let hidden = "Hidden"
    static let noneYet = "None picked yet"

    /// The lists of the picker; nil where the server sends none.
    static func parts(_ s: Snapshot) -> [WorkOnPart]? {
        guard let picks = s.setup.picks else { return nil }
        let projects = picks.projects, unit = projects.map { $0.unit.isEmpty ? "projects" : $0.unit } ?? "projects"
        return [
            WorkOnPart(id: "repo", title: "Repositories on GitHub", list: picks.repos, missing: "GitHub: not connected", unit: "repositories"),
            WorkOnPart(id: "project", title: projects.map { unit.prefix(1).uppercased() + unit.dropFirst() + " in " + $0.what } ?? "Projects in your tracker",
                       list: projects, missing: "No tracker", unit: unit),
        ].map { $0.filled() }
    }

    private func filled() -> WorkOnPart {
        var part = self
        guard let l = list else { return part }
        part.status = l.loading && !l.listed ? "Reading the \(unit) from \(l.what)…" : !l.listed && l.problem.isEmpty ? "Not listed yet" : nil
        if !l.problem.isEmpty {
            part.problem = l.problem
            let steps = l.fix.enumerated().map { "\($0.offset + 1). \($0.element)" }.joined(separator: "\n")
            part.why = !steps.isEmpty ? steps : l.why.isEmpty ? nil : l.why
        }
        part.again = CardButton(label: l.loading ? "Reading the list…" : "Read the list again", does: .send(Action(type: "pick.list", scope: id)))
        return part
    }

    /// The tracker's projects are listed once by themselves, the first time the page is opened.
    var listFirst: Action? {
        guard id == "project", let l = list, !l.listed, !l.loading, l.problem.isEmpty else { return nil }
        return Action(type: "pick.list", scope: id)
    }

    var searchLabel: String { "Search \(unit) by name or owner" }

    /// One line of a list: its name, what else is known of it, and the buttons that move it.
    struct Row: Equatable, Identifiable, Sendable {
        var id: String
        var name: String
        /// "private · archived", or for a suggestion its reason.
        var note = ""
        var buttons: [CardButton]
    }

    /// What a search finds, by state; each group sorted by name. Suggestions only while nothing is searched.
    struct Found: Equatable, Sendable {
        var suggested: [Row] = []
        var working: [Row] = []
        var other: [Row] = []
        var hidden: [Row] = []
        /// Said where nothing is worked on.
        var noWorking = ""
        var noOther = ""
    }

    func found(_ query: String) -> Found {
        guard let l = list else { return Found() }
        let words = query.lowercased().split { $0.isWhitespace || $0 == "/" }.map(String.init)
        let hits = l.items.filter { i in
            let hay = (i.name + " " + i.owner).lowercased()
            return words.allSatisfy { hay.contains($0) }
        }.sorted { $0.name.lowercased() < $1.name.lowercased() }
        func set(_ itemID: String, _ mode: String) -> Action { Action(type: "pick.set", id: itemID, mode: mode, scope: id) }
        func row(_ i: PickList.Item) -> Row {
            let note = [i.isPrivate ? "private" : "", i.archived ? "archived" : "", i.gone ? "no longer listed" : ""].filter { !$0.isEmpty }.joined(separator: " · ")
            let buttons: [CardButton] = switch i.state {
            case "working": [CardButton(label: "Move to Other", does: .send(set(i.id, "other")))]
            case "hidden": [CardButton(label: "Un-hide", does: .send(set(i.id, "other")), done: i.name + " is among the others again")]
            default: [CardButton(label: "Work on it", does: .send(set(i.id, "working"))),
                      CardButton(label: "Hide", does: .send(set(i.id, "hidden")), done: i.name + " is hidden")]
            }
            return Row(id: i.id, name: i.name, note: note, buttons: buttons)
        }
        var out = Found()
        if words.isEmpty {
            out.suggested = l.proposals.map { p in
                Row(id: p.id, name: p.name, note: p.why,
                    buttons: [CardButton(label: "Work on it", does: .send(set(p.id, "working")), done: p.name + " is worked on")])
            }
        }
        out.working = hits.filter { $0.state == "working" }.map(row)
        out.other = hits.filter { $0.state != "working" && $0.state != "hidden" }.map(row)
        out.hidden = hits.filter { $0.state == "hidden" }.map(row)
        out.noWorking = words.isEmpty ? Self.noneYet : "None that you work on matches."
        out.noOther = words.isEmpty ? "No other \(unit)." : "Nothing among the others matches."
        return out
    }
}
