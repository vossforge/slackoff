// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The parts of the System page about what the app knows: the code hosts and
// their tokens, what the owner gave the assistant to know, what it learned
// from the repositories, and how it answers. The words of the browser client.

package com.vossforge.slackoff.model

import java.time.Instant

/** "12 MB", "40 KB", "800 bytes" */
fun size(n: Long): String = when {
    n >= 1L shl 20 -> Math.round(n.toDouble() / (1 shl 20)).toString() + " MB"
    n >= 1024 -> Math.round(n.toDouble() / 1024).toString() + " KB"
    else -> "$n bytes"
}

private fun count(n: Int, one: String, many: String) = "$n ${if (n == 1) one else many}"

/**
 * A code host connected here with a token of the owner's. The token is sent once and kept nowhere on the phone.
 *
 * @property asking the form for a token is open at once: the token ended.
 * @property address the address known so far, without "https://"; asked for where [asksAddress].
 */
data class CodeHost(
    val id: String,
    val name: String,
    val text: String,
    val warn: Boolean,
    val connected: Boolean,
    val asking: Boolean,
    val asksAddress: Boolean,
    val address: String = "",
) {
    /** The button that opens the form. */
    val open get() = if (connected) "Change the token" else "Connect $name"

    val placeholder get() = "Paste a $name token"
    val connect get() = "Connect $name"
    val done get() = "$name is connected"

    /** Null while no token was pasted. The address is sent only where the host asks for one. */
    fun action(token: String, typedAddress: String = address): Action? {
        val secret = token.trim()
        if (secret.isEmpty()) return null
        return Action("integration.connect", id = id, secret = secret, address = if (asksAddress) typedAddress.trim() else "")
    }

    /** Null while it is not connected. */
    val disconnect: CardButton?
        get() = if (!connected) {
            null
        } else {
            CardButton(
                "Disconnect", does = Deed.Send(Action("integration.disconnect", id = id)),
                confirm = Confirm(
                    "Disconnect $name?",
                    listOf("The saved token is deleted from this machine. The token itself stays valid on $name until you delete it there."), yes = "Disconnect",
                ),
                done = "$name is disconnected",
            )
        }

    companion object {
        const val TITLE = "Code hosts"
        const val ADDRESS = "Address"
        const val ADDRESS_PLACEHOLDER = "gitlab.com"
    }
}

/**
 * What the owner gave the assistant to know: the archives, the way to add one, and what the assistant took from them.
 * No help text: the limits are said only when an upload is refused.
 *
 * @property files "3 files", or "no files yet": what the folded line says after [FOLD].
 * @property reading what the assistant says while it reads, with [stop]; null otherwise.
 * @property read "Let the assistant read it" or "Read it again"; null while nothing was given or it reads.
 */
data class KnowledgePart(
    val files: String,
    val archives: List<ArchiveRow>,
    val reading: String? = null,
    val stop: Action? = null,
    val read: CardButton? = null,
    val problem: String? = null,
    val summary: String? = null,
    val summaryNote: String = "",
    val stale: String? = null,
    /** The file chooser leads: nothing was given yet. */
    val choosePrimary: Boolean = true,
    /** The notes folder, when one is connected. */
    val folder: FolderRow? = null,
) {
    data class ArchiveRow(val id: String, val name: String, val text: String, val remove: CardButton)

    /**
     * A folder of notes, read and never changed: where it is, when it was read, and a way to read it again.
     *
     * @property sync "Read the folder again"; null while it is read.
     * @property main "Main folders: notes/projects, notes/decisions"; null when none is marked.
     */
    data class FolderRow(
        val path: String,
        val text: String,
        val problem: String? = null,
        val sync: CardButton? = null,
        val syncing: String? = null,
        val main: String? = null,
        val disconnect: CardButton? = null,
    )

    /** The folded line: "Knowledge · 3 files". */
    val line get() = "$FOLD · $files"

    /** Whether the fold is open: as the owner left it on this device, and always while there is a problem to read. */
    fun open(remembered: Boolean) = remembered || problem != null || folder?.problem != null

    companion object {
        const val FOLD = "Knowledge"
        const val CHOOSE = "Add file"
        const val UNPACKING = "Unpacking…"
        const val SUMMARY = "What the assistant took from it"
        const val STOP = "Stop"
    }
}

