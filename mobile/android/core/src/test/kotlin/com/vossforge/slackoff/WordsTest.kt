// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Moment
import com.vossforge.slackoff.model.Words
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

class WordsTest {
    private val now = Instant.parse("2026-03-10T12:00:00Z")

    private fun moment(text: String) = checkNotNull(Moment.of(text))

    @Test
    fun spans() {
        assertEquals("a moment", Words.span("2026-03-10T11:59:30Z", now))
        assertEquals("1 min", Words.span("2026-03-10T11:59:00Z", now))
        assertEquals("45 min", Words.span("2026-03-10T11:15:00Z", now))
        assertEquals("1 hour", Words.span("2026-03-10T11:00:00Z", now))
        assertEquals("5 hours", Words.span("2026-03-10T06:10:00Z", now))
        assertEquals("1 day", Words.span("2026-03-09T12:00:00Z", now))
        assertEquals("9 days", Words.span("2026-03-01T12:00:00Z", now))
    }

    @Test
    fun ago() {
        assertEquals("", Words.ago("", now))
        assertEquals("", Words.ago("not a time", now))
        assertEquals("the clock of the server may be a little ahead", "just now", Words.ago("2026-03-10T12:00:20Z", now))
        assertEquals("5 min ago", Words.ago("2026-03-10T11:55:00Z", now))
        assertEquals("in 2 days", Words.ago("2026-03-12T12:00:00Z", now))
    }

    @Test
    fun `times with a fraction and an offset`() {
        assertEquals(now.plusMillis(500), Words.instant("2026-03-10T12:00:00.5Z"))
        assertEquals(now.plusMillis(250), Words.instant("2026-03-10T14:00:00.250+02:00"))
        assertNull(Words.instant("2026-03-10T12:00:00.Z"))
    }

    @Test
    fun `moments less than a millisecond apart are ordered`() {
        val a = moment("2026-03-10T12:00:00.763537Z")
        val b = moment("2026-03-10T12:00:00.763538Z")
        assertEquals(a.milliseconds, b.milliseconds)
        assertEquals(537_000, a.rest)
        assertTrue(a < b)
        assertTrue(moment("2026-03-10T12:00:00Z") < a)
    }
}
