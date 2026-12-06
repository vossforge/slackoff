// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the app knows and how it stays fresh: the address, the latest
// snapshot, and whether the server can be reached. The screens only read
// this. The phone remembers the address and the length of the answers, and,
// behind Face ID when the owner asks for it, the passphrase (Vault.swift).
// When the owner turns notifications on, it also keeps the device key the
// server knows this phone by, and which waiting things were seen (Bell.swift).

import Foundation
import Observation

@MainActor @Observable
final class Store {
    private(set) var address: ServerAddress?
    private(set) var snapshot: Snapshot?
    /// The review requests seen, with the way to each on its code host: one answered or closed meanwhile still has its way there.
    private(set) var reviewsSeen: [String: OutLink] = [:]
    private(set) var session: SessionInfo?
    /// The server did not answer the last time it was asked.
    private(set) var offline = false
    /// The first read ended, well or badly.
    private(set) var loaded = false
    /// Moves on every half minute, so that "5 min ago" stays honest.
    private(set) var now: Date
    /// One sentence about what the owner just did: that it worked, or why it did not.
    private(set) var notice: Notice?
    /// The changes of the pull requests whose pages were opened, as far as they were read. Kept while the app runs.
    private(set) var diffs: [String: Changes] = [:]
    /// The conversations with the assistant whose pages were opened, as they were last read.
    private(set) var talks: [String: Conversation] = [:]
    /// What the owner sent to the assistant and the server has not read back yet.
    private(set) var pending: [Pending] = []
    /// The tickets of the tasks whose pages were opened, as far as they were read.
    private(set) var tickets: [String: TicketRead] = [:]
    /// The notes of projects whose pages were opened, by project and note.
    private(set) var notes: [String: NoteRead] = [:]
    /// The conversations around chat messages that were opened, by the message's id; only in memory.
    private(set) var chats: [String: ChatRead] = [:]
    private var chatsReading: Set<String> = []
    /// How long to wait between two asks while the server reads a conversation.
    var chatPoll: Double = 2
    /// The team lead's view as last read; nil until its page asked for it.
    private(set) var team: TeamRead?

    /// A part of the System page to show next, asked from another page: "What works", "Agent". Taken once shown.
    var systemAt: String?

    /// The files to go with the next message, by conversation.
    private(set) var attaching: [String: [Attaching]] = [:]
    /// The code of pull requests as far as it was read, by pull request and view.
    private(set) var codes: [String: CodeRead] = [:]
    /// Assistant answers shown whole, or only their first paragraph. Kept on this phone.
    var fullAnswers: Bool {
        didSet { remembered.set(!fullAnswers, forKey: AnswersBox.key) }
    }
    /// How a kept passphrase is unlocked ("Face ID"); nil while none is kept or the phone cannot check the owner.
    private(set) var unlockWith: String?
    /// How a typed passphrase could be kept ("Face ID"); nil while one is kept already or the phone cannot check the owner.
    private(set) var keepWith: String?
    /// The owner's answer to keeping a typed passphrase behind biometry; asked again with each typing. Kept on this phone.
    var keepPassphrase: Bool {
        didSet { remembered.set(keepPassphrase, forKey: Self.keepKey) }
    }
    /// The owner asked to be told when something new waits. Kept on this phone; off at first.
    private(set) var notify: Bool {
        didSet { remembered.set(notify, forKey: Self.notifyKey) }
    }
    /// Why notifications do not work, in words; nil while nothing is wrong.
    private(set) var notifyProblem: String?
    /// A page a tapped notification asked for, until the main screen opens it; `place` nil is Home.
    private(set) var opening: Opening?

    struct Opening: Equatable, Sendable {
        var place: Place?
        private let id = UUID() // the same page asked twice is opened twice
        init(_ place: Place?) { self.place = place }
    }

    struct Notice: Equatable, Sendable {
        var text: String
        var wrong = false
        /// What takes back the thing the notice is about, when it can be taken back.
        var undo: Action?
    }

    static let staleAfter: TimeInterval = 15 * 60
    private static let quietFor: TimeInterval = 60 // with nothing heard for this long, the snapshot is asked for
    private static let lateReply: Int64 = 60_000 // a snapshot this much behind the one on screen is a late reply, not news
    private static let addressKey = "serverAddress"
    private static let keepKey = "keepPassphrase"
    static let notifyKey = "notify"
    static let seenKey = "attentionSeen"
    /// More new things than this at once make one notification that counts them.
    static let mostRung = 3
    static let notifyOff = "Notifications are turned off for Slackoff in the phone's Settings. Turn them on there first."
    static let notifyForgotten = "The server no longer knows this phone, so notifications are off. Turn them on again."
    /// A development build is told by the sandbox of the push service.
    #if DEBUG
    static let sandbox = true
    #else
    static let sandbox = false
    #endif

