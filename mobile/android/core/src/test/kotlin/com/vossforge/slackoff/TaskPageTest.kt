// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A task's page and the list of tasks say what the browser client says for
// the same snapshot.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.CardButton
import com.vossforge.slackoff.model.CodeRow
import com.vossforge.slackoff.model.Deed.Send
import com.vossforge.slackoff.model.Lead
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.Turn
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.model.taskPage
import com.vossforge.slackoff.model.text
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.ZoneOffset

class TaskPageTest {
    private fun page(key: String, s: Snapshot = Fixture.snapshot) = taskPage(s, key, Fixture.now, ZoneOffset.UTC)

    @Test
    fun `a plan waits for the owner's yes`() {
        val p = checkNotNull(page("LAN-232"))
        assertEquals("the parent ticket is named only when it says more than the project", "Checkout rewrite, take 3 › LAN-232 · In progress", p.crumb)
        assertEquals("Remember the delivery address", p.title)
        assertEquals(Turn.of("mine"), p.turn)
        assertEquals("Your turn", p.turn.word)
        assertEquals(listOf("Read the plan: build it, or say what to change"), p.lines)
        assertNull(p.problem)
        assertEquals(CardButton("Build this plan", primary = true, does = Send(Action("task.build", task = "LAN-232"))), p.button)
        assertEquals("No code is written before you agree.", p.buttonNote)
        assertEquals(Lead("Open the chat", Place.Chat("LAN-232")), p.chat)
        assertEquals(listOf("Plan", "Assistant works", "Your review", "Colleagues' review", "Merge", "Release"), p.stages)
        assertEquals(0, p.stage)
        assertEquals("4 Dec", p.stageSince)
        assertEquals("Ticket", p.ticketTitle)
        assertEquals("A returning buyer does not type the street again. Or the city. Or anything.", p.summary)
        assertEquals(emptyList<CodeRow>(), p.code)
        assertTrue(p.plan.startsWith("1. Keep the last three addresses of a buyer, newest first.\n2. Offer them above the form"))
        assertTrue("the plan is what the page is about until it is agreed", p.planOpen)
        assertNull(p.doing)
        assertEquals(listOf("Wrote the plan · done · 1 hour ago", "Read the ticket and the address form · done · 2 hours ago"), p.did)
        assertEquals("The assistant's tests are still running", p.tests)
    }

    @Test
    fun `while the assistant works the page says what it does`() {
        val p = checkNotNull(page("LAN-211"))
        assertEquals("Assistant", p.turn.word)
        assertEquals(listOf("Testing the guest form with emoji in every field · 14 min"), p.lines)
        assertNull("nothing is asked of the owner", p.button)
        assertEquals(1, p.stage)
        assertEquals("3 Dec", p.stageSince)
        assertFalse(p.planOpen)
        assertEquals("Now: Testing the guest form with emoji in every field · 14 min", p.doing)
        assertEquals("Testing the guest form with emoji in every field · working · 14 min ago", p.did.first())
    }

    @Test
    fun `several things to do are listed and the code is named`() {
        val p = checkNotNull(page("LAN-204"))
        assertEquals(listOf("Review and approve “Pay without finding the wallet”", "Review and approve “Explain saved cards to future us”"), p.lines)
        assertNull(p.button)
        assertEquals(
            CodeRow(
                "lantern/api@agent/LAN-204-saved-cards", "Pay without finding the wallet", badge = "Local", name = "lantern/api · local branch",
                turn = Turn.of("mine"), text = "Review and approve", reviewers = "",
            ),
            p.code?.first(),
        )
        assertEquals(2, p.code?.size)
        assertFalse(p.everythingMerged)
        assertEquals(listOf("Question: Hide an expired card, or show it with a tiny tombstone?"), p.openItems)
        assertFalse(p.blocked)
        assertEquals(listOf("Only the last four digits and the brand leave the building"), p.decisions)
        assertEquals("The assistant's own tests passed", p.tests)
        assertEquals(listOf("Ran 42 payment tests; all passed, none were bribed", "Got a card declined in the sandbox, on purpose this time"), p.notes)
        assertEquals(6, p.did.size)
        assertEquals("the newest first", "A second model looked for trouble and left disappointed · done · 3 hours ago", p.did.first())
    }

