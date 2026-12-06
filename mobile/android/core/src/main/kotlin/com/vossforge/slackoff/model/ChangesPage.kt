// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of one pull request as words: what it is, whose turn it is,
// its checks, the code, and what was said under its lines. The same
// sentences as in the browser client. What leaves the phone is always one
// press of the owner's, and what goes to the code host is confirmed first.

package com.vossforge.slackoff.model

import java.time.Duration
import java.time.Instant

/**
 * A question the app asks before something leaves the phone for good.
 *
 * @property quote the owner's own words, as they will be posted.
 * @property yes the button that says yes, in words that name the deed.
 */
data class Confirm(val title: String, val lines: List<String> = emptyList(), val quote: String = "", val warning: String = "", val yes: String, val why: Why? = null)

/**
 * The reason a question asks for before its yes: quick picks, the other pull request for [replaced], and the owner's own words.
 * The yes stays off until [reason] gives something; it is sent as the action's text.
 */
data class Why(
    val question: String,
    val picks: List<String>,
    val replaced: String,
    val otherHint: String,
    val wordsHint: String,
    val note: String,
)

/** The usual reasons a pull request is closed; the first asks for the pull request that replaced it. */
val CLOSE_WHY = Why(
    question = "Why is it closed?",
    picks = listOf("Replaced by another PR", "No longer needed", "Done another way", "Duplicate"),
    replaced = "Replaced by another PR",
    otherHint = "Link or number of the other pull request",
    wordsHint = "A few words",
    note = "The reason goes to the pull request as your comment.",
)

/** The reason as it is sent: a pick, the other pull request it was replaced by, and the owner's own words; empty when there is none. */
fun Why.reason(pick: String, other: String, words: String): String {
    val o = other.trim()
    val w = words.trim()
    val head = when {
        pick == replaced -> if (o.isEmpty()) "" else "Replaced by " + (if (o.all { it.isDigit() }) "#$o" else o)
        else -> pick
    }
    return when {
        head.isNotEmpty() && w.isNotEmpty() -> "$head. $w"
        head.isNotEmpty() -> head
        else -> w
    }
}

/**
 * Something the owner can do to the pull request as a whole.
 *
 * @property done said when the server took it.
 * @property then where the app goes afterwards.
 * @property picks the assistant does it: the choice of who does it is joined to the button as one split button, in the button's look.
 */
data class Offer(val label: String, val primary: Boolean = true, val confirm: Confirm? = null, val action: Action, val done: String? = null, val then: Place? = null, val picks: Boolean = false)

/** A way on for a pull request: a button, or the sentence that says why there is none. */
sealed interface WayOn {
    data class Button(val offer: Offer) : WayOn
    data class Note(val text: String) : WayOn
}

/**
 * The merge button of a pull request the server calls mergeable, one that needs no review too; for an approved
 * one that cannot merge, the reason there is none; null otherwise. The server's one answer, mergeable, is what
 * its line says "ready to merge" by, so the two agree.
 */
fun Snapshot.merging(p: PullRequest): WayOn? {
    if (p.number == 0 || p.state == "merged" || p.state == "closed") return null
    val view = derived.prs[p.id] ?: TurnView()
    if (!view.mergeable) return view.mergeBlock.takeIf { p.state == "approved" && it.isNotEmpty() }?.let(WayOn::Note)
    val usual = defaultBranch(p.repo)
    val into = "Merge into " + p.base
    return WayOn.Button(
        Offer(
            into,
            confirm = Confirm(
                "Merge this pull request?",
                listOf("${p.title} — ${Names.pullRequest(p)}", "It merges ${p.head} into ${p.base}" + if (p.host.isEmpty()) ", under your name." else " on ${p.host}, under your name."),
                warning = if (p.base == usual) "" else "Careful: ${p.base} is not the repository's default branch ($usual).",
                yes = into,
            ),
            action = Action("pr.merge", pr = p.id),
            done = "Merged into " + p.base,
        ),
    )
}

/** "Run checks again" on the code host, while some failed, were cancelled or went stale; null otherwise. */
fun rerunning(p: PullRequest): Offer? {
    if (p.number == 0 || !p.checksAgain || p.rerunning) return null
    return Offer("Run checks again", primary = false, action = Action("pr.rerunChecks", pr = p.id), done = "Asked ${Names.codeHost(p.host)} to run the checks again")
}

/**
 * The assistant's tests of a published pull request, the owner's own or one under review: "Test it", or that it runs, and its last report.
 * It runs the tests and lint on the head in a folder of its own and pushes and posts nothing.
 *
 * @property offer "Test it"; null while it runs.
 * @property running "Testing…" while it runs; empty otherwise.
 * @property report its last report; null when there is none.
 */
data class Testing(val offer: Offer? = null, val running: String = "", val report: Report? = null) {
    /** @property head "The assistant tested abc123def456 5 min ago" */
    data class Report(val head: String, val text: String, val problem: Boolean)

