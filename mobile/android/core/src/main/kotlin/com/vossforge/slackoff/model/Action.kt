// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the owner can do from a page: a button in words, and what pressing
// it means. Nothing is sent before the owner presses.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * One thing the owner did, as the server takes it at `api/action`.
 *
 * @property scope the conversation a question belongs to; [page] is the page it was asked from.
 * @property draft a comment of a review that is not posted yet.
 * @property verdict what a review says as a whole: approve, changes or comment.
 * @property about what a reminder is about.
 * @property settings the settings that change; the others stay as they are.
 * @property mark the owner's mark on an error: on_it, checked, fine, or empty to take it off.
 */
data class Action(
    val type: String,
    val id: String? = null,
    val task: String? = null,
    val answer: String? = null,
    val days: Int? = null,
    val text: String? = null,
    val pr: String? = null,
    val file: String? = null,
    val line: Int? = null,
    val side: String? = null,
    val mode: String? = null,
    val scope: String? = null,
    val page: String? = null,
    val draft: String? = null,
    val verdict: String? = null,
    val includeDrafts: Boolean? = null,
    val about: String? = null,
    val settings: Change? = null,
    val mark: String? = null,
    /** Who answers and how hard it thinks; empty for the usual one. */
    val model: String? = null,
    val effort: String? = null,
    /** The files sent with a message, by the names the app gave them when they were uploaded. */
    val attachments: List<String>? = null,
    val skill: String? = null,
    /** A sign-in the owner pasted: it is sent once and kept nowhere on the phone. */
    val secret: String? = null,
    /** Where a code host with an address of its own lives. */
    val address: String? = null,
    /** The size of a file chosen with the test data, where the file itself is not sent. */
    val bytes: Long? = null,
) {
    /** Hides the secret, so that an action never shows it in a log. */
    override fun toString() = "Action(type=$type, id=$id, task=$task, secret=${if (secret == null) "null" else "…"})"

    data class Change(
        val favourites: List<String>? = null,
        val theme: String? = null,
        val trackerSync: Boolean? = null,
        val overnight: Boolean? = null,
        val cleanup: Boolean? = null,
        val answerStyle: String? = null,
        val tracker: String? = null,
        val errorsFrom: String? = null,
        val trackerAbout: String? = null,
        val trackerConnector: String? = null,
        val trackerEvery: Int? = null,
        val trackerStages: StagesPatch? = null,
        val alertSources: List<AlertSource>? = null,
        val quietFrom: String? = null,
        val quietTo: String? = null,
        val taskOrder: List<String>? = null,
        val teamOn: Boolean? = null,
        /** The logins the team view is narrowed to; empty for everyone. */
        val teamPeople: List<String>? = null,
        val teamStuckDays: Int? = null,
    )

    /** The rules of one tracker's states; without rules, the tracker's usual ones again. */
    data class StagesPatch(val kind: String, val rules: List<StageRule>? = null)

    /** Only what is set travels. */
    fun json(): String = buildJsonObject {
        put("type", type)
        id?.let { put("id", it) }
        task?.let { put("task", it) }
        answer?.let { put("answer", it) }
        days?.let { put("days", it) }
        text?.let { put("text", it) }
        pr?.let { put("pr", it) }
        file?.let { put("file", it) }
        line?.let { put("line", it) }
        side?.let { put("side", it) }
        mode?.let { put("mode", it) }
        scope?.let { put("scope", it) }
        page?.let { put("page", it) }
        draft?.let { put("draft", it) }
        verdict?.let { put("verdict", it) }
        includeDrafts?.let { put("includeDrafts", it) }
        about?.let { put("about", it) }
        settings?.let { change ->
            put(
                "settings",
                buildJsonObject {
                    change.favourites?.let { put("favourites", JsonArray(it.map { id -> JsonPrimitive(id) })) }
                    change.theme?.let { put("theme", it) }
                    change.trackerSync?.let { put("trackerSync", it) }
                    change.overnight?.let { put("overnight", it) }
                    change.cleanup?.let { put("cleanup", it) }
                    change.answerStyle?.let { put("answerStyle", it) }
                    change.tracker?.let { put("tracker", it) }
                    change.errorsFrom?.let { put("errorsFrom", it) }
                    change.trackerAbout?.let { put("trackerAbout", it) }
                    change.trackerConnector?.let { put("trackerConnector", it) }
                    change.trackerEvery?.let { put("trackerEvery", it) }
                    change.trackerStages?.let { st ->
                        put(
                            "trackerStages",
                            buildJsonObject {
                                put("kind", st.kind)
                                st.rules?.let { rules ->
                                    put("rules", JsonArray(rules.map { r -> buildJsonObject { put("state", r.state); put("stage", r.stage) } }))
                                }
                            },
                        )
                    }
                    change.alertSources?.let { list ->
                        put("alertSources", JsonArray(list.map { it.json() }))
                    }
                    change.quietFrom?.let { put("quietFrom", it) }
                    change.quietTo?.let { put("quietTo", it) }
                    change.taskOrder?.let { put("taskOrder", JsonArray(it.map { key -> JsonPrimitive(key) })) }
                    change.teamOn?.let { put("teamOn", it) }
                    change.teamPeople?.let { put("teamPeople", JsonArray(it.map { login -> JsonPrimitive(login) })) }
                    change.teamStuckDays?.let { put("teamStuckDays", it) }
                },
            )
        }
        mark?.let { put("mark", it) }
        model?.let { put("model", it) }
        effort?.let { put("effort", it) }
        attachments?.let { put("attachments", JsonArray(it.map { id -> JsonPrimitive(id) })) }
        skill?.let { put("skill", it) }
        secret?.let { put("secret", it) }
        address?.let { put("address", it) }
        bytes?.let { put("bytes", it) }
    }.toString()
}

/** A page the app can open from another one. */
sealed interface Place {
    data class Task(val key: String) : Place

    /** The changes of a pull request; with a thread, the page opens at that comment. */
    data class Changes(val id: String, val thread: String? = null) : Place

    /** A colleague's pull request the owner was asked to review. */
    data class Review(val id: String) : Place

    /** The conversation with the assistant about one task. */
    data class Chat(val task: String) : Place

    data class Project(val id: String) : Place

    /** Every project, starred or not. */
    data object AllProjects : Place

    /** Something written down about a project. */
    data class Note(val project: String, val note: String) : Place

    /** The errors of the week. */
    data object Errors : Place

    /** The conversation about changing the app itself. */
    data object AppChat : Place

    /** What the app reads with the owner's own data, and when. */
    data object Settings : Place

    /** One whole file of a pull request's branch; [file] empty for the list of all files. */
    data class Code(val id: String, val file: String = "") : Place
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

/**
 * @property primary the one the page expects: it is filled.
 * @property confirm asked before it is done, when it leaves the phone for good.
 * @property done said when the server took it.
 * @property picks the assistant does it: the choice of who does it is joined to the button, as [Offer.picks].
 */
data class CardButton(val label: String, val primary: Boolean = false, val does: Deed, val confirm: Confirm? = null, val done: String? = null, val picks: Boolean = false) {
    /** Something that can be done to a pull request as a whole, as a button on a card. */
    constructor(offer: Offer) : this(offer.label, offer.primary, Deed.Send(offer.action), offer.confirm, offer.done, offer.picks)
}

/** The way from a card into the thing it is about, named in words. */
data class Lead(val label: String, val to: Place)
