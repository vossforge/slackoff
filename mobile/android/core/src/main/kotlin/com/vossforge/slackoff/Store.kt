// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the app knows and how it stays fresh: the address, the latest
// snapshot, and whether the server can be reached. The screens only read
// this. The phone remembers the address and the length of the answers, and,
// behind the fingerprint when the owner asks for it, the passphrase (Vault.kt).

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.AskPanel
import com.vossforge.slackoff.model.Attached
import com.vossforge.slackoff.model.CodeAnswer
import com.vossforge.slackoff.model.CodeView
import com.vossforge.slackoff.model.CodeWords
import com.vossforge.slackoff.model.Files
import com.vossforge.slackoff.model.HostLink
import com.vossforge.slackoff.model.SettingsPage
import com.vossforge.slackoff.model.settingsPage
import com.vossforge.slackoff.model.AssistantPage
import com.vossforge.slackoff.model.Changes
import com.vossforge.slackoff.model.ChangesPage
import com.vossforge.slackoff.model.ChatPage
import com.vossforge.slackoff.model.Conversation
import com.vossforge.slackoff.model.ErrorsPage
import com.vossforge.slackoff.model.ChatLook
import com.vossforge.slackoff.model.HomePage
import com.vossforge.slackoff.model.Moment
import com.vossforge.slackoff.model.ChatRead
import com.vossforge.slackoff.model.NoteRead
import com.vossforge.slackoff.model.Pending
import com.vossforge.slackoff.model.ProjectPage
import com.vossforge.slackoff.model.ProjectsPage
import com.vossforge.slackoff.model.PullsPage
import com.vossforge.slackoff.model.ReviewPage
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.SystemPage
import com.vossforge.slackoff.model.TaskPage
import com.vossforge.slackoff.model.TeamPage
import com.vossforge.slackoff.model.TeamRead
import com.vossforge.slackoff.model.teamPage
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.model.assistantPage
import com.vossforge.slackoff.model.changesPage
import com.vossforge.slackoff.model.chatPage
import com.vossforge.slackoff.model.errorsPage
import com.vossforge.slackoff.model.homePage
import com.vossforge.slackoff.model.projectPage
import com.vossforge.slackoff.model.projectsPage
import com.vossforge.slackoff.model.pullsPage
import com.vossforge.slackoff.model.reviewPage
import com.vossforge.slackoff.model.systemPage
import com.vossforge.slackoff.model.taskPage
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

    /** Detailed answers (true) or their first paragraph only; kept on this device. */
    var fullAnswers: Boolean
        get() = true
        set(_) {}

    /** The owner's answer to keeping a typed passphrase behind biometrics; asked again with each typing. */
    var keepPassphrase: Boolean
        get() = true
        set(_) {}

    /** The owner asked to be told when something new waits; off until then. */
    var notify: Boolean
        get() = false
        set(_) {}

    /** What the assistant knows is shown open on the System page; closed until the owner opens it. */
    var knowledgeOpen: Boolean
        get() = false
        set(_) {}
}

/** A file going along with the next message of a conversation; [file] is null while the server prepares it. */
data class Attaching(val name: String, val kind: String, val file: Attached? = null) {
    val busy get() = file == null
}

/** What was read of a pull request's code, or why it could not be. */
sealed class CodeRead {
    data class Read(val answer: CodeAnswer) : CodeRead()
    data class Failed(val words: String) : CodeRead()
}

/**
 * What the screens show.
 *
 * @property offline the server did not answer the last time it was asked.
 * @property loaded the first read ended, well or badly.
 * @property now moves on every half minute, so that "5 min ago" stays honest.
 * @property notice one sentence about what the owner just did: that it worked, or why it did not.
 * @property diffs the changes of the pull requests whose pages were opened, as far as they were read. Kept while the app runs.
 * @property talks the conversations with the assistant whose pages were opened, as they were last read.
 * @property unread the conversations that could not be read, and were never read before.
 * @property pending what the owner sent to the assistant and the server has not read back yet.
 * @property notes the notes of projects whose pages were opened, by project and note.
 * @property team the team lead's view as last read, once its page was opened.
 */
