// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The client against a real connection: a small listener on this machine
// that answers the way the server does and notes what it was sent.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.net.Server
import com.vossforge.slackoff.net.ServerAddress
import com.vossforge.slackoff.net.ServerProblem
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.concurrent.thread

/** Answers every request with what the test chose for its path, and keeps the requests. */
class Listener : AutoCloseable {
    /**
     * @property headers more lines of the head, each with its line end.
     * @property open leaves the connection open after the body: a stream.
     */
    class Answer(val status: String = "200 OK", val type: String = "application/json", val body: String = "", val headers: String = "", val open: Boolean = false)

    private val socket = ServerSocket(0, 50, InetAddress.getLoopbackAddress())
    private val answers = ConcurrentHashMap<String, Answer>()
    private val streams = CopyOnWriteArrayList<Socket>()
    val requests = CopyOnWriteArrayList<String>()
    val port get() = socket.localPort

    init {
        thread(isDaemon = true) {
            try {
                while (true) socket.accept().let { thread(isDaemon = true) { serve(it) } }
            } catch (e: IOException) {
                // closed: the test is over
            }
        }
    }

    fun answer(path: String, answer: Answer) {
        answers[path] = answer
    }

    fun answer(path: String, json: String, status: String = "200 OK") = answer(path, Answer(status, body = json))

    /** Sends more down every connection left open. */
    fun send(text: String) {
        for (stream in streams) stream.getOutputStream().apply { write(text.toByteArray()) }.flush()
    }

    override fun close() {
        socket.close()
        for (stream in streams) stream.close()
    }

    private fun serve(connection: Socket) {
        try {
            val input = connection.getInputStream()
            val head = StringBuilder()
            while (!head.endsWith("\r\n\r\n")) head.append(input.read().takeIf { it >= 0 }?.toChar() ?: return)
            val length = head.lines().firstOrNull { it.lowercase().startsWith("content-length:") }?.substringAfter(":")?.trim()?.toInt() ?: 0
            requests += head.toString() + String(input.readNBytes(length))
            val answer = answers[head.split(" ")[1]] ?: Answer("404 Not Found", body = """{"error":"not_found","message":"There is no such address"}""")
            val body = answer.body.toByteArray()
            val ending = if (answer.open) "Cache-Control: no-store\r\n\r\n" else "Content-Length: ${body.size}\r\nConnection: close\r\n\r\n"
            if (answer.open) streams += connection
            connection.getOutputStream().apply {
                write(("HTTP/1.1 ${answer.status}\r\nContent-Type: ${answer.type}\r\n" + answer.headers + ending).toByteArray())
                write(body)
                flush()
            }
            if (!answer.open) connection.close()
        } catch (e: IOException) {
            // the other side left
        }
    }
}

class ServerTest {
    private val listener = Listener()

    @After
    fun stop() = listener.close()

    private fun server(renamed: Boolean = false) = Server(ServerAddress("http://127.0.0.1:${listener.port}/", if (renamed) "127.0.0.1:7878" else null))

    /** What went wrong, or null when nothing did. */
    private fun problem(work: suspend () -> Unit): ServerProblem? = runBlocking {
        try {
            work()
            null
        } catch (e: ServerProblem) {
            e
        }
    }

    @Test
    fun `the snapshot is read`(): Unit = runBlocking {
        listener.answer("/api/snapshot", Listener.Answer(body = Fixture.text))
        assertEquals(Fixture.snapshot, server().snapshot())
        assertTrue(listener.requests[0].startsWith("GET /api/snapshot HTTP/1.1\r\n"))
        assertTrue("Accept: application/json\r\n" in listener.requests[0])
        assertFalse("the app is no web page: it names no origin", "origin:" in listener.requests[0].lowercase())
    }

    @Test
    fun `the server is called by the name it answers to`(): Unit = runBlocking {
        listener.answer("/api/session", """{"mode":"demo","signedIn":false,"passphraseSet":false}""")
        server(renamed = true).session()
        val hosts = listener.requests[0].split("\r\n").filter { it.lowercase().startsWith("host:") }
        assertEquals("whatever address the phone used to get there", listOf("Host: 127.0.0.1:7878"), hosts)
    }

    @Test
    fun `what is not the server of the app is told apart`() {
        listener.answer("/api/session", Listener.Answer(type = "text/html", body = "<html>a router's page</html>"))
        assertTrue(problem { server().session() } is ServerProblem.NotSlackoff)
        listener.answer("/api/session", """{"hello":"world"}""")
        assertTrue(problem { server().session() } is ServerProblem.NotSlackoff)
        listener.answer("/api/session", Listener.Answer("404 Not Found", "text/plain", "nothing here"))
        assertTrue(problem { server().session() } is ServerProblem.NotSlackoff)
    }

    @Test
    fun `the phone is not sent elsewhere`() {
        listener.answer("/api/session", Listener.Answer("302 Found", body = "", headers = "Location: /elsewhere\r\n"))
        listener.answer("/elsewhere", """{"mode":"demo"}""")
        assertTrue(problem { server().session() } is ServerProblem.NotSlackoff)
        assertEquals("the app asked once and did not follow", 1, listener.requests.size)
    }

