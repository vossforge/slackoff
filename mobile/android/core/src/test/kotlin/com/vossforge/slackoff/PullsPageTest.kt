// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// "My pull requests" says what the browser client says for the same snapshot.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.KeyLink
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.PullRow
import com.vossforge.slackoff.model.PullsPage
import com.vossforge.slackoff.model.mergeOffer
import com.vossforge.slackoff.model.pullsPage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PullsPageTest {
    private val page = pullsPage(Fixture.snapshot, Fixture.now)

    @Test
    fun `the open ones stand by what happens next`() {
        assertEquals("5 of 10 wait for you. The rest is with reviewers or the assistant.", page.summary)
        assertNull(page.nothing)
        assertEquals(
            listOf(
                "Failing checks or a conflict", "Needs you", "Ready to merge", "Waiting for others", "The assistant is on it", "Local, not published yet",
                "Asked for your review",
            ),
            page.groups.map { it.title },
        )
        assertEquals(
            listOf(
                listOf("lantern/api#398"),
                listOf("lantern/api@agent/LAN-204-saved-cards", "lantern/docs@agent/LAN-204-saved-cards", "lantern/web#388"),
                listOf("lantern/api#405"),
                listOf("lantern/docs#77", "lantern/api#412"),
                listOf("lantern/web@agent/LAN-211-guest-checkout", "lantern/search@agent/LAN-219-typos"),
                listOf("lantern/search@agent/LAN-221-synonyms"),
                listOf("review:rr2"),
            ),
            page.groups.map { group -> group.rows.map { it.id } },
        )
        assertEquals("what needs the owner is open from the start", listOf(true, true, true, false, false, false, true), page.groups.map { it.open })
        assertEquals(listOf("waits for you", "waits for you", "waits for you", "", "", "", "waits for you"), page.groups.map { it.note })
        assertEquals(listOf(true, false, false, false, false, false, false), page.groups.map { it.wrong })
        assertFalse("what is merged is not listed", page.groups.flatMap { it.rows }.any { it.id == "lantern/web#371" })
    }

    @Test
    fun `a row says what it is, where it lives and what happens next`() {
        assertEquals(
            PullRow(
                "lantern/api#405", "Fix the one-cent bug accounting found", badge = "Approved", checks = "✓ checks passed",
                facts = listOf("lantern/api #405", "code", "updated 1 day ago"), next = "Approved; ready to merge · Mira Okafor approved",
                to = Place.Changes("lantern/api#405"), out = "https://code.example.test/lantern/api/pull/405",
                keys = listOf(KeyLink("LAN-187", Place.Task("LAN-187"), "https://tracker.example.test/LAN-187")),
                // ready to merge: its button is on the row, the one the page of the pull request has
                merge = Fixture.snapshot.mergeOffer(Fixture.snapshot.pullRequests.single { it.id == "lantern/api#405" }),
            ),
            page.groups[2].rows[0],
        )
        val failing = page.groups[0].rows[0]
        assertEquals("✕ checks failing", failing.checks)
        assertTrue(failing.checksFail)
        assertTrue(failing.wrong)
        assertEquals("Checks are failing · Jonas Weber has not answered", failing.next)
        val branch = page.groups[1].rows[0]
        assertEquals("Local", branch.badge)
        assertEquals("a local branch has no checks to speak of", "", branch.checks)
        assertEquals(listOf("lantern/api · local branch", "code", "updated 3 hours ago"), branch.facts)
        assertEquals("the key leads to its task", Place.Task("LAN-204"), branch.keys.single().to)
        assertEquals("Reply to Priya Raman · 6 hours · Tomas Lind has not answered, Priya Raman commented", page.groups[1].rows[2].next)
        assertEquals(
            PullRow(
                "review:rr2", "Skeleton loaders instead of the eternal spinner",
                facts = listOf("Elif Kaya", "lantern/web #392", "main ← grid-skeletons", "asked 3 hours ago"), next = "not started", to = Place.Review("rr2"), out = "https://code.example.test/lantern/web/pull/392",
            ),
            page.groups[6].rows[0],
        )
    }

    @Test
    fun `what to be careful about is said`() {
        val other = pullsPage(Fixture.changed { tree -> tree.at("pullRequests", 3) { it.with("base", "release").with("baseWarning", "the base branch is gone") } }, Fixture.now)
        assertEquals(listOf("merges into release", "the base branch is gone"), other.groups[2].rows[0].warnings)

        val empty = pullsPage(Fixture.changed { it.with("pullRequests", json("[]")).with("reviewRequests", json("[]")) }, Fixture.now)
        assertEquals("No open pull requests and nobody is asking for your review.", empty.nothing)
        assertEquals("", empty.summary)
        assertEquals("pull requests that were not read are not shown", PullsPage(), pullsPage(Fixture.own, Fixture.now))
    }

    @Test
    fun `the ones closed lately come last, folded, each with why`() {
        val closed = Fixture.changed { tree ->
            tree.with(
                "closedPulls",
                json(
                    """[{"id":"lantern/api#401","task":"LAN-176","number":401,"title":"Send the confirmation twice","repo":"lantern/api","state":"closed","host":"GitHub",
                    "reviewers":[],"link":"https://code.example.test/lantern/api/pull/401","closeReason":"Replaced by #398","closedAt":"${Fixture.snapshot.fetchedAt}"}]""",
                ),
            )
        }
        val last = pullsPage(closed, Fixture.now).groups.last()
        assertEquals("Closed lately", last.title)
        assertFalse("closed ones wait for nobody", last.open)
        val row = last.rows.single()
        assertEquals("Closed", row.badge)
        assertEquals("Closed: Replaced by #398", row.next)
        assertEquals("lantern/api #401", row.facts[0])
        assertTrue(row.facts.toString(), row.facts[1].startsWith("closed "))
        assertNull("there is no page for a closed one in the app", row.to)
        assertEquals("https://code.example.test/lantern/api/pull/401", row.out)
        assertTrue("none closed, no group", pullsPage(Fixture.snapshot, Fixture.now).groups.none { it.title == "Closed lately" })
    }

    @Test
    fun `a review asked of the owner's team waits apart and quietly, and a failed read says so`() {
        val asked = Fixture.changed { tree ->
            val requests = tree["reviewRequests"] as kotlinx.serialization.json.JsonArray
            val first = requests[0] as kotlinx.serialization.json.JsonObject
            tree.with("reviewRequests", kotlinx.serialization.json.JsonArray(listOf(first.with("forTeam", kotlinx.serialization.json.JsonPrimitive(true))) + requests.drop(1)))
                .with("codeHost", json("""{"asked":"The reviews asked of you could not be read from GitHub this time."}"""))
        }
        assertTrue(asked.reviewRequests[0].forTeam)
        val page = pullsPage(asked, Fixture.now)
        val team = page.groups.single { it.title == "Asked of your team" }
        assertEquals("your team", team.note)
        assertFalse("it waits for nobody in particular", team.open)
        val row = team.rows.single()
        assertTrue(row.facts.toString(), row.facts.any { it.startsWith("asked of your team ") })
        assertTrue(page.groups.none { g -> g.title == "Asked for your review" && g.rows.any { it.id == row.id } })
        assertEquals("The reviews asked of you could not be read from GitHub this time.", page.asked)
        assertEquals("1 asked of your team · The reviews asked of you could not be read from GitHub this time.", com.vossforge.slackoff.model.askedLine(asked))
        assertEquals("", com.vossforge.slackoff.model.askedLine(Fixture.snapshot))
    }
}
