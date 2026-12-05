// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The question asked from a page, and the skills of the assistant, in the
// browser client's words.

import XCTest
@testable import Slackoff

final class AskPanelTests: XCTestCase {
    func testAPageIsAskedAboutFromThatPage() throws {
        let home = try XCTUnwrap(AskPanel(Fixture.snapshot, page: "home"))
        XCTAssertEqual(home.title, "Ask the assistant")
        XCTAssertEqual(home.scopes, ["general"])
        XCTAssertEqual(home.placeholder("general"), "Ask about your work or about this app")
        XCTAssertEqual(home.action(scope: "general", text: "What is this?"), Action(type: "ask", text: "What is this?", scope: "general", page: "Home"))
        XCTAssertEqual(AskPanel(Fixture.snapshot, page: "pulls")?.action(scope: "general", text: "x").page, "My pull requests")
        XCTAssertEqual(["home", "pulls", "projects", "errors", "system"].map { AskPanel.pageNames[$0] }, ["Home", "My pull requests", "Projects", "Errors", "System"])
        XCTAssertNil(AskPanel(Fixture.snapshot, page: "assistant"), "the assistant's own page has its chat")
        XCTAssertNil(AskPanel(Fixture.snapshot, page: "task"))
        XCTAssertEqual([AskPanel.button, AskPanel.buttonTitle], ["Ask", "Ask the assistant"])
    }

    func testTheAppIsChangedFromInsideOnlyWhereItCanBe() throws {
        let own = try XCTUnwrap(AskPanel(Fixture.own, page: "system"))
        XCTAssertEqual(own.scopes, ["general", "app"])
        XCTAssertEqual(own.scopes.map(AskPanel.name), ["Ask about work", "Change this app"])
        XCTAssertEqual(own.title, "What to talk about")
        XCTAssertEqual(own.placeholder("app"), "What should be different in this app?")
        XCTAssertEqual(own.action(scope: "app", text: "Bigger buttons"), Action(type: "ask", text: "Bigger buttons", scope: "app", page: "System"))
        let demo = try XCTUnwrap(AskPanel(Fixture.snapshot, page: "system"))
        XCTAssertEqual(demo.action(scope: "app", text: "x").scope, "general", "the demo does not change the app")
    }

    func testSkillsStartAtOnceOnWordsOrOnARecord() throws {
        let skills = SkillRow.of(Fixture.own)
        XCTAssertEqual(skills.map(\.needs), ["work", "work", "file", "text", "text"])
        var next = Action(type: "ask", text: "What to do next", scope: "general", page: "Assistant")
        next.skill = "next"
        XCTAssertEqual(skills[0].action(), next)
        let proofread = skills[4]
        XCTAssertEqual(proofread.asks, "Paste your text.")
        XCTAssertNil(proofread.action(text: "  "))
        var checked = Action(type: "ask", text: "Proofread:\n\nHello", scope: "general", page: "Assistant")
        checked.skill = "proofread"
        XCTAssertEqual(proofread.action(text: " Hello "), checked)
        XCTAssertEqual(SkillRow.writeFirst, "Write or paste the text first")
        XCTAssertEqual(SkillRow.textNote, "The answer comes in the chat below. What you write here goes to the assistant's provider.")
        let meeting = skills[2]
        XCTAssertEqual(meeting.takes, ".vtt,.srt,.txt,.md,text/*")
        var read = Action(type: "ask", text: "Read the meeting record “standup.vtt”. It is in the folder “k9” of what I gave you to know. In the record I am “Sam”.", scope: "general", page: "Assistant")
        read.skill = "meeting"
        XCTAssertEqual(meeting.record(name: "standup.vtt", folder: "k9", me: " Sam "), read)
        XCTAssertEqual(SkillRow.pastedName(Fixture.now), "meeting-2026-12-04.txt")
    }
}
