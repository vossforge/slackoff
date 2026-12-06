// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A colleague's pull request the owner was asked to review, in the words of
// the browser client: what it is, what the assistant made of it, the comments
// that are written and not posted yet, and what the owner can say as a whole.

package com.vossforge.slackoff.model

import java.time.Duration
import java.time.Instant

/**
 * @property name "lantern/web #392 · by Elif Kaya · main ← grid-skeletons"
 * @property verdict "You approved this pull request 5 min ago.": the review is given, nothing more is asked.
 * @property asks with one's own data: who asks and since when, and how a comment is made.
 * @property scope the conversation about this pull request.
 * @property whole comments that belong to no line of the changes; [drafts] stand under lines of them.
 * @property writing what a line of the code opens; null once the review is given.
 * @property verdicts what the owner can say about all of it, least first; the last one is the one the page expects.
 */
data class ReviewPage(
    val id: String = "",
    val name: String = "",
    val title: String = "",
    val explanation: String = "",
    val description: String = "",
    val verdict: String? = null,
    val asks: Asks? = null,
    val assistant: Assistant = Assistant.Fresh,
    val scope: String = "",
    val whole: List<DraftBox> = emptyList(),
    val drafts: List<DraftBox> = emptyList(),
    val files: List<DiffFile> = emptyList(),
    val noCode: String? = null,
    val writing: Writing? = null,
    val verdicts: List<Verdict> = emptyList(),
    /** The pull request on its code host. */
    val hostLink: HostLink? = null,
    /** "Test it" and the assistant's last report on the tests. */
    val testing: Testing? = null,
    /** "With your notes: …": the owner's notes that went with the assistant's review; empty for none. */
    val notesWent: String = "",
) {
    data class Asks(val who: String, val note: String)

    /** Where the assistant's own review stands. */
    sealed interface Assistant {
        /** Not asked yet. */
        data object Fresh : Assistant

        /** It is reading the changes. */
        data object Reading : Assistant

        /** It has read them: what went wrong or changed since, and what can be asked of it now. */
        data class Read(val warnings: List<Again>, val lay: Boolean, val again: Boolean) : Assistant
    }

    /** Something to tell the owner about the assistant's review, with the button that sets it right. */
    data class Again(val text: String, val button: String)

    /**
     * @property by "Your comment" or "Drafted by the assistant"
     * @property open it can still be changed or dropped.
     */
    data class DraftBox(val id: String, val file: String = "", val line: Int = 0, val side: String = "new", val by: String, val text: String, val open: Boolean = true)

    /** Both, whenever the review can still be written: a comment kept for the review, or the same words as a question for the assistant. */
    data class Writing(
        val placeholder: String = "Your comment, or a question for the assistant",
        val add: String = "Add to my review",
        val ask: String = "Ask the assistant",
        val hint: String = "",
    )

    /**
     * One way to send the review, and the question asked before it goes.
     *
     * @property kind comment, changes or approve.
     * @property note what stands in the note to the author before the owner writes.
     * @property include "Include the 2 comments on the code"; empty when there are none.
     */
    data class Verdict(
        val kind: String,
        val label: String,
        val primary: Boolean = false,
        val title: String,
        val line: String,
        val note: String = "",
        val include: String = "",
        val includes: Boolean = true,
        val yes: String,
        val done: String? = null,
    )

    companion object {
        const val GONE = "It no longer waits for your review."
        const val START = "Ask the assistant for a review"
        const val START_NOTE = "The assistant only prepares drafts. Nothing is published without you."
        const val READING = "The assistant is reading the changes…"
        const val LAY = "Lay the remarks out by line"
        const val LAY_TEXT = "Lay your remarks out as comments on the lines of the code."
        const val AGAIN = "Review again"

        /** What the owner wrote about a line, as a question for the assistant: the line is quoted above the words. */
        fun question(file: String, line: Int, code: String, text: String, side: String = "new") = LineAsk.quote(file, line, side, code, text)
    }
}

/** Null when the review request is not there any more. */
fun reviewPage(s: Snapshot, id: String, changes: Changes?, now: Instant): ReviewPage? {
    val r = s.reviewRequests.firstOrNull { it.id == id } ?: return null
    val pr = Names.pullRequest(r.repo, r.number, r.host)
    val there = Names.codeHost(r.host)
    val files = (changes as? Changes.Files)?.files
    val boxes = r.drafts.map { d ->
        // a comment on a line that is in the changes stands under it
        val onLine = d.file.isNotEmpty() && files.orEmpty().any { f -> f.name == d.file && f.lines.any { it.new == d.line } }
        onLine to ReviewPage.DraftBox(d.id, d.file, d.line, d.side.ifEmpty { "new" }, if (d.mine) "Your comment" else "Drafted by the assistant", d.text, open = !r.judged)
    }
    return ReviewPage(
        id = id,
        name = (listOf(pr, "by " + s.person(r.author), Names.branches(r.base, r.head)) + if (r.tickets.isEmpty()) emptyList() else listOf(r.tickets.joinToString(", "))).joinToString(" · "),
        title = r.title,
        explanation = r.explanation,
        notesWent = notesWent(r.knowledgeNotes),
        hostLink = HostLink.of(r.link, there),
        description = if (s.isOwn) r.description else "",
        verdict = if (r.judged) (if (r.verdict == "approve") "You approved this pull request " else "You asked for changes ") + Words.ago(r.verdictTime, now) + "." else null,
        asks = if (r.judged || !s.isOwn) {
            null
        } else {
            ReviewPage.Asks(s.person(r.author) + " asks for your review", "asked " + Words.ago(r.time, now) + ". Select a line to comment on it; nothing is posted until you send the review.")
        },
        assistant = if (r.judged) ReviewPage.Assistant.Fresh else assistant(r),
        scope = "review:$id",
        whole = boxes.filter { !it.first }.map { it.second },
        drafts = boxes.filter { it.first }.map { it.second },
        files = files.orEmpty(),
        noCode = when {
            changes == Changes.Failed -> "The changes could not be loaded."
            files?.isEmpty() == true -> "Nothing to show yet."
            else -> null
        },
        writing = if (r.judged) null else ReviewPage.Writing(),
        verdicts = if (r.judged || files == null) emptyList() else verdicts(r, pr, there, own = s.isOwn),
        testing = Testing.of(r.id, r.number, "", r.testing, r.tested, now),
    )
}

