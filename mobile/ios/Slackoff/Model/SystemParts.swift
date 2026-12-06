// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The parts of the System page that belong to one's own data: the code hosts
// connected with a token, what the owner gave the assistant to know, what it
// learned from the repositories, and how it answers. In the words of the
// browser client (own.js, setup.js, knowing.js, learning.js, pages.js).

import Foundation

/// A code host connected here with a token of the owner's: GitHub or GitLab.
struct CodeHost: Equatable, Identifiable, Sendable {
    var id: String
    var name: String
    /// The note, how long is left, and the address.
    var text: String
    var warn: Bool
    var connected: Bool
    /// A token that ended asks at once: the form is open.
    var asking: Bool
    /// "Change the token" or "Connect GitHub"
    var openLabel: String
    /// The host has an address of its own, and the one known so far.
    var asksAddress: Bool
    var address: String
    var tokenPlaceholder: String
    var connectLabel: String
    var connectDone: String
    var disconnect: Confirm
    var disconnectDone: String
    /// How a token is made; the page of the host where that is done, when it is known.
    var how: String
    var howLink: String?
    var howLinkLabel = "Open that page"
    var more: [More] = []

    /// A fold below the help: its title and what is in it.
    struct More: Equatable, Sendable {
        var title: String
        var text: String
    }

    static let title = "Code hosts"
    static let addressLabel = "Address"
    static let addressPlaceholder = "gitlab.com"
    static let disconnectLabel = "Disconnect"
    static let ids: Set<String> = ["github", "gitlab"]

    static let kept = " Everything works right after you connect. The app keeps the token encrypted and never shows it again."
    private static func withIt(_ writes: String, _ readOnly: String) -> String {
        "It reads your pull requests and the reviews asked of you. It writes only when you click and confirm: " + writes + " No agent can use the token. " + readOnly
    }

    init(_ a: Access, now: Date) {
        id = a.id
        name = a.name
        connected = a.status == "ok" || a.status == "expiring"
        asking = a.status == "expired"
        warn = a.status == "expired" || a.status == "expiring"
        address = a.address.hasPrefix("https://") ? String(a.address.dropFirst(8)) : a.address
        text = a.note + (a.status == "expiring" && !a.expires.isEmpty ? " " + Words.span(a.expires, now: now) + " left." : "")
            + (connected && !a.address.isEmpty ? " At " + address + "." : "")
        openLabel = connected ? "Change the token" : "Connect " + a.name
        asksAddress = a.asks == "address"
        tokenPlaceholder = "Paste a \(a.name) token"
        connectLabel = "Connect " + a.name
        connectDone = a.name + " is connected"
        disconnect = Confirm(title: "Disconnect \(a.name)?",
                             lines: ["The saved token is deleted from this machine. The token itself stays valid on \(a.name) until you delete it there."], yes: "Disconnect")
        disconnectDone = a.name + " is disconnected"
        if a.id == "gitlab" {
            how = "On GitLab open your picture, Edit profile, Personal access tokens, and add a token with the api scope. "
            howLink = Self.gitlabTokens(address)
            more = [More(title: "What the app does with it", text: Self.withIt("a reply, a comment, a review, a request for reviewers or a merge. All of these need the api scope.",
                                                              "With the read_api scope alone everything is still shown, and each button says what the token lacks. Merge requests are shown here as pull requests.")),
                    More(title: "Which address to type", text: "The one you see in the browser when you open your company's GitLab, up to the first slash. Leave the field empty for gitlab.com. The token is sent to that address and nowhere else.")]
        } else {
            how = "On GitHub open Settings, Developer settings, Personal access tokens and make a fine-grained token for the repositories you work in, with these permissions: Pull requests, read and write; Contents, read and write; Commit statuses, read. "
            howLink = "https://github.com/settings/personal-access-tokens"
            more = [More(title: "What the app does with it", text: Self.withIt("a reply, a comment, a review, a request for reviewers (these need Pull requests, read and write) or a merge (this needs Contents, read and write).",
                                                              "With a token that may only read, everything is still shown, and each button says what the token lacks.")),
                    More(title: "About checks in private repositories", text: "GitHub does not let a fine-grained token read the single checks of a private repository. Such a pull request shows “checks not readable” here, or only the overall result. A classic token with the repo scope reads them and can do everything above as well.")]
        }
    }

    /// What follows the link of the how.
    static let afterLink = "." + kept

