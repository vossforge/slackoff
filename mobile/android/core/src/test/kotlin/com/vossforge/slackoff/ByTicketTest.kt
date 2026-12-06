// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One's own pull requests by ticket, as the browser client shows them: on
// Home's pull requests and on the pull requests page, those of one ticket
// together under its head; one for two tickets under the first, with "also"
// the other; those for no ticket after, as they are.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Changes
import com.vossforge.slackoff.model.KeyLink
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.PullRequest
import com.vossforge.slackoff.model.TaskPull
import com.vossforge.slackoff.model.TurnView
import com.vossforge.slackoff.model.changesPage
import com.vossforge.slackoff.model.homePage
import com.vossforge.slackoff.model.pullsPage
import com.vossforge.slackoff.model.taskPulls
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ByTicketTest {
    private val base = Fixture.snapshot
    private fun pr(id: String, title: String, state: String = "published") =
        PullRequest(id, "", id.substringAfter("#").toInt(), title, id.substringBefore("#"), state, "GitHub", emptyList(), emptyList())
    private fun view(group: String, text: String, vararg tickets: String) =
        TurnView(turn = if (group == "problem") "problem" else "you", text = text, group = group, tickets = tickets.toList())

    private val s = base.copy(
        tasks = base.tasks.take(1).map { it.copy(key = "KITE-12", title = "Seeking in the player") },
        pullRequests = listOf(
            pr("acme/web#1", "Scrubber keeps its place"),
            pr("acme/api#2", "One seek bar for both"),
            pr("acme/web#3", "Bump a decoder"),
            pr("acme/docs#4", "Document the seek bar", "draft"),
            pr("acme/api#5", "Offline queue"),
        ),
        reviewRequests = emptyList(),
        derived = base.derived.copy(
            home = base.derived.home.copy(problems = listOf("acme/api#2"), pulls = listOf("acme/web#1", "acme/web#3", "acme/api#5"), replies = emptyList(), merges = emptyList(), order = emptyList()),
            prs = mapOf(
                "acme/web#1" to view("waiting", "Waits for a review", "KITE-12"),
                "acme/api#2" to view("problem", "A check fails", "KITE-12", "KITE-14"),
                "acme/web#3" to view("mine", "Answer a comment"),
                "acme/docs#4" to view("draft", "A draft", "KITE-12"),
                "acme/api#5" to view("waiting", "Waits for a review", "LOOM-3"),
            ),
            tasks = mapOf("KITE-12" to TurnView(pulls = listOf(TaskPull("acme/api#2", "acme/api", 2, "One seek bar for both", "open", also = listOf("KITE-14"))))),
        ),
    )

    @Test
    fun `Home's pull requests are by ticket, the most urgent first, and those for no ticket last`() {
        val cards = homePage(s, Fixture.now).sections.single { it.title == "My pull requests" }.cards
        assertEquals(listOf("problem:acme/api#2", "pull:acme/web#1", "pull:acme/api#5", "pull:acme/web#3"), cards.map { it.id })
        val head = cards[0].ticket!!
        assertEquals("KITE-12", head.key.key)
        assertEquals("Seeking in the player", head.title)
        assertEquals("2 pull requests", head.count)
        assertEquals(head, cards[1].ticket)
        assertTrue("one for two tickets says also the other", "also KITE-14" in cards[0].facts)
        assertEquals("LOOM-3", cards[2].ticket?.key?.key)
        assertNull("the one for no ticket is as it was", cards[3].ticket)
    }

    @Test
    fun `the pull requests page puts a ticket in the block of its most urgent, and counts each for itself`() {
        val page = pullsPage(s, Fixture.now)
        val first = page.groups.first()
        assertEquals("Failing checks or a conflict", first.title)
        assertEquals(listOf("acme/api#2", "acme/web#1", "acme/docs#4"), first.rows.map { it.id })
        assertEquals(listOf("A check fails", "Waits for a review", "A draft"), first.rows.map { it.next })
        assertTrue(first.rows.all { it.ticket?.key?.key == "KITE-12" && it.keys.isEmpty() })
        assertTrue("also KITE-14" in first.rows[0].facts)
        assertTrue("the draft went with its ticket", page.groups.none { it.title == "Drafts" })
        assertNull(page.groups.single { it.title == "Needs you" }.rows.single().ticket)
        assertTrue(page.summary, page.summary.startsWith("2 of 5 wait for you."))
    }

    @Test
    fun `a task's pull request names the other tickets it is for`() {
        val row = taskPulls(s, "KITE-12")!!.rows.single()
        assertEquals(listOf("#2", "open", listOf("also KITE-14")), listOf(row.name, row.state, row.extra))
    }

    @Test
    fun `a pull request opened from the list names its ticket at its top`() {
        val withLinks = s.copy(
            tasks = s.tasks.map { it.copy(link = "https://tracker.example.com/browse/KITE-12") },
            ticketLinks = mapOf("KITE-14" to "https://tracker.example.com/browse/KITE-14"),
        )
        val line = changesPage(withLinks, "acme/api#2", Changes.Files(emptyList()), now = Fixture.now)!!.ticket!!
        assertEquals(KeyLink("KITE-12", Place.Task("KITE-12"), "https://tracker.example.com/browse/KITE-12"), line.key)
        assertEquals("Seeking in the player", line.title)
        assertEquals(listOf(KeyLink("KITE-14", null, "https://tracker.example.com/browse/KITE-14")), line.also)
        val other = changesPage(withLinks, "acme/api#5", Changes.Files(emptyList()), now = Fixture.now)!!.ticket!!
        assertEquals(KeyLink("LOOM-3", null, ""), other.key)
        assertEquals("", other.title)
        assertNull(changesPage(withLinks, "acme/web#3", Changes.Files(emptyList()), now = Fixture.now)!!.ticket)
    }

    @Test
    fun `the tracker's links of tickets that are no task are read`() {
        val read = Fixture.changed { it.with("ticketLinks", json("""{"OPS-3":"https://tracker.example.com/browse/OPS-3","BAD":7}""")) }
        assertEquals(mapOf("OPS-3" to "https://tracker.example.com/browse/OPS-3"), read.ticketLinks)
    }
}
