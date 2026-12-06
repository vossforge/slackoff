// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A conversation with the assistant, a colleague's pull request to review and
// the assistant's own page say what the browser client says for the same data.

import XCTest
@testable import Slackoff

final class ChatPageTests: XCTestCase {
    private let utc = TimeZone(identifier: "UTC")!
    private let now = Words.date("2026-12-04T20:00:00Z")!

    func testAConversationIsToldDayByDay() {
        let page = ChatPage(Fixture.taskTalk, now: now, zone: utc)
        XCTAssertEqual(page.lines.count, 7)
        XCTAssertEqual(page.lines[0], .day("1 Dec"))
        XCTAssertEqual(page.lines[1], .mine(quote: "", text: "Start with a plan.", note: "19:55"))
        guard case .answer(let took, let steps, let text, _, let note) = page.lines[2] else { return XCTFail("the assistant's answer comes next") }
        XCTAssertEqual(took, "Took 3 steps")
        XCTAssertEqual(steps, ["Read the ticket", "Read the payment provider note", "Looked at the existing payment code"])
        XCTAssertTrue(text.hasPrefix("The plan is ready: keep cards as provider tokens"))
        XCTAssertEqual(note, "19:55")
        XCTAssertEqual(page.lines[3], .mine(quote: "", text: "Go ahead.", note: "19:55"))
        XCTAssertEqual(page.lines[4], .day("Today"), "the day is named once, when it changes")
        XCTAssertEqual(page.lines[5], .event("Tests finished: 42 passed. · 15:55"))
        XCTAssertFalse(page.working)
        XCTAssertFalse(page.empty)

        let yesterday = ChatPage(Fixture.talk, now: now, zone: utc)
        XCTAssertEqual(yesterday.lines.first, .day("Yesterday"))
        guard case .answer(let one, _, _, _, _) = yesterday.lines[2] else { return XCTFail("an answer") }
        XCTAssertEqual(one, "Took 1 step")

        XCTAssertTrue(ChatPage(nil, now: now).empty)
        XCTAssertEqual(ChatPage(Fixture.taskTalk, now: now, zone: utc, last: 2).lines.count, 3, "only the last turns are shown")
    }

    func testAShortAnswerShowsItsFirstParagraphAndKeepsTheRest() {
        XCTAssertTrue(ChatPage.firstParagraph("One.\n\nTwo.\n\nThree.") == ("One.", "Two.\n\nThree."))
        XCTAssertTrue(ChatPage.firstParagraph("Only one.") == ("Only one.", ""))
        XCTAssertEqual(ChatPage.restOfAnswer, "The rest of the answer")
        let full = ChatPage(Fixture.taskTalk, now: now, zone: utc)
        for line in full.lines {
            if case .answer(_, _, _, let rest, _) = line { XCTAssertEqual(rest, "", "by default the whole answer is shown, with no fold") }
        }
        let short = ChatPage(Fixture.taskTalk, now: now, zone: utc, full: false)
        XCTAssertEqual(short.lines.count, full.lines.count)
        for (long, cut) in zip(full.lines, short.lines) {
            guard case .answer(_, _, let whole, "", _) = long, case .answer(_, _, let first, let rest, _) = cut else { continue }
            XCTAssertEqual(rest.isEmpty ? first : first + "\n\n" + rest, whole, "nothing of the answer is lost")
            XCTAssertFalse(first.contains("\n\n"))
        }
    }

