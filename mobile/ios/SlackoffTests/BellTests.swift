// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Notifications against a pretend phone and a pretend server: when the phone
// is registered and forgotten, which waiting things ring, and where a tapped
// notification leads. Then the device addresses against a real connection.

import XCTest
@testable import Slackoff

/// Stands in for the phone's notifications and its Keychain: what the owner allowed, what rang, and the kept key.
@MainActor
final class PretendBell: Bell {
    /// What the owner answers when asked to allow notifications.
    var allows = true
    var kept: String?
    /// Each notification as "id|text|open".
    private(set) var rung: [String] = []
    private(set) var listening = 0
    private(set) var planned = 0
    private(set) var unplanned = 0

    func ask() async -> Bool { allows }
    func allowed() async -> Bool { allows }
    func ring(id: String, text: String, open: String) { rung.append([id, text, open].joined(separator: "|")) }
    func listen() { listening += 1 }
    func plan() { planned += 1 }
    func unplan() { unplanned += 1 }
    func key() -> String? { kept }
    func keep(key: String) { kept = key }
    func dropKey() { kept = nil }
}

@MainActor
final class BellTests: XCTestCase {
    private static let key = "device-key-1"
    private var defaults: UserDefaults!
    private var server: PretendServer!
    private var bell: PretendBell!

    override func setUp() async throws {
        defaults = UserDefaults(suiteName: "tests-" + UUID().uuidString)
        server = PretendServer()
        bell = PretendBell()
    }

    private func store() -> Store {
        let server = server!
        return Store(remembered: defaults, clock: { Fixture.now }, bell: bell, connectTo: { _ in server })
    }

    /// A store connected to the pretend server, with notifications on.
    private func turnedOn() async -> Store {
        let store = store()
        _ = await store.connect("127.0.0.1")
        await store.setNotifications(on: true)
        return store
    }

    private func eventually(_ what: String, _ done: @MainActor () -> Bool) async {
        for _ in 0..<200 where !done() { try? await Task.sleep(for: .milliseconds(10)) }
        XCTAssertTrue(done(), what)
    }

    private static func item(_ id: String, _ text: String = "Your review is asked") -> AttentionItem {
        AttentionItem(id: id, kind: "review", text: text, open: id)
    }

    func testTurningOnRegistersThePhoneAndKeepsItsKey() async {
        let store = await turnedOn()
        XCTAssertTrue(store.notify)
        XCTAssertNil(store.notifyProblem)
        XCTAssertEqual(server.registered, [" \(Store.sandbox) -"], "a new device, with no push token yet")
        XCTAssertEqual(bell.kept, Self.key)
        XCTAssertEqual(bell.listening, 1, "a push token is asked for")
        XCTAssertEqual(bell.planned, 1, "the check in the background is planned")
        XCTAssertEqual(server.attentionAsked, [Self.key])
        XCTAssertTrue(Store(remembered: defaults).notify, "the choice is remembered")
        store.pause()
    }

    func testNothingHappensWhenThePhoneSaysNo() async {
        bell.allows = false
        let store = store()
        _ = await store.connect("127.0.0.1")
        await store.setNotifications(on: true)
        XCTAssertFalse(store.notify)
        XCTAssertEqual(store.notifyProblem, "Notifications are turned off for Slackoff in the phone's Settings. Turn them on there first.")
        XCTAssertEqual(server.registered, [])
        XCTAssertNil(bell.kept)
        XCTAssertEqual(bell.planned, 0)
        store.pause()
    }

    func testAServerThatRefusesLeavesItOff() async {
        server.registerAnswer = .failure(.loginNeeded)
        let store = await turnedOn()
        XCTAssertFalse(store.notify)
        XCTAssertEqual(store.notifyProblem, "Sign in first")
        XCTAssertNil(bell.kept)
        store.pause()
    }

