// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The projects and one project's page, in the words of the browser client:
// how far each project is, its tasks by stage or by whose turn it is, who the
// owner waits for, and the overview the assistant wrote.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.JsonObject
import java.net.URLDecoder
import java.time.Duration
import java.time.Instant
import java.time.ZoneId

/**
 * @property title "My projects" when some are starred, "Projects" when all are shown, "All projects" for the full list.
 * @property others the starred ones are shown: the way to the others is offered.
 * @property quiet the projects with no task and no overview, behind a "+N quiet" fold.
 * @property hidden the projects the owner put away, behind a "Hidden (N)" fold, each with its way back.
 */
data class ProjectsPage(
    val title: String = "Projects",
    val others: Boolean = false,
    val nothing: String? = null,
    val cards: List<ProjectCard> = emptyList(),
    val quiet: List<ProjectCard> = emptyList(),
    val hidden: List<HiddenRow> = emptyList(),
) {
    val quietFold get() = "+${quiet.size} quiet"
    val hiddenFold get() = "Hidden (${hidden.size})"

    /** A project put away, and what brings it back. */
    data class HiddenRow(val id: String, val name: String, val show: Action, val done: String) {
        val button get() = SHOW
    }

    companion object {
        const val SHOW = "Show"
    }
}

/** A project with no task and no overview is quiet: it waits behind a fold, out of the way. One the owner's documents tell of is not. */
fun Snapshot.isQuiet(p: Project): Boolean {
    val g = derived.projects[p.id] ?: Progress()
    return p.brief == null && !p.briefWriting && p.known == null && g.done + g.inReview + g.inProgress + g.notStarted == 0
}

/**
 * @property waiting "4 waiting for you", or that nothing does.
 * @property parts tasks done, in review, in progress and not started: the bar.
 * @property star what pressing the star sends.
 */
data class ProjectCard(
    val id: String,
    val name: String,
    val focus: String = "",
    val waiting: String = "",
    val waits: Boolean = false,
    val parts: List<Int> = emptyList(),
    val progress: String = "",
    val meeting: String = "",
    val starred: Boolean = false,
    val star: Action,
)

/** The starred projects, or all of them while none is starred; with `all`, every project in short. */
fun projectsPage(s: Snapshot, all: Boolean = false, zone: ZoneId = ZoneId.systemDefault()): ProjectsPage {
    val starred = s.projects.filter { it.id in s.settings.favourites }
    val shown = if (all || starred.isEmpty()) s.projects else starred // nothing starred yet: show them all rather than an empty page
    val card = { p: Project ->
        val g = s.derived.projects[p.id] ?: Progress()
        val card = ProjectCard(p.id, p.name, starred = p.id in s.settings.favourites, star = s.starring(p.id))
        if (all) {
            card.copy(waiting = "${g.done + g.inReview + g.inProgress + g.notStarted} tasks · ${g.mine} waiting for you")
        } else {
            card.copy(
                focus = p.focus,
                waits = g.mine > 0,
                waiting = if (g.mine > 0) "${g.mine} waiting for you" else "Nothing waits for you",
                parts = listOf(g.done, g.inReview, g.inProgress, g.notStarted),
                progress = "${g.done} done · ${g.inReview} in review · ${g.inProgress} in progress · ${g.notStarted} not started",
                meeting = p.nextMeeting?.let { "${it.text} · ${Words.day(it.time, zone)}" }.orEmpty(),
            )
        }
    }
    return ProjectsPage(
        title = if (all) "All projects" else if (starred.isEmpty()) "Projects" else "My projects",
        others = !all && starred.isNotEmpty(),
        nothing = "No projects yet.".takeIf { shown.isEmpty() },
        cards = (if (all) shown else shown.filterNot { s.isQuiet(it) }).map(card),
        quiet = if (all) emptyList() else shown.filter { s.isQuiet(it) }.map(card),
        hidden = if (all) emptyList() else s.hiddenProjects.map { ProjectsPage.HiddenRow(it.id, it.name, Action("pick.set", scope = "shown", id = it.id, mode = "other"), it.name + " is shown again") },
    )
}

