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
        XCTAssertEqual(page.filters.map(\.label), ["All 3", "Nobody reacted 1", "Taken 1", "With my mark 1", "Hidden 0"])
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
        XCTAssertEqual([page.rows[2].state, page.rows[2].last], ["Dana · :eyes:", "3 days ago"])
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
        XCTAssertNil(snapshot.errorsLead, "the one error nobody took is hidden now")
        XCTAssertEqual(HomePage(Fixture.snapshot, now: Fixture.now).errors, Lead(label: "1 error nobody took", to: .errors))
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

    func testBehindTheFoldIsWhatTheSourceGave() throws {
        let rows = page().rows
        let full = rows[0].more
        XCTAssertEqual(rows[0].text, "ERROR payment: provider call timed out after 10s (route /pay)")
        XCTAssertEqual(full.message, "", "the message is the line itself: it is shown once")
        XCTAssertEqual(full.stack, "payments/client.go:88 in Charge\npayments/handler.go:41 in Pay")
        XCTAssertEqual(full.facts.map { "\($0.label): \($0.value)" }, ["Where: payments/client.go:88", "Service: payments", "Environment: production", "Count: 3"])
        XCTAssertNil(full.none)
        XCTAssertNil(full.days, "the days are named only when there are several")
        XCTAssertEqual(full.source, ErrorRow.Way(label: "Open in #alerts", link: "https://chat.example.test/archives/alerts/p5001"))
        XCTAssertEqual(rows[1].more.none, "No details from #alerts")
        XCTAssertEqual(rows[1].more.facts, [])

        let s = Fixture.changed { tree in
            var errors = tree["errors"] as! [String: Any]
            var groups = errors["groups"] as! [[String: Any]]
            groups[0]["source"] = "Sentry (acme/backend)"
            groups[0]["days"] = [["day": "2026-12-04", "count": 2], ["day": "2026-12-03", "count": 1]]
            groups[0]["detail"] = ["message": "ValueError: missing customer address", "firstSeen": "2026-12-03T09:00:00Z", "lastSeen": "2026-12-04T10:00:00Z", "count": 3]
            groups[1]["source"] = ""
            errors["groups"] = groups
            tree["errors"] = errors
        }
        let other = page(s).rows
        XCTAssertEqual(other[0].more.days, "2026-12-04 ×2 · 2026-12-03 ×1")
        XCTAssertEqual(other[0].more.facts.map { "\($0.label): \($0.value)" }, ["First seen: 2026-12-03 09:00 UTC", "Last seen: 2026-12-04 10:00 UTC", "Count: 3"])
        XCTAssertEqual(other[0].more.source?.label, "Open in Sentry (acme/backend)")
        XCTAssertEqual(other[1].more.none, "No details from the source", "a source without a name is still named")
        XCTAssertEqual(s.errors.groups[0].days.map(\.count), [2, 1])
    }

    func testWhoTookAnErrorIsSaidInItsRowAndPlainlyTakenWhenTheSourceDidNotSay() {
        func taken(_ reaction: [String: Any]?) -> String {
            let s = Fixture.changed { tree in
                var errors = tree["errors"] as! [String: Any]
                var groups = errors["groups"] as! [[String: Any]]
                groups[2]["reaction"] = reaction
                errors["groups"] = groups
                tree["errors"] = errors
            }
            return page(s, filter: "reacted").rows[0].state
        }
        XCTAssertEqual(taken(["by": "Anna", "kind": "reply", "text": "Anna replied"]), "Anna replied")
        XCTAssertEqual(taken(["kind": "emoji", "mine": true, "text": "You reacted"]), "You reacted")
        XCTAssertEqual(taken(nil), "Taken")
    }

    func testHomeCountsOnlyTheErrorsNobodyTook() {
        func lead(_ marks: [(Bool, String)]) -> Lead? {
            Fixture.changed { tree in
                var errors = tree["errors"] as! [String: Any]
                var groups = errors["groups"] as! [[String: Any]]
                for (i, (reacted, mark)) in marks.enumerated() {
                    groups[i]["reacted"] = reacted
                    groups[i]["mark"] = mark
                }
                errors["groups"] = groups
                tree["errors"] = errors
            }.errorsLead
        }
        XCTAssertEqual(Fixture.snapshot.errorsLead, Lead(label: "1 error nobody took", to: .errors))
        XCTAssertEqual(lead([(false, ""), (false, ""), (false, "")]), Lead(label: "3 errors nobody took", to: .errors))
        XCTAssertEqual(lead([(false, ""), (false, "checked"), (true, "")]), Lead(label: "1 error nobody took", to: .errors), "a reaction or a mark of one's own takes it")
        XCTAssertNil(lead([(false, "fine"), (false, "on_it"), (true, "")]))
    }

    func testAReplyGoesToTheAlertsThreadANoteStaysHereAndAMarkTheChatCannotShowIsSaidQuietly() throws {
        let first = page().rows[0]
        XCTAssertNil(first.reply, "without a message in the chat there is no thread to reply in")
        XCTAssertNil(first.note)
        XCTAssertNil(first.replied)
        XCTAssertNil(first.markChat)
        XCTAssertEqual(first.noteLabel, "Add a note")
        func changed(cannot: [String] = []) -> Snapshot {
            Fixture.changed { tree in
                var errors = tree["errors"] as! [String: Any]
                var groups = errors["groups"] as! [[String: Any]]
                var alerts = groups[0]["alerts"] as! [[String: Any]]
                alerts[0]["chat"] = "C0DEMOALRT/1700000001.000100"
                groups[0]["alerts"] = alerts
                groups[0]["note"] = "Happens when the provider deploys."
                groups[0]["reply"] = "Looking at it"
                groups[0]["markChat"] = "here"
                groups[1]["markChat"] = "left"
                errors["groups"] = groups
                tree["errors"] = errors
                var chat = tree["chat"] as? [String: Any] ?? [:]
                chat["cannot"] = cannot
                tree["chat"] = chat
            }
        }
        let rows = page(changed()).rows
        let row = rows[0]
        XCTAssertEqual([row.reply, row.note, row.replied, row.markChat, row.noteLabel],
                       ["Reply again", "Happens when the provider deploys.", "You replied: Looking at it", "Only in SlackOff", "Edit the note"])
        XCTAssertEqual(rows[1].markChat, "The reaction stays in the chat")
        XCTAssertEqual(row.replying(" On it "), Action(type: "error.reply", id: "payment-timeout", text: "On it"))
        XCTAssertEqual(row.noting(" "), Action(type: "error.note", id: "payment-timeout", text: ""))
        XCTAssertNil(page(changed(cannot: ["reply"])).rows[0].reply, "a chat that cannot send has no reply")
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

    private var ownNow: Date { Words.date(Fixture.own.fetchedAt)! }

    func testTheCodeHostsAreConnectedWithATokenThatIsNeverShownAgain() throws {
        let page = SystemPage(Fixture.own, session: nil, offline: false, now: ownNow)
        XCTAssertEqual(page.codeHosts.map(\.id), ["github", "gitlab"])
        let github = page.codeHosts[0]
        XCTAssertEqual(github.text, "Connected as demo-owner.")
        XCTAssertTrue(github.connected)
        XCTAssertEqual(github.openLabel, "Change the token")
        XCTAssertEqual(github.tokenPlaceholder, "Paste a GitHub token")
        XCTAssertEqual(github.howLink, "https://github.com/settings/personal-access-tokens")
        XCTAssertEqual(github.more.map(\.title), ["What the app does with it", "About checks in private repositories"])
        XCTAssertEqual(github.disconnect, Confirm(title: "Disconnect GitHub?", lines: ["The saved token is deleted from this machine. The token itself stays valid on GitHub until you delete it there."], yes: "Disconnect"))
        XCTAssertEqual(github.disconnectAction, Action(type: "integration.disconnect", id: "github"))
        XCTAssertNil(github.connect(secret: "  ", address: ""), "nothing travels without a token")
        var sent = Action(type: "integration.connect", id: "github")
        sent.secret = "abc"
        sent.address = ""
        XCTAssertEqual(github.connect(secret: " abc ", address: "ignored"), sent)

        let gitlab = page.codeHosts[1]
        XCTAssertFalse(gitlab.connected)
        XCTAssertEqual(gitlab.text, "Not connected.")
        XCTAssertEqual(gitlab.openLabel, "Connect GitLab")
        XCTAssertTrue(gitlab.asksAddress)
        XCTAssertEqual(gitlab.more.map(\.title), ["What the app does with it", "Which address to type"])
        XCTAssertEqual(CodeHost.gitlabTokens(""), "https://gitlab.com/-/user_settings/personal_access_tokens")
        XCTAssertEqual(CodeHost.gitlabTokens("git.example.test/"), "https://git.example.test/-/user_settings/personal_access_tokens")
        XCTAssertNil(CodeHost.gitlabTokens("not an address"))
        XCTAssertEqual(gitlab.connect(secret: "abc", address: " git.example.test ")?.address, "git.example.test")
        XCTAssertEqual(CodeHost.kept, " Everything works right after you connect. The app keeps the token encrypted and never shows it again.")
        XCTAssertTrue(SystemPage(Fixture.snapshot, session: nil, offline: false, now: Fixture.now).codeHosts.isEmpty, "the demo connects no code host")
    }

    func testWhatTheAssistantKnowsAndHowItIsGivenMore() throws {
        let box = try XCTUnwrap(SystemPage(Fixture.own, session: nil, offline: false, now: ownNow).knowledge)
        XCTAssertEqual(box.files, "1 file", "the closed fold says how many files there are")
        XCTAssertFalse(box.opensByItself)
        XCTAssertEqual(box.archives.map(\.name), ["team-notes.zip"])
        XCTAssertTrue(box.archives[0].text.hasPrefix("42 files · 2 MB · added "))
        XCTAssertTrue(box.archives[0].text.hasSuffix(" · 3 files were left out (not text, or too large)"))
        XCTAssertEqual(box.archives[0].remove.does, .send(Action(type: "knowledge.remove", id: "k1")))
        XCTAssertEqual(box.archives[0].remove.confirm?.title, "Remove “team-notes.zip”?")
        XCTAssertFalse(box.chooseFirst)
        XCTAssertEqual(box.read?.label, "Read it again")
        XCTAssertEqual(box.summary, "The team ships the web shop and its checkout. Releases go out on Tuesdays; payments changes need a second review.")
        XCTAssertNil(box.stale)
        XCTAssertEqual([KnowledgeBox.size(300), KnowledgeBox.size(12 * 1024), KnowledgeBox.size(1835008)], ["300 bytes", "12 KB", "2 MB"])
        XCTAssertEqual(box.tooLarge(268435457), "This file is larger than 256 MB")
        XCTAssertNil(box.tooLarge(1000))
        XCTAssertEqual([KnowledgeBox.title, KnowledgeBox.choose, KnowledgeBox.summaryTitle, KnowledgeBox.key], ["Knowledge", "Add file", "What the assistant took from it", "knowledgeOpen"])
        var tried = Action(type: "knowledge.try", text: "notes.zip")
        tried.bytes = 10
        XCTAssertEqual(KnowledgeBox.trying(name: "notes.zip", bytes: 10), tried)
    }

    func testTheKnowledgeFoldSaysHowManyFilesAndOpensForAProblem() throws {
        func box(_ change: @escaping (inout [String: Any]) -> Void) throws -> KnowledgeBox {
            try XCTUnwrap(SystemPage(Fixture.ownChanged { tree in
                var k = tree["knowledge"] as! [String: Any]
                change(&k)
                tree["knowledge"] = k
            }, session: nil, offline: false, now: ownNow).knowledge)
        }
        let none = try box { $0["archives"] = [[String: Any]](); $0["summary"] = "" }
        XCTAssertEqual(none.files, "no files yet")
        XCTAssertTrue(none.chooseFirst)
        let two = try box { k in
            let one = (k["archives"] as! [[String: Any]])[0]
            var other = one
            other["id"] = "k2"
            k["archives"] = [one, other]
        }
        XCTAssertEqual(two.files, "2 files")
        let wrong = try box { $0["problem"] = "The file could not be unpacked" }
        XCTAssertEqual(wrong.problem, "▲ The file could not be unpacked")
        XCTAssertTrue(wrong.opensByItself, "a problem to read opens the fold whatever was remembered")
    }

    func testAConnectedNotesFolderSaysWhenItWasReadAndCanBeReadAgain() throws {
        func box(_ change: @escaping (inout [String: Any]) -> Void) throws -> KnowledgeBox {
            try XCTUnwrap(SystemPage(Fixture.ownChanged { tree in
                var k = tree["knowledge"] as! [String: Any]
                change(&k)
                tree["knowledge"] = k
            }, session: nil, offline: false, now: ownNow).knowledge)
        }
        let none = try box { _ in }
        XCTAssertNil(none.folder, "an older server sends no folder")
        let linked = try box { k in
            var copy = (k["archives"] as! [[String: Any]])[0]
            copy["id"] = "notes"
            copy["folder"] = "/srv/notes"
            copy["files"] = 12
            k["archives"] = (k["archives"] as! [[String: Any]]) + [copy]
            k["folder"] = ["path": "/srv/notes", "readAt": "2026-03-01T11:00:00Z", "every": 30]
            k["main"] = ["notes/projects", "notes/decisions"]
        }
        let f = try XCTUnwrap(linked.folder)
        XCTAssertEqual(f.path, "/srv/notes")
        XCTAssertTrue(f.text.hasPrefix("12 files · read "), f.text)
        XCTAssertTrue(f.text.hasSuffix("read again every 30 minutes; never changed"), f.text)
        XCTAssertEqual(f.main, "Main folders: notes/projects, notes/decisions")
        XCTAssertEqual(f.sync?.does, .send(Action(type: "knowledge.sync")))
        XCTAssertEqual(f.disconnect?.does, .send(Action(type: "knowledge.remove", id: "notes")))
        XCTAssertFalse(linked.archives.contains { $0.id == "notes" }, "the folder's copy is not listed as an upload")
        XCTAssertFalse(linked.opensByItself)

        let failing = try box { k in
            k["folder"] = ["path": "/srv/notes", "problem": "The folder could not be read."]
            k["syncing"] = true
        }
        XCTAssertEqual(failing.folder?.problem, "▲ The folder could not be read.")
        XCTAssertEqual(failing.folder?.text, "not read yet")
        XCTAssertNil(failing.folder?.sync, "no second reading while one runs")
        XCTAssertEqual(failing.folder?.syncing, "Reading the folder…")
        XCTAssertTrue(failing.opensByItself)
    }

    func testWhatWorksIsListedWithWhatNeedsTheOwnerFirst() {
        let page = SystemPage(Fixture.ownChanged { tree in
            tree["capabilities"] = [
                ["id": "assistant", "name": "Questions to the assistant", "state": "ready"],
                ["id": "tasks", "name": "Tasks", "state": "optional", "text": "Tasks need a copy of the repo", "act": "repos.get"],
                ["id": "chat", "name": "Messages", "state": "needs", "waits": "assistant"],
                ["id": "pulls", "name": "Pull requests", "state": "needs", "text": "Sign in again", "link": "#/settings/connections?at=hosts"],
                ["id": "errors", "name": "Errors", "state": "optional", "link": "#/settings/connections?at=errors"],
                ["id": "overnight", "name": "Overnight", "state": "later"],
                ["id": "copy", "name": "Copies", "state": "needs", "text": "The copy failed", "act": "repos.get"],
            ]
        }, session: nil, offline: false, now: ownNow)
        XCTAssertEqual(page.works.map(\.id), ["pulls", "copy", "chat", "assistant", "tasks"])
        XCTAssertEqual(page.works.map(\.look), ["needs", "needs", "waits", "ready", "optional"])
        XCTAssertEqual(page.notSetUp.map(\.id), ["overnight", "errors"], "what is not set up and has no button, and what comes later, is folded")
        XCTAssertEqual(page.works[0].fix, SystemPage.Fix(label: "Fix", part: "Code hosts"))
        XCTAssertEqual(page.works[1].button, CardButton(label: "Try again", primary: true, does: .send(Action(type: "repos.get")), done: "Getting a copy…"))
        XCTAssertEqual(page.works[4].button, CardButton(label: "Try again", primary: false, does: .send(Action(type: "repos.get")), done: "Getting a copy…"), "the same words when it is not set up")
        XCTAssertNil(page.works[3].fix, "what works needs no way to mend it")
        XCTAssertEqual(page.notSetUp[1].fix, SystemPage.Fix(label: "Set up", part: nil), "the sources of errors are chosen in Settings")
        XCTAssertTrue(SystemPage(Fixture.snapshot, session: nil, offline: false, now: Fixture.now).works.isEmpty, "the test data lists none")
        // only what needs the owner is open; what works is folded
        XCTAssertEqual(page.todo.map(\.id), ["pulls", "copy", "chat"])
        XCTAssertEqual(page.offered.map(\.id), ["tasks"])
        XCTAssertEqual(page.working.map(\.id), ["assistant"])
        XCTAssertFalse(page.allWork)
    }

    func testWhenEverythingWorksItIsOneLine() {
        let page = SystemPage(Fixture.ownChanged { tree in
            tree["capabilities"] = [
                ["id": "assistant", "name": "Questions to the assistant", "state": "ready"],
                ["id": "pulls", "name": "Pull requests", "state": "ready"],
                ["id": "errors", "name": "Errors", "state": "optional"],
            ]
        }, session: nil, offline: false, now: ownNow)
        XCTAssertTrue(page.allWork)
        XCTAssertEqual(SystemPage.allWorkLine, "Everything works ✓")
        XCTAssertEqual(page.working.count, 2)
    }

    func testTheAgentsConnectorsAreOneLineWhenAllWork() {
        func plugs(_ p: [String: Any]) -> SystemPage.PlugsBox? {
            SystemPage(Fixture.ownChanged { tree in
                var setup = tree["setup"] as? [String: Any] ?? [:]
                setup["plugs"] = p
                tree["setup"] = setup
            }, session: nil, offline: false, now: ownNow).plugs
        }
        let all = plugs(["engine": "claude-code", "signed": "claude.ai", "list": [["name": "claude.ai Slack", "state": "connected"], ["name": "Linear", "state": "connected"]]])
        XCTAssertEqual(all?.fine, true)
        XCTAssertEqual(all?.line, "2 connected ✓")
        XCTAssertEqual(all?.working.map(\.name), ["Slack", "Linear"])
        let one = plugs(["engine": "claude-code", "signed": "claude.ai", "list": [["name": "Slack", "state": "connected"], ["name": "Linear", "state": "sign-in"]]])
        XCTAssertEqual(one?.fine, false)
        XCTAssertEqual(one?.broken, [SystemPage.PlugsBox.PlugRow(name: "Linear", word: "Needs a sign-in")], "only the one that does not work is open")
        XCTAssertEqual(one?.line, "1 connected ✓")
        let out = plugs(["engine": "claude-code", "signed": "none", "list": [["name": "Slack", "state": "connected"]]])
        XCTAssertEqual(out?.fine, false)
        XCTAssertEqual(out?.note, "Not signed in")
        XCTAssertNil(SystemPage(Fixture.own, session: nil, offline: false, now: ownNow).plugs, "nothing said before the agent was asked")
    }

    func testTheAppsNewCodeIsAppliedFromItsChat() {
        func line(_ apply: [String: Any]?, own: Bool = true, turns: Int = 3, pressed: Int? = nil) -> ApplyLine? {
            ApplyLine(Fixture.ownChanged { tree in
                var app: [String: Any] = ["name": "Slackoff", "mode": own ? "real" : "demo"]
                if let apply { app["apply"] = apply }
                tree["app"] = app
            }, turns: turns, pressed: pressed)
        }
        XCTAssertNil(line(nil))
        XCTAssertNil(line(["state": "changed"], own: false), "the test data has no code to apply")
        XCTAssertEqual(line(["state": "changed"]), ApplyLine(text: "The app's code changed", button: .init(label: "Apply", does: "apply")))
        XCTAssertEqual(line(["state": "applying"]), ApplyLine(text: "Applying…"))
        XCTAssertEqual(line(["state": "failed", "step": "tests"]), ApplyLine(text: "Not applied: the tests failed", button: .init(label: "OK", does: "dismiss")))
        XCTAssertEqual(line(["state": "failed", "step": "vet"])?.text, "Not applied: the checks failed")
        XCTAssertEqual(line(["state": "failed", "step": "build"])?.text, "Not applied: it did not build")
        XCTAssertEqual(line(["state": "failed"])?.text, "Not applied: it failed")
        XCTAssertEqual(line(["state": "rolledBack"]), ApplyLine(text: "The new code did not start · rolled back", button: .init(label: "OK", does: "dismiss")))
        XCTAssertEqual(line(nil, pressed: 3), ApplyLine(text: "Applied"), "after the press the line says how it went")
        XCTAssertNil(line(nil, turns: 4, pressed: 3), "until the chat goes on")
        XCTAssertEqual(line(["state": "changed"], pressed: 3)?.text, "The app's code changed", "or the code changes again")
    }

    func testWhatTheAssistantLearnedCanBeCorrected() throws {
        let box = try XCTUnwrap(SystemPage(Fixture.own, session: nil, offline: false, now: ownNow).learned)
        XCTAssertEqual(box.study?.label, "Study everything again")
        XCTAssertNil(box.studying)
        XCTAssertEqual(box.notes.map(\.id), ["repo:lantern/web", "voice"], "each repository, then how the owner writes")
        XCTAssertEqual(box.notes[1].name, "How you write")
        XCTAssertEqual(box.notes[1].text, "Short sentences, no greetings, the question first.")
        XCTAssertTrue(box.notes[1].when.hasPrefix("written "))
        XCTAssertEqual(box.notes[1].editLabel, "Edit")
        XCTAssertEqual(box.notes[1].again?.label, "Study again")
        XCTAssertEqual(box.notes[1].save(" Shorter. "), Action(type: "learn.edit", id: "voice", text: "Shorter."))
        XCTAssertEqual(LearnedBox.title, "What the assistant learned from your repositories")
    }

    func testHowTheOwnerWritesInTheChatIsANoteOfItsOwn() throws {
        let note: [String: Any] = ["id": "chat", "name": "How you write in the chat", "text": "", "at": NSNull()]
        let withChat = Fixture.ownChanged { tree in
            var le = tree["learned"] as! [String: Any]
            le["chat"] = note
            tree["learned"] = le
        }
        let box = try XCTUnwrap(SystemPage(withChat, session: nil, offline: false, now: ownNow).learned)
        XCTAssertEqual(box.notes.map(\.id), ["repo:lantern/web", "voice", "chat"], "the chat's note comes after how the owner writes")
        XCTAssertEqual(box.notes[2].empty, "Nothing is written here yet.")
        XCTAssertTrue(box.lead.hasPrefix("From your code, the review comments on it and your own Slack messages:"))

        // without a repository nothing can be studied, but the notes are there to be written by hand
        let noRepos = Fixture.ownChanged { tree in
            tree["learned"] = ["voice": ["id": "voice", "name": "How you write", "text": ""], "chat": note, "repos": [Any]()]
        }
        let bare = try XCTUnwrap(SystemPage(noRepos, session: nil, offline: false, now: ownNow).learned)
        XCTAssertNil(bare.study)
        XCTAssertEqual(bare.notes.map(\.id), ["voice", "chat"])
        XCTAssertEqual(bare.notes[0].editLabel, "Write it myself")
    }

    func testHowTheAssistantAnswersIsKeptOnThePhoneAndInTheOwnersWords() throws {
        let page = SystemPage(Fixture.own, session: nil, offline: false, now: ownNow, full: false)
        XCTAssertEqual(page.answers?.summary, "Short answers · in your words: “Short, plain sentences.”")
        XCTAssertEqual(AnswersBox(full: true, style: " ").summary, "Detailed answers · nothing in your own words yet")
        XCTAssertEqual(AnswersBox(full: true, style: String(repeating: "a", count: 80)).summary, "Detailed answers · in your words: “" + String(repeating: "a", count: 70) + "…”")
        XCTAssertEqual([AnswersBox.title, AnswersBox.lengthLabel, AnswersBox.short, AnswersBox.detailed],
                       ["How the assistant answers", "The length of the answers", "Short", "Detailed"])
        XCTAssertEqual(AnswersBox.note, "Short shows the first paragraph; the rest is one click away. Kept on this device.")
    }
    func testAnAgentItsPlanStopsSaysSoInOneWarningLineAndNothingWhileAllIsFine() {
        let utc = TimeZone(identifier: "UTC")!
        let soon = Fixture.now.addingTimeInterval(7200)
        let at = ISO8601DateFormatter().string(from: soon)
        let limit = Setup.Plan(kind: "limit", say: "Usage limit", until: at, fix: "It works again after the reset.", link: "https://example.test/usage", label: "Open usage")
        let codex = Setup.Engine(id: "codex", name: "Codex", installed: true, signed: "yes")
        XCTAssertNil(SystemPage.PlanLine.of(codex, now: Fixture.now, zone: utc), "all is fine")
        var limited = codex
        limited.plan = limit
        XCTAssertEqual(SystemPage.PlanLine.of(limited, now: Fixture.now, zone: utc),
                       SystemPage.PlanLine(text: "Usage limit until " + Words.clock(at, zone: utc) + ". It works again after the reset.", link: "https://example.test/usage", label: "Open usage ↗"))
        XCTAssertTrue(Words.clock(at, zone: utc).contains(":"))
        XCTAssertNil(SystemPage.PlanLine.of(limited, now: soon.addingTimeInterval(60), zone: utc), "the limit has reset")
        let ended = Setup.Engine(id: "codex", name: "Codex", installed: true, plan: Setup.Plan(kind: "plan", say: "Subscription ended", fix: "Renew the plan to keep working."))
        XCTAssertEqual(SystemPage.PlanLine.of(ended, now: Fixture.now, zone: utc), SystemPage.PlanLine(text: "Subscription ended. Renew the plan to keep working."))
        let out = Setup.Engine(id: "codex", name: "Codex", installed: true, signed: "none", plan: Setup.Plan(kind: "signin", say: "Signed out", fix: "Sign in again."))
        XCTAssertNil(SystemPage.PlanLine.of(out, now: Fixture.now, zone: utc), "\"Not signed in\" says it already")
    }
}

