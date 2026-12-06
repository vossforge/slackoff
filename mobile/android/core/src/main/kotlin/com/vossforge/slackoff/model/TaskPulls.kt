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
 * The pull requests of a task, one short line each: on its page, "2 pull requests" over them (or "1 more pull request"
 * when the Code section shows the rest); on its board card only those that wait on the owner, with no count.
 *
 * @property off one quiet line when the task and its pull requests disagree; empty otherwise.
 */
data class TaskPullList(val count: String, val off: String = "", val rows: List<Row>) {
    /**
     * [repo] before the number when the task has several repositories, cut short with "…" when long; [name] the
     * number, or "local branch"; [state] short ("open", "approved", "merged", "Closed: why"), or on a board card
     * what is wanted ([wrong] when something is wrong); [about] its title, cut short last; [extra] what is to push
     * and the other tickets it is for. [to] opens the changes in the app when the pull request is there, [out] it
     * on its code host.
     */
    data class Row(
        val repo: String = "",
        val name: String,
        val state: String,
        val about: String = "",
        val extra: List<String> = emptyList(),
        val to: Place? = null,
        val out: String = "",
        val merge: Offer? = null,
        val wrong: Boolean = false,
    )
}

/** A task's pull requests on its page, but those in [skip] (the Code section shows them); null when none is left. */
fun taskPulls(s: Snapshot, key: String, skip: Set<String> = emptySet()): TaskPullList? {
    val v = s.derived.tasks[key] ?: return null
    val pulls = v.pulls.filter { it.id !in skip }
    if (pulls.isEmpty()) return if (v.pullsOff.isEmpty()) null else TaskPullList("", v.pullsOff, emptyList())
    val several = v.repos > 1
    fun row(p: TaskPull): TaskPullList.Row {
        val pr = s.pullRequests.firstOrNull { it.id == p.id }
        return TaskPullList.Row(
            repo = if (several) p.repo else "",
            name = if (p.number > 0) Names.pullNumber(p.number, p.host) else if (several) "" else "local branch",
            state = if (p.reason.isNotEmpty()) "Closed: " + p.reason else if (p.state == "open" && p.review.isNotEmpty()) p.review else p.state,
            about = p.title,
            extra = listOf(toPushLine(pr?.toPush ?: 0), alsoLine(p.also)).filter { it.isNotEmpty() },
            to = if (pr != null) Place.Changes(p.id) else null,
            out = codeHostLink(p.link),
            merge = pr?.let { s.mergeOffer(it) },
        )
    }
    val n = pulls.size
    val count = if (pulls.size < v.pulls.size) Words.plural(n, "1 more pull request", "$n more pull requests") else Words.plural(n, "1 pull request", "$n pull requests")
    return TaskPullList(
        count = count + if (several || pulls[0].repo.isEmpty()) "" else " in " + pulls[0].repo,
        off = v.pullsOff,
        rows = pulls.map(::row),
    )
}

/**
 * On a task's board card: only its pull requests that wait on the owner (to merge, to answer, something wrong),
 * each as its number and what is wanted; null when none does, so a calm card says nothing more.
 */
fun boardPulls(s: Snapshot, key: String): TaskPullList? {
    val v = s.derived.tasks[key] ?: return null
    val rows = v.pulls.mapNotNull { p ->
        val d = s.derived.prs[p.id] ?: return@mapNotNull null
        if (!d.mergeable && d.turn != "mine" && d.turn != "problem") return@mapNotNull null
        TaskPullList.Row(
            repo = if (p.number == 0 && v.repos > 1) p.repo else "",
            name = if (p.number > 0) Names.pullNumber(p.number, p.host) else if (v.repos > 1) "" else "local branch",
            state = if (d.mergeable) "ready to merge" else d.text.ifEmpty { p.state },
            to = if (s.pullRequests.any { it.id == p.id }) Place.Changes(p.id) else null,
            wrong = d.turn == "problem",
        )
    }
    if (rows.isEmpty() && v.pullsOff.isEmpty()) return null
    return TaskPullList("", v.pullsOff, rows)
}

/**
 * A tracker key on a pull request: a tap opens it in the [tracker] when it has an address there, else [to] the task in the app.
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
