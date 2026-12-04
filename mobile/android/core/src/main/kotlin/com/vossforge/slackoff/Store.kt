// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the app knows and how it stays fresh: the address, the latest
// snapshot, and whether the server can be reached. The screens only read
// this. Of all of it the phone remembers one thing, the address.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.HomePage
import com.vossforge.slackoff.model.Moment
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.TaskPage
import com.vossforge.slackoff.model.TasksPage
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.model.homePage
import com.vossforge.slackoff.model.taskPage
import com.vossforge.slackoff.model.tasksPage
import com.vossforge.slackoff.net.Backend
import com.vossforge.slackoff.net.Server
import com.vossforge.slackoff.net.ServerAddress
import com.vossforge.slackoff.net.ServerProblem
import com.vossforge.slackoff.net.SessionInfo
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import java.time.Duration
import java.time.Instant
import kotlin.time.Duration.Companion.seconds

/** The one thing the phone keeps between starts. */
interface Remembered {
    var address: String?
}

/**
 * What the screens show.
 *
 * @property offline the server did not answer the last time it was asked.
 * @property loaded the first read ended, well or badly.
 * @property now moves on every half minute, so that "5 min ago" stays honest.
 * @property notice one sentence about what the owner just did: that it worked, or why it did not.
 */
data class Shown(
    val address: ServerAddress? = null,
    val snapshot: Snapshot? = null,
    val session: SessionInfo? = null,
    val offline: Boolean = false,
    val loaded: Boolean = false,
    val now: Instant,
    val notice: Notice? = null,
) {
    val needsLogin get() = session?.needsLogin ?: false

    /** Home in words, as of now. */
    val home: HomePage? get() = snapshot?.let { homePage(it, now) }

    /** The list of tasks in words, as of now. */
    val tasks: TasksPage get() = snapshot?.let { tasksPage(it, now) } ?: TasksPage()

    /** A task's page in words; null when the task is not there any more. */
    fun task(key: String): TaskPage? = snapshot?.let { taskPage(it, key, now) }

    /** "12 min ago": when the data on screen was read. */
    val updated get() = Words.ago(snapshot?.fetchedAt.orEmpty(), now)

    val isStale get() = snapshot?.let { Words.instant(it.fetchedAt) }?.let { Duration.between(it, now) > Store.staleAfter } ?: false
}

data class Notice(val text: String, val wrong: Boolean = false)

/**
 * Everything here runs where [scope] runs, one thing at a time.
 *
 * @param scope where the stream is followed; it ends with the app.
 */