/** Puts a project among the favourites, or takes it out. */
fun Snapshot.starring(id: String): Action {
    val now = settings.favourites
    return Action("settings.update", settings = Action.Change(favourites = if (id in now) now - id else now + id))
}

/**
 * @property facts the next meeting and how many notes there are.
 * @property board the tasks by the stage they stand in; a stage with no task is left out.
 * @property list the tasks by whose turn it is, what needs the owner first.
 * @property hasOverview the overview the assistant wrote can be shown at all; [overview] is it, when it is written.
 * @property add the action a new task is added with; its text is what the owner wrote.
 */
data class ProjectPage(
    val id: String,
    val name: String,
    val starred: Boolean = false,
    val star: Action,
    val focus: String = "",
    val deadline: Deadline? = null,
    val facts: List<String> = emptyList(),
    val board: List<Column> = emptyList(),
    val list: List<Group> = emptyList(),
    val noTasks: String? = null,
    val hasOverview: Boolean = false,
    val overview: Overview? = null,
    val noOverview: String = "",
    val waiting: List<WaitRow> = emptyList(),
    val decisions: List<String> = emptyList(),
    val documents: List<DocRow> = emptyList(),
    val add: Action,
    /** Asks the assistant for a document about the project; null where the web has no such button. */
    val writeDocument: DocumentAsk? = null,
    /** "Write overview", or "Refresh" once one is written; empty while it is being written. */
    val overviewButton: String = "",
    /** The assistant is reading the project to write its overview. */
    val overviewWriting: Boolean = false,
    /** Why the last overview could not be written, in one quiet line. */
    val overviewError: String = "",
    /** Puts the project away: it leaves every page and is not proposed again. */
    val hide: Action? = null,
    /** The project's own note among the owner's notes, quietly; null when there is none to show or choose. */
    val ownNote: OwnNoteLine? = null,
    /** Where the project was found, said quietly; null when nothing says. */
    val source: Source? = null,
) {
    /**
     * [label] is "Note: projects/shop.md", opened in place to [text]; empty while the owner has to
     * pick one of [choices]. [free] leaves the choice to the app again.
     */
    data class OwnNoteLine(val label: String, val text: String, val choices: List<Choice> = emptyList(), val free: Choice? = null)

    /** One note the owner may choose; [on] is the one chosen now. */
    data class Choice(val label: String, val on: Boolean, val action: Action)

    /**
     * @property from "From the tracker · a document: notes/x.md".
     * @property goal what the document says it is for, when the page does not say it already.
     * @property people "People: …", or empty.
     * @property tickets the tickets the document links to it; one the app has opens its task.
     */
    data class Source(val from: String, val goal: String = "", val people: String = "", val tickets: List<Ticket> = emptyList())

    data class Ticket(val key: String, val to: Place? = null)

    /** Asks the assistant to read the project and write its overview, with the model picked; it only reads. */
    fun writeOverview(picker: Picker = Picker()) = picker.apply(Action("project.overview", scope = id))

    /** `soon`: two weeks away or closer. */
    data class Deadline(val date: String, val what: String, val left: String, val soon: Boolean)

    data class Column(val name: String, val cards: List<BoardCard>)

    /**
     * On the board a task is its key and its name; a mark only where something is wrong or waits for the owner.
     *
     * @property says what the mark says, for those who cannot see it.
     */
    /** [age]: when something last happened to the task, said quietly ("2 hours ago"). */
    data class BoardCard(val key: String, val title: String, val mark: String = "", val says: String = "", val wrong: Boolean = false, val pulls: TaskPullList? = null, val age: String = "")

    data class Group(val turn: Turn, val rows: List<Row>)

    /** `stage` is the stage the task is at; empty before it was started. */
    /** [age]: when something last happened, only where [text] does not already say how long it waits. */
    data class Row(val key: String, val title: String, val stage: String = "", val text: String = "", val age: String = "")

    data class Overview(
        val about: String = "",
        val ownerPart: String = "",
        val blockers: List<WaitRow> = emptyList(),
        val needs: List<Need> = emptyList(),
        val areas: List<Area> = emptyList(),
        val decisions: List<String> = emptyList(),
        val written: String = "",
    )

    /** `who` is "Mira Okafor is waiting". */
    data class Need(val text: String, val who: String = "", val to: Place? = null)

    data class Area(val name: String, val parts: List<Part>)

    /** `text` is "Pay without hunting for the wallet · in review". */
    data class Part(val name: String, val text: String)

    /**
     * @property to a note of the project, read in the app.
     * @property link a document elsewhere; only a secure address is ever opened.
     */
    data class DocRow(val id: String, val title: String, val note: String = "", val to: Place? = null, val link: String? = null, val writing: Boolean = false)

    companion object {
        /** Said among the facts while the tracker is read again. */
        const val READING_TRACKER = "Reading the tracker…"
        const val NEW_TASK = "New task"
        const val NEW_TASK_PLACEHOLDER = "What should be done? The first line becomes the title."
        const val NEW_TASK_NOTE = "Nothing starts yet: you start it from the task, and the assistant begins with a plan."
        const val WRITE_OVERVIEW = "Write overview"
        const val REFRESH = "Refresh"
        const val WRITING_OVERVIEW = "Writing the overview…"
        const val OVERVIEW_DONE = "The assistant is reading the project. Nothing is changed"
        const val HIDE = "Hide project"
        const val HIDDEN = " is hidden. Projects shows it again"

        /** The page of the app an address of the browser client names, as far as the app has it. */
        fun place(address: String): Place? {
            val parts = address.split("/").filter { it.isNotEmpty() }
            if (parts.size < 3 || parts[0] != "#") return null
            return when (parts[1]) {
                "task" -> if (parts.getOrNull(3) == "chat") Place.Chat(parts[2]) else Place.Task(parts[2])
                "changes" -> Place.Changes(unescaped(parts[2]))
                "review" -> Place.Review(unescaped(parts[2]))
                "project" -> Place.Project(parts[2])
                else -> null
            }
        }

        /** "%23" as "#"; a text that is not written that way stays as it is. */
        private fun unescaped(text: String) = try {
            URLDecoder.decode(text.replace("+", "%2B"), Charsets.UTF_8)
        } catch (e: IllegalArgumentException) {
            text
        }
    }
}