    companion object {
        const val NOTE = "The assistant runs the project's tests and lint on its latest commit, in a folder of its own. Nothing is pushed or posted."

        /** Null for a local branch, or a merged or closed pull request. */
        fun of(id: String, number: Int, state: String, testing: Boolean, tested: TestReport?, now: Instant): Testing? {
            if (number == 0 || state == "merged" || state == "closed") return null
            val report = tested?.let {
                Testing.Report("The assistant tested " + it.commit.ifEmpty { "it" } + " " + Words.ago(it.time, now), it.text, it.problem)
            }
            if (testing) return Testing(running = "Testing…", report = report)
            val label = if (tested == null) "Test it" else "Test it again"
            return Testing(Offer(label, action = Action("pr.test", pr = id), done = "The assistant is testing it", picks = true), report = report)
        }
    }
}

/** Whether the owner may close it from here: one of their own pull requests, published and still open. */
fun canClose(p: PullRequest): Boolean = p.number > 0 && p.state != "merged" && p.state != "closed"

/** A quiet Close, asked first and with why: it stays on the code host and can be reopened there; the branch is kept. The reason goes as the action's text. Null when it cannot be closed. */
fun closing(p: PullRequest): Offer? {
    if (!canClose(p)) return null
    val there = p.host.ifEmpty { "the code host" }
    return Offer(
        "Close",
        primary = false,
        confirm = Confirm(
            "Close this pull request?",
            listOf("${p.title} — ${Names.pullRequest(p)}", "It stays on $there and can be reopened there. The branch ${p.head} is kept."),
            yes = "Close it",
            why = CLOSE_WHY,
        ),
        action = Action("pr.close", pr = p.id),
        done = "Closed " + Names.pullRequest(p),
    )
}

/** The Merge button, with its confirm, of a pull request that can merge now; null otherwise. */
fun Snapshot.mergeOffer(p: PullRequest): Offer? = (merging(p) as? WayOn.Button)?.offer

/** Why it cannot be merged yet, in one calm line; null when it can, or is merged. */
fun Snapshot.mergeReason(p: PullRequest): String? {
    if (p.number == 0 || p.state == "merged" || p.state == "closed") return null
    val view = derived.prs[p.id] ?: TurnView()
    if (view.mergeable) return null
    val why = when {
        p.conflict -> "It conflicts with ${p.base}"
        p.checksState == "fail" -> "Checks are failing"
        view.mergeBlock.isNotEmpty() -> view.mergeBlock
        p.state == "draft" -> "It is a draft"
        p.state == "changes" -> "Changes were asked for"
        else -> "It is not approved yet"
    }
    return "Not ready to merge: " + why.replaceFirstChar { it.lowercase() }
}

/**
 * Everything done to a published pull request, in one row under its title: merge, fix and push, close.
 * The notes are the calm reasons and states said in that row.
 */
data class PullActions(val notes: List<String> = emptyList(), val offers: List<Offer> = emptyList())

fun Snapshot.pullActions(p: PullRequest, now: Instant, more: List<Offer> = emptyList()): PullActions {
    if (p.number == 0) return PullActions()
    val merge = if ((derived.prs[p.id] ?: TurnView()).mergeable) merging(p) else null
    val ways = listOfNotNull(merge) + fixingConflict(p, now)
    return PullActions(
        notes = listOfNotNull(mergeReason(p)) + ways.filterIsInstance<WayOn.Note>().map { it.text },
        offers = ways.filterIsInstance<WayOn.Button>().map { it.offer } + more + listOfNotNull(closing(p)),
    )
}

/** The few words a conflict being fixed starts with, before the assistant has found the files. */
const val RESOLVING = "Resolving…"

/** A fix that runs this long takes longer than usual; the run stops by itself at 30 minutes. */
private val slowFix = Duration.ofMinutes(15)

/**
 * Where a conflict's fix stands, the same for a task's pull request and one no task holds: being resolved,
 * one line with the files and the time, and Stop; pushed and waiting for the code host to look again;
 * committed and waiting for the owner's push; or why there is none, with Try again. Null when there is
 * nothing to say, or a fix is ready to push. What the assistant does is in its chat, never here.
 */
fun fixState(p: PullRequest, now: Instant, again: (String) -> WayOn): List<WayOn>? {
    val fix = p.fix ?: return null
    if (fix.running) {
        val took = Words.instant(fix.asked)?.let { Duration.between(it, now) } ?: Duration.ZERO
        val n = fix.files.size
        val words = when {
            took >= slowFix -> "Taking longer than usual"
            n > 0 -> "Resolving $n file" + if (n == 1) "" else "s"
            else -> RESOLVING
        }
        return listOfNotNull(
            WayOn.Note(if (took >= Duration.ofMinutes(1)) words + " · " + Words.span(fix.asked, now) else words),
            fix.stop.takeIf { it.isNotEmpty() }?.let { WayOn.Button(Offer("Stop", primary = false, action = Action("assistant.stop", id = it))) },
        )
    }
    if (fix.pushed.isNotEmpty()) return listOf(WayOn.Note("Pushed · waiting for ${p.host.ifEmpty { "the code host" }} to check again"))
    if (fix.committed) return listOf(WayOn.Note("Merged · waiting for your push"))
    if (fix.problem.isNotEmpty()) return listOf(WayOn.Note(fix.problem), again("Try again"))
    return null
}

/**
 * The ways out of a merge conflict: the assistant of the pull request's task fixes its own branch;
 * a pull request no task holds gets a fix of its own, pushed only when the owner says so. Empty when there is nothing to fix.
 */
