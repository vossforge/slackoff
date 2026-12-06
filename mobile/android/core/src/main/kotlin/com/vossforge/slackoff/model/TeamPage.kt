// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view in words: one card per person with their state in a
// tag or two; what they work on and finished is behind Show details. Facts
// only: no scores and no ranking. It is off unless turned on; off, nothing of it is shown or read.
// The words of the browser client's Team page.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.JsonObject
import java.time.Instant

/**
 * The team lead's view, as the server gives it at `api/team`.
 *
 * @property from where it was read, such as GitHub or YouTrack.
 * @property problems what could not be read, in a sentence each.
 * @property everyone every login found, for narrowing the view.
 */
data class Team(
    val readAt: String = "",
    val stuckDays: Int = 0,
    val from: List<String> = emptyList(),
    val problems: List<String> = emptyList(),
    val people: List<TeamPerson> = emptyList(),
    val everyone: List<String> = emptyList(),
) {
    companion object {
        /** Null for an answer that holds no team. */
        internal fun of(o: JsonObject): Team? {
            if ("people" !in o) return null
            fun JsonObject.item() = TeamItem(
                text("kind"), text("title"), text("ref"), text("link"), text("since"), text("why"),
                text("tone"), flag("draft"), flag("approved"), flag("checksFail"), flag("blocked"),
            )
            return Team(
                o.text("readAt"), o.number("stuckDays"), o.texts("from"), o.texts("problems"),
                o.list("people") { p ->
                    TeamPerson(
                        p.text("login"), p.text("name"), p.list("now") { it.item() },
                        p.number("merged7"), p.number("merged30"), p.number("closed7"), p.number("closed30"), p.list("stuck") { it.item() },
                        p.list("tags") { TeamTag(it.text("tone"), it.text("text")) }, p.text("load"), p.flag("attention"),
                    )
                },
                o.texts("everyone"),
            )
        }
    }
}

/**
 * One person of the team: [now] is what they work on, [stuck] what waits longer than it should.
 *
 * @property tags their state in a word or two each, the most urgent first; at most two.
 * @property load Overloaded, In work or Clear.
 * @property attention a tag asks the lead to act or to nudge.
 */
data class TeamPerson(
    val login: String,
    val name: String = "",
    val now: List<TeamItem> = emptyList(),
    val merged7: Int = 0,
    val merged30: Int = 0,
    val closed7: Int = 0,
    val closed30: Int = 0,
    val stuck: List<TeamItem> = emptyList(),
    val tags: List<TeamTag> = emptyList(),
    val load: String = "",
    val attention: Boolean = false,
)

/** A word or two of a person's state; [tone] is act (red), nudge (orange) or info (gray). */
data class TeamTag(val tone: String, val text: String)

/**
 * A pull request, task or review request; [kind] is pull, task or review, [why] says why it is stuck
 * and [tone] how much it asks of the lead. The flags are what the source says of it.
 */
data class TeamItem(
    val kind: String,
    val title: String,
    val ref: String,
    val link: String = "",
    val since: String = "",
    val why: String = "",
    val tone: String = "",
    val draft: Boolean = false,
    val approved: Boolean = false,
    val checksFail: Boolean = false,
    val blocked: Boolean = false,
)

/** The team lead's view in the settings: [people] narrows it to these logins, none for everybody; [stuckDays] 0 is the usual 3. */
data class TeamSettings(val on: Boolean = false, val people: List<String> = emptyList(), val stuckDays: Int = 0)

/** The team lead's view, as far as the phone has it. */
sealed interface TeamRead {
    data object Opening : TeamRead

    data class Failed(val words: String) : TeamRead

    data class Read(val team: Team) : TeamRead
}

/**
 * @property off said instead of everything else while the view is off.
 * @property reading said while the view is read for the first time; [failed] when that did not work.
 * @property top "From GitHub · read 5 min ago · stuck after 3 days".
 * @property notRead "2 not read", folded over [problems]; null when everything was read.
 * @property attention the cards of who has a red or orange tag, under [ATTENTION]; [rest] the others, by name,
 *   under [REST] when there are both.
 * @property nobody said instead of the cards when there are none.
 * @property filter the one button that narrows who is shown.
 */
data class TeamPage(
    val off: String? = null,
    val reading: String? = null,
    val failed: String? = null,
    val top: String = "",
    val notRead: String? = null,
    val problems: String = "",
    val attention: List<TeamCard> = emptyList(),
    val rest: List<TeamCard> = emptyList(),
    val nobody: String? = null,
    val filter: TeamFilter? = null,
) {
    companion object {
        const val TITLE = "Team"
        const val OFF = "The team view is off. "
        const val TURN_ON = "Turn it on in Settings."
        const val READING = "Reading…"
        const val FAILED = "The team view could not be read. "
        const val ATTENTION = "Needs attention"
        const val REST = "Everyone else"
        const val SHOW = "Show details"
        const val HIDE = "Hide details"

        fun save(change: Action.Change) = Action("settings.update", settings = change)
    }
}

/**
 * One person's card: closed, only the [name], the [load] in quiet words and the [tags]; open, the [lines] and [merged].
 *
 * @property login shown beside the [name] when the person has a name of their own.
 * @property merged "Merged 1 in 7 days · 2 in 30 days".
 */