/**
 * Someone the owner waits for: who, about what, and the way to remind them in one's own words.
 *
 * @property meta for how long, or when they were last reminded.
 * @property to the task it is about, when there is one.
 * @property start what the reminder starts with; the owner changes it as they like.
 * @property action the reminder without its words.
 */
data class WaitRow(
    val who: String,
    val name: String,
    val about: String,
    val meta: String = "",
    val button: String = "Remind",
    val to: Place? = null,
    val start: String = "",
    val placeholder: String = "",
    val note: String = "",
    val action: Action,
    val done: String = "",
)

private val listOrder = listOf("mine", "problem", "assistant", "decision", "colleagues", "idle", "not_started")
private val soonWithin = Duration.ofDays(14)

/** Null when the project is not there any more. */
fun projectPage(s: Snapshot, id: String, now: Instant, zone: ZoneId = ZoneId.systemDefault()): ProjectPage? {
    val p = s.projects.firstOrNull { it.id == id } ?: return null
    val tasks = newestFirst(s.tasks.filter { it.project == id }, s) // the newest on top

    fun view(t: WorkTask) = s.derived.tasks[t.key] ?: TurnView()

    fun wait(who: String, name: String, about: String, reminded: String, meta: String, to: Place?): WaitRow {
        val first = name.split(" ").firstOrNull { it.isNotEmpty() } ?: name
        return WaitRow(
            who, name, about, meta = if (reminded.isEmpty()) meta else "reminded " + Words.ago(reminded, now),
            button = if (reminded.isEmpty()) "Remind" else "Remind again", to = to,
            start = "Hi $first, a reminder: $about. Is there any news?", placeholder = "Your reminder to $first",
            note = "Goes to $first as your own message.", action = Action("remind", id = who, scope = id, about = about),
            done = if (s.isDemo) "With the test data nothing is really sent" else "The reminder is sent",
        )
    }

    val hasOverview = !s.isOwn || p.brief != null || p.briefWriting // one's own projects have no overview until one is asked for; documents can be asked for in both
    return ProjectPage(
        id = id,
        name = p.name,
        starred = id in s.settings.favourites,
        star = s.starring(id),
        focus = p.focus,
        source = source(s, p),
        deadline = p.brief?.deadline?.let { d ->
            Words.instant(d.time)?.let { ProjectPage.Deadline(Words.day(d.time, zone), d.text, Words.ago(d.time, now), soon = Duration.between(now, it) <= soonWithin) }
        },
        facts = listOfNotNull(p.nextMeeting?.let { "${it.text} · ${Words.day(it.time, zone)}" }, "${p.notes.size} knowledge notes".takeIf { p.notes.isNotEmpty() }, ProjectPage.READING_TRACKER.takeIf { s.reading.tracker }),
        board = (listOf("Not started") + s.stages.drop(1)).mapIndexedNotNull { i, name ->
            val cards = tasks.filter { view(it).column == i }.map { t ->
                val v = view(t)
                val wrong = if (v.turn == "problem") v.text else v.problem
                when {
                    wrong.isNotEmpty() -> ProjectPage.BoardCard(t.key, t.title, mark = "▲", says = wrong, wrong = true)
                    v.turn == "mine" -> ProjectPage.BoardCard(t.key, t.title, mark = "●", says = "Your turn: " + v.text)
                    else -> ProjectPage.BoardCard(t.key, t.title)
                }.copy(pulls = boardPulls(s, t.key), age = if (v.latest.isEmpty()) "" else Words.ago(v.latest, now))
            }
            if (cards.isEmpty()) null else ProjectPage.Column(name, cards)
        },
        list = listOrder.mapNotNull { turn ->
            val rows = tasks.filter { view(it).turn == turn }.map { t ->
                val v = view(t)
                ProjectPage.Row(
                    t.key, t.title, stage = if (t.started) s.stages.getOrNull(t.stage).orEmpty() else "",
                    text = v.text + if (v.since.isEmpty()) "" else " · " + Words.span(v.since, now),
                    age = if (v.latest.isEmpty() || v.since.isNotEmpty()) "" else Words.ago(v.latest, now), // one time a row
                )
            }
            if (rows.isEmpty()) null else ProjectPage.Group(Turn.of(turn), rows)
        },
        noTasks = "No tasks yet. Write the first one: say what should be done, in your own words.".takeIf { tasks.isEmpty() },
        hasOverview = hasOverview,
        overview = p.brief?.let { b ->
            ProjectPage.Overview(
                about = b.about, ownerPart = b.ownerPart,
                blockers = b.blockers.map { wait(it.who, it.who, it.text, it.reminded, if (it.since.isEmpty()) "" else "since " + Words.day(it.since, zone), null) },
                needs = b.needs.map { ProjectPage.Need(it.text, if (it.who.isEmpty()) "" else it.who + " is waiting", ProjectPage.place(it.place)) },
                areas = b.areas.map { a -> ProjectPage.Area(a.name, a.parts.map { ProjectPage.Part(it.name, it.what + " · " + it.state.replace("_", " ")) }) },
                decisions = b.decisions.map { it.text + (if (it.reason.isEmpty()) "" else " — " + it.reason) + if (it.source.isEmpty()) "" else " · " + it.source },
                written = "Written " + Words.ago(b.generatedAt, now),
            )
        },
        noOverview = when {
            p.brief != null || p.briefWriting -> ""
            p.notes.isEmpty() -> "No overview yet. With your agents connected, one can be written from this project's tasks."
            else -> "No overview has been written yet."
        },
        waiting = s.waitingAnswers.filter { it.project == id }.map { w ->
            wait(
                w.person, s.person(w.person), w.about, w.reminded,
                meta = (if (w.task.isEmpty()) "" else w.task + " · ") + Words.span(w.since, now) + " · " + if (w.sent) "asked" else "not asked yet",
                to = if (w.task.isEmpty()) null else Place.Task(w.task),
            )
        },
        decisions = p.decisionsThisWeek.take(3).map { it.text + if (it.source.isEmpty()) "" else " · " + it.source },
        // one list of what there is to read, whatever the source, as the server gathers it; a note being written says so
        documents = p.documents.map { d ->
            val about = listOf(Document.kindWord(d.kind), d.task, if (d.date.isEmpty()) "" else Words.day(d.date, zone)).filter { it.isNotEmpty() }.joinToString(" · ")
            ProjectPage.DocRow("doc:" + d.link, d.name, note = about, to = placeOf(d.link), link = d.link.takeIf { it.startsWith("https://") })
        } + p.notes.filter { it.writing }.map { n -> ProjectPage.DocRow("note:" + n.id, n.title, note = "the assistant is writing it…", writing = true) },
        add = Action("task.add", scope = id),
        writeDocument = DocumentAsk(id), // a document can be asked for with one's own data too
        overviewButton = when {
            p.briefWriting -> ""
            p.brief != null -> ProjectPage.REFRESH
            else -> ProjectPage.WRITE_OVERVIEW
        },
        overviewWriting = p.briefWriting,
        overviewError = p.briefError,
        hide = Action("pick.set", scope = "shown", id = id, mode = "hidden"),
        ownNote = p.own?.let { ownNoteLine(id, it) },
    )
}