private fun assistant(r: ReviewRequest): ReviewPage.Assistant = when (r.status) {
    "new" -> ReviewPage.Assistant.Fresh
    "working" -> ReviewPage.Assistant.Reading
    else -> {
        val ready = r.status == "ready" && !r.stale
        ReviewPage.Assistant.Read(
            warnings = listOfNotNull(
                ReviewPage.Again("The assistant did not finish its review.", "Try again").takeIf { r.status == "error" },
                ReviewPage.Again("New commits arrived since the assistant read this. Its comments for the earlier commit are held back.", "Review the new commits").takeIf { r.stale },
            ),
            lay = ready && r.drafts.all { it.mine },
            again = ready,
        )
    }
}

private fun verdicts(r: ReviewRequest, pr: String, there: String, own: Boolean): List<ReviewPage.Verdict> {
    val n = r.drafts.size
    val done = if (own) "Your review is posted" else null
    val include = when (n) {
        0 -> ""
        1 -> "Include the comment on the code"
        else -> "Include the $n comments on the code"
    }
    val posted = "Your review of $pr will be posted on $there under your name."
    val comment = ReviewPage.Verdict(
        "comment", if (n == 1) "Post the comment only" else "Post the $n comments only", title = "Post your comments?",
        line = "Your comments on $pr will be posted on $there under your name. You neither approve nor request changes yet.",
        include = include, yes = "Post the comments", done = done,
    )
    return listOfNotNull(
        comment.takeIf { n > 0 },
        ReviewPage.Verdict("changes", "Request changes", title = "Request changes?", line = posted, note = r.summaryForAuthor, include = include, yes = "Request changes", done = done),
        ReviewPage.Verdict("approve", "Approve", primary = true, title = "Approve this pull request?", line = posted, include = include, includes = false, yes = "Approve", done = done),
    )
}

/**
 * What the assistant is busy with, what waits for it and what it has used: beside its chat on the Assistant page.
 *
 * @property usedToday "184k tokens used today"; empty when the agent reports nothing.
 */
data class AssistantPage(
    val working: List<Row> = emptyList(),
    val queue: List<Row> = emptyList(),
    val usedToday: String = "",
    val limits: List<Limit> = emptyList(),
    val noLimits: Boolean = false,
    val done: List<Row> = emptyList(),
    /** What the assistant does on request by rules of its own. */
    val skills: List<SkillRow> = emptyList(),
) {
    /**
     * @property note what follows in grey: for how long, or when.
     * @property action what its button sends, when it has one.
     */
    data class Row(val id: String, val task: String = "", val text: String, val note: String = "", val action: Action? = null)

    data class Limit(val name: String, val used: Int, val full: Boolean, val resets: String)
}

private val queueTimes = mapOf("now" to "Now", "background" to "In the background", "overnight" to "Overnight")
private val lastDay = Duration.ofDays(1)

fun assistantPage(s: Snapshot, now: Instant): AssistantPage {
    val used = s.usage.today > 0 || s.usage.limits.isNotEmpty()
    return AssistantPage(
        working = s.agents.mapIndexed { i, g ->
            AssistantPage.Row("$i:" + g.id, g.task, (if (g.about.isEmpty()) "" else g.about + " · ") + g.text, Words.span(g.since, now), Action("assistant.stop", id = g.id))
        },
        queue = s.queue.mapIndexed { i, q ->
            AssistantPage.Row("$i:" + q.task, q.task, q.text, queueTimes[q.whenever] ?: q.whenever, Action("queue.remove", task = q.task, text = q.text))
        },
        usedToday = if (used) Words.tokens(s.usage.today) + " tokens used today" else "",
        limits = if (!used) {
            emptyList()
        } else {
            s.usage.limits.map { AssistantPage.Limit(it.name, it.used, full = it.used >= 85, resets = if (it.resets.isEmpty()) "" else "starts again " + Words.ago(it.resets, now)) }
        },
        noLimits = used && s.usage.limits.isEmpty(),
        done = s.activity.mapIndexedNotNull { i, x ->
            val at = Words.instant(x.time) ?: return@mapIndexedNotNull null
            if (Duration.between(at, now) >= lastDay) return@mapIndexedNotNull null
            AssistantPage.Row("$i", x.task, x.text, Words.ago(x.time, now) + if (x.kind == "sandbox") " · sandbox test" else "")
        },
        skills = s.setup.skills.filter { it.needs == "work" || it.needs == "text" || it.id == "meeting" }.map { SkillRow(it) },
    )
}
