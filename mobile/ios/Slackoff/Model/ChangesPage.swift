// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of one pull request as words: what it is, whose turn it is,
// its checks, the code, and what was said under its lines. The same
// sentences as in the browser client. What leaves the phone is always one
// press of the owner's, and what goes to the code host is confirmed first.

import Foundation

/// A question the app asks before something leaves the phone for good.
struct Confirm: Equatable, Sendable {
    var title: String
    var lines: [String] = []
    /// The owner's own words, as they will be posted.
    var quote = ""
    var warning = ""
    /// The button that says yes, in words that name the deed.
    var yes: String
    /// The reason it asks for before its yes; nil when it asks for none.
    var why: Why?
}

/// The reason a question asks for before its yes: quick picks, the other pull request for `replaced`, and the owner's own words.
/// The yes stays off until `reason` gives something; it is sent as the action's text.
struct Why: Equatable, Sendable {
    var question: String
    var picks: [String]
    var replaced: String
    var otherHint: String
    var wordsHint: String
    var note: String

    /// The usual reasons a pull request is closed; the first asks for the pull request that replaced it.
    static let close = Why(
        question: "Why is it closed?",
        picks: ["Replaced by another PR", "No longer needed", "Done another way", "Duplicate"],
        replaced: "Replaced by another PR",
        otherHint: "Link or number of the other pull request",
        wordsHint: "A few words",
        note: "The reason goes to the pull request as your comment.")

    /// The reason as it is sent: a pick, the other pull request it was replaced by, and the owner's own words; empty when there is none.
    func reason(pick: String, other: String, words: String) -> String {
        let o = other.trimmingCharacters(in: .whitespacesAndNewlines)
        let w = words.trimmingCharacters(in: .whitespacesAndNewlines)
        let head: String
        if pick == replaced {
            head = o.isEmpty ? "" : "Replaced by " + (o.allSatisfy { $0.isASCII && $0.isNumber } ? "#" + o : o)
        } else {
            head = pick
        }
        if !head.isEmpty, !w.isEmpty { return head + ". " + w }
        return head.isEmpty ? w : head
    }
}

/// A way on for a pull request: a button, or the sentence that says why there is none.
enum WayOn: Equatable, Sendable {
    case offer(Offer)
    case note(String)
}

extension Snapshot {
    /// The merge button of a pull request the server calls mergeable, one that needs no review too; for an approved
    /// one that cannot merge, the reason there is none; nil otherwise. The server's one answer, mergeable, is what
    /// its line says "ready to merge" by, so the two agree.
    func merging(_ p: PullRequest) -> WayOn? {
        guard p.number > 0, p.state != "merged", p.state != "closed" else { return nil }
        let view = derived.prs[p.id] ?? TurnView()
        guard view.mergeable else { return p.state != "approved" || view.mergeBlock.isEmpty ? nil : .note(view.mergeBlock) }
        let usual = defaultBranch(p.repo)
        return .offer(Offer(label: "Merge into " + p.base, confirm: Confirm(
            title: "Merge this pull request?",
            lines: ["\(p.title) — \(Names.pullRequest(p))", "It merges \(p.head) into \(p.base)" + (p.host.isEmpty ? ", under your name." : " on \(p.host), under your name.")],
            warning: p.base == usual ? "" : "Careful: \(p.base) is not the repository's default branch (\(usual)).",
            yes: "Merge into " + p.base), action: Action(type: "pr.merge", pr: p.id), done: "Merged into " + p.base))
    }

    /// The Merge button, with its confirm, of a pull request that can merge now; nil otherwise.
    func mergeOffer(_ p: PullRequest) -> Offer? {
        if case .offer(let offer) = merging(p) { return offer }
        return nil
    }

    /// The few words a conflict being fixed starts with, before the assistant has found the files.
    static let resolving = "Resolving…"

    /// A fix that runs this long takes longer than usual; the run stops by itself at 30 minutes.
    static let slowFix: TimeInterval = 15 * 60

    /// Where a conflict's fix stands, the same for a task's pull request and one no task holds: being resolved,
    /// one line with the files and the time, and Stop; pushed and waiting for the code host to look again;
    /// committed and waiting for the owner's push; or why there is none, with Try again. Nil when there is
    /// nothing to say, or a fix is ready to push. What the assistant does is in its chat, never here.
    static func fixState(_ p: PullRequest, now: Date, again: (String) -> WayOn) -> [WayOn]? {
        guard let fix = p.fix else { return nil }
        if fix.running {
            let took = Words.date(fix.asked).map { now.timeIntervalSince($0) } ?? 0
            let n = fix.files.count
            let words = took >= slowFix ? "Taking longer than usual" : n > 0 ? "Resolving \(n) file" + (n == 1 ? "" : "s") : resolving
            var ways: [WayOn] = [.note(took >= 60 ? words + " · " + Words.span(fix.asked, now: now) : words)]
            if !fix.stop.isEmpty { ways.append(.offer(Offer(label: "Stop", primary: false, action: Action(type: "assistant.stop", id: fix.stop)))) }
            return ways
        }
        if !fix.pushed.isEmpty { return [.note("Pushed · waiting for \(p.host.isEmpty ? "the code host" : p.host) to check again")] }
        if fix.committed { return [.note("Merged · waiting for your push")] }
        if !fix.problem.isEmpty { return [.note(fix.problem), again("Try again")] }
        return nil
    }