/** The words for letting the app find a project's note again. */
const val LET_APP_FIND = "Let the app find it"

/**
 * A project's own note as its page shows it. The choices are offered while the owner has to choose,
 * once the owner chose, and when several notes could be it.
 */
internal fun ownNoteLine(project: String, n: OwnNote): ProjectPage.OwnNoteLine? {
    if (n.path.isEmpty() && n.choices.isEmpty()) return null
    fun choose(path: String) = Action("project.note", scope = project, text = path)
    val offered = if (n.path.isEmpty() || n.chosen || n.choices.size > 1) n.choices else emptyList()
    return ProjectPage.OwnNoteLine(
        label = if (n.path.isEmpty()) "" else "Note: " + notePath(n.path),
        text = n.text,
        choices = offered.map { ProjectPage.Choice(it, it == n.path, choose(it)) },
        free = if (n.chosen) ProjectPage.Choice(LET_APP_FIND, false, choose("")) else null,
    )
}

/** A note's path without its archive's name in front: "projects/shop.md". */
internal fun notePath(path: String): String = if (path.count { it == '/' } >= 2) path.substringAfter('/') else path

/** The owner's notes that went with the assistant's request, in one quiet line; empty for none. */
fun notesWent(paths: List<String>): String = if (paths.isEmpty()) "" else "With your notes: " + paths.joinToString(", ")