    func testTheModelAndEffortArePickedForOneMessage() {
        let auto = Picker()
        XCTAssertEqual(auto.label, "Model: Automatic · effort: Automatic")
        XCTAssertEqual(auto.short, "Auto")
        XCTAssertTrue(auto.starOnly, "Auto beside a button is its star alone")
        XCTAssertEqual(auto.joinedLabel, "Auto")
        XCTAssertEqual(Picker(effort: "high").joinedLabel, "Auto · effort: High")
        XCTAssertFalse(auto.chosen)
        let ask = Action(type: "task.message", task: "LAN-204", text: "Go on")
        XCTAssertEqual(auto.on(ask), ask, "what is automatic is left out")
        let opus = Picker(model: "opus", effort: "high")
        XCTAssertEqual(opus.label, "Model: Opus · effort: High")
        XCTAssertEqual(opus.short, "Opus")
        XCTAssertFalse(opus.starOnly, "a chosen model shows its name")
        XCTAssertEqual(opus.joinedLabel, "Model: Opus · effort: High")
        XCTAssertTrue(opus.chosen)
        var picked = ask
        picked.model = "opus"
        picked.effort = "high"
        XCTAssertEqual(opus.on(ask), picked)
        XCTAssertEqual(sent(Picker(effort: "low").on(ask)), #"{"effort":"low","task":"LAN-204","text":"Go on","type":"task.message"}"#)
        XCTAssertEqual([Picker.modelTitle, Picker.effortTitle], ["Who answers", "How hard it thinks"])
        XCTAssertEqual(Picker.efforts.map(\.name), ["Automatic", "Low", "Medium", "High", "Extra high", "Max"])
    }

    func testThePickerShowsTheWebsMarkOfTheModel() {
        XCTAssertEqual(["", "opus", "haiku", "codex", "gemini"].map { Picker(model: $0).mark }, ["spark", "claude", "claude", "codex", "gemini"])
        for mark in ["spark", "claude", "codex", "gemini"] { XCTAssertNotNil(IconPath.drawings[mark], mark) }
        let spark = IconPath.parts(IconPath.drawings["spark"]![0])
        XCTAssertEqual(spark.count, 1)
        XCTAssertTrue(spark[0].closed)
        XCTAssertEqual(spark[0].points.count, 8)
        XCTAssertEqual(spark[0].points[2], CGPoint(x: 14.2, y: 8))
        // relative lines, numbers run together, and H and V
        let stars = IconPath.parts(IconPath.drawings["gemini"]![1])
        XCTAssertEqual(stars[0].points[1].x, 12.75, accuracy: 0.001)
        XCTAssertEqual(stars[0].points[1].y, 4.05, accuracy: 0.001)
        XCTAssertEqual(IconPath.parts("M8.5 9h2v-3H4V2"), [IconPath.Part(points: [CGPoint(x: 8.5, y: 9), CGPoint(x: 10.5, y: 9), CGPoint(x: 10.5, y: 6), CGPoint(x: 4, y: 6), CGPoint(x: 4, y: 2)], closed: false)])
        XCTAssertEqual(IconPath.parts("M8 .4l.71 5.41")[0].points[1].x, 8.71, accuracy: 0.001)
    }

    func testWhatWasQuotedIsSetApartAndTheCostIsSaid() {
        var talk = Conversation()
        talk.state = "working"
        var asked = Conversation.Said(role: "owner", text: "> form.ts, line 14: timer = window.setTimeout\n> second line\nWhy wait?", time: "2026-12-04T19:00:00Z")
        asked.files = [Attached(id: "a", kind: "picture", name: "one.png"), Attached(id: "b", kind: "voice", seconds: 4, text: "Look here")]
        var answer = Conversation.Said(role: "assistant", text: "Because.", time: "2026-12-04T19:01:00Z")
        answer.tokens = 1840
        var short = Conversation.Said(role: "assistant", text: "Yes.", time: "2026-12-04T19:02:00Z")
        short.tokens = 310
        talk.turns = [asked, answer, short]
        let page = ChatPage(talk, now: now, zone: utc)
        XCTAssertEqual(page.lines[1], .mine(quote: "form.ts, line 14: timer = window.setTimeout\nsecond line", text: "Why wait?", note: "19:00", files: asked.files))
        XCTAssertEqual(page.lines[2], .answer(took: "", steps: [], text: "Because.", note: "19:01 · 1.8k tokens"))
        XCTAssertEqual(page.lines[3], .answer(took: "", steps: [], text: "Yes.", note: "19:02 · 310 tokens"))
        XCTAssertTrue(page.working)
    }

    func testAMessageOnItsWayIsShownUntilTheConversationHasIt() {
        let sent = Pending(scope: "general", text: "And the promo codes?", at: now.addingTimeInterval(-20))
        let page = ChatPage(Fixture.talk, pending: [sent], now: now, zone: utc)
        XCTAssertEqual(page.lines.last, .mine(quote: "", text: "And the promo codes?", note: "sending…"))

        var read = Fixture.talk
        read.turns.append(Conversation.Said(role: "owner", text: "And the promo codes?", time: "2026-12-04T19:59:41Z"))
        XCTAssertTrue(sent.seen(in: read))
        XCTAssertEqual(ChatPage(read, pending: [sent], now: now, zone: utc).lines.last, .mine(quote: "", text: "And the promo codes?", note: "19:59"), "it is not shown twice")

        var before = Fixture.talk
        before.turns.append(Conversation.Said(role: "owner", text: "And the promo codes?", time: "2026-12-03T10:00:00Z"))
        XCTAssertFalse(sent.seen(in: before), "the same words said a day earlier are another message")

        let lost = Pending(scope: "general", text: "Hello?", at: now.addingTimeInterval(-16 * 60))
        XCTAssertEqual(ChatPage(Fixture.talk, pending: [lost], now: now, zone: utc).lines.count, 3, "after a quarter of an hour it is not on its way any more")
    }
}

final class ReviewPageTests: XCTestCase {
    private func request(_ change: @escaping (inout [String: Any]) -> Void, own: Bool = false) -> Snapshot {
        Fixture.changed { tree in
            var requests = tree["reviewRequests"] as! [[String: Any]]
            change(&requests[0])
            tree["reviewRequests"] = requests
            if own { tree["app"] = ["name": "Slackoff", "mode": "real"] }
        }
    }

