// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home says the same words, in the same order, as the browser client does
// for the same snapshot.

import XCTest
@testable import Slackoff

/// Home by blocks, as the browser draws it when the server sends no order: what each card says is the same in both.
func blocks(_ s: Snapshot, now: Date) -> HomePage {
    var s = s
    s.derived.home.order = []
    return HomePage(s, now: now)
}

final class HomePageTests: XCTestCase {
    private let page = blocks(Fixture.snapshot, now: Fixture.now)

    func testEachBlockIsInTheServersOrder() {
        let ranked = HomePage(Fixture.snapshot, now: Fixture.now)
        XCTAssertEqual(ranked.sections.map(\.title), ["The assistant asks", "My pull requests", "Your review is asked", "Colleagues ask"])
        XCTAssertEqual(ranked.sections.map { $0.cards.map(\.id) }, [
            ["approval:LAN-204", "question:q1", "plan:LAN-232"],
            ["replies:lantern/web#388", "problem:lantern/api#398", "merge:lantern/api#405"],
            ["review:rr2"],
            ["chat:c3", "chat:c4"],
        ], "each block in the server's order")
        XCTAssertEqual(ranked.summary, page.summary, "the line under the heading still names every block")
        let all = ranked.sections.flatMap(\.cards)
        XCTAssertEqual(all.filter { $0.facts.contains(HomePage.firstMark) }.map(\.id), ["replies:lantern/web#388"], "one quiet mark, on the card to do first")
        let unmarked = all.map { c in var c = c; c.facts.removeAll { $0 == HomePage.firstMark }; return c }
        XCTAssertEqual(unmarked.sorted { $0.id < $1.id }, page.sections.flatMap(\.cards).sorted { $0.id < $1.id }, "the same cards")

        // what the rank does not name still shows, in its block's order, and nothing is marked
        let none = Fixture.changed { tree in
            var d = tree["derived"] as! [String: Any], home = d["home"] as! [String: Any]
            home["order"] = [[String: Any]]()
            d["home"] = home
            tree["derived"] = d
        }
        let plain = HomePage(none, now: Fixture.now)
        XCTAssertEqual(plain.sections.map { $0.cards.map(\.id) }, page.sections.map { $0.cards.map(\.id) })
        XCTAssertFalse(plain.sections.flatMap(\.cards).contains { $0.facts.contains(HomePage.firstMark) })

        // the comments on a pull request that is broken belong to its card
        let broken = Fixture.changed { tree in
            var d = tree["derived"] as! [String: Any], home = d["home"] as! [String: Any]
            home["problems"] = ["lantern/web#388"]
            home["order"] = [["kind": "problem", "id": "lantern/web#388"], ["kind": "replies", "id": "lantern/web#388"], ["kind": "nothing-known", "id": "x"]]
            d["home"] = home
            tree["derived"] = d
        }
        let cards = HomePage(broken, now: Fixture.now).sections.flatMap(\.cards).filter { $0.id.hasSuffix("lantern/web#388") }
        XCTAssertEqual(cards.map(\.id), ["problem:lantern/web#388"], "no card of its own for the comments")
        XCTAssertTrue(cards[0].facts.contains(HomePage.firstMark), "the first the rank names that is shown")
        XCTAssertTrue(cards[0].pieces.contains(.muted("1 comment from a reviewer also waits for your reply.")))
    }

    func testBlocksComeInTheBrowsersOrder() {
        XCTAssertEqual(page.sections.map(\.title), ["The assistant asks", "My pull requests", "Your review is asked", "Colleagues ask"])
        XCTAssertEqual(page.sections.map { $0.cards.map(\.id) }, [
            ["question:q1", "plan:LAN-232", "approval:LAN-204"],
            ["problem:lantern/api#398", "replies:lantern/web#388", "merge:lantern/api#405"],
            ["review:rr2"],
            ["chat:c3", "chat:c4"], // in the chat's own order, as the server ranked them
        ])
    }

    func testTheLineUnderTheHeadingNamesEveryBlock() {
        XCTAssertEqual(page.summary, "3 from the assistant · 3 on my pull requests · 1 review request · 2 messages from colleagues")
        XCTAssertNil(page.nothing)
        XCTAssertEqual(page.chatLook?.text, "Last checked 50 min ago")
        XCTAssertEqual(page.chatLook?.wrong, false)
        XCTAssertEqual(page.live, "Testing the guest form with emoji in every field · 14 min · 2 agents running")
    }

    func testWhatTheAssistantAsks() {
        let cards = page.sections[0].cards
        XCTAssertEqual(cards[0], HomeCard(id: "question:q1", source: .assistant, what: "A question", facts: ["LAN-221", "open for 1 day"], pieces: [
            .title("Count plurals as synonyms automatically (laptop, laptops)? Or I keep typing them by hand until I retire."),
            .more(summary: "The assistant suggests: yes", detail: "The nightly query set has 23 plural queries with no result today. Automatic plurals fix 21 of them and break none. The other two are typos in a plural costume."),
        ], buttons: [
            CardButton(label: "Yes", primary: true, does: .send(Action(type: "question.answer", id: "q1", answer: "yes"))),
            CardButton(label: "No", does: .send(Action(type: "question.answer", id: "q1", answer: "no"))),
            CardButton(label: "Another answer", does: .ownAnswer(question: "q1")),
        ], leads: Lead(label: "Open the task", to: .task("LAN-221"))))
        XCTAssertEqual(cards[1], HomeCard(id: "plan:LAN-232", source: .assistant, what: "A plan to approve", facts: ["LAN-232"], pieces: [
            .title("Remember the delivery address"),
            .muted("4 steps, first: Keep the last three addresses of a buyer, newest first."),
        ], leads: Lead(label: "Read the plan", to: .task("LAN-232"))))
        XCTAssertEqual(cards[2], HomeCard(id: "approval:LAN-204", source: .assistant, what: "Ready for your review", facts: ["LAN-204"], pieces: [
            .title("Pay without finding the wallet"),
            .muted("The assistant's own tests passed"),
        ], leads: Lead(label: "See the changes", to: .changes("lantern/api@agent/LAN-204-saved-cards"))))
    }

