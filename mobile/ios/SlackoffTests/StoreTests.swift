// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The store against a pretend server: what the owner sees when the server
// answers, stays silent, sends news, or asks for the login.

import XCTest
@testable import Slackoff

/// A server whose answers the test sets.
final class PretendServer: Backend, @unchecked Sendable {
    private let lock = NSLock()
    private var _session: Result<SessionInfo, ServerError> = .success(SessionInfo())
    private var _snapshot: Result<Snapshot, ServerError> = .success(Fixture.snapshot)
    private var _passphrase = ""
    private var stream: AsyncThrowingStream<Snapshot, Error>.Continuation?
    private var _streams = 0
    private var _acted: [Action] = []
    private var _actAnswer: Result<Snapshot, ServerError> = .success(Fixture.snapshot)

    /// What the owner did, as it reached the server, and what the server says to the next thing.
    var acted: [Action] { lock.withLock { _acted } }

    var actAnswer: Result<Snapshot, ServerError> {
        get { lock.withLock { _actAnswer } }
        set { lock.withLock { _actAnswer = newValue } }
    }

    private var _actTakes: UInt64 = 0
    /// How long the server takes to answer what the owner did, in nanoseconds.
    var actTakes: UInt64 {
        get { lock.withLock { _actTakes } }
        set { lock.withLock { _actTakes = newValue } }
    }
    private var _whileActing: (@Sendable () async -> Void)?
    /// Runs while the server has the action and has not answered yet.
    var whileActing: (@Sendable () async -> Void)? {
        get { lock.withLock { _whileActing } }
        set { lock.withLock { _whileActing = newValue } }
    }

    func act(_ action: Action) async throws -> Snapshot {
        lock.withLock { _acted.append(action) }
        if actTakes > 0 { try? await Task.sleep(nanoseconds: actTakes) }
        await whileActing?()
        return try actAnswer.get()
    }

    private var _applied: [String] = []
    /// What was asked of the app's own code, in order: "apply" or "dismiss".
    var applied: [String] { lock.withLock { _applied } }

    func applyCode(_ what: String) async throws -> Snapshot {
        lock.withLock { _applied.append(what) }
        return try actAnswer.get()
    }

    private var _diffAnswer: Result<[DiffFile], ServerError> = .success(Fixture.files)
    private var _diffsAsked: [String] = []

    /// Which changes were asked for, in order, and what the server says to the next asking.
    var diffsAsked: [String] { lock.withLock { _diffsAsked } }

    var diffAnswer: Result<[DiffFile], ServerError> {
        get { lock.withLock { _diffAnswer } }
        set { lock.withLock { _diffAnswer = newValue } }
    }

    func diff(_ id: String) async throws -> [DiffFile] {
        lock.withLock { _diffsAsked.append(id) }
        return try diffAnswer.get()
    }

    private var _talks: [String: Conversation] = ["general": Fixture.talk, "task:LAN-204": Fixture.taskTalk]
    private var _talksAsked: [String] = []

    /// The conversations the server holds by name, and which were asked for, in order.
    var talks: [String: Conversation] {
        get { lock.withLock { _talks } }
        set { lock.withLock { _talks = newValue } }
    }

    var talksAsked: [String] { lock.withLock { _talksAsked } }

    private var _taskAnswer: Result<TaskExtras, ServerError> = .success(Fixture.taskExtras)
    private var _tasksAsked: [String] = []

    /// Which tasks were asked about, in order, and what the server says to the next asking.
    var tasksAsked: [String] { lock.withLock { _tasksAsked } }

    var taskAnswer: Result<TaskExtras, ServerError> {
        get { lock.withLock { _taskAnswer } }
        set { lock.withLock { _taskAnswer = newValue } }
    }

    func task(_ key: String) async throws -> TaskExtras {
        lock.withLock { _tasksAsked.append(key) }
        return try taskAnswer.get()
    }

    func conversation(_ scope: String) async throws -> Conversation {
        try lock.withLock {
            _talksAsked.append(scope)
            guard let said = _talks[scope] else { throw ServerError.refused("No such conversation") }
            return said
        }
    }

    private var _noteAnswer: Result<NoteText, ServerError> = .success(Fixture.note)
    private var _notesAsked: [String] = []

    /// Which notes were asked for, in order, and what the server says to the next asking.
    var notesAsked: [String] { lock.withLock { _notesAsked } }

    var noteAnswer: Result<NoteText, ServerError> {
        get { lock.withLock { _noteAnswer } }
        set { lock.withLock { _noteAnswer = newValue } }
    }

    func note(project: String, note: String) async throws -> NoteText {
        lock.withLock { _notesAsked.append(project + "/" + note) }
        return try noteAnswer.get()
    }

    private var _chatAnswers: [Result<ChatContext, ServerError>] = []
    private var _chatsAsked: [String] = []

    /// Which chat messages were opened, in order ("!" when asked fresh), and what the server says each time.
    var chatsAsked: [String] { lock.withLock { _chatsAsked } }

    func answerChat(_ answers: Result<ChatContext, ServerError>...) { lock.withLock { _chatAnswers += answers } }