fun Snapshot.fixingConflict(p: PullRequest, now: Instant): List<WayOn> {
    if (!p.conflict) return emptyList()
    // without the folder of repositories there is nothing to fix the conflict in
    if (p.fix?.running != true && p.fix?.ready != true) ReposNote.of(this, "Conflict fixes")?.let { return listOf(WayOn.Note(it)) }
    if (p.task.isNotEmpty()) {
        val t = tasks.firstOrNull { it.key == p.task } ?: return emptyList()
        fun ask(label: String) = WayOn.Button(Offer(label, action = Action("task.fixConflicts", task = t.key)))
        return fixState(p, now, ::ask) ?: listOf(ask("Fix the conflict"))
    }
    fun ask(label: String) = WayOn.Button(Offer(label, action = Action("pr.fixConflicts", pr = p.id), picks = true))
    val fix = p.fix ?: return listOf(ask("Fix the conflict"))
    if (!fix.ready) return fixState(p, now, ::ask) ?: listOf(ask("Fix the conflict"))
    val said = fixed(fix)
    val where = if (p.host.isEmpty()) ", under your name." else " on ${p.host}, under your name."
    return listOfNotNull(
        WayOn.Note(said),
        fix.pushNote.takeIf { it.isNotEmpty() }?.let(WayOn::Note),
        WayOn.Button(
            Offer(
                "Push the fix",
                confirm = Confirm(
                    "Push the fix?",
                    listOf("${p.title} — ${Names.pullRequest(p)}", "$said.") + fix.files.map { "• $it" } +
                        "It pushes the merge of ${p.base} into ${p.head} to ${p.head} only$where Never forced, and never to ${p.base}.",
                    warning = if (fix.tests == "failed") "The tests failed." else "",
                    yes = "Push the fix",
                ),
                action = Action("pr.pushFix", pr = p.id),
                done = "Pushed the fix to " + p.head,
            ),
        ),
    )
}

/** "Fixed: 1 file resolved, the tests passed" */
fun fixed(fix: ConflictFix): String {
    val files = when (fix.files.size) {
        0 -> "merged without conflicts"
        1 -> "1 file resolved"
        else -> "${fix.files.size} files resolved"
    }
    val tests = mapOf("passed" to "the tests passed", "failed" to "the tests failed", "none" to "no tests were run")[fix.tests] ?: "the tests were not mentioned"
    return "Fixed: $files, $tests"
}

/**
 * @property task "LAN-198 · Address autocomplete": the task it belongs to, and the way there.
 * @property name "lantern/web #388 · main ← agent/LAN-198"
 * @property reviewers "Reviewers: Priya Raman commented"
 * @property bots "Bots: review-bot approved · not a person's review": a bot's word, apart and quiet; empty when none said one.
 * @property siblings the other pull requests of the same task; empty when this is the only one.
 * @property plaque while the assistant has it in its hands: what happens now. Then there is no turn line.
 * @property bare nothing is written yet: the plaque is the whole page.
 * @property checksNote "2 failing", "all passed": the checks in two words.
 * @property openThreads comments of reviewers that wait for a reply, in the order of the code: file by file, line by line.
 * @property commentsLine "4 open comments · waiting for your reply": above the [openThreads], each named with who wrote it; "next ›" goes through the [ThreadLine.placed] ones.
 * @property ticket at the top: the ticket it is for, to its task and the tracker, with the task's title.
 * @property commentCounts how many open comments each file has; [commentsIn] counts a folder too.
 * @property hint said above the code: how to comment, on a branch nobody has commented yet.
 * @property settled "1 answered comment is hidden." with [settledButton], which shows or hides it.
 * @property noCode said in place of the code when there is none to show.
 * @property editor what a comment on a line can become here.
 * @property bottomNotes what stands at the bottom: words first, then the buttons in [offers].
 */
data class ChangesPage(
    val id: String = "",
    val task: Lead? = null,
    val ticket: TicketLine? = null,
    val title: String = "",
    val badge: String = "",
    val name: String = "",
    val baseWarning: String = "",
    val reviewers: String = "",
    val bots: String = "",
    /** Under the title: why it cannot be merged yet, and what the fix of a conflict is doing, said calmly. */
    val actionNotes: List<String> = emptyList(),
    /** Under the title, in one row: merge, fix the conflict, push the fix, close. */
    val actions: List<Offer> = emptyList(),
    val siblings: List<Sibling> = emptyList(),
    val publish: Publish? = null,
    val plaque: Plaque? = null,
    val turn: Turn = Turn.of("idle"),
    val turnText: String = "",
    val wrong: Boolean = false,
    val askFix: Offer? = null,
    val bare: Boolean = false,
    val description: String = "",
    /** The commits, newest first: the folder's, the ones not pushed yet first, or without a folder the code host's.
     * [commitsTitle] is "12 commits"; [commitsNote] says how many wait to be pushed; [commitsMore] says only the latest are shown. */
    val commits: List<CommitLine> = emptyList(),
    val commitsTitle: String = "",
    val commitsNote: String = "",
    val commitsMore: String = "",
    val checks: List<CheckRow> = emptyList(),
    val checksEmpty: String = "",
    val checksNote: String = "",
    val checksWrong: Boolean = false,
    /** A quiet pulse on the checks line: they run, or were just asked to run again. */
    val checksRunning: Boolean = false,
    /** "Test it" and the assistant's last report; null for a local branch or a merged pull request. */
    val testing: Testing? = null,
    val testsLine: String? = null,
    val testsFailed: Boolean = false,
    val openThreads: List<ThreadLine> = emptyList(),
    val commentsLine: String = "",
    val commentCounts: Map<String, Int> = emptyMap(),
    val onlyLocal: Boolean = false,
    val hint: String? = null,
    val settled: String = "",
    val settledButton: String = "",
    val noCode: String? = null,
    val files: List<DiffFile> = emptyList(),
    val threads: List<ThreadBox> = emptyList(),
    val notes: List<NoteBox> = emptyList(),
    val editor: Editor = Editor(),
    val bottomNotes: List<String> = emptyList(),
    val offers: List<Offer> = emptyList(),
    val approveDisabled: Boolean = false,
    /** "Open on GitHub": the pull request on its code host, opened outside the app; null without an https address. */
    val hostLink: HostLink? = null,
    /** Asking someone for a review; null for a draft, a merged or an unpublished pull request. */
    val askReview: ReviewAsk? = null,
    /** The "Tests" tab beside "Changes"; null without a task. */
    val tests: TestsTab? = null,
    /** What the latest reviewer who asked for changes asked, all of it; null when nobody asks. */
    val asked: Asked? = null,
) {
    /** The open comments at a path: on the file itself, or anywhere under a folder. For the file tree's counts. */
    fun commentsIn(path: String): Int {
        val folder = path.trimEnd('/') + "/"
        return commentCounts.entries.sumOf { (file, n) -> if (file == path || file.startsWith(folder)) n else 0 }
    }
}