    /// The ways out of a merge conflict: the assistant of the pull request's task fixes its own branch;
    /// a pull request no task holds gets a fix of its own, pushed only when the owner says so. Empty when there is nothing to fix.
    func fixingConflict(_ p: PullRequest, now: Date) -> [WayOn] {
        guard p.conflict else { return [] }
        // without the folder of repositories there is nothing to fix the conflict in
        if !(p.fix?.running ?? false), !(p.fix?.ready ?? false), let missing = ReposNote.of(self, "Conflict fixes") { return [.note(missing)] }
        if !p.task.isEmpty {
            guard let t = tasks.first(where: { $0.key == p.task }) else { return [] }
            let ask = { (label: String) in WayOn.offer(Offer(label: label, primary: true, action: Action(type: "task.fixConflicts", task: t.key))) }
            return Self.fixState(p, now: now, again: ask) ?? [ask("Fix the conflict")]
        }
        let ask = { (label: String) in WayOn.offer(Offer(label: label, primary: true, action: Action(type: "pr.fixConflicts", pr: p.id), picks: true)) }
        guard let fix = p.fix else { return [ask("Fix the conflict")] }
        guard fix.ready else { return Self.fixState(p, now: now, again: ask) ?? [ask("Fix the conflict")] }
        let said = Self.fixed(fix)
        var ways: [WayOn] = [.note(said)]
        if !fix.pushNote.isEmpty { ways.append(.note(fix.pushNote)) }
        ways.append(.offer(Offer(label: "Push the fix", confirm: Confirm(
            title: "Push the fix?",
            lines: ["\(p.title) — \(Names.pullRequest(p))", said + "."] + fix.files.map { "• " + $0 }
                + ["It pushes the merge of \(p.base) into \(p.head) to \(p.head) only" + (p.host.isEmpty ? ", under your name." : " on \(p.host), under your name.") + " Never forced, and never to \(p.base)."],
            warning: fix.tests == "failed" ? "The tests failed." : "",
            yes: "Push the fix"), action: Action(type: "pr.pushFix", pr: p.id), done: "Pushed the fix to " + p.head)))
        return ways
    }

    /// Why it cannot be merged yet, in one calm line; nil when it can, or is merged.
    func mergeReason(_ p: PullRequest) -> String? {
        guard p.number > 0, p.state != "merged", p.state != "closed" else { return nil }
        let view = derived.prs[p.id] ?? TurnView()
        if view.mergeable { return nil }
        let why: String
        if p.conflict { why = "It conflicts with \(p.base)" }
        else if p.checksState == "fail" { why = "Checks are failing" }
        else if !view.mergeBlock.isEmpty { why = view.mergeBlock }
        else if p.state == "draft" { why = "It is a draft" }
        else if p.state == "changes" { why = "Changes were asked for" }
        else { why = "It is not approved yet" }
        return "Not ready to merge: " + why.prefix(1).lowercased() + why.dropFirst()
    }

    /// Everything done to a published pull request, in one row under its title: merge, fix and push, close.
    func pullActions(_ p: PullRequest, now: Date, more: [Offer] = []) -> (notes: [String], offers: [Offer]) {
        guard p.number > 0 else { return ([], []) }
        let mergeable = (derived.prs[p.id] ?? TurnView()).mergeable
        var notes = mergeReason(p).map { [$0] } ?? []
        var offers: [Offer] = []
        for way in (mergeable ? [merging(p)].compactMap { $0 } : []) + fixingConflict(p, now: now) {
            switch way {
            case .offer(let offer): offers.append(offer)
            case .note(let note): notes.append(note)
            }
        }
        return (notes, offers + more + (Self.closing(p).map { [$0] } ?? []))
    }

    /// "Run checks again" on the code host, while some failed, were cancelled or went stale; nil otherwise.
    static func rerunning(_ p: PullRequest) -> Offer? {
        guard p.number > 0, p.checksAgain, !p.rerunning else { return nil }
        let there = p.host.isEmpty ? "the code host" : p.host
        return Offer(label: "Run checks again", primary: false, action: Action(type: "pr.rerunChecks", pr: p.id), done: "Asked \(there) to run the checks again")
    }

    /// Whether the owner may close it from here: one of their own pull requests, published and still open.
    static func canClose(_ p: PullRequest) -> Bool { p.number > 0 && p.state != "merged" && p.state != "closed" }

    /// A quiet Close, asked first: it stays on the code host and can be reopened there; the branch is kept.
    static func closing(_ p: PullRequest) -> Offer? {
        guard canClose(p) else { return nil }
        let there = p.host.isEmpty ? "the code host" : p.host
        return Offer(label: "Close", primary: false, confirm: Confirm(
            title: "Close this pull request?",
            lines: ["\(p.title) — \(Names.pullRequest(p))", "It stays on \(there) and can be reopened there. The branch \(p.head) is kept."],
            yes: "Close it", why: .close), action: Action(type: "pr.close", pr: p.id), done: "Closed " + Names.pullRequest(p))
    }

