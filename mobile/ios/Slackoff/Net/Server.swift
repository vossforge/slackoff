// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The server, as the app talks to it: the same addresses the browser client
// uses. Nothing is kept on the phone: no cache, and the login lives in
// memory only, so it ends when the app is closed.

import Foundation

/// What the server says about the login; it gives nothing else away.
struct SessionInfo: Decodable, Equatable, Sendable {
    var mode = "demo"
    var passphraseSet = false
    var signedIn = false
    /// The server keeps what it is given, so the owner's own data can be connected to it.
    var canConnect = false

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        guard c.contains(Field("mode")) else { throw ServerError.notSlackoff }
        mode = c.read("mode", or: "demo")
        passphraseSet = c.read("passphraseSet", or: false)
        signedIn = c.read("signedIn", or: false)
        canConnect = c.read("canConnect", or: false)
    }

    /// The owner's own data is on the server and this phone has no login for it.
    var needsLogin: Bool { mode == "real" && !signedIn }
}

enum ServerError: Error, Equatable {
    /// No answer at all: the computer is off, asleep, or not in reach.
    case unreachable
    /// The server holds the owner's own data and wants the passphrase first.
    case loginNeeded
    /// The server answered and said no, in its own words.
    case refused(String)
    /// Something answers at the address, and it is not this app's server.
    case notSlackoff
    /// The server does not know this phone's device key (any more).
    case deviceUnknown
}

/// What the app needs from a server; the tests put a pretend one in its place.
protocol Backend: Sendable {
    func session() async throws -> SessionInfo
    func snapshot() async throws -> Snapshot
    /// Every new snapshot, for as long as the connection holds.
    func events() -> AsyncThrowingStream<Snapshot, Error>
    func signIn(passphrase: String) async throws
    /// Ends the login of this phone.
    func signOut() async throws
    /// Sends one thing the owner did; the answer is everything as it stands after it.
    func act(_ action: Action) async throws -> Snapshot
    /// Applies the app's own code after a change, or puts the line about it away: "apply" or "dismiss".
    func applyCode(_ what: String) async throws -> Snapshot
    /// The changes of a pull request, read when its page is opened.
    func diff(_ id: String) async throws -> [DiffFile]
    /// A conversation with the assistant by its name: "general", "review:<id>", "task:<key>".
    func conversation(_ scope: String) async throws -> Conversation
    /// What there is to read about one task beyond the snapshot: its ticket and its conversation.
    func task(_ key: String) async throws -> TaskExtras
    /// Something written down about a project, read when its page is opened.
    func note(project: String, note: String) async throws -> NoteText
    /// A waiting chat message and the messages around it, read when it is opened; `fresh` reads them again.
    func chat(_ id: String, fresh: Bool) async throws -> ChatContext
    /// The team lead's view, read while its page is open; the server refuses it while it is off.
    func team() async throws -> Team
    /// One whole file of a pull request, as its latest commit holds it.
    func code(id: String, file: String) async throws -> Code
    /// Every file of the project, as the pull request leaves it.
    func codeFiles(id: String) async throws -> Code
    /// The lines of the project on which a name stands.
    func findInCode(id: String, word: String) async throws -> Code
    /// Hands a picture or a recording to the server for the next message of a conversation; it says what it made of it.
    func attach(data: Data, name: String, conversation: String) async throws -> Attached
    /// Forgets a file that will not be sent after all.
    func detach(id: String) async throws
    /// Gives the assistant a file to know; the answer is everything as it stands after it.
    func giveFile(data: Data, name: String) async throws -> Snapshot
    /// Tells the server this phone wants to hear what waits for the owner. Without `existingKey` a new device is
    /// registered and its key given back; with it, that device's push token is brought up to date.
    func registerDevice(token: String, sandbox: Bool, existingKey: String?) async throws -> Registered
    /// The server forgets this phone; it sends nothing to it any more.
    func forgetDevice(key: String) async throws
    /// What waits for the owner now, asked with the device key.
    func attention(key: String) async throws -> [AttentionItem]
}

/// The app's server never sends the phone elsewhere; what does is not it.
private final class StaysHere: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest) async -> URLRequest? {
        nil
    }
}

struct Server: Backend {
    let address: ServerAddress
    private let http: URLSession

    init(address: ServerAddress) {
        self.address = address
        let config = URLSessionConfiguration.ephemeral // cookies and answers stay in memory
        config.requestCachePolicy = .reloadIgnoringLocalCacheData
        config.timeoutIntervalForRequest = 15
        config.waitsForConnectivity = false
        http = URLSession(configuration: config, delegate: StaysHere(), delegateQueue: nil)
    }

