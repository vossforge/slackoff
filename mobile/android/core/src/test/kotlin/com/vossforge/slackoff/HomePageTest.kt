// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home says the same words, in the same order, as the browser client does
// for the same snapshot.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.ActLine
import com.vossforge.slackoff.model.CardButton
import com.vossforge.slackoff.model.CardPiece.Conversation
import com.vossforge.slackoff.model.CardPiece.More
import com.vossforge.slackoff.model.CardPiece.Muted
import com.vossforge.slackoff.model.CardPiece.Quote
import com.vossforge.slackoff.model.CardPiece.Said
import com.vossforge.slackoff.model.CardPiece.Title
import com.vossforge.slackoff.model.CardSource
import com.vossforge.slackoff.model.CardSource.Assistant
import com.vossforge.slackoff.model.CardSource.CodeHost
import com.vossforge.slackoff.model.CodeHost as HostPart
import com.vossforge.slackoff.model.Confirm
import com.vossforge.slackoff.model.Deed
import com.vossforge.slackoff.model.Deed.Send
import com.vossforge.slackoff.model.Fix
import com.vossforge.slackoff.model.HomeCard
import com.vossforge.slackoff.model.HomePage
import com.vossforge.slackoff.model.HomeSection
import com.vossforge.slackoff.model.Lead
import com.vossforge.slackoff.model.Own
import com.vossforge.slackoff.model.PickPart
import com.vossforge.slackoff.model.Look
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.Talk
import com.vossforge.slackoff.model.homePage
import com.vossforge.slackoff.model.text
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class HomePageTest {
    private val page = blocks(Fixture.snapshot, Fixture.now)
    private val nothing = emptyList<HomeSection>()

    @Test
    fun `each block is in the order the server ranked it`() {
        // what blocks others, what is broken, what is close to done, then the rest (rules.rank), as pages.js shows it
        val ranked = homePage(Fixture.snapshot, Fixture.now)
        assertEquals(listOf("The assistant asks", "My pull requests", "Your review is asked", "Colleagues ask"), ranked.sections.map { it.title })
        assertEquals(
            listOf(
                listOf("approval:LAN-204", "question:q1", "plan:LAN-232"),
                listOf("replies:lantern/web#388", "problem:lantern/api#398", "merge:lantern/api#405"),
                listOf("review:rr2"),
                listOf("chat:c3", "chat:c4"),
            ),
            ranked.sections.map { section -> section.cards.map { it.id } },
        )
        assertEquals("the line under the heading still names every block", page.summary, ranked.summary)
        // one quiet mark, on the one card to do first
        val marked = ranked.sections.flatMap { it.cards }.filter { HomePage.FIRST in it.facts }
        assertEquals(listOf("replies:lantern/web#388"), marked.map { it.id })
        assertEquals(
            "each card says what it said in its block",
            page.sections.flatMap { it.cards }.toSet(),
            ranked.sections.flatMap { it.cards }.map { it.copy(facts = it.facts - HomePage.FIRST) }.toSet(),
        )
    }

    @Test
    fun `the rank leaves out what it cannot show`() {
        fun ranked(order: String, change: (JsonObject) -> JsonObject = { it }) = homePage(
            Fixture.changed { tree -> change(tree).inside("derived") { d -> d.inside("home") { it.with("order", json(order)) } } },
            Fixture.now,
        )
        // a kind the app does not know, and a thing the facts do not hold: the first shown is marked
        val odd = ranked("""[{"kind":"poll","id":"x"},{"kind":"question","id":"gone"},{"kind":"review","id":"rr2"}]""")
        assertEquals(listOf("review:rr2"), odd.sections.flatMap { it.cards }.filter { HomePage.FIRST in it.facts }.map { it.id })
        // what the rank does not name still shows, after what it names, and nothing is marked
        val none = ranked("[]")
        assertEquals(page.sections.map { s -> s.cards.map { it.id } }, none.sections.map { s -> s.cards.map { it.id } })
        assertTrue(none.sections.flatMap { it.cards }.none { HomePage.FIRST in it.facts })
        // comments on a pull request that also fails are on its problem card, once
        val both = ranked("""[{"kind":"problem","id":"lantern/web#388"},{"kind":"replies","id":"lantern/web#388"}]""") { tree ->
            tree.inside("derived") { d -> d.inside("home") { it.with("problems", json("""["lantern/web#388"]""")) } }
        }
        val cards = both.sections.single { it.title == "My pull requests" }.cards
        assertEquals("problem:lantern/web#388", cards[0].id)
        assertEquals(1, cards.count { it.id.endsWith("lantern/web#388") })
        assertEquals(Muted("1 comment from a reviewer also waits for your reply."), cards[0].pieces.last())
        // an older server ranks nothing: the blocks stay
        assertNull(Snapshot.parse("""{"derived":{"home":{"chat":["c3"]}}}""")?.derived?.home?.order)
    }

    @Test
    fun `blocks come in the order of the browser client`() {
        assertEquals(listOf("The assistant asks", "My pull requests", "Your review is asked", "Colleagues ask"), page.sections.map { it.title })
        assertEquals(
            listOf(
                listOf("question:q1", "plan:LAN-232", "approval:LAN-204"),
                listOf("problem:lantern/api#398", "replies:lantern/web#388", "merge:lantern/api#405"),
                listOf("review:rr2"),
                listOf("chat:c3", "chat:c4"), // in the server's order, as it ranked them
            ),
            page.sections.map { section -> section.cards.map { it.id } },
        )
    }

    @Test
    fun `the line under the heading names every block`() {
        assertEquals("3 from the assistant · 3 on my pull requests · 1 review request · 2 messages from colleagues", page.summary)
        assertNull(page.nothing)
        assertEquals("Last checked 50 min ago", page.looked)
        assertFalse(page.lookFailed)
        assertEquals("Testing the guest form with emoji in every field · 14 min · 2 agents running", page.live)
    }

    @Test
    fun `what the assistant asks`() {
        val cards = page.sections[0].cards
        assertEquals(
            HomeCard(
                "question:q1", Assistant, "A question", facts = listOf("LAN-221", "open for 1 day"),
                pieces = listOf(
                    Title("Count plurals as synonyms automatically (laptop, laptops)? Or I keep typing them by hand until I retire."),
                    More(
                        "The assistant suggests: yes",
                        "The nightly query set has 23 plural queries with no result today. Automatic plurals fix 21 of them and break none. The other two are typos in a plural costume.",
                    ),
                ),
                buttons = listOf(
                    CardButton("Yes", primary = true, does = Send(Action("question.answer", id = "q1", answer = "yes"))),
                    CardButton("No", does = Send(Action("question.answer", id = "q1", answer = "no"))),
                    CardButton("Another answer", does = Deed.OwnAnswer("q1")),
                ),
                leads = Lead("Open the task", Place.Task("LAN-221")),
            ),
            cards[0],
        )
        assertEquals(
            HomeCard(
                "plan:LAN-232", Assistant, "A plan to approve", facts = listOf("LAN-232"),
                pieces = listOf(Title("Remember the delivery address"), Muted("4 steps, first: Keep the last three addresses of a buyer, newest first.")),
                leads = Lead("Read the plan", Place.Task("LAN-232")),
            ),
            cards[1],
        )
        assertEquals(
            HomeCard(
                "approval:LAN-204", Assistant, "Ready for your review", facts = listOf("LAN-204"),
                pieces = listOf(Title("Pay without finding the wallet"), Muted("The assistant's own tests passed")),
                leads = Lead("See the changes", Place.Changes("lantern/api@agent/LAN-204-saved-cards")),
            ),
            cards[2],
        )
    }

    @Test
    fun `a message to send has its two buttons`() {
        val s = Fixture.changed { tree ->
            tree.with("outgoingMessages", json("""[{"id":"m1","task":"LAN-198","person":"priya-raman","channel":"chat","text":"Done, have a look."}]"""))
                .inside("derived") { derived -> derived.inside("home") { it.with("messages", json("""["m1"]""")) } }
        }
        assertEquals(
            HomeCard(
                "message:m1", CardSource.Chat, "A message for Priya Raman", facts = listOf("to send in the chat", "LAN-198"),
                pieces = listOf(Quote("Done, have a look.")),
                buttons = listOf(CardButton("Copy", does = Deed.Copy("Done, have a look.")), CardButton("I sent it", primary = true, does = Send(Action("message.sent", id = "m1")))),
                leads = Lead("Open the task", Place.Task("LAN-198")),
            ),
            blocks(s, Fixture.now).sections[0].cards.last(),
        )
    }

    @Test
    fun `my pull requests`() {
        val cards = page.sections[1].cards
        assertEquals(
            HomeCard(
                "problem:lantern/api#398", CodeHost(""), "Checks are failing", facts = listOf("LAN-176", "lantern/api #398"), wrong = true,
                pieces = listOf(Title("Order confirmation, sent only once"), Muted("Failed: integration tests")),
                leads = Lead("Open the pull request", Place.Changes("lantern/api#398")), out = "https://code.example.test/lantern/api/pull/398",
            ),
            cards[0],
        )
        assertEquals(
            HomeCard(
                "replies:lantern/web#388", CodeHost(""), "Needs your reply", facts = listOf("lantern/web #388", "1 comment from a reviewer", "a reply is drafted"),
                pieces = listOf(
                    Title("Autocomplete that knows where you live"),
                    Said("Priya Raman", "Why wait 250 ms before suggesting? On fast internet it feels like the form is rethinking its life."),
                ),
                leads = Lead("Open the reply", Place.Changes("lantern/web#388", thread = "t1")), out = "https://code.example.test/lantern/web/pull/388",
            ),
            cards[1],
        )
        assertEquals(
            HomeCard(
                "merge:lantern/api#405", CodeHost(""), "Ready to merge", facts = listOf("LAN-187", "lantern/api #405"),
                pieces = listOf(Title("Fix the one-cent bug accounting found"), Muted("Mira Okafor approved")),
                buttons = listOf(
                    CardButton(
                        "Merge into main", primary = true, does = Send(Action("pr.merge", pr = "lantern/api#405")),
                        confirm = Confirm(
                            "Merge this pull request?",
                            listOf("Fix the one-cent bug accounting found — lantern/api #405", "It merges agent/LAN-187-tax-rounding into main, under your name."),
                            yes = "Merge into main",
                        ),
                        done = "Merged into main",
                    ),
                ),
                leads = Lead("Open the pull request", Place.Changes("lantern/api#405")), out = "https://code.example.test/lantern/api/pull/405",
            ),
            cards[2],
        )
    }

    @Test
    fun `a pull request that cannot merge says why and a conflict can be handed to the assistant`() {
        val blocked = blocks(
            Fixture.changed { tree ->
                tree.inside("derived") { derived ->
                    derived.inside("prs") { prs ->
                        prs.inside("lantern/api#405") { it.with("mergeable", JsonPrimitive(false)).with("mergeBlock", "Waits for a second approval") }
                    }
                }.having("pullRequests", "lantern/api#405") { it.with("conflict", JsonPrimitive(true)) }
            },
            Fixture.now,
        )
        val card = blocked.sections[1].cards.first { it.id == "merge:lantern/api#405" }
        assertEquals(Muted("Waits for a second approval"), card.pieces.last())
        assertEquals(listOf(CardButton("Fix the conflict", primary = true, does = Send(Action("task.fixConflicts", task = "LAN-187")))), card.buttons)

        // an old ask is no timer: what shows is the task's run, from the server
        val asked = blocks(
            Fixture.changed { tree ->
                tree.having("pullRequests", "lantern/api#398") { it.with("conflict", JsonPrimitive(true)) }
                    .with("tasks", JsonArray((tree.getValue("tasks") as JsonArray).map { if ((it as JsonObject).text("key") == "LAN-176") it.with("conflictAskedAt", "2026-12-04T17:57:50Z") else it }))
            },
            Fixture.now,
        )
        assertEquals(listOf("Fix the conflict"), asked.sections[1].cards.first { it.id == "problem:lantern/api#398" }.buttons.map { it.label })

        // while the task's assistant works: a few words, the time, and Stop; its live words stay in its chat
        val working = blocks(
            Fixture.changed { tree ->
                tree.having("pullRequests", "lantern/api#398") {
                    it.with("conflict", JsonPrimitive(true)).with("fix", json("""{"asked":"2026-12-04T18:55:50Z","running":true,"stop":"task:LAN-176"}"""))
                }
            },
            Fixture.now,
        )
        val workingCard = working.sections[1].cards.first { it.id == "problem:lantern/api#398" }
        assertEquals(Muted("Resolving… · 2 min"), workingCard.pieces.last())
        assertEquals(listOf(CardButton("Stop", primary = false, does = Send(Action("assistant.stop", id = "task:LAN-176")))), workingCard.buttons)

        // what came of it shows at once
        val failed = blocks(
            Fixture.changed { tree ->
                tree.having("pullRequests", "lantern/api#398") {
                    it.with("conflict", JsonPrimitive(true)).with("fix", json("""{"asked":"2026-12-04T18:55:50Z","problem":"The assistant finished without a fix. Its chat says why."}"""))
                }
            },
            Fixture.now,
        ).sections[1].cards.first { it.id == "problem:lantern/api#398" }
        assertEquals(Muted("The assistant finished without a fix. Its chat says why."), failed.pieces.last())
        assertEquals(listOf(CardButton("Try again", primary = true, does = Send(Action("task.fixConflicts", task = "LAN-176")))), failed.buttons)
    }

    @Test
    fun `reviews and colleagues`() {
        assertEquals(
            listOf(
                HomeCard(
                    "review:rr2", CodeHost(""), "Elif Kaya asks for your review", facts = listOf("lantern/web #392", "3 hours ago"),
                    pieces = listOf(
                        Title("Skeleton loaders instead of the eternal spinner"),
                        Muted("Shows grey placeholders while products load, so the page at least looks fast."),
                    ),
                    leads = Lead("Open the review", Place.Review("rr2")), out = "https://code.example.test/lantern/web/pull/392",
                ),
            ),
            page.sections[2].cards,
        )
        val colleagues = page.sections[3].cards.reversed()
        assertEquals("Jonas Weber wrote to you", colleagues[0].what)
        assertEquals(listOf("#platform", "3 hours ago"), colleagues[0].facts)
        assertEquals(
            // the message as it is known, then the way to the conversation around it
            listOf(Quote("Who knows why my GitHub token is committed in lantern/api? …oh. That was me. Rotating it now. Nobody saw this message, right?"), Conversation("c4")),
            colleagues[0].pieces,
        )
        assertEquals("Viktor Brandt asks for work no task covers", colleagues[1].what)
        assertEquals("three messages in a row are one, and say so quietly", listOf("direct message", "1 hour ago", "3 messages"), colleagues[1].facts)
    }

    @Test
    fun `past the cap the look at the chat says quietly how many more wait`() {
        val more = blocks(Fixture.changed { t -> t.inside("chat") { it.with("more", kotlinx.serialization.json.JsonPrimitive(4)) } }, Fixture.now)
        assertTrue(more.chatLook!!.text, more.chatLook!!.text.endsWith(" · +4 more"))
        assertTrue(!page.chatLook!!.text.contains("more"))
    }

    @Test
    fun `a message shows what was said with the person just before, and nothing when nothing was`() {
        val cards = page.sections[3].cards
        assertEquals(Muted("You wrote: Dark mode is planned for next quarter, after the checkout work."), cards.first { it.id == "chat:c3" }.pieces[1])
        assertTrue("nothing before, nothing shown", cards.first { it.id == "chat:c4" }.pieces.none { it is Muted || it is More })
        val asked = blocks(Fixture.changed { t -> t.inside("chat") { c -> c.having("items", "c4") { it.with("before", kotlinx.serialization.json.Json.parseToJsonElement(
            """{"you": "Is the token rotated?", "asked": true, "them": "Not yet.", "thread": [{"mine": true, "text": "Is the token rotated?"}, {"who": "Jonas Weber", "text": "Not yet."}]}""")) } } }, Fixture.now)
        assertEquals(
            More("You asked: Is the token rotated? · They answered: Not yet.", "You: Is the token rotated?\nJonas: Not yet."),
            asked.sections[3].cards.first { it.id == "chat:c4" }.pieces[1],
        )
    }

    @Test
    fun `a colleague's message can be answered, reacted to, made a task of or put away`() {
        val colleagues = page.sections[3].cards.reversed()
        assertEquals(
            Talk(
                id = "c4", reply = "Reply", placeholder = "Your reply to Jonas", note = "Goes to #platform as your own message.",
                sent = "With the test data nothing is really sent", task = null, taskDone = "The task is created in the test data",
                first = "Jonas", hidden = "Hidden. It comes back if Jonas writes again",
            ),
            colleagues[0].talk,
        )
        assertEquals("work no task covers can become a task, under the title the assistant suggests", "Dark mode by tomorrow (how hard can it be)", colleagues[1].talk?.task)
        assertEquals(5, Talk.reactions.size)

        val later = blocks(
            Fixture.changed { tree ->
                tree.inside("chat") { chat ->
                    chat.having("items", "c4") {
                        it.with("reply", "Nobody. Promise.").with("reaction", "👀").with("draft", "It happens to the best of us.")
                            .with("pr", "lantern/web#388").with("prThread", "t1")
                    }
                }
            },
            Fixture.now,
        )
        val talk = later.sections.flatMap { it.cards }.first { it.id == "chat:c4" }.talk
        assertEquals("Reply again", talk?.reply)
        assertEquals("👀", talk?.reaction)
        val pieces = later.sections.flatMap { it.cards }.first { it.id == "chat:c4" }.pieces
        assertTrue("an app reaction without the server's mark is told as it was", Muted("You reacted 👀") in pieces)

        val looking = blocks(
            Fixture.changed { tree -> tree.inside("chat") { chat -> chat.having("items", "c4") { it.with("reaction", "👀").with("looking", JsonPrimitive(true)) } } },
            Fixture.now,
        ).sections.flatMap { it.cards }.first { it.id == "chat:c4" }.pieces
        assertTrue("👀 says the owner is on it, quietly", Muted(HomePage.LOOKING) in looking)
        assertFalse(Muted("You reacted 👀") in looking)
        assertEquals("It happens to the best of us.", talk?.draft)
        assertEquals("the pull request the message is about opens at the comment it belongs to", Place.Changes("lantern/web#388", thread = "t1"), talk?.pull)
    }

    @Test
    fun `an ask to look at a pull request shows its link and its ticket, the owner's or not`() {
        fun look(mine: Boolean, pr: String = "") = blocks(
            Fixture.changed { tree ->
                tree.inside("chat") { chat ->
                    chat.having("items", "c4") {
                        it.with("prLink", "https://code.example.test/lantern/web/pull/392").with("ticket", if (mine) "LAN-204" else "LAN-240")
                            .with("ticketLink", "https://tracker.example.test/browse/LAN-240").with("ticketMine", JsonPrimitive(mine)).with("pr", pr)
                    }
                }
            },
            Fixture.now,
        ).sections.flatMap { it.cards }.first { it.id == "chat:c4" }
        val theirs = look(mine = false)
        assertEquals(Look("lantern/web#392", "https://code.example.test/lantern/web/pull/392", "LAN-240", "https://tracker.example.test/browse/LAN-240"), theirs.talk?.look)
        assertEquals("someone else's ticket is shown as it is", "LAN-240", theirs.talk?.look?.ticketLabel)
        assertEquals("and it leads to no task of the owner's", null, theirs.leads)
        val mine = look(mine = true)
        assertEquals("LAN-204, yours", mine.talk?.look?.ticketLabel)
        assertEquals("the owner's ticket opens as their task", Place.Task("LAN-204"), mine.leads?.to)
        val own = look(mine = true, pr = "lantern/web#388")
        assertEquals("the owner's own pull request opens in the app, not on the code host", "", own.talk?.look?.link)
        assertEquals(Place.Changes("lantern/web#388", thread = null), own.talk?.pull)
    }

    /** The fixture with more comments on its one pull request that waits for a reply. */
    private fun commented(more: List<Triple<String, String, String>>, replies: String, problems: String): Snapshot = Fixture.changed { tree ->
        val threads = tree.getValue("reviewerThreads") as JsonArray
        val first = threads[0] as JsonObject
        tree.with("reviewerThreads", JsonArray(threads + more.map { (id, who, text) -> first.with("id", id).with("person", who).with("text", text) }))
            .inside("derived") { derived -> derived.inside("home") { it.with("replies", json(replies)).with("problems", json(problems)) } }
    }

    @Test
    fun `several comments on one pull request make one card`() {
        val also = "And another thing."
        // the same pull request also fails its checks
        val failing = commented(listOf(Triple("t8", "tomas-lind", also), Triple("t9", "someone-new", also)), """["t1","t8","t9"]""", """["lantern/web#388"]""")
        val mine = blocks(failing, Fixture.now).sections[1].cards
        assertEquals("a pull request with a problem takes its comments along", listOf("problem:lantern/web#388", "merge:lantern/api#405"), mine.map { it.id })
        assertEquals(Muted("3 comments from reviewers also wait for your reply."), mine[0].pieces.last())

        val apart = commented(listOf("t7", "t8", "t9").map { Triple(it, "tomas-lind", "Note $it.") }, """["t1","t7","t8","t9"]""", "[]")
        val card = blocks(apart, Fixture.now).sections[1].cards[0]
        assertEquals(listOf("lantern/web #388", "4 comments from reviewers", "replies are drafted"), card.facts)
        assertEquals(
            listOf(
                Said("Priya Raman", "Why wait 250 ms before suggesting? On fast internet it feels like the form is rethinking its life."),
                Said("Tomas Lind", "Note t7."),
                Muted("and 2 more comments"),
            ),
            card.pieces.drop(1),
        )
    }

    @Test
    fun `nothing waits`() {
        val free = Fixture.changed { tree -> tree.inside("derived") { it.with("home", json("{}")).with("live", json("""{"state":"free","count":0}""")) } }
        val quiet = blocks(free, Fixture.now)
        assertEquals(nothing, quiet.sections)
        assertEquals("", quiet.summary)
        assertEquals("Nothing needs you right now. The assistant is free.", quiet.nothing)
        assertNull(quiet.live)

        val busy = Fixture.changed { tree -> tree.inside("derived") { it.with("home", json("{}")) } }
        assertEquals("Nothing needs you right now. The assistant is busy: Testing the guest form with emoji in every field.", blocks(busy, Fixture.now).nothing)
    }

    @Test
    fun `a failed look into the chat is said`() {
        val failed = blocks(Fixture.changed { tree -> tree.inside("chat") { it.with("error", "the chat did not answer") } }, Fixture.now)
        assertEquals("The last look failed: the chat did not answer", failed.looked)
        assertTrue(failed.lookFailed)
    }

    @Test
    fun `with own data home is the same dashboard once something is read`() {
        fun own(caps: String, accesses: String? = null) = blocks(
            Fixture.changed { tree ->
                var t = tree.asOwn().with("capabilities", json(caps))
                if (accesses != null) t = t.with("accesses", json(accesses)).with("setup", json("""{"engines":[{"id":"codex","name":"Codex"}]}"""))
                t
            },
            Fixture.now,
        )
        val demo = blocks(Fixture.snapshot, Fixture.now)
        assertNull("no line with the test data", demo.act)
        assertFalse(demo.setup)

        val reading = own("""[{"id":"tasks","state":"ready"},{"id":"errors","state":"later"}]""")
        // the same Home as the test data's; only what is said after a reply differs
        assertEquals(demo.sections.map { it.title to it.cards.map { c -> c.id } }, reading.sections.map { it.title to it.cards.map { c -> c.id } })
        assertFalse(reading.setup)
        assertNull("nothing to do: no line", reading.act)

        // one part that needs the owner leads to its setting; several lead to where all are listed
        val one = own("""[{"id":"tasks","state":"ready"},{"id":"pulls","state":"needs","name":"Pull requests","link":"#/settings/connections?at=hosts"}]""")
        assertEquals(ActLine("1 thing needs you", "Fix", Fix(part = HostPart.TITLE)), one.act)
        val waits = own("""[{"id":"tasks","state":"ready"},{"id":"pulls","state":"needs","waits":"agent"}]""")
        assertNull("a part that waits for the agent is not the owner's step", waits.act)
        val ended = own(
            """[{"id":"tasks","state":"ready"},{"id":"assistant","state":"needs","name":"Assistant"}]""",
            """[{"id":"codex","name":"Codex","status":"expired"},{"id":"github","name":"GitHub","status":"expired"}]""",
        )
        assertEquals("the part, and the agent whose sign-in ended", ActLine("2 things need you", "Fix", Fix(part = Own.WORKS)), ended.act)
        val agent = own("""[{"id":"tasks","state":"ready"},{"id":"assistant","state":"needs","name":"Assistant"}]""")
        assertEquals(ActLine("1 thing needs you", "Fix", Fix(part = Own.AGENT)), agent.act)

        val pick = own("""[{"id":"tasks","state":"ready"},{"id":"pulls","state":"optional","link":"#/settings/scope"}]""")
        assertEquals(ActLine("Pick the repos you work on", "Pick", Fix(Place.Settings, PickPart.TITLE)), pick.act)
    }

    @Test
    fun `with own data and nothing read home says what to set up first`() {
        val fresh = blocks(Fixture.changed { it.asOwn().with("capabilities", json("""[{"id":"tasks","state":"optional"}]""")) }, Fixture.now)
        assertTrue(fresh.setup)
        assertEquals(nothing, fresh.sections)
        assertEquals(ActLine("Connect your code host or tracker", "Connect", Fix(part = HostPart.TITLE)), fresh.act)
    }

    @Test
    fun `a pull request no task holds gets a card of its own`() {
        val page = blocks(
            Fixture.changed { tree -> tree.inside("derived") { d -> d.inside("home") { it.with("pulls", json("""["lantern/api#398"]""")) } } },
            Fixture.now,
        )
        assertEquals(
            HomeCard(
                "pull:lantern/api#398", CodeHost(""), "Checks are failing", facts = listOf("lantern/api #398"),
                pieces = listOf(Title("Order confirmation, sent only once")),
                leads = Lead("Open the pull request", Place.Changes("lantern/api#398")), out = "https://code.example.test/lantern/api/pull/398",
            ),
            page.sections.first { it.title == "My pull requests" }.cards.first { it.id.startsWith("pull:") },
        )
    }

    @Test
    fun `a newer server does not break the app`() {
        val odd = """{"fetchedAt": 7, "tasks": null, "people": "nobody", "derived": {"home": {"questions": ["gone"]}}, "somethingNew": [1, 2]}"""
        val read = checkNotNull(Snapshot.parse(odd))
        assertEquals("what the lists name and the facts do not hold is left out", nothing, blocks(read, Fixture.now).sections)
        assertNull("text that is no snapshot at all is not read as one", Snapshot.parse("<html>"))
        assertNull(Snapshot.parse("[1, 2]"))
    }

    @Test
    fun `the look into the chat says how fresh it is and looks again on demand`() {
        val look = checkNotNull(page.chatLook)
        assertEquals("Last checked 50 min ago", look.text)
        assertFalse(look.warn)
        assertFalse(look.looking)
        assertEquals("Read the chat, the code host and the tracker again", look.button.label)
        assertEquals(Deed.Send(Action("context.refresh")), look.button.does)

        val looking = blocks(Fixture.changed { it.inside("chat") { c -> c.with("looking", json("true")).with("error", "the chat did not answer") } }, Fixture.now)
        assertEquals("Reading…", looking.chatLook?.text)
        assertFalse("no warning while it looks again", looking.chatLook!!.warn)
        assertTrue(looking.chatLook!!.looking)
        val failed = blocks(Fixture.changed { it.inside("chat") { c -> c.with("error", "the chat did not answer") } }, Fixture.now)
        assertEquals("The last look failed: the chat did not answer", failed.chatLook?.text)
        assertTrue(failed.chatLook!!.warn)
        assertEquals("", failed.chatLook!!.why)
    }

    @Test
    fun `a broken look says the server's line and why under details, as the browser does`() {
        val why = "The team chat took longer than 7 minutes to read and was stopped. It is tried again by itself."
        val note = """{"text": "Team chat: not read", "detail": "$why", "broken": true}"""
        val broken = blocks(Fixture.changed { it.inside("chat") { c -> c.with("error", "Team chat: not read").with("note", json(note)) } }, Fixture.now)
        val look = checkNotNull(broken.chatLook)
        assertEquals("Team chat: not read", look.text)
        assertTrue(look.warn)
        assertEquals(why, look.why)
        val looking = blocks(Fixture.changed { it.inside("chat") { c -> c.with("looking", json("true")).with("note", json(note)) } }, Fixture.now)
        assertEquals("no reason while it looks again", "", looking.chatLook!!.why)
        // one that passes by itself the server keeps to itself: the last good look stands
        val quiet = blocks(Fixture.changed { it.inside("chat") { c -> c.with("note", json("""{"text": "Team chat: not read", "detail": "$why"}""")) } }, Fixture.now)
        assertEquals("Last checked 50 min ago", quiet.chatLook!!.text)
        assertEquals("", quiet.chatLook!!.why)
    }

    @Test
    fun `a message on its card leads to its original in the chat`() {
        val card = page.sections.flatMap { it.cards }.first { it.id == "chat:c3" }
        assertEquals("https://chat.example.test/archives/dm-viktor/p3003", card.link)
        assertEquals("Open in the chat", card.linkLabel)
        assertEquals("", page.sections.flatMap { it.cards }.first { it.id == "question:q1" }.link)
    }

    @Test
    fun `every pull request has its way to the code host, and a review named with a slash still opens`() {
        val cards = homePage(Fixture.snapshot, Fixture.now).sections.flatMap { it.cards }
        assertEquals("https://code.example.test/lantern/web/pull/392", cards.first { it.id == "review:rr2" }.out)
        assertTrue(cards.filter { it.id.substringBefore(":") in setOf("replies", "problem", "merge", "review") }.all { it.out.isNotEmpty() })
        assertEquals("https://code.example.test/lantern/web/pull/392", com.vossforge.slackoff.model.reviewPage(Fixture.snapshot, "rr2", null, Fixture.now)?.hostLink?.url)
        val rows = com.vossforge.slackoff.model.pullsPage(Fixture.snapshot, Fixture.now).groups.flatMap { it.rows }
        assertEquals("a local branch has no address: no arrow", "", rows.first { it.id == "lantern/api@agent/LAN-204-saved-cards" }.out)
        assertEquals("", com.vossforge.slackoff.model.codeHostLink("javascript:alert(1)"))
        assertEquals(Place.Review("acme/web#392"), com.vossforge.slackoff.model.ProjectPage.place("#/review/acme%2Fweb%23392"))
    }
}