    @ObservationIgnored private let remembered: UserDefaults
    @ObservationIgnored private let connectTo: @Sendable (ServerAddress) -> any Backend
    @ObservationIgnored private let clock: @Sendable () -> Date
    @ObservationIgnored private let vault: any PassphraseVault
    @ObservationIgnored private let bell: any Bell
    @ObservationIgnored private var pushToken: String? // as hex; only in memory, the system gives it again at each start
    @ObservationIgnored private var backend: (any Backend)?
    @ObservationIgnored private var following: Task<Void, Never>?
    @ObservationIgnored private var ticking: Task<Void, Never>?
    @ObservationIgnored private var lastHeard = Date.distantPast
    @ObservationIgnored private var tips: [String: String] = [:] // the commit each pull request's changes were read at

    init(remembered: UserDefaults = .standard,
         clock: @escaping @Sendable () -> Date = { Date() },
         vault: any PassphraseVault = NoVault(),
         bell: any Bell = NoBell(),
         connectTo: @escaping @Sendable (ServerAddress) -> any Backend = { Server(address: $0) }) {
        self.remembered = remembered
        self.clock = clock
        self.vault = vault
        self.bell = bell
        self.connectTo = connectTo
        now = clock()
        fullAnswers = !remembered.bool(forKey: AnswersBox.key)
        keepPassphrase = remembered.object(forKey: Self.keepKey) as? Bool ?? true
        notify = remembered.bool(forKey: Self.notifyKey)
        checkVault()
        if let text = remembered.string(forKey: Self.addressKey), case .success(let known) = ServerAddress.parse(text) {
            address = known
            backend = connectTo(known)
        }
    }

    var needsLogin: Bool { session?.needsLogin ?? false }

    /// Home in words, as of now.
    var home: HomePage? { snapshot.map { HomePage($0, now: now, refreshing: refreshing) } }

    /// Reading everything again was pressed and has not finished: when, and whether the server has said it reads since.
    private(set) var refreshPressed: (at: Date, seen: Bool)?

    /// A press that never hears back stops turning after this long.
    static let pressLimit: TimeInterval = 3 * 60

    /// Reading the chat, the code host and the tracker again is under way: the server says so, or it was just pressed (three minutes at most).
    var refreshing: Bool {
        if snapshot?.readingAny == true { return true }
        guard let p = refreshPressed else { return false }
        return now.timeIntervalSince(p.at) < Self.pressLimit
    }

    /// The owner's projects in words; with `all`, every project in short.
    func projects(all: Bool = false) -> ProjectsPage { snapshot.map { ProjectsPage($0, all: all, now: now) } ?? ProjectsPage() }

    /// A project's page in words; nil when the project is not there any more.
    func project(_ id: String) -> ProjectPage? { snapshot.flatMap { ProjectPage($0, id: id, now: now) } }

    /// A task's page in words; nil when the task is not there any more.
    func task(_ key: String) -> TaskPage? { snapshot.flatMap { TaskPage($0, key: key, ticket: tickets[key], now: now) } }

    /// "My pull requests" in words, as of now.
    var pulls: PullsPage { snapshot.map { PullsPage($0, now: now) } ?? PullsPage() }

    /// The changes of a pull request in words; nil when it is not there any more.
    func changes(_ id: String, showSettled: Bool = false, thread: String? = nil) -> ChangesPage? {
        snapshot.flatMap { ChangesPage($0, id: id, changes: diffs[id], showSettled: showSettled, thread: thread, now: now) }
    }

    /// A colleague's pull request to review, in words; nil when the request is not there any more.
    func review(_ id: String) -> ReviewPage? { snapshot.flatMap { ReviewPage($0, id: id, changes: diffs[id], now: now) } }

    /// A conversation with the assistant in words, with what is still on its way.
    func chat(_ scope: String, last: Int = 30) -> ChatPage { ChatPage(talks[scope], pending: pending.filter { $0.scope == scope }, now: now, last: last, full: fullAnswers) }

    /// What the assistant is busy with, what waits for it and what it has used.
    var assistant: AssistantPage { snapshot.map { AssistantPage($0, now: now) } ?? AssistantPage() }

    /// The errors of the week in words, narrowed the way the owner asked.
    func errors(filter: String = "open", words: String = "") -> ErrorsPage {
        snapshot.map { ErrorsPage($0, filter: filter, words: words, now: now) } ?? ErrorsPage()
    }