    func testWhatWaitedBeforeAndWhatWasSeenDoesNotRing() async {
        server.attentionAnswer = .success([Self.item("review:r1"), Self.item("task:LAN-1", "A task waits for your answer")])
        let store = await turnedOn()
        XCTAssertEqual(bell.rung, [], "what waits when it is turned on is old news")

        await store.checkAttention()
        XCTAssertEqual(bell.rung, [])

        server.attentionAnswer = .success([Self.item("review:r1"), Self.item("changes:lantern/web#388", "Your pull request has new comments")])
        await store.checkAttention()
        XCTAssertEqual(bell.rung, ["changes:lantern/web#388|Your pull request has new comments|changes:lantern/web#388"], "one notification for the one new thing")

        await store.checkAttention()
        XCTAssertEqual(bell.rung.count, 1, "nothing rings twice")
        store.pause()
    }

    func testWhatIsSeenWhileTheAppIsOpenDoesNotRingLater() async {
        let store = await turnedOn()
        server.attentionAnswer = .success([Self.item("review:r2")])
        await store.open() // the app came to the front
        XCTAssertEqual(bell.rung, [])
        await store.checkInBackground()
        XCTAssertEqual(bell.rung, [])
        XCTAssertEqual(bell.planned, 2, "each check plans the next")
        store.pause()
    }

    func testMoreThanThreeNewThingsMakeOneNotification() async {
        let store = await turnedOn()
        server.attentionAnswer = .success((1...4).map { Self.item("review:r\($0)") })
        await store.checkInBackground()
        XCTAssertEqual(bell.rung, ["attention|4 new things wait for you|home"])

        server.attentionAnswer = .success((1...7).map { Self.item("review:r\($0)") })
        await store.checkAttention()
        XCTAssertEqual(Array(bell.rung.dropFirst()), (5...7).map { "review:r\($0)|Your review is asked|review:r\($0)" }, "three new ones ring one by one")
        XCTAssertEqual(bell.rung.count, 4)
        store.pause()
    }

    func testAPhoneTheServerForgotIsRegisteredAgain() async {
        let store = await turnedOn()
        server.registerAnswer = .success(Registered(id: "d2", key: "device-key-2"))
        server.attentionAnswer = .failure(.deviceUnknown)
        await store.checkAttention()
        XCTAssertTrue(store.notify)
        XCTAssertEqual(bell.kept, "device-key-2")
        XCTAssertEqual(server.registered.last, " \(Store.sandbox) -", "as a new device")
        XCTAssertEqual(bell.rung, [])
        store.pause()
    }

    func testAPhoneTheServerForgotAndDoesNotTakeAgainTurnsItOff() async {
        let store = await turnedOn()
        let unplanned = bell.unplanned
        server.registerAnswer = .failure(.loginNeeded)
        server.attentionAnswer = .failure(.deviceUnknown)
        await store.checkAttention()
        XCTAssertFalse(store.notify)
        XCTAssertNil(bell.kept)
        XCTAssertEqual(bell.unplanned, unplanned + 1)
        XCTAssertEqual(store.notifyProblem, "The server no longer knows this phone, so notifications are off. Turn them on again.")
        store.pause()
    }

    func testAKnownPhoneIsToldAgainWhenTheAppOpens() async {
        let store = await turnedOn()
        await store.open() // also after each sign-in, which opens the app's data again
        XCTAssertEqual(server.registered.last, " \(Store.sandbox) \(Self.key)", "with its key, while the login is live")
        XCTAssertEqual(bell.kept, Self.key)

        server.registerAnswer = .failure(.deviceUnknown)
        await store.open()
        XCTAssertFalse(store.notify, "a forgotten key that cannot be registered again turns it off")
        store.pause()
    }

    func testAServerOutOfReachOrWantingASignInChangesNothing() async {
        let store = await turnedOn()
        for problem: ServerError in [.unreachable, .loginNeeded] {
            server.attentionAnswer = .failure(problem)
            await store.checkInBackground()
            XCTAssertTrue(store.notify)
            XCTAssertNil(store.notifyProblem)
            XCTAssertEqual(bell.kept, Self.key)
            XCTAssertEqual(bell.rung, [])
        }
        store.pause()
    }

