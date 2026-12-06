// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package com.vossforge.slackoff

import com.vossforge.slackoff.model.ProjectPage
import com.vossforge.slackoff.model.Reading
import com.vossforge.slackoff.model.errorsPage
import com.vossforge.slackoff.model.homePage
import com.vossforge.slackoff.model.projectPage
import com.vossforge.slackoff.model.pullsPage
import kotlinx.serialization.json.JsonArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** A refresh shows what was read before at once; each block still being read says so quietly, and fills when its read lands. */
class ReadingTest {
    private fun reading(vararg blocks: String) = Fixture.changed { it.with("reading", json(blocks.joinToString(",", "{", "}") { b -> "\"$b\": true" })) }

    @Test
    fun `each block being read says so beside what was read before`() {
        val s = reading("code", "tracker", "alerts")
        assertEquals(Reading(code = true, tracker = true, alerts = true), s.reading)
        val home = homePage(s, Fixture.now)
        assertEquals("Reading…", home.chatLook?.text)
        assertTrue(home.chatLook!!.looking)
        val mine = home.sections.first { it.title == "My pull requests" }
        assertTrue("the pull requests read before are shown, and marked", mine.reading && mine.cards.isNotEmpty())
        assertFalse("the chat is not read: no mark", home.sections.first { it.title == "Colleagues ask" }.reading)
        assertTrue(pullsPage(s, Fixture.now).summary.endsWith(Reading.MARK))
        assertTrue(errorsPage(s, now = Fixture.now).note.endsWith(Reading.MARK))
        assertTrue(ProjectPage.READING_TRACKER in projectPage(s, "checkout", Fixture.now)!!.facts)
    }

    @Test
    fun `a block that has nothing yet waits for its read instead of saying nothing needs you`() {
        val empty = Fixture.changed { tree ->
            tree.with("pullRequests", JsonArray(emptyList())).with("reviewRequests", JsonArray(emptyList()))
                .inside("chat") { it.with("items", JsonArray(emptyList())) }
                .with("reading", json("""{"code": true, "chat": true}"""))
        }
        val home = homePage(empty, Fixture.now)
        assertNull("nothing is said to need the owner while blocks are read", home.nothing)
        assertTrue(home.sections.any { it.title == "Colleagues ask" && it.reading && it.cards.isEmpty() })
        assertEquals("Reading your pull requests…", pullsPage(empty, Fixture.now).nothing)
    }

    @Test
    fun `when every read has landed no block says reading`() {
        val home = homePage(Fixture.snapshot, Fixture.now)
        assertTrue(home.sections.none { it.reading })
        assertFalse(home.chatLook!!.looking)
        assertFalse(errorsPage(Fixture.snapshot, now = Fixture.now).note.endsWith(Reading.MARK))
        assertFalse(ProjectPage.READING_TRACKER in projectPage(Fixture.snapshot, "checkout", Fixture.now)!!.facts)
    }
}