    /// The System page in words, as of now.
    var system: SystemPage { snapshot.map { SystemPage($0, session: session, offline: offline, now: now, full: fullAnswers) } ?? SystemPage() }

    /// The Settings page in words: what the app reads with the owner's own data.
    var settings: SettingsPage { SettingsPage(snapshot ?? Snapshot()) }

    /// The question asked from another page; nil where it is not offered.
    func askPanel(_ page: String) -> AskPanel? { snapshot.flatMap { AskPanel($0, page: page) } }

    /// One view of the code of a pull request in words.
    func code(_ id: String, _ view: CodeView, filter: String = "", open: (String) -> Bool? = { _ in nil }) -> CodePage {
        let diff: [DiffFile] = if case .files(let f) = diffs[id] { f } else { [] }
        let read = codes[Self.codeKey(id, view)] ?? .reading
        var tree: Folder?
        if case .allFiles = view, case .read(let code) = read {
            // built once for a project's files, not at each key typed in the filter
            let changed = Set(diff.map(\.name))
            if let kept = fileTrees[id], kept.files == code.files, kept.changed == changed { tree = kept.top } else {
                let top = FileTree.ofNames(code.files, changed: changed)
                fileTrees[id] = (code.files, changed, top)
                tree = top
            }
        }
        return CodePage(view, read: read, diff: diff, filter: filter, tree: tree, open: open)
    }

    @ObservationIgnored private var fileTrees: [String: (files: [String], changed: Set<String>, top: Folder)] = [:]

    /// "12 min ago": when the data on screen was read.
    var updated: String { Words.ago(snapshot?.fetchedAt ?? "", now: now) }

    var isStale: Bool {
        guard let at = snapshot.flatMap({ Words.date($0.fetchedAt) }) else { return false }
        return now.timeIntervalSince(at) > Self.staleAfter
    }

    // MARK: the address

    /// Tries the address the owner typed. Gives back what went wrong, in words, or nil when the server answered.
    func connect(_ typed: String) async -> String? {
        let found: ServerAddress
        switch ServerAddress.parse(typed) {
        case .failure(let problem): return problem.words
        case .success(let a): found = a
        }
        let candidate = connectTo(found)
        do {
            session = try await candidate.session()
        } catch ServerError.notSlackoff {
            return "Something answers at this address, but it is not Slackoff."
        } catch ServerError.refused(let words) {
            return words
        } catch {
            return "The server cannot be reached at this address."
        }
        pause() // whatever was followed before is another server
        forgetPages()
        dropKept() // a passphrase kept before belongs to another server
        await dropDevice()?.value // and so does the device key
        remembered.set(found.shown, forKey: Self.addressKey)
        address = found
        backend = candidate
        await open()
        return nil
    }

    /// Forgets the server: the next screen asks for an address again.
    func forget() {
        pause()
        remembered.removeObject(forKey: Self.addressKey)
        dropDevice() // asked of the server it belongs to, before it is forgotten
        address = nil; backend = nil; snapshot = nil; session = nil
        offline = false; loaded = false; notice = nil
        forgetPages()
        dropKept()
    }

    /// What was read for single pages belongs to the server and the login it was read with.
    private func forgetPages() {
        diffs = [:]; tips = [:]; talks = [:]; pending = []; notes = [:]; chats = [:]; tickets = [:]; attaching = [:]; codes = [:]; team = nil
    }

    // MARK: the ticket of a task

    /// Reads what the tracker says about a task, and the conversation that comes with it. Once per task, unless asked `again`.
    func loadTask(_ key: String, again: Bool = false) async {
        guard let backend else { return }
        if !again, case .read = tickets[key] { return }
        do {
            let extras = try await backend.task(key)
            tickets[key] = .read(extras.ticket)
            talks["task:" + key] = extras.conversation
        } catch ServerError.loginNeeded {
            signedOut()
        } catch {
            if tickets[key] == nil { tickets[key] = .failed } // what was read before stays on screen
        }
    }

    // MARK: the notes of a project

    /// Reads a note once; a read that failed is tried again when the page asks.
    func loadNote(project: String, note: String) async {
        guard let backend else { return }
        let key = project + "/" + note
        if let have = notes[key], have != .failed { return }
        notes[key] = .opening
        do {
            notes[key] = .text(try await backend.note(project: project, note: note))
        } catch ServerError.loginNeeded {
            notes[key] = nil
            signedOut()
        } catch {
            notes[key] = .failed
        }
    }

    func note(project: String, note: String) -> NoteRead { notes[project + "/" + note] ?? .opening }

    // MARK: the conversation around a chat message

