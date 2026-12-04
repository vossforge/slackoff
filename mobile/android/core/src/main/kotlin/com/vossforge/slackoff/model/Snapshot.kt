// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the server says at one moment: the facts, and what its rules made of
// them. Only what the app shows is read. A field that is missing, null or of
// another shape is taken as empty, so a newer server never breaks the app.

package com.vossforge.slackoff.model

import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.intOrNull

data class Snapshot(
    val fetchedAt: String = "",
    val people: List<Person> = emptyList(),
    val tasks: List<WorkTask> = emptyList(),
    val pullRequests: List<PullRequest> = emptyList(),
    val reviewerThreads: List<ReviewerThread> = emptyList(),
    val questions: List<Question> = emptyList(),
    val outgoingMessages: List<OutgoingMessage> = emptyList(),
    val reviewRequests: List<ReviewRequest> = emptyList(),
    val chat: Chat = Chat(),
    val settings: Settings = Settings(),
    val capabilities: List<Capability> = emptyList(),
    val derived: Derived = Derived(),
    val app: AppInfo = AppInfo(),
    /** The stages a task goes through, in order, as the server names them. */
    val stages: List<String> = emptyList(),
    val projects: List<Project> = emptyList(),
) {
    /** The invented data of the demo, not the owner's own. */
    val isDemo get() = app.mode == "demo"

    /** The owner's own data: only what the app really read is shown. */
    val isOwn get() = app.mode == "real"

    /** Whether a part of the app has what it needs: always in the demo, by what is connected otherwise. */
    fun can(id: String) = !isOwn || capabilities.any { it.id == id && it.state == "ready" }

    companion object {
        /** Reads a snapshot from the server's text; null for text that is no JSON object. */
        fun parse(text: String): Snapshot? = jsonObject(text)?.let(::of)

        internal fun of(o: JsonObject) = Snapshot(
            fetchedAt = o.text("fetchedAt"),
            people = o.list("people") { Person(it.text("id"), it.text("name")) },
            tasks = o.list("tasks") { t ->
                WorkTask(
                    key = t.text("key"), project = t.text("project"), parentTitle = t.text("parentTitle"), title = t.text("title"), summary = t.text("summary"),
                    started = t.flag("started"), closed = t.flag("closed"), stage = t.number("stage"),
                    // a stage not reached has no date, and still its place in the row
                    stageDates = (t["stageDates"] as? JsonArray)?.map { (it as? JsonPrimitive)?.takeIf { p -> p.isString }?.content.orEmpty() } ?: emptyList(),
                    plan = t.text("plan"), tests = t.part("checks").text("tests"), notes = t.part("checks").texts("notes"),
                    steps = t.list("steps") { Step(it.text("text"), it.text("state"), it.text("time")) },
                    decisions = t.texts("decisions"),
                    openItems = t.list("openItems") { OpenItem(it.text("kind"), it.text("text")) },
                    now = (t["assistantNow"] as? JsonObject)?.let { Activity(it.text("text"), it.text("since")) },
                    link = t.text("link"),
                )
            },
            pullRequests = o.list("pullRequests") { p ->
                PullRequest(
                    id = p.text("id"), task = p.text("task"), number = p.number("number"), title = p.text("title"), repo = p.text("repo"),
                    state = p.text("state"), host = p.text("host"),
                    checks = p.part("ci").list("checks") { Check(it.text("name"), it.text("state")) },
                    reviewers = p.list("reviewers") { Reviewer(it.text("person"), it.text("verdict")) },
                )
            },
            reviewerThreads = o.list("reviewerThreads") { ReviewerThread(it.text("id"), it.text("pr"), it.text("person"), it.text("text")) },
            questions = o.list("questions") { Question(it.text("id"), it.text("task"), it.text("text"), it.text("recommendation"), it.text("reasoning"), it.text("asked")) },
            outgoingMessages = o.list("outgoingMessages") { OutgoingMessage(it.text("id"), it.text("task"), it.text("person"), it.text("channel"), it.text("text")) },
            reviewRequests = o.list("reviewRequests") { r ->
                ReviewRequest(
                    id = r.text("id"), repo = r.text("repo"), number = r.number("number"), author = r.text("author"), title = r.text("title"),
                    explanation = r.text("explanation"), time = r.text("time"), host = r.text("host"), judged = r["verdict"] is JsonObject,
                )
            },
            chat = o.part("chat").let { c ->
                Chat(
                    lookedAt = c.text("lookedAt"), looking = c.flag("looking"), error = c.text("error"),
                    items = c.list("items") {
                        ChatItem(it.text("id"), it.text("kind"), it.text("who"), it.text("where"), it.text("time"), it.text("text"), it.text("quote"), it.text("reply"), it.text("reaction"))
                    },
                )
            },
            settings = Settings(theme = o.part("settings").text("theme", "system")),
            capabilities = o.list("capabilities") { Capability(it.text("id"), it.text("state")) },
            derived = o.part("derived").let { d ->
                val home = d.part("home")
                val live = d.part("live")
                Derived(
                    home = HomeLists(
                        chat = home.texts("chat"), work = home.texts("work"), reviews = home.texts("reviews"), questions = home.texts("questions"),
                        approvals = home.texts("approvals"), messages = home.texts("messages"), replies = home.texts("replies"),
                        merges = home.texts("merges"), problems = home.texts("problems"), plans = home.texts("plans"),
                    ),
                    live = Live(live.text("state", "free"), live.text("text"), live.text("since"), live.number("count")),
                    prs = d.part("prs").views(),
                    tasks = d.part("tasks").views(),
                )
            },
            app = o.part("app").let { AppInfo(it.text("name", "Slackoff"), it.text("version"), it.text("mode")) },
            stages = o.texts("stages"),
            projects = o.list("projects") { Project(it.text("id"), it.text("name")) },
        )
    }
}

