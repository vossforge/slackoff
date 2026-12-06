// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The server, as the app talks to it: the same addresses the browser client
// uses. Nothing is kept on the phone: no cache, and the login lives in
// memory only, so it ends when the app is closed.

package com.vossforge.slackoff.net

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Attached
import com.vossforge.slackoff.model.Attention
import com.vossforge.slackoff.model.Registered
import com.vossforge.slackoff.model.CodeAnswer
import com.vossforge.slackoff.model.Conversation
import com.vossforge.slackoff.model.DiffFile
import com.vossforge.slackoff.model.ChatContext
import com.vossforge.slackoff.model.NoteText
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.Team
import com.vossforge.slackoff.model.diffFiles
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
data class SessionInfo(
    val mode: String = "demo",
    val passphraseSet: Boolean = false,
    val signedIn: Boolean = false,
    /** The server keeps what it is given, so the owner's own data can be connected to it. */
    val canConnect: Boolean = false,
) {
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

    /** The server does not know the key this phone has for notifications. */
    class DeviceUnknown : ServerProblem()
}

/** What the app needs from a server; the tests put a pretend one in its place. Every failure is a [ServerProblem]. */
interface Backend {
    suspend fun session(): SessionInfo

    suspend fun snapshot(): Snapshot

    /** Every new snapshot, for as long as the connection holds. */
    fun events(): Flow<Snapshot>

    suspend fun signIn(passphrase: String)

    /** Ends the login of this phone. */
    suspend fun signOut()

    /** Sends one thing the owner did; the answer is everything as it stands after it. */
    suspend fun act(action: Action): Snapshot

    /** Applies the assistant's change to the app's own code ("apply"), or forgets a failed try ("dismiss"). */
    suspend fun applyCode(what: String): Snapshot = throw ServerProblem.Refused("This app has no code of its own to apply")

    /** The changes of a pull request, read when its page is opened. */
    suspend fun diff(id: String): List<DiffFile>

    /** A conversation with the assistant by its name: "general", "review:<id>", "task:<key>". */
    suspend fun conversation(scope: String): Conversation

    /** Something written down about a project, read when its page is opened. */
    suspend fun note(project: String, note: String): NoteText

    /** A waiting chat message and the messages around it, read when it is opened; [fresh] reads them again. */
    suspend fun chat(id: String, fresh: Boolean): ChatContext = throw ServerProblem.Refused("This message is not there anymore")

    /** The team lead's view, read when its page is opened; while it is off the server refuses it. */
    suspend fun team(): Team = throw ServerProblem.Refused("The team view is off")

    /** One file of a pull request as the pull request leaves it. */
    suspend fun code(id: String, file: String): CodeAnswer

    /** Every file of the project as the pull request leaves it. */
    suspend fun codeFiles(id: String): CodeAnswer

    /** The lines on which a name stands, in the project as the pull request leaves it. */
    suspend fun findInCode(id: String, word: String): CodeAnswer

    /** Sends a picture or a recording to go with the next message of a conversation; it is prepared at once. */
    suspend fun attach(data: ByteArray, name: String, conversation: String): Attached

    /** Forgets a file that was attached and is not to be sent. */
    suspend fun detach(id: String)

    /** Gives the assistant one file to know; the answer is everything as it stands after it. */
    suspend fun giveFile(data: ByteArray, name: String): Snapshot

    /**
     * Tells the server about this phone for notifications: new without [key], or again with it and the
     * latest push [token] ("" while there is none).
     */
    suspend fun registerDevice(platform: String, token: String, key: String?): Registered = throw ServerProblem.Refused(NO_NOTIFICATIONS)

    /** Asks the server to forget this phone. */
    suspend fun forgetDevice(key: String) {}

    /** What waits for the owner, asked with this phone's key. */
    suspend fun attention(key: String): Attention = throw ServerProblem.Refused(NO_NOTIFICATIONS)
}