/** A press of a button that starts slow work: when, and whether the server has said it is working since. */
data class Pressed(val at: Instant, val seen: Boolean = false) {
    companion object {
        /** A press that never hears back stops turning after this long. */
        val LIMIT: Duration = Duration.ofMinutes(3)
    }
}

data class Shown(
    val address: ServerAddress? = null,
    val snapshot: Snapshot? = null,
    val session: SessionInfo? = null,
    val offline: Boolean = false,
    val loaded: Boolean = false,
    val now: Instant,
    val notice: Notice? = null,
    val diffs: Map<String, Changes> = emptyMap(),
    val talks: Map<String, Conversation> = emptyMap(),
    val unread: Set<String> = emptySet(),
    val pending: List<Pending> = emptyList(),
    val notes: Map<String, NoteRead> = emptyMap(),
    /** The conversations around chat messages that were opened, by the message's id; only in memory. */
    val chats: Map<String, ChatRead> = emptyMap(),
    val team: TeamRead? = null,
    val attached: Map<String, List<Attaching>> = emptyMap(),
    val fullAnswers: Boolean = true,
    /** How a kept passphrase is unlocked ("fingerprint"); null while none is kept or the phone cannot check the owner. */
    val unlockWith: String? = null,
    /** How a typed passphrase could be kept ("fingerprint"); null while one is kept already or the phone cannot check the owner. */
    val keepWith: String? = null,
    val keepPassphrase: Boolean = true,
    /** Notifications are on for this phone. */
    val notify: Boolean = false,
    /** What the assistant knows is shown open; kept on this device. */
    val knowledgeOpen: Boolean = false,
    /** Why notifications could not be turned on, or why they went off; null when nothing went wrong. */
    val notifyProblem: String? = null,
    /** Reading everything again was pressed and has not finished; the button turns from the press on, not only once the server says so. */
    val refreshPressed: Pressed? = null,
    /** The review requests seen, with the way to each on its code host: one answered or closed meanwhile still has its way there. */
    val reviewsSeen: Map<String, HostLink> = emptyMap(),
) {
    val needsLogin get() = session?.needsLogin ?: false

    /** Reading the chat, the code host and the tracker again is under way: the server says so, or it was just pressed (three minutes at most). */
    val refreshing: Boolean
        get() = snapshot?.chat?.looking == true ||
            refreshPressed != null && Duration.between(refreshPressed.at, now) < Pressed.LIMIT

    /** Home in words, as of now. */
    val home: HomePage? get() = snapshot?.let { homePage(it, now, refreshing) }

    /** The owner's projects in words; with `all`, every project in short. */
    fun projects(all: Boolean = false): ProjectsPage = snapshot?.let { projectsPage(it, all) } ?: ProjectsPage()

    /** A project's page in words; null when the project is not there any more. */
    fun project(id: String): ProjectPage? = snapshot?.let { projectPage(it, id, now) }

    /** The conversation around a chat message, as far as it was read. */
    fun around(id: String): ChatRead = chats[id] ?: ChatRead.Reading

    /** A note of a project, as far as it was read. */
    fun note(project: String, note: String): NoteRead = notes["$project/$note"] ?: NoteRead.Opening

    /** A task's page in words; null when the task is not there any more. */
    fun task(key: String): TaskPage? = snapshot?.let { taskPage(it, key, now, read = talks["task:$key"], unread = "task:$key" in unread) }

    /** "My pull requests" in words, as of now. */
    val pulls: PullsPage get() = snapshot?.let { pullsPage(it, now) } ?: PullsPage()

    /** The changes of a pull request in words; null when it is not there any more. */
    fun changes(id: String, showSettled: Boolean = false, thread: String? = null): ChangesPage? =
        snapshot?.let { changesPage(it, id, diffs[id], showSettled, thread, now) }

    /** A colleague's pull request to review, in words; null when the request is not there any more. */
    fun review(id: String): ReviewPage? = snapshot?.let { reviewPage(it, id, diffs[id], now) }

    /** A conversation with the assistant in words, with what is still on its way. */
    fun chat(scope: String): ChatPage = chatPage(talks[scope], pending.filter { it.scope == scope }, now, full = fullAnswers)

    /** What waits to be sent with the next message of a conversation. */
    fun attached(scope: String): List<Attaching> = attached[scope].orEmpty()

    /** Settings, own data only; the demo's words otherwise. */
    val settings: SettingsPage get() = snapshot?.let { settingsPage(it) } ?: SettingsPage()

    /** The question about a page asked from that page. */
    fun ask(page: String): AskPanel? = snapshot?.let { AskPanel(it, page) }?.takeIf { it.shown }

    /** What the assistant is busy with, what waits for it and what it has used. */
    val assistant: AssistantPage get() = snapshot?.let { assistantPage(it, now) } ?: AssistantPage()

    /** The errors of the week in words, narrowed the way the owner asked. */
    fun errors(filter: String = "open", words: String = ""): ErrorsPage = snapshot?.let { errorsPage(it, filter, words, now) } ?: ErrorsPage()

    /** The team lead's view in words; off unless the owner turned it on. */
    val teamPage: TeamPage get() = snapshot?.let { teamPage(it, team, now) } ?: TeamPage(off = TeamPage.OFF)

    /** The System page in words, as of now. */
    val system: SystemPage get() = snapshot?.let { systemPage(it, session, offline, now) } ?: SystemPage()


    /** "12 min ago": when the data on screen was read. */
    val updated get() = Words.ago(snapshot?.fetchedAt.orEmpty(), now)

    val isStale get() = snapshot?.let { Words.instant(it.fetchedAt) }?.let { Duration.between(it, now) > Store.staleAfter } ?: false
}

