// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The store against a pretend server: what the owner sees when the server
// answers, stays silent, sends news, or asks for the login. Time is the
// test's own, so waiting half a minute takes no time at all.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.HomeSection
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.net.Backend
import com.vossforge.slackoff.net.ServerProblem
import com.vossforge.slackoff.net.SessionInfo
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant
import kotlin.time.Duration.Companion.seconds

/** A server whose answers the test sets. */
class PretendServer : Backend {
    var sessionAnswer: Result<SessionInfo> = Result.success(SessionInfo())
    var snapshotAnswer: Result<Snapshot> = Result.success(Fixture.snapshot)

    /** The passphrase that opens the owner's own data. */
    var passphrase = ""

    /** How many times the stream was opened, and the snapshot asked for. */
    var streams = 0
    var asked = 0
    private var stream: Channel<Result<Snapshot>>? = null

    override suspend fun session() = sessionAnswer.getOrThrow()

    override suspend fun snapshot(): Snapshot {
        asked++
        return snapshotAnswer.getOrThrow()
    }

    override fun events(): Flow<Snapshot> = flow {
        val pipe = Channel<Result<Snapshot>>(Channel.UNLIMITED)
        stream = pipe
        streams++
        for (next in pipe) emit(next.getOrThrow())
    }

    /** What the owner did, in order, and what the server says to it. */
    val acted = mutableListOf<Action>()
    var actAnswer: Result<Snapshot> = Result.success(Fixture.snapshot)

    override suspend fun act(action: Action): Snapshot {
        acted += action
        return actAnswer.getOrThrow()
    }

    override suspend fun signIn(passphrase: String) {
        if (passphrase != this.passphrase) throw ServerProblem.Refused("That is not the passphrase")
        sessionAnswer = Result.success(SessionInfo("real", passphraseSet = true, signedIn = true))
        snapshotAnswer = Result.success(Fixture.own)
    }

    /** Sends a snapshot down the open stream. */
    fun push(snap: Snapshot) {
        stream?.trySend(Result.success(snap))
    }

    /** Breaks the open stream, as a server that went away does. */
    fun drop() {
        stream?.trySend(Result.failure(ServerProblem.Unreachable()))
    }

    /** Answers nothing at all, or answers again. */
    fun away(gone: Boolean) {
        sessionAnswer = if (gone) Result.failure(ServerProblem.Unreachable()) else Result.success(SessionInfo())
        snapshotAnswer = if (gone) Result.failure(ServerProblem.Unreachable()) else Result.success(Fixture.snapshot)
    }

    /** Holds the owner's own data and has no login for this phone. */
    fun asksForLogin() {
        sessionAnswer = Result.success(SessionInfo("real", passphraseSet = true))
        snapshotAnswer = Result.failure(ServerProblem.LoginNeeded())
    }
}

class Kept(override var address: String? = null) : Remembered

@OptIn(ExperimentalCoroutinesApi::class)
class StoreTest {
    private val kept = Kept()
    private val server = PretendServer()

    private fun TestScope.store(clock: () -> Instant = { Fixture.now }) = Store(kept, backgroundScope, clock) { server }

    private val Store.shown get() = state.value

    @Test
    fun `an address that answers is remembered and home is shown`() = runTest {
        val store = store()
        assertNull(store.shown.address)
        assertNull(store.connect("100.64.0.5"))
        assertEquals("100.64.0.5:7878", store.shown.address?.shown)
        assertTrue(store.shown.loaded)
        assertFalse(store.shown.offline)
        assertEquals("The assistant asks", store.shown.home?.sections?.first()?.title)
        store.pause()

        val again = store()
        assertEquals("the next start knows the address", "100.64.0.5:7878", again.shown.address?.shown)
        assertNull("and nothing else: no data is kept on the phone", again.shown.snapshot)
        assertEquals("100.64.0.5:7878", kept.address)
    }

