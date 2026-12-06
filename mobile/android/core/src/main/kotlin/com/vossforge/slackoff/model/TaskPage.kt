// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A task's page as words. The same sentences as in the browser client, in
// the order a narrow screen shows them.

package com.vossforge.slackoff.model

import java.time.Instant
import java.time.ZoneId

/**
 * @property crumb "Checkout rewrite, take 3 › LAN-232"; its key opens the ticket in the [tracker], when there is one.
 * @property lines what there is to do, each in a sentence; or the one line about whose turn it is.
 * @property closedNote said in place of everything else about a task that was closed before it began.
 * @property button the one thing the page expects the owner to do, with [buttonNote] beside it.
 * @property chat the way into the conversation about the task, once the task was started.
 * @property stageSince "4 Dec": when the stage reached was reached, if that is known.
 * @property publishes approved branches the owner publishes with a command of their own.
 * @property code null for a task that was not started: it has no code to speak of.
 * @property doing what the assistant does right now; [did] is the last things it did, newest first.
 * @property button its model and effort can be chosen beside it: it starts the assistant.
 * @property night "Plan overnight", or [nightNote] once it is queued for the night.
 * @property ticket the whole ticket, as far as it was read.
 * @property close closing the task, with what would be lost said first; null when the server offers no closing.
 * @property planEdit the plan in the owner's own hands, while it waits for the yes.
 * @property writeDocument a document about the task, asked of the assistant; [writing] while one is written.
 */
data class TaskPage(
    val key: String,
    val crumb: String,
    val title: String,
    val tracker: String = "",
    val turn: Turn = Turn.of("idle"),
    val lines: List<String> = emptyList(),
    val problem: String? = null,
    val closedNote: String? = null,
    val button: CardButton? = null,
    val buttonNote: String = "",
    val chat: Lead? = null,
    val stages: List<String> = emptyList(),
    val stage: Int = 0,
    val stageSince: String = "",
    val draftsNote: String? = null,
    val publishes: List<Publish> = emptyList(),
    val ticketTitle: String = "Ticket",
    val summary: String = "",
    val code: List<CodeRow>? = null,
    val everythingMerged: Boolean = false,
    val openItems: List<String> = emptyList(),
    val blocked: Boolean = false,
    val plan: String = "",
    val planOpen: Boolean = false,
    val decisions: List<String> = emptyList(),
    val doing: String? = null,
    val did: List<String> = emptyList(),
    val tests: String? = null,
    val testsFailed: Boolean = false,
    val notes: List<String> = emptyList(),
    val night: CardButton? = null,
    val nightNote: String = "",
    val ticket: TicketCard = TicketCard(),
    val close: CardButton? = null,
    val planEdit: PlanEdit? = null,
    val documents: List<DocumentRow> = emptyList(),
    val writeDocument: DocumentAsk? = null,
    val writing: String? = null,
    /** The task's pull requests, from every repository; null for none. */
    val pulls: TaskPullList? = null,
    /** "With your notes: …": the owner's notes that went with the assistant's last request; empty for none. */
    val notesWent: String = "",
)

/**
 * The ticket as the tracker has it.
 *
 * @property reading the ticket is being read: "Reading the ticket…" stands in its place.
 * @property failed it could not be read: the [summary], then "Could not read the ticket · Try again".
 * @property summary said when there is no ticket to read; the key over the page opens it in the tracker.
 * @property short the ticket in a few lines; with it, the tabs "Short version" and "Original text".
 * @property byline "Reported by Mira Okafor · 28 Nov", or "Written by you · 28 Nov".
 */
data class TicketCard(
    val title: String = "Ticket",
    val reading: Boolean = false,
    val failed: Boolean = false,
    val summary: String = "",
    val short: Ticket.Short? = null,
    val description: String = "",
    val byline: String = "",
    val comments: List<CommentRow> = emptyList(),
) {
    val commentsTitle get() = "Comments (${comments.size})"

    companion object {
        const val READING = "Reading the ticket…"
        const val FAILED = "Could not read the ticket"
        const val AGAIN = "Try again"
        const val SHORT = "Short version"
        const val ORIGINAL = "Original text"
        const val NEEDED = "Must be true when done:"
        const val REPLY = "Reply"
        const val POST = "Post in the tracker"
    }
}

