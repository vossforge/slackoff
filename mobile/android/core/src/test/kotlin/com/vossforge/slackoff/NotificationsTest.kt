// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Notifications against a pretend phone and a pretend server: what rings,
// what stays quiet, and what the server is told. The wire itself is tested
// against the small listener of ServerTest.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.AttentionItem
import com.vossforge.slackoff.model.Note
import com.vossforge.slackoff.net.Server
import com.vossforge.slackoff.net.ServerAddress
import com.vossforge.slackoff.net.ServerProblem
import com.vossforge.slackoff.net.SessionInfo
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** A phone whose permission the test sets, and which notes what it showed. */
class PretendBell : Bell {
    var allowing = true
    var looking = false
    val rung = mutableListOf<Note>()

    override fun allowed() = allowing
    override fun ring(note: Note) {
        rung += note
    }

    override fun lookEvery(on: Boolean) {
        looking = on
    }

    override var key: String? = null
    override var token: String? = null
    override var seen: Set<String>? = null
}

private class Wishes(override var address: String? = null, override var notify: Boolean = false) : Remembered

private fun item(id: String, open: String = "task:$id") = AttentionItem(id, "question", "A question waits for your answer", open)

@OptIn(ExperimentalCoroutinesApi::class)
class NotificationsTest {
    private val remembered = Wishes()
    private val server = PretendServer()
    private val bell = PretendBell()

    private fun TestScope.store() = Store(remembered, backgroundScope, { Fixture.now }, bell = bell) { server }

    private suspend fun TestScope.connected() = store().also { it.connect("127.0.0.1") }

    @Test
    fun `the first look only notes what waits, and later ones ring for what is new`() {
        val (none, seen) = Note.told(null, listOf(item("a"), item("b")))
        assertTrue(none.isEmpty())
        assertEquals(setOf("a", "b"), seen)
        val (one, after) = Note.told(seen, listOf(item("b"), item("c")))
        assertEquals(listOf(Note("c", "Slackoff", "A question waits for your answer", "task:c")), one)
        assertEquals("what went away is forgotten, so the list stays small", setOf("b", "c"), after)
        val (many, _) = Note.told(emptySet(), (1..4).map { item("n$it") })
        assertEquals(listOf(Note("attention", "Slackoff", "4 new things wait for you", "home")), many)
        assertEquals(3, Note.told(emptySet(), (1..3).map { item("n$it") }).first.size)
    }

    @Test
    fun `a tap opens the page of the thing that waits`() {
        assertEquals(mapOf("task" to "LAN-204"), AttentionItem.opening("task:LAN-204"))
        assertEquals(mapOf("page" to "pulls", "changes" to "pr:9"), AttentionItem.opening("changes:pr:9"))
        assertEquals(mapOf("page" to "pulls", "review" to "r1"), AttentionItem.opening("review:r1"))
        assertEquals(emptyMap<String, String>(), AttentionItem.opening("home"))
        assertEquals(emptyMap<String, String>(), AttentionItem.opening("task:"))
        assertEquals(emptyMap<String, String>(), AttentionItem.opening("elsewhere:x"))
    }

    @Test
    fun `turned on, the phone is known to the server and looks in the background`() = runTest {
        val store = connected()
        assertNull(store.notify(true))
        assertTrue(store.state.value.notify)
        assertTrue(remembered.notify)
        assertEquals("k1", bell.key)
        assertTrue("the server sends no push, so the phone looks itself", bell.looking)
    }

    @Test
    fun `with pushes from the server the phone does not look as well`() = runTest {
        server.pushes = true
        bell.looking = true
        val store = connected()
        store.notify(true)
        assertFalse(bell.looking)
    }

    @Test
    fun `without the phone's permission nothing is turned on`() = runTest {
        bell.allowing = false
        val store = connected()
        assertEquals(Notifications.NOT_ALLOWED, store.notify(true))
        assertFalse(store.state.value.notify)
        assertEquals(Notifications.NOT_ALLOWED, store.state.value.notifyProblem)
        assertTrue(server.devices.isEmpty())
    }

    @Test
    fun `a server with the owner's data wants the login before it knows a new phone`() = runTest {
        val store = connected()
        server.asksForLogin()
        assertEquals("Sign in first", store.notify(true))
        assertFalse(remembered.notify)
    }

    @Test
    fun `turned off, the server forgets the phone`() = runTest {
        val store = connected()
        store.notify(true)
        store.notify(false)
        runCurrent()
        assertFalse(remembered.notify)
        assertNull(bell.key)
        assertFalse(bell.looking)
        assertTrue(server.devices.isEmpty())
    }

    @Test
    fun `another address, or none, ends the notifications of the old one`() = runTest {
        val store = connected()
        store.notify(true)
        store.forget()
        runCurrent()
        assertFalse(remembered.notify)
        assertTrue(server.devices.isEmpty())

        val again = connected()
        again.notify(true)
        again.connect("127.0.0.2")
        runCurrent()
        assertFalse(again.state.value.notify)
        assertTrue(server.devices.isEmpty())
    }

    @Test
    fun `signing out ends the notifications`() = runTest {
        val store = connected()
        store.notify(true)
        store.signOut()
        runCurrent()
        assertFalse(remembered.notify)
        assertTrue(server.devices.isEmpty())
    }

    @Test
    fun `each opening tells the server again, and a forgotten phone registers anew`() = runTest {
        val store = connected()
        store.notify(true)
        bell.token = "t2"
        store.open()
        assertEquals("t2", server.devices["k1"])
        server.devices.clear() // the server's list was reset
        store.open()
        assertEquals(setOf(bell.key), server.devices.keys)
        assertFalse(bell.key == "k1")
        assertTrue(store.state.value.notify)
    }