    func chat(_ id: String, fresh: Bool) async throws -> ChatContext {
        try lock.withLock {
            _chatsAsked.append(id + (fresh ? "!" : ""))
            return try _chatAnswers.removeFirst().get()
        }
    }

    private var _teamAnswer: Result<Team, ServerError> = .success(Team())
    private var _teamReads = 0

    /// How many times the team view was read, and what the server says to the next reading.
    var teamReads: Int { lock.withLock { _teamReads } }

    var teamAnswer: Result<Team, ServerError> {
        get { lock.withLock { _teamAnswer } }
        set { lock.withLock { _teamAnswer = newValue } }
    }

    func team() async throws -> Team {
        lock.withLock { _teamReads += 1 }
        return try teamAnswer.get()
    }

    private var _codeAnswer: Result<Code, ServerError> = .success(Code())
    private var _codeAsked: [String] = []

    /// Which views of the code were asked for ("id file", "id *" or "id ?word"), and what the server says to the next asking.
    var codeAsked: [String] { lock.withLock { _codeAsked } }

    var codeAnswer: Result<Code, ServerError> {
        get { lock.withLock { _codeAnswer } }
        set { lock.withLock { _codeAnswer = newValue } }
    }

    private func reading(_ asked: String) throws -> Code {
        try lock.withLock {
            _codeAsked.append(asked)
            return try _codeAnswer.get()
        }
    }

    func code(id: String, file: String) async throws -> Code { try reading(id + " " + file) }
    func codeFiles(id: String) async throws -> Code { try reading(id + " *") }
    func findInCode(id: String, word: String) async throws -> Code { try reading(id + " ?" + word) }

    private var _attachAnswer: Result<Attached, ServerError> = .success(Attached(id: "f1", kind: "picture", name: "screen.png"))
    private var _attachedNames: [String] = []
    private var _detached: [String] = []

    /// The files handed over ("conversation/name"), the ones taken back, and what the server says to the next file.
    var attachedNames: [String] { lock.withLock { _attachedNames } }
    var detached: [String] { lock.withLock { _detached } }

    var attachAnswer: Result<Attached, ServerError> {
        get { lock.withLock { _attachAnswer } }
        set { lock.withLock { _attachAnswer = newValue } }
    }

    func attach(data: Data, name: String, conversation: String) async throws -> Attached {
        try lock.withLock {
            _attachedNames.append(conversation + "/" + name)
            return try _attachAnswer.get()
        }
    }

    func detach(id: String) async throws { lock.withLock { _detached.append(id) } }

    private var _given: [String] = []

    /// The files given to the assistant to know, by name.
    var given: [String] { lock.withLock { _given } }

    func giveFile(data: Data, name: String) async throws -> Snapshot {
        lock.withLock { _given.append(name) }
        return try actAnswer.get()
    }

    var sessionAnswer: Result<SessionInfo, ServerError> {
        get { lock.withLock { _session } }
        set { lock.withLock { _session = newValue } }
    }

    var snapshotAnswer: Result<Snapshot, ServerError> {
        get { lock.withLock { _snapshot } }
        set { lock.withLock { _snapshot = newValue } }
    }

    /// The passphrase that opens the owner's own data; empty for a server that asks for none.
    var passphrase: String {
        get { lock.withLock { _passphrase } }
        set { lock.withLock { _passphrase = newValue } }
    }

    /// How many times the stream was opened.
    var streams: Int { lock.withLock { _streams } }

    func session() async throws -> SessionInfo { try sessionAnswer.get() }
    func snapshot() async throws -> Snapshot { try snapshotAnswer.get() }

    func events() -> AsyncThrowingStream<Snapshot, Error> {
        AsyncThrowingStream { continuation in
            lock.withLock { stream = continuation; _streams += 1 }
        }
    }

    func signIn(passphrase typed: String) async throws {
        guard typed == passphrase else { throw ServerError.refused("That is not the passphrase") }
        var said = SessionInfo()
        said.mode = "real"; said.passphraseSet = true; said.signedIn = true
        sessionAnswer = .success(said)
        snapshotAnswer = .success(Fixture.changed { $0["app"] = ["name": "Slackoff", "mode": "real"] })
    }

    private var _signedOut = 0

    /// How many times the login was ended.
    var signedOut: Int { lock.withLock { _signedOut } }

    func signOut() async throws {
        lock.withLock { _signedOut += 1 }
        guard case .success(var said) = sessionAnswer else { return }
        said.signedIn = false
        sessionAnswer = .success(said)
        if said.mode == "real" { snapshotAnswer = .failure(.loginNeeded) }
    }

    private var _registered: [String] = []
    private var _forgotten: [String] = []
    private var _attentionAsked: [String] = []
    private var _registerAnswer: Result<Registered, ServerError> = .success(Registered(id: "d1", key: "device-key-1"))
    private var _attentionAnswer: Result<[AttentionItem], ServerError> = .success([])

    /// Each registration as "token sandbox key" (key "-" for a new device), the device keys forgotten, and the keys attention was asked with.
    var registered: [String] { lock.withLock { _registered } }
    var forgotten: [String] { lock.withLock { _forgotten } }
    var attentionAsked: [String] { lock.withLock { _attentionAsked } }