/** A comment in the tracker; the owner can answer it under their own name, after one confirmation. */
data class CommentRow(val who: String, val day: String, val text: String, val task: String) {
    val placeholder get() = "Your comment on $task"

    fun confirm(text: String) = Confirm("Post this comment?", listOf("It will be posted on $task in the tracker, under your name."), quote = text, yes = "Post my comment")

    fun action(text: String) = Action("ticket.comment", task = task, text = text)
}

/** The plan in the owner's hands: what is saved is what gets built. */
data class PlanEdit(val task: String, val plan: String) {
    /** Null for nothing, or for the plan as it was. */
    fun action(text: String): Action? = text.trim().takeIf { it.isNotEmpty() && it != plan.trim() }?.let { Action("task.plan", task = task, text = it) }

    companion object {
        const val EDIT = "Edit the plan"
        const val NOTE = "Or tell the assistant in the chat what to change."
        const val SAVE = "Save the plan"
        const val CANCEL = "Cancel"
        const val DONE = "The plan is changed"
    }
}

/**
 * A document about the task: "Drive · ", then the label, which opens it, then " · 29 Nov".
 *
 * @property to a page of the app; null for a link that opens outside it.
 */
data class DocumentRow(val kind: String, val label: String, val link: String, val to: Place?, val rest: String)

/** A pull request of the task; its changes open by its `id`. `badge` is "Draft", "In review", "Local"; empty when the state says nothing. */
data class CodeRow(val id: String, val title: String, val badge: String, val name: String, val turn: Turn, val text: String, val reviewers: String)

/**
 * Null when the task is not there any more.
 *
 * @param read what `api/task` said about the task: its ticket; null until it was read.
 * @param unread `api/task` could not be read, and nothing was read before.
 */
