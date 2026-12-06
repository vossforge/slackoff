// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the server says at one moment: the facts, and what its rules made of
// them. Only what the app shows is read. A field that is missing, null or of
// another shape is taken as empty, so a newer server never breaks the app.

package com.vossforge.slackoff.model

import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put

data class Snapshot(
    val fetchedAt: String = "",
    val people: List<Person> = emptyList(),
    val tasks: List<WorkTask> = emptyList(),
    val pullRequests: List<PullRequest> = emptyList(),
    /** The owner's pull requests closed from the app lately, newest first, each with why. */
    val closedPulls: List<PullRequest> = emptyList(),
    val reviewerThreads: List<ReviewerThread> = emptyList(),
    val questions: List<Question> = emptyList(),
    val outgoingMessages: List<OutgoingMessage> = emptyList(),
    val reviewRequests: List<ReviewRequest> = emptyList(),
    /** The reviews asked of the owner could not be read this time, in words; empty when they were. */
    val askedMissing: String = "",
    val chat: Chat = Chat(),
    val settings: Settings = Settings(),
    val capabilities: List<Capability> = emptyList(),
    val derived: Derived = Derived(),
    val app: AppInfo = AppInfo(),
    /** The stages a task goes through, in order, as the server names them. */
    val stages: List<String> = emptyList(),
    val projects: List<Project> = emptyList(),
    /** The projects the owner put away: shown nowhere but in the list they are brought back from. */
    val hiddenProjects: List<HiddenProject> = emptyList(),
    /** What the owner wrote under lines of code: notes for the assistant, comments for colleagues. */
    val lineNotes: List<LineNote> = emptyList(),
    val repositories: List<Repository> = emptyList(),
    /** What the assistant works on right now, and what it will take up next. */
    val agents: List<Agent> = emptyList(),
    val queue: List<Queued> = emptyList(),
    val usage: Usage = Usage(),
    /** What the assistant did, newest first. */
    val activity: List<Finished> = emptyList(),
    val waitingAnswers: List<WaitingAnswer> = emptyList(),
    /** The alerts of the week, the same ones put together. */
    val errors: Errors = Errors(),
    /** The accounts the work runs on, and whether each is signed in. */
    val accesses: List<Access> = emptyList(),
    val server: ServerState = ServerState(),
    val cleanup: Cleanup = Cleanup(),
    /** What was set up for the owner's own data; empty with the test data. */
    val setup: Setup = Setup(),
    /** What the owner gave the assistant to know; null where nothing can be given. */
    val knowledge: Knowledge? = null,
    /** What the assistant learned from the owner's repositories and reviews; null where it learns nothing. */
    val learned: Learned? = null,
    /** What was clicked through in the app for a task, by its key. */
    val uiScenarios: Map<String, List<UiScenario>> = emptyMap(),
    /** Which blocks the server is reading again now; each fills by itself when its read lands. */
    val reading: Reading = Reading(),
    /** The tracker's address of each ticket a pull request is for that is no task (a task has its own link). */
    val ticketLinks: Map<String, String> = emptyMap(),
) {
    /** The invented data of the demo, not the owner's own. */
    val isDemo get() = app.mode == "demo"

    /** The owner's own data: only what the app really read is shown. */
    val isOwn get() = app.mode == "real"

    /** Whether any block is being read again, the chat's own look included. */
    val readingAny get() = chat.looking || reading.any

    /** Whether a part of the app has what it needs: always in the demo, by what is connected otherwise. */
    fun can(id: String) = !isOwn || capabilities.any { it.id == id && it.state == "ready" }

    companion object {
        /** Reads a snapshot from the server's text; null for text that is no JSON object. */
        fun parse(text: String): Snapshot? = jsonObject(text)?.let(::of)

        internal fun of(o: JsonObject) = Snapshot(
            fetchedAt = o.text("fetchedAt"),
            people = o.list("people") { Person(it.text("id"), it.text("name")) },
            tasks = o.list("tasks") { t ->
                WorkTask(
                    key = t.text("key"), project = t.text("project"), parentTitle = t.text("parentTitle"), title = t.text("title"), summary = t.text("summary"),
                    trackerState = t.text("trackerState"), assignee = t.text("assignee"),
                    started = t.flag("started"), closed = t.flag("closed"), stage = t.number("stage"),
                    // a stage not reached has no date, and still its place in the row
                    stageDates = (t["stageDates"] as? JsonArray)?.map { (it as? JsonPrimitive)?.takeIf { p -> p.isString }?.content.orEmpty() } ?: emptyList(),
                    plan = t.text("plan"), tests = t.part("checks").text("tests"), notes = t.part("checks").texts("notes"),
                    steps = t.list("steps") { Step(it.text("text"), it.text("state"), it.text("time")) },
                    decisions = t.texts("decisions"),
                    openItems = t.list("openItems") { OpenItem(it.text("kind"), it.text("text")) },
                    now = (t["assistantNow"] as? JsonObject)?.let { Activity(it.text("text"), it.text("since")) },
                    link = t.text("link"), conflictAskedAt = t.text("conflictAskedAt"),
                    artefacts = t.list("artefacts") { Artefact(it.text("kind"), it.text("label"), it.text("link"), it.text("date"), it.text("mentionedIn")) },
                    documents = t.list("documents") { it.document() },
                    closing = (t["closing"] as? JsonObject)?.let { Closing(it.flag("safe"), it.text("text")) },
                    knowledgeNotes = t.texts("knowledgeNotes"),
                )
            },
            pullRequests = o.list("pullRequests", ::pullRequest),
            closedPulls = o.list("closedPulls", ::pullRequest),
            reviewerThreads = o.list("reviewerThreads") {
                ReviewerThread(
                    it.text("id"), it.text("pr"), it.text("person"), it.text("text"), file = it.text("file"), line = it.number("line"),
                    draftReply = it.text("draftReply"), fixPending = it.flag("fixPending"), ownerReply = it.text("ownerReply"), status = it.text("status"), time = it.text("time"),
                    earlier = it.list("earlier") { c -> AskComment(c.text("person"), c.text("text"), c.text("time"), c.text("link")) }, link = it.text("link"),
                )
            },
            questions = o.list("questions") {
                Question(it.text("id"), it.text("task"), it.text("text"), it.text("recommendation"), it.text("reasoning"), it.text("asked"), it.text("status"))
            },
            outgoingMessages = o.list("outgoingMessages") { OutgoingMessage(it.text("id"), it.text("task"), it.text("person"), it.text("channel"), it.text("text")) },
            reviewRequests = o.list("reviewRequests") { r ->
                ReviewRequest(
                    id = r.text("id"), repo = r.text("repo"), number = r.number("number"), author = r.text("author"), title = r.text("title"),
                    explanation = r.text("explanation"), time = r.text("time"), host = r.text("host"), judged = r["verdict"] is JsonObject,
                    verdict = r.part("verdict").text("kind"), verdictTime = r.part("verdict").text("time"), head = r.text("head"), base = r.text("base"),
                    status = r.text("status"),
                    drafts = r.list("drafts") { Draft(it.text("id"), it.text("file"), it.number("line"), it.text("side"), it.text("text"), it.flag("mine")) },
                    description = r.text("description"), headCommit = r.text("headCommit"), stale = r.flag("stale"),
                    summaryForAuthor = r.text("summaryForAuthor"), tickets = r.texts("tickets"), link = r.text("link"),
                    testing = r.flag("testing"), tested = testReport(r["tested"]), forTeam = r.flag("forTeam"), knowledgeNotes = r.texts("knowledgeNotes"),
                )
            },
            askedMissing = o.part("codeHost").text("asked"),
            chat = o.part("chat").let { c ->
                Chat(
                    lookedAt = c.text("lookedAt"), looking = c.flag("looking"), error = c.text("error"),
                    note = (c["note"] as? JsonObject)?.let { Chat.Note(it.text("text"), it.text("detail"), it.text("link"), it.text("label"), it.flag("broken")) },
                    cannot = c.texts("cannot"),
                    more = c.long("more").toInt(),
                    items = c.list("items") {
                        ChatItem(
                            it.text("id"), it.text("kind"), it.text("who"), it.text("where"), it.text("time"), it.text("text"), it.text("quote"), it.text("reply"),
                            it.text("reaction"), taskTitle = it.text("taskTitle"), link = it.text("link"), pr = it.text("pr"), prThread = it.text("prThread"),
                            draft = it.text("draft"), drafting = it.flag("drafting"), task = it.text("task"),
                            prLink = it.text("prLink"), ticket = it.text("ticket"), ticketLink = it.text("ticketLink"), ticketMine = it.flag("ticketMine"),
                            count = it.long("count").toInt(), looking = it.flag("looking"),
                        ).let { c -> chatBefore(it["before"] as? JsonObject, c.who).let { (line, thread) -> c.copy(before = line, beforeThread = thread) } }
                    },
                )
            },
            settings = o.part("settings").let {
                val schedule = it.part("schedule")
                Settings(
                    it.text("theme", "system"), it.texts("favourites"), it.texts("taskOrder"),
                    trackerSync = schedule.flag("trackerSync"), overnight = schedule.flag("overnight"), noCleanup = schedule.flag("noCleanup"),
                    answerStyle = it.text("answerStyle"), myRules = it.text("myRules"), tracker = it.text("tracker"), errorsFrom = it.text("errorsFrom"),
                    quietFrom = it.part("quietHours").text("from"), quietTo = it.part("quietHours").text("to"),
                    trackerAbout = it.text("trackerAbout"), trackerConnector = it.text("trackerConnector"), trackerEvery = it.number("trackerEvery"),
                    trackerStages = it.part("trackerStages").mapValues { (_, v) -> (v as? JsonArray).stageRules() },
                    alertSources = it.list("alertSources") { a ->
                        AlertSource(a.text("id"), a.text("kind"), a.text("place"), a.text("filter"), a.text("connector"), a.text("about"))
                    },
                    team = it.part("team").let { t -> TeamSettings(t.flag("on"), t.texts("people"), t.number("stuckDays")) },
                )
            },
            capabilities = o.list("capabilities") { Capability(it.text("id"), it.text("state"), it.text("name"), it.text("text"), it.text("detail"), it.text("waits"), it.text("link"), it.text("act")) },
            derived = o.part("derived").let { d ->
                val home = d.part("home")
                val live = d.part("live")
                Derived(
                    home = HomeLists(
                        chat = home.texts("chat"), work = home.texts("work"), reviews = home.texts("reviews"), questions = home.texts("questions"),
                        approvals = home.texts("approvals"), messages = home.texts("messages"), replies = home.texts("replies"),
                        merges = home.texts("merges"), problems = home.texts("problems"), plans = home.texts("plans"), pulls = home.texts("pulls"),
                        order = (home["order"] as? JsonArray)?.mapNotNull { (it as? JsonObject)?.let { r -> Ranked(r.text("kind"), r.text("id")) } },
                    ),
                    live = Live(live.text("state", "free"), live.text("text"), live.text("since"), live.number("count")),
                    prs = d.part("prs").views(),
                    tasks = d.part("tasks").views(),
                    projects = d.part("projects").entries.mapNotNull { (id, counted) ->
                        (counted as? JsonObject)?.let {
                            id to Progress(it.number("done"), it.number("inReview"), it.number("inProgress"), it.number("notStarted"), it.number("mine"))
                        }
                    }.toMap(),
                )
            },
            app = o.part("app").let { a ->
                AppInfo(
                    a.text("name", "Slackoff"), a.text("version"), a.text("mode"),
                    (a["apply"] as? JsonObject)?.let { ApplyState(it.text("state"), it.text("step")) },
                )
            },
            stages = o.texts("stages"),
            projects = o.list("projects", JsonObject::project),
            hiddenProjects = o.list("hiddenProjects") { HiddenProject(it.text("id"), it.text("name")) },
            lineNotes = o.list("lineNotes") { n ->
                LineNote(
                    n.text("id"), n.text("pr"), n.text("file"), n.number("line"), n.text("side"), n.text("text"), n.text("status"), n.text("time"),
                    n.list("messages") { Message(it.text("from"), it.text("text"), it.text("time")) },
                )
            },
            repositories = o.list("repositories") { Repository(it.text("name"), it.text("defaultBranch")) },
            agents = o.part("assistant").list("agents", JsonObject::agent),
            queue = o.list("queue") { Queued(it.text("task"), it.text("text"), it.text("when")) },
            usage = o.part("usage").let { u -> Usage(u.number("today"), u.list("limits") { Limit(it.text("name"), it.number("used"), it.text("resets")) }) },
            activity = o.list("activity") { Finished(it.text("text"), it.text("time"), it.text("task"), it.text("kind")) },
            waitingAnswers = o.list("waitingAnswers") {
                WaitingAnswer(it.text("project"), it.text("task"), it.text("person"), it.text("about"), it.text("since"), it.flag("sent"), it.text("reminded"))
            },
            reading = o.part("reading").let { r -> Reading(r.flag("code"), r.flag("tracker"), r.flag("chat"), r.flag("alerts")) },
            errors = o.part("errors").let { e ->
                Errors(
                    readAt = e.text("readAt"), error = e.text("error"), partial = e.flag("partial"),
                    groups = e.list("groups") { g ->
                        Errors.Group(
                            g.text("id"), g.text("title"), g.text("text"), g.text("logs"), g.flag("reacted"), g.text("mark"),
                            g.list("alerts") { Errors.Alert(it.text("time"), it.text("link"), it.text("chat")) },
                            days = g.list("days") { Errors.Day(it.text("day"), it.number("count")) }, source = g.text("source"),
                            detail = (g["detail"] as? JsonObject)?.let {
                                Errors.Detail(
                                    it.text("message"), it.text("stack"), it.text("where"), it.text("service"), it.text("environment"),
                                    it.text("firstSeen"), it.text("lastSeen"), it.number("count"),
                                )
                            },
                            taken = (g["reaction"] as? JsonObject)?.text("text").orEmpty(),
                            markChat = g.text("markChat"), note = g.text("note"), reply = g.text("reply"),
                        )
                    },
                )
            },
            accesses = o.list("accesses") {
                Access(it.text("id"), it.text("name"), it.text("status"), it.text("expires"), it.text("note"), it.text("signIn"), it.text("address"), it.text("asks"), it.text("account"))
            },
            server = o.part("server").let { v ->
                ServerState(
                    v.number("freeDiskGb"), v.text("source"),
                    (v["lastOvernight"] as? JsonObject)?.let { ServerState.Overnight(it.text("time"), it.flag("ok"), it.text("text")) },
                )
            },
            cleanup = o.part("cleanup").let { Cleanup(it.text("lastRun"), it.number("compacted"), it.number("stillLong"), it.flag("running")) },
            setup = o.part("setup").let { u ->
                Setup(
                    present = o["setup"] is JsonObject,
                    container = u.flag("container"),
                    reposMissing = u.flag("reposMissing"),
                    engine = u.text("engine"),
                    engines = u.list("engines") {
                        Setup.Engine(
                            it.text("id"), it.text("name"), it.flag("installed"), it.text("version"), it.flag("readsOnly"), it.text("signed"),
                            (it["plan"] as? JsonObject)?.let { p -> Setup.Plan(p.text("kind"), p.text("say"), p.text("until"), p.text("fix"), p.text("link"), p.text("label")) },
                        )
                    },
                    keyPlace = u.text("keyPlace"),
                    models = u.list("models") { Setup.ModelUse(it.text("what"), it.text("model")) },
                    skills = u.list("skills") { Skill(it.text("id"), it.text("name"), it.text("about"), it.text("takes"), it.text("needs"), it.text("asks"), it.flag("writes")) },
                    trackers = u.list("trackers") { TrackerKind(it.text("id"), it.text("name"), (it["stages"] as? JsonArray).stageRules(), it.helpSteps()) },
                    alertKinds = u.list("alertKinds") {
                        AlertKind(it.text("id"), it.text("name"), it.text("place"), it.text("placeHint"), it.flag("filter"), it.helpSteps())
                    },
                    picks = (u["picks"] as? JsonObject)?.let { p -> Picks((p["repos"] as? JsonObject)?.pickList(), (p["projects"] as? JsonObject)?.pickList()) },
                    plugs = (u["plugs"] as? JsonObject)?.let { p ->
                        Setup.Plugs(p.text("signed"), p.flag("checking"), p.text("problem"), p.list("list") { Setup.Plug(it.text("name"), it.text("state")) })
                    },
                )
            },
            knowledge = (o["knowledge"] as? JsonObject)?.let { k ->
                Knowledge(
                    archives = k.list("archives") { Knowledge.Archive(it.text("id"), it.text("name"), it.number("files"), it.long("bytes"), it.number("skipped"), it.text("added"), it.text("folder")) },
                    summary = k.text("summary"), summaryAt = k.text("summaryAt"), stale = k.flag("stale"), reading = k.flag("reading"),
                    problem = k.text("problem"), maxUpload = k.long("maxUpload"), pretend = k.flag("pretend"),
                    folder = (k["folder"] as? JsonObject)?.let { f -> Knowledge.Folder(f.text("path"), f.text("readAt"), f.number("every"), f.text("problem")) },
                    syncing = k.flag("syncing"), main = k.texts("main"),
                )
            },
            learned = (o["learned"] as? JsonObject)?.let { l ->
                fun JsonObject.note() = LearnedNote(text("id"), text("name"), text("text"), text("at"), flag("edited"), text("missing"), text("problem"))
                Learned(l.text("studying"), (l["voice"] as? JsonObject)?.note(), l.list("repos") { it.note() }, (l["chat"] as? JsonObject)?.note())
            },
            uiScenarios = o.part("uiScenarios").mapValues { (_, v) ->
                (v as? JsonArray)?.mapNotNull { it as? JsonObject }?.map { u ->
                    UiScenario(
                        u.text("id"), u.text("title"), u.text("target"), u.text("reason"), u.texts("steps"), u.texts("expected"),
                        u.list("runs") { r -> UiScenario.Run(r.text("id"), r.text("status"), r.text("started"), r.text("error"), r.list("steps") { UiScenario.Done(it.text("text"), it.flag("ok")) }) },
                    )
                } ?: emptyList()
            },
            ticketLinks = o.part("ticketLinks").mapNotNull { (k, v) -> (v as? JsonPrimitive)?.takeIf { it.isString }?.let { k to it.content } }.toMap(),
        )
    }
}