fun knowledgePart(s: Snapshot, now: Instant): KnowledgePart? {
    val k = s.knowledge ?: return null
    val has = k.archives.isNotEmpty()
    val reader = s.agents.firstOrNull { it.id == "knowledge" }
    return KnowledgePart(
        files = if (has) count(k.archives.size, "file", "files") else "no files yet",
        folder = k.folder?.let { f ->
            val a = k.archives.firstOrNull { it.folder.isNotEmpty() }
            KnowledgePart.FolderRow(
                path = f.path,
                text = (a?.let { count(it.files, "file", "files") + " · " } ?: "") + (if (f.readAt.isEmpty()) "not read yet" else "read " + Words.ago(f.readAt, now)) +
                    if (f.every > 0) " · read again every ${f.every} minutes; never changed" else "",
                problem = f.problem.ifEmpty { null }?.let { "▲ $it" },
                sync = if (k.syncing || k.reading) null else CardButton("Read the folder again", does = Deed.Send(Action("knowledge.sync")), done = "Reading the folder…"),
                syncing = if (k.syncing) "Reading the folder…" else null,
                main = if (k.main.isEmpty()) null else "Main folders: " + k.main.joinToString(", "),
                disconnect = a?.let {
                    CardButton(
                        "Disconnect", does = Deed.Send(Action("knowledge.remove", id = it.id)),
                        confirm = Confirm("Disconnect this folder?", listOf("The copy on this machine is deleted. Your folder itself is not touched."), yes = "Disconnect"),
                        done = "Disconnected",
                    )
                },
            )
        },
        archives = k.archives.filter { it.folder.isEmpty() }.map { a ->
            KnowledgePart.ArchiveRow(
                a.id, a.name,
                (if (k.pretend) "" else count(a.files, "file", "files") + " · ") + size(a.bytes) + " · added " + Words.ago(a.added, now) +
                    if (a.skipped > 0) " · ${count(a.skipped, "file was", "files were")} left out (not text, or too large)" else "",
                CardButton(
                    "Remove", does = Deed.Send(Action("knowledge.remove", id = a.id)),
                    confirm = Confirm("Remove “${a.name}”?", listOf("Its files are deleted from this machine, and the assistant no longer searches them."), yes = "Remove"),
                    done = "Removed",
                ),
            )
        },
        reading = if (has && k.reading) reader?.text?.ifEmpty { null } ?: "The assistant is reading" else null,
        stop = if (has && k.reading) Action("assistant.stop", id = "knowledge") else null,
        read = if (has && !k.reading) {
            CardButton(if (k.summary.isNotEmpty()) "Read it again" else "Let the assistant read it", primary = k.summary.isEmpty() || k.stale, does = Deed.Send(Action("knowledge.read")))
        } else {
            null
        },
        problem = k.problem.ifEmpty { null }?.let { "▲ $it" },
        summary = k.summary.ifEmpty { null },
        summaryNote = if (k.summary.isEmpty()) "" else "written " + Words.ago(k.summaryAt, now),
        stale = if (k.summary.isNotEmpty() && k.stale) "The files changed since this was written." else null,
        choosePrimary = !has,
    )
}

/**
 * What the assistant learned from the owner's repositories and reviews.
 *
 * @property studying what it says while it studies, with [stop].
 * @property study the button that starts the study; null while it studies, and where there is no repository to study.
 * @property notes shown once there is anything, while it studies, or where there is no repository to study.
 */
data class LearnedPart(
    /** Says that no folder with the repositories is connected, and how to connect it. */
    val missing: String? = null,
    val studying: String? = null,
    val stop: Action? = null,
    val study: CardButton? = null,
    val notes: List<LearnedRow> = emptyList(),
) {
    companion object {
        const val TITLE = "What the assistant learned from your repositories"
        const val LEAD = "From your code, the review comments on it and your own Slack messages: how the code is written, what reviewers ask for, what not to copy, and how you write. " +
            "The assistant follows these notes in every task, review and message. Correct them where they are wrong. What it reads goes to its provider, like the rest of its work."
    }
}

/**
 * One note, folded.
 *
 * @property again "Study again" or "Study"; asks first when the owner wrote the note; null while the assistant studies.
 */
data class LearnedRow(
    val id: String,
    val name: String,
    val note: String,
    val problem: String? = null,
    val missing: String? = null,
    val text: String = "",
    val edit: String,
    val again: CardButton? = null,
) {
    val label get() = "The note: $name"

    /** What the owner wrote instead; empty removes the note. */
    fun save(text: String) = Action("learn.edit", id = id, text = text.trim())

    companion object {
        const val EMPTY = "Nothing is written here yet."
        const val SAVE = "Save"
        const val CANCEL = "Cancel"
        const val HINT = "Leave it empty to remove the note."
        const val SAVED = "Saved"
    }
}