private const val NO_NOTIFICATIONS = "This server sends no notifications"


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
        return SessionInfo(said.text("mode", "demo"), said.flag("passphraseSet"), said.flag("signedIn"), said.flag("canConnect"))
    }

    override suspend fun snapshot(): Snapshot = Snapshot.of(read(request("api/snapshot")))

    override suspend fun signIn(passphrase: String) {
        read(request("api/login", post = buildJsonObject { put("passphrase", passphrase) }.toString()))
    }

    override suspend fun signOut() {
        read(request("api/logout", post = "{}"))
    }

    override suspend fun act(action: Action): Snapshot {
        val after = read(request("api/action", post = action.json()))["snapshot"] as? JsonObject ?: throw ServerProblem.NotSlackoff()
        return Snapshot.of(after)
    }

    override suspend fun applyCode(what: String): Snapshot {
        val body = buildJsonObject { put("do", what) }.toString()
        val after = read(request("api/apply", post = body))["snapshot"] as? JsonObject ?: throw ServerProblem.NotSlackoff()
        return Snapshot.of(after)
    }

    override suspend fun diff(id: String): List<DiffFile> = read(request("api/diff", query = "id" to id)).diffFiles() ?: throw ServerProblem.NotSlackoff()

    override suspend fun conversation(scope: String): Conversation {
        // a task's conversation comes with what else is read about the task
        val said = if (scope.startsWith("task:")) {
            Conversation.ofTask(read(request("api/task", query = "key" to scope.removePrefix("task:"))))
        } else {
            Conversation.of(read(request("api/conversation", query = "scope" to scope)))
        }
        return said ?: throw ServerProblem.NotSlackoff()
    }

    override suspend fun note(project: String, note: String): NoteText =
        NoteText.of(read(request("api/note", query = "note" to note, and = "project" to project))) ?: throw ServerProblem.NotSlackoff()

    override suspend fun chat(id: String, fresh: Boolean): ChatContext =
        ChatContext.of(read(request("api/chat", query = "id" to id, and = ("fresh" to "1").takeIf { fresh }))) ?: throw ServerProblem.NotSlackoff()

    override suspend fun team(): Team = Team.of(read(request("api/team"))) ?: throw ServerProblem.NotSlackoff()

    override suspend fun code(id: String, file: String) = CodeAnswer.of(read(request("api/code", query = "id" to id, and = "file" to file)))

    override suspend fun codeFiles(id: String) = CodeAnswer.of(read(request("api/code", query = "id" to id)))

    override suspend fun findInCode(id: String, word: String) = CodeAnswer.of(read(request("api/code", query = "id" to id, and = "word" to word)))

    override suspend fun attach(data: ByteArray, name: String, conversation: String): Attached {
        // the name and the conversation travel in headers, so they are in no address and no log
        val headers = mapOf("X-File-Name" to writtenOut(name).take(200), "X-Conversation" to writtenOut(conversation))
        val file = read(request("api/attachment", bytes = data, headers = headers))["file"] as? JsonObject ?: throw ServerProblem.NotSlackoff()
        return Attached.of(file)
    }

    override suspend fun detach(id: String) {
        read(request("api/attachment", query = "id" to id, method = "DELETE"))
    }

    override suspend fun giveFile(data: ByteArray, name: String): Snapshot {
        val after = read(request("api/knowledge", bytes = data, headers = mapOf("X-File-Name" to writtenOut(name).take(200))))["snapshot"] as? JsonObject
        return Snapshot.of(after ?: throw ServerProblem.NotSlackoff())
    }

    override suspend fun registerDevice(platform: String, token: String, key: String?): Registered {
        val body = buildJsonObject {
            put("platform", platform)
            put("token", token)
        }.toString()
        val said = read(request("api/devices", post = body, headers = bearer(key)))
        val id = said.text("id")
        if (id.isEmpty()) throw ServerProblem.NotSlackoff()
        return Registered(id, said.text("key").ifEmpty { null }, said.flag("push"))
    }

    override suspend fun forgetDevice(key: String) {
        read(request("api/devices", method = "DELETE", headers = bearer(key)))
    }

    override suspend fun attention(key: String): Attention {
        val said = read(request("api/attention", headers = bearer(key)))
        if ("items" !in said) throw ServerProblem.NotSlackoff()
        return Attention.of(said)
    }

    /** The key goes in a header only, so it is in no address and no log. */
    private fun bearer(key: String?) = key?.let { mapOf("Authorization" to "Bearer $it") }.orEmpty()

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

    private fun request(
        path: String,
        query: Pair<String, String>? = null,
        and: Pair<String, String>? = null,
        post: String? = null,
        accept: String = "application/json",
        bytes: ByteArray? = null,
        headers: Map<String, String> = emptyMap(),
        method: String? = null,
    ): Request {
        // every sign that means something in an address is written out, so an id with "#" or "&" in it arrives whole
        val asks = listOfNotNull(query, and).joinToString("&") { (name, value) -> "$name=" + writtenOut(value) }
        val where = address.base + path + if (asks.isEmpty()) "" else "?$asks"
        // an address the phone cannot even write down is one it cannot reach
        val asked = Request.Builder().url(where.toHttpUrlOrNull() ?: throw ServerProblem.Unreachable()).header("Accept", accept)
        address.hostHeader?.let { asked.header("Host", it) }
        // as bytes, so that the type is sent as written
        if (post != null) asked.post(post.toByteArray().toRequestBody("application/json".toMediaType()))
        // a file goes as it is
        if (bytes != null) asked.post(bytes.toRequestBody("application/octet-stream".toMediaType()))
        for ((name, value) in headers) asked.header(name, value)
        if (method == "DELETE") asked.delete()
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
        if (code == 401 && error == "device_unknown") throw ServerProblem.DeviceUnknown()
        throw ServerProblem.Refused(refusal.text("message").ifEmpty { "The server refused this" })
    }
}

/** A value as it stands in an address: letters, digits and "-._~" as they are, every other byte by its number. */
private fun writtenOut(value: String) = value.toByteArray().joinToString("") { byte ->
    val sign = byte.toInt().toChar()
    if (byte >= 0 && (sign.isLetterOrDigit() || sign in "-._~")) sign.toString() else "%%%02X".format(byte.toInt() and 0xff)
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