/** @property apply set when the app's own code changed, or the last apply of it failed or was taken back; own data only. */
data class AppInfo(val name: String = "Slackoff", val version: String = "", val mode: String = "", val apply: ApplyState? = null)

/**
 * Where applying the app's own code stands.
 *
 * @property state "changed", "applying", "failed" or "rolledBack".
 * @property step what failed: "build", "vet" or "tests"; empty otherwise.
 */
data class ApplyState(val state: String, val step: String = "")

/**
 * @property favourites the projects the owner starred: "My projects".
 * @property taskOrder an order of tasks once set by hand; kept so older settings still read, but tasks now stand newest first.
 * @property trackerSync what runs on a schedule, with [overnight] and [noCleanup].
 * @property answerStyle how the assistant should talk to the owner, in the owner's own words.
 * @property tracker where tasks come from: none, github or agent.
 * @property errorsFrom the place alerts are read from; empty when they are not read.
 */
data class Settings(
    val theme: String = "system",
    val favourites: List<String> = emptyList(),
    val taskOrder: List<String> = emptyList(),
    val trackerSync: Boolean = false,
    val overnight: Boolean = false,
    val noCleanup: Boolean = false,
    val answerStyle: String = "",
    /** The owner's own rules every agent gets with its work, like a CLAUDE.md of their own. */
    val myRules: String = "",
    val tracker: String = "",
    val errorsFrom: String = "",
    val quietFrom: String = "",
    val quietTo: String = "",
    val trackerAbout: String = "",
    val trackerConnector: String = "",
    /** Minutes between two reads of the tracker: 0 the usual, -1 only on refresh. */
    val trackerEvery: Int = 0,
    /** The owner's own rules of which state is which stage, by tracker. */
    val trackerStages: Map<String, List<StageRule>> = emptyMap(),
    val alertSources: List<AlertSource> = emptyList(),
    /** The team lead's view: off unless the owner turns it on. */
    val team: TeamSettings = TeamSettings(),
)