    /// The page of a GitLab where its tokens are made, for the address typed so far.
    static func gitlabTokens(_ typed: String) -> String? {
        var at = typed.trimmingCharacters(in: .whitespaces)
        while at.hasSuffix("/") { at.removeLast() }
        if at.isEmpty { at = "gitlab.com" }
        guard at.range(of: #"^(https://)?[a-z0-9.-]+(:\d+)?(/[\w./-]*)?$"#, options: [.regularExpression, .caseInsensitive]) != nil else { return nil }
        return (at.hasPrefix("https://") ? at : "https://" + at) + "/-/user_settings/personal_access_tokens"
    }

    /// Nil without a token. The token travels once and is forgotten here whatever the answer is.
    func connect(secret: String, address typed: String) -> Action? {
        let token = secret.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !token.isEmpty else { return nil }
        var a = Action(type: "integration.connect", id: id)
        a.secret = token
        a.address = asksAddress ? typed.trimmingCharacters(in: .whitespaces) : ""
        return a
    }

    var disconnectAction: Action { Action(type: "integration.disconnect", id: id) }
}

/// What the owner gave the assistant to know: archives of their own notes, kept as files on the server's machine.
struct KnowledgeBox: Equatable, Sendable {
    /// "1 file", "3 files" or "no files yet", after "Knowledge" on the closed fold.
    var files: String
    var archives: [Row]
    /// "Choose a file", filled when nothing was given yet.
    var chooseFirst: Bool
    var reading: String?
    /// "Let the assistant read it" or "Read it again"; nil while it reads or with nothing to read.
    var read: CardButton?
    var readPrimary = false
    var problem: String?
    var summary: String?
    var summaryNote = ""
    var stale: String?
    var pretend: Bool
    var maxUpload: Int
    /// The folder of notes on the server's machine, when one is connected.
    var folder: FolderRow?

    /// A folder of notes, read and never changed: where it is, when it was read, and a way to read it again.
    struct FolderRow: Equatable, Sendable {
        var path: String
        var text: String
        var problem: String?
        /// "Read the folder again"; nil while it is read.
        var sync: CardButton?
        var syncing: String?
        /// "Main folders: notes/projects, notes/decisions"; nil when none is marked.
        var main: String?
        var disconnect: CardButton?
    }

    struct Row: Equatable, Identifiable, Sendable {
        var id: String
        var name: String
        var text: String
        var remove: CardButton
    }

    static let title = "Knowledge"
    static let choose = "Add file"
    /// Where this phone remembers whether the fold was left open.
    static let key = "knowledgeOpen"
    static let unpacking = "Unpacking…"
    static let stop = "Stop"
    static let summaryTitle = "What the assistant took from it"
    static let given = "The assistant can search it now"
    static let pretendDone = "With the test data the file is not uploaded"

    /// "1.8 MB", "12 KB", "300 bytes"
    static func size(_ n: Int) -> String {
        n >= 1 << 20 ? "\(Int((Double(n) / Double(1 << 20)).rounded())) MB" : n >= 1024 ? "\(Int((Double(n) / 1024).rounded())) KB" : "\(n) bytes"
    }

    private static func count(_ n: Int, _ one: String, _ many: String) -> String { "\(n) \(n == 1 ? one : many)" }

    init(_ k: Knowledge, _ s: Snapshot, now: Date) {
        pretend = k.pretend
        maxUpload = k.maxUpload
        let has = !k.archives.isEmpty
        files = has ? Self.count(k.archives.count, "file", "files") : "no files yet"
        if let f = k.folder {
            let a = k.archives.first { !$0.folder.isEmpty }
            folder = FolderRow(
                path: f.path,
                text: (a.map { Self.count($0.files, "file", "files") + " · " } ?? "") + (f.readAt.isEmpty ? "not read yet" : "read " + Words.ago(f.readAt, now: now))
                    + (f.every > 0 ? " · read again every \(f.every) minutes; never changed" : ""),
                problem: f.problem.isEmpty ? nil : "▲ " + f.problem,
                sync: k.syncing || k.reading ? nil : CardButton(label: "Read the folder again", does: .send(Action(type: "knowledge.sync")), done: "Reading the folder…"),
                syncing: k.syncing ? "Reading the folder…" : nil,
                main: k.main.isEmpty ? nil : "Main folders: " + k.main.joined(separator: ", "),
                disconnect: a.map { a in
                    CardButton(label: "Disconnect", does: .send(Action(type: "knowledge.remove", id: a.id)),
                               confirm: Confirm(title: "Disconnect this folder?", lines: ["The copy on this machine is deleted. Your folder itself is not touched."], yes: "Disconnect"),
                               done: "Disconnected")
                })
        }
        archives = k.archives.filter { $0.folder.isEmpty }.map { a in
            Row(id: a.id, name: a.name,
                text: (k.pretend ? "" : Self.count(a.files, "file", "files") + " · ") + Self.size(a.bytes) + " · added " + Words.ago(a.added, now: now)
                    + (a.skipped > 0 ? " · \(Self.count(a.skipped, "file was", "files were")) left out (not text, or too large)" : ""),
                remove: CardButton(label: "Remove", does: .send(Action(type: "knowledge.remove", id: a.id)),
                                   confirm: Confirm(title: "Remove “\(a.name)”?", lines: ["Its files are deleted from this machine, and the assistant no longer searches them."], yes: "Remove"),
                                   done: "Removed"))
        }
        chooseFirst = !has
        if has {
            if k.reading {
                reading = s.agents.first { $0.id == "knowledge" }?.text.nonEmpty ?? "The assistant is reading"
            } else {
                read = CardButton(label: k.summary.isEmpty ? "Let the assistant read it" : "Read it again", primary: k.summary.isEmpty || k.stale,
                                  does: .send(Action(type: "knowledge.read")))
                readPrimary = k.summary.isEmpty || k.stale
            }
        }
        if !k.problem.isEmpty { problem = "▲ " + k.problem }
        if !k.summary.isEmpty {
            summary = k.summary
            summaryNote = "written " + Words.ago(k.summaryAt, now: now)
            if k.stale { stale = "The files changed since this was written." }
        }
    }

