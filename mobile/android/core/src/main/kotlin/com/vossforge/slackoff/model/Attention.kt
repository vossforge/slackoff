// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What waits for the owner, as `api/attention` gives it to a phone, and the
// notifications made of it. A notification names only what kind of thing
// waits, never its title, so nothing of the work shows on a locked screen.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.JsonObject

/**
 * One thing that waits. [open] says which page shows it: "task:<key>",
 * "changes:<id>", "review:<id>", or "home".
 */
data class AttentionItem(val id: String, val kind: String, val text: String, val open: String) {
    companion object {
        /** What the app is started with to show [open]: the names the app reads at its start, and nothing for Home. */
        fun opening(open: String): Map<String, String> {
            val where = open.substringBefore(':')
            val id = open.substringAfter(':', "")
            if (id.isEmpty()) return emptyMap()
            return when (where) {
                "task" -> mapOf("task" to id)
                "changes" -> mapOf("page" to "pulls", "changes" to id)
                "review" -> mapOf("page" to "pulls", "review" to id)
                else -> emptyMap()
            }
        }
    }
}

/** What the server said waits, in the data it holds now ("demo" or "real"). */
data class Attention(val mode: String, val items: List<AttentionItem>) {
    companion object {
        fun of(said: JsonObject) = Attention(
            said.text("mode", "demo"),
            said.list("items") { AttentionItem(it.text("id"), it.text("kind"), it.text("text"), it.text("open", "home")) }
                .filter { it.id.isNotEmpty() },
        )
    }
}

/** What the server answered to this phone's registration. [key] comes only the first time; [push] says it sends pushes itself. */
data class Registered(val id: String, val key: String?, val push: Boolean)

/** One notification on the phone; [id] is also its tag, so the same thing told twice shows once. */
data class Note(val id: String, val title: String, val body: String, val open: String) {
    /** What the app is started with when the notification is tapped. */
    val opening get() = AttentionItem.opening(open)

    companion object {
        const val TITLE = "Slackoff"

        /** More new things than this at once make one notification. */
        const val MAX = 3

        /** The id of the one notification for many things; it opens Home. */
        const val MANY = "attention"

        fun many(count: Int) = Note(MANY, TITLE, "$count new things wait for you", "home")

        /**
         * The notifications for what is new since [seen], and what counts as seen afterwards.
         * With nothing seen yet (turned on just now), everything is taken as seen and nothing rings.
         */
        fun told(seen: Set<String>?, items: List<AttentionItem>): Pair<List<Note>, Set<String>> {
            val now = items.map { it.id }.toSet()
            if (seen == null) return emptyList<Note>() to now
            val fresh = items.filter { it.id !in seen }
            val notes = if (fresh.size > MAX) listOf(many(fresh.size)) else fresh.map { Note(it.id, TITLE, it.text, it.open) }
            return notes to now
        }
    }
}