    private let drafts: [[String: Any]] = [
        ["id": "d1", "file": "checkout/address-form.ts", "line": 14, "side": "new", "text": "Why 250?", "mine": true],
        ["id": "d2", "file": "", "line": 0, "side": "", "text": "A short test for the empty state would make this safer.", "mine": false],
        ["id": "d3", "file": "gone.ts", "line": 3, "side": "new", "text": "This file is not in the changes any more.", "mine": false],
    ]

    func testANewRequestOffersTheAssistantsReviewAndTheTwoVerdicts() throws {
        let waiting = try XCTUnwrap(ReviewPage(Fixture.snapshot, id: "rr2", changes: .loading, now: Fixture.now))
        XCTAssertEqual(waiting.name, "lantern/web #392 · by Elif Kaya · main ← grid-skeletons")
        XCTAssertEqual(waiting.title, "Skeleton loaders instead of the eternal spinner")
        XCTAssertEqual(waiting.explanation, "Shows grey placeholders while products load, so the page at least looks fast.")
        XCTAssertEqual(waiting.description, "", "the demo keeps to the short words")
        XCTAssertNil(waiting.verdict)
        XCTAssertNil(waiting.asks)
        XCTAssertEqual(waiting.assistant, .fresh)
        XCTAssertEqual(waiting.scope, "review:rr2")
        XCTAssertEqual(waiting.writing, ReviewPage.Writing(), "a comment can be written, and the assistant asked before it reviewed")
        XCTAssertEqual(waiting.writing?.add, "Add to my review")
        XCTAssertEqual(waiting.writing?.ask, "Ask the assistant")
        XCTAssertEqual(waiting.verdicts, [], "nothing is sent before the changes were read")
        XCTAssertNil(waiting.noCode)

        let page = try XCTUnwrap(ReviewPage(Fixture.snapshot, id: "rr2", changes: .files(Fixture.files), now: Fixture.now))
        XCTAssertEqual(page.verdicts.map(\.label), ["Request changes", "Approve"])
        XCTAssertEqual(page.verdicts[1], ReviewPage.Verdict(kind: "approve", label: "Approve", primary: true, title: "Approve this pull request?",
                                                            line: "Your review of lantern/web #392 will be posted on the code host under your name.",
                                                            includes: false, yes: "Approve"))
        XCTAssertEqual(page.verdicts[0].title, "Request changes?")
        XCTAssertEqual(page.verdicts[0].include, "", "there are no comments to include")

        XCTAssertEqual(ReviewPage(Fixture.snapshot, id: "rr2", changes: .failed, now: Fixture.now)?.noCode, "The changes could not be loaded.")
        XCTAssertEqual(ReviewPage(Fixture.snapshot, id: "rr2", changes: .files([]), now: Fixture.now)?.noCode, "Nothing to show yet.")
        XCTAssertNil(ReviewPage(Fixture.snapshot, id: "rr9", changes: nil, now: Fixture.now), "a request that is not there has no page")
    }