    /// Reads the conversation around a chat message when it is opened: once, kept in memory; `fresh` reads it again.
    /// The server reads it from the chat in the background and says so: it is asked again every two seconds meanwhile.
    func loadChat(_ id: String, fresh: Bool = false) async {
        guard let backend, !chatsReading.contains(id) else { return }
        if !fresh, case .read = chats[id] { return }
        chatsReading.insert(id)
        defer { chatsReading.remove(id) }
        chats[id] = .reading
        do {
            var got = try await backend.chat(id, fresh: fresh)
            var asked = 0
            while got.reading && asked < 120 {
                asked += 1
                try? await Task.sleep(for: .seconds(chatPoll))
                got = try await backend.chat(id, fresh: false)
            }
            chats[id] = got.reading || !got.error.isEmpty ? .failed : .read(got)
        } catch ServerError.loginNeeded {
            chats[id] = nil
            signedOut()
        } catch {
            chats[id] = .failed
        }
    }

    /// The conversation around a chat message, as far as it was read.
    func around(_ id: String) -> ChatRead { chats[id] ?? .reading }

    // MARK: the team lead's view

    /// The Team page in words, as of now.
    var teamPage: TeamPage { TeamPage(team, settings: snapshot?.settings.team ?? TeamSettings(), now: now) }

    /// Reads the team lead's view now. A read that fails says why; what was read before stays on screen.
    func loadTeam() async {
        guard let backend else { return }
        do {
            team = .read(try await backend.team())
        } catch ServerError.loginNeeded {
            signedOut()
        } catch {
            if case .read = team { return }
            if case ServerError.refused(let words) = error { team = .failed(words) } else { team = .failed("The server cannot be reached.") }
        }
    }

    /// Keeps the team lead's view fresh while its page is on screen: read now, then every five minutes.
    func followTeam() async {
        while !Task.isCancelled {
            await loadTeam()
            try? await Task.sleep(for: .seconds(5 * 60))
        }
    }

    /// Changes a setting of the team lead's view; once read, the view is read again with it.
    @discardableResult
    func changeTeam(_ action: Action) async -> Bool {
        let done = await act(action, done: "Saved")
        if done, team != nil { await loadTeam() }
        return done
    }

    // MARK: the changes of a pull request

    /// Reads the changes of a pull request once; a read that failed is tried again when the page asks.
    func loadChanges(_ id: String) async {
        guard let backend else { return }
        if let have = diffs[id], have != .failed { return }
        diffs[id] = .loading
        tips[id] = tip(id)
        do {
            diffs[id] = .files(try await backend.diff(id))
        } catch ServerError.loginNeeded {
            diffs[id] = nil
            signedOut()
        } catch {
            diffs[id] = .failed
        }
    }

    private func tip(_ id: String) -> String {
        snapshot?.pullRequests.first { $0.id == id }?.tip ?? snapshot?.reviewRequests.first { $0.id == id }?.headCommit ?? ""
    }

    /// New commits on a pull request whose changes are on screen: they are read again, quietly.
    private func rereadChanges() {
        guard let backend else { return }
        for (id, have) in diffs {
            let now = tip(id)
            guard case .files = have, !now.isEmpty, now != tips[id] else { continue }
            tips[id] = now
            Task { [weak self] in
                if let files = try? await backend.diff(id) { self?.diffs[id] = .files(files) } else { self?.tips[id] = nil } // the next snapshot tries again
            }
        }
    }

    // MARK: talking to the assistant

    /// Reads a conversation now. A read that fails leaves what is on screen as it is.
    func readConversation(_ scope: String) async {
        guard let backend else { return }
        do {
            let said = try await backend.conversation(scope)
            talks[scope] = said
            let now = clock()
            pending.removeAll { $0.scope == scope && $0.seen(in: said) || now.timeIntervalSince($0.at) > Pending.keptFor }
        } catch ServerError.loginNeeded {
            signedOut()
        } catch {}
    }

    /// Keeps a conversation fresh for as long as its page is on screen: often while the assistant works, seldom otherwise.
    func followConversation(_ scope: String, fast: Double = 3, slow: Double = 20) async {
        while !Task.isCancelled {
            await readConversation(scope)
            try? await Task.sleep(for: .seconds(talks[scope]?.busy == true ? fast : slow))
        }
    }

    /// Sends a message to the assistant. It is shown at once, as on its way, until the conversation has it; a refused one is taken off again.
    @discardableResult
    func send(_ scope: String, _ action: Action) async -> Bool {
        let message = Pending(scope: scope, text: action.text ?? "", at: clock())
        pending.append(message)
        let taken = await act(action)
        if taken { await readConversation(scope) } else { pending.removeAll { $0 == message } }
        return taken
    }

