// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The demo's snapshot as the server sent it once (mobile/fixtures), and the
// moment it was taken: with that as "now", every word on Home is known.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Conversation
import com.vossforge.slackoff.model.NoteText
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.model.diffFiles
import com.vossforge.slackoff.model.homePage
import com.vossforge.slackoff.model.jsonObject
import com.vossforge.slackoff.model.text
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import java.time.Instant

object Fixture {
    val text: String = read("snapshot")
    val tree: JsonObject = checkNotNull(jsonObject(text))
    val snapshot = Snapshot.of(tree)
    val now: Instant = checkNotNull(Words.instant(snapshot.fetchedAt))

    /** The changes of the demo's pull request lantern/web#388, as the server sent them once. */
    val diffText: String = read("diff")
    val files = checkNotNull(checkNotNull(jsonObject(diffText)).diffFiles())

    /** What the demo says about the task LAN-204 at `api/task`, and its conversation with the assistant. */
    val taskText: String = read("task")
    val taskTalk = checkNotNull(Conversation.ofTask(checkNotNull(jsonObject(taskText))))

    /** The demo's general conversation, as `api/conversation` gave it once. */
    val talkText: String = read("conversation")
    val talk = checkNotNull(Conversation.of(checkNotNull(jsonObject(talkText))))

    /** The owner's own data, with what is set up and connected and nothing to do. */
    val ownText: String = read("snapshot-own")
    val ownTree: JsonObject = checkNotNull(jsonObject(ownText))
    val ownData = Snapshot.of(ownTree)

    /** A note of the demo's project "checkout", as `api/note` gave it once. */
    val noteText: String = read("note")
    val note = checkNotNull(NoteText.of(checkNotNull(jsonObject(noteText))))

    private fun read(name: String) = checkNotNull(Fixture::class.java.getResource("/$name.json")).readText()

    /** A snapshot that differs from the fixture in what a test needs. */
    fun changed(change: (JsonObject) -> JsonObject) = Snapshot.of(change(tree))

    /** The fixture as if it had been read at another moment. */
    fun taken(at: String) = changed { it.with("fetchedAt", at) }

    /** The fixture as the owner's own data. */
    val own get() = changed { it.asOwn() }
}

/** The snapshot as a server that does not rank Home sends it: Home then shows its blocks. */
fun Snapshot.unranked() = copy(derived = derived.copy(home = derived.home.copy(order = null)))

/** Home in blocks, by where each thing comes from, as before the server ranked it. */
fun blocks(s: Snapshot, now: Instant) = homePage(s.unranked(), now)

fun json(text: String): JsonElement = Json.parseToJsonElement(text)

fun JsonObject.with(name: String, value: JsonElement) = JsonObject(this + (name to value))

fun JsonObject.with(name: String, value: String) = with(name, JsonPrimitive(value))

/** The same tree as the owner's own data. */
fun JsonObject.asOwn() = with("app", json("""{"name":"Slackoff","mode":"real"}"""))

/** The same tree with one thing in one of its lists changed. */
fun JsonObject.at(list: String, index: Int, change: (JsonObject) -> JsonObject) =
    with(list, JsonArray((getValue(list) as JsonArray).mapIndexed { i, it -> if (i == index) change(it as JsonObject) else it }))

/** The same tree with the thing of one of its lists that goes by an id changed. */
fun JsonObject.having(list: String, id: String, change: (JsonObject) -> JsonObject) =
    with(list, JsonArray((getValue(list) as JsonArray).map { if ((it as JsonObject).text("id") == id) change(it) else it }))

/** The same tree with one of its parts changed. */
fun JsonObject.inside(name: String, change: (JsonObject) -> JsonObject) = with(name, change(getValue(name) as JsonObject))
