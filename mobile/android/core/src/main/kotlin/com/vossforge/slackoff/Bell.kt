// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Notifications when something new waits for the owner. The server sends a
// push where the developer gave it their own Firebase project; otherwise the
// phone asks now and then in the background. Either way the phone shows
// only what kind of thing waits, and a tap opens it.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Note
import com.vossforge.slackoff.model.Registered
import com.vossforge.slackoff.net.Backend
import com.vossforge.slackoff.net.ServerProblem

/** What the phone does for notifications; the tests put a pretend one in its place. */
interface Bell {
    /** The phone lets the app show notifications now. */
    fun allowed(): Boolean

    /** Shows one notification. */
    fun ring(note: Note)

    /** Starts (true) or stops the look every so often in the background. */
    fun lookEvery(on: Boolean)

    /** The key the server knows this phone by; it opens what waits, so it is kept like the address. */
    var key: String?

    /** The push token from Firebase, where the app was built with it. */
    var token: String?

    /** The ids of what was told already; null before the first look. */
    var seen: Set<String>?
}

/** A phone that shows no notifications. */
object NoBell : Bell {
    override fun allowed() = false
    override fun ring(note: Note) {}
    override fun lookEvery(on: Boolean) {}
    override var key: String? = null
    override var token: String? = null
    override var seen: Set<String>? = null
}

/** Registering, looking and ringing; the app, its background look and a push each use the same. */
class Notifications(private val remembered: Remembered, private val bell: Bell) {
    val on get() = remembered.notify

    /**
     * Tells the server about this phone, or again with its key and the latest token. A key the server
     * forgot is dropped and the phone registered anew. Gives back what went wrong, in words, or null.
     */
    suspend fun register(backend: Backend): String? {
        val key = bell.key
        val got: Registered = try {
            backend.registerDevice(PLATFORM, bell.token.orEmpty(), key)
        } catch (e: ServerProblem.DeviceUnknown) {
            if (key == null) return GONE
            bell.key = null
            bell.seen = null
            return register(backend)
        } catch (e: ServerProblem.LoginNeeded) {
            return "Sign in first"
        } catch (e: ServerProblem.Refused) {
            return e.words
        } catch (e: ServerProblem.NotSlackoff) {
            return "The server refused this"
        } catch (e: ServerProblem) {
            return "No connection to the server; nothing was changed"
        }
        got.key?.let { bell.key = it }
        // with a push from the server, a look in the background would tell the same twice
        bell.lookEvery(!got.push)
        return null
    }

    /** Turns notifications on. Gives back what went wrong, in words, or null. */
    suspend fun turnOn(backend: Backend): String? {
        if (!bell.allowed()) return NOT_ALLOWED
        register(backend)?.let { return it }
        remembered.notify = true
        return null
    }

    /** Turns notifications off on the phone; gives back the key the server still knows, for [leave]. */
    fun turnOff(): String? {
        val key = bell.key
        remembered.notify = false
        bell.lookEvery(false)
        bell.key = null
        bell.seen = null
        return key
    }

    /** Asks the server to forget this phone; a server that is away cleans up when it next sends. */
    suspend fun leave(backend: Backend, key: String) {
        try {
            backend.forgetDevice(key)
        } catch (e: ServerProblem) {
            // the key is gone from the phone either way
        }
    }

    /**
     * Asks what waits and rings for what is new. A server away or wanting the login leaves everything
     * as it is; one that forgot the phone turns notifications off. Says whether they are still on.
     */
    suspend fun look(backend: Backend): Boolean {
        if (!on) return false
        val key = bell.key ?: return false
        val items = try {
            backend.attention(key).items
        } catch (e: ServerProblem.DeviceUnknown) {
            turnOff()
            return false
        } catch (e: ServerProblem) {
            return true
        }
        val (notes, seen) = Note.told(bell.seen, items)
        bell.seen = seen
        if (bell.allowed()) notes.forEach(bell::ring)
        return true
    }

    /** A push from the server: it rings, unless notifications were turned off meanwhile. */
    fun pushed(note: Note) {
        if (!on || bell.key == null) return
        bell.seen = bell.seen.orEmpty() + note.id
        if (bell.allowed()) bell.ring(note)
    }

    /** Firebase gave the phone a new token; the server is told when notifications are on. */
    suspend fun tokenArrived(token: String, backend: Backend?) {
        bell.token = token
        if (on && bell.key != null && backend != null) register(backend)
    }

    companion object {
        const val PLATFORM = "android"
        const val NOT_ALLOWED = "Notifications are turned off for Slackoff in the phone's settings. Turn them on there first."
        const val GONE = "The server no longer knows this phone, so notifications are off. Turn them on again."
    }
}

/** Where a push from Firebase arrives; the app sets these when it starts (the Firebase part is optional). */
object PushHooks {
    @Volatile
    var onMessage: (Note) -> Unit = {}

    @Volatile
    var onToken: (String) -> Unit = {}
}