/** One commit, newest first; [note] is "not pushed · 5 min ago" while only the local folder has it, else who and when.
 * [link] opens the commit on the code host; empty when it has none. */
data class CommitLine(val hash: String, val title: String, val note: String, val unpushed: Boolean = false, val link: String = "")

/** What a reviewer asked to change, as plain text: who and when, the review's words, and each open conversation. */
data class Asked(val person: String, val time: String, val summary: String, val link: HostLink?, val threads: List<AskedThread>) {
    companion object {
        fun of(s: Snapshot, p: PullRequest, now: Instant): Asked? = p.changesAsked?.let { a ->
            Asked(
                s.person(a.person), Words.ago(a.time, now), a.summary.trim(), HostLink.of(a.link, p.host),
                a.threads.map { t ->
                    AskedThread(t.place, t.code, t.comments.map { AskedComment(s.person(it.person), Words.ago(it.time, now), it.text.trim()) }, HostLink.of(t.link, p.host))
                },
            )
        }
    }
}

/** One open conversation: where, the code it is on (each line with its mark), what was said, and the way to it on the code host. */
data class AskedThread(val place: String, val code: String, val comments: List<AskedComment>, val link: HostLink?)

data class AskedComment(val person: String, val time: String, val text: String)

/** An approved branch: publishing is the owner's, so the page hands over the command; [toPush] says how many commits it sends. */
data class Publish(val words: String, val command: String, val toPush: String = "") {
    companion object {
        fun of(p: PullRequest): Publish? {
            if (!p.approved || p.publish.isEmpty()) return null
            val after = if (p.number != 0) "; its pull request picks the new commits up." else ", then open the pull request on the code host."
            return Publish("You approved “${p.title}”. Publishing is yours: run this in a terminal$after", p.publish, toPushLine(p.toPush))
        }
    }
}

/** `kind` is "Code", "Docs". */
data class Sibling(val id: String, val kind: String, val repo: String, val badge: String, val current: Boolean)

/** `answer`: the assistant waits for an answer that is given on Home. */
data class Plaque(val title: String, val text: String, val answer: Boolean = false)

/**
 * @property state "passed", "failed", "running"
 * @property why why it failed, without a trip to the code host.
 */
data class CheckRow(val glyph: String, val name: String, val state: String, val failed: Boolean = false, val why: String = "")

/**
 * One open comment, named in one line.
 * @property placed it stands under a line of the changes shown here; one that does not is named above the code with its [link].
 */
data class ThreadLine(val id: String, val file: String, val text: String, val line: Int = 0, val placed: Boolean = true, val link: HostLink? = null)

/**
 * What a reviewer said under a line, and what can be answered.
 *
 * @property draft the reply the assistant drafted, with the sentence that introduces it in [draftNote].
 * @property closed for a comment that is settled: what became of it.
 * @property noDraft said next to the buttons when no reply is drafted.
 * @property replyLabel the label of the button that opens a box for the owner's own reply.
 * @property canHand the comment can be handed to the assistant of the pull request's task.
 * @property publishLines said before a reply is posted; [publishDone] after.
 * @property pushFix the drafted reply speaks of a fix not pushed yet: its one button pushes the fix and posts the reply together.
 */
data class ThreadBox(
    val id: String,
    val file: String,
    val line: Int,
    val who: String,
    val whenSaid: String,
    val text: String,
    /** What was said before [text], from the start of the conversation. */
    val earlier: List<AskedComment> = emptyList(),
    val open: Boolean = false,
    val draft: String = "",
    val draftNote: String = "",
    val closed: String = "",
    val noDraft: String = "",
    val replyLabel: String = "Reply myself",
    val placeholder: String = "",
    val canHand: Boolean = false,
    val canSkip: Boolean = false,
    val skipDone: String? = null,
    val publishLines: List<String> = emptyList(),
    val publishDone: String? = null,
    val pushFix: Boolean = false,
)