    @Test
    fun `an address that does not answer is not remembered`() = runTest {
        val store = store()
        server.sessionAnswer = Result.failure(ServerProblem.Unreachable())
        assertEquals("The server cannot be reached at this address.", store.connect("100.64.0.5"))
        server.sessionAnswer = Result.failure(ServerProblem.NotSlackoff())
        assertEquals("Something answers at this address, but it is not Slackoff.", store.connect("100.64.0.5"))
        assertEquals("Plain http is only for an address in your own private network. For any other address use https.", store.connect("example.org"))
        assertNull(store.shown.address)
        assertNull(kept.address)
    }

    @Test
    fun `news from the stream replaces what is shown`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        runCurrent()
        assertEquals("the stream is open", 1, server.streams)

        val newer = Fixture.changed { tree -> tree.with("fetchedAt", "2026-12-04T18:58:10Z").inside("derived") { it.with("home", json("{}")) } }
        server.push(newer)
        runCurrent()
        assertEquals(newer, store.shown.snapshot)
        assertEquals(emptyList<HomeSection>(), store.shown.home?.sections)

        server.push(Fixture.snapshot) // a reply that was on its way while the newer snapshot arrived
        runCurrent()
        assertEquals("an older picture does not come back", newer, store.shown.snapshot)
    }

    @Test
    fun `which snapshot is a late reply`() {
        val shown = Fixture.taken("2026-12-04T18:58:10.000500Z")
        assertFalse(Store.isLate(shown, null))
        assertTrue(Store.isLate(Fixture.taken("2026-12-04T18:58:09Z"), shown))
        assertTrue("less than a millisecond behind", Store.isLate(Fixture.taken("2026-12-04T18:58:10.000499Z"), shown))
        assertFalse(Store.isLate(Fixture.taken("2026-12-04T18:58:10.000501Z"), shown))
        assertFalse("far behind: the server started again, so it is news", Store.isLate(Fixture.taken("2026-12-04T18:56:00Z"), shown))
        val own = Fixture.changed { it.with("app", json("""{"mode":"real"}""")).with("fetchedAt", "2026-12-04T18:58:09Z") }
        assertFalse("other data altogether", Store.isLate(own, shown))
    }

    @Test
    fun `a server that goes away is said and what was read stays`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        runCurrent()
        server.away(true)
        server.drop()
        runCurrent()
        assertTrue("the store says the server is away", store.shown.offline)
        assertNotNull("the last data stays on screen", store.shown.snapshot)

        store.refresh()
        assertTrue(store.shown.offline)
        server.away(false)
        store.refresh()
        assertFalse("an answer ends it", store.shown.offline)
    }

    @Test
    fun `a server that went away is tried again and again but more rarely`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        runCurrent()
        server.away(true)
        server.drop()
        runCurrent()
        assertEquals(1, server.streams)

        // the stream of a server that is away breaks at once
        advanceTimeBy(4.seconds)
        assertEquals(1, server.streams)
        advanceTimeBy(2.seconds)
        assertEquals("after five seconds", 2, server.streams)
        server.drop()
        advanceTimeBy(9.seconds)
        assertEquals(2, server.streams)
        advanceTimeBy(2.seconds)
        assertEquals("then after ten", 3, server.streams)

        server.away(false)
        server.push(Fixture.taken("2026-12-04T19:10:00Z"))
        runCurrent()
        assertFalse("news from the stream ends it", store.shown.offline)
        assertEquals("2026-12-04T19:10:00Z", store.shown.snapshot?.fetchedAt)
    }

    @Test
    fun `a stream that says nothing for a minute is not trusted`() = runTest {
        val store = store { Fixture.now.plusMillis(currentTime) }
        store.connect("127.0.0.1")
        runCurrent()
        assertEquals(1, server.asked)
        advanceTimeBy(61.seconds)
        assertEquals("a minute is not over the limit yet", 1, server.asked)
        assertEquals("1 min ago", store.shown.updated)
        advanceTimeBy(30.seconds)
        assertEquals("the snapshot is asked for", 2, server.asked)
    }

    @Test
    fun `a server that never answered leaves nothing to show`() = runTest {
        kept.address = "127.0.0.1:7878"
        server.away(true)
        val store = store()
        assertFalse(store.shown.loaded)
        store.open()
        assertTrue(store.shown.loaded)
        assertTrue(store.shown.offline)
        assertNull(store.shown.snapshot)
    }

    @Test
    fun `old data is called old`() = runTest {
        var now = Fixture.now
        val store = store { now }
        store.connect("127.0.0.1")
        assertFalse(store.shown.isStale)
        now = Fixture.now.plusSeconds(16 * 60)
        server.away(true)
        store.open() // the app comes back to the front
        assertTrue(store.shown.isStale)
        assertEquals("16 min ago", store.shown.updated)
    }

    @Test
    fun `own data needs the login`() = runTest {
        server.asksForLogin()
        server.passphrase = "correct horse battery staple"
        val store = store()
        assertNull("the address is right; the login comes next", store.connect("127.0.0.1"))
        runCurrent()
        assertTrue(store.shown.needsLogin)
        assertNull(store.shown.snapshot)
        assertEquals("nothing is listened to without the login", 0, server.streams)

        assertEquals("That is not the passphrase", store.signIn("a guess"))
        assertTrue(store.shown.needsLogin)

        assertNull(store.signIn("correct horse battery staple"))
        assertFalse(store.shown.needsLogin)
        assertEquals(false, store.shown.snapshot?.isDemo)
    }

    @Test
    fun `a login that ended takes the data off the screen`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        assertNotNull(store.shown.snapshot)
        server.asksForLogin()
        store.open()
        assertTrue(store.shown.needsLogin)
        assertNull("nothing of the owner's own data stays on screen", store.shown.snapshot)
    }

    @Test
    fun `forgetting the server asks for an address again`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        store.forget()
        assertNull(store.shown.address)
        assertNull(store.shown.snapshot)
        assertNull(kept.address)
        assertNull(store().shown.address)
    }

    @Test
    fun `what the owner does goes to the server and its answer is shown`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        val after = Fixture.changed { it.with("fetchedAt", "2026-12-04T18:58:10Z").with("questions", json("[]")) }
        server.actAnswer = Result.success(after)
        val yes = Action("question.answer", id = "q1", answer = "yes")
        assertTrue(store.act(yes))
        assertEquals(listOf(yes), server.acted)
        assertEquals("the answer is everything as it stands now", after, store.shown.snapshot)
        assertNull("nothing needs saying when it simply worked", store.shown.notice)

        assertTrue(store.act(Action("message.sent", id = "m1"), done = "Noted"))
        assertEquals(Notice("Noted"), store.shown.notice)
        store.pause()
    }

    @Test
    fun `what the server does not take is said in words`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        val yes = Action("question.answer", id = "q1", answer = "yes")

        server.actAnswer = Result.failure(ServerProblem.Refused("This question is answered already"))
        assertFalse(store.act(yes))
        assertEquals(Notice("This question is answered already", wrong = true), store.shown.notice)
        assertEquals("nothing changed", Fixture.snapshot, store.shown.snapshot)

        server.actAnswer = Result.failure(ServerProblem.Unreachable())
        store.act(yes)
        assertEquals(Notice("No connection to the server; nothing was changed", wrong = true), store.shown.notice)
        assertTrue(store.shown.offline)

        server.actAnswer = Result.failure(ServerProblem.NotSlackoff())
        store.act(yes)
        assertEquals(Notice("The server refused this", wrong = true), store.shown.notice)

        server.actAnswer = Result.failure(ServerProblem.LoginNeeded())
        store.act(yes)
        assertEquals(Notice("Sign in first", wrong = true), store.shown.notice)
        assertNull(store.shown.snapshot)

        store.dismissNotice()
        assertNull(store.shown.notice)
        store.say("Copied")
        assertEquals(Notice("Copied"), store.shown.notice)
        store.forget()
        assertNull("another server has nothing to say about this one", store.shown.notice)
    }
}