fun taskPage(s: Snapshot, key: String, now: Instant, zone: ZoneId = ZoneId.systemDefault(), read: Conversation? = null, unread: Boolean = false): TaskPage? {
    val t = s.tasks.firstOrNull { it.key == key } ?: return null
    val view = s.derived.tasks[key] ?: TurnView()
    val project = s.projects.firstOrNull { it.id == t.project }?.name ?: "Project"
    val page = TaskPage(
        key = key,
        crumb = "$project › $key" + (if (t.parentTitle.isEmpty() || t.parentTitle == project) "" else " · " + t.parentTitle) +
            listOf(t.trackerState, t.assignee.let { if (it.isEmpty()) "" else s.person(it) }).filter { it.isNotEmpty() }.joinToString("") { " · $it" },
        pulls = taskPulls(s, key),
        notesWent = notesWent(t.knowledgeNotes),
        title = t.title,
        tracker = codeHostLink(t.link),
        ticketTitle = if (t.link.isEmpty()) "The task" else "Ticket", // written in the app: there is no tracker to open
        summary = t.summary,
        ticket = ticketCard(s, t, read, unread, zone),
        close = t.closing?.let { c ->
            CardButton(
                "Close the task", does = Deed.Send(Action("task.close", task = key, mode = if (c.safe) null else "lose")),
                confirm = Confirm(
                    "Close $key?", listOf(c.text.takeIf { c.safe }, "The task leaves your lists; what was said in its chat stays.").filterNotNull(),
                    warning = if (c.safe) "" else c.text, yes = if (c.safe) "Close the task" else "Close it and lose that work",
                ),
                done = "The task is closed",
            )
        },
    )
    fun send(label: String, type: String) = CardButton(label, primary = true, does = Deed.Send(Action(type, task = key)))

    if (!t.started) {
        val waiting = page.copy(turn = Turn.of("not_started"))
        return if (t.closed) {
            waiting.copy(closedNote = "You closed this task before it was started.")
        } else {
            val queued = s.queue.any { it.task == key && it.whenever == "overnight" }
            waiting.copy(
                problem = ReposNote.of(s, "Tasks"),
                button = send("Start with a plan", "task.start"), buttonNote = "The assistant begins with a plan. You see the plan before any code is written.",
                night = if (queued) null else CardButton("Plan overnight", does = Deed.Send(Action("task.night", task = key))),
                nightNote = if (queued) "Queued for the night" else "",
            )
        }
    }

    val asks = t.stage == 0 && !view.running
    val writing = s.projects.firstOrNull { it.id == t.project }?.notes?.firstOrNull { it.writing && it.task == key } // a document asked for from this page
    val stage = t.stage.coerceIn(0, maxOf(s.stages.size - 1, 0))
    val pulls = s.pullRequests.filter { it.task == key }
    val blockers = t.openItems.filter { it.kind == "blocker" }
    return page.copy(
        pulls = taskPulls(s, key, skip = pulls.map { it.id }.toSet()), // the Code section shows these: only the others are listed over it
        turn = Turn.of(view.turn),
        lines = view.actions.ifEmpty { listOf(view.text + if (view.since.isEmpty()) "" else " · " + Words.span(view.since, now)) },
        problem = view.problem.takeIf { it.isNotEmpty() && it != view.text && it !in view.actions },
        button = when {
            !asks -> null
            t.plan.isEmpty() -> send("Ask for the plan again", "task.start") // a first try that got no plan: asking again is one button
            else -> send("Build this plan", "task.build") // the owner's yes to the plan: no code is written before it
        },
        buttonNote = if (asks && t.plan.isNotEmpty()) "No code is written before you agree." else "",
        chat = Lead("Open the chat", Place.Chat(key)),
        stages = s.stages,
        stage = stage,
        stageSince = t.stageDates.getOrNull(stage)?.let { Words.day(it, zone) }.orEmpty(),
        draftsNote = "Still at “Assistant works” because some pull requests are drafts on the code host."
            .takeIf { t.stage == 1 && pulls.any { it.state == "draft" && it.number > 0 } },
        publishes = pulls.mapNotNull(Publish::of),
        code = pulls.map { p ->
            val v = s.derived.prs[p.id] ?: TurnView()
            CodeRow(p.id, p.title, Names.badge(p), Names.pullRequest(p), Turn.of(v.turn), Turn.line(v, now), s.reviewers(p))
        },
        everythingMerged = pulls.isNotEmpty() && pulls.all { it.state == "merged" },
        openItems = blockers.map { "Blocker: " + it.text } + t.openItems.filter { it.kind != "blocker" }.map { "Question: " + it.text },
        blocked = blockers.isNotEmpty(),
        plan = t.plan,
        planOpen = t.stage == 0,
        decisions = t.decisions,
        doing = t.now?.takeIf { view.running }?.let { "Now: ${it.text} · ${Words.span(it.since, now)}" },
        did = t.steps.takeLast(6).reversed().map { step ->
            val state = if (step.state == "working" && !view.running) "unfinished" else step.state
            "${step.text} · $state · ${Words.ago(step.time, now)}"
        },
        tests = Names.tests[t.tests],
        testsFailed = t.tests == "failed",
        notes = t.notes,
        planEdit = if (asks && t.plan.isNotEmpty()) PlanEdit(key, t.plan) else null,
        documents = t.documents.map { d ->
            DocumentRow(Document.kindWord(d.kind), d.name, d.link, placeOf(d.link), if (d.date.isEmpty()) "" else " · " + Words.day(d.date, zone))
        },
        // with the test data and one's own alike; not while one is written
        writeDocument = if (writing != null) null else DocumentAsk(t.project, key),
        writing = writing?.let { "The assistant is writing “${it.title}”…" },
    )
}

/** Its title when the night is chosen instead of now. */
const val NIGHT_TITLE = "The plan is written in the quiet hours, while Overnight work is on"

private fun ticketCard(s: Snapshot, t: WorkTask, read: Conversation?, unread: Boolean, zone: ZoneId): TicketCard {
    val title = if (t.link.isEmpty()) "The task" else "Ticket" // written in the app: there is no tracker to open
    if (read == null && unread) return TicketCard(title = title, failed = true, summary = t.summary)
    if (read == null) return TicketCard(title = "Ticket", reading = true)
    val ticket = read.ticket ?: return TicketCard(title = title, summary = t.summary)
    return TicketCard(
        title = title,
        short = ticket.short,
        description = ticket.description,
        byline = if (t.link.isEmpty()) "Written by you · " + Words.day(ticket.created, zone) else "Reported by " + s.person(ticket.reporter) + " · " + Words.day(ticket.created, zone),
        comments = ticket.comments.map { CommentRow(s.person(it.who), Words.day(it.time, zone), it.text, t.key) },
    )
}
