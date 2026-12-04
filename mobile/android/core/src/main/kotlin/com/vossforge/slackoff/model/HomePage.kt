// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home, "Waiting for you", as words: which cards there are, in which order,
// and what each one says. The server decides what waits; this only puts it
// into the same words and the same order as the browser client. Nothing here
// draws, so every word can be checked by a test.

package com.vossforge.slackoff.model

import java.time.Instant

data class HomePage(
    /** Every block named in one line; empty when nothing waits. */
    val summary: String = "",
    /** What is said instead of the cards when nothing waits. */
    val nothing: String? = null,
    /** How fresh the look into the chat is, and whether the last look failed. */
    val looked: String = "",
    val lookFailed: Boolean = false,
    /** The line about the assistant; null while it has nothing to say. */
    val live: String? = null,
    val sections: List<HomeSection> = emptyList(),
)

data class HomeSection(val title: String, val cards: List<HomeCard>)

/** One thing that waits: what it is in words first, then the thing itself. `wrong` is the only place a card turns red. */
data class HomeCard(
    val id: String,
    val source: CardSource,
    val what: String,
    val facts: List<String> = emptyList(),
    val wrong: Boolean = false,
    val pieces: List<CardPiece> = emptyList(),
    val buttons: List<CardButton> = emptyList(),
    val leads: Lead? = null,
)

/** Where a card came from. */
sealed interface CardSource {
    val label: String

    data object Assistant : CardSource {
        override val label = "From the assistant"
    }

    /** `host` is the host's name as the server gives it, or empty. */
    data class CodeHost(val host: String) : CardSource {
        override val label get() = if (host.isEmpty()) "From the code host" else "From $host"
    }

    data object Chat : CardSource {
        override val label = "From the chat"
    }
}

sealed interface CardPiece {
    data class Title(val text: String) : CardPiece
    data class Text(val text: String) : CardPiece
    data class Muted(val text: String) : CardPiece
    data class Warning(val text: String) : CardPiece
    data class Quote(val text: String) : CardPiece

    /** One line of what somebody said: the name, then their words. */
    data class Said(val who: String, val text: String) : CardPiece

    /** A line that opens to say more. */
    data class More(val summary: String, val detail: String) : CardPiece
}

fun homePage(s: Snapshot, now: Instant): HomePage {
    val lists = s.derived.home
    val build = Builder(s, now)
    val live = s.derived.live
    // an idle assistant needs no line
    val liveLine = if (live.state == "working") "${live.text} · ${Words.span(live.since, now)}" + (if (live.count > 1) " · ${live.count} agents running" else "") else null
    val idle = "Nothing needs you right now. " + when (live.state) {
        "working" -> "The assistant is busy: ${live.text}."
        "paused" -> "The assistant is paused."
        else -> "The assistant is free."
    }

    if (s.isOwn) { // one's own data: one list of what waits, and nothing the app has not read
        val waiting = build.waiting()
        return HomePage(nothing = idle.takeIf { waiting.isEmpty() }, live = liveLine, sections = if (waiting.isEmpty()) emptyList() else listOf(HomeSection("", waiting)))
    }

    val assistant = lists.questions.mapNotNull(build::question) + lists.plans.mapNotNull(build::plan) +
        lists.approvals.mapNotNull(build::approval) + lists.messages.mapNotNull(build::message)

    // One card for a pull request, however many comments wait on it.
    val waiting = LinkedHashMap<String, MutableList<ReviewerThread>>()
    for (thread in lists.replies.mapNotNull { id -> s.reviewerThreads.firstOrNull { it.id == id } }) waiting.getOrPut(thread.pr) { mutableListOf() } += thread
    val mine = lists.problems.mapNotNull { build.problem(it, waiting.remove(it)) } +
        waiting.mapNotNull { (pr, threads) -> build.replies(pr, threads) } +
        lists.merges.mapNotNull(build::merge)

    val reviews = lists.reviews.mapNotNull(build::review)
    val colleagues = (lists.chat + lists.work).mapNotNull(build::chat)

    // The line under the heading names every block, so nothing hides behind "more".
    val summary = listOf(
        assistant.size to "from the assistant",
        mine.size to "on my pull requests",
        reviews.size to Words.plural(reviews.size, "review request", "review requests"),
        colleagues.size to Words.plural(colleagues.size, "message from colleagues", "messages from colleagues"),
    ).filter { it.first > 0 }.joinToString(" · ") { "${it.first} ${it.second}" }

    val chat = s.chat
    return HomePage(
        summary = summary,
        nothing = idle.takeIf { summary.isEmpty() },
        looked = when {
            chat.looking -> "Looking, about a minute…"
            chat.error.isNotEmpty() -> "The last look failed: " + chat.error
            chat.lookedAt.isEmpty() -> ""
            else -> "Last checked " + Words.ago(chat.lookedAt, now)
        },
        lookFailed = !chat.looking && chat.error.isNotEmpty(),
        live = liveLine,
        // By where it comes from: the assistant, the code host, the chat.
        sections = listOf(
            HomeSection("The assistant asks", assistant),
            HomeSection("My pull requests", mine),
            HomeSection("Your review is asked", reviews),
            HomeSection("Colleagues ask", colleagues),
        ).filter { it.cards.isNotEmpty() },
    )
}

