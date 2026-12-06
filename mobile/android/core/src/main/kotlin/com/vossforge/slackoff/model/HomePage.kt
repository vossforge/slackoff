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
    /** Where the assistant works now: the line leads straight to one, or lists several. */
    val places: List<WorkPlace> = emptyList(),
    val sections: List<HomeSection> = emptyList(),
    /** "3 errors nobody took", and the way to them. */
    val errors: Lead? = null,
    /** The look into the chat on demand: how fresh it is, and the button that looks again. */
    val chatLook: ChatLook? = null,
    /** One's own data: the one short line above it all, only when the owner must act. */
    val act: ActLine? = null,
    /** One's own data and nothing read yet: only [act] and the way to the test data are shown. */
    val setup: Boolean = false,
) {
    companion object {
        /** The quiet mark on the one card to do first. */
        const val FIRST = "first"
        /** The quiet line on a message the owner marked 👀 or ⏳: it still waits. */
        const val LOOKING = "You're looking 👀"
    }
}

/**
 * @property text empty while the chat was never read; [warn] when the last look failed.
 * @property looking the button turns while it reads and cannot be pressed.
 * @property why with [warn], why in the server's words and what to do, under "Details" as in the browser; empty for none.
 */
data class ChatLook(val text: String, val warn: Boolean, val looking: Boolean, val button: CardButton, val why: String = "") {
    companion object {
        const val TITLE = "Read the chat, the code host and the tracker again"
        const val DETAILS = "Details"
        val refresh = Action("context.refresh")
    }
}

/** @property reading its new read has not landed yet: what was read before is shown, with a quiet "reading…". */
/** [quiet]: one quiet line under the cards, e.g. "1 asked of your team"; empty for none. */
data class HomeSection(val title: String, val cards: List<HomeCard>, val reading: Boolean = false, val quiet: String = "")

/**
 * One thing that waits: what it is in words first, then the thing itself. `wrong` is the only place a card turns red.
 *
 * @property talk for a colleague's message: the ways to answer it.
 */
data class HomeCard(
    val id: String,
    val source: CardSource,
    val what: String,
    val facts: List<String> = emptyList(),
    val wrong: Boolean = false,
    val pieces: List<CardPiece> = emptyList(),
    val buttons: List<CardButton> = emptyList(),
    val leads: Lead? = null,
    val talk: Talk? = null,
    /** A second way on, after [leads]: the task a pull request's tracker key names. */
    val also: Lead? = null,
    /** The message's original in the chat, opened outside the app; empty for none. */
    val link: String = "",
    /** The pull request on its code host, a small "↗" among the facts; empty for none. */
    val out: String = "",
    /** On my pull requests: the ticket it shows under, with the other cards of that ticket next to it; null for none. */
    val ticket: TicketHead? = null,
) {
    /** The accessible label of [link]. */
    val linkLabel get() = LINK

    companion object {
        const val LINK = "Open in the chat"
    }

    /** A way on for the card's pull request: its button, or the sentence that says why there is none. */
    fun add(way: WayOn?): HomeCard = when (way) {
        is WayOn.Button -> copy(buttons = buttons + CardButton(way.offer))
        is WayOn.Note -> copy(pieces = pieces + CardPiece.Muted(way.text))
        null -> this
    }

    fun add(ways: List<WayOn>): HomeCard = ways.fold(this) { card, way -> card.add(way) }
}

/**
 * A pull request someone in the chat asks the owner to look at: one short line with its link and the ticket it is for.
 * A ticket that is someone else's is shown as it is; one of the owner's says so in one word.
 *
 * @property name the pull request's short name (lantern/web#392), opened at [link]; empty when it is the owner's own, which opens in the app.
 * @property ticket the tracker's key, opened at [ticketLink] when that is known.
 */
data class Look(val name: String, val link: String, val ticket: String = "", val ticketLink: String = "", val mine: Boolean = false) {
    /** "LAN-240", or "LAN-240, yours". */
    val ticketLabel get() = if (mine) "$ticket, yours" else ticket

    companion object {
        private val address = Regex("""^https://[^/]+/(.+?)/(?:pull|-/merge_requests)/(\d+)""")

        /** lantern/web#392 from the pull request's address. */
        fun nameOf(link: String) = address.find(link)?.let { "${it.groupValues[1]}#${it.groupValues[2]}" } ?: "Pull request"
    }
}

