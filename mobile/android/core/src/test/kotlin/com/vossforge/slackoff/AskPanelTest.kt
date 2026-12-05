// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The question about a page asked from that page, and the assistant's skills,
// in the words of the browser client.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.AskPanel
import com.vossforge.slackoff.model.Knowledge
import com.vossforge.slackoff.model.SkillRow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AskPanelTest {
    @Test
    fun `a page is asked about from that page`() {
        val home = AskPanel(Fixture.snapshot, "home")
        assertTrue(home.shown)
        assertEquals("Ask the assistant", home.title)
        assertEquals("Ask about your work or about this app", home.placeholder("general"))
        assertNull(home.action("general", "  "))
        assertEquals(Action("ask", scope = "general", page = "Home", text = "What is this?"), home.action("general", " What is this? "))
        assertEquals("My pull requests", AskPanel(Fixture.snapshot, "pulls").action("general", "x")?.page)
        assertEquals(listOf("Home", "My pull requests", "Projects", "Errors", "Team", "System"), AskPanel.NAMES.values.toList())
        assertFalse("the assistant's own page has its chat", AskPanel(Fixture.snapshot, "assistant").shown)
        assertFalse(AskPanel(Fixture.snapshot, "task").shown)
    }

    @Test
    fun `the app is changed from inside only where it can be`() {
        val own = AskPanel(Fixture.ownData, "system")
        assertEquals(listOf("general" to "Ask about work", "app" to "Change this app"), own.scopes)
        assertEquals("What should be different in this app?", own.placeholder("app"))
        assertEquals(Action("ask", scope = "app", page = "System", text = "Bigger buttons"), own.action("app", "Bigger buttons"))
        val demo = AskPanel(Fixture.snapshot, "system")
        if (demo.scopes.isEmpty()) assertEquals("general", demo.action("app", "x")?.scope)
    }

    @Test
    fun `skills start at once, on words, or on a record`() {
        val skills = Fixture.ownData.setup.skills.map(::SkillRow)
        assertEquals(listOf("work", "work", "file", "text", "text"), skills.map { it.needs })
        assertEquals(Action("ask", scope = "general", page = "Assistant", skill = "next", text = "What to do next"), skills[0].action())
        val proofread = skills[4]
        assertEquals("Paste your text.", proofread.asks)
        assertNull(proofread.action("  "))
        assertEquals(Action("ask", scope = "general", page = "Assistant", skill = "proofread", text = "Proofread:\n\nHello"), proofread.action(" Hello "))
        assertEquals("Write or paste the text first", SkillRow.EMPTY)
        assertEquals("The answer comes in the chat below. What you write here goes to the assistant's provider.", SkillRow.NOTE)
        val meeting = skills[2]
        assertEquals(".vtt,.srt,.txt,.md,text/*", meeting.takes)
        assertEquals(
            Action(
                "ask", scope = "general", page = "Assistant", skill = "meeting",
                text = "Read the meeting record “standup.vtt”. It is in the folder “k9” of what I gave you to know. In the record I am “Sam”.",
            ),
            meeting.record(Knowledge.Archive("k9", "standup.vtt", 1, 100, 0, ""), " Sam "),
        )
    }
}
