// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A conversation with the assistant as the server gives it at
// `api/conversation` (and, for a task, inside `api/task`), and the same
// conversation as the words a page shows.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import java.time.Duration
import java.time.Instant
import java.time.ZoneId

/**
 * @property state idle, working or done.
 * @property background work handed to background agents that has not reported yet; the conversation stays free meanwhile.
 */
data class Conversation(val name: String = "", val state: String = "", val turns: List<Said> = emptyList(), val background: List<Agent> = emptyList()) {
    /**
     * @property role owner, assistant or event.
     * @property tokens what an answer cost, where the agent says so.
     * @property files how many files the owner sent with the message.
     */
    data class Said(val role: String, val text: String, val time: String, val steps: List<String> = emptyList(), val tokens: Int = 0, val files: Int = 0)

    val working get() = state == "working"

    /** Something is still being done for it: the page asks again soon. */
    val busy get() = working || background.isNotEmpty()

    companion object {
        /** Null for an answer that is no conversation: it names neither turns nor a state. */
        internal fun of(o: JsonObject): Conversation? {
            if ("turns" !in o && "state" !in o) return null
            return Conversation(
                name = o.text("name"),
                state = o.text("state"),
                turns = o.list("turns") { t ->
                    Said(t.text("role"), t.text("text"), t.text("time"), t.list("steps") { it.text("text") }, t.number("tokens"), (t["files"] as? JsonArray)?.size ?: 0)
                },
                background = o.list("background", JsonObject::agent),
            )
        }

        /** The conversation in what `api/task` says about one task beyond the snapshot; null when it names none. */
        internal fun ofTask(o: JsonObject): Conversation? = if ("conversation" in o) of(o.part("conversation")) ?: Conversation() else null
    }
}

/** A message the owner sent that the server has not read back yet. */
data class Pending(val scope: String, val text: String, val at: Instant) {
    /** The conversation has it: an owner's turn with the same words, said no earlier than a minute before it was sent. */
    fun seen(conversation: Conversation?): Boolean = conversation?.turns.orEmpty().any { turn ->
        turn.role == "owner" && turn.text == text && Words.instant(turn.time)?.let { it >= at.minusSeconds(60) } ?: false
    }

    companion object {
        /** After this long a message that was never read back is not shown as on its way any more. */
        val keptFor: Duration = Duration.ofMinutes(15)
    }
}

/** One thing a conversation shows. */
sealed interface ChatLine {
    /** "Today", "Yesterday" or the date, whenever the day changes. */
    data class Day(val name: String) : ChatLine

    /** The owner's message; what was quoted from a page is set apart from the owner's own words. */
    data class Mine(val quote: String, val text: String, val note: String) : ChatLine

    /** Something that happened, said in one line. */
    data class Event(val text: String) : ChatLine

    /** The assistant's answer, with what it did to get there. */
    data class Answer(val took: String, val steps: List<String>, val text: String, val note: String) : ChatLine
}

/**
 * A conversation as a page shows it.
 *
 * @property working the assistant is answering right now.
 */
data class ChatPage(val lines: List<ChatLine> = emptyList(), val background: List<Running> = emptyList(), val working: Boolean = false) {
    data class Running(val id: String, val about: String, val text: String)

    /** Nothing was said yet and nothing is on its way. */
    val empty get() = lines.isEmpty()

    /** The newest thing on the page, so that the page follows it. */
    val count get() = lines.size + background.size + if (working) 1 else 0

    companion object {
        /** The lines that start with "> " at the top of a message are what the owner quoted; the rest are the owner's words. */
        fun ownWords(text: String): Pair<String, String> {
            val lines = text.split("\n")
            val quoted = lines.takeWhile { it.startsWith("> ") }
            return quoted.joinToString("\n") { it.drop(2) } to lines.drop(quoted.size).joinToString("\n").trim()
        }
    }
}

/** The last turns of a conversation, with the owner's messages that are still on their way after them. */
fun chatPage(c: Conversation?, pending: List<Pending> = emptyList(), now: Instant, zone: ZoneId = ZoneId.systemDefault(), last: Int = 30): ChatPage {
    fun mine(text: String, note: String) = ChatPage.ownWords(text).let { (quote, words) -> ChatLine.Mine(quote, words, note) }

    val lines = mutableListOf<ChatLine>()
    var shownDay = ""
    for (turn in c?.turns.orEmpty().takeLast(last)) {
        val day = Words.dayName(turn.time, now, zone)
        if (day.isNotEmpty() && day != shownDay) {
            shownDay = day
            lines += ChatLine.Day(day)
        }
        val clock = Words.clock(turn.time, zone)
        lines += when (turn.role) {
            "owner" -> mine(turn.text, (if (turn.files == 0) "" else Words.plural(turn.files, "1 file", "${turn.files} files") + " · ") + clock)
            "event" -> ChatLine.Event(turn.text + " · " + clock)
            else -> {
                val n = turn.steps.size
                val tokens = if (turn.tokens == 0) "" else " · " + (if (turn.tokens >= 1000) Words.oneDecimal(turn.tokens / 1000.0) + "k" else turn.tokens.toString()) + " tokens"
                ChatLine.Answer(if (n == 0) "" else Words.plural(n, "Took 1 step", "Took $n steps"), turn.steps, turn.text, clock + tokens)
            }
        }
    }
    lines += pending.filter { !it.seen(c) && Duration.between(it.at, now) <= Pending.keptFor }.map { mine(it.text, "sending…") }
    return ChatPage(lines, c?.background.orEmpty().map { ChatPage.Running(it.id, it.about, it.text) }, c?.working ?: false)
}