    /// "Fixed: 1 file resolved, the tests passed"
    static func fixed(_ fix: ConflictFix) -> String {
        let files = fix.files.isEmpty ? "merged without conflicts" : fix.files.count == 1 ? "1 file resolved" : "\(fix.files.count) files resolved"
        let tests = ["passed": "the tests passed", "failed": "the tests failed", "none": "no tests were run"][fix.tests] ?? "the tests were not mentioned"
        return "Fixed: \(files), \(tests)"
    }
}

/// The assistant's tests of a published pull request, the owner's own or one under review: "Test it", or that it runs, and its last report.
/// It runs the tests and lint on the head in a folder of its own and pushes and posts nothing.
struct Testing: Equatable, Sendable {
    /// "Test it"; nil while it runs.
    var offer: Offer?
    /// "Testing…" while it runs; empty otherwise.
    var running = ""
    /// Its last report; nil when there is none.
    var report: Report?

    struct Report: Equatable, Sendable {
        /// "The assistant tested abc123def456 5 min ago"
        var head: String
        var text: String
        var problem: Bool
    }

    static let note = "The assistant runs the project's tests and lint on its latest commit, in a folder of its own. Nothing is pushed or posted."

    /// Nil for a local branch, or a merged or closed pull request.
    static func of(id: String, number: Int, state: String, testing: Bool, tested: TestReport?, now: Date) -> Testing? {
        guard number > 0, state != "merged", state != "closed" else { return nil }
        let report = tested.map { Report(head: "The assistant tested " + ($0.commit.isEmpty ? "it" : $0.commit) + " " + Words.ago($0.time, now: now), text: $0.text, problem: $0.problem) }
        if testing { return Testing(running: "Testing…", report: report) }
        return Testing(offer: Offer(label: tested == nil ? "Test it" : "Test it again", primary: true, action: Action(type: "pr.test", pr: id), done: "The assistant is testing it", picks: true),
                       report: report)
    }
}

/// Something the owner can do to the pull request as a whole.
struct Offer: Equatable, Sendable {
    var label: String
    var primary = true
    var confirm: Confirm?
    var action: Action
    /// Said when the server took it.
    var done: String?
    /// Where the app goes afterwards.
    var then: Place?
    /// It starts the assistant: the choice of who does it is joined to the button, as one control.
    var picks = false
}

/// What a reviewer asked to change, as plain text: who and when, the review's words, and each open conversation.
struct ChangesAsked: Equatable, Sendable {
    var person: String
    var time: String
    var summary: String
    var link: OutLink?
    var threads: [AskedThread]

    static func of(_ s: Snapshot, _ p: PullRequest, now: Date, there: String) -> ChangesAsked? {
        guard let a = p.changesAsked else { return nil }
        let out = { (link: String) in link.hasPrefix("https://") ? OutLink(label: "Open on " + there, link: link) : nil }
        return ChangesAsked(person: s.person(a.person), time: Words.ago(a.time, now: now), summary: a.summary.trimmingCharacters(in: .whitespacesAndNewlines), link: out(a.link),
                     threads: a.threads.map { t in
                         AskedThread(id: t.id, place: t.place, code: t.code,
                                     comments: t.comments.map { AskedComment(person: s.person($0.person), time: Words.ago($0.time, now: now), text: $0.text.trimmingCharacters(in: .whitespacesAndNewlines)) },
                                     link: out(t.link))
                     })
    }
}

/// One open conversation: where, the code it is on (each line with its mark), what was said, and the way to it on the code host.
struct AskedThread: Equatable, Sendable, Identifiable {
    var id: String
    var place: String
    var code: String
    var comments: [AskedComment]
    var link: OutLink?
}

struct AskedComment: Equatable, Sendable {
    var person: String
    var time: String
    var text: String
}

struct ChangesPage: Equatable, Sendable {
    var id = ""
    /// "LAN-198 · Address autocomplete": the task it belongs to, and the way there.
    var task: Lead?
    /// At the top: the ticket it is for, to its task and the tracker, with the task's title; nil for none.
    var ticket: TicketLine?
    var title = ""
    var badge = ""
    /// "lantern/web #388 · main ← agent/LAN-198"
    var name = ""
    var baseWarning = ""
    /// "Reviewers: Priya Raman commented"
    var reviewers = ""
    /// "Bots: review-bot approved · not a person's review": a bot's word, apart and quiet; empty when none said one.
    var bots = ""
    /// Under the title: why it cannot be merged yet, and what the fix of a conflict is doing, said calmly.
    var actionNotes: [String] = []
    /// Under the title, in one row: merge, fix the conflict, push the fix, close.
    var actions: [Offer] = []
    /// The other pull requests of the same task; empty when this is the only one.
    var siblings: [Sibling] = []

    var publish: Publish?

    /// While the assistant has it in its hands: what happens now. Then there is no turn line.
    var plaque: Plaque?
    var turn = Turn("idle")
    var turnText = ""
    var wrong = false
    var askFix: Offer?
    /// Nothing is written yet: the plaque is the whole page.
    var bare = false

    var description = ""
    /// The commits, newest first: the folder's, the ones not pushed yet first, or without a folder the code host's.
    /// commitsTitle is "12 commits"; commitsNote says how many wait to be pushed; commitsMore says only the latest are shown.
    var commits: [CommitLine] = []
    var commitsTitle = ""
    var commitsNote = ""
    var commitsMore = ""
    var checks: [CheckRow] = []
    var checksEmpty = ""
    /// "2 failing", "all passed": the checks in two words.
    var checksNote = ""
    var checksWrong = false
    /// The checks were asked to run again, or run now: the line pulses quietly.
    var checksRunning = false
    /// "Test it" and the assistant's last report on the tests; nil for a local branch.
    var testing: Testing?
    var testsLine: String?
    var testsFailed = false

