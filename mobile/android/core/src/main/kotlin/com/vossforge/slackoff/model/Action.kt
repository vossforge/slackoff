// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the owner can do from a page: a button in words, and what pressing
// it means. Nothing is sent before the owner presses.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** One thing the owner did, as the server takes it at `api/action`. */
data class Action(val type: String, val id: String? = null, val task: String? = null, val answer: String? = null, val days: Int? = null) {
    /** Only what is set travels. */
    fun json(): String = buildJsonObject {
        put("type", type)
        id?.let { put("id", it) }
        task?.let { put("task", it) }
        answer?.let { put("answer", it) }
        days?.let { put("days", it) }
    }.toString()
}

/** A page the app can open from another one. */
sealed interface Place {
    data class Task(val key: String) : Place
}

/** What pressing a button means. */
sealed interface Deed {
    /** Goes to the server at once. */
    data class Send(val action: Action) : Deed

    /** Opens a box for an answer in the owner's own words to this question. */
    data class OwnAnswer(val question: String) : Deed

    /** Puts a text where the owner can paste it from. */
    data class Copy(val text: String) : Deed
}

/** `primary` is the one the page expects: it is filled. */
data class CardButton(val label: String, val primary: Boolean = false, val does: Deed)

/** The way from a card into the thing it is about, named in words. */
data class Lead(val label: String, val to: Place)