    private static func codeKey(_ id: String, _ view: CodeView) -> String {
        switch view {
        case .allFiles: id + "\u{0}*"
        case .file(let f): id + "\u{0}f\u{0}" + f
        case .word(let w): id + "\u{0}w\u{0}" + w
        }
    }

    /// Reads one view of the code of a pull request, when its page is opened.
    func loadCode(_ id: String, _ view: CodeView) async {
        guard let backend else { return }
        let key = Self.codeKey(id, view)
        if case .read = codes[key] { return }
        codes[key] = .reading
        do {
            let code: Code = switch view {
            case .allFiles: try await backend.codeFiles(id: id)
            case .file(let f): try await backend.code(id: id, file: f)
            case .word(let w): try await backend.findInCode(id: id, word: w)
            }
            codes[key] = .read(code)
        } catch ServerError.refused(let words) {
            codes[key] = .failed(words)
        } catch ServerError.loginNeeded {
            signedOut()
            codes[key] = .failed("Sign in first")
        } catch {
            codes[key] = .failed("")
        }
    }

    // MARK: files

    /// The files going with the next message of a conversation.
    func attached(_ scope: String) -> [Attaching] { attaching[scope] ?? [] }

    /// Hands a file to the server for the next message; it shows as being prepared until the server says what it made of it.
    func attach(_ data: Data, name: String, kind: String, to scope: String) async {
        guard let backend else { return }
        if data.count > Attaching.most { notice = Notice(text: Attaching.tooLarge, wrong: true); return }
        let one = Attaching(kind: kind, name: name)
        attaching[scope, default: []].append(one)
        do {
            let file = try await backend.attach(data: data, name: name, conversation: scope)
            if let i = attaching[scope]?.firstIndex(where: { $0.id == one.id }) {
                attaching[scope]?[i].file = file
            } else {
                try? await backend.detach(id: file.id) // taken off while it was prepared
            }
            return
        } catch ServerError.refused(let words) {
            notice = Notice(text: words.isEmpty ? Attaching.notTaken : words, wrong: true)
        } catch ServerError.loginNeeded {
            signedOut()
            notice = Notice(text: "Sign in first", wrong: true)
        } catch {
            notice = Notice(text: Attaching.noConnection, wrong: true)
        }
        attaching[scope]?.removeAll { $0.id == one.id }
    }

    /// Takes a file off the next message; the server forgets it.
    func detach(_ one: Attaching, from scope: String) async {
        attaching[scope]?.removeAll { $0.id == one.id }
        if let file = one.file, let backend { try? await backend.detach(id: file.id) }
    }

    /// Sends a message with the choice of who answers and the files ready for it; nothing is sent while one is still prepared.
    @discardableResult
    func send(_ scope: String, _ action: Action, picker: Picker) async -> Bool {
        let files = attached(scope)
        if files.contains(where: \.busy) { notice = Notice(text: Attaching.stillPrepared, wrong: true); return false }
        var a = picker.on(action)
        if !files.isEmpty { a.attachments = files.compactMap { $0.file?.id } }
        let taken = await send(scope, a)
        if taken { attaching[scope] = nil }
        return taken
    }

    /// Gives the assistant a file to know. Says whether it was taken.
    @discardableResult
    func giveFile(_ data: Data, name: String) async -> Bool {
        guard let backend else { return false }
        if let k = snapshot?.knowledge, let too = KnowledgeBox.tooLarge(data.count, most: k.maxUpload) {
            notice = Notice(text: too, wrong: true)
            return false
        }
        do {
            take(try await backend.giveFile(data: data, name: name))
            notice = Notice(text: KnowledgeBox.given)
            return true
        } catch ServerError.loginNeeded {
            signedOut()
            notice = Notice(text: "Sign in first", wrong: true)
        } catch ServerError.refused(let words) {
            notice = Notice(text: words, wrong: true)
        } catch {
            offline = true
            notice = Notice(text: "No connection to the server; nothing was changed", wrong: true)
        }
        return false
    }

    // MARK: acting

    /// Sends one thing the owner did. Says whether the server took it; a refusal is always put into words.
    /// A mark on an error shows at once, before the server answers, and a refusal takes it back.
    @discardableResult
    func act(_ action: Action, done: String? = nil, undo: Action? = nil) async -> Bool {
        guard let backend else { return false }
        let id = action.type == "error.mark" ? action.id : nil
        let before = id.flatMap { id in snapshot?.errors.groups.first { $0.id == id }?.mark }
        if let id, before != nil { markError(id, action.mark ?? "") }
        let taken = await sent({ try await backend.act(action) }, done: done, undo: undo)
        if !taken, let id, let before, snapshot?.errors.groups.first(where: { $0.id == id })?.mark == (action.mark ?? "") {
            markError(id, before)
        }
        return taken
    }