private class Builder(val s: Snapshot, val now: Instant) {
    private val chatKinds = mapOf("answered_me" to " answered you", "wants_work" to " asks for work no task covers")
    private val numbered = Regex("""^\d+[.)]\s*""")

    fun person(id: String) = s.person(id)

    fun pullRequest(id: String) = s.pullRequests.firstOrNull { it.id == id }

    fun name(repo: String, number: Int, host: String) = Names.pullRequest(repo, number, host)

    fun name(p: PullRequest) = Names.pullRequest(p)

    /** The way into a task, for a card that belongs to one. */
    fun task(key: String, label: String = "Open the task") = if (key.isNotEmpty() && s.tasks.any { it.key == key }) Lead(label, Place.Task(key)) else null

    /** With one's own data: the tasks, the pull requests no task holds and the reviews that wait for the owner. */
    fun waiting(): List<HomeCard> {
        fun row(id: String, source: CardSource, title: String, text: String, turn: String, leads: Lead? = null) = HomeCard(
            id, source, if (turn == "problem") "Problem" else "Your turn", wrong = turn == "problem",
            pieces = listOf(CardPiece.Title(title), CardPiece.Muted(text)), leads = leads,
        )

        fun waits(view: TurnView?) = view?.turn == "mine" || view?.turn == "problem"
        val rows = mutableListOf<HomeCard>()
        if (s.can("tasks")) {
            rows += s.tasks.mapNotNull { t -> s.derived.tasks[t.key]?.takeIf(::waits)?.let { row("task:" + t.key, CardSource.Assistant, t.title, it.text, it.turn, task(t.key)) } }
        }
        if (s.can("pulls")) { // both come from the code host
            rows += s.pullRequests.filter { it.task.isEmpty() && it.state != "merged" }.mapNotNull { p ->
                s.derived.prs[p.id]?.takeIf(::waits)?.let { row("pr:" + p.id, CardSource.CodeHost(p.host), p.title, "${name(p)} · ${it.text}", it.turn) }
            }
            rows += s.reviewRequests.filter { !it.judged }.map {
                row("review:" + it.id, CardSource.CodeHost(it.host), it.title, "${name(it.repo, it.number, it.host)} · ${person(it.author)} asks for your review", "mine")
            }
        }
        return rows
    }

    fun question(id: String): HomeCard? {
        val q = s.questions.firstOrNull { it.id == id } ?: return null
        val old = Words.instant(q.asked)?.let { now.epochSecond - it.epochSecond > 86400 } ?: false

        fun answer(label: String, word: String) = CardButton(label, primary = q.recommendation == word, does = Deed.Send(Action("question.answer", id = q.id, answer = word)))
        return HomeCard(
            "question:" + q.id, CardSource.Assistant, "A question",
            facts = listOf(q.task) + if (old) listOf("open for " + Words.span(q.asked, now)) else emptyList(),
            pieces = listOf(CardPiece.Title(q.text)) +
                if (q.recommendation.isEmpty()) emptyList() else listOf(CardPiece.More("The assistant suggests: " + q.recommendation, q.reasoning)),
            buttons = listOf(answer("Yes", "yes"), answer("No", "no"), CardButton("Another answer", does = Deed.OwnAnswer(q.id))),
            leads = task(q.task),
        )
    }

    /** A plan the assistant wrote and builds only on the owner's yes. */
    fun plan(key: String): HomeCard? {
        val t = s.tasks.firstOrNull { it.key == key } ?: return null
        val steps = t.plan.split("\n").map { it.trim() }.filter { it.isNotEmpty() }
        val first = steps.firstOrNull()?.let { CardPiece.Muted((if (steps.size == 1) "" else "${steps.size} steps, first: ") + it.replace(numbered, "")) }
        // the yes is given on the task's page, where the whole plan is
        return HomeCard(
            "plan:$key", CardSource.Assistant, "A plan to approve", facts = listOf(key), pieces = listOfNotNull(CardPiece.Title(t.title), first),
            leads = task(key, "Read the plan"),
        )
    }

