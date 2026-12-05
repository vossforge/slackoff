// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Asking the assistant from anywhere: the question about a page asked from
// that page, and the skills it has. The words of the browser client.

package com.vossforge.slackoff.model

/**
 * The question about a page asked from that page: a sheet with the conversation and a box.
 * Only the page's name goes along with a question, never what is on the page.
 *
 * @param page home, pulls, projects, errors or system.
 */
class AskPanel(private val s: Snapshot, val page: String) {
    /** Where the button stands at all: where the assistant answers, on the pages with no chat of their own. */
    val shown get() = s.can("assistant") && page in NAMES

    /** "Ask about work" and "Change this app", where the app can be changed from inside; empty otherwise. */
    val scopes: List<Pair<String, String>> get() = if (s.can("app")) listOf("general" to "Ask about work", "app" to "Change this app") else emptyList()

    val title get() = TITLE

    fun placeholder(scope: String) = if (scope == "app") "What should be different in this app?" else "Ask about your work or about this app"

    /** Null while the box is empty; a change to the app only where it can be changed. */
    fun action(scope: String, text: String): Action? {
        val words = text.trim()
        if (words.isEmpty()) return null
        val where = if (scope == "app" && scopes.isNotEmpty()) "app" else "general"
        return Action("ask", scope = where, page = NAMES[page] ?: "Home", text = words)
    }

    companion object {
        const val TITLE = "Ask the assistant"
        const val BUTTON = "Ask"
        const val CHOICE = "What to talk about"
        const val CLOSE = "Close"

        /** The turns of the conversation shown in the sheet. */
        const val LAST = 8
        val NAMES = mapOf("home" to "Home", "pulls" to "My pull requests", "projects" to "Projects", "errors" to "Errors", "team" to "Team", "system" to "System")
    }
}

/**
 * One skill: on what the app shows it starts at once; on the owner's words it asks for them first; the meeting record asks for a file.
 *
 * @property asks the box's placeholder, for a skill on words.
 */
data class SkillRow(val id: String, val name: String, val about: String, val needs: String, val asks: String = "", val takes: String = "") {
    constructor(skill: Skill) : this(skill.id, skill.name, skill.about, if (skill.needs == "work" || skill.needs == "text") skill.needs else "file", skill.asks, skill.takes)

    /** It starts on the press, with nothing to give. */
    val atOnce get() = needs == "work"

    /** What is sent: the skill's name on its own, or "NAME:\n\nTEXT"; null while words are needed and there are none. */
    fun action(text: String = ""): Action? {
        if (needs == "work") return ask(name)
        val words = text.trim()
        if (words.isEmpty()) return null
        return ask("$name:\n\n$words")
    }

    /** For the meeting record: the question that names the file it was given as, and who the owner is in it. */
    fun record(archive: Knowledge.Archive, who: String = ""): Action {
        val name = who.trim()
        return ask("Read the meeting record “${archive.name}”. It is in the folder “${archive.id}” of what I gave you to know." + if (name.isEmpty()) "" else " In the record I am “$name”.")
    }

    private fun ask(text: String) = Action("ask", scope = "general", page = "Assistant", skill = id, text = text)

    companion object {
        const val TITLE = "Skills"
        const val NOTE = "The answer comes in the chat below. What you write here goes to the assistant's provider."
        const val ASK = "Ask"
        const val EMPTY = "Write or paste the text first"
        const val RECORD = "Choose the record"
        const val NO_FILE = "No file chosen"
        const val PASTE = "…or paste the text of the record here"
        const val WHO = "Your name in the record"
        const val WHO_HINT = " · so that it knows which tasks are yours; may stay empty"
        const val WHO_PLACEHOLDER = "As the record names you"
        const val RECORD_NOTE = "A text transcript, as most meeting tools export it (.vtt, .srt, .txt). Sound and video are not read. " +
            "The record is kept on this machine with what you gave the assistant to know; remove it on the System page. What the assistant reads goes to its provider."
        const val READ = "Read it"
        const val RECORD_MISSING = "Choose the record or paste its text"
    }
}
