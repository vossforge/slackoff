// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A conversation with the assistant as the server gives it at
// `api/conversation` (and, for a task, inside `api/task`), and the same
// conversation as the words a page shows.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.JsonObject
import java.time.Duration
import java.time.Instant
import java.time.ZoneId

/**
 * @property state idle, working or done.
 * @property background work handed to background agents that has not reported yet; the conversation stays free meanwhile.
 */
data class Conversation(
    val name: String = "",
    val state: String = "",
    val turns: List<Said> = emptyList(),
    val background: List<Agent> = emptyList(),
    /** The whole ticket of a task, as `api/task` gives it beside the conversation; null when there is none to read. */
    val ticket: Ticket? = null,
) {
    /**
     * @property role owner, assistant or event.
     * @property tokens what an answer cost, where the agent says so.
     * @property files what the owner sent with the message.
     */
    data class Said(val role: String, val text: String, val time: String, val steps: List<String> = emptyList(), val tokens: Int = 0, val files: List<Attached> = emptyList())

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
                    Said(t.text("role"), t.text("text"), t.text("time"), t.list("steps") { it.text("text") }, t.number("tokens"), t.list("files", Attached::of))
                },
                background = o.list("background", JsonObject::agent),
            )
        }

        /** The conversation in what `api/task` says about one task beyond the snapshot; null when it names none. */
        internal fun ofTask(o: JsonObject): Conversation? =
            if ("conversation" in o) (of(o.part("conversation")) ?: Conversation()).copy(ticket = (o["ticket"] as? JsonObject)?.let(Ticket::of)) else null
    }
}

/**
 * A picture, a voice message or a video sent with a message, as the app took it.
 *
 * @property kind picture, voice or video.
 * @property seconds how long a recording is.
 * @property stills how many pictures of a video the assistant gets.
 * @property text the words heard in a recording.
 */
data class Attached(val id: String, val kind: String, val name: String = "", val seconds: Int = 0, val stills: Int = 0, val text: String = "") {
    companion object {
        internal fun of(o: JsonObject) = Attached(o.text("id"), o.text("kind"), o.text("name"), o.number("seconds"), o.number("stills"), o.text("text"))
    }
}

/**
 * A task's ticket as the tracker has it.
 *
 * @property short the ticket in a few lines, when the assistant wrote them.
 */
data class Ticket(val reporter: String = "", val created: String = "", val description: String = "", val comments: List<Comment> = emptyList(), val short: Short? = null) {
    data class Comment(val who: String, val time: String, val text: String)

    data class Short(val what: String, val needed: List<String>)

    companion object {
        internal fun of(o: JsonObject) = Ticket(
            o.text("reporter"), o.text("created"), o.text("description"),
            o.list("comments") { Comment(it.text("who"), it.text("time"), it.text("text")) },
            (o["short"] as? JsonObject)?.let { Short(it.text("what"), it.texts("needed")) },
        )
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
    data class Mine(val quote: String, val text: String, val note: String, val files: List<Attached> = emptyList()) : ChatLine

    /** Something that happened, said in one line. */
    data class Event(val text: String) : ChatLine

    /**
     * The assistant's answer, with what it did to get there.
     *
     * @property rest with short answers, what follows the first paragraph: one press away, under "The rest of the answer".
     */
    data class Answer(val took: String, val steps: List<String>, val text: String, val note: String, val rest: String = "") : ChatLine {
        companion object {
            const val REST = "The rest of the answer"
        }
    }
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
fun chatPage(c: Conversation?, pending: List<Pending> = emptyList(), now: Instant, zone: ZoneId = ZoneId.systemDefault(), last: Int = 30, full: Boolean = true): ChatPage {
    fun mine(text: String, note: String, files: List<Attached> = emptyList()) = ChatPage.ownWords(text).let { (quote, words) -> ChatLine.Mine(quote, words, note, files) }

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
            "owner" -> mine(turn.text, clock, turn.files)
            "event" -> ChatLine.Event(turn.text + " · " + clock)
            else -> {
                val n = turn.steps.size
                val tokens = if (turn.tokens == 0) "" else " · " + (if (turn.tokens >= 1000) Words.oneDecimal(turn.tokens / 1000.0) + "k" else turn.tokens.toString()) + " tokens"
                val (first, rest) = if (full) turn.text to "" else firstParagraph(turn.text)
                ChatLine.Answer(if (n == 0) "" else Words.plural(n, "Took 1 step", "Took $n steps"), turn.steps, first, clock + tokens, rest)
            }
        }
    }
    lines += pending.filter { !it.seen(c) && Duration.between(it.at, now) <= Pending.keptFor }.map { mine(it.text, "sending…") }
    return ChatPage(lines, c?.background.orEmpty().map { ChatPage.Running(it.id, it.about, it.text) }, c?.working ?: false)
}

