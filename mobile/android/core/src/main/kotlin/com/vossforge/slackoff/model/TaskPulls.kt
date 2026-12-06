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
    /** The other tickets it is for, besides this task's. */
    val also: List<String> = emptyList(),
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
    data class Row(val title: String, val facts: String, val to: Place? = null, val out: String = "", val merge: Offer? = null)
}

/** A task's pull requests, or null when it has none. */
fun taskPulls(s: Snapshot, key: String): TaskPullList? {
    val v = s.derived.tasks[key] ?: return null
    if (v.pulls.isEmpty()) return null
    val several = v.repos > 1
    fun row(p: TaskPull) = TaskPullList.Row(
        p.title,
        listOf(if (several) "" else p.repo, p.state, p.review, toPushLine(s.pullRequests.firstOrNull { it.id == p.id }?.toPush ?: 0), alsoLine(p.also), if (p.reason.isEmpty()) "" else "Closed: " + p.reason).filter { it.isNotEmpty() }.joinToString(" · "),
        to = if (s.pullRequests.any { it.id == p.id }) Place.Changes(p.id) else null,
        out = codeHostLink(p.link),
        merge = s.pullRequests.firstOrNull { it.id == p.id }?.let { s.mergeOffer(it) },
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
    return KeyLink(key, if (t != null || known) Place.Task(key) else null, codeHostLink(t?.link?.takeIf { it.isNotEmpty() } ?: s.ticketLinks[key].orEmpty()))
}

/**
 * One quiet line atop a pull request: the ticket it is for ([key] to its task, and to the tracker), the task's
 * [title], and "also" any other ticket.
 */
data class TicketLine(val key: KeyLink, val title: String = "", val also: List<KeyLink> = emptyList())

/** The ticket a pull request is for, or the task that holds it; null for neither. */
fun ticketLine(s: Snapshot, id: String, task: String): TicketLine? {
    val keys = s.ticketsOf(id)
    val k = keys.firstOrNull() ?: task.takeIf { it.isNotEmpty() } ?: return null
    return TicketLine(
        keyLink(s, k, known = k == task) ?: KeyLink(k),
        s.tasks.firstOrNull { it.key == k }?.title.orEmpty(),
        keys.filter { it != k }.mapNotNull { keyLink(s, it) },
    )
}

/**
 * One ticket of the tracker as a card over its pull requests: its key (to the task, when there is one),
 * the task's title, and "2 pull requests".
 */
data class TicketHead(val key: KeyLink, val title: String, val count: String)

/** The tickets a pull request is for, the main one first, as the server read them. */
fun Snapshot.ticketsOf(id: String): List<String> = derived.prs[id]?.tickets.orEmpty()

/**
 * Things about pull requests gathered under the first ticket each is for, in the order the first of each
 * ticket comes; those for no ticket after them, each on its own with an empty key. One for two tickets is
 * under the first and says "also" the other.
 */
fun <T> byTicket(s: Snapshot, items: List<T>, idOf: (T) -> String): List<Pair<String, List<T>>> {
    val groups = LinkedHashMap<String, MutableList<T>>()
    val loose = mutableListOf<Pair<String, List<T>>>()
    for (it in items) {
        val k = s.ticketsOf(idOf(it)).firstOrNull()
        if (k == null) loose += "" to listOf(it) else groups.getOrPut(k) { mutableListOf() } += it
    }
    return groups.map { (k, v) -> k to v.toList() } + loose
}

fun ticketHead(s: Snapshot, key: String, count: Int) = TicketHead(
    keyLink(s, key) ?: KeyLink(key), s.tasks.firstOrNull { it.key == key }?.title.orEmpty(), Words.plural(count, "1 pull request", "$count pull requests"),
)

/** "also KITE-14", quietly; empty when there is no other ticket. */
fun alsoLine(others: List<String>) = if (others.isEmpty()) "" else "also " + others.joinToString(", ")

/** What else a pull request shown under [ticket] is for. */
fun Snapshot.alsoFor(id: String, ticket: String) = alsoLine(ticketsOf(id).filter { it != ticket })