class Store(
    private val remembered: Remembered,
    private val scope: CoroutineScope,
    private val clock: () -> Instant = Instant::now,
    private val connectTo: (ServerAddress) -> Backend = ::Server,
) {
    private val shown = MutableStateFlow(Shown(now = clock()))
    val state: StateFlow<Shown> = shown.asStateFlow()

    private var backend: Backend? = null
    private var following: Job? = null
    private var ticking: Job? = null
    private var lastHeard = Instant.EPOCH

    init {
        (remembered.address?.let { ServerAddress.parse(it) } as? ServerAddress)?.let { known ->
            change { copy(address = known) }
            backend = connectTo(known)
        }
    }

    // the address

    /** Tries the address the owner typed. Gives back what went wrong, in words, or null when the server answered. */
    suspend fun connect(typed: String): String? {
        val found = when (val read = ServerAddress.parse(typed)) {
            is ServerAddress.Problem -> return read.words
            is ServerAddress -> read
        }
        val candidate = connectTo(found)
        val said = try {
            candidate.session()
        } catch (e: ServerProblem.NotSlackoff) {
            return "Something answers at this address, but it is not Slackoff."
        } catch (e: ServerProblem.Refused) {
            return e.words
        } catch (e: ServerProblem) {
            return "The server cannot be reached at this address."
        }
        pause() // whatever was followed before is another server
        remembered.address = found.shown
        backend = candidate
        change { copy(address = found, session = said) }
        open()
        return null
    }

    /** Forgets the server: the next screen asks for an address again. */
    fun forget() {
        pause()
        remembered.address = null
        backend = null
        shown.value = Shown(now = clock())
    }

    // acting

    /** Sends one thing the owner did. Says whether the server took it; a refusal is always put into words. */
    suspend fun act(action: Action, done: String? = null): Boolean {
        val backend = backend ?: return false
        val wrong = try {
            take(backend.act(action))
            change { copy(notice = done?.let(::Notice)) }
            return true
        } catch (e: ServerProblem.LoginNeeded) {
            signedOut()
            "Sign in first"
        } catch (e: ServerProblem.Refused) {
            e.words
        } catch (e: ServerProblem.NotSlackoff) {
            "The server refused this"
        } catch (e: ServerProblem) {
            change { copy(offline = true) }
            "No connection to the server; nothing was changed"
        }
        change { copy(notice = Notice(wrong, wrong = true)) }
        return false
    }

    /** Says one sentence to the owner. */
    fun say(text: String) = change { copy(notice = Notice(text)) }

    fun dismissNotice() = change { copy(notice = null) }

    // reading

    /** Reads everything and follows the stream: when the app comes to the front, and after the login. */
    suspend fun open() {
        val backend = backend ?: return
        change { copy(now = clock()) } // the app may have been out of sight for hours
        tick()
        ask(backend)
        if (shown.value.needsLogin) return signedOut()
        refresh()
        if (!shown.value.needsLogin) follow()
    }

    /** Stops listening: the app left the screen. */
    fun pause() {
        following?.cancel()
        following = null
        ticking?.cancel()
        ticking = null
    }

    suspend fun refresh() {
        val backend = backend ?: return
        try {
            take(backend.snapshot())
        } catch (e: ServerProblem.LoginNeeded) {
            signedOut()
        } catch (e: ServerProblem) {
            change { copy(offline = true, loaded = true) }
        }
    }

    /** Signs in with the passphrase. Gives back what went wrong, in words, or null. */
    suspend fun signIn(passphrase: String): String? {
        val backend = backend ?: return NO_CONNECTION
        try {
            backend.signIn(passphrase)
        } catch (e: ServerProblem.Refused) {
            return e.words
        } catch (e: ServerProblem) {
            return NO_CONNECTION
        }
        open()
        return null
    }

    /** Asks the server about the login; a server that does not answer leaves what was known. */
    private suspend fun ask(backend: Backend): SessionInfo? = try {
        backend.session().also { change { copy(session = it) } }
    } catch (e: ServerProblem) {
        null
    }

    private fun take(snap: Snapshot) {
        if (isLate(snap, shown.value.snapshot)) return
        val at = clock()
        lastHeard = at
        change { copy(snapshot = snap, session = session?.copy(mode = snap.app.mode), offline = false, loaded = true, now = at) }
    }

    /** The phone has no login: nothing of the owner's own data stays on screen. */
    private fun signedOut() {
        following?.cancel()
        following = null
        change { copy(session = session?.copy(signedIn = false), snapshot = null, loaded = true) }
    }

    private fun follow() {
        val backend = backend ?: return
        following?.cancel()
        following = scope.launch {
            var retry = FIRST_RETRY // doubles to a minute while the server stays away
            while (true) {
                try {
                    backend.events().collect {
                        retry = FIRST_RETRY
                        take(it)
                    }
                } catch (e: ServerProblem) {
                    // the stream broke; what follows finds out why
                }
                // the stream closed: either the login is needed now, or the server is away
                if (ask(backend)?.needsLogin == true) return@launch signedOut()
                change { copy(offline = true) }
                delay(retry)
                retry = minOf(retry * 2, 60.seconds)
            }
        }
    }

    private fun tick() {
        ticking?.cancel()
        ticking = scope.launch {
            while (true) {
                delay(30.seconds)
                val at = clock()
                change { copy(now = at) }
                if (Duration.between(lastHeard, at) > quietFor && !shown.value.needsLogin) refresh()
            }
        }
    }

    private inline fun change(how: Shown.() -> Shown) {
        shown.value = shown.value.how()
    }

    companion object {
        val staleAfter: Duration = Duration.ofMinutes(15)
        private val quietFor = Duration.ofSeconds(60) // with nothing heard for this long, the snapshot is asked for
        private const val LATE_REPLY = 60_000L // a snapshot this much behind the one on screen is a late reply, not news
        private val FIRST_RETRY = 5.seconds
        private const val NO_CONNECTION = "No connection to the server"

        /** A reply that was on its way while a newer snapshot arrived must not put the old picture back. */
        fun isLate(got: Snapshot, shown: Snapshot?): Boolean {
            if (shown == null || shown.app.mode != got.app.mode) return false
            val a = Moment.of(shown.fetchedAt) ?: return false
            val b = Moment.of(got.fetchedAt) ?: return false
            return b < a && a.milliseconds - b.milliseconds < LATE_REPLY
        }
    }
}