    var registerAnswer: Result<Registered, ServerError> {
        get { lock.withLock { _registerAnswer } }
        set { lock.withLock { _registerAnswer = newValue } }
    }

    var attentionAnswer: Result<[AttentionItem], ServerError> {
        get { lock.withLock { _attentionAnswer } }
        set { lock.withLock { _attentionAnswer = newValue } }
    }

    func registerDevice(token: String, sandbox: Bool, existingKey: String?) async throws -> Registered {
        try lock.withLock {
            _registered.append("\(token) \(sandbox) \(existingKey ?? "-")")
            var answer = try _registerAnswer.get()
            if existingKey != nil { answer.key = nil }
            return answer
        }
    }

    func forgetDevice(key: String) async throws { lock.withLock { _forgotten.append(key) } }

    func attention(key: String) async throws -> [AttentionItem] {
        try lock.withLock {
            _attentionAsked.append(key)
            return try _attentionAnswer.get()
        }
    }

    /// Sends a snapshot down the open stream.
    func push(_ snap: Snapshot) { lock.withLock { stream }?.yield(snap) }

    /// Breaks the open stream, as a server that went away does.
    func drop() { lock.withLock { stream }?.finish(throwing: ServerError.unreachable) }

    static func asksForLogin() -> PretendServer {
        let server = PretendServer()
        var said = SessionInfo()
        said.mode = "real"; said.passphraseSet = true
        server.sessionAnswer = .success(said)
        server.snapshotAnswer = .failure(.loginNeeded)
        server.passphrase = "correct horse battery staple"
        return server
    }
}

@MainActor
final class StoreTests: XCTestCase {
    private var defaults: UserDefaults!
    private var server: PretendServer!

    override func setUp() async throws {
        defaults = UserDefaults(suiteName: "tests-" + UUID().uuidString)
        server = PretendServer()
    }

    private func store() -> Store {
        let server = server!
        return Store(remembered: defaults, clock: { Fixture.now }, connectTo: { _ in server })
    }

    /// Waits until something that happens in the background has happened.
    private func eventually(_ what: String, _ done: @MainActor () -> Bool) async {
        for _ in 0..<200 where !done() { try? await Task.sleep(for: .milliseconds(10)) }
        XCTAssertTrue(done(), what)
    }

    func testAnAddressThatAnswersIsRememberedAndHomeIsShown() async {
        let store = store()
        XCTAssertNil(store.address)
        let problem = await store.connect("100.64.0.5")
        XCTAssertNil(problem)
        XCTAssertEqual(store.address?.shown, "100.64.0.5:7878")
        XCTAssertTrue(store.loaded)
        XCTAssertFalse(store.offline)
        XCTAssertEqual(store.home?.sections.first?.title, "The assistant asks", "home keeps its blocks, each ranked")
        XCTAssertFalse(store.home?.sections.first?.cards.isEmpty ?? true)
        store.pause()

        let again = self.store()
        XCTAssertEqual(again.address?.shown, "100.64.0.5:7878", "the next start knows the address")
        XCTAssertNil(again.snapshot, "and nothing else: no data is kept on the phone")
    }

    func testAnAddressThatDoesNotAnswerIsNotRemembered() async {
        let store = store()
        server.sessionAnswer = .failure(.unreachable)
        let silent = await store.connect("100.64.0.5")
        XCTAssertEqual(silent, "The server cannot be reached at this address.")
        server.sessionAnswer = .failure(.notSlackoff)
        let foreign = await store.connect("100.64.0.5")
        XCTAssertEqual(foreign, "Something answers at this address, but it is not Slackoff.")
        let unsafe = await store.connect("example.org")
        XCTAssertEqual(unsafe, "Plain http is only for an address in your own private network. For any other address use https.")
        XCTAssertNil(store.address)
        XCTAssertNil(self.store().address)
    }

    func testNewsFromTheStreamReplacesWhatIsShown() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        await eventually("the stream is open") { self.server.streams == 1 }

        let newer = Fixture.changed { tree in
            tree["fetchedAt"] = "2026-12-04T18:58:10Z"
            var derived = tree["derived"] as! [String: Any]
            derived["home"] = [String: Any]()
            tree["derived"] = derived
        }
        server.push(newer)
        await eventually("the new snapshot is shown") { store.snapshot == newer }
        XCTAssertEqual(store.home?.sections, [])

