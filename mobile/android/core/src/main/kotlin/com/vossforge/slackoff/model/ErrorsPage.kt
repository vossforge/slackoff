// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The errors of the week in the words of the browser client: each error
// once, how often and when it was last raised, whether anybody reacted, and
// the owner's own mark on it.

package com.vossforge.slackoff.model

import java.time.Instant
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter

/**
 * @property note when the alerts were read, or why they could not be.
 * @property failed the reading failed: the note is a warning.
 * @property filters the ways to narrow the list, each with how many errors it holds.
 */
data class ErrorsPage(
    val note: String = "",
    val failed: Boolean = false,
    val nothing: String? = null,
    val filters: List<Filter> = emptyList(),
    val rows: List<ErrorRow> = emptyList(),
    val noFit: String? = null,
) {
    data class Filter(val id: String, val label: String)

    companion object {
        val FILTER_NAMES = listOf("open" to "All", "new" to "Nobody reacted", "reacted" to "Taken", "mine" to "With my mark", "hidden" to "Hidden")
    }
}

/**
 * @property text the line of the log the alert was raised for.
 * @property times "3×"
 * @property last "3 hours ago": when it was last raised.
 * @property state "Nobody reacted", who took it ("Anna replied", or "Taken" when the source did not say), "Hidden", or the owner's own mark in words.
 * @property kind new, reacted, mine, hidden.
 * @property again "Show again", for an error the owner hid.
 * @property details what the source told of the error, behind the row's fold: the row itself stays one line.
 * @property markChat "Only in SlackOff" or "The reaction stays in the chat", said quietly when the owner's mark is not a reaction in the chat.
 * @property note the owner's own note, kept only in the app; null without one.
 * @property replied "You replied: …", the owner's last reply in the alert's thread.
 * @property reply "Reply in the thread" or "Reply again"; null when there is no thread or the chat cannot send.
 * @property noteLabel "Add a note" or "Edit the note".
 */
data class ErrorRow(
    val id: String,
    val title: String,
    val text: String,
    val times: String,
    val last: String,
    val state: String,
    val kind: String,
    val logs: String? = null,
    val alert: String? = null,
    val marks: List<Mark> = emptyList(),
    val again: Action? = null,
    val details: ErrorDetails = ErrorDetails(text),
    val markChat: String? = null,
    val note: String? = null,
    val replied: String? = null,
    val reply: String? = null,
    val noteLabel: String = "Add a note",
) {
    data class Mark(val label: String, val on: Boolean, val action: Action)

    /** The owner's words in the thread of the alert, as their own message. */
    fun replying(text: String) = Action("error.reply", id = id, text = text.trim())

    /** The owner's note, kept only in the app; empty takes it away. */
    fun noting(text: String) = Action("error.note", id = id, text = text.trim())

    companion object {
        const val REPLY_HINT = "Reply in the alert's thread"
        const val REPLY_NOTE = "Goes to the thread as your own message."
        const val REPLY_SENT = "Your reply is sent"
        const val REPLY_DEMO = "With the test data nothing is really sent"
        const val NOTE_HINT = "A note for yourself"
        const val NOTE_NOTE = "Only you see it, here."
    }
}

/**
 * What the source told of one error, in the words of the browser client.
 *
 * @property text "3 alerts on 2 days, the last on 5 December."
 * @property days "2026-12-05 ×2 · 2026-12-04 ×1"; null for one day.
 * @property message the full message, as written; [stack] the stack trace.
 * @property lines Where, Service, Environment, First seen, Last seen, Count: each only when the source said it.
 * @property none "No details from #alerts", when the source said nothing more than the title.
 * @property open "Open in Sentry (acme/backend)", with [link], the place the error was raised; null without a secure address.
 */
data class ErrorDetails(
    val text: String,
    val days: String? = null,
    val message: String? = null,
    val stack: String? = null,
    val lines: List<Pair<String, String>> = emptyList(),
    val none: String? = null,
    val open: String? = null,
    val link: String? = null,
)

private val seen = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm").withZone(ZoneOffset.UTC)

/** "2026-12-04 09:00 UTC", or empty for a time the source did not give. */
private fun seenAt(text: String) = Words.instant(text)?.let { seen.format(it) + " UTC" }.orEmpty()

fun errorDetails(g: Errors.Group): ErrorDetails {
    val d = g.detail
    val from = g.source.ifEmpty { "the source" }
    val link = secure(g.alerts.firstOrNull()?.link.orEmpty())
    return ErrorDetails(
        text = g.text,
        days = g.days.takeIf { it.size > 1 }?.joinToString(" · ") { "${it.day} ×${it.count}" },
        // the message is shown once: not again in a box when it is the line itself
        message = d?.message?.takeIf { it.isNotBlank() && it.trim() != g.text.trim() },
        stack = d?.stack?.takeIf { it.isNotEmpty() },
        lines = if (d == null) {
            emptyList()
        } else {
            listOf(
                "Where" to d.where, "Service" to d.service, "Environment" to d.environment,
                "First seen" to seenAt(d.firstSeen), "Last seen" to seenAt(d.lastSeen), "Count" to (if (d.count > 0) d.count.toString() else ""),
            ).filter { it.second.isNotEmpty() }
        },
        none = if (d == null) "No details from $from" else null,
        open = link?.let { "Open in $from" }, link = link,
    )
}