fun learnedPart(s: Snapshot, now: Instant): LearnedPart? {
    val missing = ReposNote.of(s, "Study my repositories")
    val le = s.learned ?: return missing?.let { LearnedPart(missing = it) }
    // the repositories, how the owner writes, and how they write in the team chat
    val notes = le.repos + listOfNotNull(le.voice, le.chat)
    val any = notes.any { it.text.isNotEmpty() || it.problem.isNotEmpty() }
    val studying = le.studying.isNotEmpty()
    val repos = le.repos.isNotEmpty()
    return LearnedPart(
        missing = missing,
        studying = le.studying.ifEmpty { null },
        stop = if (studying) Action("assistant.stop", id = "learning") else null,
        // without a repository there is nothing to study: the notes stand alone, each with its own button
        study = if (studying || !repos) null else CardButton(if (any) "Study everything again" else "Study my repositories and reviews", primary = !any, does = Deed.Send(Action("learn.study"))),
        notes = if (!any && !studying && repos) {
            emptyList()
        } else {
            notes.map { n ->
                LearnedRow(
                    n.id, n.name,
                    when {
                        n.at.isNotEmpty() -> (if (n.edited) "you wrote this " else "written ") + Words.ago(n.at, now)
                        n.problem.isNotEmpty() -> "could not be studied"
                        else -> "not studied yet"
                    },
                    n.problem.ifEmpty { null }?.let { "▲ $it" }, n.missing.ifEmpty { null }, n.text,
                    if (n.text.isNotEmpty()) "Edit" else "Write it myself",
                    if (studying) {
                        null
                    } else {
                        CardButton(
                            if (n.text.isNotEmpty()) "Study again" else "Study", does = Deed.Send(Action("learn.study", id = n.id)),
                            confirm = if (n.edited) Confirm("Study “${n.name}” again?", listOf("What you wrote here yourself is replaced by what the assistant finds."), yes = "Study again") else null,
                        )
                    },
                )
            }
        },
    )
}

/** How the assistant answers: the length, kept on this device, and the owner's own words, kept on the server. */
object Answers {
    const val TITLE = "How the assistant answers"
    const val CHANGE = "Change"
    const val DONE = "Done"
    const val LENGTH = "The length of the answers"
    const val SHORT = "Short"
    const val DETAILED = "Detailed"
    const val HINT = "Short shows the first paragraph; the rest is one click away. Kept on this device."
    const val LABEL = "How the assistant talks to you, in your own words"
    const val SAVE = "Save"
    const val DISCARD = "Discard"
    const val SAVED = "Saved"

    /** "Detailed answers · in your words: “…”" */
    fun line(full: Boolean, style: String): String {
        val own = style.trim()
        return (if (full) "Detailed answers" else "Short answers") +
            if (own.isEmpty()) " · nothing in your own words yet" else " · in your words: “" + (if (own.length > 70) own.take(70) + "…" else own) + "”"
    }

    fun save(text: String) = Action("settings.update", settings = Action.Change(answerStyle = text.trim()))
}

/** The warning where work needs the folder with the repositories and none is connected; the same words as on the web. */
object ReposNote {
    fun line(what: String) = "No folder with your repositories is connected. $what won't work without it."

    fun how(container: Boolean) = if (container) {
        "In compose.yaml, uncomment the line under “The folder with your repositories”, put your folder before the colon, then run docker compose up -d."
    } else {
        "Name the folder on the web, or start the app with -repos and the folder."
    }

    /** Null while the folder is there. */
    fun of(s: Snapshot, what: String): String? = if (!s.setup.reposMissing) null else line(what) + " " + how(s.setup.container)
}

/** The owner's own rules for every agent: read here, changed on the web. */
object MyRules {
    const val TITLE = "My rules"
    const val NONE = "None yet · rules every agent follows. Written on the web."

    /** "3 lines · every agent gets them with each task, review and answer" */
    fun line(rules: String): String {
        val n = rules.lines().count { it.isNotBlank() }
        return if (n == 0) NONE else (if (n == 1) "1 line" else "$n lines") + " · every agent gets them with each task, review and answer"
    }
}
