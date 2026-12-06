// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The projects and one project's page say what the browser client says for
// the same snapshot.

import XCTest
@testable import Slackoff

final class ProjectsPageTests: XCTestCase {
    private let utc = TimeZone(identifier: "UTC")!

    private func project(_ id: String, in snapshot: Snapshot = Fixture.snapshot) -> ProjectPage? {
        ProjectPage(snapshot, id: id, now: Fixture.now, zone: utc)
    }

    func testTheStarredProjectsSayHowFarTheyAre() {
        let page = ProjectsPage(Fixture.snapshot, now: Fixture.now, zone: utc)
        XCTAssertEqual(page.title, "My projects")
        XCTAssertTrue(page.others, "the way to the other projects is offered")
        XCTAssertNil(page.nothing)
        XCTAssertEqual(page.cards.map(\.id), ["checkout", "search"])
        let first = page.cards[0]
        XCTAssertEqual(first.name, "Checkout rewrite, take 3")
        XCTAssertEqual(first.focus, "Saved cards and guest checkout, by a date the CEO announced on stage")
        XCTAssertEqual(first.waiting, "4 waiting for you")
        XCTAssertTrue(first.waits)
        XCTAssertEqual(first.parts, [0, 5, 3, 1])
        XCTAssertEqual(first.progress, "0 done · 5 in review · 3 in progress · 1 not started")
        XCTAssertEqual(first.meeting, "Sync that could be an e-mail · 5 Dec")
        XCTAssertEqual(page.cards[1].waiting, "1 waiting for you")
        XCTAssertEqual(page.cards[1].parts, [1, 0, 3, 0])
    }

    func testWithNothingStarredEveryProjectIsShown() {
        let plain = Fixture.changed { tree in
            var settings = tree["settings"] as! [String: Any]
            settings["favourites"] = [String]()
            tree["settings"] = settings
        }
        let page = ProjectsPage(plain, now: Fixture.now, zone: utc)
        XCTAssertEqual(page.title, "Projects")
        XCTAssertFalse(page.others)
        XCTAssertEqual(page.cards.map(\.id), ["checkout", "search", "other"])
        XCTAssertEqual(page.cards[2].waiting, "Nothing waits for you")
        XCTAssertFalse(page.cards[2].waits)
        XCTAssertEqual(page.cards[2].meeting, "")

        let none = Fixture.changed { $0["projects"] = [[String: Any]]() }
        XCTAssertEqual(ProjectsPage(none, now: Fixture.now).nothing, "No projects yet.")
    }

    func testAllProjectsAreListedInShortWithTheirStars() {
        let page = ProjectsPage(Fixture.snapshot, all: true, now: Fixture.now, zone: utc)
        XCTAssertEqual(page.title, "All projects")
        XCTAssertFalse(page.others)
        XCTAssertEqual(page.cards.map(\.waiting), ["9 tasks · 4 waiting for you", "4 tasks · 1 waiting for you", "1 tasks · 0 waiting for you"])
        XCTAssertEqual(page.cards.map(\.starred), [true, true, false])
        XCTAssertEqual(page.cards[2].star, Action(type: "settings.update", settings: Action.Change(favourites: ["checkout", "search", "other"])))
        XCTAssertEqual(page.cards[0].star, Action(type: "settings.update", settings: Action.Change(favourites: ["search"])), "a second press takes the star off")
    }

    func testOnlyTheFavouritesTravelWhenAStarIsPressed() throws {
        let sent = try JSONSerialization.jsonObject(with: JSONEncoder().encode(Fixture.snapshot.starring("other"))) as! [String: Any]
        XCTAssertEqual(sent["type"] as? String, "settings.update")
        XCTAssertEqual(sent["settings"] as? [String: [String]], ["favourites": ["checkout", "search", "other"]])
        XCTAssertEqual(sent.count, 2)
    }

