// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// "What I work on" in words, as the browser client's picker (pick.js) says
// it: which repositories on GitHub and which projects of the tracker the
// owner works on. Each is worked on, among the others, or hidden; only the
// ones worked on are read. What the owner's own activity points at is
// suggested, and nothing is picked before the owner presses for it.

package com.vossforge.slackoff.model

import java.time.Instant

/** The repositories on GitHub, then the tracker's projects. */
data class PickPart(val lists: List<PickListView> = emptyList()) {
    companion object {
        const val TITLE = "What I work on"
        const val NONE = "None picked yet"
    }
}

/**
 * One list: its search, the suggestions, the ones worked on, the others, the hidden ones when asked.
 *
 * @property missing where the list cannot be read: "GitHub: not connected", and the way to connect it.
 * @property status said only for a read under way or a list never read.
 * @property problem the last read failed: one short line, its reason or steps behind a tap.
 * @property access what hides more of them, such as an organisation's single sign-on.
 * @property suggested empty while searching.
 * @property othersOpen the others open by themselves while searching, so a match is seen at once.
 * @property listFirst asked of the server once, the first time the page is opened.
 */
data class PickListView(
    val scope: String,
    val title: String,
    val missing: ActLine? = null,
    val status: String? = null,
    val problem: PickNote? = null,
    val access: List<PickNote> = emptyList(),
    val search: String = "",
    val refresh: CardButton? = null,
    val refreshing: Boolean = false,
    val suggested: List<PickRow> = emptyList(),
    val working: List<PickRow> = emptyList(),
    val workingEmpty: String? = null,
    val others: List<PickRow> = emptyList(),
    val othersTitle: String = "",
    val othersOpen: Boolean = false,
    val othersEmpty: String? = null,
    val hiddenCount: Int = 0,
    val hidden: List<PickRow> = emptyList(),
    val about: List<String> = emptyList(),
    val listFirst: Action? = null,
) {
    /** "Show hidden (2)"; null while nothing is hidden and the hidden ones are not shown. */
    fun showHidden(shown: Boolean) = if (hiddenCount > 0 || shown) "Show hidden ($hiddenCount)" else null

    companion object {
        const val SUGGESTED = "Suggested"
        const val WORKING = "Working on"
        const val ABOUT = "About this list"
    }
}

/** One short line; its reason ([detail]) or numbered [steps] open only on a tap of [label]. */
data class PickNote(val text: String, val label: String = "Details", val detail: String = "", val steps: List<HowStep> = emptyList()) {
    val opens get() = detail.isNotEmpty() || steps.isNotEmpty()
}

/** One numbered step of what to do: [text], then a link to [link] named [linkText] when there is one, then [after]. */
data class HowStep(val text: String, val link: String = "", val linkText: String = "", val after: String = "")

/**
 * One repository or project, or a suggestion: its name, what is to be known of it, and its buttons.
 *
 * @property note "private · archived", or for a suggestion why it is suggested.
 * A row with no [id] only says how many more there are: "12 more. Search to find them."
 */
data class PickRow(val id: String, val name: String, val note: String = "", val buttons: List<CardButton> = emptyList(), val label: String = "")

object Picking {
    /** How many rows of a group are shown at once: a search narrows the rest. */
    const val SHOWN = 200

    /** When GitHub listed only some repositories and a search finds fewer than this, GitHub is asked for that search too. */
    const val FEW = 5

    /** The words of a search, in lower case. */
    fun words(query: String) = query.lowercase().split(Regex("""[\s/]+""")).filter { it.isNotEmpty() }

    /** Whether every word is in the item's name or owner. An empty search finds all. */
    fun matches(item: PickItem, query: String): Boolean {
        val hay = (item.name + " " + item.owner).lowercase()
        return words(query).all { hay.contains(it) }
    }

    /**
     * The search GitHub is asked for, once a term, when its list stopped before the end and the
     * search finds few in it; null otherwise. [asked] holds the terms asked before.
     */
    fun searching(list: PickList, query: String, asked: Set<String>): Action? {
        val term = query.trim().lowercase()
        if (!list.more || term.length < 2 || term in asked) return null
        if (list.items.count { matches(it, query) } >= FEW) return null
        return Action("pick.search", scope = "repo", text = query.trim())
    }

    fun set(scope: String, id: String, mode: String) = Action("pick.set", scope = scope, id = id, mode = mode)
}

/**
 * What I work on, for the search typed into each list ([queries] by scope: repo, project) and
 * the lists whose hidden ones are shown ([showHidden]).
 */
