// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The client against a real connection: a small listener on this device
// that answers the way the server does and notes what it was sent.

import Network
import XCTest
@testable import Slackoff

/// Answers every request with what the test chose for its path, and keeps the requests.
final class Listener: @unchecked Sendable {
    struct Answer {
        var status = "200 OK"
        var type = "application/json"
        var body = Data()
        /// More lines of the head, each with its line end.
        var headers = ""
        /// Leaves the connection open after the body: a stream.
        var open = false
    }

    private let listener: NWListener
    private let lock = NSLock()
    private var answers: [String: Answer] = [:]
    private var _requests: [String] = []
    private var connections: [NWConnection] = []

    var port: Int { Int(listener.port?.rawValue ?? 0) }
    var requests: [String] { lock.withLock { _requests } }

    init() async throws {
        let parameters = NWParameters.tcp
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        listener = try NWListener(using: parameters)
        listener.newConnectionHandler = { [weak self] connection in self?.serve(connection) }
        let ready = AsyncStream<Void> { continuation in
            listener.stateUpdateHandler = { if case .ready = $0 { continuation.yield(); continuation.finish() } }
        }
        listener.start(queue: .global())
        for await _ in ready { break }
    }

    func answer(_ path: String, _ answer: Answer) { lock.withLock { answers[path] = answer } }

    func answer(_ path: String, json: String, status: String = "200 OK") {
        answer(path, Answer(status: status, body: Data(json.utf8)))
    }

    /// Sends more down every connection left open.
    func send(_ text: String) {
        for connection in lock.withLock({ connections }) { connection.send(content: Data(text.utf8), completion: .idempotent) }
    }

    func stop() {
        listener.cancel()
        for connection in lock.withLock({ connections }) { connection.cancel() }
    }

    private func serve(_ connection: NWConnection) {
        connection.start(queue: .global())
        receive(connection, Data())
    }

    private func receive(_ connection: NWConnection, _ soFar: Data) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 65536) { [weak self] data, _, _, error in
            guard let self, let data, error == nil else { return }
            let all = soFar + data
            guard let end = all.range(of: Data("\r\n\r\n".utf8)) else { return self.receive(connection, all) }
            let head = String(decoding: all[..<end.lowerBound], as: UTF8.self)
            let length = head.split(separator: "\r\n").first { $0.lowercased().hasPrefix("content-length:") }
                .flatMap { Int($0.split(separator: ":")[1].trimmingCharacters(in: .whitespaces)) } ?? 0
            guard all.count - end.upperBound >= length else { return self.receive(connection, all) }
            let whole = String(decoding: all, as: UTF8.self)
            let path = String(head.split(separator: " ").dropFirst().first ?? "")
            let answer = self.lock.withLock {
                self._requests.append(whole)
                return self.answers[path] ?? Answer(status: "404 Not Found", body: Data(#"{"error":"not_found","message":"There is no such address"}"#.utf8))
            }
            var reply = "HTTP/1.1 \(answer.status)\r\nContent-Type: \(answer.type)\r\n" + answer.headers
            reply += answer.open ? "Cache-Control: no-store\r\n\r\n" : "Content-Length: \(answer.body.count)\r\nConnection: close\r\n\r\n"
            connection.send(content: Data(reply.utf8) + answer.body, completion: .contentProcessed { _ in
                if answer.open { self.lock.withLock { self.connections.append(connection) } } else { connection.cancel() }
            })
        }
    }
}

final class ServerTests: XCTestCase {
    private var listener: Listener!

    override func setUp() async throws { listener = try await Listener() }
    override func tearDown() { listener.stop() }

    private func server(renamed: Bool = false) -> Server {
        let base = URL(string: "http://127.0.0.1:\(listener.port)/")!
        return Server(address: ServerAddress(base: base, hostHeader: renamed ? "127.0.0.1:7878" : nil))
    }

    func testTheSnapshotIsRead() async throws {
        listener.answer("/api/snapshot", Listener.Answer(body: Fixture.json))
        let snap = try await server().snapshot()
        XCTAssertEqual(snap, Fixture.snapshot)
        XCTAssertTrue(listener.requests[0].hasPrefix("GET /api/snapshot HTTP/1.1\r\n"))
        XCTAssertTrue(listener.requests[0].contains("Accept: application/json\r\n"))
        XCTAssertFalse(listener.requests[0].lowercased().contains("origin:"), "the app is no web page: it names no origin")
    }

