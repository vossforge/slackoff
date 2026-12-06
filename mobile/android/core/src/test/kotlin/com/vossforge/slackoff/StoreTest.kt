// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The store against a pretend server: what the owner sees when the server
// answers, stays silent, sends news, or asks for the login. Time is the
// test's own, so waiting half a minute takes no time at all.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.ChatContext
import com.vossforge.slackoff.model.ChatMessage
import com.vossforge.slackoff.model.ChatRead
import com.vossforge.slackoff.model.Attached
import com.vossforge.slackoff.model.Attention
import com.vossforge.slackoff.model.AttentionItem
import com.vossforge.slackoff.model.Registered
import com.vossforge.slackoff.model.CodeAnswer
import com.vossforge.slackoff.model.Changes
import com.vossforge.slackoff.model.CodeView
import com.vossforge.slackoff.model.Files
import com.vossforge.slackoff.model.ChatLine
import com.vossforge.slackoff.model.Conversation
import com.vossforge.slackoff.model.DiffFile
import com.vossforge.slackoff.model.HomeSection
import com.vossforge.slackoff.model.NoteRead
import com.vossforge.slackoff.model.NoteText
import com.vossforge.slackoff.model.Pending
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.net.Backend
import com.vossforge.slackoff.net.ServerProblem
import com.vossforge.slackoff.net.SessionInfo
import kotlinx.coroutines.ExperimentalCoroutinesApi
import com.vossforge.slackoff.model.ChatLook
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.JsonObject
import kotlinx.coroutines.async
import kotlinx.coroutines.CompletableDeferred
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

    /** While set, the server takes its time to answer what the owner did. */
    var actWaits: CompletableDeferred<Unit>? = null
    /** Runs while the server has the action and has not answered yet. */
    var whileActing: () -> Unit = {}

    override suspend fun act(action: Action): Snapshot {
        acted += action
        whileActing()
        actWaits?.await()
        return actAnswer.getOrThrow()
    }

    /** Which changes were asked for, in order, and what the server says to the next asking. */
    val diffsAsked = mutableListOf<String>()
    var diffAnswer: Result<List<DiffFile>> = Result.success(Fixture.files)

    override suspend fun diff(id: String): List<DiffFile> {
        diffsAsked += id
        return diffAnswer.getOrThrow()
    }

    /** The conversations the server holds by name, and which were asked for, in order. */
    val talks = mutableMapOf("general" to Fixture.talk, "task:LAN-204" to Fixture.taskTalk)
    val talksAsked = mutableListOf<String>()

    override suspend fun conversation(scope: String): Conversation {
        talksAsked += scope
        return talks[scope] ?: throw ServerProblem.Refused("No such conversation")
    }

    /** Which notes were asked for, in order, and what the server says to the next asking. */
    val notesAsked = mutableListOf<String>()
    var noteAnswer: Result<NoteText> = Result.success(Fixture.note)

    override suspend fun note(project: String, note: String): NoteText {
        notesAsked += "$project/$note"
        return noteAnswer.getOrThrow()
    }

    /** Which chat messages were opened, in order ("!" when asked fresh), and what the server says each time. */
    val chatsAsked = mutableListOf<String>()
    val chatAnswers = ArrayDeque<Result<ChatContext>>()

    override suspend fun chat(id: String, fresh: Boolean): ChatContext {
        chatsAsked += id + if (fresh) "!" else ""
        return chatAnswers.removeFirst().getOrThrow()
    }

    /** What was asked of the code, in order, and what the server says to it. */
    val codeAsked = mutableListOf<String>()
    var codeAnswer: Result<CodeAnswer> = Result.success(CodeAnswer())

    override suspend fun code(id: String, file: String): CodeAnswer {
        codeAsked += "$id file $file"
        return codeAnswer.getOrThrow()
    }

    override suspend fun codeFiles(id: String): CodeAnswer {
        codeAsked += "$id files"
        return codeAnswer.getOrThrow()
    }

    override suspend fun findInCode(id: String, word: String): CodeAnswer {
        codeAsked += "$id word $word"
        return codeAnswer.getOrThrow()
    }

    /** The files sent, by name, and the ones forgotten again. */
    val attached = mutableListOf<String>()
    val detached = mutableListOf<String>()
    var attachAnswer: Result<Attached> = Result.success(Attached("f1", "picture", "shot.png"))

    override suspend fun attach(data: ByteArray, name: String, conversation: String): Attached {
        attached += "$conversation/$name"
        return attachAnswer.getOrThrow()
    }

    override suspend fun detach(id: String) {
        detached += id
    }

    val given = mutableListOf<String>()

    override suspend fun giveFile(data: ByteArray, name: String): Snapshot {
        given += name
        return actAnswer.getOrThrow()
    }

    override suspend fun signIn(passphrase: String) {
        if (passphrase != this.passphrase) throw ServerProblem.Refused("That is not the passphrase")
        sessionAnswer = Result.success(SessionInfo("real", passphraseSet = true, signedIn = true))
        snapshotAnswer = Result.success(Fixture.own)
    }

    /** How many times the login was ended. */
    var signedOut = 0

    override suspend fun signOut() {
        signedOut++
        val said = sessionAnswer.getOrNull() ?: return
        sessionAnswer = Result.success(said.copy(signedIn = false))
        if (said.mode == "real") snapshotAnswer = Result.failure(ServerProblem.LoginNeeded())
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

    /** The phones known for notifications, by key, with their push token; whether the server pushes; what waits. */
    val devices = mutableMapOf<String, String>()
    var pushes = false
    var waiting = listOf<AttentionItem>()
    var registrations = 0

    override suspend fun registerDevice(platform: String, token: String, key: String?): Registered {
        val said = sessionAnswer.getOrThrow()
        registrations++
        if (key == null) {
            if (said.passphraseSet && !said.signedIn) throw ServerProblem.LoginNeeded()
            val made = "k${registrations}"
            devices[made] = token
            return Registered("d-$made", made, pushes)
        }
        if (key !in devices) throw ServerProblem.DeviceUnknown()
        devices[key] = token
        return Registered("d-$key", null, pushes)
    }

    override suspend fun forgetDevice(key: String) {
        devices -= key
    }

    override suspend fun attention(key: String): Attention {
        sessionAnswer.getOrThrow()
        if (key !in devices) throw ServerProblem.DeviceUnknown()
        return Attention("demo", waiting)
    }
}

