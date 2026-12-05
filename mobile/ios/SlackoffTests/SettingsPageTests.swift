// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Settings say what the browser client says for one's own data, and nothing
// for the test data.

import XCTest
@testable import Slackoff

/// The JSON an action travels as, its keys sorted.
func sent(_ action: Action) -> String {
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.sortedKeys, .withoutEscapingSlashes]
    return String(decoding: try! encoder.encode(action), as: UTF8.self)
}

final class SettingsPageTests: XCTestCase {
    private let page = SettingsPage(Fixture.own)

    func testTheTestDataHasTheSamePageFilledFromItsSnapshot() {
        let demo = SettingsPage(Fixture.snapshot)
        XCTAssertEqual(demo.lead, "Your tracker and your sources of errors are read through your agent's own connectors, and only read. A part whose connector is missing says what to add and how.")
        XCTAssertEqual(demo.tracker, "none", "no tracker yet: the part shows its usual choice")
        XCTAssertEqual(demo.trackers.map(\.name), ["No tracker"])
        XCTAssertNil(demo.kind)
        XCTAssertTrue(demo.sources.isEmpty)
        XCTAssertFalse(demo.canAdd, "no kinds of source are sent, so none can be added")
        XCTAssertTrue(demo.overnight)
        XCTAssertTrue(demo.trackerSync)
        XCTAssertEqual(SettingsPage.title, "Settings")

        let picked = SettingsPage(Fixture.changed { tree in
            var settings = tree["settings"] as! [String: Any]
            settings["alertSources"] = [["id": "a1", "kind": "sentry", "place": "web", "filter": "", "connector": "", "about": ""]]
            tree["settings"] = settings
        })
        XCTAssertEqual(picked.sources.map(\.id), ["a1"], "what the demo sends is shown as with one's own data")
    }