/** `undo` is what takes back the thing the notice is about, when it can be taken back. */
data class Notice(val text: String, val wrong: Boolean = false, val undo: Action? = null)

/**
 * Everything here runs where [scope] runs, one thing at a time.
 *
 * @param scope where the stream is followed; it ends with the app.
 */
class Store(
    private val remembered: Remembered,
    private val scope: CoroutineScope,
    private val clock: () -> Instant = Instant::now,
    private val vault: Vault = NoVault,
    bell: Bell = NoBell,
    private val connectTo: (ServerAddress) -> Backend = ::Server,
) {
    /** Notifications, shared with the look in the background and the push. */
    val notifications = Notifications(remembered, bell)

    private val shown = MutableStateFlow(fresh())
    val state: StateFlow<Shown> = shown.asStateFlow()

    private var backend: Backend? = null
    private var following: Job? = null
    private var ticking: Job? = null
    private var lastHeard = Instant.EPOCH
    private val tips = mutableMapOf<String, String>() // the commit each pull request's changes were read at

    init {
        checkVault()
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
        forgetPages()
        dropKept() // a passphrase kept before belongs to another server
        stopNotifications() // and so does this phone's key for notifications
        remembered.address = found.shown
        backend = candidate
        change { copy(address = found, session = said) }
        open()
        return null
    }

    /** Forgets the server: the next screen asks for an address again. */
    fun forget() {
        pause()
        stopNotifications()
        remembered.address = null
        backend = null
        tips.clear()
        shown.value = fresh()
        dropKept()
    }

    private fun fresh() = Shown(now = clock(), fullAnswers = remembered.fullAnswers, keepPassphrase = remembered.keepPassphrase, notify = remembered.notify, knowledgeOpen = remembered.knowledgeOpen)

    // notifications

    /**
     * Turns notifications on or off for this phone. The app has asked the phone's permission first.
     * Gives back what went wrong, in words, or null.
     */
    suspend fun notify(on: Boolean): String? {
        if (!on) {
            stopNotifications()
            return null
        }
        val backend = backend ?: return NO_CONNECTION
        val problem = notifications.turnOn(backend)
        change { copy(notify = remembered.notify, notifyProblem = problem) }
        return problem
    }

    /** Turns notifications off and asks the server, in the background, to forget this phone. */
    private fun stopNotifications() {
        val key = notifications.turnOff()
        val backend = backend
        if (key != null && backend != null) scope.launch { notifications.leave(backend, key) }
        change { copy(notify = false, notifyProblem = null) }
    }

    /** After each opening the server hears the phone again, so it knows a login made since and the latest token. */
    private suspend fun registerAgain(backend: Backend) {
        if (!remembered.notify) return
        if (notifications.register(backend) == Notifications.GONE) {
            notifications.turnOff()
            change { copy(notify = false, notifyProblem = Notifications.GONE) }
        }
    }

    /** Detailed answers or short ones, on this device. */
    fun showFullAnswers(full: Boolean) {
        remembered.fullAnswers = full
        change { copy(fullAnswers = full) }
    }

    /** Opens or closes what the assistant knows, and keeps that on this device. */
    fun openKnowledge(open: Boolean) {
        remembered.knowledgeOpen = open
        change { copy(knowledgeOpen = open) }
    }

    /** What was read for single pages belongs to the server and the login it was read with. */
    private fun forgetPages() {
        tips.clear()
        change { copy(diffs = emptyMap(), talks = emptyMap(), unread = emptySet(), pending = emptyList(), notes = emptyMap(), chats = emptyMap(), attached = emptyMap(), team = null) }
    }

    // the notes of a project

    /** Reads a note once; a read that failed is tried again when the page asks. */
    suspend fun loadNote(project: String, note: String) {
        val backend = backend ?: return
        val key = "$project/$note"
        shown.value.notes[key]?.let { if (it != NoteRead.Failed) return }
        change { copy(notes = notes + (key to NoteRead.Opening)) }
        try {
            val text = backend.note(project, note)
            change { copy(notes = notes + (key to NoteRead.Text(text))) }
        } catch (e: ServerProblem.LoginNeeded) {
            signedOut()
        } catch (e: ServerProblem) {
            change { copy(notes = notes + (key to NoteRead.Failed)) }
        }
    }

    // the conversation around a chat message

    private val chatsReading = mutableSetOf<String>()

    /**
     * Reads the conversation around a chat message when it is opened: once, kept in memory; [fresh] reads it again.
     * The server reads it from the chat in the background and says so: it is asked again every two seconds meanwhile.
     */
    suspend fun loadChat(id: String, fresh: Boolean = false) {
        val backend = backend ?: return
        if (id in chatsReading || (!fresh && shown.value.chats[id] is ChatRead.Read)) return
        chatsReading += id
        change { copy(chats = chats + (id to ChatRead.Reading)) }
        try {
            var got = backend.chat(id, fresh)
            var asked = 0
            while (got.reading && asked++ < 120) {
                delay(2.seconds)
                got = backend.chat(id, false)
            }
            change { copy(chats = chats + (id to if (got.reading || got.error.isNotEmpty()) ChatRead.Failed else ChatRead.Read(got))) }
        } catch (e: ServerProblem.LoginNeeded) {
            signedOut()
        } catch (e: ServerProblem) {
            change { copy(chats = chats + (id to ChatRead.Failed)) }
        } finally {
            chatsReading -= id
        }
    }

    // the team lead's view

    /** Reads the team lead's view now. A read that fails after one that worked leaves what is on screen. */
    suspend fun readTeam() {
        val backend = backend ?: return
        if (shown.value.team == null) change { copy(team = TeamRead.Opening) }
        try {
            val team = backend.team()
            change { copy(team = TeamRead.Read(team)) }
        } catch (e: ServerProblem.LoginNeeded) {
            signedOut()
        } catch (e: ServerProblem) {
            val words = (e as? ServerProblem.Refused)?.words ?: if (e is ServerProblem.Unreachable) "No connection to the server." else ""
            change { copy(team = if (team is TeamRead.Read) team else TeamRead.Failed(words)) }
        }
    }

    /** Keeps the team lead's view fresh while its page is on screen: read now, then every five minutes. */
    suspend fun followTeam(every: Int = 5 * 60): Nothing {
        while (true) {
            readTeam()
            delay(every.seconds)
        }
    }

    /** Changes a setting of the team lead's view, and reads it again once the server took it. */
    suspend fun changeTeam(action: Action, done: String? = null): Boolean {
        val taken = act(action, done)
        if (taken && shown.value.team != null) readTeam()
        return taken
    }

    // the changes of a pull request

    /** Reads the changes of a pull request once; a read that failed is tried again when the page asks. */
    suspend fun loadChanges(id: String) {
        val backend = backend ?: return
        shown.value.diffs[id]?.let { if (it != Changes.Failed) return }
        keep(id, Changes.Loading)
        tips[id] = tip(id)
        try {
            keep(id, Changes.Files(backend.diff(id)))
        } catch (e: ServerProblem.LoginNeeded) {
            signedOut()
        } catch (e: ServerProblem) {
            keep(id, Changes.Failed)
        }
    }

    private fun keep(id: String, changes: Changes) = change { copy(diffs = diffs + (id to changes)) }

    private fun tip(id: String): String {
        val snapshot = shown.value.snapshot
        return snapshot?.pullRequests?.firstOrNull { it.id == id }?.tip ?: snapshot?.reviewRequests?.firstOrNull { it.id == id }?.headCommit.orEmpty()
    }

    /** New commits on a pull request whose changes are on screen: they are read again, quietly. */
    private fun rereadChanges() {
        val backend = backend ?: return
        for ((id, have) in shown.value.diffs) {
            val at = tip(id)
            if (have !is Changes.Files || at.isEmpty() || at == tips[id]) continue
            tips[id] = at
            scope.launch {
                try {
                    keep(id, Changes.Files(backend.diff(id)))
                } catch (e: ServerProblem) {
                    tips -= id // the next snapshot tries again
                }
            }
        }
    }

    // the code of a pull request

    /** Reads one file, the list of files, or where a name is used. A refusal comes back in the server's words. */
    suspend fun code(id: String, view: CodeView): CodeRead {
        val backend = backend ?: return CodeRead.Failed(CodeWords.failed(""))
        return try {
            CodeRead.Read(
                when {
                    view.file.isNotEmpty() -> backend.code(id, view.file)
                    view.word.isNotEmpty() -> backend.findInCode(id, view.word)
                    else -> backend.codeFiles(id)
                },
            )
        } catch (e: ServerProblem.LoginNeeded) {
            signedOut()
            CodeRead.Failed(CodeWords.failed("Sign in first"))
        } catch (e: ServerProblem.Refused) {
            CodeRead.Failed(CodeWords.failed(e.words))
        } catch (e: ServerProblem) {
            CodeRead.Failed(CodeWords.failed(""))
        }
    }

    // a task

    /** Reads a task's ticket and conversation now; with [again], also when it was read before. */
    suspend fun loadTask(key: String, again: Boolean = false) {
        if (!again && shown.value.talks.containsKey("task:$key")) return
        readConversation("task:$key")
    }

    // files sent with a message

    /** Sends one file to the server at once, so the owner sees what the assistant will get. [type] is its media type. */
    suspend fun attach(scope: String, data: ByteArray, name: String, type: String) {
        val backend = backend ?: return
        if (data.size > Files.MAX) return say(Files.TOO_LARGE, wrong = true)
        val item = Attaching(name, Files.kind(type, name))
        change { copy(attached = attached + (scope to attached(scope) + item)) }
        val file = try {
            backend.attach(data, name, scope)
        } catch (e: ServerProblem) {
            change { copy(attached = attached + (scope to attached(scope).filter { it !== item })) }
            if (e is ServerProblem.LoginNeeded) signedOut()
            return say(if (e is ServerProblem.Refused) e.words else if (e is ServerProblem.Unreachable) Files.NOT_SENT else Files.NOT_TAKEN, wrong = true)
        }
        // taken away while it was prepared
        if (shown.value.attached(scope).none { it === item }) return forgetFile(file.id)
        change { copy(attached = attached + (scope to attached(scope).map { if (it === item) it.copy(file = file) else it })) }
    }

    /** Takes a file off the next message; the server forgets it. */
    suspend fun unattach(scope: String, item: Attaching) {
        change { copy(attached = attached + (scope to attached(scope).filter { it !== item })) }
        item.file?.let { forgetFile(it.id) }
    }

    private suspend fun forgetFile(id: String) {
        try {
            backend?.detach(id)
        } catch (e: ServerProblem) {
            // it is cleaned up on the computer
        }
    }

    /** The ids of what goes with the message being sent, or null while one is still being prepared. */
    fun takeAttached(scope: String): List<String>? {
        val items = shown.value.attached(scope)
        if (items.any { it.busy }) {
            say(Files.STILL_PREPARED, wrong = true)
            return null
        }
        return items.mapNotNull { it.file?.id }
    }

    /** What was sent along is gone from the box. */
    private fun sentAttached(scope: String, ids: List<String>) {
        change { copy(attached = attached + (scope to attached(scope).filter { it.file?.id !in ids })) }
    }

    // what the assistant knows

    /** Gives the assistant one file to know. With pretend knowledge, only its name and size are sent. */
    suspend fun giveFile(data: ByteArray, name: String): Boolean {
        val backend = backend ?: return false
        val knowledge = shown.value.snapshot?.knowledge
        if (knowledge?.pretend == true) return act(Action("knowledge.try", text = name, bytes = data.size.toLong()), done = "With the test data the file is not uploaded")
        val max = knowledge?.maxUpload ?: 0
        if (max > 0 && data.size > max) {
            say("This file is larger than ${Math.round(max.toDouble() / (1 shl 20))} MB", wrong = true)
            return false
        }
        val wrong = try {
            take(backend.giveFile(data, name))
            say(KNOWN)
            return true
        } catch (e: ServerProblem.LoginNeeded) {
            signedOut()
            "Sign in first"
        } catch (e: ServerProblem.Refused) {
            e.words
        } catch (e: ServerProblem.NotSlackoff) {
            "The server refused this"
        } catch (e: ServerProblem) {
            "No connection to the server; nothing was changed"
        }
        say(wrong, wrong = true)
        return false
    }

    // talking to the assistant

    /** Reads a conversation now. A read that fails leaves what is on screen as it is. */
    suspend fun readConversation(scope: String) {
        val backend = backend ?: return
        try {
            val said = backend.conversation(scope)
            val at = clock()
            change {
                copy(talks = talks + (scope to said), unread = unread - scope, pending = pending.filterNot { it.scope == scope && it.seen(said) || Duration.between(it.at, at) > Pending.keptFor })
            }
        } catch (e: ServerProblem.LoginNeeded) {
            signedOut()
        } catch (e: ServerProblem) {
            // what was read before stays; with nothing read, the page says so
            change { if (talks.containsKey(scope)) this else copy(unread = unread + scope) }
        }
    }

    /** Keeps a conversation fresh for as long as its page is on screen: often while the assistant works, seldom otherwise. */
    suspend fun followConversation(scope: String, fast: Int = 3, slow: Int = 20): Nothing {
        while (true) {
            readConversation(scope)
            delay((if (shown.value.talks[scope]?.busy == true) fast else slow).seconds)
        }
    }

    /** Sends a message to the assistant. It is shown at once, as on its way, until the conversation has it; a refused one is taken off again. */
    suspend fun send(scope: String, action: Action): Boolean {
        val message = Pending(scope, action.text.orEmpty(), clock())
        change { copy(pending = pending + message) }
        val taken = act(action)
        action.attachments?.let { if (taken) sentAttached(scope, it) }
        if (taken) readConversation(scope) else change { copy(pending = pending.filter { it != message }) }
        return taken
    }

    // acting

    /**
     * Sends one thing the owner did. Says whether the server took it; a refusal is always put into words.
     * A mark on an error shows at once, before the server answers, and a refusal takes it back.
     */
    suspend fun act(action: Action, done: String? = null, undo: Action? = null): Boolean {
        val marked = action.type == "error.mark" && action.id != null
        val before = if (marked) shown.value.snapshot?.errors?.groups?.firstOrNull { it.id == action.id }?.mark else null
        if (marked) markError(action.id!!, action.mark.orEmpty())
        val taken = sent(done, undo) { act(action) }
        if (!taken && before != null && shown.value.snapshot?.errors?.groups?.firstOrNull { it.id == action.id }?.mark == action.mark.orEmpty()) {
            markError(action.id!!, before)
        }
        return taken
    }

    private fun markError(id: String, mark: String) = change {
        val snap = snapshot ?: return@change this
        copy(snapshot = snap.copy(errors = snap.errors.copy(groups = snap.errors.groups.map { if (it.id == id) it.copy(mark = mark) else it })))
    }

    /**
     * Reads the chat, the code host and the tracker again. The button turns at once; it stops when the
     * server has read them, when it refuses (said as any refusal), or after three minutes at most.
     */
    suspend fun refreshContext(): Boolean {
        val press = Pressed(clock())
        change { copy(refreshPressed = press, now = press.at) }
        val ok = act(ChatLook.refresh)
        change { if (refreshPressed?.at == press.at && (!ok || snapshot?.chat?.looking != true)) copy(refreshPressed = null) else this }
        return ok
    }

    /** Applies the assistant's change to the app's own code ("apply"), or forgets a failed try ("dismiss"). */
    suspend fun applyCode(what: String): Boolean = sent(null, null) { applyCode(what) }

    /** Sends something whose answer is everything as it stands after it. */
    private suspend fun sent(done: String?, undo: Action?, send: suspend Backend.() -> Snapshot): Boolean {
        val backend = backend ?: return false
        val wrong = try {
            take(backend.send())
            change { copy(notice = done?.let { Notice(it, undo = undo) }) }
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
    fun say(text: String, wrong: Boolean = false) = change { copy(notice = Notice(text, wrong)) }

    fun dismissNotice() = change { copy(notice = null) }

    // reading

    /** Reads everything and follows the stream: when the app comes to the front, and after the login. */
    suspend fun open() {
        val backend = backend ?: return
        change { copy(now = clock()) } // the app may have been out of sight for hours
        checkVault() // biometrics may have been turned off meanwhile
        tick()
        ask(backend)
        if (shown.value.needsLogin) return signedOut()
        refresh()
        if (shown.value.needsLogin) return
        follow()
        registerAgain(backend)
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

    /**
     * Signs in with the passphrase. Gives back what went wrong, in words, or null.
     * Where the owner asked for it, a passphrase the server took is kept behind biometrics for the next time.
     */
    suspend fun signIn(passphrase: String): String? {
        val backend = backend ?: return NO_CONNECTION
        when (val went = logIn(backend, passphrase)) {
            LogIn.Done -> {}
            LogIn.Cancelled -> return null
            is LogIn.Problem -> return went.words
        }
        open()
        return null
    }

    /**
     * Signs in with the passphrase kept behind biometrics, once the owner touched.
     * Gives back what went wrong, in words, or null; null also when the owner chose to type instead.
     */
    suspend fun unlock(): String? {
        val backend = backend ?: return NO_CONNECTION
        when (val went = logIn(backend, null)) {
            LogIn.Done -> {}
            LogIn.Cancelled -> return null
            is LogIn.Problem -> return went.words
        }
        open()
        return null
    }

    /**
     * Ends the login of this phone; with the owner's own data on the server, the passphrase is asked for again.
     * A passphrase kept behind biometrics is deleted with it.
     */
    suspend fun signOut() {
        dropKept()
        stopNotifications() // a phone without the login hears nothing more of the owner's work
        val backend = backend ?: return
        try {
            backend.signOut()
        } catch (e: ServerProblem) {
            // what the server says about the login afterwards decides
        }
        open()
    }

    /**
     * Switches between the test data and the owner's own; the passphrase first, where this phone has no login yet:
     * the one typed, or with [unlocking] the one kept behind biometrics.
     * Gives back what went wrong, in words, or null.
     */
    suspend fun switchData(mode: String, passphrase: String? = null, unlocking: Boolean = false): String? {
        val backend = backend ?: return NO_CONNECTION
        if (passphrase != null || unlocking) {
            when (val went = logIn(backend, passphrase)) {
                LogIn.Done -> {}
                LogIn.Cancelled -> return null
                is LogIn.Problem -> return went.words
            }
        }
        if (!act(Action("mode.set", mode = mode))) return shown.value.notice?.text
        forgetPages() // what was read belongs to the other data
        open()
        return null
    }

    // the passphrase behind biometrics

    /** The owner's answer to keeping a typed passphrase, on this device. */
    fun keepPassphrase(keep: Boolean) {
        remembered.keepPassphrase = keep
        change { copy(keepPassphrase = keep) }
    }

    /** Deletes the passphrase kept behind biometrics; the login of this phone stays as it is. */
    fun forgetPassphrase() {
        dropKept()
        say("The phone no longer keeps the passphrase")
    }

    private sealed interface LogIn {
        data object Done : LogIn
        data object Cancelled : LogIn
        class Problem(val words: String) : LogIn
    }

    /** Hands the server the passphrase: the one typed, or else the kept one. */
    private suspend fun logIn(backend: Backend, typed: String?): LogIn {
        val passphrase = typed ?: run {
            val way = shown.value.unlockWith ?: "fingerprint"
            when (val opened = vault.open()) {
                VaultOpening.Cancelled -> return LogIn.Cancelled
                VaultOpening.Gone -> {
                    checkVault()
                    return LogIn.Problem("The $way could not unlock the passphrase, so the phone no longer keeps it. Type it, please.")
                }
                is VaultOpening.Passphrase -> opened.text
            }
        }
        try {
            backend.signIn(passphrase)
        } catch (e: ServerProblem.Refused) {
            if (typed != null) return LogIn.Problem(e.words)
            dropKept() // the passphrase was changed on the computer
            return LogIn.Problem("The kept passphrase is not taken any more, so the phone no longer keeps it. Type it, please.")
        } catch (e: ServerProblem) {
            return LogIn.Problem(NO_CONNECTION)
        }
        if (typed != null && shown.value.keepPassphrase && shown.value.keepWith != null) {
            vault.keep(passphrase)
            checkVault()
        }
        return LogIn.Done
    }

    /** Deletes the kept passphrase. */
    private fun dropKept() {
        vault.remove()
        checkVault()
    }

    /** What the phone can do with biometrics now. A passphrase kept while biometrics are off is deleted. */
    private fun checkVault() {
        val way = vault.biometry()
        var held = vault.holds()
        if (held && way == null) {
            vault.remove()
            held = false
        }
        change { copy(unlockWith = if (held) way else null, keepWith = if (held) null else way) }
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
        change {
            // a press of the refresh button lasts until the server has been seen reading and then stops
            val press = refreshPressed?.let { if (snap.chat.looking) it.copy(seen = true) else if (it.seen) null else it }
            val seen = snap.reviewRequests.mapNotNull { r -> HostLink.of(r.link, "")?.let { r.id to HostLink("The pull request on " + r.host.ifEmpty { "the code host" }, it.url) } }
            copy(snapshot = snap, session = session?.copy(mode = snap.app.mode), offline = false, loaded = true, now = at, refreshPressed = press, reviewsSeen = reviewsSeen + seen)
        }
        rereadChanges()
    }

    /** The phone has no login: nothing of the owner's own data stays on screen. */
    private fun signedOut() {
        following?.cancel()
        following = null
        forgetPages()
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
        private const val KNOWN = "The assistant can search it now"

        /** A reply that was on its way while a newer snapshot arrived must not put the old picture back. */
        fun isLate(got: Snapshot, shown: Snapshot?): Boolean {
            if (shown == null || shown.app.mode != got.app.mode) return false
            val a = Moment.of(shown.fetchedAt) ?: return false
            val b = Moment.of(got.fetchedAt) ?: return false
            return b < a && a.milliseconds - b.milliseconds < LATE_REPLY
        }
    }
}
