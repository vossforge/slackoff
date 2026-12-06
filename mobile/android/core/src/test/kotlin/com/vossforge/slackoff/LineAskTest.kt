// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A question about a line is quoted and found again under the line as the
// browser client does it (web/testdata/lineask.mjs).

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Conversation
import com.vossforge.slackoff.model.LineAsk
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

class LineAskTest {
    private val now = Instant.parse("2026-12-01T10:05:00Z")
    private val t0 = "2026-12-01T10:00:00Z"

    @Test
    fun `a question is the line quoted, then the words`() {
        assertEquals("> src/cart.ts, line 12:", LineAsk.head("src/cart.ts", 12, "new"))
        assertEquals("> src/cart.ts, removed line 3:", LineAsk.head("src/cart.ts", 3, "old"))
        assertEquals("> src/cart.ts, line 12: total += tax\nWhy here?", LineAsk.quote("src/cart.ts", 12, "new", "  total += tax  ", "Why here?"))
        assertEquals("pr:lantern/web#388", LineAsk.scope("lantern/web#388"))
    }

    @Test
    fun `each question about a line stands with its answer`() {
        val talk = Conversation(
            state = "working",
            turns = listOf(
                Conversation.Said("owner", "> src/cart.ts, line 12: total += tax\nWhy here?", t0),
                Conversation.Said("event", "Reading", t0),
                Conversation.Said("assistant", "Because the tax is added once.", t0),
                Conversation.Said("owner", "> src/cart.ts, line 120: x\nAnd this?", t0),
                Conversation.Said("owner", "> src/cart.ts, line 12: total += tax\nIs it rounded?", t0),
            ),
        )
        val asks = LineAsk.asks(talk, listOf("> src/cart.ts, line 12: total += tax\nThird?"), "src/cart.ts", 12, "new", now)
        assertEquals("line 12, not line 120", listOf("Why here?", "Is it rounded?", "Third?"), asks.map { it.question })
        assertEquals("Because the tax is added once.", asks[0].answer)
        assertEquals("5 min ago", asks[0].whenAsked)
        assertTrue(asks[1].waiting && !asks[1].sending)
        assertEquals("The assistant is answering…", asks[1].status)
        assertTrue(asks[2].sending)
        assertEquals("Sending…", asks[2].status)
        assertEquals("a removed line 12 is another line", 0, LineAsk.asks(talk, emptyList(), "src/cart.ts", 12, "old", now).size)
        assertEquals("No answer yet.", LineAsk.asks(talk.copy(state = "idle"), emptyList(), "src/cart.ts", 12, "new", now)[1].status)
    }
}