    func testTheTrackerHowOftenItIsReadAndWhichStateIsWhichStage() throws {
        XCTAssertEqual(page.lead, "Your tracker and your sources of errors are read through Claude Code's own connectors, and only read. A part whose connector is missing says what to add and how.")
        XCTAssertEqual(page.trackerNote, "Tasks and their states are read from it through Claude Code's connector, and only read.")
        XCTAssertEqual(page.tracker, "jira")
        XCTAssertEqual(page.trackers.prefix(2).map(\.name), ["No tracker", "Jira"])
        XCTAssertEqual(page.trackers.last, SettingsPage.Choice(value: "other", name: "Another tracker"))
        XCTAssertEqual(page.kind?.name, "Jira")
        XCTAssertEqual(page.kind?.other, false, "which tracker is asked only for another tracker")
        XCTAssertEqual(page.connectorPlaceholder, "jira")
        XCTAssertEqual(page.connectorNote, "The connector's name as Claude Code lists it. Leave it empty and it is found by the tracker's name.")
        XCTAssertEqual(page.every, 15, "0 stands for the usual")
        XCTAssertEqual(page.trackerWarning, "Jira's connector was not found in Claude Code. Add it, then refresh.")
        XCTAssertEqual(page.connectTitle, "How to connect Jira in Claude Code")
        XCTAssertFalse(page.help.isEmpty)
        XCTAssertEqual(SettingsPage.everyChoices.map(\.name), ["Every 2 minutes", "Every 5 minutes", "Every 15 minutes", "Every 30 minutes", "Every hour", "Only when I press refresh"])

        XCTAssertTrue(page.ownRules)
        XCTAssertEqual(page.rulesNote, "Your own rules. A state that is not listed moves nothing; a resolved issue is always released.")
        XCTAssertEqual(page.rules, [StageRule(state: "In Progress", stage: 1), StageRule(state: "Ready for QA", stage: 5)])
        XCTAssertEqual(page.stages[1].name, "1 · Assistant works")

        XCTAssertEqual(page.pick(tracker: "linear"), Action(type: "settings.update", settings: .init(tracker: "linear")))
        XCTAssertEqual(page.every(-1), Action(type: "settings.update", settings: .init(trackerEvery: -1)))
        XCTAssertEqual(page.connector(" atlassian "), Action(type: "settings.update", settings: .init(trackerConnector: "atlassian")))
        XCTAssertEqual(page.saveRules([StageRule(state: "QA", stage: 5), StageRule(state: "  ", stage: 1)]),
                       Action(type: "settings.update", settings: .init(trackerStages: .init(kind: "jira", rules: [StageRule(state: "QA", stage: 5)]))),
                       "a rule without a state is left out")
        let usual = try XCTUnwrap(page.usualRules())
        XCTAssertEqual(sent(usual), #"{"settings":{"trackerStages":{"kind":"jira"}},"type":"settings.update"}"#, "the usual rules are asked for by leaving the rules out")

        let none = SettingsPage(Fixture.ownChanged { tree in
            var st = tree["settings"] as! [String: Any]
            st["tracker"] = ""
            tree["settings"] = st
        })
        XCTAssertEqual(none.tracker, "none")
        XCTAssertNil(none.kind, "no tracker, nothing more")
        XCTAssertNil(none.saveRules([]))
    }

    func testTheSourcesOfErrors() throws {
        XCTAssertEqual(page.sources.map(\.id), ["sentry-lantern", "gcp-lantern-shop"])
        XCTAssertEqual(page.sources[0].name, "Sentry: lantern")
        XCTAssertEqual(page.sources[0].filter, "")
        XCTAssertEqual(page.sources[1].filter, "resource.type=\"k8s_container\"")
        XCTAssertFalse(page.addOpen)
        XCTAssertTrue(page.canAdd)
        XCTAssertEqual(page.sources[0].remove, Action(type: "settings.update", settings: .init(alertSources: [Fixture.own.settings.alertSources[1]])))
        XCTAssertEqual(page.kindChoices[0].name, "A chat channel")
        XCTAssertEqual(page.kindChoices.last?.name, "Another source")
        let added = try XCTUnwrap(page.add(kind: "sentry", place: " acme ", filter: "ignored filter"))
        XCTAssertEqual(added.settings?.alertSources?.count, 3)
        XCTAssertEqual(added.settings?.alertSources?.last, AlertSource(kind: "sentry", place: "acme"), "a new source has no id yet: the server gives it one")
        XCTAssertEqual(sent(added), #"{"settings":{"alertSources":[{"id":"sentry-lantern","kind":"sentry","place":"lantern"},{"filter":"resource.type=\"k8s_container\"","id":"gcp-lantern-shop","kind":"gcp","place":"lantern-shop"},{"kind":"sentry","place":"acme"}]},"type":"settings.update"}"#)
        XCTAssertEqual(SettingsPage.noSource, "No source yet: errors are not read.")
    }

    func testAtNight() {
        XCTAssertTrue(page.overnight)
        XCTAssertFalse(page.trackerSync)
        XCTAssertEqual([page.quietFrom, page.quietTo], ["22:30", "07:30"])
        XCTAssertEqual([SettingsPage.overnightTitle, SettingsPage.syncTitle, SettingsPage.quietTitle], ["Overnight work", "Read the tracker at night", "Quiet hours"])
        XCTAssertEqual(page.night(overnight: false), Action(type: "settings.update", settings: .init(overnight: false)))
        XCTAssertEqual(page.night(trackerSync: true), Action(type: "settings.update", settings: .init(trackerSync: true)))
        XCTAssertEqual(sent(page.quiet(from: "23:00")), #"{"settings":{"quietFrom":"23:00"},"type":"settings.update"}"#)
    }

    // What I work on: the picker of pick.js, with its suggestions confirmed by one tap
    private static var picks: [String: Any] { [
        "repos": ["what": "GitHub", "unit": "repositories", "listed": true, "readAt": "2026-12-05T23:29:16Z",
                  "items": [["id": "lantern/web", "name": "lantern/web", "owner": "lantern", "state": "working"],
                            ["id": "lantern/api", "name": "lantern/api", "owner": "lantern", "state": "working"],
                            ["id": "lantern/infra", "name": "lantern/infra", "owner": "lantern", "state": "other", "private": true],
                            ["id": "lantern/docs", "name": "lantern/docs", "owner": "lantern", "state": "other"],
                            ["id": "lantern/old-site", "name": "lantern/old-site", "owner": "lantern", "state": "hidden", "archived": true]],
                  "proposals": [["id": "lantern/docs", "name": "lantern/docs", "why": "4 of your PRs · 2 reviews in 30 days"]]],
        "projects": ["what": "Jira", "unit": "projects", "items": [Any]()],
    ] }

    private func workOn(_ picks: [String: Any]? = SettingsPageTests.picks) -> [WorkOnPart]? {
        SettingsPage(Fixture.changed { tree in
            var setup = tree["setup"] as? [String: Any] ?? [:]
            setup["picks"] = picks
            tree["setup"] = setup
        }).workOn
    }

    func testWhatIWorkOnSuggestsAndPicksWithOneTap() throws {
        let parts = try XCTUnwrap(workOn())
        XCTAssertEqual(parts.map(\.title), ["Repositories on GitHub", "Projects in Jira"])
        XCTAssertEqual(WorkOnPart.title, "What I work on")
        let repos = parts[0], found = repos.found("")
        XCTAssertNil(repos.status, "a list that was read says nothing about it")
        XCTAssertEqual(repos.searchLabel, "Search repositories by name or owner")
        XCTAssertEqual(found.suggested, [WorkOnPart.Row(id: "lantern/docs", name: "lantern/docs", note: "4 of your PRs · 2 reviews in 30 days",
            buttons: [CardButton(label: "Work on it", does: .send(Action(type: "pick.set", id: "lantern/docs", mode: "working", scope: "repo")), done: "lantern/docs is worked on")])])
        XCTAssertEqual(sent(Action(type: "pick.set", id: "lantern/docs", mode: "working", scope: "repo")), #"{"id":"lantern/docs","mode":"working","scope":"repo","type":"pick.set"}"#)
        XCTAssertEqual(found.working.map(\.name), ["lantern/api", "lantern/web"], "sorted by name")
        XCTAssertEqual(found.working[0].buttons.map(\.label), ["Move to Other"])
        XCTAssertEqual(found.other.map(\.name), ["lantern/docs", "lantern/infra"])
        XCTAssertEqual(found.other[1].note, "private")
        XCTAssertEqual(found.other[0].buttons.map(\.label), ["Work on it", "Hide"])
        XCTAssertEqual(found.hidden.map(\.note), ["archived"])
        XCTAssertEqual(found.hidden[0].buttons.map(\.label), ["Un-hide"])

        // a search hides the suggestions and narrows every group
        let searched = repos.found("WEB")
        XCTAssertEqual(searched.suggested, [])
        XCTAssertEqual(searched.working.map(\.id), ["lantern/web"])
        XCTAssertEqual(searched.other, [])
        XCTAssertEqual(searched.noOther, "Nothing among the others matches.")
        XCTAssertEqual(repos.found("lantern docs").other.map(\.id), ["lantern/docs"], "each word, in any order")

        // the tracker's projects are listed once by themselves
        let projects = parts[1]
        XCTAssertEqual(projects.status, "Not listed yet")
        XCTAssertEqual(projects.listFirst, Action(type: "pick.list", scope: "project"))
        XCTAssertNil(repos.listFirst)
        XCTAssertEqual(projects.found("").noWorking, "None picked yet")
        XCTAssertEqual(projects.again?.does, .send(Action(type: "pick.list", scope: "project")))
    }

    func testWhatIWorkOnSaysWhatIsMissing() throws {
        let parts = try XCTUnwrap(workOn([:]))
        XCTAssertEqual(parts.map(\.missing), ["GitHub: not connected", "No tracker"])
        XCTAssertEqual(parts[1].title, "Projects in your tracker")
        let failed = try XCTUnwrap(workOn(["repos": ["what": "GitHub", "unit": "repositories", "problem": "GitHub refused the list",
                                                    "fix": [["text": "Sign in again"], ["text": "Open", "link": "https://github.example.test", "linkText": "the settings"]]]]))
        XCTAssertEqual(failed[0].problem, "GitHub refused the list")
        XCTAssertEqual(failed[0].why, "1. Sign in again\n2. Open the settings")
        XCTAssertNil(failed[0].status, "the problem says it")
    }
}