    fun approval(key: String): HomeCard? {
        val t = s.tasks.firstOrNull { it.key == key } ?: return null
        val checked = Names.tests[t.tests]?.let { if (t.tests == "failed") CardPiece.Warning(it) else CardPiece.Muted(it) }
        return HomeCard(
            "approval:$key", CardSource.Assistant, "Ready for your review", facts = listOf(key), pieces = listOfNotNull(CardPiece.Title(t.title), checked),
            leads = task(key),
        )
    }

    fun message(id: String): HomeCard? {
        val m = s.outgoingMessages.firstOrNull { it.id == id } ?: return null
        val chat = m.channel == "chat"
        return HomeCard(
            "message:" + m.id, if (chat) CardSource.Chat else CardSource.CodeHost(""), "A message for " + person(m.person),
            facts = listOf(if (chat) "to send in the chat" else "to send on the code host", m.task), pieces = listOf(CardPiece.Quote(m.text)),
            buttons = listOf(CardButton("Copy", does = Deed.Copy(m.text)), CardButton("I sent it", primary = true, does = Deed.Send(Action("message.sent", id = m.id)))),
            leads = task(m.task),
        )
    }

    /** A pull request that cannot go on as it is: failing checks or a conflict. */
    fun problem(id: String, threads: List<ReviewerThread>?): HomeCard? {
        val p = pullRequest(id) ?: return null
        val failed = p.checks.filter { it.state == "fail" }.map { it.name }
        return HomeCard(
            "problem:$id", CardSource.CodeHost(p.host), s.derived.prs[id]?.text ?: "",
            facts = listOf(p.task, name(p)).filter { it.isNotEmpty() }, wrong = true,
            pieces = listOfNotNull(
                CardPiece.Title(p.title),
                if (failed.isEmpty()) null else CardPiece.Muted("Failed: " + failed.joinToString(", ")),
                threads?.let { CardPiece.Muted(if (it.size == 1) "1 comment from a reviewer also waits for your reply." else "${it.size} comments from reviewers also wait for your reply.") },
            ),
            leads = task(p.task),
        )
    }

    fun replies(id: String, threads: List<ReviewerThread>): HomeCard? {
        val p = pullRequest(id) ?: return null
        val n = threads.size
        return HomeCard(
            "replies:$id", CardSource.CodeHost(p.host), "Needs your reply",
            facts = listOf(if (n == 1) "1 comment from a reviewer" else "$n comments from reviewers", if (n == 1) "a reply is drafted" else "replies are drafted"),
            pieces = listOf(CardPiece.Title(p.title)) + threads.take(2).map { CardPiece.Said(person(it.person), it.text) } +
                if (n > 2) listOf(CardPiece.Muted("and ${n - 2} more ${Words.plural(n - 2, "comment", "comments")}")) else emptyList(),
            leads = task(p.task),
        )
    }

    fun merge(id: String): HomeCard? {
        val p = pullRequest(id) ?: return null
        val reviewers = if (p.reviewers.isEmpty()) null else CardPiece.Muted(s.reviewers(p))
        return HomeCard(
            "merge:$id", CardSource.CodeHost(p.host), "Ready to merge",
            facts = listOf(p.task, name(p)).filter { it.isNotEmpty() }, pieces = listOfNotNull(CardPiece.Title(p.title), reviewers), leads = task(p.task),
        )
    }

    fun review(id: String): HomeCard? {
        val r = s.reviewRequests.firstOrNull { it.id == id } ?: return null
        return HomeCard(
            "review:$id", CardSource.CodeHost(r.host), person(r.author) + " asks for your review",
            facts = listOf(name(r.repo, r.number, r.host), Words.ago(r.time, now)).filter { it.isNotEmpty() },
            pieces = listOfNotNull(CardPiece.Title(r.title), r.explanation.takeIf { it.isNotEmpty() }?.let(CardPiece::Muted)),
        )
    }

    fun chat(id: String): HomeCard? {
        val c = s.chat.items.firstOrNull { it.id == id } ?: return null
        // the person's own words say what there is to answer; the summary stands in when they are not known
        return HomeCard(
            "chat:$id", CardSource.Chat, c.who + (chatKinds[c.kind] ?: " wrote to you"),
            facts = listOf(c.place, Words.ago(c.time, now)).filter { it.isNotEmpty() },
            pieces = listOfNotNull(
                if (c.quote.isEmpty()) CardPiece.Text(c.text) else CardPiece.Quote(c.quote),
                c.reply.takeIf { it.isNotEmpty() }?.let { CardPiece.Muted("You replied: $it") },
                c.reaction.takeIf { it.isNotEmpty() }?.let { CardPiece.Muted("You reacted $it") },
            ),
        )
    }
}
