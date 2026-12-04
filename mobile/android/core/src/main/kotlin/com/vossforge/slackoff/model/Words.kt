// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Time in words, the way the browser client says it: "5 min", "3 days ago".

package com.vossforge.slackoff.model

import java.time.Instant
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.util.Locale
import kotlin.math.abs

object Words {
    private val units = listOf("day" to 86400L, "hour" to 3600L, "min" to 60L)

    private val emptyFraction = Regex("""\.\D""")

    /** The moment a server time names, or null when it names none. */
    fun instant(text: String): Instant? = try {
        // a dot with no digits after it is no time, though the platform would take it
        if (emptyFraction.containsMatchIn(text)) null else OffsetDateTime.parse(text).toInstant()
    } catch (e: DateTimeParseException) {
        null
    }

    /** "5 min", "3 days": the distance between a time and now. */
    fun span(text: String, now: Instant): String {
        val then = instant(text) ?: return "a moment"
        val seconds = abs(now.toEpochMilli() - then.toEpochMilli()) / 1000
        for ((name, size) in units) {
            if (seconds >= size) {
                val n = seconds / size
                return "$n " + if (name == "min" || n == 1L) name else name + "s"
            }
        }
        return "a moment"
    }

    /** "5 min ago", "in 2 days", "just now"; nothing for no time at all. */
    fun ago(text: String, now: Instant): String {
        val then = instant(text) ?: return ""
        val s = span(text, now)
        if (s == "a moment") return "just now" // also when the server's clock is a few seconds ahead of the phone
        return if (then > now) "in $s" else "$s ago"
    }

    fun plural(n: Int, one: String, many: String) = if (n == 1) one else many

    /** "4 Dec": the day a server time falls on, where the phone is. */
    fun day(text: String, zone: ZoneId = ZoneId.systemDefault()): String = instant(text)?.let { dayOfMonth.withZone(zone).format(it) }.orEmpty()

    // the app speaks one language; the day is written in it
    private val dayOfMonth = DateTimeFormatter.ofPattern("d MMM", Locale.UK)
}

/**
 * A server time as milliseconds and what is left of it in nanoseconds:
 * two snapshots can be less than a millisecond apart.
 */
data class Moment(val milliseconds: Long, val rest: Int) : Comparable<Moment> {
    override fun compareTo(other: Moment) = compareValuesBy(this, other, { it.milliseconds }, { it.rest })

    companion object {
        fun of(text: String): Moment? = Words.instant(text)?.let { Moment(it.toEpochMilli(), it.nano % 1_000_000) }
    }
}