data class AppInfo(val name: String = "Slackoff", val version: String = "", val mode: String = "")

data class Settings(val theme: String = "system")

data class Person(val id: String, val name: String)

/** One thing the app can do with the owner's own data, and whether it has what it needs: needs, later, ready. */
data class Capability(val id: String, val state: String)

data class Project(val id: String, val name: String)

/**
 * A task of the owner's work.
 *
 * @property stage which of the snapshot's stages the task has reached; [stageDates] says when it reached each, empty for a stage not reached.
 * @property tests passed, failed, pending, or empty.
 * @property now what the assistant does on this task right now, if anything.
 * @property link where the task is in a tracker; empty for a task written in the app.
 */
data class WorkTask(
    val key: String,
    val project: String = "",
    val parentTitle: String = "",
    val title: String = "",
    val summary: String = "",
    val started: Boolean = false,
    val closed: Boolean = false,
    val stage: Int = 0,
    val stageDates: List<String> = emptyList(),
    val plan: String = "",
    val tests: String = "",
    val notes: List<String> = emptyList(),
    val steps: List<Step> = emptyList(),
    val decisions: List<String> = emptyList(),
    val openItems: List<OpenItem> = emptyList(),
    val now: Activity? = null,
    val link: String = "",
)

/** One thing the assistant did on a task. `state` is working, done, waiting or failed. */
data class Step(val text: String, val state: String, val time: String)

/** Something open on a task. `kind` is blocker or question. */
data class OpenItem(val kind: String, val text: String)

data class Activity(val text: String, val since: String)

/** `number` is 0 for a local branch. */
data class PullRequest(
    val id: String,
    val task: String,
    val number: Int,
    val title: String,
    val repo: String,
    val state: String,
    val host: String,
    val checks: List<Check>,
    val reviewers: List<Reviewer>,
)

data class Check(val name: String, val state: String)

/** `verdict` is silent, approved, changes or commented. */
data class Reviewer(val person: String, val verdict: String)

data class ReviewerThread(val id: String, val pr: String, val person: String, val text: String)