class Kept(override var address: String? = null, override var fullAnswers: Boolean = true) : Remembered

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
        assertEquals("replies:lantern/web#388", store.shown.home?.sections?.get(1)?.cards?.first()?.id) // each block in the server's order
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
    fun `the refresh button turns from the press on, until the reading is over`() = runTest {
        var now = Fixture.now
        val store = store { now }
        store.connect("127.0.0.1")
        assertFalse(store.shown.refreshing)
        fun at(time: String, looking: Boolean) = Fixture.changed { tree ->
            tree.with("fetchedAt", time).with("chat", JsonObject(tree["chat"]!!.jsonObject + ("looking" to JsonPrimitive(looking))))
        }

        // pressed: it turns before the server has answered, and Home says it is looking
        val slow = CompletableDeferred<Unit>()
        server.actWaits = slow
        server.actAnswer = Result.success(at("2026-12-04T18:58:10Z", true))
        val pressed = async { store.refreshContext() }
        runCurrent()
        assertTrue("it turns at once", store.shown.refreshing)
        assertEquals("Looking, about a minute…", store.shown.home?.chatLook?.text)
        assertEquals(true, store.shown.home?.chatLook?.looking)
        // the server says it reads: it goes on turning until the reading is over
        slow.complete(Unit)
        assertTrue(pressed.await())
        assertEquals(listOf(ChatLook.refresh), server.acted)
        assertTrue(store.shown.refreshing)
        server.push(at("2026-12-04T18:58:40Z", false))
        runCurrent()
        assertFalse("it stops once the reading is over", store.shown.refreshing)

        // the reading was over by the time the server answered: it stops
        server.actWaits = null
        server.actAnswer = Result.success(at("2026-12-04T18:59:00Z", false))
        assertTrue(store.refreshContext())
        assertFalse(store.shown.refreshing)

        // the server refuses: it stops, and the refusal is said
        server.actAnswer = Result.failure(ServerProblem.Refused("Not now"))
        assertFalse(store.refreshContext())
        assertFalse(store.shown.refreshing)
        assertEquals(Notice("Not now", wrong = true), store.shown.notice)

        // no answer for three minutes: it stops turning all the same
        server.actWaits = CompletableDeferred()
        val stuck = async { store.refreshContext() }
        runCurrent()
        assertTrue(store.shown.refreshing)
        now = now.plusSeconds(181)
        advanceTimeBy(31.seconds) // the clock on the screen moves on
        assertFalse("three minutes at most", store.shown.refreshing)
        stuck.cancel()
        store.pause()
    }

    @Test
    fun `a mark on an error shows at once and a refusal takes it back`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        fun mark() = store.shown.snapshot?.errors?.groups?.first { it.id == "payment-timeout" }?.mark
        var meanwhile: String? = null
        server.whileActing = { meanwhile = mark() }

        server.actAnswer = Result.failure(ServerProblem.Refused("This error is not there anymore"))
        assertFalse(store.act(Action("error.mark", id = "payment-timeout", mark = "on_it")))
        assertEquals("pressed before the server answered", "on_it", meanwhile)
        assertEquals("the refusal took it back", "", mark())
        assertEquals(Notice("This error is not there anymore", wrong = true), store.shown.notice)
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

    @Test
    fun `the changes of a pull request are read once and again after new commits`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        runCurrent()
        val id = "lantern/web#388"
        assertNull("nothing is read before its page is opened", store.shown.diffs[id])
        store.loadChanges(id)
        assertEquals(Changes.Files(Fixture.files), store.shown.diffs[id])
        assertEquals(listOf("checkout/address-form.ts", "checkout/checkout-page.ts"), store.shown.changes(id)?.files?.map { it.name })
        store.loadChanges(id)
        assertEquals("what was read is kept while the app runs", listOf(id), server.diffsAsked)

        // a new commit: the next snapshot names another tip, and the changes are read again
        server.push(Fixture.changed { tree -> tree.with("fetchedAt", "2026-12-04T19:05:00Z").at("pullRequests", 2) { it.with("tip", "c0ffee1") } })
        runCurrent()
        assertEquals("the changes are read again", listOf(id, id), server.diffsAsked)

        server.diffAnswer = Result.failure(ServerProblem.Unreachable())
        store.loadChanges("lantern/api#405")
        assertEquals(Changes.Failed, store.shown.diffs["lantern/api#405"])
        assertEquals("The changes could not be loaded.", store.shown.changes("lantern/api#405")?.noCode)
        server.diffAnswer = Result.success(emptyList())
        store.loadChanges("lantern/api#405")
        assertEquals("a read that failed is tried again when the page asks", Changes.Files(emptyList()), store.shown.diffs["lantern/api#405"])

        store.forget()
        assertEquals("another server has other changes", emptyMap<String, Changes>(), store.shown.diffs)
    }

    @Test
    fun `a message to the assistant is shown at once and settles when it is read back`() = runTest {
        val store = store { checkNotNull(Words.instant("2026-12-04T20:00:00Z")) }
        store.connect("127.0.0.1")
        assertTrue("nothing is read before its page is opened", store.shown.chat("general").empty)
        store.readConversation("general")
        assertEquals(Fixture.talk, store.shown.talks["general"])
        assertEquals(3, store.shown.chat("general").lines.size)

        // the server takes the message and has not written it into the conversation yet
        val ask = Action("ask", text = "And the promo codes?", scope = "general", page = "Assistant")
        assertTrue(store.send("general", ask))
        assertEquals(listOf(ask), server.acted)
        assertEquals(listOf("And the promo codes?"), store.shown.pending.map { it.text })
        assertEquals(ChatLine.Mine("", "And the promo codes?", "sending…"), store.shown.chat("general").lines.last())
        assertEquals("it belongs to one conversation", emptyList<ChatLine>(), store.shown.chat("task:LAN-204").lines)
        assertEquals("the conversation is read again right after sending", listOf("general", "general"), server.talksAsked)

        val asked = Conversation.Said("owner", "And the promo codes?", "2026-12-04T20:00:01Z")
        server.talks["general"] = Fixture.talk.copy(state = "working", turns = Fixture.talk.turns + asked)
        store.readConversation("general")
        assertEquals(emptyList<Pending>(), store.shown.pending)
        assertEquals(5, store.shown.chat("general").lines.size)
        assertTrue(store.shown.chat("general").working)

        // a refusal takes the message off again and is put into words
        server.actAnswer = Result.failure(ServerProblem.Refused("The assistant is paused"))
        assertFalse(store.send("general", Action("ask", text = "Hello?", scope = "general", page = "Assistant")))
        assertEquals(emptyList<Pending>(), store.shown.pending)
        assertEquals(Notice("The assistant is paused", wrong = true), store.shown.notice)

        // a task's conversation goes by the task's name; one that cannot be read leaves the page as it was
        store.readConversation("task:LAN-204")
        assertEquals(7, store.shown.chat("task:LAN-204").lines.size)
        server.talks -= "task:LAN-204"
        store.readConversation("task:LAN-204")
        assertEquals(7, store.shown.chat("task:LAN-204").lines.size)

        assertTrue("what was read before stays", "task:LAN-204" !in store.shown.unread)

        store.forget()
        assertEquals("another server has other conversations", emptyMap<String, Conversation>(), store.shown.talks)
    }

    @Test
    fun `a ticket that cannot be read shows the task and a way to try again`() = runTest {
        val store = store { checkNotNull(Words.instant("2026-12-04T20:00:00Z")) }
        store.connect("127.0.0.1")
        server.talks -= "task:LAN-204"
        store.loadTask("LAN-204")
        val ticket = checkNotNull(store.shown.task("LAN-204")).ticket
        assertFalse("it does not wait forever", ticket.reading)
        assertTrue(ticket.failed)
        assertEquals(checkNotNull(Fixture.snapshot.tasks.first { it.key == "LAN-204" }).summary, ticket.summary)

        server.talks["task:LAN-204"] = Fixture.taskTalk
        store.loadTask("LAN-204", again = true)
        val read = checkNotNull(store.shown.task("LAN-204")).ticket
        assertFalse(read.failed || read.reading)
        assertTrue(read.description.isNotEmpty())
    }

    @Test
    fun `what was put away can be brought back`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        val hide = Action("chat.hide", id = "c4")
        val back = Action("chat.unhide", id = "c4")
        store.act(hide, done = "Hidden. It comes back if Jonas writes again", undo = back)
        assertEquals(Notice("Hidden. It comes back if Jonas writes again", undo = back), store.shown.notice)
        store.act(back)
        assertEquals(listOf(hide, back), server.acted)
        assertNull("the notice has done its work", store.shown.notice)
        store.pause()
    }

    @Test
    fun `a note is read once and a failed read is tried again`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        assertEquals(NoteRead.Opening, store.shown.note("checkout", "guest-checkout-rules"))
        server.noteAnswer = Result.failure(ServerProblem.Unreachable())
        store.loadNote("checkout", "guest-checkout-rules")
        assertEquals(NoteRead.Failed, store.shown.note("checkout", "guest-checkout-rules"))
        server.noteAnswer = Result.success(Fixture.note)
        store.loadNote("checkout", "guest-checkout-rules")
        store.loadNote("checkout", "guest-checkout-rules")
        assertEquals(NoteRead.Text(Fixture.note), store.shown.note("checkout", "guest-checkout-rules"))
        assertEquals(listOf("checkout/guest-checkout-rules", "checkout/guest-checkout-rules"), server.notesAsked)
        store.forget()
        assertEquals("what was read belongs to the server it was read from", emptyMap<String, NoteRead>(), store.shown.notes)
    }

    @Test
    fun `an opened chat message is read while the server reads it, once, and again on Try again`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        val id = "C0123ABCD/1772358000.000100"
        val read = ChatContext(id, false, "", true, listOf(ChatMessage("Mia Example", false, true, "2026-03-01T09:40:00Z", "Does it go out today?")))
        val reading = ChatContext(id, true, "", false, emptyList())
        assertEquals(ChatRead.Reading, store.shown.around(id))
        server.chatAnswers += listOf(Result.success(reading), Result.success(reading), Result.success(read))
        store.loadChat(id)
        assertEquals(ChatRead.Read(read), store.shown.around(id))
        store.loadChat(id) // kept in memory: not read again
        assertEquals(listOf(id, id, id), server.chatsAsked)

        server.chatAnswers += Result.success(ChatContext(id, false, "The messages could not be read", false, emptyList()))
        store.loadChat(id, fresh = true)
        assertEquals(ChatRead.Failed, store.shown.around(id))
        server.chatAnswers += Result.failure(ServerProblem.Unreachable())
        store.loadChat(id, fresh = true)
        assertEquals(ChatRead.Failed, store.shown.around(id))
        server.chatAnswers += Result.success(read)
        store.loadChat(id, fresh = true)
        assertEquals(ChatRead.Read(read), store.shown.around(id))
        assertEquals(listOf(id, id, id, "$id!", "$id!", "$id!"), server.chatsAsked)
        store.forget()
        assertEquals("nothing of the messages is kept", emptyMap<String, ChatRead>(), store.shown.chats)
    }

    @Test
    fun `a new task and a reminder go out in the owner's words`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        val page = checkNotNull(store.shown.project("checkout"))
        assertTrue(store.act(page.add.copy(text = "Gift receipts\nWithout the price."), done = "The task is added"))
        assertEquals(Notice("The task is added"), store.shown.notice)
        store.act(page.waiting[0].action.copy(text = "Any news?"), done = page.waiting[0].done)
        assertEquals(listOf("task.add", "remind"), server.acted.map { it.type })
        assertEquals("checkout", server.acted[0].scope)
        assertEquals("jonas-weber", server.acted[1].id)
        assertEquals("My projects", store.shown.projects().title)
        assertEquals(3, store.shown.projects(all = true).cards.size)
        store.pause()
    }

    @Test
    fun `a colleague's changes are read again after new commits`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        runCurrent()
        store.loadChanges("rr2")
        assertEquals(listOf("Request changes", "Approve"), store.shown.review("rr2")?.verdicts?.map { it.label })
        server.push(Fixture.changed { tree -> tree.with("fetchedAt", "2026-12-04T19:05:00Z").at("reviewRequests", 0) { it.with("headCommit", "c0ffee2") } })
        runCurrent()
        assertEquals("the changes are read again", listOf("rr2", "rr2"), server.diffsAsked)
    }

    @Test
    fun `signing out asks for the passphrase again`() = runTest {
        server.asksForLogin()
        server.passphrase = "correct horse battery staple"
        val store = store()
        store.connect("127.0.0.1")
        assertNull(store.signIn("correct horse battery staple"))
        assertNotNull(store.shown.snapshot)
        assertTrue(store.shown.system.own)
        store.signOut()
        assertEquals(1, server.signedOut)
        assertTrue(store.shown.needsLogin)
        assertNull("nothing of the owner's own data stays on screen", store.shown.snapshot)
        store.pause()
    }

    @Test
    fun `switching the data forgets what was read and reads again`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        store.loadChanges("rr2")
        assertEquals("That is not the passphrase", store.switchData("real", "not it"))
        assertEquals("nothing is switched before the passphrase was taken", emptyList<Action>(), server.acted)
        server.passphrase = "correct horse battery staple"
        assertNull(store.switchData("real", "correct horse battery staple"))
        assertEquals(listOf(Action("mode.set", mode = "real")), server.acted)
        assertEquals(emptyMap<String, Changes>(), store.shown.diffs)
        assertEquals(true, store.shown.snapshot?.isOwn)
        assertEquals(3, store.shown.errors().rows.size)
        store.pause()
    }

    @Test
    fun `the code of a pull request is read as asked and a refusal is a sentence`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        server.codeAnswer = Result.success(CodeAnswer(text = "a\n"))
        assertEquals(CodeRead.Read(CodeAnswer(text = "a\n")), store.code("lantern/web#388", CodeView("src/a.ts")))
        store.code("lantern/web#388", CodeView(word = "total"))
        store.code("lantern/web#388", CodeView())
        assertEquals(listOf("lantern/web#388 file src/a.ts", "lantern/web#388 word total", "lantern/web#388 files"), server.codeAsked)
        server.codeAnswer = Result.failure(ServerProblem.Refused("this file is not in the repository"))
        assertEquals(CodeRead.Failed("This file is not in the repository."), store.code("lantern/web#388", CodeView("x")))
        store.pause()
    }

    @Test
    fun `a file goes to the server at once and along with the next message`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        store.attach("general", ByteArray(10), "shot.png", "image/png")
        assertEquals(listOf("general/shot.png"), server.attached)
        val item = store.shown.attached("general").single()
        assertFalse(item.busy)
        assertEquals(listOf("f1"), store.takeAttached("general"))

        val ask = Action("ask", scope = "general", page = "Assistant", text = "What is on it?", attachments = listOf("f1"))
        assertTrue(store.send("general", ask))
        assertTrue("what was sent along is gone from the box", store.shown.attached("general").isEmpty())

        store.attach("general", ByteArray(10), "again.png", "image/png")
        store.unattach("general", store.shown.attached("general").single())
        assertEquals("the server forgets what is taken off", listOf("f1"), server.detached)
        assertTrue(store.shown.attached("general").isEmpty())

        server.attachAnswer = Result.failure(ServerProblem.Unreachable())
        store.attach("general", ByteArray(10), "lost.png", "image/png")
        assertEquals(Notice(Files.NOT_SENT, wrong = true), store.shown.notice)
        assertTrue(store.shown.attached("general").isEmpty())
        store.pause()
    }

    @Test
    fun `a file to know is uploaded, or only named with the test data`() = runTest {
        val store = store()
        server.snapshotAnswer = Result.success(Snapshot.of(Fixture.ownTree.inside("knowledge") { it.with("pretend", json("true")) }))
        store.connect("127.0.0.1")
        assertTrue(store.giveFile(ByteArray(2048), "notes.zip"))
        assertEquals(Action("knowledge.try", text = "notes.zip", bytes = 2048), server.acted.single())
        assertEquals(Notice("With the test data the file is not uploaded"), store.shown.notice)
        assertTrue(server.given.isEmpty())

        server.snapshotAnswer = Result.success(Fixture.ownData)
        server.actAnswer = Result.success(Fixture.ownData)
        val real = store()
        real.connect("127.0.0.1")
        assertTrue(real.giveFile(ByteArray(2048), "notes.zip"))
        assertEquals(listOf("notes.zip"), server.given)
        store.pause()
        real.pause()
    }

    @Test
    fun `short or detailed answers are kept on this device`() = runTest {
        val store = store()
        assertTrue(store.shown.fullAnswers)
        store.showFullAnswers(false)
        assertFalse(kept.fullAnswers)
        assertFalse(store.shown.fullAnswers)
        assertFalse("a new start remembers it", store().shown.fullAnswers)
        store.showFullAnswers(true)
        assertTrue(store().shown.fullAnswers)
        assertTrue("whole answers until the owner chooses", Kept().fullAnswers)
    }
}