    func testMyPullRequests() {
        let cards = page.sections[1].cards
        XCTAssertEqual(cards[0], HomeCard(id: "problem:lantern/api#398", source: .codeHost(""), what: "Checks are failing", facts: ["LAN-176", "lantern/api #398"], wrong: true, pieces: [
            .title("Order confirmation, sent only once"),
            .muted("Failed: integration tests"),
        ], leads: Lead(label: "Open the pull request", to: .changes("lantern/api#398")), out: "https://code.example.test/lantern/api/pull/398"))
        XCTAssertEqual(cards[1], HomeCard(id: "replies:lantern/web#388", source: .codeHost(""), what: "Needs your reply", facts: ["lantern/web #388", "1 comment from a reviewer", "a reply is drafted"], pieces: [
            .title("Autocomplete that knows where you live"),
            .said(who: "Priya Raman", text: "Why wait 250 ms before suggesting? On fast internet it feels like the form is rethinking its life."),
        ], leads: Lead(label: "Open the reply", to: .changes("lantern/web#388", thread: "t1")), out: "https://code.example.test/lantern/web/pull/388"))
        XCTAssertEqual(cards[2], HomeCard(id: "merge:lantern/api#405", source: .codeHost(""), what: "Ready to merge", facts: ["LAN-187", "lantern/api #405"], pieces: [
            .title("Fix the one-cent bug accounting found"),
            .muted("Mira Okafor approved"),
        ], buttons: [CardButton(label: "Merge into main", primary: true, does: .send(Action(type: "pr.merge", pr: "lantern/api#405")), confirm: Confirm(
            title: "Merge this pull request?",
            lines: ["Fix the one-cent bug accounting found — lantern/api #405", "It merges agent/LAN-187-tax-rounding into main, under your name."],
            yes: "Merge into main"), done: "Merged into main")], leads: Lead(label: "Open the pull request", to: .changes("lantern/api#405")), out: "https://code.example.test/lantern/api/pull/405"))
    }

    func testAPullRequestThatCannotMergeSaysWhyAndAConflictCanBeHandedToTheAssistant() {
        let blocked = blocks(Fixture.changed { tree in
            var derived = tree["derived"] as! [String: Any], prs = derived["prs"] as! [String: Any]
            var view = prs["lantern/api#405"] as! [String: Any]
            view["mergeable"] = false
            view["mergeBlock"] = "Waits for a second approval"
            prs["lantern/api#405"] = view
            derived["prs"] = prs
            tree["derived"] = derived
            var pulls = tree["pullRequests"] as! [[String: Any]]
            let at = pulls.firstIndex { $0["id"] as? String == "lantern/api#405" }!
            pulls[at]["conflict"] = true
            tree["pullRequests"] = pulls
        }, now: Fixture.now)
        let card = blocked.sections[1].cards.first { $0.id == "merge:lantern/api#405" }
        XCTAssertEqual(card?.pieces.last, .muted("Waits for a second approval"))
        XCTAssertEqual(card?.buttons, [CardButton(label: "Fix the conflict", primary: true, does: .send(Action(type: "task.fixConflicts", task: "LAN-187")))])

        // an old ask is no timer: what shows is the task's run, from the server
        let asked = blocks(Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            let at = pulls.firstIndex { $0["id"] as? String == "lantern/api#398" }!
            pulls[at]["conflict"] = true
            tree["pullRequests"] = pulls
            var tasks = tree["tasks"] as! [[String: Any]]
            let task = tasks.firstIndex { $0["key"] as? String == "LAN-176" }!
            tasks[task]["conflictAskedAt"] = "2026-12-04T17:57:50Z"
            tree["tasks"] = tasks
        }, now: Fixture.now)
        XCTAssertEqual(asked.sections[1].cards.first { $0.id == "problem:lantern/api#398" }?.buttons.map(\.label), ["Fix the conflict"])

        // while the task's assistant works: a few words, the time, and Stop; its live words stay in its chat
        func withFix(_ fix: [String: Any]) -> HomePage {
            blocks(Fixture.changed { tree in
                var pulls = tree["pullRequests"] as! [[String: Any]]
                let at = pulls.firstIndex { $0["id"] as? String == "lantern/api#398" }!
                pulls[at]["conflict"] = true
                pulls[at]["fix"] = fix
                tree["pullRequests"] = pulls
            }, now: Fixture.now)
        }
        let working = withFix(["asked": "2026-12-04T18:55:50Z", "running": true, "stop": "task:LAN-176"]).sections[1].cards.first { $0.id == "problem:lantern/api#398" }
        XCTAssertEqual(working?.pieces.last, .muted("Resolving… · 2 min"))
        XCTAssertEqual(working?.buttons, [CardButton(label: "Stop", primary: false, does: .send(Action(type: "assistant.stop", id: "task:LAN-176")))])