    func request(_ path: String, query: [String: String] = [:], post body: Data? = nil) -> URLRequest {
        // every sign that means something in an address is written out, so an id with "#" or "&" in it arrives whole
        var url = address.base.appending(path: path)
        if !query.isEmpty {
            var plain = CharacterSet.alphanumerics
            plain.insert(charactersIn: "-._~")
            let asked = query.sorted { $0.key < $1.key }.map { $0.key + "=" + ($0.value.addingPercentEncoding(withAllowedCharacters: plain) ?? "") }.joined(separator: "&")
            url = URL(string: url.absoluteString + "?" + asked) ?? url
        }
        var r = URLRequest(url: url)
        r.setValue("application/json", forHTTPHeaderField: "Accept")
        if let host = address.hostHeader { r.setValue(host, forHTTPHeaderField: "Host") }
        if let body {
            r.httpMethod = "POST"
            r.httpBody = body
            r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        return r
    }

    func session() async throws -> SessionInfo {
        try await read(SessionInfo.self, request("api/session"))
    }

    func snapshot() async throws -> Snapshot {
        try await read(Snapshot.self, request("api/snapshot"))
    }

    func signIn(passphrase: String) async throws {
        let body = try JSONEncoder().encode(["passphrase": passphrase])
        _ = try await read(Empty.self, request("api/login", post: body))
    }

    func signOut() async throws {
        _ = try await read(Empty.self, request("api/logout", post: Data("{}".utf8)))
    }

    func act(_ action: Action) async throws -> Snapshot {
        try await read(Done.self, request("api/action", post: try JSONEncoder().encode(action))).snapshot
    }

    func applyCode(_ what: String) async throws -> Snapshot {
        try await read(Done.self, request("api/apply", post: try JSONEncoder().encode(["do": what]))).snapshot
    }

    func diff(_ id: String) async throws -> [DiffFile] {
        try await read(Diff.self, request("api/diff", query: ["id": id])).files
    }

    func conversation(_ scope: String) async throws -> Conversation {
        // a task's conversation comes with what else is read about the task
        if scope.hasPrefix("task:") { return try await task(String(scope.dropFirst(5))).conversation }
        return try await read(Conversation.self, request("api/conversation", query: ["scope": scope]))
    }

    func task(_ key: String) async throws -> TaskExtras {
        try await read(TaskExtras.self, request("api/task", query: ["key": key]))
    }

    func note(project: String, note: String) async throws -> NoteText {
        try await read(NoteText.self, request("api/note", query: ["project": project, "note": note]))
    }

    func chat(_ id: String, fresh: Bool) async throws -> ChatContext {
        try await read(ChatContext.self, request("api/chat", query: fresh ? ["id": id, "fresh": "1"] : ["id": id]))
    }

    func team() async throws -> Team {
        try await read(Team.self, request("api/team"))
    }

    func code(id: String, file: String) async throws -> Code {
        try await read(Code.self, request("api/code", query: ["id": id, "file": file]))
    }

    func codeFiles(id: String) async throws -> Code {
        try await read(Code.self, request("api/code", query: ["id": id]))
    }

    func findInCode(id: String, word: String) async throws -> Code {
        try await read(Code.self, request("api/code", query: ["id": id, "word": word]))
    }

    /// A file goes as it is, with its name in a header, so that the name is in no address and no log.
    func upload(_ path: String, _ data: Data, name: String, conversation: String? = nil) -> URLRequest {
        var r = request(path, post: data)
        r.setValue("application/octet-stream", forHTTPHeaderField: "Content-Type")
        r.setValue(String(Self.escaped(name).prefix(200)), forHTTPHeaderField: "X-File-Name")
        if let conversation { r.setValue(Self.escaped(conversation), forHTTPHeaderField: "X-Conversation") }
        return r
    }

    /// Written out as the browser's encodeURIComponent does.
    static func escaped(_ text: String) -> String {
        var plain = CharacterSet.alphanumerics.intersection(CharacterSet(charactersIn: Unicode.Scalar(0)..<Unicode.Scalar(128)))
        plain.insert(charactersIn: "-_.!~*'()")
        return text.addingPercentEncoding(withAllowedCharacters: plain) ?? ""
    }

    func attach(data: Data, name: String, conversation: String) async throws -> Attached {
        try await read(Taken.self, upload("api/attachment", data, name: name, conversation: conversation)).file
    }

    func detach(id: String) async throws {
        var r = request("api/attachment", query: ["id": id])
        r.httpMethod = "DELETE"
        _ = try await read(Empty.self, r)
    }

    func giveFile(data: Data, name: String) async throws -> Snapshot {
        try await read(Done.self, upload("api/knowledge", data, name: name)).snapshot
    }

    /// The device key goes in a header of its own, never in an address.
    private func device(_ r: URLRequest, key: String?) -> URLRequest {
        var r = r
        if let key { r.setValue("Bearer " + key, forHTTPHeaderField: "Authorization") }
        return r
    }

    private struct DeviceBody: Encodable {
        var platform = "ios"
        var token: String
        var sandbox: Bool
    }

    func registerDevice(token: String, sandbox: Bool, existingKey: String?) async throws -> Registered {
        let body = try JSONEncoder().encode(DeviceBody(token: token, sandbox: sandbox))
        return try await read(Registered.self, device(request("api/devices", post: body), key: existingKey))
    }

    func forgetDevice(key: String) async throws {
        var r = device(request("api/devices"), key: key)
        r.httpMethod = "DELETE"
        _ = try await read(Empty.self, r)
    }

    func attention(key: String) async throws -> [AttentionItem] {
        try await read(Attention.self, device(request("api/attention"), key: key)).items
    }

    private struct Taken: Decodable {
        var file: Attached

        init(from decoder: Decoder) throws {
            file = try decoder.container(keyedBy: Field.self).decode(Attached.self, forKey: Field("file"))
        }
    }

    private struct Done: Decodable {
        var snapshot: Snapshot

        init(from decoder: Decoder) throws {
            snapshot = try decoder.container(keyedBy: Field.self).decode(Snapshot.self, forKey: Field("snapshot"))
        }
    }

    func events() -> AsyncThrowingStream<Snapshot, Error> {
        var r = request("api/events")
        r.setValue("text/event-stream", forHTTPHeaderField: "Accept")
        r.timeoutInterval = 70 // the server says "still here" every 25 seconds; silence this long means it is gone
        let (http, request) = (http, r)
        return AsyncThrowingStream { continuation in
            let reading = Task {
                do {
                    let (bytes, response) = try await http.bytes(for: request)
                    try Self.check(response, body: nil)
                    var parser = EventStreamParser(), chunk: [UInt8] = []
                    for try await byte in bytes {
                        chunk.append(byte)
                        guard byte == 0x0A else { continue }
                        for event in parser.take(chunk) where event.name == "snapshot" {
                            // a broken frame is skipped
                            if let snap = try? JSONDecoder().decode(Snapshot.self, from: Data(event.data.utf8)) { continuation.yield(snap) }
                        }
                        chunk.removeAll(keepingCapacity: true)
                    }
                    continuation.finish()
                } catch let error as ServerError {
                    continuation.finish(throwing: error)
                } catch {
                    continuation.finish(throwing: ServerError.unreachable)
                }
            }
            continuation.onTermination = { _ in reading.cancel() }
        }
    }

    private struct Refusal: Decodable {
        var error = ""
        var message = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            error = c.read("error", or: "")
            message = c.read("message", or: "")
        }
    }

