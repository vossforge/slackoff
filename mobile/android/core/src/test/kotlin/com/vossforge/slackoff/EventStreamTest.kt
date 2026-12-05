// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package com.vossforge.slackoff

import com.vossforge.slackoff.net.EventStreamParser
import com.vossforge.slackoff.net.ServerEvent
import org.junit.Assert.assertEquals
import org.junit.Test

class EventStreamTest {
    /** The events a parser finds in a stream, read the way the app reads it: line by line. */
    private fun events(stream: String) = EventStreamParser().let { parser -> stream.split("\n").mapNotNull { parser.take(it.removeSuffix("\r")) } }

    @Test
    fun `events as the server writes them`() {
        assertEquals(
            listOf(ServerEvent("snapshot", """{"a":1}"""), ServerEvent("snapshot", """{"a":2}""")),
            events("retry: 5000\n\nevent: snapshot\ndata: {\"a\":1}\n\n: still here\n\nevent: snapshot\ndata: {\"a\":2}\n\n"),
        )
    }

    @Test
    fun `an event ends with its empty line`() {
        assertEquals(
            "an event without its empty line has not ended yet",
            listOf(ServerEvent("snapshot", "one\ntwo")),
            events("event: snapshot\r\ndata: one\r\ndata: two\r\n\r\ndata: later"),
        )
    }

    @Test
    fun `an event without a name is a message`() {
        assertEquals(
            "a name with no data sends nothing and does not stick to the next event",
            listOf(ServerEvent("message", "x"), ServerEvent("message", "y")),
            events("data:x\n\nevent: named\n\ndata: y\n\n"),
        )
    }
}