        // what came of it shows at once
        let failed = withFix(["asked": "2026-12-04T18:55:50Z", "problem": "The assistant finished without a fix. Its chat says why."]).sections[1].cards.first { $0.id == "problem:lantern/api#398" }
        XCTAssertEqual(failed?.pieces.last, .muted("The assistant finished without a fix. Its chat says why."))
        XCTAssertEqual(failed?.buttons, [CardButton(label: "Try again", primary: true, does: .send(Action(type: "task.fixConflicts", task: "LAN-176")))])
    }

    func testReviewsAndColleagues() {
        XCTAssertEqual(page.sections[2].cards, [HomeCard(id: "review:rr2", source: .codeHost(""), what: "Elif Kaya asks for your review", facts: ["lantern/web #392", "3 hours ago"], pieces: [
            .title("Skeleton loaders instead of the eternal spinner"),
            .muted("Shows grey placeholders while products load, so the page at least looks fast."),
        ], leads: Lead(label: "Open the review", to: .review("rr2")), out: "https://code.example.test/lantern/web/pull/392")])
        let colleagues = page.sections[3].cards
        XCTAssertEqual(colleagues[1].what, "Jonas Weber wrote to you")
        XCTAssertEqual(colleagues[1].facts, ["#platform", "3 hours ago"])
        XCTAssertEqual(colleagues[1].pieces, [.quote("Who knows why my GitHub token is committed in lantern/api? …oh. That was me. Rotating it now. Nobody saw this message, right?"), .conversation(id: "c4")])
        XCTAssertEqual(colleagues[0].what, "Viktor Brandt asks for work no task covers")
        XCTAssertEqual(colleagues[0].facts, ["direct message", "1 hour ago", "3 messages"], "three messages in a row are one, and say so quietly")
    }

    func testPastTheCapTheLookAtTheChatSaysQuietlyHowManyMoreWait() {
        let more = blocks(Fixture.changed { tree in
            var chat = tree["chat"] as! [String: Any]
            chat["more"] = 4
            tree["chat"] = chat
        }, now: Fixture.now)
        XCTAssertTrue(more.chatLook?.text.hasSuffix(" · +4 more") == true, more.chatLook?.text ?? "")
        XCTAssertFalse(page.chatLook?.text.contains("more") == true)
    }

    func testAMessageShowsWhatWasSaidJustBefore() {
        let cards = page.sections[3].cards
        XCTAssertEqual(cards.first { $0.id == "chat:c3" }?.pieces[1], .muted("You wrote: Dark mode is planned for next quarter, after the checkout work."))
        XCTAssertEqual(cards.first { $0.id == "chat:c4" }?.pieces.count, 2, "nothing before, nothing shown: the message and the way to the conversation")
        let asked = blocks(Fixture.changed { tree in
            var chat = tree["chat"] as! [String: Any], items = chat["items"] as! [[String: Any]]
            let c4 = items.firstIndex { $0["id"] as? String == "c4" }!
            items[c4]["before"] = ["you": "Is the token rotated?", "asked": true, "them": "Not yet.",
                                   "thread": [["mine": true, "text": "Is the token rotated?"], ["who": "Jonas Weber", "text": "Not yet."]]]
            chat["items"] = items
            tree["chat"] = chat
        }, now: Fixture.now)
        XCTAssertEqual(asked.sections[3].cards.first { $0.id == "chat:c4" }?.pieces[1],
                       .more(summary: "You asked: Is the token rotated? · They answered: Not yet.", detail: "You: Is the token rotated?\nJonas: Not yet."))
    }

    func testAColleaguesMessageCanBeAnsweredReactedToMadeATaskOfOrPutAway() {
        let colleagues = page.sections[3].cards
        XCTAssertEqual(colleagues[1].talk, Talk(id: "c4", reply: "Reply", placeholder: "Your reply to Jonas", note: "Goes to #platform as your own message.",
                                                sent: "With the test data nothing is really sent", task: nil, taskDone: "The task is created in the test data",
                                                first: "Jonas", hidden: "Hidden. It comes back if Jonas writes again"))
        XCTAssertEqual(colleagues[0].talk?.task, "Dark mode by tomorrow (how hard can it be)", "work no task covers can become a task, under the title the assistant suggests")
        XCTAssertEqual(Talk.reactions.count, 5)

        let later = blocks(Fixture.changed { tree in
            var chat = tree["chat"] as! [String: Any], items = chat["items"] as! [[String: Any]]
            let at = items.firstIndex { $0["id"] as? String == "c4" }!
            items[at]["reply"] = "Nobody. Promise."
            items[at]["reaction"] = "👀"
            items[at]["draft"] = "It happens to the best of us."
            items[at]["pr"] = "lantern/web#388"
            items[at]["prThread"] = "t1"
            chat["items"] = items
            tree["chat"] = chat
        }, now: Fixture.now)
        let talk = later.sections.flatMap(\.cards).first { $0.id == "chat:c4" }?.talk
        XCTAssertEqual(talk?.reply, "Reply again")
        XCTAssertEqual(talk?.reaction, "👀")
        let looking = blocks(Fixture.changed { tree in
            var chat = tree["chat"] as! [String: Any], items = chat["items"] as! [[String: Any]]
            let at = items.firstIndex { $0["id"] as? String == "c4" }!
            items[at]["reaction"] = "👀"
            items[at]["looking"] = true
            chat["items"] = items
            tree["chat"] = chat
        }, now: Fixture.now).sections.flatMap(\.cards).first { $0.id == "chat:c4" }?.pieces ?? []
        XCTAssertTrue(looking.contains(.muted("You're looking 👀")), "👀 says the owner is on it, quietly")
        XCTAssertFalse(looking.contains(.muted("You reacted 👀")))
        XCTAssertEqual(talk?.draft, "It happens to the best of us.")
        XCTAssertEqual(talk?.pull, .changes("lantern/web#388", thread: "t1"), "the pull request the message is about opens at the comment it belongs to")
    }

    func testAnAskToLookAtAPullRequestShowsItsLinkAndItsTicketTheOwnersOrNot() {
        func card(mine: Bool, pr: String = "") -> HomeCard? {
            blocks(Fixture.changed { tree in
                var chat = tree["chat"] as! [String: Any], items = chat["items"] as! [[String: Any]]
                let at = items.firstIndex { $0["id"] as? String == "c4" }!
                items[at]["prLink"] = "https://code.example.test/lantern/web/pull/392"
                items[at]["ticket"] = mine ? "LAN-204" : "LAN-240"
                items[at]["ticketLink"] = "https://tracker.example.test/browse/LAN-240"
                items[at]["ticketMine"] = mine
                items[at]["pr"] = pr
                chat["items"] = items
                tree["chat"] = chat
            }, now: Fixture.now).sections.flatMap(\.cards).first { $0.id == "chat:c4" }
        }
        let theirs = card(mine: false)
        XCTAssertEqual(theirs?.talk?.look, Look(name: "lantern/web#392", link: "https://code.example.test/lantern/web/pull/392",
                                                ticket: "LAN-240", ticketLink: "https://tracker.example.test/browse/LAN-240"))
        XCTAssertEqual(theirs?.talk?.look?.ticketLabel, "LAN-240", "someone else's ticket is shown as it is")
        XCTAssertNil(theirs?.leads, "and it leads to no task of the owner's")
        let mine = card(mine: true)
        XCTAssertEqual(mine?.talk?.look?.ticketLabel, "LAN-204, yours")
        XCTAssertEqual(mine?.leads?.to, .task("LAN-204"), "the owner's ticket opens as their task")
        let own = card(mine: true, pr: "lantern/web#388")
        XCTAssertEqual(own?.talk?.look?.link, "", "the owner's own pull request opens in the app, not on the code host")
        XCTAssertEqual(own?.talk?.pull, .changes("lantern/web#388", thread: nil))
    }

    func testSeveralCommentsOnOnePullRequestMakeOneCard() {
        let s = Fixture.changed { tree in
            var threads = tree["reviewerThreads"] as! [[String: Any]]
            let first = threads[0]
            for (id, who) in [("t8", "tomas-lind"), ("t9", "someone-new")] {
                var more = first
                more["id"] = id; more["person"] = who; more["text"] = "And another thing."
                threads.append(more)
            }
            tree["reviewerThreads"] = threads
            var derived = tree["derived"] as! [String: Any], home = derived["home"] as! [String: Any]
            home["replies"] = ["t1", "t8", "t9"]
            home["problems"] = ["lantern/web#388"] // the same pull request also fails its checks
            derived["home"] = home
            tree["derived"] = derived
        }
        let mine = blocks(s, now: Fixture.now).sections[1].cards
        XCTAssertEqual(mine.map(\.id), ["problem:lantern/web#388", "merge:lantern/api#405"], "a pull request with a problem takes its comments along")
        XCTAssertEqual(mine[0].pieces.last, .muted("3 comments from reviewers also wait for your reply."))

        let apart = Fixture.changed { tree in
            var derived = tree["derived"] as! [String: Any], home = derived["home"] as! [String: Any]
            var threads = tree["reviewerThreads"] as! [[String: Any]]
            for id in ["t7", "t8", "t9"] {
                var more = threads[0]
                more["id"] = id; more["person"] = "tomas-lind"; more["text"] = "Note \(id)."
                threads.append(more)
            }
            tree["reviewerThreads"] = threads
            home["replies"] = ["t1", "t7", "t8", "t9"]
            home["problems"] = [String]()
            derived["home"] = home
            tree["derived"] = derived
        }
        let card = blocks(apart, now: Fixture.now).sections[1].cards[0]
        XCTAssertEqual(card.facts, ["lantern/web #388", "4 comments from reviewers", "replies are drafted"])
        XCTAssertEqual(card.pieces.dropFirst(), [
            .said(who: "Priya Raman", text: "Why wait 250 ms before suggesting? On fast internet it feels like the form is rethinking its life."),
            .said(who: "Tomas Lind", text: "Note t7."),
            .muted("and 2 more comments"),
        ])
    }

    func testAMessageToSendHasItsTwoButtons() {
        let s = Fixture.changed { tree in
            tree["outgoingMessages"] = [["id": "m1", "task": "LAN-198", "person": "priya-raman", "channel": "chat", "text": "Done, have a look."]]
            var derived = tree["derived"] as! [String: Any], home = derived["home"] as! [String: Any]
            home["messages"] = ["m1"]
            derived["home"] = home
            tree["derived"] = derived
        }
        let card = blocks(s, now: Fixture.now).sections[0].cards.last
        XCTAssertEqual(card, HomeCard(id: "message:m1", source: .chat, what: "A message for Priya Raman", facts: ["to send in the chat", "LAN-198"],
                                      pieces: [.quote("Done, have a look.")],
                                      buttons: [CardButton(label: "Copy", does: .copy("Done, have a look.")),
                                                CardButton(label: "I sent it", primary: true, does: .send(Action(type: "message.sent", id: "m1")))],
                                      leads: Lead(label: "Open the task", to: .task("LAN-198"))))
    }

    func testNothingWaits() {
        let free = Fixture.changed { tree in
            var derived = tree["derived"] as! [String: Any]
            derived["home"] = [String: Any]()
            derived["live"] = ["state": "free", "count": 0]
            tree["derived"] = derived
        }
        let page = blocks(free, now: Fixture.now)
        XCTAssertEqual(page.sections, [])
        XCTAssertEqual(page.summary, "")
        XCTAssertEqual(page.nothing, "Nothing needs you right now. The assistant is free.")
        XCTAssertNil(page.live)

        let busy = Fixture.changed { tree in
            var derived = tree["derived"] as! [String: Any]
            derived["home"] = [String: Any]()
            tree["derived"] = derived
        }
        XCTAssertEqual(blocks(busy, now: Fixture.now).nothing, "Nothing needs you right now. The assistant is busy: Testing the guest form with emoji in every field.")
    }

    func testAFailedLookIntoTheChatIsSaid() {
        let s = Fixture.changed { tree in
            var chat = tree["chat"] as! [String: Any]
            chat["error"] = "the chat did not answer"
            tree["chat"] = chat
        }
        let page = blocks(s, now: Fixture.now)
        XCTAssertEqual(page.chatLook?.text, "The last look failed: the chat did not answer", "an older server sends only its error")
        XCTAssertEqual(page.chatLook?.wrong, true)
        XCTAssertEqual(page.chatLook?.why, "")
    }

    func testOnesOwnDataIsTheSameHomeOnceSomethingIsRead() {
        func own(_ caps: [[String: Any]], change: (inout [String: Any]) -> Void = { _ in }) -> HomePage {
            blocks(Fixture.changed { tree in
                tree["app"] = ["name": "Slackoff", "mode": "real"]
                tree["capabilities"] = caps
                change(&tree)
            }, now: Fixture.now)
        }
        let demo = blocks(Fixture.snapshot, now: Fixture.now)
        let reading = own([["id": "assistant", "state": "ready"], ["id": "pulls", "state": "ready"]])
        XCTAssertFalse(reading.first)
        XCTAssertEqual(reading.sections.map { $0.cards.map(\.id) }, demo.sections.map { $0.cards.map(\.id) }, "the same Home as the test data's, filled from what was read")
        XCTAssertEqual(reading.sections.map(\.title), demo.sections.map(\.title))
        XCTAssertEqual(reading.summary, demo.summary)
        XCTAssertNil(reading.act, "nothing needs the owner: no line")

        let first = own([["id": "assistant", "state": "ready"], ["id": "errors", "state": "later"]])
        XCTAssertTrue(first.first, "nothing is read yet")
        XCTAssertEqual(first.sections, [])
        XCTAssertEqual(first.act, ActLine(text: "Connect your code host or tracker", label: "Connect", hint: "Connect a code host or a tracker", at: "Code hosts"))

        let pick = own([["id": "pulls", "state": "optional", "link": "#/settings/scope?at=repos"]])
        XCTAssertEqual(pick.act, ActLine(text: "Pick the repos you work on", label: "Pick", hint: "Pick the repositories you work on", at: "What works"))

        let one = own([["id": "pulls", "state": "ready"], ["id": "tracker", "name": "Jira", "state": "needs"], ["id": "chat", "state": "needs", "waits": "assistant"]])
        XCTAssertEqual(one.act, ActLine(text: "1 thing needs you", label: "Fix", hint: "Fix: Jira", at: "What works"), "a part that waits for another is no step of its own")
        let agent = own([["id": "assistant", "name": "Questions", "state": "needs"]])
        XCTAssertEqual(agent.act?.at, "Agent")
        let ended = own([["id": "pulls", "state": "ready"], ["id": "tracker", "name": "Jira", "state": "needs"]]) { tree in
            tree["setup"] = ["engines": [["id": "codex", "name": "Codex"]]]
            tree["accesses"] = [["id": "codex", "name": "Codex", "status": "expired"], ["id": "github", "name": "GitHub", "status": "expired"]]
        }
        XCTAssertEqual(ended.act, ActLine(text: "2 things need you", label: "Fix", hint: "Fix in System", at: "What works"), "an agent's sign-in that ended is a step; a code host's is not")
    }

    func testAPullRequestNoTaskHoldsIsACard() {
        let id = "lantern/api#398"
        let s = Fixture.changed { tree in
            tree["app"] = ["name": "Slackoff", "mode": "real"]
            tree["capabilities"] = [["id": "pulls", "state": "ready"]]
            var derived = tree["derived"] as! [String: Any]
            var home = derived["home"] as! [String: Any]
            home["pulls"] = [id]
            derived["home"] = home
            tree["derived"] = derived
        }
        let page = blocks(s, now: Fixture.now)
        let p = s.pullRequests.first { $0.id == id }!
        let card = page.sections.flatMap(\.cards).first { $0.id == "pull:" + id }
        XCTAssertEqual(card, HomeCard(id: "pull:" + id, source: .codeHost(p.host), what: "Checks are failing", facts: [Names.pullRequest(p)],
                                      pieces: [.title(p.title)], leads: Lead(label: "Open the pull request", to: .changes(id)), out: p.link))
        XCTAssertNil(blocks(Fixture.snapshot, now: Fixture.now).sections.flatMap(\.cards).first { $0.id.hasPrefix("pull:") }, "none when the server lists none")
    }

    /// The fixture's chat changed in what a test needs.
    private func chat(own: Bool = false, _ change: @escaping (inout [String: Any], inout [[String: Any]]) -> Void) -> Snapshot {
        Fixture.changed { tree in
            if own {
                tree["app"] = ["name": "Slackoff", "mode": "real"]
                tree["capabilities"] = [["id": "chat", "state": "ready"]]
            }
            var chat = tree["chat"] as! [String: Any], items = chat["items"] as! [[String: Any]]
            change(&chat, &items)
            chat["items"] = items
            tree["chat"] = chat
        }
    }

    func testTheChatKeepsTheServersOrder() {
        let s = chat { _, items in items.reverse() }
        XCTAssertEqual(blocks(s, now: Fixture.now).sections[3].cards.map(\.id), ["chat:c4", "chat:c3"], "the messages come as the app ranked them, not as the lists name them")
        let one = chat { _, items in items.removeAll { $0["id"] as? String == "c4" } }
        XCTAssertEqual(blocks(one, now: Fixture.now).sections[3].cards.map(\.id), ["chat:c3"], "only what the lists name is shown")
    }

    func testAFailedReadIsSaidOnlyWhenTheNoteSaysIt() {
        let notSetUp = chat { chat, _ in
            chat["error"] = "Team chat: not connected"
            chat["note"] = ["text": "Team chat: not connected", "broken": false]
        }
        var page = blocks(notSetUp, now: Fixture.now)
        XCTAssertEqual(page.chatLook?.text, "Last checked 50 min ago", "a chat that is not set up is Settings' business")
        XCTAssertEqual(page.chatLook?.wrong, false)
        let broken = chat { chat, _ in
            chat["error"] = "Team chat: not read"
            chat["note"] = ["text": "Team chat: not read", "detail": "The chat did not answer in time.", "broken": true]
        }
        page = blocks(broken, now: Fixture.now)
        XCTAssertEqual(page.chatLook?.text, "Team chat: not read", "the server's line, as in the browser")
        XCTAssertEqual(page.chatLook?.wrong, true)
        XCTAssertEqual(page.chatLook?.why, "The chat did not answer in time.", "why, under Details as in the browser")
        XCTAssertEqual(blocks(notSetUp, now: Fixture.now).chatLook?.why, "")
        XCTAssertEqual(broken.chat.note?.detail, "The chat did not answer in time.")
        XCTAssertNil(chat { chat, _ in chat["error"] = "" }.chat.warning, "a failure the server keeps to itself while it tries again is not shown")
    }

    func testAPullRequestAndAMessageLeadToTheTaskOfTheirKey() {
        let id = "lantern/api#398"
        let s = Fixture.changed { tree in
            var pulls = tree["pullRequests"] as! [[String: Any]]
            let at = pulls.firstIndex { $0["id"] as? String == id }!
            pulls[at]["task"] = ""
            pulls[at]["key"] = "LAN-221"
            tree["pullRequests"] = pulls
            var derived = tree["derived"] as! [String: Any], home = derived["home"] as! [String: Any]
            home["pulls"] = [id]
            derived["home"] = home
            tree["derived"] = derived
            var chat = tree["chat"] as! [String: Any], items = chat["items"] as! [[String: Any]]
            let c3 = items.firstIndex { $0["id"] as? String == "c3" }!
            items[c3]["task"] = "LAN-232"
            let c4 = items.firstIndex { $0["id"] as? String == "c4" }!
            items[c4]["pr"] = "lantern/web#388"
            chat["items"] = items
            tree["chat"] = chat
        }
        XCTAssertEqual(s.pullRequests.first { $0.id == id }?.key, "LAN-221")
        let cards = blocks(s, now: Fixture.now).sections.flatMap(\.cards)
        let pull = cards.first { $0.id == "pull:" + id }
        XCTAssertEqual(pull?.key, Lead(label: "LAN-221", to: .task("LAN-221")), "the pull request leads to the task of its key")
        XCTAssertEqual(pull?.leads, Lead(label: "Open the pull request", to: .changes(id)), "and stays a way to itself")
        let asked = cards.first { $0.id == "chat:c3" }
        XCTAssertEqual(asked?.key, Lead(label: "LAN-232", to: .task("LAN-232")), "the message leads to its task")
        XCTAssertNil(asked?.talk?.task, "work a task covers is not made a task again")
        XCTAssertEqual(cards.first { $0.id == "chat:c4" }?.talk?.pull, .changes("lantern/web#388", thread: nil), "the message leads to its pull request")
        XCTAssertNil(cards.first { $0.id == "chat:c4" }?.key)
        XCTAssertNil(blocks(Fixture.snapshot, now: Fixture.now).sections.flatMap(\.cards).first { $0.key != nil }, "no key, no link")
    }

    func testOwnDataMessagesCanBePutAwayAnsweredReactedToOrMadeATask() throws {
        let own = blocks(chat(own: true) { _, _ in }, now: Fixture.now).sections.flatMap(\.cards)
        let asks = try XCTUnwrap(own.first { $0.id == "chat:c3" }?.talk)
        XCTAssertEqual(asks.task, "Dark mode by tomorrow (how hard can it be)")
        XCTAssertEqual([asks.canReply, asks.canReact], [true, true])
        XCTAssertEqual(asks.sent, "Your reply is sent")
        XCTAssertEqual(asks.taskDone, "The task is created")
        XCTAssertEqual(asks.taskNote, "A new task, with this message as its description.", "one's own task is not said to be in a tracker")
        XCTAssertEqual(asks.hidden, "Hidden. It comes back if Viktor writes again")
        let demo = try XCTUnwrap(page.sections[3].cards.first { $0.id == "chat:c3" }?.talk)
        XCTAssertEqual(demo.taskNote, "A new task in your tracker, with this message as its description.")

        let cannot = blocks(chat(own: true) { chat, _ in chat["cannot"] = ["reply", "react", "task"] }, now: Fixture.now).sections.flatMap(\.cards)
        let bare = try XCTUnwrap(cannot.first { $0.id == "chat:c3" }?.talk)
        XCTAssertNil(bare.task, "no tool makes the task: no button")
        XCTAssertEqual([bare.canReply, bare.canReact], [false, false], "no tool sends it: no button")
        XCTAssertEqual(bare.id, "c3", "the card can still be put away")
        let some = blocks(chat(own: true) { chat, _ in chat["cannot"] = ["react"] }, now: Fixture.now).sections.flatMap(\.cards)
        let half = try XCTUnwrap(some.first { $0.id == "chat:c3" }?.talk)
        XCTAssertEqual([half.canReply, half.canReact, half.task != nil], [true, false, true])
        XCTAssertTrue(half.canUnreact, "the connector's tools say nothing against Remove")
        // a connector that cannot take a reaction off: no Remove, and once one is on, no picker that would replace it
        let stuck = blocks(chat(own: true) { chat, _ in chat["cannot"] = ["unreact"] }, now: Fixture.now).sections.flatMap(\.cards)
        let fresh = try XCTUnwrap(stuck.first { $0.id == "chat:c3" }?.talk)
        XCTAssertEqual([fresh.canReact, fresh.canUnreact], [true, false])
        let on = blocks(chat(own: true) { chat, items in
            chat["cannot"] = ["unreact"]
            if let at = items.firstIndex(where: { $0["id"] as? String == "c3" }) { items[at]["reaction"] = "👀" }
        }, now: Fixture.now).sections.flatMap(\.cards)
        let kept = try XCTUnwrap(on.first { $0.id == "chat:c3" }?.talk)
        XCTAssertEqual([kept.canReact, kept.canUnreact], [false, false], "a reaction that cannot come off is not replaced")

        // what the buttons send, in the browser's words
        func sent(_ action: Action) throws -> [String: String] {
            try JSONSerialization.jsonObject(with: JSONEncoder().encode(action)) as! [String: String]
        }
        XCTAssertEqual(try sent(Action(type: "chat.hide", id: "c3")), ["type": "chat.hide", "id": "c3"])
        XCTAssertEqual(try sent(Action(type: "chat.unhide", id: "c3")), ["type": "chat.unhide", "id": "c3"])
        XCTAssertEqual(try sent(Action(type: "chat.reply", id: "c3", text: "On it")), ["type": "chat.reply", "id": "c3", "text": "On it"])
        XCTAssertEqual(try sent(Action(type: "chat.react", id: "c3", text: "👀")), ["type": "chat.react", "id": "c3", "text": "👀"])
        XCTAssertEqual(try sent(asks.choosing("👀")), ["type": "chat.react", "id": "c3", "text": "👀"])
        XCTAssertEqual([asks.face(), asks.face(sending: "👀")], ["React", "👀"], "the emoji on its way shows on the button")
        // the current reaction, pressed again, comes off; another takes its place
        var reacted = asks
        reacted.reaction = "👍"
        XCTAssertEqual(try sent(reacted.choosing("👍")), ["type": "chat.unreact", "id": "c3"])
        XCTAssertEqual(try sent(reacted.choosing("👀")), ["type": "chat.react", "id": "c3", "text": "👀"])
        XCTAssertEqual([reacted.face(), reacted.face(sending: "")], ["👍", "👍"])
        XCTAssertEqual(try sent(Action(type: "chat.task", id: "c3", text: "Dark mode")), ["type": "chat.task", "id": "c3", "text": "Dark mode"])
    }

    func testANewerServerDoesNotBreakTheApp() throws {
        let odd = #"{"fetchedAt": 7, "tasks": null, "people": "nobody", "derived": {"home": {"questions": ["gone"]}}, "somethingNew": [1, 2]}"#
        let s = try JSONDecoder().decode(Snapshot.self, from: Data(odd.utf8))
        XCTAssertEqual(blocks(s, now: Fixture.now).sections, [], "what the lists name and the facts do not hold is left out")
    }

    /// Every pull request and review request has its small way to the code host; a review whose id holds "/" and "#" still opens.
    func testEveryPullRequestHasItsWayToTheCodeHost() throws {
        let cards = HomePage(Fixture.snapshot, now: Fixture.now).sections.flatMap(\.cards)
        XCTAssertEqual(cards.first { $0.id == "review:rr2" }?.out, "https://code.example.test/lantern/web/pull/392")
        XCTAssertTrue(cards.filter { ["replies", "problem", "merge", "review"].contains($0.id.split(separator: ":").first ?? "") }.allSatisfy { !$0.out.isEmpty })
        XCTAssertEqual(ReviewPage(Fixture.snapshot, id: "rr2", changes: .loading, now: Fixture.now)?.hostLink?.link, "https://code.example.test/lantern/web/pull/392")
        let rows = PullsPage(Fixture.snapshot, now: Fixture.now).groups.flatMap(\.rows)
        XCTAssertEqual(rows.first { $0.id == "lantern/api@agent/LAN-204-saved-cards" }?.out, "", "a local branch has no address: no arrow")
        XCTAssertEqual(HomePage.secure("javascript:alert(1)"), "")

        XCTAssertEqual(ProjectPage.place("#/review/" + "acme/web#392".addingPercentEncoding(withAllowedCharacters: .alphanumerics)!), .review("acme/web#392"))
    }
}

