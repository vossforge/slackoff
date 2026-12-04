// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// How things are called on every page: a person, a pull request, whose turn
// it is. The same words as in the browser client.

package com.vossforge.slackoff.model

import java.time.Instant

object Names {
    val verdicts = mapOf("silent" to "has not answered", "approved" to "approved", "changes" to "asked for changes", "commented" to "commented")
    val tests = mapOf("passed" to "The assistant's own tests passed", "failed" to "The assistant's own tests failed", "pending" to "The assistant's tests are still running")
    val states = mapOf(
        "draft" to "Draft", "open" to "Open", "published" to "Open", "in_review" to "In review", "changes" to "Changes requested",
        "approved" to "Approved", "merged" to "Merged", "closed" to "Closed",
    )

    /** A pull request's name the way its code host writes it. */
    fun pullRequest(repo: String, number: Int, host: String) = if (number == 0) "$repo · local branch" else "$repo ${if (host == "GitLab") "!" else "#"}$number"

    fun pullRequest(p: PullRequest) = pullRequest(p.repo, p.number, p.host)
}

fun Snapshot.person(id: String) = people.firstOrNull { it.id == id }?.name ?: id

/** "Mira Okafor approved, Tomas Lind has not answered" */
fun Snapshot.reviewers(p: PullRequest) = p.reviewers.joinToString(", ") { person(it.person) + " " + (Names.verdicts[it.verdict] ?: it.verdict) }

/** Whose turn it is, as a mark and a word. */
data class Turn private constructor(val kind: String, val glyph: String, val word: String) {
    companion object {
        private val all = mapOf(
            "mine" to ("●" to "Your turn"), "assistant" to ("◐" to "Assistant"), "colleagues" to ("○" to "Colleagues"), "decision" to ("◇" to "Decision"),
            "problem" to ("▲" to "Problem"), "not_started" to ("·" to "Not started"), "idle" to ("–" to "Idle"), "done" to ("✓" to "Done"),
        )

        /** What is broken or waits for the owner comes first, what nobody has to touch last. */
        val order = listOf("problem", "mine", "decision", "assistant", "colleagues", "not_started", "idle", "done")

        /** A kind the app does not know is shown as idle. */
        fun of(kind: String): Turn {
            val known = if (kind in all) kind else "idle"
            val (glyph, word) = all.getValue(known)
            return Turn(known, glyph, word)
        }

        /** "Waiting for Tomas Lind · 2 days": what stands after the word, or nothing when the word says it all. */
        fun line(view: TurnView, now: Instant) =
            (if (view.text == of(view.turn).word) "" else view.text) + (if (view.since.isEmpty()) "" else " · " + Words.span(view.since, now))
    }
}