/**
 * What the owner can do about a colleague's message, right on its card.
 *
 * @property reply "Reply", or "Reply again" after a reply was sent.
 * @property note "Goes to #platform as your own message."
 * @property task the title the box for a new task starts with; null when the message asks for no work.
 * @property draft a reply the assistant wrote, to be changed and sent; [drafting] while it writes.
 * @property reaction the reaction that is on the message already, or empty.
 * @property first the person's first name, as the card says it.
 * @property hidden said after the card was put away, with the way to bring it back.
 * @property pull the owner's pull request the message is about, at the comment it belongs to when that is known.
 * @property look the pull request someone asks the owner to look at, on the code host, and the ticket it is for.
 * @property canReply the app can send a reply (and draft one) with the agent's connector; [canReact], a reaction. Without, the button is not shown.
 * @property canReact see [canReply]; not once a reaction is on that the connector cannot take off, since another would replace it.
 * @property canUnreact the connector can take the owner's reaction off: without, there is no Remove.
 */
data class Talk(
    val id: String,
    val reply: String,
    val placeholder: String,
    val note: String,
    val sent: String,
    val task: String? = null,
    val taskDone: String,
    val draft: String = "",
    val drafting: Boolean = false,
    val reaction: String = "",
    val first: String,
    val hidden: String,
    val pull: Place? = null,
    val look: Look? = null,
    val canReply: Boolean = true,
    val canReact: Boolean = true,
    val canUnreact: Boolean = true,
    /** Said under the box for a new task's title. */
    val taskNote: String = "A new task in your tracker, with this message as its description.",
) {
    // What the buttons send: the same actions as the browser client's, for the test data and one's own alike.

    /** Sends the owner's reply in the chat, as their own message. */
    fun replying(text: String) = Action("chat.reply", id = id, text = text)

    /** Asks the assistant for a reply; what the owner typed so far goes along. */
    fun askingDraft(text: String) = Action("chat.draft", id = id, text = text)

    fun reacting(reaction: String) = Action("chat.react", id = id, text = reaction)

    /** Takes the owner's reaction off the message. */
    val unreacting get() = Action("chat.unreact", id = id)

    /** What a press on [pressed] in the reactions sends: the current one comes off, another takes its place. */
    fun choosing(pressed: String) = if (pressed == reaction) unreacting else reacting(pressed)

    /**
     * The reaction button's face. While [sending] is on its way (an empty one: the current one coming off)
     * it shows that emoji; the button is dimmed meanwhile.
     */
    fun face(sending: String? = null) = (sending?.ifEmpty { reaction } ?: reaction).ifEmpty { "React" }

    fun making(title: String) = Action("chat.task", id = id, text = title)

    /** Puts the card away; [unhiding] brings it back. */
    val hiding get() = Action("chat.hide", id = id)
    val unhiding get() = Action("chat.unhide", id = id)

    companion object {
        /** The reactions the server accepts. */
        val reactions = listOf("👍", "✅", "👀", "🙏", "❤️")
    }
}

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

/** What a reviewer asked, on a card: the review's words and the first two conversations, each one short line, and how many more. */
fun asksShort(a: ChangesAsk): List<CardPiece> {
    val more = a.threads.size - 2
    return listOfNotNull(a.summary.takeIf { it.isNotBlank() }?.let { CardPiece.Quote(oneLine(it)) }) +
        a.threads.take(2).map { CardPiece.Said(it.place, oneLine(it.comments.first().text)) } +
        if (more > 0) listOf(CardPiece.Muted("$more more")) else emptyList()
}

/** Words on one short line: spaces and line breaks become one space, and past 140 characters an ellipsis. */
fun oneLine(text: String): String {
    val t = text.trim().split(Regex("\\s+")).joinToString(" ")
    return if (t.length > 140) t.take(139).trimEnd() + "…" else t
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

    /** The conversation around a chat message: it opens to the messages, read from the chat when it is opened. */
    data class Conversation(val id: String) : CardPiece
}