/// A reviewer asked for changes: Home says what, short, and the pull request's page has all of it, as plain text. The review is made up.
final class ChangesAskedTests: XCTestCase {
    private let id = "lantern/api#398"
    private lazy var at = ISO8601DateFormatter().string(from: Fixture.now.addingTimeInterval(-3 * 3600))
    private func said(_ who: String, _ text: String) -> [String: Any] { ["person": who, "text": text, "time": at, "link": "https://example.com/c/" + who] }
    private lazy var s = Fixture.changed { [self] tree in
        let asked: [String: Any] = [
            "person": "sam-okoro", "time": at, "summary": "Two things before it goes in.\nSee below.", "link": "https://example.com/review/1",
            "threads": [
                ["id": "t1", "file": "src/cart.go", "line": 11, "code": "+\ttotal := 0\n+\tfor _, x := range items {", "link": "https://example.com/t1",
                 "comments": [said("sam-okoro", "Why start from zero here?"), said("ada", "The old total\nwas wrong.")]],
                ["id": "t2", "file": "src/cart.go", "comments": [said("sam-okoro", "<b>Name</b> this better")]],
                ["id": "t3", "file": "README.md", "line": 2, "comments": [said("sam-okoro", "A test, please")]],
                ["id": "t4", "file": "empty.go", "comments": [[String: Any]]()],
            ],
        ]
        tree["pullRequests"] = (tree["pullRequests"] as! [[String: Any]]).map { p in
            guard p["id"] as? String == id else { return p }
            var p = p
            p["changesAsked"] = asked
            p["state"] = "changes"
            p["task"] = ""
            return p
        }
        var d = tree["derived"] as! [String: Any], home = d["home"] as! [String: Any], prs = d["prs"] as! [String: Any], v = prs[id] as! [String: Any]
        home["pulls"] = [id]
        v["text"] = "sam-okoro asked for changes"
        prs[id] = v
        d["home"] = home
        d["prs"] = prs
        tree["derived"] = d
    }

