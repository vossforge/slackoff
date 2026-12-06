// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The line about the assistant leads where it works, as in the browser:
// one place straight, several as a short list.

import XCTest
@testable import Slackoff

final class WorkPlacesTests: XCTestCase {
    func testEachKindOfPlaceLeadsToItsPage() {
        let cases: [(AgentPlace, WorkPlace)] = [
            (AgentPlace(kind: "task", id: "T-1", name: "T-1"), WorkPlace(tab: "home", to: .chat(task: "T-1"), name: "T-1")),
            (AgentPlace(kind: "changes", id: "acme/web#4", name: "acme/web#4"), WorkPlace(tab: "pulls", to: .changes("acme/web#4"), name: "acme/web#4")),
            (AgentPlace(kind: "review", id: "acme/web#5", name: "acme/web#5"), WorkPlace(tab: "pulls", to: .review("acme/web#5"), name: "acme/web#5")),
            (AgentPlace(kind: "prs", name: "My pull requests"), WorkPlace(tab: "pulls", to: nil, name: "My pull requests")),
            (AgentPlace(kind: "colleagues", name: "Colleagues ask"), WorkPlace(tab: "home", to: nil, name: "Colleagues ask")),
            (AgentPlace(kind: "errors", name: "Errors"), WorkPlace(tab: "home", to: .errors, name: "Errors")),
            (AgentPlace(kind: "projects", name: "Projects"), WorkPlace(tab: "projects", to: nil, name: "Projects")),
            (AgentPlace(kind: "project", id: "lantern", name: "Lantern"), WorkPlace(tab: "projects", to: .project("lantern"), name: "Lantern")),
            (AgentPlace(kind: "note", id: "doc-1", project: "lantern", name: "Release plan"), WorkPlace(tab: "projects", to: .note(project: "lantern", note: "doc-1"), name: "Release plan")),
            (AgentPlace(kind: "knowledge", name: "What it knows"), WorkPlace(tab: "assistant", to: nil, name: "What it knows")),
            (AgentPlace(kind: "app", name: "Change this app"), WorkPlace(tab: "system", to: .appChat, name: "Change this app")),
        ]
        for (place, want) in cases { XCTAssertEqual(WorkPlace(place), want, place.kind) }
        XCTAssertNil(WorkPlace(AgentPlace(kind: "nonsense")))
    }

    func testEachPlaceOnceInOrderNoneWithoutAPlace() {
        let task = AgentPlace(kind: "task", id: "T-1", name: "T-1")
        let agents = [
            Agent(id: "task:T-1", task: "T-1", text: "Answering", place: task),
            Agent(id: "task:T-1#bg2", task: "T-1", text: "Working", place: task),
            Agent(id: "read:alerts", text: "Reading the alerts", place: AgentPlace(kind: "errors", name: "Errors")),
            Agent(id: "old", text: "Something"),
        ]
        XCTAssertEqual(WorkPlace.of(agents), [WorkPlace(tab: "home", to: .chat(task: "T-1"), name: "T-1"), WorkPlace(tab: "home", to: .errors, name: "Errors")])
    }

    func testTheDemosLineLeadsToTheTwoTasksItWorksOn() {
        XCTAssertEqual(Fixture.snapshot.agents.first?.place, AgentPlace(kind: "task", id: "LAN-211", name: "LAN-211"))
        let page = HomePage(Fixture.snapshot, now: Fixture.now)
        XCTAssertEqual(page.places.map(\.name), ["LAN-211", "LAN-219"])
        XCTAssertEqual(page.places.first?.to, .chat(task: "LAN-211"))
    }
}