    func testTurningOffForgetsThePhone() async {
        let store = await turnedOn()
        let unplanned = bell.unplanned
        await store.setNotifications(on: false)
        XCTAssertFalse(store.notify)
        XCTAssertNil(bell.kept)
        XCTAssertEqual(server.forgotten, [Self.key])
        XCTAssertEqual(bell.unplanned, unplanned + 1)
        server.attentionAnswer = .success([Self.item("review:r1")])
        await store.checkAttention()
        XCTAssertEqual(server.attentionAsked.count, 1, "nothing is asked any more")
        store.pause()
    }

    func testSigningOutForgetsThePhone() async {
        let store = await turnedOn()
        await store.signOut()
        XCTAssertFalse(store.notify)
        XCTAssertNil(bell.kept)
        XCTAssertEqual(server.forgotten, [Self.key])
        store.pause()
    }

    func testAnotherAddressForgetsThePhone() async {
        var store = await turnedOn()
        _ = await store.connect("127.0.0.2")
        XCTAssertFalse(store.notify)
        XCTAssertNil(bell.kept)
        XCTAssertEqual(server.forgotten, [Self.key])
        store.pause()

        store = await turnedOn()
        store.forget()
        XCTAssertFalse(store.notify)
        XCTAssertNil(bell.kept)
        await eventually("the server is asked to forget the phone") { self.server.forgotten.count == 2 }
    }

    func testThePushTokenGoesToTheServerWithTheKey() async {
        let store = store()
        _ = await store.connect("127.0.0.1")
        await store.pushTokenArrived(Data([0x0a, 0xff, 0x10]))
        XCTAssertEqual(server.registered, [], "with notifications off, the token stays on the phone")

        await store.setNotifications(on: true)
        XCTAssertEqual(server.registered, ["0aff10 \(Store.sandbox) -"], "a token known already goes with the registration")

        await store.pushTokenArrived(Data([0xbe, 0xef]))
        XCTAssertEqual(server.registered.last, "beef \(Store.sandbox) \(Self.key)")
        XCTAssertEqual(bell.kept, Self.key, "the key stays as it was")
        store.pause()
    }

    func testATappedNotificationOpensItsPage() {
        let store = store()
        store.open(notification: "review:r1")
        XCTAssertEqual(store.opening?.place, .review("r1"))
        store.opened()
        XCTAssertNil(store.opening)
        store.open(notification: "home")
        XCTAssertNotNil(store.opening, "Home is opened too")
        XCTAssertNil(store.opening?.place)
    }

    func testWhereEachNotificationLeads() {
        XCTAssertEqual(AttentionItem.place("task:LAN-204"), .task("LAN-204"))
        XCTAssertEqual(AttentionItem.place("changes:lantern/web#388"), .changes("lantern/web#388"))
        XCTAssertEqual(AttentionItem.place("review:r1"), .review("r1"))
        XCTAssertEqual(AttentionItem.place("review:a:b"), .review("a:b"), "the id may hold a colon")
        XCTAssertNil(AttentionItem.place("home"))
        XCTAssertNil(AttentionItem.place("review:"))
        XCTAssertNil(AttentionItem.place("something:new"), "what this app does not know opens Home")
    }

