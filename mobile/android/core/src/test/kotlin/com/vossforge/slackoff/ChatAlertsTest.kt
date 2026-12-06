// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the server learned about the chat and the alerts: an error is one
// row with all its source gave, Home counts only the errors nobody took, the
// chat keeps the server's order, one tracker key joins the ask, the task and
// the pull request, and a message from the chat is answered with one's own
// data the way the browser client does it.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.ErrorDetails
import com.vossforge.slackoff.model.Lead
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.Talk
import com.vossforge.slackoff.model.errorDetails
import com.vossforge.slackoff.model.errorsLead
import com.vossforge.slackoff.model.errorsPage
import com.vossforge.slackoff.model.homePage
import kotlinx.serialization.json.JsonArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ChatAlertsTest {
    private val link = "https://acme.example.test/issues/4501/"

    /** Four errors as the web's own test has them: one with everything its source said, the others with nothing more. */
    private val alerts = Fixture.changed { tree ->
        tree.with(
            "errors",
            json(
                """{"readAt":"2026-12-04T18:00:00Z","groups":[
                {"id":"a1","title":"Invoice creation failed","text":"3 alerts on 2 days, the last on 4 December.","reacted":false,"mark":"",
                 "alerts":[{"time":"2026-12-04T10:00:00Z","link":"$link"}],"source":"Sentry (acme/backend)",
                 "days":[{"day":"2026-12-04","count":2},{"day":"2026-12-03","count":1}],
                 "detail":{"message":"ValueError: missing customer address","stack":"app/invoice.py:42 in create","where":"app/invoice.py:42",
                  "service":"billing","environment":"production","firstSeen":"2026-12-03T09:00:00Z","lastSeen":"2026-12-04T10:00:00Z","count":3}},
                {"id":"a2","title":"Cache miss storm","text":"One alert on 4 December.","reacted":true,"mark":"","alerts":[{"time":"2026-12-04T09:00:00Z","link":"$link"}],"source":"#alerts","days":[{"day":"2026-12-04","count":1}]},
                {"id":"a3","title":"Disk is slow","text":"One alert on 4 December.","reacted":false,"mark":"checked","alerts":[{"time":"2026-12-04T08:00:00Z","link":"$link"}],"source":"#alerts"},
                {"id":"a4","title":"Queue is long","text":"One alert on 4 December.","reacted":false,"mark":"","alerts":[{"time":"2026-12-04T07:00:00Z","link":"http://plain.example.test"}],"days":null}
                ]}""",
            ),
        )
    }

    @Test
    fun `behind a row's fold is all the source said of the error, its days and the way to it`() {
        val group = alerts.errors.groups[0]
        assertEquals(2, group.days.size)
        assertEquals(
            ErrorDetails(
                text = "3 alerts on 2 days, the last on 4 December.",
                days = "2026-12-04 ×2 · 2026-12-03 ×1",
                message = "ValueError: missing customer address",
                stack = "app/invoice.py:42 in create",
                lines = listOf(
                    "Where" to "app/invoice.py:42", "Service" to "billing", "Environment" to "production",
                    "First seen" to "2026-12-03 09:00 UTC", "Last seen" to "2026-12-04 10:00 UTC", "Count" to "3",
                ),
                open = "Open in Sentry (acme/backend)", link = link,
            ),
            errorDetails(group),
        )
        val row = errorsPage(alerts, now = Fixture.now).rows.first { it.id == "a1" }
        assertEquals("the row itself stays one line: its title", "Invoice creation failed", row.title)
        assertEquals(errorDetails(group), row.details)
    }

    @Test
    fun `a source that said nothing more is said in one line`() {
        val cache = errorDetails(alerts.errors.groups[1])
        assertEquals("No details from #alerts", cache.none)
        assertNull("one day is no list of days", cache.days)
        assertEquals(emptyList<Pair<String, String>>(), cache.lines)
        assertNull(cache.message)
        assertEquals("Open in #alerts", cache.open)

        val nameless = errorDetails(alerts.errors.groups[3])
        assertEquals("No details from the source", nameless.none)
        assertNull("only a secure address is opened", nameless.link)
        assertNull(nameless.open)

        // the demo's own: one with what its source said, the others without
        val demo = Fixture.snapshot.errors.groups
        assertEquals("payments", demo[0].detail?.service)
        assertNull(errorDetails(demo[0]).none)
        assertNull("the message is the line itself: it is shown once", errorDetails(demo[0]).message)
        assertEquals("No details from #alerts", errorDetails(demo[1]).none)
    }

    @Test
    fun `who took an error is said in its row, and plainly Taken when the source did not say`() {
        assertEquals("Taken", errorsPage(alerts, now = Fixture.now).rows.first { it.id == "a2" }.state)
        val said = Fixture.changed { tree -> tree.inside("errors") { it.at("groups", 2) { g -> g.with("reaction", json("""{"by":"Anna","kind":"reply","text":"Anna replied"}""")) } } }
        assertEquals("Anna replied", errorsPage(said, now = Fixture.now).rows.first { it.id == "image-resize-oom" }.state)
    }

    @Test
    fun `home counts only the errors nobody took`() {
        assertEquals(listOf(true, false, false, true), alerts.errors.groups.map { it.open })
        assertEquals(Lead("2 errors nobody took", Place.Errors), alerts.errorsLead)
        assertEquals(Lead("2 errors nobody took", Place.Errors), homePage(alerts, Fixture.now).errors)
        val one = Fixture.changed { tree -> tree.inside("errors") { it.at("groups", 3) { g -> g.with("mark", "fine") } } }
        assertEquals("one is one error", Lead("1 error nobody took", Place.Errors), one.errorsLead)
        val taken = Fixture.changed { tree -> tree.inside("errors") { it.at("groups", 0) { g -> g.with("mark", "on_it") } } }
        assertNull("what somebody took is not counted", taken.errorsLead)
    }

    @Test
    fun `the chat keeps the order the server ranked it in`() {
        // the server puts what asks the owner something first, the longest-waiting first; the app does not sort again
        val ranked = Fixture.changed { tree ->
            tree.inside("chat") { chat -> chat.with("items", JsonArray((chat.getValue("items") as JsonArray).reversed())) }
        }
        assertEquals(listOf("chat:c4", "chat:c3"), blocks(ranked, Fixture.now).sections.last().cards.map { it.id })
        assertEquals(listOf("chat:c3", "chat:c4"), blocks(Fixture.snapshot, Fixture.now).sections.last().cards.map { it.id })
    }

    @Test
    fun `one tracker key joins the ask, the task and the pull request`() {
        val joined = Fixture.changed { tree ->
            tree.having("pullRequests", "lantern/web#371") { it.with("task", "").with("key", "LAN-198") }
                .inside("derived") { d -> d.inside("home") { it.with("pulls", json("""["lantern/web#371"]""")) } }
                .inside("chat") { chat -> chat.having("items", "c3") { it.with("task", "LAN-198") }.having("items", "c4") { it.with("pr", "lantern/web#388") } }
        }
        val cards = blocks(joined, Fixture.now).sections.flatMap { it.cards }
        val pull = cards.first { it.id == "pull:lantern/web#371" }
        assertEquals(Lead("Open the pull request", Place.Changes("lantern/web#371")), pull.leads)
        assertEquals("the task of the same key is the same piece of work", Lead("Open LAN-198", Place.Task("LAN-198")), pull.also)

        val ask = cards.first { it.id == "chat:c3" }
        assertEquals(Lead("Open LAN-198", Place.Task("LAN-198")), ask.leads)
        assertNull("work a task covers is no new task", ask.talk?.task)
        assertEquals(Place.Changes("lantern/web#388"), cards.first { it.id == "chat:c4" }.talk?.pull)

        // a key no task has leads nowhere
        val stray = Fixture.changed { tree -> tree.inside("chat") { chat -> chat.having("items", "c3") { it.with("task", "PAY-12") } } }
        assertNull(homePage(stray, Fixture.now).sections.flatMap { it.cards }.first { it.id == "chat:c3" }.leads)
    }

    private fun talk(s: Snapshot, id: String) = homePage(s, Fixture.now).sections.flatMap { it.cards }.first { it.id == "chat:$id" }.talk!!

    @Test
    fun `a message from the chat is put away, answered, reacted to or made a task with one's own data`() {
        val own = Fixture.changed { tree -> tree.asOwn().with("capabilities", json("""[{"id":"chat","state":"ready"}]""")).inside("chat") { it.with("lookedAt", "2026-12-04T18:00:00Z") } }
        val ask = talk(own, "c3")
        assertTrue(ask.canReply)
        assertTrue(ask.canReact)
        assertEquals("Dark mode by tomorrow (how hard can it be)", ask.task)
        assertEquals("Your reply is sent", ask.sent)
        assertEquals("The task is created", ask.taskDone)
        assertEquals("A new task, with this message as its description.", ask.taskNote)
        assertEquals(Action("chat.reply", id = "c3", text = "On it."), ask.replying("On it."))
        assertEquals(Action("chat.draft", id = "c3", text = ""), ask.askingDraft(""))
        assertEquals(Action("chat.react", id = "c3", text = "👍"), ask.reacting("👍"))
        assertEquals(Action("chat.react", id = "c3", text = "👍"), ask.choosing("👍"))
        assertEquals("React", ask.face())
        assertEquals("👀", ask.face(sending = "👀"))
        // the current reaction, pressed again, comes off; another takes its place
        val reacted = ask.copy(reaction = "👍")
        assertEquals(Action("chat.unreact", id = "c3"), reacted.choosing("👍"))
        assertEquals(Action("chat.unreact", id = "c3"), reacted.unreacting)
        assertEquals(Action("chat.react", id = "c3", text = "👀"), reacted.choosing("👀"))
        assertEquals("👍", reacted.face())
        assertEquals("👍", reacted.face(sending = ""))
        assertEquals(Action("chat.task", id = "c3", text = "Dark mode"), ask.making("Dark mode"))
        assertEquals(Action("chat.hide", id = "c3"), ask.hiding)
        assertEquals(Action("chat.unhide", id = "c3"), ask.unhiding)
        assertEquals("Hidden. It comes back if Viktor writes again", ask.hidden)

        // what the agent's connector cannot do has no button; putting away always works
        val cannot = Fixture.changed { tree -> tree.asOwn().with("capabilities", json("""[{"id":"chat","state":"ready"}]""")).inside("chat") { it.with("cannot", json("""["reply","react","task"]""")) } }
        val bare = talk(cannot, "c3")
        assertFalse(bare.canReply)
        assertFalse(bare.canReact)
        assertNull(bare.task)
        assertEquals(Action("chat.hide", id = "c3"), bare.hiding)
        val some = talk(Fixture.changed { tree -> tree.inside("chat") { it.with("cannot", json("""["react"]""")) } }, "c3")
        assertEquals(listOf(true, false), listOf(some.canReply, some.canReact))
        assertTrue("the connector's tools say nothing against Remove", ask.canUnreact)
        // a connector that cannot take a reaction off: no Remove, and once one is on, no picker that would replace it
        val stuck = Fixture.changed { tree -> tree.asOwn().with("capabilities", json("""[{"id":"chat","state":"ready"}]""")).inside("chat") { it.with("cannot", json("""["unreact"]""")) } }
        val fresh = talk(stuck, "c3")
        assertEquals(listOf(true, false), listOf(fresh.canReact, fresh.canUnreact))
        val on = talk(Fixture.changed { tree -> tree.asOwn().with("capabilities", json("""[{"id":"chat","state":"ready"}]""")).inside("chat") { c -> c.with("cannot", json("""["unreact"]""")).having("items", "c3") { it.with("reaction", "👀") } } }, "c3")
        assertEquals(listOf(false, false), listOf(on.canReact, on.canUnreact))
        assertEquals("the test data keeps its words", "A new task in your tracker, with this message as its description.", some.taskNote)
    }

    private fun chat(note: String?, error: String = "") = homePage(
        Fixture.changed { tree ->
            tree.inside("chat") { c ->
                val e = c.with("error", error)
                if (note == null) e else e.with("note", json(note))
            }
        },
        Fixture.now,
    )

    @Test
    fun `a failed read warns only when the note does`() {
        // tried again by itself: the server sends no warning, and the last good look stands
        val quiet = chat(note = null)
        assertFalse(quiet.lookFailed)
        assertEquals("Last checked 50 min ago", quiet.looked)

        // not set up is Settings' business, not a warning on Home
        val unset = chat("""{"text":"Team chat: not connected"}""", error = "Team chat: not connected")
        assertFalse(unset.lookFailed)
        assertFalse(unset.chatLook!!.warn)
        assertEquals("Last checked 50 min ago", unset.looked)

        val broken = chat("""{"text":"Team chat: not read","detail":"The agent timed out.","broken":true}""", error = "Team chat: not read")
        assertTrue(broken.lookFailed)
        assertEquals("Team chat: not read", broken.looked)
        assertEquals("Team chat: not read", broken.chatLook?.text)
        assertTrue(broken.chatLook!!.warn)

        val note = Fixture.changed { tree -> tree.inside("chat") { it.with("note", json("""{"text":"Team chat: not read","detail":"why","link":"https://example.test","label":"Sign in","broken":true}""")) } }.chat.note
        assertEquals(listOf("why", "https://example.test", "Sign in"), listOf(note?.detail, note?.link, note?.label))
    }
}
