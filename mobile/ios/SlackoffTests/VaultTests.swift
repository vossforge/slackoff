// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

import XCTest
@testable import Slackoff

/// Stands in for the Keychain and Face ID: what is kept, and what the owner does at the prompt.
@MainActor
final class PretendVault: PassphraseVault {
    var way: String? = "Face ID"
    var kept: String?
    /// What the owner does when asked to look: nil lets the kept passphrase out.
    var owner: VaultOpening?
    private(set) var asked = 0

    func biometry() -> String? { way }
    func holds() -> Bool { kept != nil }

    func keep(_ passphrase: String) async -> Bool {
        guard way != nil else { return false }
        kept = passphrase
        return true
    }

    func open(reason: String) async -> VaultOpening {
        asked += 1
        if let owner {
            if owner == .gone { kept = nil }
            return owner
        }
        guard let kept, way != nil else { self.kept = nil; return .gone }
        return .passphrase(kept)
    }

    func remove() { kept = nil }
}

@MainActor
final class VaultTests: XCTestCase {
    private static let phrase = "correct horse battery staple"
    private var defaults: UserDefaults!
    private var server: PretendServer!
    private var vault: PretendVault!

    override func setUp() async throws {
        defaults = UserDefaults(suiteName: "tests-" + UUID().uuidString)
        server = .asksForLogin()
        vault = PretendVault()
    }

    private func store() -> Store {
        let server = server!
        return Store(remembered: defaults, clock: { Fixture.now }, vault: vault, connectTo: { _ in server })
    }

    /// A store that signed in once by typing and was started again, as after the app was closed.
    private func restarted() async -> Store {
        let first = store()
        _ = await first.connect("127.0.0.1")
        _ = await first.signIn(Self.phrase)
        first.pause()
        server.sessionAnswer = PretendServer.asksForLogin().sessionAnswer
        server.snapshotAnswer = .failure(.loginNeeded)
        let again = store()
        await again.open()
        return again
    }

    func testATypedPassphraseTheServerTookIsKeptBehindFaceID() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        XCTAssertEqual(store.keepWith, "Face ID", "the sign-in offers to keep it")
        XCTAssertNil(store.unlockWith)

        _ = await store.signIn("a guess")
        XCTAssertNil(vault.kept, "a passphrase the server refused is not kept")

        let problem = await store.signIn(Self.phrase)
        XCTAssertNil(problem)
        XCTAssertEqual(vault.kept, Self.phrase)
        XCTAssertEqual(store.unlockWith, "Face ID")
        XCTAssertNil(store.keepWith, "nothing more to offer")
        store.pause()
    }

    func testNothingIsKeptWhenTheOwnerSaidNo() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        store.keepPassphrase = false
        _ = await store.signIn(Self.phrase)
        XCTAssertNil(vault.kept)
        XCTAssertEqual(store.keepWith, "Face ID")
        XCTAssertFalse(Store(remembered: defaults, vault: vault).keepPassphrase, "the answer is remembered")
        store.pause()
    }

    func testNothingIsOfferedWithoutBiometry() async {
        vault.way = nil
        let store = store()
        _ = await store.connect("127.0.0.1")
        XCTAssertNil(store.keepWith)
        _ = await store.signIn(Self.phrase)
        XCTAssertNil(vault.kept)
        XCTAssertNil(store.unlockWith)
        store.pause()
    }

    func testTheNextTimeFaceIDUnlocksIt() async {
        let store = await restarted()
        XCTAssertTrue(store.needsLogin)
        XCTAssertEqual(store.unlockWith, "Face ID")
        let problem = await store.unlock()
        XCTAssertNil(problem)
        XCTAssertEqual(vault.asked, 1)
        XCTAssertFalse(store.needsLogin)
        XCTAssertEqual(store.snapshot?.isOwn, true)
        store.pause()
    }

    func testChoosingToTypeKeepsThePassphrase() async {
        let store = await restarted()
        vault.owner = .cancelled
        let problem = await store.unlock()
        XCTAssertNil(problem, "typing is the way on; nothing went wrong")
        XCTAssertTrue(store.needsLogin)
        XCTAssertEqual(vault.kept, Self.phrase)
        XCTAssertEqual(store.unlockWith, "Face ID")
    }

    func testChangedBiometryDeletesItAndTypingIsAsked() async {
        let store = await restarted()
        vault.owner = .gone
        let problem = await store.unlock()
        XCTAssertEqual(problem, "Face ID could not unlock the passphrase, so the phone no longer keeps it. Type it, please.")
        XCTAssertTrue(store.needsLogin)
        XCTAssertNil(vault.kept)
        XCTAssertNil(store.unlockWith)
        XCTAssertEqual(store.keepWith, "Face ID", "typing it offers to keep it again")
    }

    func testBiometryTurnedOffDeletesIt() async {
        let store = await restarted()
        vault.way = nil
        await store.open() // the app comes back to the front
        XCTAssertNil(vault.kept)
        XCTAssertNil(store.unlockWith)
        XCTAssertNil(store.keepWith)
    }

    func testAPassphraseChangedOnTheComputerIsDeleted() async {
        let store = await restarted()
        server.passphrase = "a new one"
        let problem = await store.unlock()
        XCTAssertEqual(problem, "The kept passphrase is not taken any more, so the phone no longer keeps it. Type it, please.")
        XCTAssertNil(vault.kept)
        XCTAssertTrue(store.needsLogin)
    }

    func testSigningOutAndForgettingDeleteIt() async {
        var store = await restarted()
        _ = await store.unlock()
        await store.signOut()
        XCTAssertNil(vault.kept)
        XCTAssertNil(store.unlockWith)
        store.pause()

        store = await restarted()
        XCTAssertNotNil(vault.kept)
        store.forget()
        XCTAssertNil(vault.kept)

        store = await restarted()
        store.forgetPassphrase()
        XCTAssertNil(vault.kept)
        XCTAssertNil(store.unlockWith)
        XCTAssertEqual(store.notice?.text, "The phone no longer keeps the passphrase")
    }

    func testSwitchingToOnesOwnDataUnlocksWithFaceID() async {
        server = PretendServer()
        server.passphrase = Self.phrase
        vault.kept = Self.phrase
        let store = store()
        _ = await store.connect("127.0.0.1")
        XCTAssertNil(vault.kept, "a passphrase kept for another server is deleted when an address is typed")
        vault.kept = Self.phrase
        await store.open()
        XCTAssertEqual(store.unlockWith, "Face ID")
        let problem = await store.switchData(to: "real", unlocking: true)
        XCTAssertNil(problem)
        XCTAssertEqual(server.acted, [Action(type: "mode.set", mode: "real")])
        XCTAssertEqual(store.snapshot?.isOwn, true)
        store.pause()
    }
}
