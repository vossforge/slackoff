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

    func act(_ action: Action) async throws -> Snapshot {
        lock.withLock { _acted.append(action) }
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
        XCTAssertEqual(store.home?.sections.first?.title, "The assistant asks")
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