fun homePage(s: Snapshot, now: Instant, refreshing: Boolean = false): HomePage {
    val lists = s.derived.home
    val build = Builder(s, now)
    val live = s.derived.live
    // an idle assistant needs no line
    val liveLine = if (live.state == "working") "${live.text} · ${Words.span(live.since, now)}" + (if (live.count > 1) " · ${live.count} agents running" else "") else null
    val places = if (liveLine != null) WorkPlaces.of(s.agents) else emptyList()
    val idle = "Nothing needs you right now. " + when (live.state) {
        "working" -> "The assistant is busy: ${live.text}."
        "paused" -> "The assistant is paused."
        else -> "The assistant is free."
    }

    // one's own data, nothing read yet: one line to set up, and the test data to look around meanwhile
    if (s.isOwn && !Own.reading(s)) return HomePage(live = liveLine, places = places, act = Own.line(s, fresh = true), setup = true)

    // One card for a pull request, however many comments wait on it.
    val waiting = LinkedHashMap<String, MutableList<ReviewerThread>>()
    for (thread in lists.replies.mapNotNull { id -> s.reviewerThreads.firstOrNull { it.id == id } }) waiting.getOrPut(thread.pr) { mutableListOf() } += thread
    val inProblem = lists.problems.toSet()
    // one card for each thing on Home, by its kind; a pull request with a problem holds its comments itself
    val make: Map<String, (String) -> HomeCard?> = mapOf(
        "chat" to build::chat,
        "work" to build::chat,
        "review" to build::review,
        "question" to build::question,
        "plan" to build::plan,
        "approval" to build::approval,
        "message" to build::message,
        "problem" to { id -> build.problem(id, waiting[id]) },
        "replies" to { id -> if (id in inProblem) null else waiting[id]?.let { build.replies(id, it) } },
        "merge" to build::merge,
        "pull" to build::pull,
    )
    // what to do first comes first in each section: what blocks others, what is broken, what is
    // close to done, then the longest waiting (the server's rank); one quiet "first" on the top one
    val rank = lists.order.orEmpty().withIndex().associate { (i, r) -> "${r.kind}:${r.id}" to i }
    fun cards(kind: String, ids: Collection<String>) = ids.mapIndexedNotNull { i, id ->
        make.getValue(kind)(id)?.let { c -> (rank["$kind:$id"] ?: (rank.size + i)) to c }
    }
    fun ranked(vararg parts: List<Pair<Int, HomeCard>>) = parts.flatMap { it }.sortedBy { it.first }

    val assistant = ranked(cards("question", lists.questions), cards("plan", lists.plans), cards("approval", lists.approvals), cards("message", lists.messages))
    val mine = ranked(cards("problem", lists.problems), cards("replies", waiting.keys), cards("merge", lists.merges), cards("pull", lists.pulls))
    val reviews = ranked(cards("review", lists.reviews))
    // my pull requests by ticket: the cards of one ticket together under its head, where the most urgent of them
    // would be; each keeps its own rank and mark; those for no ticket after, as they are
    val byTicketMine = byTicket(s, mine) { it.second.id.substringAfter(":") }
        .sortedWith(compareBy({ it.first.isEmpty() }, { g -> g.second.minOf { it.first } }))
        .flatMap { (key, items) ->
            if (key.isEmpty()) items
            else ticketHead(s, key, items.size).let { head ->
                items.map { (r, c) -> r to c.copy(ticket = head, facts = c.facts + listOf(s.alsoFor(c.id.substringAfter(":"), key)).filter { it.isNotEmpty() }) }
            }
        }
    // without a rank, in the order the chat has them
    val work = lists.work.toSet()
    val asking = (lists.chat + lists.work).toSet()
    val colleagues = ranked(s.chat.items.filter { it.id in asking }.mapIndexedNotNull { i, item ->
        val kind = if (item.id in work) "work" else "chat"
        make.getValue(kind)(item.id)?.let { c -> (rank["$kind:${item.id}"] ?: (rank.size + i)) to c }
    })

    // The line under the heading names every block, so nothing hides behind "more".
    val summary = listOf(
        assistant.size to "from the assistant",
        mine.size to "on my pull requests",
        reviews.size to Words.plural(reviews.size, "review request", "review requests"),
        colleagues.size to Words.plural(colleagues.size, "message from colleagues", "messages from colleagues"),
    ).filter { it.first > 0 }.joinToString(" · ") { "${it.first} ${it.second}" }

    val chat = s.chat
    // a failed read warns only when the server's note does: one it tries again by itself is not news
    val warning = chat.warning
    val looking = s.readingAny || refreshing // pressed here: it turns at once, before the server says so
    // each block shows what was read before at once; one still being read says so quietly, and fills when it lands
    val code = s.reading.code
    val talk = s.reading.chat || chat.looking
    val looked = when {
        looking -> "Reading…"
        warning != null -> warning
        chat.lookedAt.isEmpty() -> ""
        // past the cap, how many more wait, quietly: they come on a later look
        else -> "Last checked " + Words.ago(chat.lookedAt, now) + (if (chat.more > 0) " · +${chat.more} more" else "")
    }
    val warns = !looking && warning != null
    return HomePage(
        summary = summary,
        nothing = idle.takeIf { summary.isEmpty() && !code && !talk },
        looked = looked,
        lookFailed = warns,
        chatLook = ChatLook(looked, warns, looking, CardButton(ChatLook.TITLE, does = Deed.Send(ChatLook.refresh)),
            why = if (warns) chat.note?.detail.orEmpty() else ""),
        live = liveLine,
        places = places,
        errors = s.errorsLead,
        // something is read: the same Home as the test data's, and one line when the owner must act
        act = if (s.isOwn) Own.line(s, fresh = false) else null,
        // by where it comes from: the assistant, the code host, the chat; a phone stacks them
        sections = listOf(
            Triple("The assistant asks", assistant, false),
            Triple("My pull requests", byTicketMine, code),
            Triple("Your review is asked", reviews, code),
            Triple("Colleagues ask", colleagues, talk),
        ).let { all ->
            // the one ranked card shown first of all
            val top = all.flatMap { it.second }.filter { it.first < rank.size }.minByOrNull { it.first }?.second
            all.map { (title, cards, reading) ->
                HomeSection(title, cards.map { (_, c) -> if (c === top) c.copy(facts = c.facts + HomePage.FIRST) else c }, reading, if (title == "Your review is asked") askedLine(s) else "")
            }
        }.filter { it.cards.isNotEmpty() || it.quiet.isNotEmpty() || it.reading && it.title != "Your review is asked" },
    )
}

