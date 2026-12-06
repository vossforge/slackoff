// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A waiting chat message as it was written and the messages around it: its
// thread, or the latest of its conversation. Read from the chat when the
// owner opens the message, and kept only while the app runs.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.JsonObject

/** One message of the conversation, its text exactly as written. [isThis] is the message that waits for the owner. */
data class ChatMessage(val who: String, val mine: Boolean, val isThis: Boolean, val time: String, val text: String)

/** The messages around one waiting message, oldest first. [reading] while the server still reads them. */
data class ChatContext(val id: String, val reading: Boolean, val error: String, val thread: Boolean, val messages: List<ChatMessage>) {
    companion object {
        /** Null for an answer that is not one. */
        internal fun of(o: JsonObject): ChatContext? = if ("messages" in o) {
            ChatContext(
                o.text("id"), o.flag("reading"), o.text("error"), o.flag("thread"),
                o.list("messages") { ChatMessage(it.text("who"), it.flag("mine"), it.flag("this"), it.text("time"), it.text("text")) },
            )
        } else {
            null
        }
    }
}

/** The conversation around a message, as far as the phone has it. */
sealed interface ChatRead {
    data object Reading : ChatRead

    data object Failed : ChatRead

    data class Read(val context: ChatContext) : ChatRead

    companion object {
        const val TITLE = "The conversation"
        const val READING = "Reading…"
        const val FAILED = "Could not read the conversation."
        const val AGAIN = "Try again"
    }
}