    /// Comments of reviewers that wait for a reply, named in one line each.
    /// Comments of reviewers that wait for a reply, in the order of the code: file by file, line by line.
    var openThreads: [ThreadLine] = []
    /// "4 open comments · waiting for your reply": above the `openThreads`, each named with who wrote it; "next ›" goes through the placed ones.
    var commentsLine = ""
    /// How many open comments each file has; `commentsIn` counts a folder too.
    var commentCounts: [String: Int] = [:]
    var onlyLocal = false
    /// Said above the code: how to comment, on a branch nobody has commented yet.
    var hint: String?
    /// "1 answered comment is hidden." with the button that shows or hides it.
    var settled = ""
    var settledButton = ""
    /// Said in place of the code when there is none to show.
    var noCode: String?
    var files: [DiffFile] = []
    var threads: [ThreadBox] = []
    var notes: [NoteBox] = []
    /// What a comment on a line can become here.
    var editor = Editor()

    /// What stands at the bottom: words first, then the buttons.
    var bottomNotes: [String] = []
    var offers: [Offer] = []
    var approveDisabled = false

    /// The way to the pull request on its code host: "Open on github.com"; nil without a secure address.
    var hostLink: OutLink?
    /// Asking colleagues for a review; nil where nobody can be asked.
    var askReview: ReviewAsk?
    /// The tab of tests beside the changes, when the pull request belongs to a task.
    var tests: TestsTab?
    /// What the latest reviewer who asked for changes asked, all of it; nil when nobody asks.
    var asked: ChangesAsked?

    /// The open comments at a path: on the file itself, or anywhere under a folder. For the file tree's counts.
    func commentsIn(_ path: String) -> Int {
        let folder = (path.hasSuffix("/") ? String(path.dropLast()) : path) + "/"
        return commentCounts.reduce(0) { $0 + ($1.key == path || $1.key.hasPrefix(folder) ? $1.value : 0) }
    }

    static let changesTab = "Changes"
    static let testsTab = "Tests"
}

/// A way out of the app: the words, and the secure address it opens.
struct OutLink: Equatable, Sendable {
    var label: String
    var link: String
}

/// Asking colleagues to review a pull request, under the owner's name.
struct ReviewAsk: Equatable, Sendable {
    var pr: String
    /// "Ask someone else" when there are reviewers already.
    var button: String
    var title = "Ask for a review"
    /// "Checkout rewrite — lantern/web #388"
    var header: String
    var label: String
    var placeholder: String
    /// People who reviewed in this repository before: the login, and the name shown.
    var known: [Known] = []
    var note: String
    var yes = "Ask them"
    var done = "Asked for a review"

    static let knownTitle = "Reviewed here before:"

    struct Known: Equatable, Identifiable, Sendable {
        var login: String
        var name: String
        var id: String { login }
    }

    /// Nil without names.
    func action(text: String) -> Action? {
        let words = text.trimmingCharacters(in: .whitespacesAndNewlines)
        return words.isEmpty ? nil : Action(type: "pr.addReviewers", text: words, pr: pr)
    }

    /// The box with one more name put at its end.
    static func adding(_ login: String, to text: String) -> String {
        (text.trimmingCharacters(in: .whitespacesAndNewlines) + " " + login).trimmingCharacters(in: .whitespaces)
    }
}

/// What is known of a pull request's tests: on the code host, the assistant's own, and the ways clicked through in the app.
struct TestsTab: Equatable, Sendable {
    var checks: [CheckRow] = []
    var checksEmpty = ""
    var own: String?
    var ownFailed = false
    var ownNotes: [String] = []
    var ownEmpty = ""
    var scenarios: [ScenarioRow] = []
    var scenariosEmpty = ""

    static let checksTitle = "Checks on the code host"
    static let ownTitle = "The assistant's own tests"
    static let scenariosTitle = "Clicked through in the app"
    static let stepsTitle = "Steps and what to expect"
    static let expectedTitle = "Expected:"
    static let lastRunTitle = "The last run:"

    struct ScenarioRow: Equatable, Identifiable, Sendable {
        var id: String
        var title: String
        var glyph: String
        /// passed, failed, running, plain: the colour of the glyph.
        var tone: String
        /// "✓ passed 2 hours ago", the target and the reason.
        var meta: [String]
        var error = ""
        var steps: [String]
        var expected: [String]
        /// The steps of the last run, each with whether it went well.
        var lastRun: [Scenario.Run.Step] = []
    }

    private static let run = ["passed": ("✓", "passed", "passed"), "failed": ("✕", "failed", "failed"),
                              "running": ("●", "running", "is being recorded since"), "signin": ("○", "failed", "stopped at a sign-in page")]

