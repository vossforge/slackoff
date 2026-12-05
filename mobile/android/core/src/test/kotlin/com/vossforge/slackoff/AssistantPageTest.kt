// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The assistant's own page says what the browser client says for the same
// snapshot: what runs, what waits and what it used.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.AssistantPage
import com.vossforge.slackoff.model.assistantPage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AssistantPageTest {
    @Test
    fun `what runs, what waits and what it cost`() {
        val page = assistantPage(Fixture.snapshot, Fixture.now)
        assertEquals(listOf("Testing the guest form with emoji in every field", "Fixing your note in the tokenizer"), page.working.map { it.text })
        assertEquals("LAN-211", page.working[0].task)
        assertEquals("14 min", page.working[0].note)
        assertEquals(Action("assistant.stop", id = "task:LAN-211"), page.working[0].action)
        assertEquals(listOf("Now", "In the background"), page.queue.map { it.note })
        assertEquals(Action("queue.remove", task = "LAN-221", text = "Synonyms: carry on once you answer"), page.queue[1].action)
        assertEquals("184k tokens used today", page.usedToday)
        assertEquals(
            listOf(
                AssistantPage.Limit("This 5-hour window", 62, full = false, resets = "starts again in 1 hour"),
                AssistantPage.Limit("This week", 31, full = false, resets = "starts again in 2 days"),
            ),
            page.limits,
        )
        assertFalse(page.noLimits)
        assertEquals(
            listOf(
                "Started fixing your note in the tokenizer", "Testing the guest form with emoji in every field",
                "A second model reviewed saved cards and found nothing to gloat about",
            ),
            page.done.map { it.text },
        )
        assertEquals("3 hours ago", page.done[2].note)
        assertNull("what is done is only read", page.done[0].action)
    }

    @Test
    fun `a full limit is marked and old work is left out`() {
        val busy = Fixture.changed { tree ->
            tree.with("usage", json("""{"today": 1250000, "limits": [{"name": "This week", "used": 91, "resets": null}]}"""))
                .inside("assistant") {
                    it.with("agents", json("""[{"id": "bg1", "text": "Reading the logs", "task": "", "since": "2026-12-04T18:52:50Z", "about": "Why the build is slow"}]"""))
                }
        }
        val later = assistantPage(busy, Fixture.now.plusSeconds(22 * 3600))
        assertEquals("1.2M tokens used today", later.usedToday)
        assertEquals(listOf(AssistantPage.Limit("This week", 91, full = true, resets = "")), later.limits)
        assertEquals("Why the build is slow · Reading the logs", later.working[0].text)
        assertEquals("only the last 24 hours", 2, later.done.size)

        val quiet = assistantPage(Fixture.changed { it.with("usage", json("""{"today": 0, "limits": []}""")).with("queue", json("[]")) }, Fixture.now)
        assertEquals("", quiet.usedToday)
        assertEquals(emptyList<AssistantPage.Row>(), quiet.queue)
        val unlimited = assistantPage(Fixture.changed { it.with("usage", json("""{"today": 900, "limits": []}""")) }, Fixture.now)
        assertEquals("900 tokens used today", unlimited.usedToday)
        assertTrue(unlimited.noLimits)
    }
}