/**
 * Home's quiet word under the reviews asked of the owner: the ones asked of a team the owner is in, which wait
 * for nobody in particular, and the reviews that could not be read, so none is not taken for nothing.
 */
fun askedLine(s: Snapshot): String {
    val team = s.reviewRequests.count { it.forTeam && !it.judged }
    return listOf(if (team == 0) "" else "$team asked of your team", s.askedMissing).filter { it.isNotEmpty() }.joinToString(" · ")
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

    /** The way to a pull request's changes: what is done about it is done there. */
    fun toChanges(id: String) = Lead("Open the pull request", Place.Changes(id))

    fun toReview(id: String) = Lead("Open the review", Place.Review(id))

    /** A pull request no task holds that waits for the owner: what it needs, and the way to it. */
    fun pull(id: String): HomeCard? {
        val p = pullRequest(id) ?: return null
        val a = p.changesAsked
        return HomeCard(
            "pull:$id", CardSource.CodeHost(p.host), s.derived.prs[id]?.text ?: "",
            facts = listOfNotNull(name(p), a?.let { Words.ago(it.time, now) }?.takeIf { it.isNotEmpty() }),
            pieces = listOf(CardPiece.Title(p.title)) + (a?.let { asksShort(it) } ?: emptyList()),
            // a task of the same tracker key is the same piece of work: its key leads there
            leads = toChanges(id), also = task(p.key, "Open ${p.key}"), out = codeHostLink(p.link),
        ).add(s.mergeOffer(p)?.let(WayOn::Button)) // ready to merge: the button is here, not only on the pull request's page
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
            // what is approved is read first: the way leads to the changes that are ready
            leads = s.pullRequests.firstOrNull { it.task == key && it.state == "ready" }?.let { Lead("See the changes", Place.Changes(it.id)) },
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
            leads = toChanges(id), out = codeHostLink(p.link),
        ).add(s.fixingConflict(p, now))
    }

    fun replies(id: String, threads: List<ReviewerThread>): HomeCard? {
        val p = pullRequest(id) ?: return null
        val n = threads.size
        return HomeCard(
            "replies:$id", CardSource.CodeHost(p.host), "Needs your reply",
            facts = listOf(name(p), if (n == 1) "1 comment from a reviewer" else "$n comments from reviewers", if (n == 1) "a reply is drafted" else "replies are drafted"),
            pieces = listOf(CardPiece.Title(p.title)) + threads.take(2).map { CardPiece.Said(person(it.person), it.text) } +
                if (n > 2) listOf(CardPiece.Muted("and ${n - 2} more ${Words.plural(n - 2, "comment", "comments")}")) else emptyList(),
            leads = Lead(if (n == 1) "Open the reply" else "Open the replies", Place.Changes(id, thread = threads.firstOrNull()?.id)), out = codeHostLink(p.link),
        )
    }

    fun merge(id: String): HomeCard? {
        val p = pullRequest(id) ?: return null
        val reviewers = if (p.reviewers.isEmpty()) null else CardPiece.Muted(s.reviewers(p))
        return HomeCard(
            "merge:$id", CardSource.CodeHost(p.host), "Ready to merge",
            facts = listOf(p.task, name(p)).filter { it.isNotEmpty() }, pieces = listOfNotNull(CardPiece.Title(p.title), reviewers),
            leads = toChanges(id), out = codeHostLink(p.link),
        ).add(s.merging(p)).add(s.fixingConflict(p, now)) // merging is asked once more, with what merges into what
    }

    fun review(id: String): HomeCard? {
        val r = s.reviewRequests.firstOrNull { it.id == id } ?: return null
        return HomeCard(
            "review:$id", CardSource.CodeHost(r.host), person(r.author) + " asks for your review",
            facts = listOf(name(r.repo, r.number, r.host), Words.ago(r.time, now)).filter { it.isNotEmpty() },
            pieces = listOfNotNull(CardPiece.Title(r.title), r.explanation.takeIf { it.isNotEmpty() }?.let(CardPiece::Muted)),
            leads = toReview(id), out = codeHostLink(r.link),
        )
    }

    fun chat(id: String): HomeCard? {
        val c = s.chat.items.firstOrNull { it.id == id } ?: return null
        val first = c.who.split(" ").firstOrNull { it.isNotEmpty() } ?: c.who
        val demo = s.isDemo
        val cannot = s.chat.cannot // what the app cannot do with these messages: its button is not shown
        val pull = pullRequest(c.pr)?.let { p -> Place.Changes(p.id, thread = s.reviewerThreads.firstOrNull { it.id == c.prThread }?.id) }
        val task = c.task.ifEmpty { c.ticket.takeIf { c.ticketMine }.orEmpty() }
        // the person's own words say what there is to answer; the summary stands in when they are not known
        return HomeCard(
            "chat:$id", CardSource.Chat, c.who + (chatKinds[c.kind] ?: " wrote to you"),
            facts = listOf(c.place, Words.ago(c.time, now), if (c.count > 1) "${c.count} messages" else "").filter { it.isNotEmpty() },
            pieces = listOfNotNull(
                if (c.quote.isEmpty()) CardPiece.Text(c.text) else CardPiece.Quote(c.quote),
                // what was said with them just before: one quiet line, the thread behind it
                c.before.takeIf { it.isNotEmpty() }?.let { if (c.beforeThread.isEmpty()) CardPiece.Muted(it) else CardPiece.More(it, c.beforeThread) },
                CardPiece.Conversation(c.id),
                c.reply.takeIf { it.isNotEmpty() }?.let { CardPiece.Muted("You replied: $it") },
                reacted(c)?.let { CardPiece.Muted(it) },
            ),
            talk = Talk(
                id = c.id, reply = if (c.reply.isEmpty()) "Reply" else "Reply again", placeholder = "Your reply to $first",
                note = "Goes to ${c.place} as your own message.", sent = if (demo) "With the test data nothing is really sent" else "Your reply is sent",
                task = c.taskTitle.takeIf { c.kind == "wants_work" && c.task.isEmpty() && "task" !in cannot }, taskDone = if (demo) "The task is created in the test data" else "The task is created",
                draft = c.draft, drafting = c.drafting, reaction = c.reaction, first = first,
                hidden = "Hidden. It comes back if $first writes again",
                pull = pull,
                look = look(c, own = pull != null),
                canReply = "reply" !in cannot, canReact = "react" !in cannot && ("unreact" !in cannot || c.reaction.isEmpty()), canUnreact = "unreact" !in cannot,
                taskNote = if (demo) "A new task in your tracker, with this message as its description." else "A new task, with this message as its description.",
            ),
            leads = task(task, "Open $task"),
            link = c.link,
        )
    }

    /** The pull request a message asks the owner to look at, and its ticket; the owner's own pull request opens in the app instead. */
    private fun look(c: ChatItem, own: Boolean): Look? {
        val link = c.prLink.takeIf { !own && it.startsWith("https://") }.orEmpty()
        if (link.isEmpty() && c.ticket.isEmpty()) return null
        return Look(if (link.isEmpty()) "" else Look.nameOf(link), link, c.ticket, c.ticketLink.takeIf { it.startsWith("https://") }.orEmpty(), c.ticketMine)
    }
}

/** An address the app opens outside itself: only a secure one. */
fun codeHostLink(link: String) = if (link.startsWith("https://")) link else ""

/** The owner's reaction in one quiet line: "You're looking 👀" while they are on it, else "You reacted ✅". */
fun reacted(c: ChatItem): String? = when {
    c.looking -> HomePage.LOOKING
    c.reaction.isNotEmpty() -> "You reacted ${c.reaction}"
    else -> null
}
