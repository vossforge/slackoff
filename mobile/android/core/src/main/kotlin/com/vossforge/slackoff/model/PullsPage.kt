// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// "My pull requests" as words: the open ones by what happens to them next,
// then the reviews colleagues ask for, then the ones closed lately with why. The same blocks, in the same order,
// as the browser client.

package com.vossforge.slackoff.model

import java.time.Instant

/**
 * @property summary "3 of 9 wait for you. The rest is with reviewers or the assistant."
 * @property nothing said instead of the blocks when there is nothing at all.
 */
data class PullsPage(val summary: String = "", val nothing: String? = null, val groups: List<PullsGroup> = emptyList())

/**
 * @property note "waits for you", or nothing.
 * @property open open from the start: what needs the owner.
 */
data class PullsGroup(val title: String, val note: String = "", val wrong: Boolean = false, val open: Boolean = false, val rows: List<PullRow>)

/**
 * @property badge "Open", "Approved", "Local"; empty when the state says nothing.
 * @property checks "✓ checks passed"; empty for a local branch.
 * @property warnings what to be careful about, e.g. "merges into release".
 * @property next what happens next, and who is waited for.
 */
data class PullRow(
    val id: String,
    val title: String,
    val badge: String = "",
    val checks: String = "",
    val checksFail: Boolean = false,
    val facts: List<String> = emptyList(),
    val warnings: List<String> = emptyList(),
    val next: String = "",
    val wrong: Boolean = false,
    val to: Place? = null,
    /** The pull request on its code host; empty for none. */
    val out: String = "",
    /** The tracker keys it names: each leads to its task, and to the tracker. */
    val keys: List<KeyLink> = emptyList(),
)

private val groups = listOf(
    "problem" to "Failing checks or a conflict", "mine" to "Needs you", "merge" to "Ready to merge", "waiting" to "Waiting for others",
    "draft" to "Drafts", "assistant" to "The assistant is on it", "local" to "Local, not published yet",
)
private val needsOwner = setOf("problem", "mine", "merge")

fun pullsPage(s: Snapshot, now: Instant): PullsPage {
    if (!s.can("pulls")) return PullsPage()
    val open = s.pullRequests.filter { it.state != "merged" }
    var mine = 0
    val blocks = groups.mapNotNull { (group, label) ->
        val found = open.filter { s.derived.prs[it.id]?.group == group }
        if (found.isEmpty()) return@mapNotNull null
        val tasks = found.map { it.task }.distinct() // pull requests of one task stay next to each other
        val needs = group in needsOwner
        if (needs) mine += found.size
        PullsGroup(label, if (needs) "waits for you" else "", wrong = group == "problem", open = needs, rows = found.sortedBy { tasks.indexOf(it.task) }.map { row(it, s, now) })
    }
    val requests = s.reviewRequests
    val asked = PullsGroup("Asked for your review", if (requests.any { !it.judged }) "waits for you" else "", open = true, rows = requests.map { row(it, s, now) })
    val closed = PullsGroup("Closed lately", rows = s.closedPulls.map { closedRow(it, s, now) })
    return PullsPage(
        summary = if (open.isEmpty()) "" else (if (mine > 0) "$mine of ${open.size} wait for you." else "None of them waits for you.") + " The rest is with reviewers or the assistant.",
        nothing = "No open pull requests and nobody is asking for your review.".takeIf { open.isEmpty() && requests.isEmpty() },
        groups = blocks + listOfNotNull(asked.takeIf { requests.isNotEmpty() }, closed.takeIf { s.closedPulls.isNotEmpty() }),
    )
}

/** One the owner closed from the app lately: why, and when; it opens on its code host only. */
private fun closedRow(p: PullRequest, s: Snapshot, now: Instant) = PullRow(
    id = "closed:" + p.id, title = p.title, badge = Names.badge(p),
    facts = listOf(Names.pullRequest(p), if (p.closedAt.isEmpty()) "" else "closed " + Words.ago(p.closedAt, now)).filter { it.isNotEmpty() },
    keys = listOfNotNull(keyLink(s, p.task.ifEmpty { p.key }, known = true)),
    next = if (p.closeReason.isEmpty()) "" else "Closed: " + p.closeReason,
    out = codeHostLink(p.link),
)

private fun row(p: PullRequest, s: Snapshot, now: Instant): PullRow {
    val v = s.derived.prs[p.id] ?: TurnView()
    val checks = if (p.checksState in Names.checkStates) p.checksState else "none"
    val published = p.number != 0
    val who = s.reviewers(p)
    return PullRow(
        id = p.id, title = p.title, badge = Names.badge(p),
        checks = if (published) Names.checkGlyphs[checks].orEmpty() + " " + Names.checkStates[checks].orEmpty() else "",
        checksFail = published && checks == "fail",
        facts = listOf(Names.pullRequest(p), if (p.yours) "" else p.kind, "updated " + Words.ago(p.updated, now)).filter { it.isNotEmpty() },
        keys = listOfNotNull(keyLink(s, p.task.ifEmpty { p.key }, known = true)),
        warnings = listOfNotNull(("merges into " + p.base).takeIf { p.base.isNotEmpty() && p.base != s.defaultBranch(p.repo) }, p.baseWarning.ifEmpty { null }),
        next = v.text + (if (v.since.isEmpty()) "" else " · " + Words.span(v.since, now)) + (if (who.isEmpty()) "" else " · $who"),
        wrong = v.turn == "problem",
        to = Place.Changes(p.id),
        out = codeHostLink(p.link),
    )
}

private fun row(r: ReviewRequest, s: Snapshot, now: Instant) = PullRow(
    id = "review:" + r.id, title = r.title,
    facts = listOf(s.person(r.author), Names.pullRequest(r.repo, r.number, r.host), Names.branches(r.base, r.head), "asked " + Words.ago(r.time, now)),
    next = when {
        r.judged -> (if (r.verdict == "approve") "You approved it " else "You asked for changes ") + Words.ago(r.verdictTime, now)
        r.drafts.isNotEmpty() -> if (r.drafts.size == 1) "One comment is not posted yet" else "${r.drafts.size} comments are not posted yet"
        s.isOwn -> "Waits for your review"
        else -> Names.reviewStates[r.status] ?: r.status
    },
    to = Place.Review(r.id),
    out = codeHostLink(r.link),
    keys = r.tickets.mapNotNull { keyLink(s, it) },
)
