// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view says what the browser client says: one top line, one
// row per person by name, facts behind counts, and who is shown. Made-up people.

import XCTest
@testable import Slackoff

@MainActor
final class TeamPageTests: XCTestCase {
    private let json = """
    {"readAt": "2026-12-05T11:55:00Z", "stuckDays": 3, "from": ["Test data"], "problems": [],
     "everyone": ["tomas-lind", "elif-kaya", "priya-raman"],
     "people": [
       {"login": "tomas-lind", "name": "Tomas Lind", "merged7": 1, "merged30": 2, "closed7": 0, "closed30": 0,
        "now": [{"kind": "pull", "title": "Rate limits per API key", "ref": "lantern/api#412", "link": "https://github.com/lantern/api/pull/412", "since": "2026-11-29T12:00:00Z"}],
        "stuck": [{"kind": "pull", "title": "Rate limits per API key", "ref": "lantern/api#412", "link": "https://github.com/lantern/api/pull/412",
                   "since": "2026-11-29T12:00:00Z", "why": "waits for a review for 5 days"}]},
       {"login": "priya-raman", "merged7": 2, "merged30": 3, "closed7": 1, "closed30": 1, "now": null, "stuck": []},
       {"login": "elif-kaya", "name": "Elif Kaya", "merged7": 1, "merged30": 2, "closed7": 0, "closed30": 1,
        "now": [{"kind": "task", "title": "Remember the last search", "ref": "LAN-318", "link": "javascript:alert(1)", "since": "2026-12-03T12:00:00Z"}],
        "stuck": []}
     ]}
    """
    private let now = Words.date("2026-12-05T12:00:00Z")!

    private func team(_ text: String? = nil) throws -> Team {
        try JSONDecoder().decode(Team.self, from: Data((text ?? json).utf8))
    }

    private func settings(on: Bool = true, people: [String] = []) -> TeamSettings {
        var s = TeamSettings()
        s.on = on
        s.people = people
        return s
    }

    func testTheAnswerOfTheServerIsRead() throws {
        let t = try team()
        XCTAssertEqual(t.readAt, "2026-12-05T11:55:00Z")
        XCTAssertEqual(t.stuckDays, 3)
        XCTAssertEqual(t.from, ["Test data"])
        XCTAssertEqual(t.everyone.count, 3)
        XCTAssertEqual(t.people.map(\.login), ["tomas-lind", "priya-raman", "elif-kaya"])
        XCTAssertEqual(t.people[0].stuck.first?.why, "waits for a review for 5 days")
        XCTAssertEqual(t.people[1].name, "", "a missing name is empty")
        XCTAssertEqual(t.people[1].now, [], "null is taken as empty")
        let bare = try team("{}")
        XCTAssertEqual(bare.people, [])
        XCTAssertEqual(bare.stuckDays, 3)
    }

    func testTheSettingsComeWithTheSnapshot() {
        XCTAssertFalse(Fixture.snapshot.teamOn, "off by default")
        let on = Fixture.changed { tree in
            var settings = tree["settings"] as? [String: Any] ?? [:]
            settings["team"] = ["on": true, "people": ["elif-kaya"], "stuckDays": 5]
            tree["settings"] = settings
        }
        XCTAssertTrue(on.teamOn)
        XCTAssertEqual(on.settings.team.people, ["elif-kaya"])
        XCTAssertEqual(on.settings.team.stuckDays, 5)
        XCTAssertEqual(TeamPage.stuckShown(on.settings.team), "5")
        XCTAssertEqual(TeamPage.stuckShown(TeamSettings()), "3", "0 stands for the usual 3")
    }

    func testTheTopLine() throws {
        let page = TeamPage(.read(try team()), settings: settings(), now: now)
        XCTAssertEqual(page.top, "From Test data · read 5 min ago · merged and closed: 7 / 30 days · stuck after 3 days")
        XCTAssertNil(page.notRead)
        var t = try team()
        t.from = []
        t.stuckDays = 1
        t.problems = ["GitLab is not read yet.", "Linear is not read yet."]
        let other = TeamPage(.read(t), settings: settings(), now: now)
        XCTAssertEqual(other.top, "read 5 min ago · merged and closed: 7 / 30 days · stuck after 1 day")
        XCTAssertEqual(other.notRead, "2 not read")
        XCTAssertEqual(other.problems.count, 2)
    }