        // a reply that was on its way while the newer snapshot arrived
        server.push(Fixture.snapshot)
        try? await Task.sleep(for: .milliseconds(50))
        XCTAssertEqual(store.snapshot, newer, "an older picture does not come back")
        store.pause()
    }

    func testWhichSnapshotIsALateReply() {
        let shown = Fixture.taken(at: "2026-12-04T18:58:10.000500Z")
        XCTAssertFalse(Store.isLate(shown, after: nil))
        XCTAssertTrue(Store.isLate(Fixture.taken(at: "2026-12-04T18:58:09Z"), after: shown))
        XCTAssertTrue(Store.isLate(Fixture.taken(at: "2026-12-04T18:58:10.000499Z"), after: shown), "less than a millisecond behind")
        XCTAssertFalse(Store.isLate(Fixture.taken(at: "2026-12-04T18:58:10.000501Z"), after: shown))
        XCTAssertFalse(Store.isLate(Fixture.taken(at: "2026-12-04T18:56:00Z"), after: shown), "far behind: the server started again, so it is news")
        let own = Fixture.changed { $0["app"] = ["mode": "real"]; $0["fetchedAt"] = "2026-12-04T18:58:09Z" }
        XCTAssertFalse(Store.isLate(own, after: shown), "other data altogether")
    }

    func testAServerThatGoesAwayIsSaidAndWhatWasReadStays() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        await eventually("the stream is open") { self.server.streams == 1 }
        server.snapshotAnswer = .failure(.unreachable)
        server.sessionAnswer = .failure(.unreachable)
        server.drop()
        await eventually("the store says the server is away") { store.offline }
        XCTAssertNotNil(store.snapshot, "the last data stays on screen")

        await store.refresh()
        XCTAssertTrue(store.offline)
        server.snapshotAnswer = .success(Fixture.snapshot)
        await store.refresh()
        XCTAssertFalse(store.offline, "an answer ends it")
        store.pause()
    }

    func testAServerThatNeverAnsweredLeavesNothingToShow() async {
        defaults.set("127.0.0.1:7878", forKey: "serverAddress")
        server.sessionAnswer = .failure(.unreachable)
        server.snapshotAnswer = .failure(.unreachable)
        let store = store()
        XCTAssertFalse(store.loaded)
        await store.open()
        XCTAssertTrue(store.loaded)
        XCTAssertTrue(store.offline)
        XCTAssertNil(store.snapshot)
        store.pause()
    }

    func testOldDataIsCalledOld() async {
        let server = server!
        let clock = MovingClock(Fixture.now)
        let store = Store(remembered: defaults, clock: { clock.now }, connectTo: { _ in server })
        _ = await store.connect("127.0.0.1")
        XCTAssertFalse(store.isStale)
        clock.now = Fixture.now.addingTimeInterval(16 * 60)
        server.snapshotAnswer = .failure(.unreachable)
        await store.open() // the app comes back to the front
        XCTAssertTrue(store.isStale)
        XCTAssertEqual(store.updated, "16 min ago")
        store.pause()
    }

    func testOnesOwnDataNeedsTheLogin() async {
        server = PretendServer.asksForLogin()
        let store = store()
        let problem = await store.connect("127.0.0.1")
        XCTAssertNil(problem, "the address is right; the login comes next")
        XCTAssertTrue(store.needsLogin)
        XCTAssertNil(store.snapshot)
        XCTAssertEqual(server.streams, 0, "nothing is listened to without the login")

        let wrong = await store.signIn("a guess")
        XCTAssertEqual(wrong, "That is not the passphrase")
        XCTAssertTrue(store.needsLogin)

        let right = await store.signIn("correct horse battery staple")
        XCTAssertNil(right)
        XCTAssertFalse(store.needsLogin)
        XCTAssertEqual(store.snapshot?.isDemo, false)
        store.pause()
    }

    func testALoginThatEndedTakesTheDataOffTheScreen() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        XCTAssertNotNil(store.snapshot)
        server.snapshotAnswer = .failure(.loginNeeded)
        var said = SessionInfo()
        said.mode = "real"; said.passphraseSet = true
        server.sessionAnswer = .success(said)
        await store.open()
        XCTAssertTrue(store.needsLogin)
        XCTAssertNil(store.snapshot, "nothing of the owner's own data stays on screen")
    }

    func testWhatTheOwnerDoesGoesToTheServerAndItsAnswerIsShown() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        let after = Fixture.changed { tree in
            tree["fetchedAt"] = "2026-12-04T18:58:10Z"
            tree["questions"] = [[String: Any]]()
        }
        server.actAnswer = .success(after)
        let yes = Action(type: "question.answer", id: "q1", answer: "yes")
        let taken = await store.act(yes)
        XCTAssertTrue(taken)
        XCTAssertEqual(server.acted, [yes])
        XCTAssertEqual(store.snapshot, after, "the answer is everything as it stands now")
        XCTAssertNil(store.notice, "nothing needs saying when it simply worked")

        let said = await store.act(Action(type: "message.sent", id: "m1"), done: "Noted")
        XCTAssertTrue(said)
        XCTAssertEqual(store.notice, Store.Notice(text: "Noted"))
        store.pause()
    }

    func testTheRefreshButtonTurnsFromThePressOnUntilTheReadingIsOver() async {
        let server = server!
        let clock = MovingClock(Fixture.now)
        let store = Store(remembered: defaults, clock: { clock.now }, connectTo: { _ in server })
        _ = await store.connect("127.0.0.1")
        XCTAssertFalse(store.refreshing)
        func at(_ time: String, looking: Bool) -> Snapshot {
            Fixture.changed { tree in
                tree["fetchedAt"] = time
                var chat = tree["chat"] as? [String: Any] ?? [:]
                chat["looking"] = looking
                tree["chat"] = chat
            }
        }

        // pressed: it turns before the server has answered, and Home says it is looking
        server.actTakes = 300_000_000
        server.actAnswer = .success(at("2026-12-04T18:58:10Z", looking: true))
        let pressed = Task { await store.refreshContext() }
        for _ in 0..<5 { await Task.yield() }
        XCTAssertTrue(store.refreshing, "it turns at once")
        XCTAssertEqual(store.home?.chatLook?.text, "Looking, about a minute…")
        XCTAssertEqual(store.home?.chatLook?.looking, true)
        // the server says it reads: it goes on turning until the reading is over
        let took = await pressed.value
        XCTAssertTrue(took)
        XCTAssertEqual(server.acted, [Action(type: "context.refresh")])
        XCTAssertTrue(store.refreshing)
        server.actTakes = 0
        server.actAnswer = .success(at("2026-12-04T18:58:40Z", looking: false))
        _ = await store.act(Action(type: "message.sent", id: "m1")) // the next news: the reading is over
        XCTAssertFalse(store.refreshing, "it stops once the reading is over")

        // the reading was over by the time the server answered: it stops
        server.actAnswer = .success(at("2026-12-04T18:59:00Z", looking: false))
        let over = await store.refreshContext()
        XCTAssertTrue(over)
        XCTAssertFalse(store.refreshing)

        // the server refuses: it stops, and the refusal is said
        server.actAnswer = .failure(.refused("Not now"))
        let refused = await store.refreshContext()
        XCTAssertFalse(refused)
        XCTAssertFalse(store.refreshing)
        XCTAssertEqual(store.notice, Store.Notice(text: "Not now", wrong: true))

        // no answer for three minutes: it stops turning all the same
        server.actTakes = 2_000_000_000
        let stuck = Task { await store.refreshContext() }
        for _ in 0..<5 { await Task.yield() }
        XCTAssertTrue(store.refreshing)
        clock.now = Fixture.now.addingTimeInterval(181)
        server.snapshotAnswer = .failure(.unreachable)
        await store.open() // the clock on the screen moves on
        XCTAssertFalse(store.refreshing, "three minutes at most")
        stuck.cancel()
        store.pause()
    }

    func testTheAppsOwnCodeIsAppliedAndTheAnswerIsShown() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        server.actAnswer = .success(Fixture.taken(at: "2026-12-04T19:00:00Z"))
        let applied = await store.applyCode("apply")
        XCTAssertTrue(applied)
        XCTAssertEqual(server.applied, ["apply"])
        XCTAssertEqual(store.snapshot?.fetchedAt, "2026-12-04T19:00:00Z")

        server.actAnswer = .failure(.refused("Nothing to apply"))
        let refused = await store.applyCode("dismiss")
        XCTAssertFalse(refused)
        XCTAssertEqual(server.applied, ["apply", "dismiss"])
        XCTAssertEqual(store.notice, Store.Notice(text: "Nothing to apply", wrong: true))
        store.pause()
    }

    func testTheCodeIsReadOnceForEachViewAndAFailureIsSaid() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        let id = "lantern/web#388"
        var files = Code()
        files.files = ["README.md", "checkout/address-form.ts"]
        server.codeAnswer = .success(files)
        XCTAssertEqual(store.code(id, .allFiles).reading, "Reading the code…", "nothing is read before the page is opened")
        await store.loadCode(id, .allFiles)
        await store.loadCode(id, .allFiles)
        XCTAssertEqual(store.code(id, .allFiles).filterPlaceholder, "Filter 2 files by name")
        XCTAssertEqual(server.codeAsked, [id + " *"], "what was read is kept")
        await store.loadCode(id, .file("README.md"))
        await store.loadCode(id, .word("timer"))
        XCTAssertEqual(server.codeAsked, [id + " *", id + " README.md", id + " ?timer"])

        server.codeAnswer = .failure(.refused("no such file"))
        await store.loadCode(id, .file("gone.ts"))
        XCTAssertEqual(store.code(id, .file("gone.ts")).problem, "No such file.")
        server.codeAnswer = .success(Code())
        await store.loadCode(id, .file("gone.ts"))
        XCTAssertNil(store.code(id, .file("gone.ts")).problem, "a read that failed is tried again")
        store.pause()
    }

    func testAFileGoesWithTheNextMessageOnceItIsReady() async throws {
        let store = store()
        _ = await store.connect("127.0.0.1")
        await store.attach(Data([1, 2, 3]), name: "screen.png", kind: "picture", to: "task:LAN-204")
        XCTAssertEqual(server.attachedNames, ["task:LAN-204/screen.png"])
        XCTAssertEqual(store.attached("task:LAN-204").map(\.file?.id), ["f1"])
        XCTAssertTrue(store.attached("general").isEmpty, "each conversation has its own files")

        let message = Action(type: "task.message", task: "LAN-204", text: "Look at this")
        let taken = await store.send("task:LAN-204", message, picker: Picker(model: "opus"))
        XCTAssertTrue(taken)
        var went = message
        went.model = "opus"
        went.attachments = ["f1"]
        XCTAssertEqual(server.acted.last, went)
        XCTAssertTrue(store.attached("task:LAN-204").isEmpty, "sent files are not sent again")

        await store.attach(Data([1]), name: "screen.png", kind: "picture", to: "general")
        let one = try XCTUnwrap(store.attached("general").first)
        await store.detach(one, from: "general")
        XCTAssertTrue(store.attached("general").isEmpty)
        XCTAssertEqual(server.detached, ["f1"], "the server forgets a file taken off")

        server.attachAnswer = .failure(.refused(""))
        await store.attach(Data([1]), name: "big.mov", kind: "video", to: "general")
        XCTAssertEqual(store.notice, Store.Notice(text: "The file was not taken", wrong: true))
        XCTAssertTrue(store.attached("general").isEmpty)
        store.pause()
    }

    func testAFileToKnowIsGivenAndTheAnswerIsShown() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        server.actAnswer = .success(Fixture.taken(at: "2026-12-04T19:00:00Z"))
        let taken = await store.giveFile(Data([1, 2]), name: "notes.zip")
        XCTAssertTrue(taken)
        XCTAssertEqual(server.given, ["notes.zip"])
        XCTAssertEqual(store.notice, Store.Notice(text: "The assistant can search it now"))
        XCTAssertEqual(store.snapshot?.fetchedAt, "2026-12-04T19:00:00Z")

        server.actAnswer = .failure(.refused("This file is larger than 256 MB"))
        let refused = await store.giveFile(Data([1]), name: "huge.zip")
        XCTAssertFalse(refused)
        XCTAssertEqual(store.notice, Store.Notice(text: "This file is larger than 256 MB", wrong: true))
        store.pause()
    }

    func testTheLengthOfTheAnswersIsKeptOnThePhone() {
        let store = store()
        XCTAssertTrue(store.fullAnswers, "whole answers until the owner chooses")
        store.fullAnswers = false
        XCTAssertFalse(self.store().fullAnswers, "the choice is remembered")
        store.fullAnswers = true
        XCTAssertTrue(self.store().fullAnswers)
    }

    func testAnOlderShortChoiceIsNotCarriedOver() {
        defaults.set(false, forKey: "fullAnswers")
        XCTAssertTrue(store().fullAnswers, "whole answers, as on the web")
    }

    func testAMarkOnAnErrorShowsAtOnceAndARefusalTakesItBack() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        final class Seen: @unchecked Sendable { var mark: String? }
        let seen = Seen()
        server.whileActing = { @Sendable in
            await MainActor.run { seen.mark = store.snapshot?.errors.groups.first { $0.id == "payment-timeout" }?.mark }
        }
        server.actAnswer = .failure(.refused("This error is not there anymore"))
        let taken = await store.act(Action(type: "error.mark", id: "payment-timeout", mark: "on_it"))
        XCTAssertFalse(taken)
        XCTAssertEqual(seen.mark, "on_it", "pressed before the server answered")
        XCTAssertEqual(store.snapshot?.errors.groups.first { $0.id == "payment-timeout" }?.mark, "", "the refusal took it back")
        XCTAssertEqual(store.notice, Store.Notice(text: "This error is not there anymore", wrong: true))
    }

    func testWhatTheServerDoesNotTakeIsSaidInWords() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        let yes = Action(type: "question.answer", id: "q1", answer: "yes")

        server.actAnswer = .failure(.refused("This question is answered already"))
        let refused = await store.act(yes)
        XCTAssertFalse(refused)
        XCTAssertEqual(store.notice, Store.Notice(text: "This question is answered already", wrong: true))
        XCTAssertEqual(store.snapshot, Fixture.snapshot, "nothing changed")

        server.actAnswer = .failure(.unreachable)
        _ = await store.act(yes)
        XCTAssertEqual(store.notice, Store.Notice(text: "No connection to the server; nothing was changed", wrong: true))
        XCTAssertTrue(store.offline)

        server.actAnswer = .failure(.loginNeeded)
        _ = await store.act(yes)
        XCTAssertEqual(store.notice, Store.Notice(text: "Sign in first", wrong: true))
        XCTAssertNil(store.snapshot)

        store.dismissNotice()
        XCTAssertNil(store.notice)
        store.pause()
    }

    func testForgettingTheServerAsksForAnAddressAgain() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        store.forget()
        XCTAssertNil(store.address)
        XCTAssertNil(store.snapshot)
        XCTAssertNil(self.store().address)
    }

    func testTheChangesOfAPullRequestAreReadOnceAndAgainAfterNewCommits() async throws {
        let store = store()
        _ = await store.connect("127.0.0.1")
        let id = "lantern/web#388"
        XCTAssertNil(store.diffs[id], "nothing is read before its page is opened")
        await store.loadChanges(id)
        XCTAssertEqual(store.diffs[id], .files(Fixture.files))
        XCTAssertEqual(store.changes(id)?.files.map(\.name), ["checkout/address-form.ts", "checkout/checkout-page.ts"])
        await store.loadChanges(id)
        XCTAssertEqual(server.diffsAsked, [id], "what was read is kept while the app runs")

        // a new commit: the next snapshot names another tip, and the changes are read again
        server.push(Fixture.changed { tree in
            tree["fetchedAt"] = "2026-12-04T19:05:00Z"
            var pulls = tree["pullRequests"] as! [[String: Any]]
            pulls[2]["tip"] = "c0ffee1"
            tree["pullRequests"] = pulls
        })
        await eventually("the changes are read again") { self.server.diffsAsked == [id, id] }

        server.diffAnswer = .failure(.unreachable)
        await store.loadChanges("lantern/api#405")
        XCTAssertEqual(store.diffs["lantern/api#405"], .failed)
        XCTAssertEqual(store.changes("lantern/api#405")?.noCode, "The changes could not be loaded.")
        server.diffAnswer = .success([])
        await store.loadChanges("lantern/api#405")
        XCTAssertEqual(store.diffs["lantern/api#405"], .files([]), "a read that failed is tried again when the page asks")

        store.forget()
        XCTAssertEqual(store.diffs, [:], "another server has other changes")
    }

    func testAMessageToTheAssistantIsShownAtOnceAndSettlesWhenItIsReadBack() async throws {
        let clock = MovingClock(Words.date("2026-12-04T20:00:00Z")!)
        let server = server!
        let store = Store(remembered: defaults, clock: { clock.now }, connectTo: { _ in server })
        _ = await store.connect("127.0.0.1")
        XCTAssertTrue(store.chat("general").empty, "nothing is read before its page is opened")
        await store.readConversation("general")
        XCTAssertEqual(store.talks["general"], Fixture.talk)
        XCTAssertEqual(store.chat("general").lines.count, 3)

        // the server takes the message and has not written it into the conversation yet
        let ask = Action(type: "ask", text: "And the promo codes?", scope: "general", page: "Assistant")
        let taken = await store.send("general", ask)
        XCTAssertTrue(taken)
        XCTAssertEqual(server.acted, [ask])
        XCTAssertEqual(store.pending.map(\.text), ["And the promo codes?"])
        XCTAssertEqual(store.chat("general").lines.last, .mine(quote: "", text: "And the promo codes?", note: "sending…"))
        XCTAssertEqual(store.chat("task:LAN-204").lines, [], "it belongs to one conversation")
        XCTAssertEqual(server.talksAsked, ["general", "general"], "the conversation is read again right after sending")

        var answered = Fixture.talk
        answered.state = "working"
        answered.turns.append(Conversation.Said(role: "owner", text: "And the promo codes?", time: "2026-12-04T20:00:01Z"))
        server.talks["general"] = answered
        await store.readConversation("general")
        XCTAssertEqual(store.pending, [])
        XCTAssertEqual(store.chat("general").lines.count, 5)
        XCTAssertTrue(store.chat("general").working)

        // a refusal takes the message off again and is put into words
        server.actAnswer = .failure(.refused("The assistant is paused"))
        let refused = await store.send("general", Action(type: "ask", text: "Hello?", scope: "general", page: "Assistant"))
        XCTAssertFalse(refused)
        XCTAssertEqual(store.pending, [])
        XCTAssertEqual(store.notice, Store.Notice(text: "The assistant is paused", wrong: true))

        // a task's conversation goes by the task's name; one that cannot be read leaves the page as it was
        await store.readConversation("task:LAN-204")
        XCTAssertEqual(store.chat("task:LAN-204").lines.count, 7)
        server.talks["task:LAN-204"] = nil
        await store.readConversation("task:LAN-204")
        XCTAssertEqual(store.chat("task:LAN-204").lines.count, 7)

        store.forget()
        XCTAssertEqual(store.talks, [:], "another server has other conversations")
    }

    func testWhatWasPutAwayCanBeBroughtBack() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        let hide = Action(type: "chat.hide", id: "c4"), back = Action(type: "chat.unhide", id: "c4")
        await store.act(hide, done: "Hidden. It comes back if Jonas writes again", undo: back)
        XCTAssertEqual(store.notice, Store.Notice(text: "Hidden. It comes back if Jonas writes again", undo: back))
        await store.act(back)
        XCTAssertEqual(server.acted, [hide, back])
        XCTAssertNil(store.notice, "the notice has done its work")
    }

    func testAColleaguesChangesAreReadAgainAfterNewCommits() async throws {
        let store = store()
        _ = await store.connect("127.0.0.1")
        await store.loadChanges("rr2")
        XCTAssertEqual(store.review("rr2")?.verdicts.map(\.label), ["Request changes", "Approve"])
        server.push(Fixture.changed { tree in
            tree["fetchedAt"] = "2026-12-04T19:05:00Z"
            var requests = tree["reviewRequests"] as! [[String: Any]]
            requests[0]["headCommit"] = "c0ffee2"
            tree["reviewRequests"] = requests
        })
        await eventually("the changes are read again") { self.server.diffsAsked == ["rr2", "rr2"] }
    }
}