/// Without the folder of repositories the phone says so where it matters, as the web does; the owner's own rules are shown, read only.
final class ReposAndRulesTests: XCTestCase {
    private func missing(container: Bool) -> Snapshot {
        Fixture.changed { tree in
            var setup = tree["setup"] as? [String: Any] ?? [:]
            setup["reposMissing"] = true
            setup["container"] = container
            tree["setup"] = setup
            tree["pullRequests"] = (tree["pullRequests"] as! [[String: Any]]).map { p in
                guard p["id"] as? String == "lantern/web#388" else { return p }
                var own = p
                own["task"] = ""
                own["conflict"] = true
                own.removeValue(forKey: "fix")
                return own
            }
        }
    }

    func testWithoutTheFolderTasksConflictFixesAndTheStudySaySoAndHow() throws {
        let s = missing(container: true)
        let compose = "In compose.yaml, uncomment the line under “The folder with your repositories”, put your folder before the colon, then run docker compose up -d."
        XCTAssertEqual(TaskPage(s, key: "LAN-215", now: Fixture.now, zone: TimeZone(identifier: "UTC")!)?.problem,
                       "No folder with your repositories is connected. Tasks won't work without it. " + compose)
        let pr = try XCTUnwrap(s.pullRequests.first { $0.id == "lantern/web#388" })
        XCTAssertEqual(s.fixingConflict(pr, now: Fixture.now), [.note("No folder with your repositories is connected. Conflict fixes won't work without it. " + compose)])
        XCTAssertEqual(SystemPage(s, session: nil, offline: false, now: Fixture.now).learned?.missing,
                       "No folder with your repositories is connected. Study my repositories won't work without it. " + compose)
        XCTAssertEqual(ReposNote.of(missing(container: false), "Tasks"),
                       "No folder with your repositories is connected. Tasks won't work without it. Name the folder on the web, or start the app with -repos and the folder.")
    }

    func testWithTheFolderNothingIsSaid() {
        XCTAssertNil(TaskPage(Fixture.snapshot, key: "LAN-215", now: Fixture.now, zone: TimeZone(identifier: "UTC")!)?.problem)
        XCTAssertNil(SystemPage(Fixture.snapshot, session: nil, offline: false, now: Fixture.now).learned?.missing)
    }

    func testTheOwnersRulesAreReadOnThePhone() {
        let p = SystemPage(Fixture.own, session: nil, offline: false, now: Fixture.now)
        XCTAssertEqual(p.myRules, "Tests go next to the code.\nNever change the generated files.")
        XCTAssertEqual(MyRules.line(p.myRules), "2 lines · every agent gets them with each task, review and answer")
        XCTAssertEqual(MyRules.line("  One.\n\n"), "1 line · every agent gets them with each task, review and answer")
        XCTAssertEqual(MyRules.line(SystemPage(Fixture.snapshot, session: nil, offline: false, now: Fixture.now).myRules), MyRules.none)
    }
}