/** A state of a tracker and the stage of a task it means: 0 (not started) to 5. */
data class StageRule(val state: String, val stage: Int)

/** One place errors are read from. */
data class AlertSource(val id: String, val kind: String, val place: String = "", val filter: String = "", val connector: String = "", val about: String = "") {
    /** As the server takes it: what is empty is left out. */
    fun json() = buildJsonObject {
        if (id.isNotEmpty()) put("id", id)
        put("kind", kind)
        if (place.isNotEmpty()) put("place", place)
        if (filter.isNotEmpty()) put("filter", filter)
        if (connector.isNotEmpty()) put("connector", connector)
        if (about.isNotEmpty()) put("about", about)
    }
}

/** One step of connecting something: words, and a command to type when there is one. */
data class HelpStep(val text: String, val command: String = "")

/** A tracker the app can read, with its usual rules. */
data class TrackerKind(val id: String, val name: String, val stages: List<StageRule> = emptyList(), val help: List<HelpStep> = emptyList())

/** A kind of place errors come from; `place` names its field, empty when there is none. */
data class AlertKind(val id: String, val name: String, val place: String = "", val placeHint: String = "", val filter: Boolean = false, val help: List<HelpStep> = emptyList())

/** One thing the assistant can do when asked: `needs` is work, text or file. */
data class Skill(val id: String, val name: String, val about: String = "", val takes: String = "", val needs: String = "", val asks: String = "", val writes: Boolean = false)

/** What the owner gave the assistant to know: archives of notes kept on the computer, and what it took from them. */
data class Knowledge(
    val archives: List<Archive> = emptyList(),
    val summary: String = "",
    val summaryAt: String = "",
    val stale: Boolean = false,
    val reading: Boolean = false,
    val problem: String = "",
    val maxUpload: Long = 0,
    /** The test data: a chosen file stays on the phone, and only its name and size are sent. */
    val pretend: Boolean = false,
    /** The owner's notes folder on the server's machine, read and never changed; null when none is connected. */
    val folder: Folder? = null,
    /** The folder is being read again now. */
    val syncing: Boolean = false,
    /** The folders the owner marked as main: read first and in full. */
    val main: List<String> = emptyList(),
) {
    /** [folder] is set on the archive that is a copy of the notes folder. */
    data class Archive(val id: String, val name: String, val files: Int, val bytes: Long, val skipped: Int, val added: String, val folder: String = "")

    /** Where the notes folder is, when it was last read, how often it is read again, and why the last reading failed. */
    data class Folder(val path: String, val readAt: String = "", val every: Int = 0, val problem: String = "")
}

/**
 * What the assistant learned: how the owner writes, and one note per repository.
 *
 * @property chat how the owner writes in the team chat; there once the chat was read.
 */
data class Learned(val studying: String = "", val voice: LearnedNote? = null, val repos: List<LearnedNote> = emptyList(), val chat: LearnedNote? = null)

data class LearnedNote(val id: String, val name: String, val text: String = "", val at: String = "", val edited: Boolean = false, val missing: String = "", val problem: String = "")