    init(_ s: Snapshot, _ p: PullRequest, _ t: WorkTask?, checks: [CheckRow], now: Date) {
        self.checks = checks
        if checks.isEmpty { checksEmpty = p.number > 0 ? "No checks ran for this pull request." : "They start when the pull request is published." }
        if let t, let words = Names.tests[t.tests] {
            own = words
            ownFailed = t.tests == "failed"
            ownNotes = t.notes
        } else {
            ownEmpty = "The assistant has not run tests for this task yet."
        }
        scenarios = (s.uiScenarios[p.task] ?? []).map { sc in
            let last = sc.runs.max { (Words.date($0.started) ?? .distantPast) < (Words.date($1.started) ?? .distantPast) }
            let (glyph, tone, word) = last.map { Self.run[$0.status] ?? ("○", "plain", $0.status) } ?? ("○", "plain", "not run yet")
            return ScenarioRow(id: sc.id, title: sc.title, glyph: glyph, tone: tone,
                               meta: [last.map { "\(word) " + Words.ago($0.started, now: now) } ?? word, sc.target, sc.reason].filter { !$0.isEmpty },
                               error: last?.error ?? "", steps: sc.steps, expected: sc.expected, lastRun: last?.steps ?? [])
        }
        if scenarios.isEmpty { scenariosEmpty = "No scenarios for this task yet." }
    }
}

/// One commit, newest first; note is "not pushed · 5 min ago" while only the local folder has it, else who and when.
/// link opens the commit on the code host; empty when it has none.
struct CommitLine: Equatable, Identifiable, Sendable {
    var hash: String
    var title: String
    var note: String
    var unpushed = false
    var link = ""
    var id: String { hash }
}

/// An approved branch: publishing is the owner's, so the page hands over the command; toPush says how many commits it sends.
struct Publish: Equatable, Identifiable, Sendable {
    var words: String
    var command: String
    var toPush: String
    var id: String { command }

    init?(_ p: PullRequest) {
        guard p.approved, !p.publish.isEmpty else { return nil }
        words = "You approved “\(p.title)”. Publishing is yours: run this in a terminal"
            + (p.number != 0 ? "; its pull request picks the new commits up." : ", then open the pull request on the code host.")
        command = p.publish
        toPush = toPushLine(p.toPush)
    }
}

struct Sibling: Equatable, Identifiable, Sendable {
    var id: String
    /// "Code", "Docs"
    var kind: String
    var repo: String
    var badge: String
    var current: Bool
}

struct Plaque: Equatable, Sendable {
    var title: String
    var text: String
    /// The assistant waits for an answer that is given on Home.
    var answer = false
}

struct CheckRow: Equatable, Identifiable, Sendable {
    var glyph: String
    var name: String
    /// "passed", "failed", "running"
    var state: String
    var failed = false
    /// Why it failed, without a trip to the code host.
    var why = ""
    var id: String { name }
}

/// One open comment, named in one line. `placed`: it stands under a line of the changes shown here; one that does not is named above the code with its link.
struct ThreadLine: Equatable, Identifiable, Sendable {
    var id: String
    var file: String
    var text: String
    var line = 0
    var placed = true
    var link: OutLink?
}

/// What a reviewer said under a line, and what can be answered.
struct ThreadBox: Equatable, Identifiable, Sendable {
    var id: String
    var file: String
    var line: Int
    var who: String
    var when: String
    var text: String
    /// What was said before `text`, from the start of the conversation.
    var earlier: [AskedComment] = []
    var open = false
    /// The reply the assistant drafted, with the sentence that introduces it.
    var draft = ""
    var draftNote = ""
    /// For a comment that is settled: what became of it.
    var closed = ""
    /// Said next to the buttons when no reply is drafted.
    var noDraft = ""
    /// The label of the button that opens a box for the owner's own reply.
    var replyLabel = "Reply myself"
    var placeholder = ""
    /// The comment can be handed to the assistant of the pull request's task.
    var canHand = false
    var canSkip = false
    var skipDone: String?
    /// Said before a reply is posted, and after.
    var publishLines: [String] = []
    var publishDone: String?
    /// The drafted reply speaks of a fix not pushed yet: its one button pushes the fix and posts the reply together.
    var pushFix = false
}

/// What the owner wrote under a line.
struct NoteBox: Equatable, Identifiable, Sendable {
    var id: String
    var file: String
    var line: Int
    var side: String
    /// For a comment meant for colleagues: "For reviewers · posted on the code host · 3 hours ago".
    var forReviewers = ""
    var text: String
    /// A dialogue with the assistant, oldest first.
    var said: [Said] = []
    var answering = false
    var resolved = false
    /// The first words of a resolved dialogue, for the one line it folds to.
    var short = ""

    struct Said: Equatable, Sendable {
        var mine: Bool
        var who: String
        var when: String
        var text: String
    }
}

/// What a new comment on a line can become.
struct Editor: Equatable, Sendable {
    var placeholder = ""
    var hint = ""
    /// A question for the assistant, answered under the line: a note on a local branch, pr.ask once published.
    var discuss = ""
    var discussDone: String?
    /// A comment for colleagues on the code host, the button saying which.
    var comment = ""
    var commentDone: String?
    /// Where a posted comment goes, for the question before posting; empty when nothing is posted yet.
    var there = ""
    /// Why the comment cannot be posted yet, said instead of posting; empty when it can.
    var notYet = ""
    var onlyLocal = false
    var task = ""
    /// The button the page expects.
    var first = ""
}

