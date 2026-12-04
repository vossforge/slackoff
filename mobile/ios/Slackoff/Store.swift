// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the app knows and how it stays fresh: the address, the latest
// snapshot, and whether the server can be reached. The screens only read
// this. Of all of it the phone remembers one thing, the address.

import Foundation
import Observation

@MainActor @Observable
final class Store {
    private(set) var address: ServerAddress?
    private(set) var snapshot: Snapshot?
    private(set) var session: SessionInfo?
    /// The server did not answer the last time it was asked.
    private(set) var offline = false
    /// The first read ended, well or badly.
    private(set) var loaded = false
    /// Moves on every half minute, so that "5 min ago" stays honest.
    private(set) var now: Date
    /// One sentence about what the owner just did: that it worked, or why it did not.
    private(set) var notice: Notice?

    struct Notice: Equatable, Sendable {
        var text: String
        var wrong = false
    }

    static let staleAfter: TimeInterval = 15 * 60
    private static let quietFor: TimeInterval = 60 // with nothing heard for this long, the snapshot is asked for
    private static let lateReply: Int64 = 60_000 // a snapshot this much behind the one on screen is a late reply, not news
    private static let addressKey = "serverAddress"

    @ObservationIgnored private let remembered: UserDefaults
    @ObservationIgnored private let connectTo: @Sendable (ServerAddress) -> any Backend
    @ObservationIgnored private let clock: @Sendable () -> Date
    @ObservationIgnored private var backend: (any Backend)?
    @ObservationIgnored private var following: Task<Void, Never>?
    @ObservationIgnored private var ticking: Task<Void, Never>?
    @ObservationIgnored private var lastHeard = Date.distantPast

    init(remembered: UserDefaults = .standard,
         clock: @escaping @Sendable () -> Date = { Date() },
         connectTo: @escaping @Sendable (ServerAddress) -> any Backend = { Server(address: $0) }) {
        self.remembered = remembered
        self.clock = clock
        self.connectTo = connectTo
        now = clock()
        if let text = remembered.string(forKey: Self.addressKey), case .success(let known) = ServerAddress.parse(text) {
            address = known
            backend = connectTo(known)
        }
    }

    var needsLogin: Bool { session?.needsLogin ?? false }

    /// Home in words, as of now.
    var home: HomePage? { snapshot.map { HomePage($0, now: now) } }

    /// The list of tasks in words, as of now.
    var tasks: TasksPage { snapshot.map { TasksPage($0, now: now) } ?? TasksPage() }

    /// A task's page in words; nil when the task is not there any more.
    func task(_ key: String) -> TaskPage? { snapshot.flatMap { TaskPage($0, key: key, now: now) } }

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
        address = nil; backend = nil; snapshot = nil; session = nil
        offline = false; loaded = false; notice = nil
    }

    // MARK: acting

    /// Sends one thing the owner did. Says whether the server took it; a refusal is always put into words.
    @discardableResult
    func act(_ action: Action, done: String? = nil) async -> Bool {
        guard let backend else { return false }
        do {
            take(try await backend.act(action))
            notice = done.map { Notice(text: $0) }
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
    func say(_ text: String) { notice = Notice(text: text) }

    func dismissNotice() { notice = nil }

    // MARK: reading

    /// Reads everything and follows the stream: when the app comes to the front, and after the login.
    func open() async {
        guard let backend else { return }
        now = clock() // the app may have been out of sight for hours
        tick()
        if let said = try? await backend.session() { session = said }
        if needsLogin { signedOut(); return }
        await refresh()
        if !needsLogin { follow() }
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
    func signIn(_ passphrase: String) async -> String? {
        guard let backend else { return "No connection to the server" }
        do {
            try await backend.signIn(passphrase: passphrase)
        } catch ServerError.refused(let words) {
            return words
        } catch {
            return "No connection to the server"
        }
        await open()
        return nil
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
        snapshot = snap
        if session != nil { session?.mode = snap.app.mode }
        offline = false
        loaded = true
        now = clock()
        lastHeard = now
    }

    /// The phone has no login: nothing of the owner's own data stays on screen.
    private func signedOut() {
        session?.signedIn = false
        following?.cancel(); following = nil
        snapshot = nil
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