/** Something clicked through in the app for a task, and its runs. */
data class UiScenario(
    val id: String,
    val title: String,
    val target: String = "",
    val reason: String = "",
    val steps: List<String> = emptyList(),
    val expected: List<String> = emptyList(),
    val runs: List<Run> = emptyList(),
) {
    /** `status`: passed, failed, recording, stopped_login. */
    data class Run(val id: String, val status: String, val started: String, val error: String = "", val steps: List<Done> = emptyList())

    data class Done(val text: String, val ok: Boolean)
}

/**
 * The alerts of the last week as the server read them.
 *
 * @property error why the alerts could not be read, when they could not.
 * @property partial only the newest alerts were read.
 */
data class Errors(val readAt: String = "", val error: String = "", val partial: Boolean = false, val groups: List<Group> = emptyList()) {
    /**
     * One error, however many times it was raised.
     *
     * @property reacted somebody answered the alert where it was raised.
     * @property mark the owner's own mark: on_it, checked, fine (hidden), or none.
     */
    data class Group(
        val id: String,
        val title: String,
        val text: String,
        val logs: String,
        val reacted: Boolean,
        val mark: String,
        val alerts: List<Alert>,
        /** How many alerts came on each day, the newest day first. */
        val days: List<Day> = emptyList(),
        /** Where the alerts were read: "#alerts", "Sentry (acme/backend)". */
        val source: String = "",
        /** What the source said of the error; null when it said nothing more than the title. */
        val detail: Detail? = null,
        /** Who took it where it was raised, and how: "Anna replied", "Ivan · :eyes:", "You reacted"; empty when the source did not say. */
        val taken: String = "",
        /** How the owner's mark stands in the chat, when it is not there as a reaction: "here", only in the app; "left", taken off here, still in the chat. */
        val markChat: String = "",
        /** The owner's own note, kept only in the app. */
        val note: String = "",
        /** The owner's last reply in the thread of the alert. */
        val reply: String = "",
    ) {
        /** Nobody took it: nobody reacted where it was raised, and the owner put no mark on it. */
        val open get() = !reacted && mark.isEmpty()
    }

    /** @property chat "C…/ts", the alert's message in the chat; empty when it came from elsewhere. */
    data class Alert(val time: String, val link: String, val chat: String = "")

    /** `day` as 2026-03-01. */
    data class Day(val day: String, val count: Int)

    /** What an alert source gave of an error, shown on a tap; `count` as the source counted it, 0 when it did not. */
    data class Detail(
        val message: String = "",
        val stack: String = "",
        val where: String = "",
        val service: String = "",
        val environment: String = "",
        val firstSeen: String = "",
        val lastSeen: String = "",
        val count: Int = 0,
    )
}

/**
 * An account the work runs on.
 *
 * @property status ok, expiring, expired.
 * @property signIn how the sign-in is renewed: in the app, on a page, or with a code on the computer.
 * @property address where a code host with an address of its own lives.
 */
data class Access(
    val id: String,
    val name: String,
    val status: String,
    val expires: String = "",
    val note: String = "",
    val signIn: String = "",
    val address: String = "",
    /** "address" when the owner names where it lives. */
    val asks: String = "",
    val account: String = "",
)

/** The computer the server runs on; `source` is where the data comes from, in words. */
data class ServerState(val freeDiskGb: Int = 0, val source: String = "", val lastOvernight: Overnight? = null) {
    data class Overnight(val time: String, val ok: Boolean, val text: String)
}

/** Long conversations with the assistant made shorter. */
data class Cleanup(val lastRun: String = "", val compacted: Int = 0, val stillLong: Int = 0, val running: Boolean = false)

/**
 * What was set up for the owner's own data.
 *
 * @property engine the agent the work runs on; empty until one is chosen.
 * @property keyPlace where the key of the saved sign-ins is kept: keychain or file.
 */
data class Setup(
    val engine: String = "",
    val engines: List<Engine> = emptyList(),
    val keyPlace: String = "",
    val models: List<ModelUse> = emptyList(),
    val skills: List<Skill> = emptyList(),
    val trackers: List<TrackerKind> = emptyList(),
    val alertKinds: List<AlertKind> = emptyList(),
    /** Something was set up at all: the owner's own data. */
    val present: Boolean = false,
    /** The repositories and the tracker's projects to pick from; null on a server before the picker. */
    val picks: Picks? = null,
    /** What the chosen agent says of its connectors; null before it was asked. */
    val plugs: Plugs? = null,
    /** The app runs in its container. */
    val container: Boolean = false,
    /** No folder with the repositories is connected: tasks, conflict fixes and the study have nothing to work in. */
    val reposMissing: Boolean = false,
) {
    /**
     * How the agent is signed in ("claude.ai", "yes", "other", "none"), and each connector it lists.
     * @property problem the list could not be read.
     */
    data class Plugs(val signed: String = "", val checking: Boolean = false, val problem: String = "", val list: List<Plug> = emptyList())

    /** `state`: "connected", "sign-in", "failed", "off", or empty when the agent does not say. */
    data class Plug(val name: String, val state: String = "")

    /** `readsOnly`: it answers and reviews when picked; it changes no files. */
    /** @property signed "claude.ai", "other", "yes", "none", or empty while unknown. @property plan what keeps it from working; null while all is fine. */
    data class Engine(
        val id: String, val name: String, val installed: Boolean, val version: String = "", val readsOnly: Boolean = false,
        val signed: String = "", val plan: Plan? = null,
    )

    /**
     * What keeps an agent from working, as its last run said.
     * @property kind limit, plan, credit, key, signin.
     * @property until when a limit resets, a server time; empty when not said.
     * @property link the provider's usage or billing page, or empty.
     */
    data class Plan(val kind: String, val say: String, val until: String = "", val fix: String = "", val link: String = "", val label: String = "")

    data class ModelUse(val what: String, val model: String)
}

/** The picker's two lists: the repositories on GitHub when it is connected, the tracker's projects when there is one. */
data class Picks(val repos: PickList? = null, val projects: PickList? = null)

/**
 * One list to pick from.
 * @property what where it comes from, in words: GitHub, Linear.
 * @property unit what it lists, in words: repositories, teams, boards.
 * @property more the list stopped before the end: a search with few matches asks the host for the rest by name.
 * @property proposals the few the owner's own activity points at; nothing is picked until the owner confirms one.
 */
data class PickList(
    val what: String,
    val unit: String = "",
    val items: List<PickItem> = emptyList(),
    val listed: Boolean = false,
    val loading: Boolean = false,
    val more: Boolean = false,
    val readAt: String = "",
    val problem: String = "",
    val why: String = "",
    val fix: List<HowStep> = emptyList(),
    val proposals: List<Proposal> = emptyList(),
    val access: List<PickNote> = emptyList(),
)

/** One repository or project: working, other or hidden. [gone]: picked, and the last list no longer has it. */
data class PickItem(
    val id: String,
    val name: String,
    val owner: String = "",
    val state: String = "other",
    val private: Boolean = false,
    val archived: Boolean = false,
    val gone: Boolean = false,
)

/** One repository or project to work on, and why in one line: "12 of your PRs in 30 days". */
data class Proposal(val id: String, val name: String, val why: String)

data class Person(val id: String, val name: String)

/**
 * One thing the app can do with the owner's own data, and whether it has what it needs: needs, waits, ready, later, optional.
 *
 * @property waits what a part the owner chose waits for ("assistant"); empty when it waits for nothing.
 * @property link the browser client's address of where it is set up ("#/settings/connections?at=hosts").
 * @property act an action that does the step in one press ("repos.get"); empty for none.
 */
data class Capability(
    val id: String,
    val state: String,
    val name: String = "",
    val text: String = "",
    val detail: String = "",
    val waits: String = "",
    val link: String = "",
    val act: String = "",
) {
    /** How it is shown: a part that needs only the agent waits. */
    val look get() = if (state == "needs" && waits.isNotEmpty()) "waits" else state
}