    func testWhatWaitsIsRead() throws {
        let json = #"""
        {"mode":"real","items":[
          {"id":"review:r1","kind":"review","text":"Your review is asked","open":"review:r1"},
          {"id":"task:LAN-1","kind":"task","text":"A task waits for you","open":"task:LAN-1","more":1},
          {"kind":"task","text":"No id"},
          {"id":"home:1","text":"Something waits"}
        ]}
        """#
        let read = try JSONDecoder().decode(Attention.self, from: Data(json.utf8))
        XCTAssertEqual(read.mode, "real")
        XCTAssertEqual(read.items, [
            AttentionItem(id: "review:r1", kind: "review", text: "Your review is asked", open: "review:r1"),
            AttentionItem(id: "task:LAN-1", kind: "task", text: "A task waits for you", open: "task:LAN-1"),
            AttentionItem(id: "home:1", kind: "", text: "Something waits", open: "home"),
        ])
        XCTAssertEqual(read.items[0].place, .review("r1"))
        XCTAssertThrowsError(try JSONDecoder().decode(Attention.self, from: Data(#"{"hello":"world"}"#.utf8)))
    }
}

/// The device addresses against a real connection.
final class DeviceServerTests: XCTestCase {
    private var listener: Listener!

    override func setUp() async throws { listener = try await Listener() }
    override func tearDown() { listener.stop() }

    private func server() -> Server {
        Server(address: ServerAddress(base: URL(string: "http://127.0.0.1:\(listener.port)/")!, hostHeader: nil))
    }

    private func header(_ request: String, _ name: String) -> [String] {
        request.split(separator: "\r\n").filter { $0.lowercased().hasPrefix(name.lowercased() + ":") }.map(String.init)
    }

    func testANewDeviceIsRegisteredWithoutAKey() async throws {
        listener.answer("/api/devices", json: #"{"id":"d1","key":"k-new"}"#)
        let device = try await server().registerDevice(token: "", sandbox: true, existingKey: nil)
        XCTAssertEqual(device, Registered(id: "d1", key: "k-new"))
        let request = listener.requests[0]
        XCTAssertTrue(request.hasPrefix("POST /api/devices HTTP/1.1\r\n"))
        XCTAssertTrue(request.contains("Content-Type: application/json\r\n"))
        XCTAssertEqual(header(request, "Authorization"), [])
        let body = try JSONSerialization.jsonObject(with: Data(request.components(separatedBy: "\r\n\r\n")[1].utf8)) as? [String: Any]
        XCTAssertEqual(body?["platform"] as? String, "ios")
        XCTAssertEqual(body?["token"] as? String, "")
        XCTAssertEqual(body?["sandbox"] as? Bool, true)
    }

    func testAKnownDeviceIsNamedByItsKeyInAHeader() async throws {
        listener.answer("/api/devices", json: #"{"id":"d1"}"#)
        let device = try await server().registerDevice(token: "0aff", sandbox: false, existingKey: "k-1")
        XCTAssertEqual(device, Registered(id: "d1"))
        let request = listener.requests[0]
        XCTAssertEqual(header(request, "Authorization"), ["Authorization: Bearer k-1"])
        XCTAssertTrue(request.contains(#""token":"0aff""#))
        XCTAssertFalse(request.split(separator: "\r\n")[0].contains("k-1"), "the key is in no address")
    }

    func testADeviceIsForgotten() async throws {
        listener.answer("/api/devices", json: #"{"ok":true}"#)
        try await server().forgetDevice(key: "k-1")
        let request = listener.requests[0]
        XCTAssertTrue(request.hasPrefix("DELETE /api/devices HTTP/1.1\r\n"))
        XCTAssertEqual(header(request, "Authorization"), ["Authorization: Bearer k-1"])
    }

    func testWhatWaitsIsAskedWithTheKey() async throws {
        listener.answer("/api/attention", json: #"{"mode":"demo","items":[{"id":"review:r1","kind":"review","text":"Your review is asked","open":"review:r1"}]}"#)
        let items = try await server().attention(key: "k-1")
        XCTAssertEqual(items.map(\.id), ["review:r1"])
        let request = listener.requests[0]
        XCTAssertTrue(request.hasPrefix("GET /api/attention HTTP/1.1\r\n"))
        XCTAssertEqual(header(request, "Authorization"), ["Authorization: Bearer k-1"])
    }

    func testAnUnknownDeviceIsToldApart() async {
        listener.answer("/api/attention", json: #"{"error":"device_unknown","message":"This device is not known"}"#, status: "401 Unauthorized")
        do {
            _ = try await server().attention(key: "k-old")
            XCTFail("nothing was thrown")
        } catch {
            XCTAssertEqual(error as? ServerError, .deviceUnknown)
        }
        listener.answer("/api/devices", json: #"{"error":"login_needed","message":"Sign in first"}"#, status: "401 Unauthorized")
        do {
            _ = try await server().registerDevice(token: "", sandbox: true, existingKey: nil)
            XCTFail("nothing was thrown")
        } catch {
            XCTAssertEqual(error as? ServerError, .loginNeeded)
        }
    }
}
