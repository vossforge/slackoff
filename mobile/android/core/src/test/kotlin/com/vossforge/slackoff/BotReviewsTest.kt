// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A bot's approval or ask for changes is no person's review: the page shows
// it apart and quietly, never as "Approved". The bots are made up.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.changesPage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class BotReviewsTest {
    private val id = "lantern/api#398"
    private fun with(bots: String) = Fixture.changed { tree ->
        tree.having("pullRequests", id) { it.with("bots", json(bots)).with("state", "published") }
    }

    @Test
    fun `a bot's approval and ask for changes stand apart, quietly`() {
        val s = with("""[{"person":"review-bot[bot]","verdict":"approved"},{"person":"lint-bot[bot]","verdict":"changes"},{"person":"note-bot[bot]","verdict":"commented"}]""")
        val page = checkNotNull(changesPage(s, id, null, now = Fixture.now))
        assertEquals("Bots: review-bot[bot] approved, lint-bot[bot] asked for changes · not a person's review", page.bots)
        assertFalse(page.reviewers.contains("bot"))
        assertEquals("Open", page.badge)
    }

    @Test
    fun `no bot, or only a bot's comment, says nothing`() {
        assertEquals("", checkNotNull(changesPage(with("[]"), id, null, now = Fixture.now)).bots)
        assertEquals("", checkNotNull(changesPage(with("""[{"person":"note-bot[bot]","verdict":"commented"}]"""), id, null, now = Fixture.now)).bots)
    }
}