    func testAProjectsHeadSaysWhatItIsAboutAndWhenItIsDue() throws {
        let page = try XCTUnwrap(project("checkout"))
        XCTAssertEqual(page.name, "Checkout rewrite, take 3")
        XCTAssertTrue(page.starred)
        XCTAssertEqual(page.focus, "Saved cards and guest checkout, by a date the CEO announced on stage")
        XCTAssertEqual(page.deadline, ProjectPage.Deadline(date: "16 Dec", what: "Feature freeze. A real one this time, they say", left: "in 11 days", soon: true))
        XCTAssertEqual(page.facts, ["Sync that could be an e-mail · 5 Dec", "2 knowledge notes"])
        XCTAssertEqual(page.add, Action(type: "task.add", scope: "checkout"))
        XCTAssertEqual(project("search")?.deadline?.soon, false, "twenty days away is not soon")
        XCTAssertNil(project("gone"), "a project that is not there has no page")
    }

    func testTheBoardShowsTheTasksByStage() throws {
        let page = try XCTUnwrap(project("checkout"))
        XCTAssertEqual(page.board.map(\.name), ["Not started", "Assistant works", "Your review", "Colleagues' review", "Merge", "Release"])
        XCTAssertEqual(page.board.map { $0.cards.map(\.key) }, [["LAN-232", "LAN-215"], ["LAN-211"], ["LAN-204"], ["LAN-198", "LAN-176", "LAN-228"], ["LAN-187"], ["LAN-169"]])
        XCTAssertEqual(page.board[0].cards[1], ProjectPage.BoardCard(key: "LAN-215", title: "Promo codes (marketing wants it yesterday)", age: "2 days ago"))
        XCTAssertEqual(page.board[0].cards[0].mark, "●")
        XCTAssertEqual(page.board[0].cards[0].says, "Your turn: Read the plan: build it, or say what to change")
        let failing = page.board[3].cards[1]
        XCTAssertEqual(failing.mark, "▲")
        XCTAssertTrue(failing.wrong)
        XCTAssertEqual(failing.says, "Checks are failing on “Order confirmation, sent only once”")
        XCTAssertNil(page.noTasks)

        let search = try XCTUnwrap(project("search"))
        XCTAssertEqual(search.board.map(\.name), ["Not started", "Assistant works", "Your review"], "a stage with no task is left out, and so is what is done")
        XCTAssertFalse(search.board.flatMap(\.cards).contains { $0.key == "LAN-150" })
    }

    func testTheListShowsTheTasksByWhoseTurnItIs() throws {
        let page = try XCTUnwrap(project("checkout"))
        XCTAssertEqual(page.list.map(\.turn.word), ["Your turn", "Problem", "Assistant", "Colleagues", "Idle", "Not started"])
        XCTAssertEqual(page.list.map { $0.rows.map(\.key) }, [["LAN-232", "LAN-204", "LAN-198", "LAN-187"], ["LAN-176"], ["LAN-211"], ["LAN-228"], ["LAN-169"], ["LAN-215"]])
        XCTAssertEqual(page.list[3].rows[0], ProjectPage.Row(key: "LAN-228", title: "Receipts as PDF, because accounting prints them", stage: "Colleagues' review", text: "Waiting for Jonas Weber · 2 days"))
        XCTAssertEqual(page.list[2].rows[0].text, "Testing the guest form with emoji in every field · 14 min")
        XCTAssertEqual(page.list[5].rows[0].stage, "", "a task that was not started stands at no stage")
    }

    func testTasksComeNewestFirstWhateverOrderTheOwnerOnceGave() throws {
        let ordered = Fixture.changed { tree in
            var settings = tree["settings"] as! [String: Any]
            settings["taskOrder"] = ["LAN-169", "LAN-187", "LAN-204"]
            tree["settings"] = settings
        }
        let page = try XCTUnwrap(project("checkout", in: ordered))
        XCTAssertEqual(page.list[0].rows.map(\.key), ["LAN-232", "LAN-204", "LAN-198", "LAN-187"])
        XCTAssertEqual(page.board[3].cards.map(\.key), ["LAN-198", "LAN-176", "LAN-228"], "the same moment falls back to the key")

        let fresh = Fixture.changed { tree in
            var derived = tree["derived"] as! [String: Any], tasks = derived["tasks"] as! [String: Any]
            var a = tasks["LAN-187"] as! [String: Any], b = tasks["LAN-232"] as! [String: Any]
            a["latest"] = "2026-12-04T18:50:00Z"
            b.removeValue(forKey: "latest")
            tasks["LAN-187"] = a; tasks["LAN-232"] = b; derived["tasks"] = tasks; tree["derived"] = derived
        }
        let again = try XCTUnwrap(project("checkout", in: fresh))
        XCTAssertEqual(again.list[0].rows.map(\.key), ["LAN-187", "LAN-204", "LAN-198", "LAN-232"], "a new turn brings a task up; one with no time goes last")
        XCTAssertEqual(again.board[0].cards.first { $0.key == "LAN-232" }?.age, "")
    }

