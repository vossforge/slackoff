// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The errors of the week and the System page say what the browser client
// says for the same snapshot.

import XCTest
@testable import Slackoff

final class ErrorsPageTests: XCTestCase {
    private func page(_ snapshot: Snapshot = Fixture.snapshot, filter: String = "open", words: String = "") -> ErrorsPage {
        ErrorsPage(snapshot, filter: filter, words: words, now: Fixture.now)
    }

    func testWhatNobodyReactedToComesFirstThenTheNewest() {
        let page = page()
        XCTAssertEqual(page.note, "Alerts of the last 7 days, read 35 min ago")
        XCTAssertFalse(page.failed)
        XCTAssertNil(page.nothing)
        XCTAssertEqual(page.filters.map(\.label), ["All 3", "Nobody reacted 1", "Somebody reacted 1", "With my mark 1", "Hidden 0"])
        XCTAssertEqual(page.rows.map(\.id), ["payment-timeout", "search-index-lag", "image-resize-oom"])
        let first = page.rows[0]
        XCTAssertEqual(first.title, "Payment provider fell asleep mid-payment")
        XCTAssertEqual(first.text, "ERROR payment: provider call timed out after 10s (route /pay)")
        XCTAssertEqual([first.times, first.last, first.state, first.kind], ["3×", "3 hours ago", "Nobody reacted", "new"])
        XCTAssertEqual(first.logs, "https://logs.example.test/search?q=payment-timeout")
        XCTAssertEqual(first.alert, "https://chat.example.test/archives/alerts/p5001")
        XCTAssertEqual(first.marks.map(\.label), ["On it", "Checked", "Hide"])
        XCTAssertEqual(first.marks[2].action, Action(type: "error.mark", id: "payment-timeout", mark: "fine"))
        XCTAssertNil(first.again)
        XCTAssertEqual([page.rows[1].state, page.rows[1].kind, page.rows[1].last], ["I am on it", "mine", "9 hours ago"])
        XCTAssertEqual(page.rows[1].marks.map(\.on), [true, false, false])
        XCTAssertEqual(page.rows[1].marks[0].action, Action(type: "error.mark", id: "search-index-lag", mark: ""), "pressing the same mark again takes it off")
        XCTAssertEqual([page.rows[2].state, page.rows[2].last], ["Somebody reacted", "3 days ago"])
    }

    func testTheListIsNarrowedByStateAndByWords() {
        XCTAssertEqual(page(filter: "mine").rows.map(\.id), ["search-index-lag"])
        XCTAssertEqual(page(filter: "reacted").rows.map(\.id), ["image-resize-oom"])
        XCTAssertEqual(page(words: " RESIZER ").rows.map(\.id), ["image-resize-oom"], "the words are looked for in the title and in the log line")
        let hidden = page(filter: "hidden")
        XCTAssertEqual(hidden.rows, [])
        XCTAssertEqual(hidden.noFit, "Nothing fits this filter.")
    }

    func testAHiddenErrorCanBeShownAgain() throws {
        let snapshot = Fixture.changed { tree in
            var errors = tree["errors"] as! [String: Any]
            var groups = errors["groups"] as! [[String: Any]]
            groups[0]["mark"] = "fine"
            groups[1]["logs"] = "http://logs.example.test/plain"
            errors["groups"] = groups
            tree["errors"] = errors
        }
        XCTAssertEqual(page(snapshot).rows.map(\.id), ["search-index-lag", "image-resize-oom"])
        XCTAssertEqual(page(snapshot).filters.map(\.label).first, "All 2")
        XCTAssertNil(page(snapshot).rows[0].logs, "only a secure address is ever opened")
        let row = try XCTUnwrap(page(snapshot, filter: "hidden").rows.first)
        XCTAssertEqual([row.state, row.kind], ["Hidden", "hidden"])
        XCTAssertEqual(row.marks, [])
        XCTAssertEqual(row.again, Action(type: "error.mark", id: "payment-timeout", mark: ""))
        XCTAssertEqual(snapshot.errorsLead, Lead(label: "2 errors this week", to: .errors))
        XCTAssertEqual(HomePage(Fixture.snapshot, now: Fixture.now).errors, Lead(label: "3 errors this week", to: .errors))
    }

