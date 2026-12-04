// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The server, as the app talks to it: the same addresses the browser client
// uses. Nothing is kept on the phone: no cache, and the login lives in
// memory only, so it ends when the app is closed.

package com.vossforge.slackoff.net

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.flag
import com.vossforge.slackoff.model.jsonObject
import com.vossforge.slackoff.model.text
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.channels.trySendBlocking
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.Call
import okhttp3.Callback
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.io.IOException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit.SECONDS
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/** What the server says about the login; it gives nothing else away. */
data class SessionInfo(val mode: String = "demo", val passphraseSet: Boolean = false, val signedIn: Boolean = false) {
    /** The owner's own data is on the server and this phone has no login for it. */
    val needsLogin get() = mode == "real" && !signedIn
}

sealed class ServerProblem : Exception() {
    /** No answer at all: the computer is off, asleep, or not in reach. */
    class Unreachable : ServerProblem()

    /** The server holds the owner's own data and wants the passphrase first. */
    class LoginNeeded : ServerProblem()

    /** The server answered and said no, in its own words. */
    class Refused(val words: String) : ServerProblem()

    /** Something answers at the address, and it is not this app's server. */
    class NotSlackoff : ServerProblem()
}

/** What the app needs from a server; the tests put a pretend one in its place. Every failure is a [ServerProblem]. */
interface Backend {
    suspend fun session(): SessionInfo

    suspend fun snapshot(): Snapshot

    /** Every new snapshot, for as long as the connection holds. */
    fun events(): Flow<Snapshot>

    suspend fun signIn(passphrase: String)

    /** Sends one thing the owner did; the answer is everything as it stands after it. */
    suspend fun act(action: Action): Snapshot
}

class Server(private val address: ServerAddress) : Backend {
    private val http = OkHttpClient.Builder()
        .cookieJar(Cookies())
        .callTimeout(15, SECONDS)
        // the app's server never sends the phone elsewhere; what does is not it
        .followRedirects(false)
        .followSslRedirects(false)
        .build()

    // the server says "still here" every 25 seconds; silence this long means it is gone
    private val stream = http.newBuilder().callTimeout(0, SECONDS).readTimeout(70, SECONDS).build()

    override suspend fun session(): SessionInfo {
        val said = read(request("api/session"))
        if ("mode" !in said) throw ServerProblem.NotSlackoff()
        return SessionInfo(said.text("mode", "demo"), said.flag("passphraseSet"), said.flag("signedIn"))
    }

    override suspend fun snapshot(): Snapshot = Snapshot.of(read(request("api/snapshot")))

    override suspend fun signIn(passphrase: String) {
        read(request("api/login", post = buildJsonObject { put("passphrase", passphrase) }.toString()))
    }

    override suspend fun act(action: Action): Snapshot {
        val after = read(request("api/action", post = action.json()))["snapshot"] as? JsonObject ?: throw ServerProblem.NotSlackoff()
        return Snapshot.of(after)
    }

    override fun events(): Flow<Snapshot> = callbackFlow {
        val call = stream.newCall(request("api/events", accept = "text/event-stream"))
        call.enqueue(object : Callback {
            override fun onFailure(call: Call, e: IOException) {
                close(ServerProblem.Unreachable())
            }

            override fun onResponse(call: Call, response: Response) {
                try {
                    response.use {
                        check(it.code, null)
                        val parser = EventStreamParser()
                        val lines = it.body.source()
                        while (true) {
                            val event = parser.take(lines.readUtf8Line() ?: break) ?: continue
                            // a broken frame is skipped
                            if (event.name == "snapshot") Snapshot.parse(event.data)?.let { snap -> trySendBlocking(snap) }
                        }
                    }
                    close()
                } catch (e: ServerProblem) {
                    close(e)
                } catch (e: IOException) {
                    close(ServerProblem.Unreachable())
                }
            }
        })
        awaitClose { call.cancel() }
    }

    private fun request(path: String, post: String? = null, accept: String = "application/json"): Request {
        // an address the phone cannot even write down is one it cannot reach
        val asked = Request.Builder().url((address.base + path).toHttpUrlOrNull() ?: throw ServerProblem.Unreachable()).header("Accept", accept)
        address.hostHeader?.let { asked.header("Host", it) }
        // as bytes, so that the type is sent as written
        if (post != null) asked.post(post.toByteArray().toRequestBody("application/json".toMediaType()))
        return asked.build()
    }

    private suspend fun read(request: Request): JsonObject {
        val (code, body) = http.newCall(request).answer()
        check(code, body)
        // an answer of another shape comes from something that is not this app's server
        return jsonObject(body) ?: throw ServerProblem.NotSlackoff()
    }

    /** Turns an answer that is not a yes into what it means. A stream has no body to read. */
    private fun check(code: Int, body: String?) {
        if (code in 200..299) return
        if (body == null) throw if (code == 401) ServerProblem.LoginNeeded() else ServerProblem.Refused("The server did not answer")
        val refusal = jsonObject(body)
        val error = refusal?.text("error").orEmpty()
        if (refusal == null || error.isEmpty()) throw ServerProblem.NotSlackoff()
        if (code == 401 && error == "login_needed") throw ServerProblem.LoginNeeded()
        throw ServerProblem.Refused(refusal.text("message").ifEmpty { "The server refused this" })
    }
}

/** The whole answer, or [ServerProblem.Unreachable]; a caller that stops waiting ends the call. */
private suspend fun Call.answer(): Pair<Int, String> = suspendCancellableCoroutine { waiting ->
    waiting.invokeOnCancellation { cancel() }
    enqueue(object : Callback {
        override fun onFailure(call: Call, e: IOException) {
            waiting.resumeWithException(ServerProblem.Unreachable())
        }

        override fun onResponse(call: Call, response: Response) {
            val answer = try {
                response.use { it.code to it.body.string() }
            } catch (e: IOException) {
                return waiting.resumeWithException(ServerProblem.Unreachable())
            }
            waiting.resume(answer)
        }
    })
}

/** The login, kept in memory for as long as the app runs and written nowhere. */
private class Cookies : CookieJar {
    private val kept = ConcurrentHashMap<String, Cookie>()

    override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
        for (cookie in cookies) kept[cookie.name] = cookie
    }

    override fun loadForRequest(url: HttpUrl): List<Cookie> {
        kept.values.removeIf { it.expiresAt < System.currentTimeMillis() }
        return kept.values.filter { it.matches(url) }
    }
}