    func testEachTaskSaysQuietlyWhenItLastMoved() throws {
        let page = try XCTUnwrap(project("checkout"))
        XCTAssertEqual(page.board[0].cards[0].age, "1 hour ago")
        XCTAssertEqual(page.list[3].rows[0].age, "", "a row that already says how long it waits says no more")
    }

    func testWhoTheOwnerWaitsForCanBeReminded() throws {
        let page = try XCTUnwrap(project("checkout"))
        let about = "a release date for the currency switcher; “soon” does not count"
        XCTAssertEqual(page.waiting, [WaitRow(
            who: "jonas-weber", name: "Jonas Weber", about: about, meta: "LAN-169 · 2 days · asked", button: "Remind", to: .task("LAN-169"),
            start: "Hi Jonas, a reminder: \(about). Is there any news?", placeholder: "Your reminder to Jonas", note: "Goes to Jonas as your own message.",
            action: Action(type: "remind", id: "jonas-weber", scope: "checkout", about: about), done: "With the test data nothing is really sent")])
        XCTAssertEqual(page.decisions, ["Guests give the e-mail first, the address second, their life story never · Sync that could be an e-mail",
                                        "Saved cards show the last four digits only. Legal asked twice. · Design review"])
        XCTAssertEqual(project("search")?.waiting, [])

        let reminded = Fixture.changed { tree in
            tree["app"] = ["name": "Slackoff", "mode": "real"]
            var waiting = tree["waitingAnswers"] as! [[String: Any]]
            waiting[0]["reminded"] = "2026-12-04T15:57:50Z"
            waiting[0]["task"] = ""
            waiting[0]["sent"] = false
            tree["waitingAnswers"] = waiting
        }
        let row = try XCTUnwrap(project("checkout", in: reminded)?.waiting.first)
        XCTAssertEqual(row.meta, "reminded 3 hours ago")
        XCTAssertEqual(row.button, "Remind again")
        XCTAssertNil(row.to)
        XCTAssertEqual(row.done, "The reminder is sent")
    }

    func testTheOverviewIsWhatTheAssistantWrote() throws {
        let page = try XCTUnwrap(project("checkout"))
        XCTAssertTrue(page.hasOverview)
        let o = try XCTUnwrap(page.overview)
        XCTAssertEqual(o.about, "A new checkout: fewer steps, saved cards, buying without an account. The old one has been “temporary” since 2019.")
        XCTAssertEqual(o.ownerPart, "You own the payment API and the checkout forms. Also the blame.")
        XCTAssertEqual(o.blockers.map(\.name), ["Jonas Weber"])
        XCTAssertEqual(o.blockers[0].about, "A release date for the currency switcher (“soon” is not a date)")
        XCTAssertEqual(o.blockers[0].meta, "since 2 Dec")
        XCTAssertEqual(o.blockers[0].action, Action(type: "remind", id: "Jonas Weber", scope: "checkout", about: "A release date for the currency switcher (“soon” is not a date)"))
        XCTAssertEqual(o.needs, [
            ProjectPage.Need(text: "Merge the one-cent fix before accounting calls again", who: "Mira Okafor is waiting", to: .task("LAN-187")),
            ProjectPage.Need(text: "Answer Priya before she asks again in the public channel", who: "Priya Raman is waiting", to: .task("LAN-198")),
        ])
        XCTAssertEqual(o.areas.map(\.name), ["Payments", "Forms"])
        XCTAssertEqual(o.areas[0].parts[0], ProjectPage.Part(name: "Saved cards", text: "Pay without hunting for the wallet · in review"))
        XCTAssertEqual(o.decisions, ["Guests give the e-mail first — The receipt arrives even if the buyer runs away · Sync that could be an e-mail"])
        XCTAssertEqual(o.written, "Written 5 hours ago")
    }