    /// A problem to read opens the fold whatever was remembered.
    var opensByItself: Bool { problem != nil || folder?.problem != nil }

    /// With the test data only the name and size of a file are told.
    static func trying(name: String, bytes: Int) -> Action {
        var a = Action(type: "knowledge.try", text: name)
        a.bytes = bytes
        return a
    }

    /// Said when a file is larger than one upload may be; nil when it fits.
    func tooLarge(_ bytes: Int) -> String? { Self.tooLarge(bytes, most: maxUpload) }

    static func tooLarge(_ bytes: Int, most: Int) -> String? {
        most > 0 && bytes > most ? "This file is larger than \(Int((Double(most) / Double(1 << 20)).rounded())) MB" : nil
    }
}

/// What the assistant wrote down after studying the owner's repositories and reviews.
struct LearnedBox: Equatable, Sendable {
    /// Says that no folder with the repositories is connected, and how to connect it.
    var missing: String?
    var lead = "From your code, the review comments on it and your own Slack messages: how the code is written, what reviewers ask for, what not to copy, and how you write. The assistant follows these notes in every task, review and message. Correct them where they are wrong. What it reads goes to its provider, like the rest of its work."
    var studying: String?
    /// "Study my repositories and reviews" or "Study everything again"; nil while it studies.
    var study: CardButton?
    var notes: [NoteRow] = []

    struct NoteRow: Equatable, Identifiable, Sendable {
        var id: String
        var name: String
        /// "written 2 days ago", "you wrote this …", "not studied yet"
        var when: String
        var problem: String?
        var missing: String?
        var text: String
        var empty: String?
        var editLabel: String
        /// "Study again" or "Study"; nil while studying. With the owner's own words it asks first.
        var again: CardButton?

        func save(_ text: String) -> Action { Action(type: "learn.edit", id: id, text: text.trimmingCharacters(in: .whitespacesAndNewlines)) }
    }

    static let title = "What the assistant learned from your repositories"
    static let stop = "Stop"
    static let save = "Save"
    static let cancel = "Cancel"
    static let saved = "Saved"
    static let emptyNote = "Leave it empty to remove the note."

    init() {}

    /// The study and its notes; with no folder of repositories, the warning first, even before anything was learned.
    static func of(_ s: Snapshot, now: Date) -> LearnedBox? {
        let missing = ReposNote.of(s, "Study my repositories")
        guard s.learned != nil || missing != nil else { return nil }
        var box = s.learned.map { LearnedBox($0, now: now) } ?? LearnedBox()
        box.missing = missing
        return box
    }