data class Question(val id: String, val task: String, val text: String, val recommendation: String, val reasoning: String, val asked: String)

data class OutgoingMessage(val id: String, val task: String, val person: String, val channel: String, val text: String)

/** `judged`: the owner has said approve or changes. */
data class ReviewRequest(
    val id: String,
    val repo: String,
    val number: Int,
    val author: String,
    val title: String,
    val explanation: String,
    val time: String,
    val host: String,
    val judged: Boolean,
)

data class Chat(val lookedAt: String = "", val looking: Boolean = false, val error: String = "", val items: List<ChatItem> = emptyList())

/** `kind` is wants_reply, answered_me or wants_work; `place` is "where" in the server's words. */
data class ChatItem(
    val id: String,
    val kind: String,
    val who: String,
    val place: String,
    val time: String,
    val text: String,
    val quote: String,
    val reply: String,
    val reaction: String,
)

/** What the server's rules made of the facts. */
data class Derived(
    val home: HomeLists = HomeLists(),
    val live: Live = Live(),
    val prs: Map<String, TurnView> = emptyMap(),
    val tasks: Map<String, TurnView> = emptyMap(),
)

/** Everything that waits for the owner, by id, in the server's order. */
data class HomeLists(
    val chat: List<String> = emptyList(),
    val work: List<String> = emptyList(),
    val reviews: List<String> = emptyList(),
    val questions: List<String> = emptyList(),
    val approvals: List<String> = emptyList(),
    val messages: List<String> = emptyList(),
    val replies: List<String> = emptyList(),
    val merges: List<String> = emptyList(),
    val problems: List<String> = emptyList(),
    val plans: List<String> = emptyList(),
)

/** The one line about the assistant: paused, free or working. */
data class Live(val state: String = "free", val text: String = "", val since: String = "", val count: Int = 0)

/**
 * What the rules say about a task or a pull request: whose turn it is, and why.
 *
 * @property since since when it has been this way; empty when that says nothing.
 * @property actions what there is for the owner to do, each in a sentence.
 * @property running the assistant is at work on it right now.
 */
data class TurnView(
    val turn: String = "",
    val text: String = "",
    val since: String = "",
    val actions: List<String> = emptyList(),
    val problem: String = "",
    val running: Boolean = false,
)

/** What a text holds when it is one JSON object, and null when it is anything else. */
internal fun jsonObject(text: String): JsonObject? = try {
    Json.parseToJsonElement(text) as? JsonObject
} catch (e: SerializationException) {
    null
}

// The value under a name, or nothing when it is missing, null or of another shape.

internal fun JsonObject.text(name: String, fallback: String = ""): String =
    (this[name] as? JsonPrimitive)?.takeIf { it.isString }?.content ?: fallback

internal fun JsonObject.number(name: String): Int = (this[name] as? JsonPrimitive)?.takeUnless { it.isString }?.intOrNull ?: 0

internal fun JsonObject.flag(name: String): Boolean = (this[name] as? JsonPrimitive)?.takeUnless { it.isString }?.booleanOrNull ?: false

internal fun JsonObject.part(name: String): JsonObject = this[name] as? JsonObject ?: JsonObject(emptyMap())

internal fun <T> JsonObject.list(name: String, make: (JsonObject) -> T): List<T> =
    (this[name] as? JsonArray)?.mapNotNull { (it as? JsonObject)?.let(make) } ?: emptyList()

internal fun JsonObject.texts(name: String): List<String> =
    (this[name] as? JsonArray)?.mapNotNull { (it as? JsonPrimitive)?.takeIf { p -> p.isString }?.content } ?: emptyList()

private fun JsonObject.views(): Map<String, TurnView> =
    entries.mapNotNull { (id, view: JsonElement) -> (view as? JsonObject)?.let { id to it.view() } }.toMap()

private fun JsonObject.view() = TurnView(text("turn"), text("text"), text("since"), list("actions") { it.text("text") }, text("problem"), flag("running"))