/**
 * @property focus what the project is about right now, in one line.
 * @property notes what was written down about the project, to be read in the app.
 * @property brief the overview the assistant wrote from the project's tasks; null until there is one.
 */
data class Project(
    val id: String,
    val name: String,
    val focus: String = "",
    val nextMeeting: Dated? = null,
    val decisionsThisWeek: List<Dated> = emptyList(),
    val notes: List<ProjectNote> = emptyList(),
    val brief: Brief? = null,
    /** What there is to read about the project and its open tasks, newest first, as the server gathers it. */
    val documents: List<Document> = emptyList(),
    /** The assistant is writing its overview. */
    val briefWriting: Boolean = false,
    /** Why the last overview asked for could not be written. */
    val briefError: String = "",
    /** The project's own note from what the owner gave the assistant to know; null when there is none to show or choose. */
    val own: OwnNote? = null,
    /** Where it was found: "tracker", "document", or both. */
    val from: List<String> = emptyList(),
    /** What a document of the owner's tells of it; null when none does. */
    val known: KnownProject? = null,
)

/** A project as a document the owner gave the assistant tells of it. */
data class KnownProject(
    val name: String,
    val goal: String = "",
    val file: String = "",
    val tickets: List<String> = emptyList(),
    val people: List<String> = emptyList(),
)

/**
 * A project's own note among the owner's notes.
 *
 * @property path where it is among them; empty while the owner has to choose among [choices].
 * @property chosen the owner chose it; else the app found it by the project's name or key.
 * @property choices the notes the owner may choose from.
 */
data class OwnNote(val path: String = "", val text: String = "", val chosen: Boolean = false, val choices: List<String> = emptyList())

/**
 * Something to read about a project or a task: a Drive file, a ticket's attachment, a file of the code, a note, a page.
 *
 * @property kind drive, attachment, file, note or link.
 * @property link a page of the app (#/...) or the address where it lives.
 * @property task the task it belongs to, on a project's list.
 */
data class Document(val kind: String, val name: String, val link: String, val date: String = "", val task: String = "") {
    companion object {
        /** The word for a kind, as the page says it. */
        fun kindWord(kind: String): String = when (kind) {
            "drive" -> "Drive"
            "attachment" -> "Attachment"
            "file" -> "File"
            "note" -> "Note"
            else -> "Link"
        }
    }
}

/** A project the owner put away. */
data class HiddenProject(val id: String, val name: String)

/** Something with a day: a meeting (`title`), a deadline (`what`), a decision (`text`, with where it was made and why). */
data class Dated(val text: String = "", val time: String = "", val source: String = "", val reason: String = "")

/** `writing`: the assistant is still writing it. */
data class ProjectNote(val id: String, val title: String, val updated: String = "", val task: String = "", val writing: Boolean = false)

data class Brief(
    val generatedAt: String = "",
    val about: String = "",
    val ownerPart: String = "",
    val deadline: Dated? = null,
    val needs: List<Need> = emptyList(),
    val blockers: List<Blocker> = emptyList(),
    val areas: List<Area> = emptyList(),
    val decisions: List<Dated> = emptyList(),
    val documents: List<Document> = emptyList(),
) {
    /** Something the owner owes the project, and where it is done: `place` is "where", a page of the app as the browser client names it. */
    data class Need(val text: String, val who: String, val place: String)

    /** Something somebody else owes the project. */
    data class Blocker(val text: String, val who: String, val since: String, val reminded: String)

    data class Area(val name: String, val parts: List<Part>)

    data class Part(val name: String, val what: String, val state: String)

    data class Document(val label: String, val link: String)
}

/** How far a project is: its tasks counted by where they stand, and how many wait for the owner. */
data class Progress(val done: Int = 0, val inReview: Int = 0, val inProgress: Int = 0, val notStarted: Int = 0, val mine: Int = 0)

/** Somebody the owner asked something, or means to, and has no answer from yet. */
data class WaitingAnswer(
    val project: String,
    val task: String,
    val person: String,
    val about: String,
    val since: String,
    val sent: Boolean,
    val reminded: String,
)

/**
 * A task of the owner's work.
 *
 * @property stage which of the snapshot's stages the task has reached; [stageDates] says when it reached each, empty for a stage not reached.
 * @property tests passed, failed, pending, or empty.
 * @property now what the assistant does on this task right now, if anything.
 * @property link where the task is in a tracker; empty for a task written in the app.
 * @property conflictAskedAt when the assistant was last asked to fix a conflict of this task's code; empty when it was not.
 */
data class WorkTask(
    val key: String,
    val project: String = "",
    val parentTitle: String = "",
    val title: String = "",
    val summary: String = "",
    /** The task's state as the tracker names it, and whom the tracker says it is assigned to. */
    val trackerState: String = "",
    val assignee: String = "",
    val started: Boolean = false,
    val closed: Boolean = false,
    val stage: Int = 0,
    val stageDates: List<String> = emptyList(),
    val plan: String = "",
    val tests: String = "",
    val notes: List<String> = emptyList(),
    val steps: List<Step> = emptyList(),
    val decisions: List<String> = emptyList(),
    val openItems: List<OpenItem> = emptyList(),
    val now: Activity? = null,
    val link: String = "",
    val conflictAskedAt: String = "",
    /** Documents and threads about the task, found where it was discussed. */
    val artefacts: List<Artefact> = emptyList(),
    /** What there is to read about the task, newest first, as the server gathers it. */
    val documents: List<Document> = emptyList(),
    /** What closing it now would mean; null when the server says nothing. */
    val closing: Closing? = null,
    /** The owner's notes that went with the assistant's last request about it. */
    val knowledgeNotes: List<String> = emptyList(),
)

data class Artefact(val kind: String, val label: String, val link: String, val date: String = "", val mentionedIn: String = "")

/** `safe`: nothing is lost by closing; else [text] says what would be. */
data class Closing(val safe: Boolean, val text: String)

/** One thing the assistant did on a task. `state` is working, done, waiting or failed. */
data class Step(val text: String, val state: String, val time: String)

/** Something open on a task. `kind` is blocker or question. */
data class OpenItem(val kind: String, val text: String)

data class Activity(val text: String, val since: String)

/**
 * `number` is 0 for a local branch.
 *
 * @property checksState what the checks say taken together: ok, fail, running, none, unknown.
 * @property kind code, docs or qa.
 * @property unpublished new commits of a published pull request that wait for the owner's yes: "ready" when they do.
 * @property yours the owner's own pull request, not the assistant's.
 * @property tip the commit its changes were last read at; a new one means the changes are to be read again.
 * @property publish for an approved branch with the owner's own data: the command that publishes it. The app pushes nothing itself.
 */