fun pickPart(s: Snapshot, now: Instant, queries: Map<String, String> = emptyMap(), showHidden: Set<String> = emptySet()): PickPart {
    val picks = s.setup.picks
    val repos = picks?.repos?.let { pickList("repo", "Repositories on GitHub", it, "repositories", now, queries["repo"].orEmpty(), "repo" in showHidden) }
        ?.copy(about = picks.repos.about(now) + "A git folder the app was started with (its -repos option) is read as well.")
        ?: PickListView("repo", "Repositories on GitHub", missing = ActLine("GitHub: not connected", "Connect", Fix(part = CodeHost.TITLE)))
    val projects = picks?.projects?.let { list ->
        val unit = list.unit.ifEmpty { "projects" }
        pickList("project", unit.replaceFirstChar { it.uppercase() } + " in " + list.what, list, unit, now, queries["project"].orEmpty(), "project" in showHidden)
            .copy(
                about = list.about(now),
                // the tracker's projects are listed once by themselves, the first time the page is opened
                listFirst = if (!list.listed && !list.loading && list.problem.isEmpty()) Action("pick.list", scope = "project") else null,
            )
    } ?: PickListView("project", "Projects in your tracker", missing = ActLine("No tracker", "Choose", Fix(Place.Settings)))
    return PickPart(listOf(repos, projects))
}

private fun PickList.about(now: Instant) = listOfNotNull(readAt.ifEmpty { null }?.let { "Listed from $what ${Words.ago(it, now)}." })

private fun pickList(scope: String, title: String, list: PickList, unit: String, now: Instant, query: String, showHidden: Boolean): PickListView {
    val found = list.items.filter { Picking.matches(it, query) }.sortedBy { it.name.lowercase() }
    val working = found.filter { it.state == "working" }
    val hidden = found.filter { it.state == "hidden" }
    val others = found.filter { it.state != "working" && it.state != "hidden" }
    val searching = query.isNotBlank()

    fun row(item: PickItem): PickRow {
        val marks = listOfNotNull("private".takeIf { item.private }, "archived".takeIf { item.archived }, "no longer listed".takeIf { item.gone })
        fun button(label: String, mode: String, done: String? = null, primary: Boolean = false) =
            CardButton(label, primary = primary, does = Deed.Send(Picking.set(scope, item.id, mode)), done = done)
        val buttons = when (item.state) {
            "working" -> listOf(button("Move to Other", "other"))
            "hidden" -> listOf(button("Un-hide", "other", item.name + " is among the others again"))
            else -> listOf(button("Work on it", "working"), button("Hide", "hidden", item.name + " is hidden"))
        }
        return PickRow(item.id, item.name, marks.joinToString(" · "), buttons)
    }

    fun rows(items: List<PickItem>) = items.take(Picking.SHOWN).map(::row) +
        if (items.size > Picking.SHOWN) listOf(PickRow("", "", "${items.size - Picking.SHOWN} more. Search to find them.")) else emptyList()

    val again = if (list.loading) "Reading the list…" else "Read the list again"
    return PickListView(
        scope = scope,
        title = title,
        // only a state worth a line is said: a read under way, or nothing listed yet
        status = when {
            list.loading && !list.listed -> "Reading the $unit from ${list.what}…"
            !list.listed && list.problem.isEmpty() -> "Not listed yet"
            else -> null
        },
        problem = list.problem.ifEmpty { null }?.let {
            if (list.fix.isNotEmpty()) PickNote(it, "How", steps = list.fix) else PickNote(it, "Details", detail = list.why)
        },
        access = list.access.map { it.copy(label = it.label.ifEmpty { "Details" }) },
        search = "Search $unit by name or owner",
        refresh = CardButton(again, does = Deed.Send(Action("pick.list", scope = scope))),
        refreshing = list.loading,
        // what the owner's own activity points at: one line each, its reason after the name, one button that picks it
        suggested = if (searching) {
            emptyList()
        } else {
            list.proposals.map { p ->
                PickRow(
                    p.id, p.name, p.why,
                    listOf(CardButton("Work on it", does = Deed.Send(Picking.set(scope, p.id, "working")), done = p.name + " is worked on")),
                    label = "Work on " + p.name,
                )
            }
        },
        working = rows(working),
        workingEmpty = if (working.isNotEmpty()) null else if (searching) "None that you work on matches." else PickPart.NONE,
        others = rows(others),
        othersTitle = "Other (${others.size})",
        othersOpen = searching,
        othersEmpty = if (others.isNotEmpty()) null else if (searching) "Nothing among the others matches." else "No other $unit.",
        hiddenCount = hidden.size,
        hidden = if (showHidden) rows(hidden) else emptyList(),
    )
}