extension StoreTests {
    func testANoteIsReadOnceAndAFailedReadIsTriedAgain() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        XCTAssertEqual(store.note(project: "checkout", note: "guest-checkout-rules"), .opening)
        server.noteAnswer = .failure(.unreachable)
        await store.loadNote(project: "checkout", note: "guest-checkout-rules")
        XCTAssertEqual(store.note(project: "checkout", note: "guest-checkout-rules"), .failed)
        server.noteAnswer = .success(Fixture.note)
        await store.loadNote(project: "checkout", note: "guest-checkout-rules")
        await store.loadNote(project: "checkout", note: "guest-checkout-rules")
        XCTAssertEqual(store.note(project: "checkout", note: "guest-checkout-rules"), .text(Fixture.note))
        XCTAssertEqual(server.notesAsked, ["checkout/guest-checkout-rules", "checkout/guest-checkout-rules"])
        store.forget()
        XCTAssertEqual(store.notes, [:], "what was read belongs to the server it was read from")
    }

    func testAnOpenedChatMessageIsReadWhileTheServerReadsItOnceAndAgainOnTryAgain() async {
        let store = store()
        store.chatPoll = 0.01
        _ = await store.connect("127.0.0.1")
        let id = "C0123ABCD/1772358000.000100"
        let read = ChatContext(id: id, thread: true, messages: [ChatMessage(who: "Mia Example", isThis: true, time: "2026-03-01T09:40:00Z", text: "Does it go out today?")])
        let reading = ChatContext(id: id, reading: true)
        XCTAssertEqual(store.around(id), .reading)
        server.answerChat(.success(reading), .success(reading), .success(read))
        await store.loadChat(id)
        XCTAssertEqual(store.around(id), .read(read))
        await store.loadChat(id) // kept in memory: not read again
        XCTAssertEqual(server.chatsAsked, [id, id, id])

        server.answerChat(.success(ChatContext(id: id, error: "The messages could not be read")))
        await store.loadChat(id, fresh: true)
        XCTAssertEqual(store.around(id), .failed)
        server.answerChat(.failure(.unreachable))
        await store.loadChat(id, fresh: true)
        XCTAssertEqual(store.around(id), .failed)
        server.answerChat(.success(read))
        await store.loadChat(id, fresh: true)
        XCTAssertEqual(store.around(id), .read(read))
        XCTAssertEqual(server.chatsAsked, [id, id, id, id + "!", id + "!", id + "!"])
        store.forget()
        XCTAssertEqual(store.chats, [:], "nothing of the messages is kept")
    }

    func testANewTaskAndAReminderGoOutInTheOwnersWords() async throws {
        let store = store()
        _ = await store.connect("127.0.0.1")
        let page = try XCTUnwrap(store.project("checkout"))
        var add = page.add
        add.text = "Gift receipts\nWithout the price."
        let added = await store.act(add, done: "The task is added")
        XCTAssertTrue(added)
        XCTAssertEqual(store.notice, Store.Notice(text: "The task is added"))
        var remind = page.waiting[0].action
        remind.text = "Any news?"
        await store.act(remind, done: page.waiting[0].done)
        XCTAssertEqual(server.acted.map(\.type), ["task.add", "remind"])
        XCTAssertEqual(server.acted[0].scope, "checkout")
        XCTAssertEqual(server.acted[1].id, "jonas-weber")
        XCTAssertEqual(store.projects().title, "My projects")
        XCTAssertEqual(store.projects(all: true).cards.count, 3)
    }
}