    private func read<T: Decodable>(_ type: T.Type, _ request: URLRequest) async throws -> T {
        let data: Data, response: URLResponse
        do { (data, response) = try await http.data(for: request) } catch { throw ServerError.unreachable }
        try Self.check(response, body: data)
        // an answer of another shape comes from something that is not this app's server
        do { return try JSONDecoder().decode(type, from: data) } catch { throw ServerError.notSlackoff }
    }

    /// Turns an answer that is not a yes into what it means. A stream has no body to read.
    private static func check(_ response: URLResponse, body: Data?) throws {
        guard let http = response as? HTTPURLResponse else { throw ServerError.unreachable }
        guard !(200..<300).contains(http.statusCode) else { return }
        guard let body else { throw http.statusCode == 401 ? ServerError.loginNeeded : ServerError.refused("The server did not answer") }
        guard let refusal = try? JSONDecoder().decode(Refusal.self, from: body), !refusal.error.isEmpty else { throw ServerError.notSlackoff }
        if http.statusCode == 401, refusal.error == "login_needed" { throw ServerError.loginNeeded }
        if http.statusCode == 401, refusal.error == "device_unknown" { throw ServerError.deviceUnknown }
        throw ServerError.refused(refusal.message.isEmpty ? "The server refused this" : refusal.message)
    }
}