    func testHomeQuotesTheReviewAndTheFirstTwoConversations() {
        let card = HomePage(s, now: Fixture.now).sections.flatMap(\.cards).first { $0.id == "pull:" + id }!
        XCTAssertEqual(card.what, "sam-okoro asked for changes")
        XCTAssertTrue(card.facts.contains("3 hours ago"), "\(card.facts)")
        XCTAssertEqual(Array(card.pieces.dropFirst()), [
            .quote("Two things before it goes in. See below."),
            .said(who: "src/cart.go:11", text: "Why start from zero here?"),
            .said(who: "src/cart.go", text: "<b>Name</b> this better"),
            .muted("1 more"),
        ])
    }

    func testThePageHasEveryConversationWithItsCodeAndItsWayToTheCodeHost() {
        let a = ChangesPage(s, id: id, changes: nil, now: Fixture.now)!.asked!
        XCTAssertEqual(a.person, "sam-okoro")
        XCTAssertEqual(a.time, "3 hours ago")
        XCTAssertEqual(a.summary, "Two things before it goes in.\nSee below.")
        XCTAssertEqual(a.link?.link, "https://example.com/review/1")
        XCTAssertEqual(a.threads.count, 3, "a conversation nobody spoke in is none")
        XCTAssertEqual(a.threads[0].place, "src/cart.go:11")
        XCTAssertEqual(a.threads[0].code, "+\ttotal := 0\n+\tfor _, x := range items {")
        XCTAssertEqual(a.threads[0].comments, [AskedComment(person: "sam-okoro", time: "3 hours ago", text: "Why start from zero here?"),
                                               AskedComment(person: "ada", time: "3 hours ago", text: "The old total\nwas wrong.")])
        XCTAssertEqual(a.threads[0].link?.link, "https://example.com/t1")
        XCTAssertNil(a.threads[1].link, "no way where the code host gave none")
    }