    func testWhatTheAssistantDraftedWaitsForTheOwner() throws {
        let drafts = drafts
        let ready = request { $0["status"] = "ready"; $0["drafts"] = drafts; $0["summaryForAuthor"] = "Looks good. One small remark below."; $0["host"] = "GitLab" }
        let page = try XCTUnwrap(ReviewPage(ready, id: "rr2", changes: .files(Fixture.files), now: Fixture.now))
        XCTAssertEqual(page.assistant, .read(warnings: [], lay: false, again: true), "its remarks are laid out by line already")
        XCTAssertEqual(page.writing?.ask, "Ask the assistant")
        XCTAssertEqual(page.drafts, [ReviewPage.DraftBox(id: "d1", file: "checkout/address-form.ts", line: 14, by: "Your comment", text: "Why 250?")])
        XCTAssertEqual(page.whole.map(\.id), ["d2", "d3"], "a comment on a line that is not in the changes stands with those on the whole")
        XCTAssertEqual(page.whole[0].by, "Drafted by the assistant")
        XCTAssertEqual(page.verdicts.map(\.label), ["Post the 3 comments only", "Request changes", "Approve"])
        XCTAssertEqual(page.verdicts[0].line, "Your comments on lantern/web !392 will be posted on GitLab under your name. You neither approve nor request changes yet.")
        XCTAssertEqual(page.verdicts[0].yes, "Post the comments")
        XCTAssertEqual(page.verdicts[1].note, "Looks good. One small remark below.", "what the assistant would tell the author stands in the note, to be changed")
        XCTAssertEqual(page.verdicts.map(\.include), Array(repeating: "Include the 3 comments on the code", count: 3))
        XCTAssertEqual(page.verdicts.map(\.includes), [true, true, false], "an approval goes without the comments unless the owner says so")
        XCTAssertNil(page.verdicts[2].done)

        let one = request { $0["status"] = "ready"; $0["drafts"] = [drafts[0]] }
        let single = try XCTUnwrap(ReviewPage(one, id: "rr2", changes: .files(Fixture.files), now: Fixture.now))
        XCTAssertEqual(single.verdicts[0].label, "Post the comment only")
        XCTAssertEqual(single.verdicts[0].include, "Include the comment on the code")
        XCTAssertEqual(single.assistant, .read(warnings: [], lay: true, again: true), "only the owner's comment is there: the assistant can still lay its remarks out")

        XCTAssertEqual(ReviewPage.question(file: "a.ts", line: 7, code: "   let x = 1  ", text: "Why?"), "> a.ts, line 7: let x = 1\nWhy?")
    }

    func testWhatWentWrongWithTheAssistantsReviewIsSaidWithTheWayOut() throws {
        XCTAssertEqual(ReviewPage(request { $0["status"] = "working" }, id: "rr2", changes: nil, now: Fixture.now)?.assistant, .reading)
        let failed = try XCTUnwrap(ReviewPage(request { $0["status"] = "error" }, id: "rr2", changes: nil, now: Fixture.now))
        XCTAssertEqual(failed.assistant, .read(warnings: [ReviewPage.Again(text: "The assistant did not finish its review.", button: "Try again")], lay: false, again: false))
        let stale = try XCTUnwrap(ReviewPage(request { $0["status"] = "ready"; $0["stale"] = true }, id: "rr2", changes: nil, now: Fixture.now))
        XCTAssertEqual(stale.assistant, .read(warnings: [ReviewPage.Again(
            text: "New commits arrived since the assistant read this. Its comments for the earlier commit are held back.", button: "Review the new commits")], lay: false, again: false))
    }

