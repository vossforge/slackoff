// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view in words: one row per person with what they work on,
// what they finished and what is stuck. Facts only: no scores and no
// ranking. It is off unless turned on; off, nothing of it is shown or read.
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
            fun JsonObject.item() = TeamItem(text("kind"), text("title"), text("ref"), text("link"), text("since"), text("why"))
            return Team(
                o.text("readAt"), o.number("stuckDays"), o.texts("from"), o.texts("problems"),
                o.list("people") { p ->
                    TeamPerson(
                        p.text("login"), p.text("name"), p.list("now") { it.item() },
                        p.number("merged7"), p.number("merged30"), p.number("closed7"), p.number("closed30"), p.list("stuck") { it.item() },
                    )
                },
                o.texts("everyone"),
            )
        }
    }
}

/** One person of the team: [now] is what they work on, [stuck] what waits longer than it should. */
data class TeamPerson(
    val login: String,
    val name: String = "",
    val now: List<TeamItem> = emptyList(),
    val merged7: Int = 0,
    val merged30: Int = 0,
    val closed7: Int = 0,
    val closed30: Int = 0,
    val stuck: List<TeamItem> = emptyList(),
)

/** A pull request, task or review request; [kind] is pull, task or review, [why] says why it is stuck. */
data class TeamItem(val kind: String, val title: String, val ref: String, val link: String = "", val since: String = "", val why: String = "")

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
 * @property top "From GitHub · read 5 min ago · merged and closed: 7 / 30 days · stuck after 3 days".
 * @property notRead "2 not read", folded over [problems]; null when everything was read.
 * @property nobody said instead of the rows when there are none.
 */
data class TeamPage(
    val off: String? = null,
    val reading: String? = null,
    val failed: String? = null,
    val top: String = "",
    val notRead: String? = null,
    val problems: String = "",
    val rows: List<TeamRow> = emptyList(),
    val nobody: String? = null,
    val shown: TeamShown? = null,
) {
    companion object {
        const val TITLE = "Team"
        const val OFF = "The team view is off. "
        const val TURN_ON = "Turn it on in Settings."
        const val READING = "Reading…"
        const val FAILED = "The team view could not be read. "

        fun save(change: Action.Change) = Action("settings.update", settings = change)
    }
}

/**
 * One person.
 *
 * @property login shown beside the [name] when the person has a name of their own.
 * @property facts "Merged 2 / 9 · Closed 1 / 4".
 * @property working "2 in work" over [now], or "Nothing in work".
 * @property stuckLine "1 stuck" over [stuck]; null when nothing is.
 */
data class TeamRow(
    val name: String,
    val login: String? = null,
    val facts: String,
    val working: String,
    val now: List<TeamLine> = emptyList(),
    val stuckLine: String? = null,
    val stuck: List<TeamLine> = emptyList(),
)

/** One item: "PR", the [ref] as a [link] where there is a safe one, the [title], and in muted words [why]. */
data class TeamLine(val kind: String, val ref: String, val link: String? = null, val title: String = "", val why: String = "")

/**
 * Who is shown: "Shown: everyone" or "Shown: 2 of 5", folded over a box per login.
 *
 * @property everyone the button that shows everyone again; null while everyone is shown.
 */
data class TeamShown(val label: String, val people: List<Pick>, val everyone: Action? = null) {
    /** One login, [on] when chosen; pressing it sends [press]. */
    data class Pick(val login: String, val on: Boolean, val press: Action)

    companion object {
        const val EVERYONE = "Show everyone"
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
    return TeamPage(
        top = (if (team.from.isEmpty()) "" else "From " + team.from.joinToString(", ") + " · ") + "read " + Words.ago(team.readAt, now) +
            " · merged and closed: 7 / 30 days · stuck after $days ${Words.plural(days, "day", "days")}",
        notRead = team.problems.takeIf { it.isNotEmpty() }?.let { "${it.size} not read" },
        problems = team.problems.joinToString(" "),
        rows = team.people.sortedBy { it.name.ifEmpty { it.login }.lowercase() }.map(::row),
        nobody = when {
            team.people.isNotEmpty() -> null
            team.everyone.isNotEmpty() -> "Nobody chosen has anything open or done."
            else -> "Nobody found yet. Pick the repositories and projects you work on in Settings."
        },
        shown = shown(team, s.settings.team.people),
    )
}

private fun row(p: TeamPerson) = TeamRow(
    name = p.name.ifEmpty { p.login },
    login = p.login.takeIf { p.name.isNotEmpty() },
    facts = "Merged ${p.merged7} / ${p.merged30} · Closed ${p.closed7} / ${p.closed30}",
    working = if (p.now.isEmpty()) "Nothing in work" else "${p.now.size} in work",
    now = p.now.map(::line),
    stuckLine = p.stuck.takeIf { it.isNotEmpty() }?.let { "${it.size} stuck" },
    stuck = p.stuck.map(::line),
)

private fun line(i: TeamItem) = TeamLine(itemKinds[i.kind].orEmpty(), i.ref, i.link.takeIf { it.startsWith("https://") }, i.title, i.why)

private fun shown(team: Team, chosen: List<String>): TeamShown? {
    val all = (team.everyone + chosen).distinct()
    if (all.isEmpty()) return null
    fun pick(login: String, on: Boolean) = TeamPage.save(Action.Change(teamPeople = if (on) chosen + login else chosen.filter { it != login }))
    return TeamShown(
        if (chosen.isEmpty()) "Shown: everyone" else "Shown: ${chosen.size} of ${all.size}",
        all.map { login -> TeamShown.Pick(login, login in chosen, pick(login, login !in chosen)) },
        if (chosen.isEmpty()) null else TeamPage.save(Action.Change(teamPeople = emptyList())),
    )
}