    private func markError(_ id: String, _ mark: String) {
        guard let i = snapshot?.errors.groups.firstIndex(where: { $0.id == id }) else { return }
        snapshot?.errors.groups[i].mark = mark
    }

    /// Reads the chat, the code host and the tracker again. The button turns at once; it stops when the
    /// server has read them, when it refuses (said as any refusal), or after three minutes at most.
    @discardableResult
    func refreshContext() async -> Bool {
        let at = clock()
        now = at
        refreshPressed = (at, false)
        let ok = await act(Action(type: "context.refresh"))
        if refreshPressed?.at == at && (!ok || snapshot?.readingAny != true) { refreshPressed = nil }
        return ok
    }

    /// Applies the app's own code after a change, or puts the line about it away: "apply" or "dismiss".
    @discardableResult
    func applyCode(_ what: String) async -> Bool {
        guard let backend else { return false }
        return await sent({ try await backend.applyCode(what) })
    }

    /// Takes the snapshot the server answers with; a refusal is always put into words.
    private func sent(_ call: () async throws -> Snapshot, done: String? = nil, undo: Action? = nil) async -> Bool {
        do {
            take(try await call())
            notice = done.map { Notice(text: $0, undo: undo) }
            return true
        } catch ServerError.loginNeeded {
            signedOut()
            notice = Notice(text: "Sign in first", wrong: true)
        } catch ServerError.refused(let words) {
            notice = Notice(text: words, wrong: true)
        } catch ServerError.notSlackoff {
            notice = Notice(text: "The server refused this", wrong: true)
        } catch {
            offline = true
            notice = Notice(text: "No connection to the server; nothing was changed", wrong: true)
        }
        return false
    }

    /// Says one sentence to the owner.
    func say(_ text: String, wrong: Bool = false) { notice = Notice(text: text, wrong: wrong) }

    func dismissNotice() { notice = nil }

    // MARK: reading

    /// Reads everything and follows the stream: when the app comes to the front, and after the login.
    func open() async {
        guard let backend else { return }
        now = clock() // the app may have been out of sight for hours
        checkVault() // biometry may have been turned off meanwhile
        tick()
        if let said = try? await backend.session() { session = said }
        if needsLogin { signedOut(); return }
        await refresh()
        if !needsLogin { follow() }
        if notify {
            notifyProblem = await bell.allowed() ? nil : Self.notifyOff
            await tellDevice() // with the login live now, the server answers this phone's key with the owner's data
            await checkAttention(ringing: false) // what is on screen now needs no notification later
        }
    }

    /// Stops listening: the app left the screen.
    func pause() {
        following?.cancel(); following = nil
        ticking?.cancel(); ticking = nil
    }

    func refresh() async {
        guard let backend else { return }
        do {
            take(try await backend.snapshot())
        } catch ServerError.loginNeeded {
            signedOut()
        } catch {
            offline = true
            loaded = true
        }
    }

    /// Signs in with the passphrase. Gives back what went wrong, in words, or nil.
    /// Where the owner asked for it, a passphrase the server took is kept behind biometry for the next time.
    func signIn(_ passphrase: String) async -> String? {
        guard let backend else { return "No connection to the server" }
        switch await logIn(backend, typed: passphrase) {
        case .problem(let words): return words
        case .cancelled: return nil
        case .done: break
        }
        await open()
        return nil
    }

    /// Signs in with the passphrase kept behind biometry, once the owner looked or touched.
    /// Gives back what went wrong, in words, or nil; nil also when the owner chose to type instead.
    func unlock() async -> String? {
        guard let backend else { return "No connection to the server" }
        switch await logIn(backend, typed: nil) {
        case .problem(let words): return words
        case .cancelled: return nil
        case .done: break
        }
        await open()
        return nil
    }

    /// Ends the login of this phone; with the owner's own data on the server, the passphrase is asked for again.
    /// A passphrase kept behind biometry is deleted with it.
    func signOut() async {
        dropKept()
        await dropDevice()?.value
        guard let backend else { return }
        try? await backend.signOut() // what the server says about the login afterwards decides
        await open()
    }

    /// Switches between the test data and the owner's own; the passphrase first, where this phone has no login yet:
    /// the one typed, or with `unlocking` the one kept behind biometry.
    /// Gives back what went wrong, in words, or nil.
    func switchData(to mode: String, passphrase: String? = nil, unlocking: Bool = false) async -> String? {
        guard let backend else { return "No connection to the server" }
        if passphrase != nil || unlocking {
            switch await logIn(backend, typed: passphrase) {
            case .problem(let words): return words
            case .cancelled: return nil
            case .done: break
            }
        }
        guard await act(Action(type: "mode.set", mode: mode)) else { return notice?.text }
        forgetPages() // what was read belongs to the other data
        await open()
        return nil
    }

