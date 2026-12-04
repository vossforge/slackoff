// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A task's page and the list of all tasks, as words. The same sentences as
// in the browser client, in the order a narrow screen shows them.

package com.vossforge.slackoff.model

import java.time.Instant
import java.time.ZoneId

/** The list of tasks, project by project. */
data class TasksPage(val sections: List<TasksSection> = emptyList())

data class TasksSection(val title: String, val rows: List<TaskRow>)

/** `text` is what stands after the turn's word. */
data class TaskRow(val key: String, val title: String, val turn: Turn, val text: String)

fun tasksPage(s: Snapshot, now: Instant): TasksPage {
    if (!s.can("tasks")) return TasksPage()
    val open = s.tasks.filter { !it.closed }

    fun rows(tasks: List<WorkTask>) = tasks.map { t ->
        val view = s.derived.tasks[t.key] ?: TurnView()
        TaskRow(t.key, t.title, Turn.of(view.turn), Turn.line(view, now))
    }.sortedBy { Turn.order.indexOf(it.turn.kind) } // tasks of one state keep their order

    val loose = open.filter { t -> s.projects.none { it.id == t.project } }
    return TasksPage(
        (s.projects.map { p -> TasksSection(p.name, rows(open.filter { it.project == p.id })) } + TasksSection("Project", rows(loose))).filter { it.rows.isNotEmpty() },
    )
}

/**
 * @property crumb "Checkout rewrite, take 3 › LAN-232"
 * @property lines what there is to do, each in a sentence; or the one line about whose turn it is.
 * @property closedNote said in place of everything else about a task that was closed before it began.
 * @property button the one thing the page expects the owner to do, with [buttonNote] beside it.
 * @property stageSince "4 Dec": when the stage reached was reached, if that is known.
 * @property code null for a task that was not started: it has no code to speak of.
 * @property doing what the assistant does right now; [did] is the last things it did, newest first.
 */
data class TaskPage(
    val key: String,
    val crumb: String,
    val title: String,
    val turn: Turn = Turn.of("idle"),
    val lines: List<String> = emptyList(),
    val problem: String? = null,
    val closedNote: String? = null,
    val button: CardButton? = null,
    val buttonNote: String = "",
    val stages: List<String> = emptyList(),
    val stage: Int = 0,
    val stageSince: String = "",
    val draftsNote: String? = null,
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
)

/** A pull request of the task. `badge` is "Draft", "In review", "Local"; empty when the state says nothing. */
data class CodeRow(val id: String, val title: String, val badge: String, val name: String, val turn: Turn, val text: String, val reviewers: String)

/** Null when the task is not there any more. */
fun taskPage(s: Snapshot, key: String, now: Instant, zone: ZoneId = ZoneId.systemDefault()): TaskPage? {
    val t = s.tasks.firstOrNull { it.key == key } ?: return null
    val view = s.derived.tasks[key] ?: TurnView()
    val project = s.projects.firstOrNull { it.id == t.project }?.name ?: "Project"
    val page = TaskPage(
        key = key,
        crumb = "$project › $key" + if (t.parentTitle.isEmpty() || t.parentTitle == project) "" else " · " + t.parentTitle,
        title = t.title,
        ticketTitle = if (t.link.isEmpty()) "The task" else "Ticket", // written in the app: there is no tracker to open
        summary = t.summary,
    )
    fun send(label: String, type: String) = CardButton(label, primary = true, does = Deed.Send(Action(type, task = key)))

    if (!t.started) {
        val waiting = page.copy(turn = Turn.of("not_started"))
        return if (t.closed) {
            waiting.copy(closedNote = "You closed this task before it was started.")
        } else {
            waiting.copy(button = send("Start with a plan", "task.start"), buttonNote = "The assistant begins with a plan. You see the plan before any code is written.")
        }
    }

    val asks = t.stage == 0 && !view.running
    val stage = t.stage.coerceIn(0, maxOf(s.stages.size - 1, 0))
    val pulls = s.pullRequests.filter { it.task == key }
    val blockers = t.openItems.filter { it.kind == "blocker" }
    return page.copy(
        turn = Turn.of(view.turn),
        lines = view.actions.ifEmpty { listOf(view.text + if (view.since.isEmpty()) "" else " · " + Words.span(view.since, now)) },
        problem = view.problem.takeIf { it.isNotEmpty() && it != view.text && it !in view.actions },
        button = when {
            !asks -> null
            t.plan.isEmpty() -> send("Ask for the plan again", "task.start") // a first try that got no plan: asking again is one button
            else -> send("Build this plan", "task.build") // the owner's yes to the plan: no code is written before it
        },
        buttonNote = if (asks && t.plan.isNotEmpty()) "No code is written before you agree." else "",
        stages = s.stages,
        stage = stage,
        stageSince = t.stageDates.getOrNull(stage)?.let { Words.day(it, zone) }.orEmpty(),
        draftsNote = "Still at “Assistant works” because some pull requests are drafts on the code host."
            .takeIf { t.stage == 1 && pulls.any { it.state == "draft" && it.number > 0 } },
        code = pulls.map { p ->
            val v = s.derived.prs[p.id] ?: TurnView()
            CodeRow(p.id, p.title, if (p.number == 0) "Local" else Names.states[p.state].orEmpty(), Names.pullRequest(p), Turn.of(v.turn), Turn.line(v, now), s.reviewers(p))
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
    )
}
