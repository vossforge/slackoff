// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A conversation with the assistant says what the browser client says for
// the same data.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Attached
import com.vossforge.slackoff.model.ChatLine
import com.vossforge.slackoff.model.Conversation
import com.vossforge.slackoff.model.Conversation.Said
import com.vossforge.slackoff.model.Pending
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.model.chatPage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.ZoneOffset

class ChatPageTest {
    private val utc = ZoneOffset.UTC
    private val now = checkNotNull(Words.instant("2026-12-04T20:00:00Z"))

    @Test
    fun `the whole answer is shown unless the owner chose short ones`() {
        val full = chatPage(Fixture.taskTalk, now = now, zone = utc)
        val answers = full.lines.filterIsInstance<ChatLine.Answer>()
        assertTrue(answers.isNotEmpty())
        answers.forEach { assertEquals("by default there is no fold", "", it.rest) }
        val short = chatPage(Fixture.taskTalk, now = now, zone = utc, full = false).lines.filterIsInstance<ChatLine.Answer>()
        assertEquals(answers.size, short.size)
        answers.zip(short).forEach { (whole, cut) ->
            assertEquals("nothing of the answer is lost", whole.text, if (cut.rest.isEmpty()) cut.text else cut.text + "\n\n" + cut.rest)
        }
    }

    @Test
    fun `a conversation is told day by day`() {
        val page = chatPage(Fixture.taskTalk, now = now, zone = utc)
        assertEquals(7, page.lines.size)
        assertEquals(ChatLine.Day("1 Dec"), page.lines[0])
        assertEquals(ChatLine.Mine("", "Start with a plan.", "19:55"), page.lines[1])
        val answer = page.lines[2] as ChatLine.Answer // the assistant's answer comes next
        assertEquals("Took 3 steps", answer.took)
        assertEquals(listOf("Read the ticket", "Read the payment provider note", "Looked at the existing payment code"), answer.steps)
        assertTrue(answer.text.startsWith("The plan is ready: keep cards as provider tokens"))
        assertEquals("19:55", answer.note)
        assertEquals(ChatLine.Mine("", "Go ahead.", "19:55"), page.lines[3])
        assertEquals("the day is named once, when it changes", ChatLine.Day("Today"), page.lines[4])
        assertEquals(ChatLine.Event("Tests finished: 42 passed. · 15:55"), page.lines[5])
        assertFalse(page.working)
        assertFalse(page.empty)

        val yesterday = chatPage(Fixture.talk, now = now, zone = utc)
        assertEquals(ChatLine.Day("Yesterday"), yesterday.lines.first())
        assertEquals("Took 1 step", (yesterday.lines[2] as ChatLine.Answer).took)

        assertTrue(chatPage(null, now = now).empty)
        assertEquals("only the last turns are shown", 3, chatPage(Fixture.taskTalk, now = now, zone = utc, last = 2).lines.size)
    }

    @Test
    fun `what was quoted is set apart and the cost is said`() {
        val talk = Conversation(
            state = "working",
            turns = listOf(
                Said("owner", "> form.ts, line 14: timer = window.setTimeout\n> second line\nWhy wait?", "2026-12-04T19:00:00Z", files = listOf(Attached("f1", "picture", "shot.png"))),
                Said("assistant", "Because.", "2026-12-04T19:01:00Z", tokens = 1840),
                Said("assistant", "Yes.", "2026-12-04T19:02:00Z", tokens = 310),
            ),
        )
        val page = chatPage(talk, now = now, zone = utc)
        assertEquals(ChatLine.Mine("form.ts, line 14: timer = window.setTimeout\nsecond line", "Why wait?", "19:00", listOf(Attached("f1", "picture", "shot.png"))), page.lines[1])
        assertEquals(ChatLine.Answer("", emptyList(), "Because.", "19:01 · 1.8k tokens"), page.lines[2])
        assertEquals(ChatLine.Answer("", emptyList(), "Yes.", "19:02 · 310 tokens"), page.lines[3])
        assertTrue(page.working)
    }

    @Test
    fun `a message on its way is shown until the conversation has it`() {
        val sent = Pending("general", "And the promo codes?", now.minusSeconds(20))
        val page = chatPage(Fixture.talk, listOf(sent), now, utc)
        assertEquals(ChatLine.Mine("", "And the promo codes?", "sending…"), page.lines.last())

        val read = Fixture.talk.copy(turns = Fixture.talk.turns + Said("owner", "And the promo codes?", "2026-12-04T19:59:41Z"))
        assertTrue(sent.seen(read))
        assertEquals("it is not shown twice", ChatLine.Mine("", "And the promo codes?", "19:59"), chatPage(read, listOf(sent), now, utc).lines.last())

        val before = Fixture.talk.copy(turns = Fixture.talk.turns + Said("owner", "And the promo codes?", "2026-12-03T10:00:00Z"))
        assertFalse("the same words said a day earlier are another message", sent.seen(before))

        val lost = Pending("general", "Hello?", now.minusSeconds(16 * 60))
        assertEquals("after a quarter of an hour it is not on its way any more", 3, chatPage(Fixture.talk, listOf(lost), now, utc).lines.size)
    }
}