    @Test
    fun `the look rings for what is new and only then`() = runTest {
        val store = connected()
        server.waiting = listOf(item("a"))
        store.notify(true)
        val looks = store.notifications
        assertTrue(looks.look(server))
        assertTrue("the first look rings for nothing", bell.rung.isEmpty())
        server.waiting = listOf(item("a"), item("b"))
        looks.look(server)
        assertEquals(listOf("b"), bell.rung.map { it.id })
        looks.look(server)
        assertEquals(1, bell.rung.size)
    }

    @Test
    fun `a look that cannot reach the server changes nothing`() = runTest {
        val store = connected()
        store.notify(true)
        server.sessionAnswer = Result.failure(ServerProblem.Unreachable())
        assertTrue(store.notifications.look(server))
        assertTrue(remembered.notify)
        assertEquals("k1", bell.key)
    }

    @Test
    fun `a look the server does not know turns the notifications off`() = runTest {
        val store = connected()
        store.notify(true)
        server.devices.clear()
        assertFalse(store.notifications.look(server))
        assertFalse(remembered.notify)
        assertNull(bell.key)
    }

    @Test
    fun `a push rings while the notifications are on, and is not told again by the look`() = runTest {
        val store = connected()
        server.waiting = listOf(item("a"))
        store.notify(true)
        store.notifications.look(server)
        val note = Note("b", "Slackoff", "A question waits for your answer", "task:b")
        store.notifications.pushed(note)
        assertEquals(listOf(note), bell.rung)
        server.waiting = listOf(item("a"), item("b"))
        store.notifications.look(server)
        assertEquals(1, bell.rung.size)
        store.notify(false)
        store.notifications.pushed(note)
        assertEquals(1, bell.rung.size)
    }

    @Test
    fun `a new push token is given to the server`() = runTest {
        val store = connected()
        store.notify(true)
        store.notifications.tokenArrived("fresh", server)
        assertEquals("fresh", server.devices["k1"])
        assertEquals("fresh", bell.token)
    }

    @Test
    fun `turned off, nothing is looked at or told`() = runTest {
        connected()
        val looks = Notifications(remembered, bell)
        assertFalse(looks.look(server))
        looks.tokenArrived("t", server)
        assertEquals(0, server.registrations)
        server.sessionAnswer = Result.success(SessionInfo())
    }
}

/** The addresses for notifications, on a real connection. */
class NotificationsWireTest {
    private val listener = Listener()

    @After
    fun stop() = listener.close()

    private val server get() = Server(ServerAddress("http://127.0.0.1:${listener.port}/", null))

    @Test
    fun `a phone is registered, and the key goes only in a header`(): Unit = runBlocking {
        listener.answer("/api/devices", """{"id":"d1","key":"secretkey","push":true}""")
        val got = server.registerDevice("android", "tok", null)
        assertEquals("d1", got.id)
        assertEquals("secretkey", got.key)
        assertTrue(got.push)
        val first = listener.requests[0]
        assertTrue(first.startsWith("POST /api/devices HTTP/1.1\r\n"))
        assertTrue("Content-Type: application/json" in first)
        assertTrue(first.endsWith("""{"platform":"android","token":"tok"}"""))
        assertFalse("authorization:" in first.lowercase())

        listener.answer("/api/devices", """{"id":"d1","push":false}""")
        val again = server.registerDevice("android", "", "secretkey")
        assertNull(again.key)
        assertTrue("Authorization: Bearer secretkey\r\n" in listener.requests[1])
        assertFalse("secretkey" in listener.requests[1].lines()[0])
    }

    @Test
    fun `what waits is read with the key`(): Unit = runBlocking {
        listener.answer(
            "/api/attention",
            """{"mode":"real","items":[{"id":"q1","kind":"question","text":"A question waits","open":"task:LAN-1"},{"kind":"x"}]}""",
        )
        val said = server.attention("k")
        assertEquals("real", said.mode)
        assertEquals(listOf(AttentionItem("q1", "question", "A question waits", "task:LAN-1")), said.items)
        assertTrue(listener.requests[0].startsWith("GET /api/attention HTTP/1.1\r\n"))
        assertTrue("Authorization: Bearer k\r\n" in listener.requests[0])
    }

    @Test
    fun `the server's answers about a phone are told apart`(): Unit = runBlocking {
        listener.answer("/api/attention", """{"error":"device_unknown","message":"This phone is not known"}""", "401 Unauthorized")
        assertTrue(problem { server.attention("k") } is ServerProblem.DeviceUnknown)
        listener.answer("/api/attention", """{"error":"login_needed","message":"Sign in"}""", "401 Unauthorized")
        assertTrue(problem { server.attention("k") } is ServerProblem.LoginNeeded)
        listener.answer("/api/devices", """{"error":"refused","message":"This run of the app sends no notifications"}""", "409 Conflict")
        val refused = problem { server.registerDevice("android", "", null) }
        assertEquals("This run of the app sends no notifications", (refused as ServerProblem.Refused).words)
        listener.answer("/api/devices", """{"ok":true}""")
        server.forgetDevice("k")
        assertTrue(listener.requests.last().startsWith("DELETE /api/devices HTTP/1.1\r\n"))
        assertTrue("Authorization: Bearer k\r\n" in listener.requests.last())
    }

    private fun problem(work: suspend () -> Unit): ServerProblem? = runBlocking {
        try {
            work()
            null
        } catch (e: ServerProblem) {
            e
        }
    }
}