/**
 * What the owner wrote under a line.
 *
 * @property forReviewers for a comment meant for colleagues: "For reviewers · posted on the code host · 3 hours ago".
 * @property said a dialogue with the assistant, oldest first.
 * @property short the first words of a resolved dialogue, for the one line it folds to.
 */
data class NoteBox(
    val id: String,
    val file: String,
    val line: Int,
    val side: String,
    val text: String,
    val forReviewers: String = "",
    val said: List<Said> = emptyList(),
    val answering: Boolean = false,
    val resolved: Boolean = false,
    val short: String = "",
) {
    data class Said(val mine: Boolean, val who: String, val whenSaid: String, val text: String)
}

/**
 * What a new comment on a line can become.
 *
 * @property discuss a question for the assistant, answered under the line: a note on a local branch, pr.ask once published.
 * @property comment a comment for colleagues on the code host, the button saying which.
 * @property there where a posted comment goes, for the question before posting; empty when nothing is posted yet.
 * @property notYet why the comment cannot be posted yet, said instead of posting; empty when it can.
 * @property first the button the page expects.
 */
data class Editor(
    val placeholder: String = "",
    val hint: String = "",
    val discuss: String = "",
    val discussDone: String? = null,
    val comment: String = "",
    val commentDone: String? = null,
    val there: String = "",
    val notYet: String = "",
    val onlyLocal: Boolean = false,
    val task: String = "",
    val first: String = "",
)

private val noteStates = mapOf(
    "new" to "the assistant is on it", "fixed" to "fixed", "answered" to "answered", "resolved" to "resolved",
    "posted" to "posted on the code host", "waiting" to "posted when you publish this",
)
private val checkWords = mapOf("ok" to "passed", "fail" to "failed", "running" to "running")