    func testAGivenReviewAsksNothingMore() throws {
        let drafts = drafts
        let approved = request { $0["verdict"] = ["kind": "approve", "time": "2026-12-04T18:27:50Z"]; $0["drafts"] = drafts }
        let page = try XCTUnwrap(ReviewPage(approved, id: "rr2", changes: .files(Fixture.files), now: Fixture.now))
        XCTAssertEqual(page.verdict, "You approved this pull request 30 min ago.")
        XCTAssertNil(page.writing)
        XCTAssertEqual(page.verdicts, [])
        XCTAssertFalse(page.drafts[0].open, "what was not sent with the review can only be read")
        let changes = request { $0["verdict"] = ["kind": "changes", "time": "2026-12-04T18:27:50Z"] }
        XCTAssertEqual(ReviewPage(changes, id: "rr2", changes: nil, now: Fixture.now)?.verdict, "You asked for changes 30 min ago.")
    }

    func testWithOnesOwnDataThePageSaysWhoAsksAndThatTheReviewWasPosted() throws {
        let own = request({ $0["tickets"] = ["LAN-240", "LAN-241"] }, own: true)
        let page = try XCTUnwrap(ReviewPage(own, id: "rr2", changes: .files(Fixture.files), now: Fixture.now))
        XCTAssertEqual(page.name, "lantern/web #392 · by Elif Kaya · main ← grid-skeletons · LAN-240, LAN-241")
        XCTAssertEqual(page.asks, ReviewPage.Asks(who: "Elif Kaya asks for your review",
                                                  note: "asked 3 hours ago. Select a line to comment on it; nothing is posted until you send the review."))
        XCTAssertEqual(page.description, "Replaces the spinner with skeleton cards. The spinner has been informed.")
        XCTAssertEqual(page.verdicts.map(\.done), ["Your review is posted", "Your review is posted"])
    }

    func testTheAssistantTestsAPullRequestUnderReviewAndReportsOnThisPage() throws {
        let fresh = try XCTUnwrap(ReviewPage(request({ _ in }, own: true), id: "rr2", changes: nil, now: Fixture.now))
        XCTAssertEqual(fresh.testing?.offer, Offer(label: "Test it", primary: false, action: Action(type: "pr.test", pr: "rr2"), done: "The assistant is testing it", picks: true))

        let running = try XCTUnwrap(ReviewPage(request({ $0["testing"] = true }, own: true), id: "rr2", changes: nil, now: Fixture.now))
        XCTAssertNil(running.testing?.offer)
        XCTAssertEqual(running.testing?.running, "Testing…")

        let tested = try XCTUnwrap(ReviewPage(request({
            $0["tested"] = ["time": "2026-12-04T18:52:50Z", "commit": "abc123def456", "text": "`make lint` fails in grid.ts:12."]
        }, own: true), id: "rr2", changes: nil, now: Fixture.now))
        XCTAssertEqual(tested.testing?.offer?.label, "Test it again")
        XCTAssertEqual(tested.testing?.report?.head, "The assistant tested abc123def456 5 min ago")
        XCTAssertEqual(tested.testing?.report?.text, "`make lint` fails in grid.ts:12.")
    }
}

final class AssistantPageTests: XCTestCase {
    func testWhatRunsWhatWaitsAndWhatItCost() {
        let page = AssistantPage(Fixture.snapshot, now: Fixture.now)
        XCTAssertEqual(page.working.map(\.text), ["Testing the guest form with emoji in every field", "Fixing your note in the tokenizer"])
        XCTAssertEqual(page.working[0].task, "LAN-211")
        XCTAssertEqual(page.working[0].note, "14 min")
        XCTAssertEqual(page.working[0].action, Action(type: "assistant.stop", id: "task:LAN-211"))
        XCTAssertEqual(page.queue.map(\.note), ["Now", "In the background"])
        XCTAssertEqual(page.queue[1].action, Action(type: "queue.remove", task: "LAN-221", text: "Synonyms: carry on once you answer"))
        XCTAssertEqual(page.usedToday, "184k tokens used today")
        XCTAssertEqual(page.limits, [
            AssistantPage.Limit(name: "This 5-hour window", used: 62, full: false, resets: "starts again in 1 hour"),
            AssistantPage.Limit(name: "This week", used: 31, full: false, resets: "starts again in 2 days"),
        ])
        XCTAssertFalse(page.noLimits)
        XCTAssertEqual(page.done.map(\.text), ["Started fixing your note in the tokenizer", "Testing the guest form with emoji in every field",
                                               "A second model reviewed saved cards and found nothing to gloat about"])
        XCTAssertEqual(page.done[2].note, "3 hours ago")
        XCTAssertNil(page.done[0].action, "what is done is only read")
    }