    @Test
    fun `refusals come in the words of the server`() {
        listener.answer("/api/snapshot", """{"error":"login_needed","message":"Sign in to the app first"}""", "401 Unauthorized")
        assertTrue(problem { server().snapshot() } is ServerProblem.LoginNeeded)
        listener.answer("/api/snapshot", """{"error":"invalid","message":"This address is not the app's own"}""", "403 Forbidden")
        assertEquals("This address is not the app's own", (problem { server().snapshot() } as? ServerProblem.Refused)?.words)
        listener.answer("/api/login", """{"error":"wrong","message":"That is not the passphrase"}""", "401 Unauthorized")
        assertEquals("That is not the passphrase", (problem { server().signIn("a guess") } as? ServerProblem.Refused)?.words)
    }

    @Test
    fun `nobody at the address`() {
        val gone = server()
        listener.close()
        assertTrue(problem { gone.snapshot() } is ServerProblem.Unreachable)
    }

    @Test
    fun `the passphrase travels in the body and nowhere else`(): Unit = runBlocking {
        listener.answer("/api/login", """{"ok":true}""")
        server().signIn("correct horse battery staple")
        val request = listener.requests[0]
        assertTrue(request.startsWith("POST /api/login HTTP/1.1\r\n"))
        assertTrue("Content-Type: application/json\r\n" in request)
        assertTrue(request.endsWith("""{"passphrase":"correct horse battery staple"}"""))
        assertEquals("once, in the body", 2, request.split("correct horse").size)
    }

    @Test
    fun `the login is kept for as long as the app runs`(): Unit = runBlocking {
        listener.answer("/api/login", Listener.Answer(body = """{"ok":true}""", headers = "Set-Cookie: slackoff_session=pretend; Path=/; HttpOnly; SameSite=Strict\r\n"))
        listener.answer("/api/snapshot", Listener.Answer(body = Fixture.text))
        val server = server(renamed = true)
        server.signIn("correct horse battery staple")
        server.snapshot()
        assertTrue("the next request carries it", "Cookie: slackoff_session=pretend\r\n" in listener.requests[1])
        server().snapshot()
        assertFalse("an app that was started again has none", "cookie:" in listener.requests[2].lowercase())
    }

    @Test
    fun `what the owner does is posted and answered with everything`(): Unit = runBlocking {
        listener.answer("/api/action", """{"snapshot":${Fixture.text}}""")
        assertEquals(Fixture.snapshot, server().act(Action("question.answer", id = "q1", answer = "yes")))
        val request = listener.requests[0]
        assertTrue(request.startsWith("POST /api/action HTTP/1.1\r\n"))
        assertTrue("Content-Type: application/json\r\n" in request)
        assertEquals("only what is set travels", json("""{"type":"question.answer","id":"q1","answer":"yes"}"""), json(request.substringAfter("\r\n\r\n")))

        listener.answer("/api/action", """{"error":"invalid","message":"This question is answered already"}""", "400 Bad Request")
        assertEquals("This question is answered already", (problem { server().act(Action("question.answer", id = "q1", answer = "no")) } as? ServerProblem.Refused)?.words)
        listener.answer("/api/action", """{"ok":true}""")
        assertTrue(problem { server().act(Action("message.sent", id = "m1")) } is ServerProblem.NotSlackoff)
    }

    @Test
    fun `the stream gives every snapshot as it arrives`(): Unit = runBlocking {
        listener.answer("/api/events", Listener.Answer(type = "text/event-stream", body = "retry: 5000\n\nevent: snapshot\ndata: ${Fixture.tree}\n\n", open = true))
        val heard = Channel<Snapshot>(Channel.UNLIMITED)
        val listening = launch {
            try {
                server().events().collect { heard.send(it) }
            } catch (e: ServerProblem) {
                // a connection cut from the other side may end the stream this way
            } finally {
                heard.close()
            }
        }
        assertEquals(Fixture.snapshot, withTimeout(5000) { heard.receive() })
        assertTrue("Accept: text/event-stream\r\n" in listener.requests[0])

        listener.send(": still here\n\nevent: snapshot\ndata: {broken\n\nevent: snapshot\ndata: {\"fetchedAt\":\"2026-12-04T19:00:00Z\",\"app\":{\"mode\":\"demo\"}}\n\n")
        assertEquals("a broken frame is skipped, the next one is read", "2026-12-04T19:00:00Z", withTimeout(5000) { heard.receive() }.fetchedAt)

        listener.close()
        assertTrue("a stream that ended gives nothing more", withTimeout(5000) { heard.receiveCatching() }.isClosed)
        listening.join()
    }

    @Test
    fun `a stream that needs the login says so`() {
        listener.answer("/api/events", """{"error":"login_needed","message":"Sign in to the app first"}""", "401 Unauthorized")
        assertTrue(problem { server().events().collect {} } is ServerProblem.LoginNeeded)
    }
}