data class TeamCard(
    val key: String,
    val name: String,
    val login: String? = null,
    val load: String = "",
    val tags: List<TeamTag> = emptyList(),
    val lines: List<TeamLine> = emptyList(),
    val merged: String = "",
)

/**
 * One item: "PR", the [ref] as a [link] where there is a safe one, the [title], [flag] (Draft or Approved),
 * and in muted words [why]. A stuck one has a thin bar of its [tone] at the left.
 */
data class TeamLine(
    val kind: String,
    val ref: String,
    val link: String? = null,
    val title: String = "",
    val why: String = "",
    val tone: String = "",
    val flag: String = "",
)

/**
 * Who is shown: "Filter team (4/5)", a sheet with a box per login.
 */
data class TeamFilter(val label: String, val people: List<Pick>) {
    /** One login, [on] when shown; pressing it sends [press]. */
    data class Pick(val login: String, val on: Boolean, val press: Action)

    companion object {
        const val TITLE = "Filter team"
        const val DONE = "Done"
    }
}

/** The part of the settings that turns the view on, and once on, says after how long something is stuck. */
data class TeamPart(val on: Boolean, val toggle: Action, val stuckDays: Int) {
    fun stuck(days: Int) = TeamPage.save(Action.Change(teamStuckDays = days))

    companion object {
        const val TITLE = "Team"
        const val SWITCH = "Team view"
        const val TEXT = "For a team lead: what each person works on and what is stuck. Read-only."
        const val STUCK = "Stuck after"
        const val OPEN = "Open the team view"

        /** After how many days something is stuck. */
        val STUCK_DAYS = listOf(1 to "1 day", 2 to "2 days", 3 to "3 days", 5 to "5 days", 7 to "a week", 14 to "2 weeks")
    }
}

private val itemKinds = mapOf("pull" to "PR", "task" to "Task", "review" to "Review")

/** The setting itself, with the owner's own data and with the test data alike. */
fun teamPart(s: Snapshot): TeamPart {
    val t = s.settings.team
    return TeamPart(t.on, TeamPage.save(Action.Change(teamOn = !t.on)), if (t.stuckDays == 0) 3 else t.stuckDays)
}

fun teamPage(s: Snapshot, read: TeamRead?, now: Instant): TeamPage {
    if (!s.settings.team.on) return TeamPage(off = TeamPage.OFF)
    val team = when (read) {
        null, TeamRead.Opening -> return TeamPage(reading = TeamPage.READING)
        is TeamRead.Failed -> return TeamPage(failed = TeamPage.FAILED + read.words)
        is TeamRead.Read -> read.team
    }
    val days = team.stuckDays
    val people = team.people.sortedBy { it.name.ifEmpty { it.login }.lowercase() }
    return TeamPage(
        top = (if (team.from.isEmpty()) "" else "From " + team.from.joinToString(", ") + " · ") + "read " + Words.ago(team.readAt, now) +
            " · stuck after $days ${Words.plural(days, "day", "days")}",
        notRead = team.problems.takeIf { it.isNotEmpty() }?.let { "${it.size} not read" },
        problems = team.problems.joinToString(" "),
        attention = people.filter { it.attention }.map(::card),
        rest = people.filterNot { it.attention }.map(::card),
        nobody = when {
            team.people.isNotEmpty() -> null
            team.everyone.isNotEmpty() -> "Nobody chosen has anything open or done."
            else -> "Nobody found yet. Pick the repositories and projects you work on in Settings."
        },
        filter = filter(team, s.settings.team.people),
    )
}

private fun card(p: TeamPerson): TeamCard {
    fun same(a: TeamItem, b: TeamItem) = a.kind == b.kind && a.ref == b.ref
    val items = p.stuck + p.now.filter { i -> p.stuck.none { same(it, i) } }
    return TeamCard(
        key = p.login,
        name = p.name.ifEmpty { p.login },
        login = p.login.takeIf { p.name.isNotEmpty() },
        load = p.load,
        tags = p.tags,
        lines = items.map(::line),
        merged = "Merged ${p.merged7} in 7 days · ${p.merged30} in 30 days",
    )
}

private fun line(i: TeamItem) = TeamLine(
    itemKinds[i.kind].orEmpty(), i.ref, i.link.takeIf { it.startsWith("https://") }, i.title, i.why, i.tone,
    if (i.draft) "Draft" else if (i.approved) "Approved" else "",
)

private fun filter(team: Team, chosen: List<String>): TeamFilter? {
    val all = (team.everyone + chosen).distinct()
    if (all.isEmpty()) return null
    val base = chosen.ifEmpty { all }
    fun pick(login: String, on: Boolean): Action {
        val next = if (on) (base + login).distinct() else base.filter { it != login }
        return TeamPage.save(Action.Change(teamPeople = if (next.size == all.size) emptyList() else next))
    }
    return TeamFilter(
        "Filter team (${base.size}/${all.size})",
        all.map { login -> TeamFilter.Pick(login, login in base, pick(login, login !in base)) },
    )
}