    func testNothingIsAskedWithoutARequestForChanges() {
        XCTAssertNil(ChangesPage(Fixture.snapshot, id: id, changes: nil, now: Fixture.now)!.asked)
    }
}

/// A reviewer's open comments stand in the code at their lines, each with what was said before it; above the code a quiet
/// list names each with who wrote it and says it waits for the owner's reply, in the order of the code, and the file tree gets a count for each path. The comments are made up.
final class ThreadsInlineTests: XCTestCase {
    private let id = "lantern/api#398"
    private lazy var at = ISO8601DateFormatter().string(from: Fixture.now.addingTimeInterval(-2 * 3600))
    private func thread(_ tid: String, _ file: String, _ line: Int, _ text: String, earlier: [[String: Any]] = []) -> [String: Any] {
        ["id": tid, "pr": id, "person": "sam-okoro", "text": text, "file": file, "line": line, "status": "open", "time": at,
         "link": "https://example.com/c/" + tid, "earlier": earlier]
    }
    private lazy var s = Fixture.changed { [self] tree in
        tree["reviewerThreads"] = [
            thread("t-b", "src/tax.go", 3, "And here?"),
            thread("t-a2", "src/cart.go", 12, "Still zero?", earlier: [["person": "sam-okoro", "text": "Why start from zero?", "time": at],
                                                                      ["person": "ada", "text": " The old total was wrong. ", "time": at]]),
            thread("t-a1", "src/cart.go", 11, "Name this better"),
            thread("t-old", "src/gone.go", 0, "This went away"),
        ]
    }
    private let files = try! JSONDecoder().decode([DiffFile].self, from: Data("""
        [{"name":"src/cart.go","added":2,"removed":0,"lines":[{"kind":"add","new":11,"text":"x"},{"kind":"add","new":12,"text":"y"}]},
         {"name":"src/tax.go","added":1,"removed":0,"lines":[{"kind":"add","new":3,"text":"z"}]}]
        """.utf8))
    private lazy var page = ChangesPage(s, id: id, changes: .files(files), now: Fixture.now)!