/** Null when the pull request is not there any more. */
fun changesPage(s: Snapshot, id: String, changes: Changes?, showSettled: Boolean = false, thread: String? = null, now: Instant): ChangesPage? {
    val p = s.pullRequests.firstOrNull { it.id == id } ?: return null
    val v = s.derived.prs[id] ?: TurnView()
    val t = s.tasks.firstOrNull { it.key == p.task }
    val siblings = if (p.task.isEmpty()) listOf(p) else s.pullRequests.filter { it.task == p.task } // without a task a pull request stands alone
    val own = s.isOwn
    val onlyLocal = p.number == 0
    val there = Names.codeHost(p.host)
    val name = Names.pullRequest(p)
    val assistant = v.turn == "assistant"
    val failed = p.checks.filter { it.state == "fail" }

    val head = ChangesPage(
        id = id,
        task = if (p.task.isEmpty()) null else Lead(p.task + t?.let { " · " + it.title }.orEmpty(), Place.Task(p.task)),
        ticket = ticketLine(s, p.id, p.task),
        title = p.title,
        badge = Names.badge(p),
        name = name + " · " + Names.branches(p.base, p.head),
        baseWarning = p.baseWarning,
        reviewers = if (p.reviewers.isEmpty()) "" else "Reviewers: " + s.reviewers(p),
        bots = botsLine(p),
        siblings = if (siblings.size < 2) emptyList() else siblings.map { Sibling(it.id, it.kind.replaceFirstChar { c -> c.uppercase() }, it.repo, Names.badge(it), it.id == id) },
        publish = Publish.of(p),
        plaque = if (assistant) plaque(s, p, t, now) else null,
        turn = Turn.of(if (assistant) "idle" else v.turn),
        turnText = if (assistant) "" else Turn.line(v, now) + if (v.mergeBlock.isEmpty()) "" else " · " + v.mergeBlock,
        wrong = v.turn == "problem",
        askFix = if (assistant || failed.isEmpty() || p.task.isEmpty()) {
            null
        } else {
            val what = failed.joinToString("; ") { "the check “${it.name}” fails" + if (it.detail.isEmpty()) "" else ": " + it.detail }
            Offer("Ask the assistant to fix it", primary = false, action = Action("task.message", task = p.task, text = "On $name $what Find the cause and fix it."), done = "Sent to the assistant")
        },
        onlyLocal = onlyLocal,
        hostLink = HostLink.of(p.link, p.host),
        askReview = if (p.number > 0 && p.state != "draft" && p.state != "merged") reviewAsk(s, p) else null,
        tests = if (p.task.isEmpty()) null else testsTab(s, p, t, now),
    )
    val files = (changes as? Changes.Files)?.files
    if (assistant && files.isNullOrEmpty()) return head.copy(bare = true)

    val tests = t?.let { Names.tests[it.tests] }
    val notes = s.lineNotes.filter { it.pr == id }
    val threads = s.reviewerThreads.filter { it.pr == id }
    // open comments in the order of the code: file by file as the changes list them, line by line
    val order = files.orEmpty().map { it.name }
    fun onShownLine(th: ReviewerThread) = th.line > 0 && files.orEmpty().any { f -> f.name == th.file && f.lines.any { it.kind != "del" && it.new == th.line } }
    val open = threads.filter { it.status == "open" }.sortedWith(compareBy({ order.indexOf(it.file).let { i -> if (i < 0) Int.MAX_VALUE else i } }, { it.line }))
    // What is settled (a resolved note, a reviewer's comment that got its answer) stays out of the code until the owner asks for it.
    val settledNotes = notes.count { it.status == "resolved" }
    val settledThreads = threads.count { it.status != "open" }
    val settled = settledNotes + settledThreads

    // a local branch, or new commits of a published one
    fun toApprove(x: PullRequest) = x.state == "ready" || x.unpublished == "ready"
    val ready = siblings.filter(::toApprove)
    val unfixed = siblings.sumOf { s.derived.prs[it.id]?.unfixedNotes ?: 0 }
    val approves = toApprove(p) && !p.approved && p.task.isNotEmpty()
    // a published pull request has its actions in one row under the title; a local branch keeps its ways at the bottom
    val testing = Testing.of(p.id, p.number, p.state, p.testing, p.tested, now)
    val top = s.pullActions(p, now, listOfNotNull(rerunning(p), testing?.offer))
    val ways = if (p.number == 0) listOfNotNull(s.merging(p)) + s.fixingConflict(p, now) else emptyList()

    return head.copy(
        actionNotes = top.notes + listOfNotNull(testing?.running?.takeIf { it.isNotEmpty() }),
        actions = top.offers,
        testing = testing,
        checksRunning = p.rerunning || p.checksState == "running",
        description = p.description,
        commits = p.commits.ifEmpty { p.history }.map {
            CommitLine(it.hash, it.title, (if (it.unpushed) "not pushed · " else "") + listOf(it.author, if (it.time.isEmpty()) "" else Words.ago(it.time, now)).filter { w -> w.isNotEmpty() }.joinToString(" · "), it.unpushed, it.link)
        },
        commitsTitle = commitCount(p),
        commitsNote = toPushLine(p.toPush),
        commitsMore = if (p.commits.isEmpty() && p.historyCount > p.history.size) "The latest ${p.history.size} are shown." else "",
        asked = Asked.of(s, p, now),
        checks = p.checks.map {
            CheckRow(Names.checkGlyphs[it.state] ?: "○", it.name, checkWords[it.state] ?: it.state, failed = it.state == "fail", why = if (it.state == "fail") it.detail else "")
        },
        checksEmpty = when {
            p.checks.isNotEmpty() -> ""
            onlyLocal -> "They start when it is published."
            else -> "No checks ran on the code host."
        },
        checksNote = when {
            p.rerunning -> "asked to run again"
            failed.isNotEmpty() -> "${failed.size} failing"
            p.checks.any { it.state == "running" } -> "running"
            p.checks.isNotEmpty() -> "all passed"
            onlyLocal -> "start when it is published"
            p.checksState == "unknown" -> "not readable with this token"
            else -> "none ran"
        },
        checksWrong = failed.isNotEmpty() && !p.rerunning,
        testsLine = tests,
        testsFailed = t?.tests == "failed",
        openThreads = open.map { ThreadLine(it.id, it.file, s.person(it.person) + ": " + it.text, it.line, onShownLine(it), HostLink.of(it.link, p.host)) },
        commentsLine = when (open.size) {
            0 -> ""
            1 -> "1 open comment · waiting for your reply"
            else -> "${open.size} open comments · waiting for your reply"
        },
        commentCounts = open.groupingBy { it.file }.eachCount(),
        hint = "Tap any line to comment on it. The assistant answers under the line.".takeIf { !files.isNullOrEmpty() && onlyLocal && notes.isEmpty() },
        settled = if (settled == 0) {
            ""
        } else {
            listOfNotNull("$settledNotes resolved".takeIf { settledNotes > 0 }, "$settledThreads answered".takeIf { settledThreads > 0 }).joinToString(" and ") +
                (if (settled == 1) " comment is " else " comments are ") + if (showSettled) "shown." else "hidden."
        },
        settledButton = when {
            settled == 0 -> ""
            showSettled -> if (settled == 1) "Hide it" else "Hide them"
            else -> if (settled == 1) "Show it" else "Show them"
        },
        noCode = when {
            changes == Changes.Failed -> "The changes could not be loaded."
            files == null || files.isNotEmpty() -> null
            p.state == "draft" && !p.yours -> "The assistant has not written anything here yet. The changes appear as soon as it has."
            else -> "This pull request has no changes to show."
        },
        files = files.orEmpty(),
        // a link to one comment shows it whatever its state
        threads = threads.filter { showSettled || it.status == "open" || it.id == thread }.map { threadBox(it, s, p, there, now) },
        notes = notes.filter { showSettled || it.status != "resolved" }.map { noteBox(it, now) },
        editor = editor(p, own, there),
        bottomNotes = listOfNotNull(
            when (unfixed) {
                0 -> null
                1 -> "The assistant is still fixing one note."
                else -> "The assistant is still fixing $unfixed notes."
            },
            "You approved this; the command to publish it is above.".takeIf { toApprove(p) && p.approved },
            toPushLine(p.toPush).ifEmpty { null },
        ) + ways.filterIsInstance<WayOn.Note>().map { it.text },
        offers = listOfNotNull(if (approves) approval(p, ready) else null) + ways.filterIsInstance<WayOn.Button>().map { it.offer },
        approveDisabled = approves && unfixed > 0,
    )
}

/**
 * What a comment on a line can become, both always, the button saying where the words go: a comment posted on the code host, or a question
 * the assistant answers under the line, task or not. On a local branch only the assistant can answer yet, so asking it comes first.
 */