    func testNoErrorsAndAChannelThatCouldNotBeRead() {
        let none = Fixture.changed { $0["errors"] = ["readAt": "2026-12-04T18:22:46Z", "groups": [[String: Any]](), "partial": true] }
        XCTAssertEqual(page(none).nothing, "No errors this week.")
        XCTAssertEqual(page(none).note, "Alerts of the last 7 days, read 35 min ago Only the newest alerts are shown.")
        XCTAssertNil(none.errorsLead)
        let failed = Fixture.changed { $0["errors"] = ["error": "the channel is gone", "groups": [[String: Any]]()] }
        XCTAssertEqual(page(failed).note, "The alert channel could not be read: the channel is gone")
        XCTAssertTrue(page(failed).failed)
    }

    func testAMarkTravelsEvenWhenItIsTakenOff() throws {
        let sent = try JSONSerialization.jsonObject(with: JSONEncoder().encode(Action(type: "error.mark", id: "payment-timeout", mark: ""))) as! [String: String]
        XCTAssertEqual(sent, ["type": "error.mark", "id": "payment-timeout", "mark": ""])
    }
}

final class SystemPageTests: XCTestCase {
    private func page(_ snapshot: Snapshot = Fixture.snapshot, session: SessionInfo? = nil, offline: Bool = false) -> SystemPage {
        SystemPage(snapshot, session: session, offline: offline, now: Fixture.now)
    }

    private let own = Fixture.changed { tree in
        tree["app"] = ["name": "Slackoff", "mode": "real"]
        tree["capabilities"] = [["id": "assistant", "state": "ready"]]
        tree["setup"] = ["engine": "claude-code", "keyPlace": "keychain", "models": [["what": "Thinking", "model": "the strongest"]], "engines": [
            ["id": "claude-code", "name": "Claude Code", "installed": true, "version": "2.1"], ["id": "codex", "name": "Codex", "installed": true],
            ["id": "gemini", "name": "Gemini", "installed": true, "readsOnly": true], ["id": "absent", "name": "Absent", "installed": false],
        ]]
    }

    func testWithTheTestDataEverythingThatIsConnectedIsListed() {
        let page = page()
        XCTAssertFalse(page.own)
        XCTAssertEqual(page.change, Lead(label: "Change this app", to: .appChat))
        XCTAssertEqual(page.accesses.map(\.id), ["codex", "claude-code", "gemini", "github", "chat"], "what is about to end comes first")
        XCTAssertEqual(page.accesses[0], SystemPage.AccessRow(
            id: "codex", name: "Codex", state: "Expires soon", kind: "expiring", text: "1 day left · Sign in again before it ends, so work does not stop.",
            button: CardButton(label: "Sign in to Codex", primary: true, does: .send(Action(type: "access.signIn", id: "codex")), done: "Signed in to Codex")))
        XCTAssertEqual(page.accesses[1], SystemPage.AccessRow(id: "claude-code", name: "Claude Code", state: "Connected", kind: "ok", text: "Signed in."))
        XCTAssertFalse(page.allConnected)
        XCTAssertEqual(page.server, [SystemPage.Fact(title: "Running", text: "212 GB free · data: Test data"),
                                     SystemPage.Fact(title: "Last overnight run", text: "9 hours ago: Two tasks moved forward, nothing caught fire.")])
        XCTAssertEqual(page.cleanup?.label, "Clean now")
        XCTAssertEqual(page.cleanup?.text.hasSuffix("Code and tickets are not touched. Last ran 9 hours ago · 3 made shorter · 1 still long"), true)
        XCTAssertEqual(page.schedule.map(\.title), ["Sync with the tracker", "Overnight work", "Nightly conversation cleanup"])
        XCTAssertEqual(page.schedule.map(\.on), [true, true, true])
        XCTAssertEqual(page.schedule[2].press, Action(type: "settings.update", settings: .init(cleanup: false)))
        XCTAssertEqual(page.answerStyle, "")
        XCTAssertEqual(page.theme, "system")
        XCTAssertEqual(page.agents, [])
        XCTAssertNil(page.reads)
        XCTAssertNil(Fixture.snapshot.endedSignIn)
    }