/** The text up to its first empty line, and what follows it. */
fun firstParagraph(text: String): Pair<String, String> {
    val i = text.indexOf("\n\n")
    return if (i < 0) text to "" else text.substring(0, i) to text.substring(i + 2)
}

/** The words of a sent or attached file, as the chips and the conversation show them. */
object Files {
    /** "0:42": how long a recording is; empty when that is not known. */
    fun length(seconds: Int) = if (seconds == 0) "" else "${seconds / 60}:" + (seconds % 60).toString().padStart(2, '0')

    /** What a file is called on its chip: "Voice message", its name, or "Spreadsheet" or "Video" without one. */
    fun name(a: Attached) = if (a.kind == "voice") "Voice message" else a.name.ifEmpty { if (a.kind == "table") "Spreadsheet" else "Video" }

    /** "0:42 · 6 pictures for the assistant" */
    fun about(a: Attached) = length(a.seconds) + if (a.kind == "video") " · ${a.stills} ${if (a.stills == 1) "picture" else "pictures"} for the assistant" else ""

    /** The words heard in it, quoted; or why there are none, for a video. */
    fun heard(a: Attached, voiceReady: Boolean) = when {
        a.text.isNotEmpty() -> "“" + a.text + "”"
        a.kind == "video" -> if (voiceReady) "No words were heard in it." else "Its sound is not turned into text on this machine yet."
        else -> ""
    }

    /** What a chip says while the file is being prepared. */
    fun busy(kind: String) = when (kind) {
        "picture" -> "Sending the picture…"
        "voice" -> "Turning the recording into text…"
        "table" -> "Reading the spreadsheet…"
        else -> "Preparing the video…"
    }

    /** The kind of a file by its name and type: table (a spreadsheet), picture, voice or video. */
    fun kind(type: String, name: String = "") = when {
        TABLE.containsMatchIn(name) -> "table"
        type.startsWith("image/") -> "picture"
        type.startsWith("audio/") -> "voice"
        else -> "video"
    }

    /** The largest file the app takes, a video. */
    const val MAX: Long = 500L shl 20
    const val TOO_LARGE = "This file is larger than 500 MB"
    const val NOT_TAKEN = "The file was not taken"
    const val NOT_SENT = "No connection to the server; the file was not sent"
    const val STILL_PREPARED = "A file is still being prepared; send when it is ready"
    const val ATTACH = "Attach a picture, a sound file, a video or a spreadsheet"

    /** The spreadsheets the chat takes, by the end of their name. */
    private val TABLE = Regex("""\.(xlsx|xlsm|ods|xls|csv|tsv)$""", RegexOption.IGNORE_CASE)

    /** What the file chooser offers: pictures, sound, video and spreadsheets. */
    val TYPES = arrayOf(
        "image/*", "audio/*", "video/*",
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "application/vnd.ms-excel.sheet.macroEnabled.12",
        "application/vnd.oasis.opendocument.spreadsheet", "application/vnd.ms-excel", "text/csv", "text/comma-separated-values",
        "text/tab-separated-values",
    )
    const val RECORD = "Record a voice message"
    const val STOP = "Stop and attach"
    const val REMOVE = "Do not send this"
    const val NOT_HERE = "This is not possible here"
}