    func testAboveTheCodeEachIsNamedWithWhoWroteItInTheOrderOfTheCode() {
        XCTAssertEqual(page.commentsLine, "4 open comments · waiting for your reply")
        // lost once, when the list above the code became a bare count
        XCTAssertEqual(page.openThreads.map(\.text), ["sam-okoro: Name this better", "sam-okoro: Still zero?", "sam-okoro: And here?", "sam-okoro: This went away"])
        XCTAssertEqual(page.openThreads.map(\.id), ["t-a1", "t-a2", "t-b", "t-old"])
        XCTAssertEqual(page.openThreads.map(\.placed), [true, true, true, false])
        XCTAssertEqual(page.openThreads.last?.link?.link, "https://example.com/c/t-old")
    }

    func testEachCommentStandsUnderItsLineWithWhatWasSaidBefore() {
        let a2 = page.threads.first { $0.id == "t-a2" }!
        XCTAssertEqual(a2.line, 12)
        XCTAssertEqual(a2.earlier, [AskedComment(person: "sam-okoro", time: "2 hours ago", text: "Why start from zero?"),
                                    AskedComment(person: "ada", time: "2 hours ago", text: "The old total was wrong.")])
        XCTAssertEqual(page.threads.first { $0.id == "t-a1" }?.earlier, [])
    }