extension ChangesPage {
    private static let noteStates = ["new": "the assistant is on it", "fixed": "fixed", "answered": "answered", "resolved": "resolved",
                                     "posted": "posted on the code host", "waiting": "posted when you publish this"]
    private static let checkWords = ["ok": "passed", "fail": "failed", "running": "running"]

    /// Nil when the pull request is not there any more.
    init?(_ s: Snapshot, id: String, changes: Changes?, showSettled: Bool = false, thread: String? = nil, now: Date) {
        guard let p = s.pullRequests.first(where: { $0.id == id }) else { return nil }
        let v = s.derived.prs[id] ?? TurnView()
        let t = s.tasks.first { $0.key == p.task }
        let siblings = p.task.isEmpty ? [p] : s.pullRequests.filter { $0.task == p.task } // without a task a pull request stands alone
        let own = s.isOwn, local = p.number == 0
        let there = p.host.isEmpty ? "the code host" : p.host
        let name = Names.pullRequest(p)
        func badge(_ x: PullRequest) -> String { x.number == 0 ? "Local" : Names.states[x.state] ?? "" }

        self.id = id
        if !p.task.isEmpty { task = Lead(label: p.task + (t.map { " · " + $0.title } ?? ""), to: .task(p.task)) }
        ticket = TicketLine(s, id: p.id, task: p.task)
        title = p.title
        self.badge = badge(p)
        self.name = name + " · " + Names.branches(base: p.base, head: p.head)
        baseWarning = p.baseWarning
        reviewers = p.reviewers.isEmpty ? "" : "Reviewers: " + s.reviewers(p)
        bots = ChangesPage.botsLine(p)
        if siblings.count > 1 {
            self.siblings = siblings.map { Sibling(id: $0.id, kind: $0.kind.prefix(1).uppercased() + $0.kind.dropFirst(), repo: $0.repo, badge: badge($0), current: $0.id == id) }
        }
        onlyLocal = local
        if p.link.hasPrefix("https://") { hostLink = OutLink(label: "Open on " + there, link: p.link) }
        asked = ChangesAsked.of(s, p, now: now, there: there)
        if p.number > 0, p.state != "draft", p.state != "merged" {
            let silent = Set(p.reviewers.filter { $0.verdict == "silent" }.map(\.person))
            var seen = Set<String>(), known: [String] = []
            for x in s.pullRequests where x.repo == p.repo {
                for r in x.reviewers where !seen.contains(r.person) { seen.insert(r.person); known.append(r.person) }
            }
            askReview = ReviewAsk(pr: id, button: p.reviewers.isEmpty ? "Ask for a review" : "Ask someone else", header: p.title + " — " + name,
                                  label: own ? "Their logins on \(there)" : "Who should review it",
                                  placeholder: own ? "Logins, separated by spaces" : "First names or logins",
                                  known: known.filter { !silent.contains($0) }.prefix(8).map { ReviewAsk.Known(login: $0, name: s.person($0)) },
                                  note: "They are asked under your name. Nobody is guessed: a name \(there) does not know is refused.")
        }

        let failed = p.checks.filter { $0.state == "fail" }
        if v.turn == "assistant" {
            plaque = Self.plaque(s, p, t, now)
        } else {
            turn = Turn(v.turn)
            turnText = Turn.line(v, now: now) + (v.mergeBlock.isEmpty ? "" : " · " + v.mergeBlock)
            wrong = v.turn == "problem"
            if !failed.isEmpty, !p.task.isEmpty {
                let what = failed.map { "the check “\($0.name)” fails" + ($0.detail.isEmpty ? "" : ": " + $0.detail) }.joined(separator: "; ")
                askFix = Offer(label: "Ask the assistant to fix it", primary: false,
                               action: Action(type: "task.message", task: p.task, text: "On \(name) \(what) Find the cause and fix it."), done: "Sent to the assistant")
            }
        }

        publish = Publish(p)

        var files: [DiffFile]?
        if case .files(let got) = changes { files = got }
        if v.turn == "assistant", files?.isEmpty ?? true { bare = true; return }

        description = p.description
        commits = (p.commits.isEmpty ? p.history : p.commits).map {
            CommitLine(hash: $0.hash, title: $0.title,
                       note: ($0.unpushed ? "not pushed · " : "") + [$0.author, $0.time.isEmpty ? "" : Words.ago($0.time, now: now)].filter { !$0.isEmpty }.joined(separator: " · "),
                       unpushed: $0.unpushed, link: $0.link)
        }
        commitsTitle = commitCount(p)
        commitsNote = toPushLine(p.toPush)
        commitsMore = p.commits.isEmpty && p.historyCount > p.history.count ? "The latest \(p.history.count) are shown." : ""
        checks = p.checks.map { CheckRow(glyph: Names.checkGlyphs[$0.state] ?? "○", name: $0.name, state: Self.checkWords[$0.state] ?? $0.state,
                                         failed: $0.state == "fail", why: $0.state == "fail" ? $0.detail : "") }
        checksEmpty = !checks.isEmpty ? "" : local ? "They start when it is published." : "No checks ran on the code host."
        checksNote = p.rerunning ? "asked to run again" : !failed.isEmpty ? "\(failed.count) failing" : p.checks.contains { $0.state == "running" } ? "running" : !p.checks.isEmpty ? "all passed"
            : local ? "start when it is published" : p.checksState == "unknown" ? "not readable with this token" : "none ran"
        checksWrong = !failed.isEmpty && !p.rerunning
        checksRunning = p.rerunning || p.checksState == "running"
        if let t, let words = Names.tests[t.tests] { testsLine = words; testsFailed = t.tests == "failed" }
        if !p.task.isEmpty { tests = TestsTab(s, p, t, checks: checks, now: now) }

        let notes = s.lineNotes.filter { $0.pr == id }, threads = s.reviewerThreads.filter { $0.pr == id }
        // open comments in the order of the code: file by file as the changes list them, line by line
        let order = (files ?? []).map(\.name)
        func onShownLine(_ th: ReviewerThread) -> Bool {
            th.line > 0 && (files ?? []).contains { f in f.name == th.file && f.lines.contains { $0.kind != "del" && $0.new == th.line } }
        }
        let open = threads.filter { $0.status == "open" }.enumerated().sorted { a, b in
            let fa = order.firstIndex(of: a.element.file) ?? Int.max, fb = order.firstIndex(of: b.element.file) ?? Int.max
            return fa != fb ? fa < fb : a.element.line != b.element.line ? a.element.line < b.element.line : a.offset < b.offset
        }.map(\.element)
        openThreads = open.map {
            ThreadLine(id: $0.id, file: $0.file, text: s.person($0.person) + ": " + $0.text, line: $0.line, placed: onShownLine($0),
                       link: $0.link.hasPrefix("https://") ? OutLink(label: "Open on " + there, link: $0.link) : nil)
        }
        commentsLine = open.isEmpty ? "" : (open.count == 1 ? "1 open comment" : "\(open.count) open comments") + " · waiting for your reply"
        commentCounts = Dictionary(open.map { ($0.file, 1) }, uniquingKeysWith: +)

        // What is settled (a resolved note, a reviewer's comment that got its answer) stays out of the code until the owner asks for it.
        let settledNotes = notes.filter { $0.status == "resolved" }.count, settledThreads = threads.filter { $0.status != "open" }.count
        let settled = settledNotes + settledThreads
        if settled > 0 {
            self.settled = [settledNotes > 0 ? "\(settledNotes) resolved" : "", settledThreads > 0 ? "\(settledThreads) answered" : ""].filter { !$0.isEmpty }.joined(separator: " and ")
                + (settled == 1 ? " comment is " : " comments are ") + (showSettled ? "shown." : "hidden.")
            settledButton = showSettled ? (settled == 1 ? "Hide it" : "Hide them") : (settled == 1 ? "Show it" : "Show them")
        }
        self.notes = notes.filter { showSettled || $0.status != "resolved" }.map { Self.note($0, now) }
        // a link to one comment shows it whatever its state
        self.threads = threads.filter { showSettled || $0.status == "open" || $0.id == thread }.map { Self.thread($0, s, p, there, now) }

        switch changes {
        case nil, .loading?: break
        case .failed?: noCode = "The changes could not be loaded."
        case .files(let got)?:
            self.files = got
            if got.isEmpty {
                noCode = p.state == "draft" && !p.yours ? "The assistant has not written anything here yet. The changes appear as soon as it has."
                    : "This pull request has no changes to show."
            } else if local, notes.isEmpty {
                hint = "Tap any line to comment on it. The assistant answers under the line."
            }
        }

        // Both, always, the button saying where the words go: a comment posted on the code host, or a question the assistant answers under
        // the line, task or not. On a local branch only the assistant can answer yet, so asking it comes first.
        editor = Editor(placeholder: "Your comment, or a question for the assistant", discuss: "Ask the assistant", onlyLocal: local, task: p.task)
        if local {
            // with one's own data the owner publishes the branch, so nothing can wait to be posted with it
            if own {
                editor.comment = "Post on \(there)"
                editor.notYet = "This branch is not published yet. Publish it first, then post your comment on \(there)."
            } else {
                editor.comment = "Post on \(there) with the branch"
                editor.commentDone = "Kept. It is posted when you publish this branch"
            }
            editor.first = editor.discuss
        } else {
            editor.comment = "Post on \(there)"
            editor.commentDone = own ? "Your comment is posted" : nil
            editor.there = there
            editor.first = editor.comment
        }

        // a local branch, or new commits of a published one
        func toApprove(_ x: PullRequest) -> Bool { x.state == "ready" || x.unpublished == "ready" }
        let ready = siblings.filter(toApprove)
        let unfixed = siblings.reduce(0) { $0 + (s.derived.prs[$1.id]?.unfixedNotes ?? 0) }
        if unfixed > 0 { bottomNotes.append(unfixed == 1 ? "The assistant is still fixing one note." : "The assistant is still fixing \(unfixed) notes.") }
        if toApprove(p), p.approved { bottomNotes.append("You approved this; the command to publish it is above.") }
        if p.toPush > 0 { bottomNotes.append(toPushLine(p.toPush)) }
        if toApprove(p), !p.approved, !p.task.isEmpty {
            approveDisabled = unfixed > 0
            let approve = Action(type: "task.approve", task: p.task)
            // the app publishes nothing, with the test data as with one's own: the yes is recorded and the command to push is handed over
            offers.append(Offer(label: "Approve", confirm: Confirm(
                title: "Approve these changes?",
                lines: ["The app pushes nothing. After your yes you get the exact command to publish the branch yourself."]
                    + ready.map { "• \($0.title) — \($0.repo), \(Names.branches(base: $0.base, head: $0.head))" },
                yes: "Approve"), action: approve, then: .task(p.task)))
        }
        // a published pull request has its actions in one row under the title; a local branch keeps its ways at the bottom
        if p.number > 0 {
            testing = Testing.of(id: p.id, number: p.number, state: p.state, testing: p.testing, tested: p.tested, now: now)
            let top = s.pullActions(p, now: now, more: [Snapshot.rerunning(p), testing?.offer].compactMap { $0 })
            actionNotes = top.notes + (testing.map { $0.running.isEmpty ? [] : [$0.running] } ?? [])
            actions = top.offers
            return
        }
        for way in [s.merging(p)] + s.fixingConflict(p, now: now).map(Optional.some) {
            switch way {
            case .offer(let offer): offers.append(offer)
            case .note(let note): bottomNotes.append(note)
            case nil: break
            }
        }
    }