data class PullRequest(
    val id: String,
    val task: String,
    val number: Int,
    val title: String,
    val repo: String,
    val state: String,
    val host: String,
    val checks: List<Check>,
    val reviewers: List<Reviewer>,
    val checksState: String = "",
    /** What automation accounts approved or asked for: no person's review, shown apart and quietly. */
    val bots: List<Reviewer> = emptyList(),
    val kind: String = "",
    val head: String = "",
    val base: String = "",
    val description: String = "",
    val updated: String = "",
    val conflict: Boolean = false,
    val unpublished: String = "",
    val approved: Boolean = false,
    val baseWarning: String = "",
    val yours: Boolean = false,
    val tip: String = "",
    val publish: String = "",
    /** Where the pull request is on its code host; empty for a local branch. */
    val link: String = "",
    /** The tracker key its branch or title names, when a task has it and does not hold the pull request: the two are one piece of work. */
    val key: String = "",
    /** What the branch's rules say about reviews: "required" when they want one it lacks, "none" when no rule wants one, empty when not known. */
    val review: String = "",
    /** The assistant's fix of the merge conflict of a pull request no task holds; null when none was asked. */
    val fix: ConflictFix? = null,
    /** Some checks failed, were cancelled or went stale: they may be run again on the code host. */
    val checksAgain: Boolean = false,
    /** The owner asked the code host to run them again a moment ago, and it has not said yet that they run. */
    val rerunning: Boolean = false,
    /** The assistant runs its tests and lint right now, in a folder of its own. */
    val testing: Boolean = false,
    /** The assistant's last report on its tests; null when there is none. */
    val tested: TestReport? = null,
    /** Why the owner closed it, for a closed one. */
    val closeReason: String = "",
    /** When the owner closed it; empty when open. */
    val closedAt: String = "",
    /** The branch's commits as the local folder holds them, the ones not pushed yet first; empty without a local branch. */
    val commits: List<Commit> = emptyList(),
    /** How many of [commits] the code host does not have yet. */
    val toPush: Int = 0,
    /** Its latest commits as the code host keeps them, newest first; [historyCount] is how many it has in all. */
    val history: List<Commit> = emptyList(),
    val historyCount: Int = 0,
    /** What the latest reviewer who asked for changes asked; null when nobody asks. */
    val changesAsked: ChangesAsk? = null,
)

/** One commit of a branch: [hash] shortened, [unpushed] while only the local folder has it, [link] the commit on the code host. */
data class Commit(val hash: String, val title: String, val time: String = "", val unpushed: Boolean = false, val author: String = "", val link: String = "")

/** "12 commits": how many a pull request has, the folder's when it holds the branch, else the code host's; empty with none. */
fun commitCount(p: PullRequest): String {
    val n = if (p.commits.isNotEmpty()) p.commits.size else maxOf(p.historyCount, p.history.size)
    return when (n) {
        0 -> ""
        1 -> "1 commit"
        else -> "$n commits"
    }
}

/** "3 commits to push", or empty when nothing waits to be pushed. */
fun toPushLine(n: Int): String = when {
    n <= 0 -> ""
    n == 1 -> "1 commit to push"
    else -> "$n commits to push"
}

/** What a reviewer asked to change, as the code host keeps it: the review's words and the conversations on the code that are not resolved. */
data class ChangesAsk(val person: String, val time: String, val summary: String = "", val link: String = "", val threads: List<AskThread> = emptyList())

/** One open conversation on the code: its place, the lines it is on (each with its mark), and what was said. */
data class AskThread(val id: String, val file: String, val line: Int = 0, val code: String = "", val comments: List<AskComment> = emptyList(), val link: String = "") {
    /** "src/cart.go:12", or the file alone when the line is not known. */
    val place: String get() = if (line > 0 && file.isNotEmpty()) "$file:$line" else file
}

data class AskComment(val person: String, val text: String, val time: String = "", val link: String = "")

internal fun changesAsk(v: Any?): ChangesAsk? = (v as? JsonObject)?.let { a ->
    ChangesAsk(
        a.text("person"), a.text("time"), a.text("summary"), a.text("link"),
        a.list("threads") { t ->
            AskThread(
                t.text("id"), t.text("file"), t.number("line"), t.text("code"),
                t.list("comments") { AskComment(it.text("person"), it.text("text"), it.text("time"), it.text("link")) }, t.text("link"),
            )
        }.filter { it.comments.isNotEmpty() },
    )
}

/**
 * What the assistant found when it ran a pull request's tests and lint.
 *
 * @property commit the head it tested, shortened.
 * @property problem [text] says why there is no report.
 */
data class TestReport(val time: String = "", val commit: String = "", val text: String = "", val problem: Boolean = false)

internal fun testReport(v: Any?): TestReport? =
    (v as? JsonObject)?.let { TestReport(it.text("time"), it.text("commit"), it.text("text"), it.flag("problem")) }

/**
 * The assistant's merge of the fresh base into a pull request's branch, made in a folder of its own.
 * Nothing is pushed until the owner presses "Push the fix".
 *
 * The same of a task's pull request comes from the task's own run, and is never ready there.
 *
 * @property stop what assistant.stop takes to stop it, while it runs.
 * @property files the files whose conflicts it resolves, known once the merge stopped at them.
 * @property tests "passed", "failed" or "none".
 * @property problem why there is no fix, in one sentence.
 * @property ready the merge is committed and can be pushed.
 * @property pushNote why the last push was refused, in one line.
 * @property committed a task's assistant committed the merge, and it waits for its push.
 * @property pushed when the fix was pushed, while the code host still says it conflicts.
 */
data class ConflictFix(
    val asked: String = "",
    val running: Boolean = false,
    val stop: String = "",
    val files: List<String> = emptyList(),
    val tests: String = "",
    val diff: String = "",
    val problem: String = "",
    val ready: Boolean = false,
    val pushNote: String = "",
    val committed: Boolean = false,
    val pushed: String = "",
)

/** `detail` says why it failed, in the code host's words. */
data class Check(val name: String, val state: String, val detail: String = "")

data class Repository(val name: String, val defaultBranch: String)

/** What the assistant has used: tokens since midnight, and how full each of the agent's limits is. */
data class Usage(val today: Int = 0, val limits: List<Limit> = emptyList())

/** `used` is in percent. */
data class Limit(val name: String, val used: Int, val resets: String)

/** Something the assistant finished, for the list of the last day. */
data class Finished(val text: String, val time: String, val task: String, val kind: String)

/**
 * One run of the assistant.
 *
 * @property id the name it is stopped by: the conversation it answers in, or its own when it works in the background.
 * @property about what a background run is about; empty for the one that answers.
 */
data class Agent(val id: String, val task: String, val text: String, val since: String, val about: String = "", val place: AgentPlace? = null)

/** Where a piece of the assistant's work shows, as the server names it: a kind, what it is about, and a short name. */
data class AgentPlace(val kind: String, val id: String = "", val project: String = "", val name: String = "")

/** Something the assistant will take up when it gets to it. `whenever` is now, background or overnight: "when" in the server's words. */
data class Queued(val task: String, val text: String, val whenever: String)

/**
 * What the owner wrote under a line. `status` is new, fixed, answered, resolved (a dialogue with the assistant),
 * or posted, waiting (a comment for colleagues). `side` is new or old.
 */
data class LineNote(
    val id: String,
    val pr: String,
    val file: String,
    val line: Int,
    val side: String,
    val text: String,
    val status: String,
    val time: String,
    val messages: List<Message> = emptyList(),
)

/** `from` is owner or assistant. */
data class Message(val from: String, val text: String, val time: String)

/** `verdict` is silent, approved, changes or commented. */
data class Reviewer(val person: String, val verdict: String)

/**
 * @property draftReply the reply the assistant drafted; nothing is posted before the owner says so.
 * @property fixPending the drafted reply speaks of a fix the pull request does not have yet: it goes out only with the push of that fix.
 * @property status open, published, answered or skipped.
 */
data class ReviewerThread(
    val id: String,
    val pr: String,
    val person: String,
    val text: String,
    val file: String = "",
    val line: Int = 0,
    val draftReply: String = "",
    val fixPending: Boolean = false,
    val ownerReply: String = "",
    val status: String = "",
    val time: String = "",
    /** What was said in the conversation before [text], from its start. */
    val earlier: List<AskComment> = emptyList(),
    val link: String = "",
)

/** `status` is open or answered. */
data class Question(
    val id: String,
    val task: String,
    val text: String,
    val recommendation: String,
    val reasoning: String,
    val asked: String,
    val status: String = "",
)

data class OutgoingMessage(val id: String, val task: String, val person: String, val channel: String, val text: String)

/**
 * @property judged the owner has said approve or changes.
 * @property verdict what the owner said ("approve" or "changes") and, in [verdictTime], when; empty before that.
 * @property status new, starting, working, ready or error.
 * @property drafts comments on the code that are written and not posted yet: the owner's own, and what the assistant drafted.
 * @property headCommit the commit the changes were read at.
 * @property stale new commits arrived since the assistant read the changes.
 * @property summaryForAuthor what the assistant would say to the author, should the owner ask for changes.
 */