/** A note of a project as the server gives it at `api/note`. */
data class NoteText(val title: String = "", val updated: String = "", val markdown: String = "") {
    companion object {
        /** Null for an answer that holds no note. */
        internal fun of(o: JsonObject): NoteText? = if ("markdown" in o) NoteText(o.text("title"), o.text("updated"), o.text("markdown")) else null
    }
}

/** A note of a project, as far as the phone has it. */
sealed interface NoteRead {
    data object Opening : NoteRead

    data object Failed : NoteRead

    data class Text(val note: NoteText) : NoteRead
}

/** Where a project was found: the tracker, a document of the owner's, or both; then what the document tells that the page does not. */
private fun source(s: Snapshot, p: Project): ProjectPage.Source? {
    val k = p.known
    if (p.from.isEmpty() && k == null) return null
    val parts = listOfNotNull(
        "the tracker".takeIf { "tracker" in p.from },
        (if (k?.file.isNullOrEmpty()) "a document" else "a document: ${k!!.file}").takeIf { "document" in p.from || k != null },
    )
    return ProjectPage.Source(
        from = "From " + parts.joinToString(" · "),
        goal = k?.goal.orEmpty().takeIf { it != p.focus }.orEmpty(),
        people = k?.people.orEmpty().takeIf { it.isNotEmpty() }?.let { "People: " + it.joinToString(", ") }.orEmpty(),
        tickets = k?.tickets.orEmpty().map { key -> ProjectPage.Ticket(key, Place.Task(key).takeIf { s.tasks.any { t -> t.key == key } }) },
    )
}
