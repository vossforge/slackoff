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

    val checkStates = mapOf("ok" to "checks passed", "fail" to "checks failing", "running" to "checks running", "none" to "no checks", "unknown" to "checks not readable")
    val checkGlyphs = mapOf("ok" to "✓", "fail" to "✕", "running" to "●", "none" to "○", "unknown" to "?")
    val reviewStates = mapOf(
        "new" to "not started", "starting" to "the assistant is starting", "working" to "the assistant is working",
        "ready" to "the assistant's review is ready", "error" to "stopped with an error",
    )

    /** A pull request's name the way its code host writes it. */
    fun pullRequest(repo: String, number: Int, host: String) = if (number == 0) "$repo · local branch" else "$repo ${if (host == "GitLab") "!" else "#"}$number"

    fun pullRequest(p: PullRequest) = pullRequest(p.repo, p.number, p.host)

    /** "#12", "!12" or "local branch": a pull request's name under its repository, where that is said already. */
    fun pullNumber(number: Int, host: String) = if (number == 0) "local branch" else "${if (host == "GitLab") "!" else "#"}$number"

    /**
     * Where a pull request's name is among a line of facts ("acme/web #12", "acme/web · local branch", "#12"), for its
     * small "↗" to the code host to stay right beside it; the last fact when no name is among them.
     */
    fun nameAt(facts: List<String>) = facts.indexOfFirst { pullName.matches(it) }.let { if (it < 0) facts.lastIndex else it }

    private val pullName = Regex("""(\S+ )?[#!]\d+|(\S+ · )?local branch""")

    /** "Draft", "In review", "Local"; empty when the state says nothing. */
    fun badge(p: PullRequest) = if (p.number == 0) "Local" else states[p.state].orEmpty()

    /** "main ← feature": the branch it merges into first, as the code host shows it. */
    fun branches(base: String, head: String) = "$base ← $head"

    /** Where a comment is posted, in words. */
    fun codeHost(host: String) = host.ifEmpty { "the code host" }
}

fun Snapshot.person(id: String) = people.firstOrNull { it.id == id }?.name ?: id

fun Snapshot.defaultBranch(repo: String) = repositories.firstOrNull { it.name == repo }?.defaultBranch?.ifEmpty { null } ?: "main"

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