data class ReviewRequest(
    val id: String,
    val repo: String,
    val number: Int,
    val author: String,
    val title: String,
    val explanation: String,
    val time: String,
    val host: String,
    val judged: Boolean,
    val verdict: String = "",
    val verdictTime: String = "",
    val head: String = "",
    val base: String = "",
    val status: String = "",
    val drafts: List<Draft> = emptyList(),
    val description: String = "",
    val headCommit: String = "",
    val stale: Boolean = false,
    val summaryForAuthor: String = "",
    val tickets: List<String> = emptyList(),
    /** The pull request on its code host; empty when not known. */
    val link: String = "",
    /** The assistant runs its tests and lint right now. */
    val testing: Boolean = false,
    /** The assistant's last report on its tests. */
    val tested: TestReport? = null,
    /** The owner's notes that went with the assistant's review. */
    val knowledgeNotes: List<String> = emptyList(),
    /** Asked of a team the owner is in, not in person: shown quietly, it waits for nobody in particular. */
    val forTeam: Boolean = false,
)

/** A comment of a review that is not posted yet. `mine`: the owner wrote it; the others were drafted by the assistant. */
data class Draft(val id: String, val file: String, val line: Int, val side: String, val text: String, val mine: Boolean)

/**
 * The blocks being read again: [code] the pull requests and reviews, [tracker], [chat] and [alerts].
 * What was read before is shown meanwhile, with a quiet "reading…" beside the block.
 */
data class Reading(val code: Boolean = false, val tracker: Boolean = false, val chat: Boolean = false, val alerts: Boolean = false) {
    val any get() = code || tracker || chat || alerts

    companion object {
        /** The quiet word beside a block whose new read has not landed yet. */
        const val MARK = " · reading…"
    }
}

/**
 * @property note [error] with its link, and whether something the owner set up is broken; only a broken one is a warning.
 * @property cannot what the app cannot do with these messages, so its button is not shown: "reply", "react", "unreact", "task".
 */
data class Chat(
    val lookedAt: String = "",
    val looking: Boolean = false,
    val error: String = "",
    val items: List<ChatItem> = emptyList(),
    val note: Note? = null,
    val cannot: List<String> = emptyList(),
    /** How many more messages wait than are shown, past the cap. */
    val more: Int = 0,
) {
    /** One short line on why the chat is not read; `detail` says why, `link` and `label` the one way to put it right. */
    data class Note(val text: String, val detail: String = "", val link: String = "", val label: String = "", val broken: Boolean = false)

    /** The warning the last look leaves: a broken note's line, or the error of a server that sends no note; null for none. */
    val warning: String?
        get() = when {
            note != null -> note.text.takeIf { note.broken && it.isNotEmpty() }
            error.isNotEmpty() -> "The last look failed: $error"
            else -> null
        }
}

/**
 * `kind` is wants_reply, answered_me or wants_work; `place` is "where" in the server's words.
 *
 * @property taskTitle the title the assistant suggests for a task made from the message.
 * @property link where the message stands in the chat.
 * @property pr the owner's pull request the message is about, and in [prThread] the reviewer's comment it belongs to, when known.
 * @property draft a reply the assistant wrote for the owner to change and send; [drafting] while it writes.
 * @property task the task the message is about, by its key, when one is.
 * @property prLink the code host's address of a pull request the message asks the owner to look at, whoever's it is;
 *   [ticket] the tracker's key of the work it is for, at [ticketLink], and [ticketMine] when that is assigned to the owner.
 */
data class ChatItem(
    val id: String,
    val kind: String,
    val who: String,
    val place: String,
    val time: String,
    val text: String,
    val quote: String,
    val reply: String,
    val reaction: String,
    val taskTitle: String = "",
    val link: String = "",
    val pr: String = "",
    val prThread: String = "",
    val draft: String = "",
    val drafting: Boolean = false,
    val task: String = "",
    val prLink: String = "",
    val ticket: String = "",
    val ticketLink: String = "",
    val ticketMine: Boolean = false,
    /** What was said with the person just before the message, in one line, and its thread one message to a line; empty when nothing was. */
    val before: String = "",
    val beforeThread: String = "",
    /** How many messages in a row from the person this one stands for, when more than one. */
    val count: Int = 0,
    /** The owner marked it 👀 or ⏳: on it, the answer still owed. */
    val looking: Boolean = false,
)

/** The exchange just before a message: "You asked: … · They answered: …", and the thread when it is more than that one line. */
internal fun chatBefore(b: JsonObject?, who: String): Pair<String, String> {
    val you = b?.text("you").orEmpty()
    if (b == null || you.isEmpty()) return "" to ""
    val line = (if (b.flag("asked")) "You asked: " else "You wrote: ") + you + b.text("them").takeIf { it.isNotEmpty() }?.let { " · They answered: $it" }.orEmpty()
    val thread = b.list("thread") { l -> (if (l.flag("mine")) "You" else l.text("who").ifEmpty { who }.substringBefore(" ")) + ": " + l.text("text") }
    return line to if (thread.size < 2) "" else thread.joinToString("\n")
}

/** What the server's rules made of the facts. */
data class Derived(
    val home: HomeLists = HomeLists(),
    val live: Live = Live(),
    val prs: Map<String, TurnView> = emptyMap(),
    val tasks: Map<String, TurnView> = emptyMap(),
    val projects: Map<String, Progress> = emptyMap(),
)

/** Everything that waits for the owner, by id, in the server's order. */
data class HomeLists(
    val chat: List<String> = emptyList(),
    val work: List<String> = emptyList(),
    val reviews: List<String> = emptyList(),
    val questions: List<String> = emptyList(),
    val approvals: List<String> = emptyList(),
    val messages: List<String> = emptyList(),
    val replies: List<String> = emptyList(),
    val merges: List<String> = emptyList(),
    val problems: List<String> = emptyList(),
    val plans: List<String> = emptyList(),
    /** Pull requests no task holds that wait for the owner. */
    val pulls: List<String> = emptyList(),
    /** All of the above in the order to do them; null from a server that does not rank them. */
    val order: List<Ranked>? = null,
)

/**
 * One thing on Home, in the server's order.
 *
 * @property kind chat, work, review, replies, problem, merge, pull, approval, plan, question or message: the list it comes from.
 * @property id for replies, the pull request they are on.
 */
data class Ranked(val kind: String, val id: String)

/** The one line about the assistant: paused, free or working. */
data class Live(val state: String = "free", val text: String = "", val since: String = "", val count: Int = 0)

/**
 * What the rules say about a task or a pull request: whose turn it is, and why.
 *
 * @property since since when it has been this way; empty when that says nothing.
 * @property actions what there is for the owner to do, each in a sentence.
 * @property running the assistant is at work on it right now.
 * @property group for a pull request: which block of the list it belongs to; [mergeable] whether it can be merged now, and [mergeBlock] why not.
 * @property unfixedNotes notes of the owner's that the assistant has not dealt with yet.
 * @property column for a task: the column of the board it stands in, "Not started" first.
 */
data class TurnView(
    val turn: String = "",
    val text: String = "",
    val since: String = "",
    val actions: List<String> = emptyList(),
    val problem: String = "",
    val running: Boolean = false,
    val group: String = "",
    val mergeable: Boolean = false,
    val mergeBlock: String = "",
    val unfixedNotes: Int = 0,
    val column: Int = 0,
    /** A task's pull requests from every code host and repository, how many repositories, and when they disagree with the task. */
    val pulls: List<TaskPull> = emptyList(),
    val repos: Int = 0,
    val pullsOff: String = "",
    /** For a pull request: the tracker tickets it is for, the main one first (from its task, branch, title, description and commits). */
    val tickets: List<String> = emptyList(),
    /** For a task: when something last happened to it; tasks are listed newest first by it. */
    val latest: String = "",
)