    func testOneRowPerPersonByNameFactsOnly() throws {
        let page = TeamPage(.read(try team()), settings: settings(), now: now)
        XCTAssertEqual(page.rows.map(\.name), ["Elif Kaya", "priya-raman", "Tomas Lind"], "by name, or by login where there is none")
        let elif = page.rows[0]
        XCTAssertEqual(elif.login, "elif-kaya")
        XCTAssertEqual(elif.facts, "Merged 1 / 2 · Closed 0 / 1")
        XCTAssertEqual(elif.work, "1 in work")
        XCTAssertEqual(elif.now.first?.kind, "Task")
        XCTAssertNil(elif.now.first?.link, "only a secure address is opened")
        XCTAssertNil(elif.stuckTitle, "nothing stuck says nothing")
        let priya = page.rows[1]
        XCTAssertNil(priya.login)
        XCTAssertEqual(priya.work, "Nothing in work")
        let tomas = page.rows[2]
        XCTAssertEqual(tomas.stuckTitle, "1 stuck")
        XCTAssertEqual(tomas.stuck.first, TeamPage.Line(kind: "PR", ref: "lantern/api#412", link: "https://github.com/lantern/api/pull/412",
                                                        title: "Rate limits per API key", why: "waits for a review for 5 days"))
        XCTAssertNil(page.empty)
    }

    func testWhoIsShown() throws {
        let all = TeamPage(.read(try team()), settings: settings(), now: now)
        XCTAssertEqual(all.shown, "Shown: everyone")
        XCTAssertNil(all.everyone)
        XCTAssertEqual(all.picks.map(\.login), ["tomas-lind", "elif-kaya", "priya-raman"])
        XCTAssertFalse(all.picks[0].on)
        XCTAssertEqual(sent(all.picks[0].action), #"{"settings":{"teamPeople":["tomas-lind"]},"type":"settings.update"}"#)

        let some = TeamPage(.read(try team()), settings: settings(people: ["elif-kaya", "noor-old"]), now: now)
        XCTAssertEqual(some.shown, "Shown: 2 of 4", "a chosen login no longer found still counts")
        XCTAssertEqual(some.picks.last?.login, "noor-old")
        XCTAssertTrue(some.picks[1].on)
        XCTAssertEqual(sent(some.picks[1].action), #"{"settings":{"teamPeople":["noor-old"]},"type":"settings.update"}"#)
        XCTAssertEqual(sent(some.picks[0].action), #"{"settings":{"teamPeople":["elif-kaya","noor-old","tomas-lind"]},"type":"settings.update"}"#)
        XCTAssertEqual(some.everyone.map(sent), #"{"settings":{"teamPeople":[]},"type":"settings.update"}"#)
        XCTAssertEqual(TeamPage.shownLabel(chosen: 0, of: 5), "Shown: everyone")
        XCTAssertEqual(TeamPage.shownLabel(chosen: 1, of: 5), "Shown: 1 of 5")
    }

    func testNobodyReadingAndFailing() throws {
        var t = try team()
        t.people = []
        XCTAssertEqual(TeamPage(.read(t), settings: settings(), now: now).empty, "Nobody chosen has anything open or done.")
        t.everyone = []
        let none = TeamPage(.read(t), settings: settings(), now: now)
        XCTAssertEqual(none.empty, "Nobody found yet. Pick the repositories and projects you work on in Settings.")
        XCTAssertNil(none.shown)
        XCTAssertTrue(TeamPage(nil, settings: settings(), now: now).reading)
        XCTAssertEqual(TeamPage(.failed("The team view is off"), settings: settings(), now: now).failed, "The team view could not be read. The team view is off")
    }

    func testTheSettingsSendOnlySettings() {
        XCTAssertEqual(sent(TeamPage.turn(on: true)), #"{"settings":{"teamOn":true},"type":"settings.update"}"#)
        XCTAssertEqual(sent(TeamPage.stuck(days: 7)), #"{"settings":{"teamStuckDays":7},"type":"settings.update"}"#)
        XCTAssertEqual(TeamPage.stuckChoices.map(\.name), ["1 day", "2 days", "3 days", "5 days", "a week", "2 weeks"])
    }

    func testTheViewIsReadAgainAfterAChangeAndFailsInWords() async throws {
        let server = PretendServer()
        let defaults = UserDefaults(suiteName: "team-" + UUID().uuidString)!
        let store = Store(remembered: defaults, clock: { Fixture.now }, connectTo: { _ in server })
        _ = await store.connect("127.0.0.1")
        XCTAssertTrue(store.teamPage.reading)
        server.teamAnswer = .failure(.refused("The team view is off"))
        await store.loadTeam()
        XCTAssertEqual(store.team, .failed("The team view is off"))
        server.teamAnswer = .success(try team())
        await store.loadTeam()
        XCTAssertEqual(store.teamPage.rows.count, 3)
        await store.changeTeam(TeamPage.people(["elif-kaya"]))
        XCTAssertEqual(server.acted.last, TeamPage.people(["elif-kaya"]))
        XCTAssertEqual(server.teamReads, 3, "read again after the change")
        store.forget()
        XCTAssertNil(store.team, "what was read belongs to the server it was read from")
    }
}
