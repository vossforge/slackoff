// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// With one's own data: whether anything is read yet, the one line Home says
// when the owner must act, and the list of what works, in the words of the
// browser client. Where the browser leads to a tab of Settings, the phone
// leads to a part of its System page, or to its Settings.

package com.vossforge.slackoff.model

/** Where a step is mended: a page that lies on another one, or else a part of the System page. */
data class Fix(val to: Place? = null, val part: String = Own.WORKS)

/** The one short line on Home: "1 thing needs you · Fix". */
data class ActLine(val text: String, val label: String, val fix: Fix)

/**
 * One part in one line: its name, its state in a few words, and why behind a toggle.
 *
 * @property mark the glyph of its state; [word] says it for those who do not see it.
 * @property shout the word is shown, not only the mark: the owner has a step to take.
 * @property button does the step at once ("Try again"); then there is no [fix].
 * @property fix "Fix" or "Set up", and where it leads.
 */
data class CapRow(
    val id: String,
    val name: String,
    val look: String,
    val mark: String,
    val word: String,
    val text: String,
    val detail: String,
    val shout: Boolean,
    val button: CardButton? = null,
    val fix: Pair<String, Fix>? = null,
)

/**
 * What works and what does not: the parts that count first, and the ones not set up, or coming later, folded under [unset].
 * Only what needs the owner ([todo]) and what is done here in one press ([offered]) is open; what works is folded
 * under "Works · N", and when nothing needs the owner ([allWork]) the whole part is one quiet line.
 */
data class Works(val rows: List<CapRow>, val unset: List<CapRow>) {
    /** "Not set up · 3". */
    val unsetLine get() = "${Own.NOT_SET_UP} · ${unset.size}"
    val todo get() = rows.filter { it.look == "needs" || it.look == "waits" }
    val offered get() = rows.filter { it.look == "optional" }
    val working get() = rows.filter { it.look == "ready" }
    val allWork get() = todo.isEmpty() && working.isNotEmpty()
    /** "Works · 4". */
    val workingLine get() = "Works · ${working.size}"

    companion object {
        const val ALL_WORK = "Everything works ✓"
    }
}

object Own {
    /** The parts of the System page a step leads to. */
    const val WORKS = "What works"
    const val AGENT = "Agent"
    const val CONNECTORS = "Connectors"
    const val NOT_SET_UP = "Not set up"
    const val TEST_DATA = "Test data"
    const val HOME = "Home"

    /** What is read from outside: one of them working is enough for the dashboard. */
    private val SOURCES = listOf("pulls", "tracker", "chat", "errors", "tasks")
    private val ORDER = listOf("needs", "waits", "ready", "later", "optional")
    private val STATES = mapOf(
        "needs" to ("●" to "Your step"),
        "waits" to ("…" to "Waits for the agent"),
        "optional" to ("○" to "Not set up"),
        "later" to ("–" to "Not in this version yet"),
        "ready" to ("✓" to "Works"),
    )

    /** The words of a button that does a step at once: for a part not set up, and for one that failed. */
    private val ACTS = mapOf("repos.get" to Triple("Try again", "Try again", "Getting a copy…"))

    /** Something is read: Home is the dashboard. */
    fun reading(s: Snapshot) = SOURCES.any { id -> s.capabilities.any { it.id == id && it.state == "ready" } }

    /** Where the browser's address of a setting leads on the phone. */
    fun fix(link: String, otherwise: String = WORKS): Fix {
        val at = link.substringAfter("?at=", "")
        return when {
            link.startsWith("#/settings/connections") -> when (at) {
                "agents" -> Fix(part = AGENT)
                "hosts" -> Fix(part = CodeHost.TITLE)
                "connectors" -> Fix(part = CONNECTORS)
                "tracker", "errors" -> Fix(Place.Settings)
                else -> Fix(part = WORKS)
            }
            link.startsWith("#/settings/behaviour") -> Fix(Place.Settings)
            // the repositories and projects are picked in Settings, under What I work on
            link.startsWith("#/settings/scope") -> Fix(Place.Settings, PickPart.TITLE)
            link.startsWith("#/assistant") && at == "knowledge" -> Fix(part = KnowledgePart.FOLD)
            else -> placeOf(link)?.let { Fix(it) } ?: Fix(part = otherwise)
        }
    }

    /** What the owner must do now: the parts set up that do not work, and an agent's sign-in that ended. */
    fun steps(s: Snapshot): List<Pair<String, Fix>> {
        val caps = s.capabilities.filter { it.look == "needs" }
            .map { c -> c.name to (c.link.ifEmpty { null }?.let { fix(it) } ?: Fix(part = if (c.id == "assistant") AGENT else WORKS)) }
        // a code host's sign-in that ended is the pull requests' step already
        val engines = s.setup.engines.map { it.id }.toSet()
        val ended = s.accesses.filter { it.status == "expired" && it.id in engines }.map { it.name to Fix(part = AGENT) }
        return caps + ended
    }

    /** One short line, only when the owner must act; [fresh] while nothing is read, when it says what to set up first. */
    fun line(s: Snapshot, fresh: Boolean): ActLine? {
        val todo = steps(s)
        if (todo.isNotEmpty()) {
            return if (todo.size == 1) ActLine("1 thing needs you", "Fix", todo[0].second) else ActLine("${todo.size} things need you", "Fix", Fix(part = WORKS))
        }
        // GitHub is connected and no repository is picked: nothing of it can be shown before
        val pick = s.capabilities.firstOrNull { it.id == "pulls" }
        if (pick?.state == "optional" && pick.link.startsWith("#/settings/scope")) return ActLine("Pick the repos you work on", "Pick", fix(pick.link))
        return if (fresh) ActLine("Connect your code host or tracker", "Connect", Fix(part = CodeHost.TITLE)) else null
    }

    /** Every part: what needs the owner first, then what works; what is not set up, and has no button, is folded. */
    fun works(s: Snapshot): Works {
        val list = s.capabilities.withIndex().sortedWith(compareBy({ ORDER.indexOf(it.value.look).let { i -> if (i < 0) ORDER.size else i } }, { it.index })).map { row(it.value) }
        val unset = list.filter { (it.look == "optional" && it.button == null) || it.look == "later" }
        return Works(list - unset.toSet(), unset)
    }

    private fun row(c: Capability): CapRow {
        val look = c.look
        val (mark, word) = STATES[look] ?: STATES.getValue("later")
        val button = ACTS[c.act]?.let { (get, again, done) ->
            CardButton(if (look == "needs") again else get, does = Deed.Send(Action(c.act)), done = done)
        }
        val fix = if (button == null && c.link.isNotEmpty() && look != "ready") (if (look == "needs") "Fix" else "Set up") to fix(c.link) else null
        return CapRow(c.id, c.name, look, mark, word, c.text, c.detail, look == "needs", button, fix)
    }
}