/** What a text holds when it is one JSON object, and null when it is anything else. */
internal fun jsonObject(text: String): JsonObject? = try {
    Json.parseToJsonElement(text) as? JsonObject
} catch (e: SerializationException) {
    null
}

// The value under a name, or nothing when it is missing, null or of another shape.

internal fun JsonObject.text(name: String, fallback: String = ""): String =
    (this[name] as? JsonPrimitive)?.takeIf { it.isString }?.content ?: fallback

internal fun JsonObject.long(name: String): Long = (this[name] as? JsonPrimitive)?.takeUnless { it.isString }?.longOrNull ?: 0

private fun JsonArray?.stageRules() = this?.mapNotNull { it as? JsonObject }?.map { StageRule(it.text("state"), it.number("stage")) } ?: emptyList()

private fun JsonObject.howSteps(name: String) = list(name) { HowStep(it.text("text"), it.text("link"), it.text("linkText"), it.text("after")) }

private fun JsonObject.pickList() = PickList(
    what = text("what"), unit = text("unit"),
    items = list("items") { PickItem(it.text("id"), it.text("name"), it.text("owner"), it.text("state"), it.flag("private"), it.flag("archived"), it.flag("gone")) },
    listed = flag("listed"), loading = flag("loading"), more = flag("more"), readAt = text("readAt"),
    problem = text("problem"), why = text("why"), fix = howSteps("fix"),
    proposals = list("proposals") { Proposal(it.text("id"), it.text("name"), it.text("why")) },
    access = list("access") { PickNote(it.text("text"), it.text("label"), it.text("detail"), it.howSteps("steps")) },
)

private fun JsonObject.helpSteps() = list("help") { HelpStep(it.text("text"), it.text("command")) }

internal fun JsonObject.number(name: String): Int = (this[name] as? JsonPrimitive)?.takeUnless { it.isString }?.intOrNull ?: 0

internal fun JsonObject.flag(name: String): Boolean = (this[name] as? JsonPrimitive)?.takeUnless { it.isString }?.booleanOrNull ?: false

internal fun JsonObject.part(name: String): JsonObject = this[name] as? JsonObject ?: JsonObject(emptyMap())

internal fun <T> JsonObject.list(name: String, make: (JsonObject) -> T): List<T> =
    (this[name] as? JsonArray)?.mapNotNull { (it as? JsonObject)?.let(make) } ?: emptyList()

internal fun JsonObject.texts(name: String): List<String> =
    (this[name] as? JsonArray)?.mapNotNull { (it as? JsonPrimitive)?.takeIf { p -> p.isString }?.content } ?: emptyList()

private fun JsonObject.views(): Map<String, TurnView> =
    entries.mapNotNull { (id, view: JsonElement) -> (view as? JsonObject)?.let { id to it.view() } }.toMap()

private fun JsonObject.view() = TurnView(
    text("turn"), text("text"), text("since"), list("actions") { it.text("text") }, text("problem"), flag("running"),
    text("group"), flag("mergeable"), text("mergeBlock"), number("unfixedNotes"), number("column"),
    list("pulls") {
        TaskPull(it.text("id"), it.text("repo"), it.number("number"), it.text("title"), it.text("state"), it.text("review"), it.text("link"), it.text("host"), it.text("reason"), it.texts("also"))
    },
    number("repos"), text("pullsOff"), texts("tickets"), latest = text("latest"),
)

private fun JsonObject.project() = Project(
    id = text("id"), name = text("name"), focus = text("focus"),
    nextMeeting = dated("nextMeeting"),
    decisionsThisWeek = list("decisionsThisWeek") { it.dated() },
    notes = list("notes") { ProjectNote(it.text("id"), it.text("title"), it.text("updated"), it.text("task"), it.flag("writing")) },
    documents = list("documents") { it.document() },
    briefWriting = flag("briefWriting"), briefError = text("briefError"),
    own = (this["own"] as? JsonObject)?.let { OwnNote(it.text("path"), it.text("text"), it.flag("chosen"), it.texts("choices")) },
    from = texts("from"),
    known = (this["known"] as? JsonObject)?.let { KnownProject(it.text("name"), it.text("goal"), it.text("file"), it.texts("tickets"), it.texts("people")) },
    brief = (this["brief"] as? JsonObject)?.let { b ->
        Brief(
            generatedAt = b.text("generatedAt"), about = b.text("about"), ownerPart = b.text("ownerPart"), deadline = b.dated("deadline"),
            needs = b.list("needs") { Brief.Need(it.text("text"), it.text("who"), it.text("where")) },
            blockers = b.list("blockers") { Brief.Blocker(it.text("text"), it.text("who"), it.text("since"), it.text("reminded")) },
            areas = b.list("areas") { a -> Brief.Area(a.text("name"), a.list("parts") { Brief.Part(it.text("name"), it.text("what"), it.text("state")) }) },
            decisions = b.list("decisions") { it.dated() },
            documents = b.list("documents") { Brief.Document(it.text("label"), it.text("link")) },
        )
    },
)

/** The words go by `text`, `title` or `what`, the day by `time` or `date`: whichever the server uses for the thing. */
private fun JsonObject.dated() = Dated(text("text", text("title", text("what"))), text("time", text("date")), text("source"), text("reason"))

private fun JsonObject.dated(name: String) = (this[name] as? JsonObject)?.dated()

/** A run of the assistant, as the snapshot and a conversation both name it. */
internal fun JsonObject.agent() = Agent(
    text("id"), text("task"), text("text"), text("since"), text("about"),
    (this["place"] as? JsonObject)?.let { AgentPlace(it.text("kind"), it.text("id"), it.text("project"), it.text("name")) },
)

private fun JsonObject.document() = Document(text("kind"), text("name"), text("link"), text("date"), text("task"))

private fun pullRequest(p: JsonObject) = PullRequest(
    id = p.text("id"), task = p.text("task"), number = p.number("number"), title = p.text("title"), repo = p.text("repo"),
    state = p.text("state"), host = p.text("host"),
    checks = p.part("ci").list("checks") { Check(it.text("name"), it.text("state"), it.text("detail")) },
    reviewers = p.list("reviewers") { Reviewer(it.text("person"), it.text("verdict")) },
    bots = p.list("bots") { Reviewer(it.text("person"), it.text("verdict")) },
    checksState = p.part("ci").text("state"), kind = p.text("kind"), head = p.text("head"), base = p.text("base"),
    description = p.text("description"), updated = p.text("updated"), conflict = p.flag("conflict"), unpublished = p.text("unpublished"),
    approved = p.flag("approved"), baseWarning = p.text("baseWarning"), yours = p.flag("yours"), tip = p.text("tip"), publish = p.text("publish"),
    link = p.text("link"), key = p.text("key"), review = p.text("review"),
    fix = (p["fix"] as? JsonObject)?.let {
        ConflictFix(
            it.text("asked"), it.flag("running"), it.text("stop"), it.texts("files"), it.text("tests"), it.text("diff"),
            it.text("problem"), it.flag("ready"), it.text("pushNote"), it.flag("committed"), it.text("pushed"),
        )
    },
    checksAgain = p.part("ci").flag("again"), rerunning = p.part("ci").flag("rerunning"),
    testing = p.flag("testing"), tested = testReport(p["tested"]),
    commits = p.list("commits") { commit(it) }, toPush = p.number("toPush"),
    history = p.list("history") { commit(it) }, historyCount = p.number("historyCount"),
    changesAsked = changesAsk(p["changesAsked"]),
    closeReason = p.text("closeReason"), closedAt = p.text("closedAt"),
)

private fun commit(o: JsonObject) = Commit(o.text("hash"), o.text("title"), o.text("time"), o.flag("unpushed"), o.text("author"), o.text("link").takeIf { it.startsWith("https://") } ?: "")