private fun editor(p: PullRequest, own: Boolean, there: String): Editor {
    if (p.number == 0) {
        return Editor(
            placeholder = PLACEHOLDER,
            discuss = ASK,
            // with one's own data the owner publishes the branch, so nothing can wait to be posted with it
            comment = if (own) "Post on $there" else "Post on $there with the branch",
            commentDone = if (own) null else "Kept. It is posted when you publish this branch",
            notYet = if (own) "This branch is not published yet. Publish it first, then post your comment on $there." else "",
            onlyLocal = true,
            task = p.task,
            first = ASK,
        )
    }
    return Editor(
        placeholder = PLACEHOLDER,
        discuss = ASK,
        comment = "Post on $there",
        commentDone = if (own) "Your comment is posted" else null,
        there = there,
        task = p.task,
        first = "Post on $there",
    )
}

private const val ASK = "Ask the assistant"
private const val PLACEHOLDER = "Your comment, or a question for the assistant"

/** The owner's yes to what is ready. The app publishes nothing, with the test data as with one's own: the yes is recorded and the command to push is handed over. */
private fun approval(p: PullRequest, ready: List<PullRequest>): Offer {
    val lines = listOf("The app pushes nothing. After your yes you get the exact command to publish the branch yourself.") +
        ready.map { "• ${it.title} — ${it.repo}, ${Names.branches(it.base, it.head)}" }
    return Offer("Approve", confirm = Confirm("Approve these changes?", lines, yes = "Approve"), action = Action("task.approve", task = p.task), then = Place.Task(p.task))
}

/**
 * One plaque that says the assistant has it and what exactly happens now:
 * the running agent, a question it waits on, or its place in the queue.
 */
private fun plaque(s: Snapshot, p: PullRequest, t: WorkTask?, now: Instant): Plaque {
    s.agents.firstOrNull { it.task == p.task }?.let { return Plaque("The assistant is working on this", it.text + " · " + Words.span(it.since, now)) }
    s.questions.firstOrNull { it.task == p.task && it.status == "open" }?.let { return Plaque("The assistant waits for your answer", it.text, answer = true) }
    s.queue.firstOrNull { it.task == p.task }?.let { return Plaque("The assistant has this in its queue", it.text) }
    val last = t?.steps?.lastOrNull()
    return Plaque("The assistant has not finished this", last?.let { "Last: ${it.text} · ${Words.ago(it.time, now)}" } ?: "Nothing is running for it right now.")
}