    /// One plaque that says the assistant has it and what exactly happens now:
    /// the running agent, a question it waits on, or its place in the queue.
    private static func plaque(_ s: Snapshot, _ p: PullRequest, _ t: WorkTask?, _ now: Date) -> Plaque {
        if let agent = s.agents.first(where: { $0.task == p.task }) {
            return Plaque(title: "The assistant is working on this", text: agent.text + " · " + Words.span(agent.since, now: now))
        }
        if let question = s.questions.first(where: { $0.task == p.task && $0.status == "open" }) {
            return Plaque(title: "The assistant waits for your answer", text: question.text, answer: true)
        }
        if let queued = s.queue.first(where: { $0.task == p.task }) {
            return Plaque(title: "The assistant has this in its queue", text: queued.text)
        }
        let last = t?.steps.last
        return Plaque(title: "The assistant has not finished this",
                      text: last.map { "Last: \($0.text) · \(Words.ago($0.time, now: now))" } ?? "Nothing is running for it right now.")
    }

    private static func thread(_ th: ReviewerThread, _ s: Snapshot, _ p: PullRequest, _ there: String, _ now: Date) -> ThreadBox {
        let own = s.isOwn, who = s.person(th.person)
        var box = ThreadBox(id: th.id, file: th.file, line: th.line, who: who, when: Words.ago(th.time, now: now), text: th.text)
        box.earlier = th.earlier.map {
            AskedComment(person: s.person($0.person), time: Words.ago($0.time, now: now), text: $0.text.trimmingCharacters(in: .whitespacesAndNewlines))
        }
        box.publishLines = ["It will be posted in the thread on \(there), under your name."]
        box.publishDone = own ? "Your reply is posted" : nil
        guard th.status == "open" else {
            box.closed = th.status == "published" ? "You published: " + th.ownerReply : th.status == "skipped" ? "You decided not to reply."
                : "You already replied: " + th.ownerReply
            return box
        }
        box.open = true
        box.placeholder = "Your reply to " + who
        if !th.draftReply.isEmpty {
            box.draft = th.draftReply
            box.draftNote = "The assistant drafted this reply:"
            box.canSkip = true
            if th.fixPending { // the reply goes out only with the push of its fix
                box.pushFix = true
                box.draftNote = "The assistant drafted this reply · fix not pushed yet"
                box.publishLines = ["The fix is pushed to \(p.head.isEmpty ? "the pull request's branch" : p.head), then the reply is posted on \(there), under your name."]
                box.publishDone = own ? "The fix is pushed and your reply is posted" : nil
            }
        } else {
            box.replyLabel = "Reply"
            box.canHand = !p.task.isEmpty
            box.canSkip = true
            box.skipDone = "Left unanswered until somebody writes there again"
        }
        return box
    }

    private static func note(_ n: LineNote, _ now: Date) -> NoteBox {
        var box = NoteBox(id: n.id, file: n.file, line: n.line, side: n.side, text: n.text)
        if n.status == "posted" || n.status == "waiting" { // the owner's own comment for colleagues, not a note for the assistant
            box.forReviewers = "For reviewers · \(noteStates[n.status] ?? n.status) · \(Words.ago(n.time, now: now))"
            return box
        }
        let said = n.messages.isEmpty ? [LineNote.Message(from: "owner", text: n.text, time: n.time)] : n.messages
        box.said = said.map { NoteBox.Said(mine: $0.from == "owner", who: $0.from == "owner" ? "You" : "Assistant", when: Words.ago($0.time, now: now), text: $0.text) }
        box.answering = n.status == "new"
        box.resolved = n.status == "resolved"
        box.short = n.text.count > 90 ? n.text.prefix(90) + "…" : n.text
        return box
    }
}

extension ChangesPage {
    /// What automation accounts approved or asked for, in one quiet line: no
    /// person's review, so never "Approved". Empty when no bot said either.
    static func botsLine(_ p: PullRequest) -> String {
        let said = p.bots.filter { $0.verdict == "approved" || $0.verdict == "changes" }
        if said.isEmpty { return "" }
        return "Bots: " + said.map { $0.person + ($0.verdict == "approved" ? " approved" : " asked for changes") }.joined(separator: ", ") + " · not a person's review"
    }
}