    // MARK: the passphrase behind biometry

    private enum LogIn { case done, cancelled, problem(String) }

    /// Hands the server the passphrase: the one typed, or else the kept one.
    private func logIn(_ backend: any Backend, typed: String?) async -> LogIn {
        let passphrase: String
        if let typed {
            passphrase = typed
        } else {
            let way = unlockWith ?? "Face ID"
            switch await vault.open(reason: "Sign in to your own data") {
            case .cancelled: return .cancelled
            case .gone:
                checkVault()
                return .problem("\(way) could not unlock the passphrase, so the phone no longer keeps it. Type it, please.")
            case .passphrase(let kept): passphrase = kept
            }
        }
        do {
            try await backend.signIn(passphrase: passphrase)
        } catch ServerError.refused(let words) {
            guard typed == nil else { return .problem(words) }
            dropKept() // the passphrase was changed on the computer
            return .problem("The kept passphrase is not taken any more, so the phone no longer keeps it. Type it, please.")
        } catch {
            return .problem("No connection to the server")
        }
        if typed != nil, keepPassphrase, keepWith != nil {
            _ = await vault.keep(passphrase)
            checkVault()
        }
        return .done
    }

    /// Deletes the passphrase kept behind biometry; the login of this phone stays as it is.
    func forgetPassphrase() {
        dropKept()
        notice = Notice(text: "The phone no longer keeps the passphrase")
    }

    /// Deletes the kept passphrase.
    private func dropKept() {
        vault.remove()
        checkVault()
    }

    /// What the phone can do with biometry now. A passphrase kept while biometry is off is deleted.
    private func checkVault() {
        let way = vault.biometry()
        var held = vault.holds()
        if held && way == nil { vault.remove(); held = false }
        unlockWith = held ? way : nil
        keepWith = held ? nil : way
    }

    // MARK: notifications

    /// Turns notifications on or off. On asks the phone first, then tells the server about this phone.
    func setNotifications(on: Bool) async {
        notifyProblem = nil
        guard on else {
            await dropDevice()?.value
            return
        }
        guard let backend else { return }
        guard await bell.ask() else {
            notify = false
            notifyProblem = Self.notifyOff
            return
        }
        bell.listen()
        if bell.key() != nil { await dropDevice()?.value } // a key from before is given back first
        do {
            let device = try await backend.registerDevice(token: pushToken ?? "", sandbox: Self.sandbox, existingKey: nil)
            guard let key = device.key else { throw ServerError.notSlackoff }
            bell.keep(key: key)
        } catch ServerError.loginNeeded {
            notifyProblem = "Sign in first"
            return
        } catch ServerError.refused(let words) {
            notifyProblem = words
            return
        } catch ServerError.notSlackoff {
            notifyProblem = "The server refused this"
            return
        } catch {
            notifyProblem = "No connection to the server; nothing was changed"
            return
        }
        notify = true
        remembered.removeObject(forKey: Self.seenKey) // the first look marks what waits now as seen
        await checkAttention(ringing: false)
        bell.plan()
    }

    /// The app started: with notifications on, a new push token is asked for and the next check is planned.
    func launched() {
        guard notify else { return }
        bell.listen()
        bell.plan()
    }

    /// The system gave this phone a push token; the server gets it with the device key.
    func pushTokenArrived(_ token: Data) async {
        let hex = token.map { String(format: "%02x", $0) }.joined()
        pushToken = hex
        await tellDevice()
    }

    /// Tells the server again about this phone, with its key and its push token. Done after each sign-in, while
    /// the login is live: from then on the server answers the key with the owner's own data.
    private func tellDevice() async {
        guard notify, let key = bell.key(), let backend else { return }
        do {
            _ = try await backend.registerDevice(token: pushToken ?? "", sandbox: Self.sandbox, existingKey: key)
        } catch ServerError.deviceUnknown {
            await registerAgain()
        } catch {} // the next time the app opens tries again
    }

    /// The server forgot the key: the phone is registered anew. When that fails too, notifications are off.
    private func registerAgain() async {
        bell.dropKey()
        guard let backend,
              let device = try? await backend.registerDevice(token: pushToken ?? "", sandbox: Self.sandbox, existingKey: nil),
              let key = device.key else {
            forgotten()
            return
        }
        bell.keep(key: key)
    }