private val MARKS = listOf(Triple("on_it", "On it", "I am on it"), Triple("checked", "Checked", "Checked"), Triple("fine", "Hide", "Fine, hide"))
private val MARK_CHAT = mapOf("here" to "Only in SlackOff", "left" to "The reaction stays in the chat")
private val STATES = mapOf("new" to "Nobody reacted", "reacted" to "Taken", "hidden" to "Hidden")

fun errorsPage(s: Snapshot, filter: String = "open", words: String = "", now: Instant): ErrorsPage {
    val e = s.errors
    val failed = e.error.isNotEmpty()
    val note = when {
        failed -> "The alert channel could not be read: " + e.error
        e.readAt.isEmpty() -> ""
        else -> "Alerts of the last 7 days, read " + Words.ago(e.readAt, now)
    } + (if (e.partial) " Only the newest alerts are shown." else "") + (if (s.reading.alerts) Reading.MARK else "")
    if (e.groups.isEmpty()) return ErrorsPage(note, failed, nothing = "No errors this week.")

    fun state(g: Errors.Group) = if (g.mark == "fine") "hidden" else if (g.mark.isNotEmpty()) "mine" else if (g.reacted) "reacted" else "new"
    fun fits(g: Errors.Group, f: String) = if (f == "open") state(g) != "hidden" else state(g) == f
    fun latest(g: Errors.Group): Instant = g.alerts.mapNotNull { Words.instant(it.time) }.maxOrNull() ?: Instant.MIN

    // a reply needs a message in the chat to answer under, and a connector that can send
    val canSend = "reply" !in s.chat.cannot
    val asked = words.trim().lowercase()
    val rows = e.groups.filter { fits(it, filter) && (asked.isEmpty() || asked in (it.title + " " + it.text).lowercase()) }
        // what nobody reacted to comes first, then the newest; the sort keeps the order of what is equal
        .sortedWith(compareBy<Errors.Group> { it.reacted }.thenByDescending { latest(it) })
        .map { g ->
            val kind = state(g)
            val last = g.alerts.maxByOrNull { Words.instant(it.time) ?: Instant.MIN }?.time.orEmpty()
            ErrorRow(
                id = g.id, title = g.title, text = g.text, times = "${g.alerts.size}×", last = Words.ago(last, now),
                state = when (kind) {
                    "mine" -> MARKS.firstOrNull { it.first == g.mark }?.third ?: g.mark
                    "reacted" -> g.taken.ifEmpty { STATES[kind].orEmpty() }
                    else -> STATES[kind].orEmpty()
                }, kind = kind,
                logs = secure(g.logs), alert = secure(g.alerts.firstOrNull()?.link.orEmpty()),
                // one press sets a mark, pressing the same one again takes it off
                marks = if (kind == "hidden") {
                    emptyList()
                } else {
                    MARKS.map { (mark, label) -> ErrorRow.Mark(label, g.mark == mark, Action("error.mark", id = g.id, mark = if (g.mark == mark) "" else mark)) }
                },
                again = if (kind == "hidden") Action("error.mark", id = g.id, mark = "") else null,
                details = errorDetails(g),
                markChat = MARK_CHAT[g.markChat],
                note = g.note.ifEmpty { null },
                replied = g.reply.takeIf { it.isNotEmpty() }?.let { "You replied: $it" },
                reply = if (canSend && g.alerts.any { it.chat.isNotEmpty() }) (if (g.reply.isEmpty()) "Reply in the thread" else "Reply again") else null,
                noteLabel = if (g.note.isEmpty()) "Add a note" else "Edit the note",
            )
        }
    return ErrorsPage(
        note, failed,
        filters = ErrorsPage.FILTER_NAMES.map { (id, label) -> ErrorsPage.Filter(id, "$label ${e.groups.count { fits(it, id) }}") },
        rows = rows, noFit = "Nothing fits this filter.".takeIf { rows.isEmpty() },
    )
}

/** Only a secure address is ever opened. */
private fun secure(link: String) = link.takeIf { it.startsWith("https://") }

/** "3 errors nobody took": the way from Home to the errors, when nobody reacted to some and the owner put no mark on them. */
val Snapshot.errorsLead: Lead?
    get() {
        val n = errors.groups.count { it.open }
        return if (n == 0) null else Lead("$n ${Words.plural(n, "error", "errors")} nobody took", Place.Errors)
    }