    func testAFullLimitIsMarkedAndOldWorkIsLeftOut() {
        let later = AssistantPage(Fixture.changed { tree in
            tree["usage"] = ["today": 1_250_000, "limits": [["name": "This week", "used": 91, "resets": NSNull()]]]
            var assistant = tree["assistant"] as! [String: Any]
            assistant["agents"] = [["id": "bg1", "text": "Reading the logs", "task": "", "since": "2026-12-04T18:52:50Z", "about": "Why the build is slow"]]
            tree["assistant"] = assistant
        }, now: Fixture.now.addingTimeInterval(22 * 3600))
        XCTAssertEqual(later.usedToday, "1.2M tokens used today")
        XCTAssertEqual(later.limits, [AssistantPage.Limit(name: "This week", used: 91, full: true, resets: "")])
        XCTAssertEqual(later.working[0].text, "Why the build is slow · Reading the logs")
        XCTAssertEqual(later.done.count, 2, "only the last 24 hours")

        let quiet = AssistantPage(Fixture.changed { $0["usage"] = ["today": 0, "limits": [[String: Any]]()]; $0["queue"] = [[String: Any]]() }, now: Fixture.now)
        XCTAssertEqual(quiet.usedToday, "")
        XCTAssertEqual(quiet.queue, [])
        let unlimited = AssistantPage(Fixture.changed { $0["usage"] = ["today": 900, "limits": [[String: Any]]()] }, now: Fixture.now)
        XCTAssertEqual(unlimited.usedToday, "900 tokens used today")
        XCTAssertTrue(unlimited.noLimits)
    }

    func testASpreadsheetIsAttachedAndShownByItsName() {
        XCTAssertEqual(Attaching.kind(of: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", name: "Plan.XLSX"), "table")
        XCTAssertEqual(Attaching.kind(of: "text/csv", name: "hours.csv"), "table")
        XCTAssertEqual(Attaching.kind(of: "image/png", name: "screen.png"), "picture")
        XCTAssertEqual(Attaching.kind(of: "audio/m4a"), "voice")
        XCTAssertFalse(Attaching.isTable("plan.txt"))
        XCTAssertEqual(Attaching(kind: "table", name: "Plan.xlsx").chip(voiceReady: true).busy, "Reading the spreadsheet…")
        XCTAssertEqual(Attaching.words(Attached(id: "f1", kind: "table", name: "Plan.xlsx"), voiceReady: true), Attaching.Chip(title: "Plan.xlsx"))
        XCTAssertEqual(Attaching.words(Attached(id: "f2", kind: "table"), voiceReady: true).title, "Spreadsheet")
        XCTAssertEqual(Attaching.attach, "Attach a picture, a sound file, a video or a spreadsheet")
    }
}