    @Test
    fun `a problem is said once and merged code is put away`() {
        val failing = checkNotNull(page("LAN-176"))
        assertEquals("Problem", failing.turn.word)
        assertEquals(listOf("Checks are failing on “Order confirmation, sent only once”"), failing.lines)
        assertNull("the line above says it already", failing.problem)
        assertEquals(
            listOf(
                CodeRow(
                    "lantern/api#398", "Order confirmation, sent only once", badge = "Open", name = "lantern/api #398",
                    turn = Turn.of("problem"), text = "Checks are failing", reviewers = "Jonas Weber has not answered",
                ),
            ),
            failing.code,
        )
        assertEquals("28 Nov", failing.stageSince)

        val released = checkNotNull(page("LAN-169"))
        assertTrue(released.everythingMerged)
        assertEquals("Merged", released.code?.first()?.text)
        assertEquals(listOf("Everything is merged; waiting for the release · waiting · 2 days ago"), released.did)

        val stopped = Fixture.changed { tree ->
            tree.inside("derived") { derived ->
                derived.inside("tasks") { tasks ->
                    tasks.inside("LAN-211") { it.with("running", JsonPrimitive(false)).with("problem", "The assistant stopped: the tests did not start") }
                }
            }
        }
        val unfinished = checkNotNull(page("LAN-211", stopped))
        assertEquals("The assistant stopped: the tests did not start", unfinished.problem)
        assertNull(unfinished.doing)
        assertEquals("Testing the guest form with emoji in every field · unfinished · 14 min ago", unfinished.did.first())
    }

    @Test
    fun `a task that was not started offers to start`() {
        val p = checkNotNull(page("LAN-215"))
        assertEquals("Not started", p.turn.word)
        assertEquals(CardButton("Start with a plan", primary = true, does = Send(Action("task.start", task = "LAN-215"))), p.button)
        assertEquals("The assistant begins with a plan. You see the plan before any code is written.", p.buttonNote)
        assertNull(p.code)
        assertNull("there is nothing to talk about before the task is started", p.chat)
        assertEquals(emptyList<String>(), p.stages)
        assertNull("a task that is not there has no page", page("LAN-999"))
    }

    @Test
    fun `a ticket begun outside the app goes on where it is, with no plan to ask for`() {
        // the server settles a ticket whose pull request is open: begun, at its stage, in its column
        val begun = Fixture.changed { tree ->
            val tasks = (tree.getValue("tasks") as JsonArray).map { t ->
                t as JsonObject
                if (t.text("key") == "LAN-215") t.with("started", JsonPrimitive(true)).with("stage", JsonPrimitive(3)) else t
            }
            tree.with("tasks", JsonArray(tasks)).inside("derived") { d ->
                d.inside("tasks") { ts -> ts.inside("LAN-215") { it.with("turn", "colleagues").with("text", "Waiting for a review").with("column", JsonPrimitive(3)) } }
            }
        }
        val p = checkNotNull(page("LAN-215", begun))
        assertEquals("Colleagues", p.turn.word)
        assertNull("no plan is asked for, the code is written", p.button)
        assertNull(p.night)
        assertNull(p.planEdit)
        assertFalse(p.planOpen)
        assertEquals(3, p.stage)
        assertEquals("Colleagues' review", p.stages[p.stage])
    }

    @Test
    fun `a day is written where the phone is`() {
        assertEquals("4 Dec", Words.day("2026-12-04T18:00:00Z", ZoneOffset.UTC))
        assertEquals("5 Dec", Words.day("2026-12-04T23:30:00Z", ZoneOffset.ofHours(2)))
        assertEquals("", Words.day("soon", ZoneOffset.UTC))
    }

    @Test
    fun `a task lists its documents with kind and date, newest first`() {
        val docs = checkNotNull(page("LAN-204")).documents
        assertEquals(
            listOf("File internal/pay/token.go", "Drive Saved cards: copy for the buttons", "Link Saved cards: the API on a napkin", "Attachment saved-card-flow.png"),
            docs.map { it.kind + " " + it.label },
        )
        assertEquals(" · 3 Dec", docs[0].rest)
        assertNull("a file elsewhere opens outside the app", docs[0].to)
    }
}
