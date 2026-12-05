// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The errors of the week in the words of the browser client: each error
// once, how often and when it was last raised, whether anybody reacted, and
// the owner's own mark on it.

package com.vossforge.slackoff.model

import java.time.Instant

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
        val FILTER_NAMES = listOf("open" to "All", "new" to "Nobody reacted", "reacted" to "Somebody reacted", "mine" to "With my mark", "hidden" to "Hidden")
    }
}

/**
 * @property text the line of the log the alert was raised for.
 * @property times "3×"
 * @property last "3 hours ago": when it was last raised.
 * @property state "Nobody reacted", "Somebody reacted", "Hidden", or the owner's own mark in words.
 * @property kind new, reacted, mine, hidden.
 * @property again "Show again", for an error the owner hid.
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
) {
    data class Mark(val label: String, val on: Boolean, val action: Action)
}

private val MARKS = listOf(Triple("on_it", "On it", "I am on it"), Triple("checked", "Checked", "Checked"), Triple("fine", "Hide", "Fine, hide"))
private val STATES = mapOf("new" to "Nobody reacted", "reacted" to "Somebody reacted", "hidden" to "Hidden")

fun errorsPage(s: Snapshot, filter: String = "open", words: String = "", now: Instant): ErrorsPage {
    val e = s.errors
    val failed = e.error.isNotEmpty()
    val note = when {
        failed -> "The alert channel could not be read: " + e.error
        e.readAt.isEmpty() -> ""
        else -> "Alerts of the last 7 days, read " + Words.ago(e.readAt, now)
    } + if (e.partial) " Only the newest alerts are shown." else ""
    if (e.groups.isEmpty()) return ErrorsPage(note, failed, nothing = "No errors this week.")

    fun state(g: Errors.Group) = if (g.mark == "fine") "hidden" else if (g.mark.isNotEmpty()) "mine" else if (g.reacted) "reacted" else "new"
    fun fits(g: Errors.Group, f: String) = if (f == "open") state(g) != "hidden" else state(g) == f
    fun latest(g: Errors.Group): Instant = g.alerts.mapNotNull { Words.instant(it.time) }.maxOrNull() ?: Instant.MIN

    val asked = words.trim().lowercase()
    val rows = e.groups.filter { fits(it, filter) && (asked.isEmpty() || asked in (it.title + " " + it.text).lowercase()) }
        // what nobody reacted to comes first, then the newest; the sort keeps the order of what is equal
        .sortedWith(compareBy<Errors.Group> { it.reacted }.thenByDescending { latest(it) })
        .map { g ->
            val kind = state(g)
            val last = g.alerts.maxByOrNull { Words.instant(it.time) ?: Instant.MIN }?.time.orEmpty()
            ErrorRow(
                id = g.id, title = g.title, text = g.text, times = "${g.alerts.size}×", last = Words.ago(last, now),
                state = if (kind == "mine") MARKS.firstOrNull { it.first == g.mark }?.third ?: g.mark else STATES[kind].orEmpty(), kind = kind,
                logs = secure(g.logs), alert = secure(g.alerts.firstOrNull()?.link.orEmpty()),
                // one press sets a mark, pressing the same one again takes it off
                marks = if (kind == "hidden") {
                    emptyList()
                } else {
                    MARKS.map { (mark, label) -> ErrorRow.Mark(label, g.mark == mark, Action("error.mark", id = g.id, mark = if (g.mark == mark) "" else mark)) }
                },
                again = if (kind == "hidden") Action("error.mark", id = g.id, mark = "") else null,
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

/** "3 errors this week": the way from Home to the errors, when there are some the owner did not hide. */
val Snapshot.errorsLead: Lead?
    get() {
        val n = errors.groups.count { it.mark != "fine" }
        return if (n == 0) null else Lead("$n errors this week", Place.Errors)
    }