    func testOnlyTheSettingThatChangesTravels() throws {
        let sent = try JSONSerialization.jsonObject(with: JSONEncoder().encode(page().schedule[0].press)) as! [String: Any]
        XCTAssertEqual(sent["type"] as? String, "settings.update")
        XCTAssertEqual(sent["settings"] as? [String: Bool], ["trackerSync": false])
    }

    func testAServerThatIsAwayAndANightThatFailedAreSaid() {
        let failed = Fixture.changed { tree in
            var server = tree["server"] as! [String: Any]
            server["lastOvernight"] = ["time": "2026-12-04T09:57:46Z", "ok": false, "text": "The tests ran out of disk."]
            tree["server"] = server
            var cleanup = tree["cleanup"] as! [String: Any]
            cleanup["running"] = true
            cleanup["lastRun"] = ""
            tree["cleanup"] = cleanup
            var accesses = tree["accesses"] as! [[String: Any]]
            accesses[1]["status"] = "expired"
            tree["accesses"] = accesses
        }
        let page = page(failed, offline: true)
        XCTAssertEqual(page.server[0], SystemPage.Fact(title: "Not reachable", text: "212 GB free · data: Test data", wrong: true))
        XCTAssertEqual(page.server[1], SystemPage.Fact(title: "Last overnight run", text: "9 hours ago, failed: The tests ran out of disk.", wrong: true))
        XCTAssertEqual(page.cleanup?.label, "Cleaning…")
        XCTAssertEqual(page.cleanup?.text.contains("Has not run yet"), true)
        XCTAssertEqual(page.accesses[0].state, "Sign-in needed")
        XCTAssertEqual(failed.endedSignIn, "The sign-in to Codex has ended.")
    }

    func testTheWayToOnesOwnDataDependsOnWhatTheServerKeeps() {
        XCTAssertEqual(page().ownData, SystemPage.OwnData(text: "This run of the app keeps nothing, so it shows the test data only. Start it without -memory to connect your own accounts."))
        var session = SessionInfo()
        session.canConnect = true
        XCTAssertEqual(page(session: session).ownData.button, "", "the first set-up stays on the computer")
        session.passphraseSet = true
        XCTAssertEqual(page(session: session).ownData, SystemPage.OwnData(text: "Your connections are kept behind your passphrase.", button: "Switch to your own data", needsPassphrase: true))
        session.signedIn = true
        XCTAssertEqual(page(session: session).ownData, SystemPage.OwnData(text: "Your connections are kept behind your passphrase.", button: "Switch to your own data", canSignOut: true))
    }

    func testWithOnesOwnDataThePageSaysWhatTheWorkRunsOn() {
        let page = page(own)
        XCTAssertTrue(page.own)
        XCTAssertNil(page.change, "the app is changed from the phone only where that was set up")
        XCTAssertEqual(page.agents.map(\.chip), ["In use", "", "Answers when picked", ""])
        XCTAssertEqual(page.agents[0].text, "Found on this machine, version 2.1")
        XCTAssertEqual(page.agents[1].button, CardButton(label: "Use this one", does: .send(Action(type: "setup.engine", id: "codex")), done: "Codex is in use now"))
        XCTAssertEqual(page.agents[3].text, "Not found on this machine")
        XCTAssertNil(page.agents[3].button)
        XCTAssertEqual(page.accesses.map(\.id), ["github"], "the other accounts are connected inside the agent")
        XCTAssertEqual(page.accesses[0].text, "Connected with your own login.")
        XCTAssertNil(page.accesses[0].button)
        XCTAssertEqual(page.insideTitle, "Connect your tools inside Claude Code")
        XCTAssertEqual(page.models, ["Thinking: the strongest"])
        XCTAssertEqual(page.shorter?.on, true)
        XCTAssertEqual(page.reads, SystemPage.Reads(tracker: "none", errorsFrom: ""))
        XCTAssertEqual(page.server.map(\.title), ["Running", "Saved sign-ins are encrypted."])
        XCTAssertEqual(page.server[1].text, "Their key is kept in the system keychain.")
        XCTAssertEqual(page.schedule, [])
        XCTAssertNil(page.cleanup)
    }
}