    func testDocumentsAreOneListWithKindTaskAndDateNewestFirst() throws {
        let docs = try XCTUnwrap(project("checkout")).documents
        XCTAssertEqual(docs[0], ProjectPage.DocRow(id: "doc:https://docs.example.test/s/checkout-funnel", title: "Checkout funnel numbers", note: "Drive · 3 Dec",
                                                   link: "https://docs.example.test/s/checkout-funnel"))
        XCTAssertEqual(docs[1].note, "File · LAN-204 · 3 Dec")
        let note = try XCTUnwrap(docs.first { $0.title == "Guest checkout rules" })
        XCTAssertEqual(note.note, "Note · 1 Dec")
        XCTAssertEqual(note.to, .note(project: "checkout", note: "guest-checkout-rules"))
        XCTAssertNil(note.link, "a note opens in the app")
        XCTAssertEqual(docs.first { $0.title == "address-errors.csv" }?.note, "Attachment · LAN-198 · 30 Nov")
        XCTAssertEqual(docs.last?.title, "Checkout: what is in scope, and what marketing thinks is", "undated last")
        XCTAssertEqual(docs.last?.note, "Link")

        let changed = Fixture.changed { tree in
            var projects = tree["projects"] as! [[String: Any]]
            projects[0]["documents"] = [["kind": "file", "name": "Not a secure address", "link": "http://code.example.test/a"]]
            projects[0]["notes"] = [["id": "n1", "title": "Being written", "writing": true]]
            tree["projects"] = projects
        }
        let two = try XCTUnwrap(project("checkout", in: changed)).documents
        XCTAssertNil(two[0].link, "only a secure address is ever opened")
        XCTAssertEqual(two[1], ProjectPage.DocRow(id: "note:n1", title: "Being written", note: "the assistant is writing it…", writing: true))
    }

    func testAProjectWithoutAnOverviewSaysSo() throws {
        let other = try XCTUnwrap(project("other"))
        XCTAssertTrue(other.hasOverview, "with the test data the overview can always be asked for")
        XCTAssertNil(other.overview)
        XCTAssertEqual(other.noOverview, "No overview yet. With your agents connected, one can be written from this project's tasks.")
        XCTAssertNil(other.deadline)
        XCTAssertEqual(other.facts, [])
        XCTAssertEqual(other.board.map(\.name), ["Not started"])
        XCTAssertEqual(other.documents, [])

        let own = Fixture.changed { $0["app"] = ["name": "Slackoff", "mode": "real"] }
        XCTAssertEqual(project("other", in: own)?.hasOverview, false, "one's own project has no overview until something writes it")
        XCTAssertEqual(project("checkout", in: own)?.hasOverview, true)
        XCTAssertNotNil(project("other", in: own)?.writeDocument, "a document can be asked for with one's own data too")

        let empty = Fixture.changed { $0["tasks"] = [[String: Any]]() }
        XCTAssertEqual(project("other", in: empty)?.noTasks, "No tasks yet. Write the first one: say what should be done, in your own words.")
    }

    func testAnAddressOfTheBrowserClientNamesAPageOfTheApp() {
        XCTAssertEqual(ProjectPage.place("#/task/LAN-187"), .task("LAN-187"))
        XCTAssertEqual(ProjectPage.place("#/task/LAN-204/chat"), .chat(task: "LAN-204"))
        XCTAssertEqual(ProjectPage.place("#/review/rr2"), .review("rr2"))
        XCTAssertEqual(ProjectPage.place("#/changes/lantern%2Fweb%23388"), .changes("lantern/web#388"))
        XCTAssertEqual(ProjectPage.place("#/project/search"), .project("search"))
        XCTAssertNil(ProjectPage.place("#/errors"))
        XCTAssertNil(ProjectPage.place("https://example.test/#/task/LAN-1"))
    }

    func testANoteIsCutIntoWhatAPageShows() {
        XCTAssertEqual(Fixture.note.title, "Guest checkout rules")
        XCTAssertEqual(MarkdownBlock.parse(Fixture.note.markdown), [
            .heading(level: 1, text: "Guest checkout rules"),
            .item(mark: "1.", text: "The e-mail comes first."),
            .item(mark: "2.", text: "An address is asked only for physical goods. A PDF needs no doorstep."),
            .item(mark: "3.", text: "No account is created without an explicit choice. We are a shop, not a cult."),
        ])
        let text = "## Why\nOne line\nand the next.\n\n- first\n* second\n\n```\nlet a = 1\n\n# not a heading\n```\n#hashtag stays\n2019. A year, not a list"
        XCTAssertEqual(MarkdownBlock.parse(text), [
            .heading(level: 2, text: "Why"),
            .text("One line and the next."),
            .item(mark: "•", text: "first"),
            .item(mark: "•", text: "second"),
            .code("let a = 1\n\n# not a heading"),
            .text("#hashtag stays 2019. A year, not a list"),
        ])
    }