    /// The check in the background: what waits that was not there before gets a notification. Then the next one is planned.
    func checkInBackground() async {
        guard notify else { return }
        bell.plan()
        await checkAttention(ringing: true)
    }

    /// Asks the server what waits now. With `ringing`, each new thing gets a notification; more than a few get one that counts
    /// them. Either way, what waits now counts as seen. Nothing happens while the server cannot be reached.
    func checkAttention(ringing: Bool = true) async {
        guard notify, let key = bell.key(), let backend else { return }
        let items: [AttentionItem]
        do {
            items = try await backend.attention(key: key)
        } catch ServerError.deviceUnknown {
            await registerAgain() // the next check reads with the new key
            return
        } catch {
            return // out of reach, or the server wants a sign-in first: nothing to tell
        }
        guard notify else { return } // turned off while the server was asked
        let before = remembered.stringArray(forKey: Self.seenKey)
        if ringing, let before { // with nothing seen yet, everything waiting is old news
            let seen = Set(before)
            let new = items.filter { !seen.contains($0.id) }
            if new.count > Self.mostRung {
                bell.ring(id: PhoneBell.thread, text: "\(new.count) new things wait for you", open: "home")
            } else {
                for item in new { bell.ring(id: item.id, text: item.text, open: item.open) }
            }
        }
        remembered.set(items.map(\.id), forKey: Self.seenKey)
    }

    /// A notification was tapped: its page is opened as soon as the main screen is there.
    func open(notification open: String) {
        opening = Opening(AttentionItem.place(open))
    }

    /// The main screen opened the page a notification asked for.
    func opened() { opening = nil }

    /// The server does not know this phone any more and took no new registration: notifications are off.
    private func forgotten() {
        bell.dropKey()
        bell.unplan()
        notify = false
        remembered.removeObject(forKey: Self.seenKey)
        notifyProblem = Self.notifyForgotten
    }

    /// Notifications off: the key is dropped at once, and the server is asked to forget this phone, as far as it can be reached.
    @discardableResult
    private func dropDevice() -> Task<Void, Never>? {
        let key = bell.key(), server = backend
        bell.dropKey()
        bell.unplan()
        notify = false
        remembered.removeObject(forKey: Self.seenKey)
        guard let key, let server else { return nil }
        return Task { try? await server.forgetDevice(key: key) }
    }

    /// A reply that was on its way while a newer snapshot arrived must not put the old picture back.
    static func isLate(_ got: Snapshot, after shown: Snapshot?) -> Bool {
        guard let shown, shown.app.mode == got.app.mode,
              let a = Moment(shown.fetchedAt), let b = Moment(got.fetchedAt) else { return false }
        let behind = a.milliseconds - b.milliseconds
        return b < a && behind < lateReply
    }

    private func take(_ snap: Snapshot) {
        if Self.isLate(snap, after: snapshot) { return }
        // a press of the refresh button lasts until the server has been seen reading and then stops
        if let p = refreshPressed { refreshPressed = snap.readingAny ? (p.at, true) : p.seen ? nil : p }
        snapshot = snap
        for r in snap.reviewRequests where r.link.hasPrefix("https://") {
            reviewsSeen[r.id] = OutLink(label: "The pull request on " + (r.host.isEmpty ? "the code host" : r.host), link: r.link)
        }
        if session != nil { session?.mode = snap.app.mode }
        offline = false
        loaded = true
        now = clock()
        lastHeard = now
        rereadChanges()
    }

    /// The phone has no login: nothing of the owner's own data stays on screen.
    private func signedOut() {
        session?.signedIn = false
        following?.cancel(); following = nil
        snapshot = nil
        forgetPages()
        loaded = true
    }

    private func follow() {
        guard let backend else { return }
        following?.cancel()
        following = Task { [weak self] in
            var retry = 5.0 // seconds; doubles to a minute while the server stays away
            while !Task.isCancelled {
                do {
                    for try await snap in backend.events() {
                        retry = 5
                        self?.take(snap)
                    }
                } catch {}
                if Task.isCancelled { return }
                // the stream closed: either the login is needed now, or the server is away
                if let said = try? await backend.session(), !Task.isCancelled {
                    self?.session = said
                    if said.needsLogin { self?.signedOut(); return }
                }
                if Task.isCancelled { return }
                self?.offline = true
                try? await Task.sleep(for: .seconds(retry))
                retry = min(retry * 2, 60)
            }
        }
    }

    private func tick() {
        ticking?.cancel()
        ticking = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(30))
                guard let self, !Task.isCancelled else { return }
                self.now = self.clock()
                if self.now.timeIntervalSince(self.lastHeard) > Self.quietFor, !self.needsLogin { await self.refresh() }
            }
        }
    }
}
