// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The server's stream of events, read line by line: "event:" names what
// follows, "data:" carries it, an empty line ends it. Lines that start with
// a colon only say that the server is still there.

package com.vossforge.slackoff.net

data class ServerEvent(val name: String, val data: String)

class EventStreamParser {
    private var name = ""
    private val data = mutableListOf<String>()

    /** Takes the next line of the stream, without its line end; an empty one completes an event. */
    fun take(line: String): ServerEvent? {
        if (line.isEmpty()) {
            val event = if (data.isEmpty()) null else ServerEvent(name.ifEmpty { "message" }, data.joinToString("\n"))
            name = ""
            data.clear()
            return event
        }
        if (line.startsWith(":")) return null
        val field = line.substringBefore(":")
        val value = line.substringAfter(":", "").removePrefix(" ")
        when (field) {
            "event" -> name = value
            "data" -> data += value
            // "retry" and "id" mean nothing here: the app reconnects by its own clock
        }
        return null
    }
}