    func testWhereAProjectWasFoundIsSaidQuietlyAsTheBrowserClientSaysIt() throws {
        let s = Fixture.changed { tree in
            var settings = tree["settings"] as! [String: Any]
            settings["favourites"] = [String]()
            tree["settings"] = settings
            tree["projects"] = (tree["projects"] as! [[String: Any]]).map { p in
                guard p["id"] as? String == "search" else { return p }
                var q = p
                q["from"] = ["tracker", "document"]
                q["known"] = ["name": "Search", "goal": "Find what people mean", "file": "notes/search.md"]
                return q
            } + [["id": "garden", "name": "Garden", "focus": "Grow beans by June.", "from": ["document"],
                  "known": ["name": "Garden", "goal": "Grow beans by June.", "file": "notes/garden.md", "tickets": ["LAN-187", "OLD-9"], "people": ["Nell Hart"]]]]
        }
        let garden = try XCTUnwrap(s.projects.first { $0.id == "garden" })
        XCTAssertEqual(garden.from, ["document"])
        XCTAssertEqual(garden.known, Project.Known(name: "Garden", goal: "Grow beans by June.", file: "notes/garden.md", tickets: ["LAN-187", "OLD-9"], people: ["Nell Hart"]))
        XCTAssertTrue(ProjectsPage(s, now: Fixture.now, zone: utc).cards.map(\.id).contains("garden"), "a project of the owner's documents is a card, not a quiet one")

        let g = try XCTUnwrap(project("garden", in: s)?.source)
        XCTAssertEqual(g.from, "From a document: notes/garden.md")
        XCTAssertEqual(g.goal, "", "the goal the page says already is not said twice")
        XCTAssertEqual(g.people, "People: Nell Hart")
        XCTAssertEqual(g.tickets, [ProjectPage.Ticket(key: "LAN-187", to: .task("LAN-187")), ProjectPage.Ticket(key: "OLD-9")])
        let both = try XCTUnwrap(project("search", in: s)?.source)
        XCTAssertEqual(both.from, "From the tracker · a document: notes/search.md")
        XCTAssertEqual(both.goal, "Find what people mean")
        XCTAssertEqual(project("checkout")?.source?.from, "From the tracker")
        XCTAssertNil(project("other")?.source, "a project nothing says of says nothing")
    }

    func testAQuietProjectWaitsBehindAFoldAndAHiddenOneCanBeShownAgain() {
        let s = Fixture.changed { tree in
            var settings = tree["settings"] as! [String: Any]
            settings["favourites"] = [String]()
            tree["settings"] = settings
            tree["projects"] = (tree["projects"] as! [[String: Any]]) + [["id": "docs", "name": "docs"]]
            tree["hiddenProjects"] = [["id": "design-tokens", "name": "Design tokens"]]
        }
        let page = ProjectsPage(s, now: Fixture.now, zone: utc)
        XCTAssertEqual(page.cards.map(\.id), ["checkout", "search", "other"])
        XCTAssertEqual(page.quiet.map(\.id), ["docs"])
        XCTAssertEqual(page.quietFold, "+1 quiet")
        XCTAssertEqual(page.hiddenFold, "Hidden (1)")
        XCTAssertEqual(page.hidden.first?.show, Action(type: "pick.set", id: "design-tokens", mode: "other", scope: "shown"))
        let all = ProjectsPage(s, all: true, now: Fixture.now, zone: utc)
        XCTAssertTrue(all.cards.map(\.id).contains("docs"), "the full list has every project, the quiet too")
        XCTAssertTrue(all.quiet.isEmpty && all.hidden.isEmpty)
    }