    init(_ le: Learned, now: Date) {
        let all = le.notes, any = all.contains { !$0.text.isEmpty || !$0.problem.isEmpty }
        if !le.studying.isEmpty {
            studying = le.studying
        } else if !le.repos.isEmpty { // with no repository there is nothing to study; the notes are written by hand
            study = CardButton(label: any ? "Study everything again" : "Study my repositories and reviews", primary: !any, does: .send(Action(type: "learn.study")))
        }
        guard any || !le.studying.isEmpty || le.repos.isEmpty else { return }
        notes = all.map { n in
            let act = Action(type: "learn.study", id: n.id)
            return NoteRow(id: n.id, name: n.name,
                           when: !n.at.isEmpty ? (n.edited ? "you wrote this " : "written ") + Words.ago(n.at, now: now) : !n.problem.isEmpty ? "could not be studied" : "not studied yet",
                           problem: n.problem.isEmpty ? nil : "▲ " + n.problem, missing: n.missing.isEmpty ? nil : n.missing,
                           text: n.text, empty: n.text.isEmpty ? "Nothing is written here yet." : nil, editLabel: n.text.isEmpty ? "Write it myself" : "Edit",
                           again: !le.studying.isEmpty ? nil : CardButton(label: n.text.isEmpty ? "Study" : "Study again", does: .send(act),
                                                                         confirm: n.edited ? Confirm(title: "Study “\(n.name)” again?", lines: ["What you wrote here yourself is replaced by what the assistant finds."], yes: "Study again") : nil))
        }
    }
}

/// How long the assistant's answers are shown, kept on this phone, and the owner's own words about how it should answer.
struct AnswersBox: Equatable, Sendable {
    var full: Bool
    /// "Detailed answers · in your words: “…”"
    var summary: String

    static let title = "How the assistant answers"
    static let lengthLabel = "The length of the answers"
    static let short = "Short"
    static let detailed = "Detailed"
    static let note = "Short shows the first paragraph; the rest is one click away. Kept on this device."
    static let change = "Change"
    static let done = "Done"
    /// Where the phone keeps the choice: true only when the owner chose short answers.
    /// An older "fullAnswers" choice is not carried over, so answers are whole until chosen again.
    static let key = "shortAnswers"

    init(full: Bool, style: String) {
        self.full = full
        let own = style.trimmingCharacters(in: .whitespacesAndNewlines)
        summary = (full ? "Detailed answers" : "Short answers")
            + (own.isEmpty ? " · nothing in your own words yet" : " · in your words: “" + (own.count > 70 ? String(own.prefix(70)) + "…" : own) + "”")
    }
}

private extension String {
    var nonEmpty: String? { isEmpty ? nil : self }
}

/// One line above the input of the chat that changes the app, when the assistant changed the app's code: the owner applies it there.
/// After a press it says how it went. With one's own data only.
struct ApplyLine: Equatable, Sendable {
    var text: String
    /// The one button and what it asks, "apply" or "dismiss"; nil while it is applied, and after.
    var button: Press?

    struct Press: Equatable, Sendable {
        var label: String
        var does: String
    }

    private static let failed = ["build": "it did not build", "vet": "the checks failed", "tests": "the tests failed"]

    init(text: String, button: Press? = nil) {
        (self.text, self.button) = (text, button)
    }

    /// `turns`: how many turns the chat has; `pressed`: how many it had when the owner pressed Apply here, if the owner did.
    /// Nil when there is nothing to say: the test data, or no change and nothing pressed.
    init?(_ s: Snapshot, turns: Int, pressed: Int?) {
        let a = s.isOwn ? s.app.apply : nil
        // "Applied" shows until the chat goes on, or the code changes again
        let applied = pressed == turns && a?.state != "changed" && a?.state != "rolledBack"
        guard let a, !a.state.isEmpty else {
            if !applied { return nil }
            text = "Applied"
            return
        }
        switch a.state {
        case "applying": text = "Applying…"
        case "failed":
            text = "Not applied: " + (Self.failed[a.step] ?? "it failed")
            button = Press(label: "OK", does: "dismiss")
        case "rolledBack":
            text = "The new code did not start · rolled back"
            button = Press(label: "OK", does: "dismiss")
        default:
            text = "The app's code changed"
            button = Press(label: "Apply", does: "apply")
        }
    }
}

/// The warning where work needs the folder with the repositories and none is connected; the same words as on the web.
enum ReposNote {
    static func line(_ what: String) -> String { "No folder with your repositories is connected. \(what) won't work without it." }

    static func how(container: Bool) -> String {
        container
            ? "In compose.yaml, uncomment the line under “The folder with your repositories”, put your folder before the colon, then run docker compose up -d."
            : "Name the folder on the web, or start the app with -repos and the folder."
    }

    /// Nil while the folder is there.
    static func of(_ s: Snapshot, _ what: String) -> String? {
        s.setup.reposMissing ? line(what) + " " + how(container: s.setup.container) : nil
    }
}

/// The owner's own rules for every agent: read here, changed on the web.
enum MyRules {
    static let title = "My rules"
    static let none = "None yet · rules every agent follows. Written on the web."

    /// "3 lines · every agent gets them with each task, review and answer"
    static func line(_ rules: String) -> String {
        let n = rules.split(separator: "\n", omittingEmptySubsequences: false).filter { !$0.trimmingCharacters(in: .whitespaces).isEmpty }.count
        return n == 0 ? none : (n == 1 ? "1 line" : "\(n) lines") + " · every agent gets them with each task, review and answer"
    }
}