    func testTheServerIsCalledByTheNameItAnswersTo() async throws {
        listener.answer("/api/session", json: #"{"mode":"demo","signedIn":false,"passphraseSet":false}"#)
        _ = try await server(renamed: true).session()
        let hosts = listener.requests[0].split(separator: "\r\n").filter { $0.lowercased().hasPrefix("host:") }
        XCTAssertEqual(hosts, ["Host: 127.0.0.1:7878"], "whatever address the phone used to get there")
    }

    func testWhatIsNotTheAppsServerIsToldApart() async {
        listener.answer("/api/session", Listener.Answer(type: "text/html", body: Data("<html>a router's page</html>".utf8)))
        await assertThrows(.notSlackoff) { _ = try await self.server().session() }
        listener.answer("/api/session", json: #"{"hello":"world"}"#)
        await assertThrows(.notSlackoff) { _ = try await self.server().session() }
        listener.answer("/api/session", Listener.Answer(status: "404 Not Found", type: "text/plain", body: Data("nothing here".utf8)))
        await assertThrows(.notSlackoff) { _ = try await self.server().session() }
    }

    func testThePhoneIsNotSentElsewhere() async {
        listener.answer("/api/session", Listener.Answer(status: "302 Found", headers: "Location: /elsewhere\r\n"))
        listener.answer("/elsewhere", json: #"{"mode":"demo"}"#)
        await assertThrows(.notSlackoff) { _ = try await self.server().session() }
        XCTAssertEqual(listener.requests.count, 1, "the app asked once and did not follow")
    }

    func testTheLoginIsKeptForAsLongAsTheAppRuns() async throws {
        listener.answer("/api/login", Listener.Answer(body: Data(#"{"ok":true}"#.utf8), headers: "Set-Cookie: slackoff_session=pretend; Path=/; HttpOnly; SameSite=Strict\r\n"))
        listener.answer("/api/snapshot", Listener.Answer(body: Fixture.json))
        let server = server(renamed: true)
        try await server.signIn(passphrase: "correct horse battery staple")
        _ = try await server.snapshot()
        XCTAssertTrue(listener.requests[1].contains("Cookie: slackoff_session=pretend\r\n"), "the next request carries it")
        _ = try await self.server().snapshot()
        XCTAssertFalse(listener.requests[2].lowercased().contains("cookie:"), "an app that was started again has none")
    }

    func testRefusalsComeInTheServersWords() async {
        listener.answer("/api/snapshot", json: #"{"error":"login_needed","message":"Sign in to the app first"}"#, status: "401 Unauthorized")
        await assertThrows(.loginNeeded) { _ = try await self.server().snapshot() }
        listener.answer("/api/snapshot", json: #"{"error":"invalid","message":"This address is not the app's own"}"#, status: "403 Forbidden")
        await assertThrows(.refused("This address is not the app's own")) { _ = try await self.server().snapshot() }
        listener.answer("/api/login", json: #"{"error":"wrong","message":"That is not the passphrase"}"#, status: "401 Unauthorized")
        await assertThrows(.refused("That is not the passphrase")) { try await self.server().signIn(passphrase: "a guess") }
    }

    func testNobodyAtTheAddress() async {
        let port = listener.port
        listener.stop()
        let gone = Server(address: ServerAddress(base: URL(string: "http://127.0.0.1:\(port)/")!, hostHeader: nil))
        await assertThrows(.unreachable) { _ = try await gone.snapshot() }
    }

    func testThePassphraseTravelsInTheBodyAndNowhereElse() async throws {
        listener.answer("/api/login", json: #"{"ok":true}"#)
        try await server().signIn(passphrase: "correct horse battery staple")
        let request = listener.requests[0]
        XCTAssertTrue(request.hasPrefix("POST /api/login HTTP/1.1\r\n"))
        XCTAssertTrue(request.contains("Content-Type: application/json\r\n"))
        XCTAssertTrue(request.hasSuffix(#"{"passphrase":"correct horse battery staple"}"#))
        XCTAssertEqual(request.components(separatedBy: "correct horse").count, 2, "once, in the body")
    }

    func testTheChangesOfAPullRequestAreAskedForByItsWholeName() async throws {
        listener.answer("/api/diff?id=lantern%2Fweb%23388", Listener.Answer(body: Fixture.diffJSON))
        let files = try await server().diff("lantern/web#388")
        XCTAssertEqual(files, Fixture.files)
        XCTAssertEqual(files.map(\.name), ["checkout/address-form.ts", "checkout/checkout-page.ts"])
        XCTAssertEqual(files[0].lines[13].number, 14)
        XCTAssertTrue(listener.requests[0].hasPrefix("GET /api/diff?id=lantern%2Fweb%23388 HTTP/1.1\r\n"), "the sign that would end the address is written out")
        listener.answer("/api/diff?id=gone", json: #"{"error":"not_found","message":"This pull request no longer exists"}"#, status: "404 Not Found")
        await assertThrows(.refused("This pull request no longer exists")) { _ = try await self.server().diff("gone") }
    }

    func testAConversationIsAskedForByItsNameAndATasksComesWithTheTask() async throws {
        listener.answer("/api/conversation?scope=review%3Arr2", Listener.Answer(body: Fixture.talkJSON))
        let said = try await server().conversation("review:rr2")
        XCTAssertEqual(said, Fixture.talk)
        XCTAssertEqual(said.turns.map(\.role), ["owner", "assistant"])
        XCTAssertEqual(said.turns[1].steps, ["Looked at the checkout tasks"])
        XCTAssertFalse(said.busy)

        listener.answer("/api/task?key=LAN-204", Listener.Answer(body: Fixture.taskJSON))
        let about = try await server().conversation("task:LAN-204")
        XCTAssertEqual(about.name, "task:LAN-204")
        XCTAssertEqual(about.turns.count, 5)
        XCTAssertTrue(listener.requests[1].hasPrefix("GET /api/task?key=LAN-204 HTTP/1.1\r\n"))

        listener.answer("/api/conversation?scope=general", json: #"{"hello":"world"}"#)
        await assertThrows(.notSlackoff) { _ = try await self.server().conversation("general") }
    }

    func testANoteIsAskedForByItsProjectAndItsName() async throws {
        listener.answer("/api/note?note=guest-checkout-rules&project=checkout", Listener.Answer(body: Fixture.noteJSON))
        let note = try await server().note(project: "checkout", note: "guest-checkout-rules")
        XCTAssertEqual(note, Fixture.note)
        XCTAssertEqual(note.updated, "2026-12-01T19:55:16Z")

        listener.answer("/api/note?note=gone&project=checkout", json: #"{"error":"not_found","message":"No such note"}"#, status: "404 Not Found")
        await assertThrows(.refused("No such note")) { _ = try await self.server().note(project: "checkout", note: "gone") }
    }

    func testTheCodeIsAskedForAsAWholeFileEveryFileOrWhereANameIsUsed() async throws {
        listener.answer("/api/code?file=checkout%2Faddress-form.ts&id=lantern%2Fweb%23388", json: #"{"text":"export const a = 1;\n","note":"As the branch leaves it."}"#)
        let file = try await server().code(id: "lantern/web#388", file: "checkout/address-form.ts")
        XCTAssertEqual(file.text, "export const a = 1;\n")
        XCTAssertEqual(file.note, "As the branch leaves it.")
        XCTAssertTrue(listener.requests[0].hasPrefix("GET /api/code?file=checkout%2Faddress-form.ts&id=lantern%2Fweb%23388 HTTP/1.1\r\n"))

        listener.answer("/api/code?id=lantern%2Fweb%23388", json: #"{"files":["README.md","checkout/address-form.ts"]}"#)
        let all = try await server().codeFiles(id: "lantern/web#388")
        XCTAssertEqual(all.files, ["README.md", "checkout/address-form.ts"])
        XCTAssertTrue(listener.requests[1].hasPrefix("GET /api/code?id=lantern%2Fweb%23388 HTTP/1.1\r\n"))

        listener.answer("/api/code?id=lantern%2Fweb%23388&word=timer", json: #"{"found":[{"file":"a.ts","line":3,"text":"let timer"}],"more":true}"#)
        let found = try await server().findInCode(id: "lantern/web#388", word: "timer")
        XCTAssertEqual(found.found, [Code.Line(file: "a.ts", line: 3, text: "let timer")])
        XCTAssertTrue(found.more)

        listener.answer("/api/code?id=gone", json: #"{"error":"not_found","message":"This pull request no longer exists"}"#, status: "404 Not Found")
        await assertThrows(.refused("This pull request no longer exists")) { _ = try await self.server().codeFiles(id: "gone") }
    }

    func testAFileForTheAssistantTravelsAsItIsWithItsNameInAHeader() async throws {
        listener.answer("/api/attachment", json: #"{"file":{"id":"f1","kind":"voice","seconds":4,"text":"Look here","name":"voice.m4a"}}"#)
        let taken = try await server().attach(data: Data([1, 2, 3]), name: "voice note.m4a", conversation: "task:LAN-204")
        XCTAssertEqual(taken, Attached(id: "f1", kind: "voice", name: "voice.m4a", seconds: 4, text: "Look here"))
        let request = listener.requests[0]
        XCTAssertTrue(request.hasPrefix("POST /api/attachment HTTP/1.1\r\n"))
        XCTAssertTrue(request.contains("Content-Type: application/octet-stream\r\n"))
        XCTAssertTrue(request.contains("X-File-Name: voice%20note.m4a\r\n"))
        XCTAssertTrue(request.contains("X-Conversation: task%3ALAN-204\r\n"))
        XCTAssertTrue(request.hasSuffix("\r\n\r\n\u{1}\u{2}\u{3}"), "the bytes are the body")

        listener.answer("/api/attachment?id=f1", json: #"{"ok":true}"#)
        try await server().detach(id: "f1")
        XCTAssertTrue(listener.requests[1].hasPrefix("DELETE /api/attachment?id=f1 HTTP/1.1\r\n"))
    }

    func testAFileToKnowIsUploadedAndAnsweredWithEverything() async throws {
        listener.answer("/api/knowledge", Listener.Answer(body: Data(#"{"snapshot":"#.utf8) + Fixture.json + Data("}".utf8)))
        let after = try await server().giveFile(data: Data("notes".utf8), name: "team-notes.zip")
        XCTAssertEqual(after, Fixture.snapshot)
        let request = listener.requests[0]
        XCTAssertTrue(request.hasPrefix("POST /api/knowledge HTTP/1.1\r\n"))
        XCTAssertTrue(request.contains("Content-Type: application/octet-stream\r\n"))
        XCTAssertTrue(request.contains("X-File-Name: team-notes.zip\r\n"))
        XCTAssertFalse(request.contains("X-Conversation"))
        XCTAssertTrue(request.hasSuffix("notes"))

        listener.answer("/api/knowledge", json: #"{"error":"too_large","message":"This file is larger than 256 MB"}"#, status: "413 Payload Too Large")
        await assertThrows(.refused("This file is larger than 256 MB")) { _ = try await self.server().giveFile(data: Data("x".utf8), name: "big.zip") }
    }

    func testSigningOutIsPosted() async throws {
        listener.answer("/api/logout", json: #"{"ok":true}"#)
        try await server().signOut()
        XCTAssertTrue(listener.requests[0].hasPrefix("POST /api/logout HTTP/1.1\r\n"))
    }

    func testWhatTheOwnerDoesIsPostedAndAnsweredWithEverything() async throws {
        listener.answer("/api/action", Listener.Answer(body: Data(#"{"snapshot":"#.utf8) + Fixture.json + Data("}".utf8)))
        let after = try await server().act(Action(type: "question.answer", id: "q1", answer: "yes"))
        XCTAssertEqual(after, Fixture.snapshot)
        let request = listener.requests[0]
        XCTAssertTrue(request.hasPrefix("POST /api/action HTTP/1.1\r\n"))
        XCTAssertTrue(request.contains("Content-Type: application/json\r\n"))
        let body = Data(request.components(separatedBy: "\r\n\r\n")[1].utf8)
        XCTAssertEqual(try JSONSerialization.jsonObject(with: body) as? [String: String], ["type": "question.answer", "id": "q1", "answer": "yes"],
                       "only what is set travels")

        listener.answer("/api/action", json: #"{"error":"invalid","message":"This question is answered already"}"#, status: "400 Bad Request")
        await assertThrows(.refused("This question is answered already")) { _ = try await self.server().act(Action(type: "question.answer", id: "q1", answer: "no")) }
        listener.answer("/api/action", json: #"{"ok":true}"#)
        await assertThrows(.notSlackoff) { _ = try await self.server().act(Action(type: "message.sent", id: "m1")) }
    }

    func testTheStreamGivesEverySnapshotAsItArrives() async throws {
        let first = "retry: 5000\n\nevent: snapshot\ndata: \(String(decoding: try JSONSerialization.data(withJSONObject: JSONSerialization.jsonObject(with: Fixture.json)), as: UTF8.self))\n\n"
        listener.answer("/api/events", Listener.Answer(type: "text/event-stream", body: Data(first.utf8), open: true))
        var stream = server().events().makeAsyncIterator()
        let one = try await stream.next()
        XCTAssertEqual(one, Fixture.snapshot)
        XCTAssertTrue(listener.requests[0].contains("Accept: text/event-stream\r\n"))

        listener.send(": still here\n\nevent: snapshot\ndata: {broken\n\nevent: snapshot\ndata: {\"fetchedAt\":\"2026-12-04T19:00:00Z\",\"app\":{\"mode\":\"demo\"}}\n\n")
        let two = try await stream.next()
        XCTAssertEqual(two?.fetchedAt, "2026-12-04T19:00:00Z", "a broken frame is skipped, the next one is read")

        listener.stop()
        do {
            let three = try await stream.next()
            XCTAssertNil(three, "a stream that ended gives nothing more")
        } catch {
            XCTAssertEqual(error as? ServerError, .unreachable)
        }
    }

    func testAStreamThatNeedsTheLoginSaysSo() async {
        listener.answer("/api/events", json: #"{"error":"login_needed","message":"Sign in to the app first"}"#, status: "401 Unauthorized")
        await assertThrows(.loginNeeded) {
            for try await _ in self.server().events() {}
        }
    }

    private func assertThrows(_ expected: ServerError, _ work: @escaping () async throws -> Void, file: StaticString = #filePath, line: UInt = #line) async {
        do {
            try await work()
            XCTFail("nothing was thrown", file: file, line: line)
        } catch {
            XCTAssertEqual(error as? ServerError, expected, file: file, line: line)
        }
    }
}
