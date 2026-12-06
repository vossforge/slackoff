// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package com.vossforge.slackoff.model

/** One pull request of a task, as the server lists it: from any code host and repository. */
data class TaskPull(
    val id: String,
    val repo: String = "",
    val number: Int = 0,
    val title: String = "",
    /** open, draft, merged or closed. */
    val state: String = "",
    /** "approved", "changes asked", "review needed", or empty. */
    val review: String = "",
    val link: String = "",
    val host: String = "",
    /** Why a closed one was closed, when the app closed it. */
    val reason: String = "",
)

/**
 * The pull requests of a task, on its page and on its card: "2 pull requests · 2 repos",
 * grouped by repository when there are several.
 *
 * @property off one quiet line when the task and its pull requests disagree; empty otherwise.
 */
data class TaskPullList(val count: String, val off: String = "", val groups: List<Group>) {
    /** [repo] is empty when every pull request is in one repository: then each row names it. */
    data class Group(val repo: String, val rows: List<Row>)

    /** [to] opens the changes in the app when the pull request is there; [out] opens it on its code host. */
    data class Row(val title: String, val facts: String, val to: Place? = null, val out: String = "")
}

/** A task's pull requests, or null when it has none. */
fun taskPulls(s: Snapshot, key: String): TaskPullList? {
    val v = s.derived.tasks[key] ?: return null
    if (v.pulls.isEmpty()) return null
    val several = v.repos > 1
    fun row(p: TaskPull) = TaskPullList.Row(
        p.title,
        listOf(if (several) "" else p.repo, p.state, p.review, if (p.reason.isEmpty()) "" else "Closed: " + p.reason).filter { it.isNotEmpty() }.joinToString(" · "),
        to = if (s.pullRequests.any { it.id == p.id }) Place.Changes(p.id) else null,
        out = codeHostLink(p.link),
    )
    val n = v.pulls.size
    return TaskPullList(
        count = (if (n == 1) "1 pull request" else "$n pull requests") + if (several) " · ${v.repos} repos" else "",
        off = v.pullsOff,
        groups = if (several) {
            v.pulls.map { it.repo }.distinct().map { r -> TaskPullList.Group(r, v.pulls.filter { it.repo == r }.map(::row)) }
        } else {
            listOf(TaskPullList.Group("", v.pulls.map(::row)))
        },
    )
}

/**
 * A tracker key on a pull request: [to] the task in the app when there is one, [tracker] to open it in the tracker.
 */
data class KeyLink(val key: String, val to: Place? = null, val tracker: String = "")

/** The key's link; [known] when the server matched it to a task. */
fun keyLink(s: Snapshot, key: String, known: Boolean = false): KeyLink? {
    if (key.isEmpty()) return null
    val t = s.tasks.firstOrNull { it.key == key }
    return KeyLink(key, if (t != null || known) Place.Task(key) else null, codeHostLink(t?.link.orEmpty()))
}
