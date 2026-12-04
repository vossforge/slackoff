// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The demo's snapshot as the server sent it once (mobile/fixtures), and the
// moment it was taken: with that as "now", every word on Home is known.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.model.jsonObject
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import java.time.Instant

object Fixture {
    val text: String = checkNotNull(Fixture::class.java.getResource("/snapshot.json")).readText()
    val tree: JsonObject = checkNotNull(jsonObject(text))
    val snapshot = Snapshot.of(tree)
    val now: Instant = checkNotNull(Words.instant(snapshot.fetchedAt))

    /** A snapshot that differs from the fixture in what a test needs. */
    fun changed(change: (JsonObject) -> JsonObject) = Snapshot.of(change(tree))

    /** The fixture as if it had been read at another moment. */
    fun taken(at: String) = changed { it.with("fetchedAt", at) }

    /** The fixture as the owner's own data. */
    val own get() = changed { it.with("app", json("""{"name":"Slackoff","mode":"real"}""")) }
}

fun json(text: String): JsonElement = Json.parseToJsonElement(text)

fun JsonObject.with(name: String, value: JsonElement) = JsonObject(this + (name to value))

fun JsonObject.with(name: String, value: String) = with(name, JsonPrimitive(value))

/** The same tree with one of its parts changed. */
fun JsonObject.inside(name: String, change: (JsonObject) -> JsonObject) = with(name, change(getValue(name) as JsonObject))