private fun threadBox(th: ReviewerThread, s: Snapshot, p: PullRequest, there: String, now: Instant): ThreadBox {
    val own = s.isOwn
    val who = s.person(th.person)
    val box = ThreadBox(
        th.id, th.file, th.line, who, Words.ago(th.time, now), th.text,
        earlier = th.earlier.map { AskedComment(s.person(it.person), Words.ago(it.time, now), it.text.trim()) },
        publishLines = listOf("It will be posted in the thread on $there, under your name."), publishDone = if (own) "Your reply is posted" else null,
    )
    if (th.status != "open") {
        return box.copy(
            closed = when (th.status) {
                "published" -> "You published: " + th.ownerReply
                "skipped" -> "You decided not to reply."
                else -> "You already replied: " + th.ownerReply
            },
        )
    }
    val open = box.copy(open = true, placeholder = "Your reply to $who")
    if (th.draftReply.isNotEmpty()) {
        if (th.fixPending) {
            return open.copy(
                draft = th.draftReply, draftNote = "The assistant drafted this reply · fix not pushed yet", canSkip = true, pushFix = true,
                publishLines = listOf("The fix is pushed to ${p.head.ifEmpty { "the pull request's branch" }}, then the reply is posted on $there, under your name."),
                publishDone = if (own) "The fix is pushed and your reply is posted" else null,
            )
        }
        return open.copy(draft = th.draftReply, draftNote = "The assistant drafted this reply:", canSkip = true)
    }
    return open.copy(
        replyLabel = "Reply", canHand = p.task.isNotEmpty(), canSkip = true,
        skipDone = "Left unanswered until somebody writes there again",
    )
}

private fun noteBox(n: LineNote, now: Instant): NoteBox {
    val box = NoteBox(n.id, n.file, n.line, n.side, n.text)
    if (n.status == "posted" || n.status == "waiting") { // the owner's own comment for colleagues, not a note for the assistant
        return box.copy(forReviewers = "For reviewers · ${noteStates[n.status] ?: n.status} · ${Words.ago(n.time, now)}")
    }
    val said = n.messages.ifEmpty { listOf(Message("owner", n.text, n.time)) }
    return box.copy(
        said = said.map { NoteBox.Said(it.from == "owner", if (it.from == "owner") "You" else "Assistant", Words.ago(it.time, now), it.text) },
        answering = n.status == "new",
        resolved = n.status == "resolved",
        short = if (n.text.firstSigns(90) == n.text) n.text else n.text.firstSigns(90) + "…",
    )
}

/** The way to the same thing on its code host. */
data class HostLink(val label: String, val url: String) {
    companion object {
        fun of(url: String, host: String) = if (url.startsWith("https://")) HostLink("Open on " + host.ifEmpty { "the code host" }, url) else null
    }
}

/**
 * Asks people for a review of a published pull request, under the owner's name.
 *
 * @property known people who reviewed in this repository before, at most eight; a tap adds one.
 */
data class ReviewAsk(
    val pr: String,
    val button: String,
    val about: String,
    val label: String,
    val placeholder: String,
    val known: List<Pair<String, String>>,
    val note: String,
) {
    /** The box with [who] added at its end. */
    fun add(text: String, who: String) = (text.trim() + " " + who).trim()

    /** Null while nobody is named. */
    fun action(text: String): Action? = text.trim().ifEmpty { null }?.let { Action("pr.addReviewers", pr = pr, text = it) }

    companion object {
        const val TITLE = "Ask for a review"
        const val KNOWN = "Reviewed here before:"
        const val YES = "Ask them"
        const val DONE = "Asked for a review"
        const val MOST = 8
    }
}

fun reviewAsk(s: Snapshot, p: PullRequest): ReviewAsk {
    val own = s.isOwn
    val there = Names.codeHost(p.host)
    val known = s.pullRequests.filter { it.repo == p.repo }.flatMap { x -> x.reviewers.map { it.person } }.distinct()
        .filter { who -> p.reviewers.none { it.person == who && it.verdict == "silent" } }.take(ReviewAsk.MOST)
    return ReviewAsk(
        p.id,
        if (p.reviewers.isNotEmpty()) "Ask someone else" else "Ask for a review",
        p.title + " — " + Names.pullRequest(p),
        if (own) "Their logins on $there" else "Who should review it",
        if (own) "Logins, separated by spaces" else "First names or logins",
        known.map { it to s.person(it) },
        "They are asked under your name. Nobody is guessed: a name $there does not know is refused.",
    )
}

/** The tests of a pull request: on the code host, the assistant's own, and clicked through in the app. */
data class TestsTab(
    val checks: List<CheckRow>,
    val checksEmpty: String? = null,
    val own: String? = null,
    val ownFailed: Boolean = false,
    val ownNotes: List<String> = emptyList(),
    val ownEmpty: String? = null,
    val scenarios: List<ScenarioRow> = emptyList(),
    val scenariosEmpty: String? = null,
) {
    companion object {
        const val CHANGES = "Changes"
        const val TESTS = "Tests"
        const val CHECKS = "Checks on the code host"
        const val OWN = "The assistant's own tests"
        const val CLICKED = "Clicked through in the app"
    }
}

/**
 * One scenario and its last run.
 *
 * @property glyph ✓, ✕, ● or ○; [failed] draws it red, [passed] green.
 * @property last "passed 2 hours ago", or "not run yet".
 */
data class ScenarioRow(
    val id: String,
    val title: String,
    val glyph: String,
    val passed: Boolean,
    val failed: Boolean,
    val meta: List<String>,
    val error: String? = null,
    val steps: List<String>,
    val expected: List<String>,
    val lastSteps: List<UiScenario.Done> = emptyList(),
) {
    companion object {
        const val FOLD = "Steps and what to expect"
        const val EXPECTED = "Expected:"
        const val LAST = "The last run:"
    }
}

private val runs = mapOf(
    "passed" to Triple("✓", "ok", "passed"), "failed" to Triple("✕", "fail", "failed"),
    "running" to Triple("●", "running", "is being recorded since"), "signin" to Triple("○", "fail", "stopped at a sign-in page"),
)

fun scenarioRow(sc: UiScenario, now: java.time.Instant): ScenarioRow {
    val last = sc.runs.maxByOrNull { Words.instant(it.started) ?: java.time.Instant.MIN }
    val (glyph, tone, word) = if (last == null) Triple("○", "muted", "not run yet") else runs[last.status] ?: Triple("○", "muted", last.status)
    return ScenarioRow(
        sc.id, sc.title, glyph, tone == "ok", tone == "fail",
        listOf(if (last != null) "$word ${Words.ago(last.started, now)}" else word, sc.target, sc.reason).filter { it.isNotEmpty() },
        last?.error?.ifEmpty { null }, sc.steps, sc.expected, last?.steps.orEmpty(),
    )
}

fun testsTab(s: Snapshot, p: PullRequest, t: WorkTask?, now: java.time.Instant): TestsTab {
    val scenarios = s.uiScenarios[p.task].orEmpty()
    val own = t?.let { Names.tests[it.tests] }
    return TestsTab(
        p.checks.map { CheckRow(Names.checkGlyphs[it.state] ?: "○", it.name, checkWords[it.state] ?: it.state, failed = it.state == "fail", why = if (it.state == "fail") it.detail else "") },
        if (p.checks.isNotEmpty()) null else if (p.number > 0) "No checks ran for this pull request." else "They start when the pull request is published.",
        own, t?.tests == "failed", if (own != null) t?.notes.orEmpty() else emptyList(),
        if (own == null) "The assistant has not run tests for this task yet." else null,
        scenarios.map { scenarioRow(it, now) },
        if (scenarios.isEmpty()) "No scenarios for this task yet." else null,
    )
}

/**
 * What automation accounts approved or asked for, in one quiet line: no
 * person's review, so never "Approved". Empty when no bot said either.
 */
fun botsLine(p: PullRequest): String {
    val said = p.bots.filter { it.verdict == "approved" || it.verdict == "changes" }
    if (said.isEmpty()) return ""
    return "Bots: " + said.joinToString(", ") { it.person + if (it.verdict == "approved") " approved" else " asked for changes" } + " · not a person's review"
}