    func testTheFileTreeGetsACountForAFileAndAFolder() {
        XCTAssertEqual(page.commentCounts, ["src/cart.go": 2, "src/tax.go": 1, "src/gone.go": 1])
        XCTAssertEqual(page.commentsIn("src/cart.go"), 2)
        XCTAssertEqual(page.commentsIn("src"), 4)
        XCTAssertEqual(page.commentsIn("src/"), 4)
        XCTAssertEqual(page.commentsIn("lib"), 0)
    }
}

/// A bot's approval or ask for changes is no person's review: the page shows
/// it apart and quietly, never as "Approved". The bots are made up.
final class BotReviewsTests: XCTestCase {
    private let id = "lantern/api#398"
    private func with(_ bots: [[String: Any]]) -> Snapshot {
        Fixture.changed { [id] tree in
            tree["pullRequests"] = (tree["pullRequests"] as! [[String: Any]]).map { p in
                guard p["id"] as? String == id else { return p }
                var p = p
                p["bots"] = bots
                p["state"] = "published"
                return p
            }
        }
    }

    func testABotsApprovalAndAskForChangesStandApartQuietly() throws {
        let s = with([["person": "review-bot[bot]", "verdict": "approved"], ["person": "lint-bot[bot]", "verdict": "changes"], ["person": "note-bot[bot]", "verdict": "commented"]])
        let page = try XCTUnwrap(ChangesPage(s, id: id, changes: nil, now: Fixture.now))
        XCTAssertEqual(page.bots, "Bots: review-bot[bot] approved, lint-bot[bot] asked for changes · not a person's review")
        XCTAssertFalse(page.reviewers.contains("bot"))
        XCTAssertEqual(page.badge, "Open")
    }

    func testNoBotOrOnlyABotsCommentSaysNothing() throws {
        XCTAssertEqual(try XCTUnwrap(ChangesPage(with([]), id: id, changes: nil, now: Fixture.now)).bots, "")
        XCTAssertEqual(try XCTUnwrap(ChangesPage(with([["person": "note-bot[bot]", "verdict": "commented"]]), id: id, changes: nil, now: Fixture.now)).bots, "")
    }
}
