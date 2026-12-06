// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A question to the assistant about one line of a pull request. It goes to
// the pull request's conversation (or the review's) with the line quoted
// first, and the page puts the question and its answer back under the line
// by that quote, as web/static/js/lineask.js does.

package com.vossforge.slackoff.model

import java.time.Instant

/**
 * One question about a line and what the assistant said to it.
 *
 * @property waiting no answer yet.
 * @property sending sent, and the conversation has not read it back yet.
 * @property status the words in place of an answer that is not there; empty with an answer.
 */
data class LineAsked(
    val question: String,
    val answer: String = "",
    val whenAsked: String = "",
    val waiting: Boolean = false,
    val sending: Boolean = false,
    val status: String = "",
)

object LineAsk {
    const val ASKED = "You asked the assistant"

    /** The first words of a question about a line; the same on the web. */
    fun head(file: String, line: Int, side: String) = "> $file, ${if (side == "old") "removed line" else "line"} $line:"

    /** The whole message: the line quoted with its code, then the question. */
    fun quote(file: String, line: Int, side: String, code: String, text: String) = "${head(file, line, side)} ${code.trim().firstSigns(160)}\n$text"

    /** The conversation in which a published pull request's lines are asked about, task or not. */
    fun scope(pr: String) = "pr:$pr"

    /**
     * The questions asked about one line, oldest first, each with the assistant's answer when it is there: the assistant's words between the
     * question and the next thing the owner said. `pending` are messages sent and not read back yet.
     */
    fun asks(talk: Conversation?, pending: List<String>, file: String, line: Int, side: String, now: Instant): List<LineAsked> {
        val head = head(file, line, side)
        fun question(text: String) = text.substring(text.indexOf('\n') + 1).trim()
        val turns = talk?.turns.orEmpty()
        val out = mutableListOf<LineAsked>()
        turns.forEachIndexed { i, t ->
            if (t.role != "owner" || !t.text.startsWith(head)) return@forEachIndexed
            val said = mutableListOf<String>()
            for (next in turns.drop(i + 1)) {
                if (next.role == "owner") break
                if (next.role == "assistant" && next.text.isNotEmpty()) said += next.text
            }
            out += LineAsked(
                question(t.text), said.joinToString("\n\n"), Words.ago(t.time, now), waiting = said.isEmpty(),
                status = if (said.isNotEmpty()) "" else if (talk?.working == true) "The assistant is answering…" else "No answer yet.",
            )
        }
        for (p in pending) {
            if (p.startsWith(head)) out += LineAsked(question(p), waiting = true, sending = true, status = "Sending…")
        }
        return out
    }
}