extension StoreTests {
    func testSigningOutAsksForThePassphraseAgain() async {
        server = .asksForLogin()
        let store = store()
        _ = await store.connect("127.0.0.1")
        let problem = await store.signIn("correct horse battery staple")
        XCTAssertNil(problem)
        XCTAssertNotNil(store.snapshot)
        XCTAssertTrue(store.system.own)
        await store.signOut()
        XCTAssertEqual(server.signedOut, 1)
        XCTAssertTrue(store.needsLogin)
        XCTAssertNil(store.snapshot, "nothing of the owner's own data stays on screen")
    }

    func testSwitchingTheDataForgetsWhatWasReadAndReadsAgain() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        await store.loadChanges("rr2")
        let wrong = await store.switchData(to: "real", passphrase: "not it")
        XCTAssertEqual(wrong, "That is not the passphrase")
        XCTAssertEqual(server.acted, [], "nothing is switched before the passphrase was taken")
        server.passphrase = "correct horse battery staple"
        let problem = await store.switchData(to: "real", passphrase: "correct horse battery staple")
        XCTAssertNil(problem)
        XCTAssertEqual(server.acted, [Action(type: "mode.set", mode: "real")])
        XCTAssertEqual(store.diffs, [:])
        XCTAssertEqual(store.snapshot?.isOwn, true)
        XCTAssertEqual(store.errors().rows.count, 3)
    }
}

/// A clock the test moves by hand.
final class MovingClock: @unchecked Sendable {
    private let lock = NSLock()
    private var _now: Date

    init(_ now: Date) { _now = now }

    var now: Date {
        get { lock.withLock { _now } }
        set { lock.withLock { _now = newValue } }
    }
}