    func testTheOverviewIsWrittenOnAskingAndAProjectCanBeHidden() throws {
        let mine = Fixture.changed { $0["app"] = ["name": "Slackoff", "mode": "real"] }
        let own = try XCTUnwrap(project("other", in: mine))
        XCTAssertEqual(own.overviewButton, ProjectPage.writeOverviewLabel)
        XCTAssertFalse(own.overviewWriting)
        XCTAssertEqual(own.writeOverview(), Action(type: "project.overview", scope: "other"))
        var picker = Picker()
        picker.model = "opus"
        XCTAssertEqual(own.writeOverview(picker).model, "opus", "the model picked travels")
        XCTAssertEqual(own.hide, Action(type: "pick.set", id: "other", mode: "hidden", scope: "shown"))
        XCTAssertEqual(ProjectPage.hideLabel, "Hide project", "it sits among the project's own actions, so it says what it hides")
        XCTAssertEqual(project("checkout", in: mine)?.overviewButton, ProjectPage.refresh)

        let writing = Fixture.changed { tree in
            tree["app"] = ["name": "Slackoff", "mode": "real"]
            tree["projects"] = (tree["projects"] as! [[String: Any]]).map { p in
                var p = p
                if p["id"] as? String == "other" { p["briefWriting"] = true; p["briefError"] = "it broke" }
                return p
            }
        }
        let page = try XCTUnwrap(project("other", in: writing))
        XCTAssertTrue(page.hasOverview, "the overview tab shows while it is written")
        XCTAssertTrue(page.overviewWriting)
        XCTAssertEqual(page.overviewButton, "", "no button while it is written")
        XCTAssertEqual(page.noOverview, "")
        XCTAssertEqual(page.overviewError, "it broke")
    }

    private func withNote(_ own: [String: Any]) -> Snapshot {
        Fixture.changed { tree in
            var projects = tree["projects"] as! [[String: Any]]
            for i in projects.indices where projects[i]["id"] as? String == "checkout" { projects[i]["own"] = own }
            tree["projects"] = projects
            var tasks = tree["tasks"] as! [[String: Any]]
            tasks[0]["knowledgeNotes"] = ["notes/projects/shop.md"]
            tree["tasks"] = tasks
            var reviews = tree["reviewRequests"] as! [[String: Any]]
            reviews[0]["knowledgeNotes"] = ["notes/tickets/cards.md"]
            tree["reviewRequests"] = reviews
        }
    }

    func testAProjectShowsItsOwnNoteAndTheOwnerChoosesAmongSeveral() {
        XCTAssertNil(project("checkout")?.ownNote, "no note, no line")

        let found = withNote(["path": "notes/projects/shop.md", "text": "# Shop\nThe shop's note."])
        let line = project("checkout", in: found)!.ownNote!
        XCTAssertEqual(line.label, "Note: projects/shop.md")
        XCTAssertEqual(line.text, "# Shop\nThe shop's note.")
        XCTAssertTrue(line.choices.isEmpty, "one match asks nothing")
        XCTAssertNil(line.free)

        let asking = project("checkout", in: withNote(["choices": ["notes/projects/shop.md", "notes/shop.md"]]))!.ownNote!
        XCTAssertEqual(asking.label, "")
        XCTAssertEqual(asking.ask, "Which note is this project's?")
        XCTAssertEqual(asking.choices.map(\.label), ["notes/projects/shop.md", "notes/shop.md"])
        XCTAssertEqual(asking.choices[1].action, Action(type: "project.note", text: "notes/shop.md", scope: "checkout"))
        XCTAssertFalse(asking.choices.contains { $0.on })

        let kept = project("checkout", in: withNote(["path": "notes/shop.md", "text": "x", "chosen": true,
                                                     "choices": ["notes/projects/shop.md", "notes/shop.md"]]))!.ownNote!
        XCTAssertEqual(kept.label, "Note: notes/shop.md")
        XCTAssertEqual(kept.choices.map(\.on), [false, true])
        XCTAssertEqual(kept.free?.label, ProjectPage.OwnNoteLine.letAppFind)
        XCTAssertEqual(kept.free?.action, Action(type: "project.note", text: "", scope: "checkout"))

        XCTAssertEqual(found.tasks[0].knowledgeNotes, ["notes/projects/shop.md"])
        XCTAssertEqual(found.reviewRequests[0].knowledgeNotes, ["notes/tickets/cards.md"])
        XCTAssertEqual(ProjectPage.notesWent(["a.md", "b.md"]), "With your notes: a.md, b.md")
        XCTAssertEqual(ProjectPage.notesWent([]), "")
    }
}
