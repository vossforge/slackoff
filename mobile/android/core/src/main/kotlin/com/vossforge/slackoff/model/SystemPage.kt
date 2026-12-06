// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The System page in the words of the browser client: what is connected,
// how the server is, what runs on a schedule and the few settings. What is
// set up once (the passphrase, a token) stays on the computer.

package com.vossforge.slackoff.model

import com.vossforge.slackoff.net.SessionInfo
import java.time.Instant
import java.time.ZoneId

/**
 * @property own the owner's own data is shown, not the test data.
 * @property change the way into the conversation about changing the app itself.
 * @property accesses the accounts the work runs on: every one with the test data, the code hosts with one's own.
 * @property allConnected nothing asks for a sign-in: the list can stay folded.
 * @property insideTitle what is connected inside the agent and not here: a name for the part, and in [inside] what to know.
 * @property answerStyle how the assistant should talk to the owner; null where there is no assistant to talk to.
 */
data class SystemPage(
    val own: Boolean = false,
    val change: Lead? = null,
    val accesses: List<AccessRow> = emptyList(),
    val allConnected: Boolean = false,
    val agents: List<AgentRow> = emptyList(),
    val insideTitle: String = "",
    val inside: String = "",
    val server: List<Fact> = emptyList(),
    val cleanup: Cleaning? = null,
    val schedule: List<Switch> = emptyList(),
    val answerStyle: String? = null,
    /** The owner's own rules for every agent, read only; changed on the web. */
    val myRules: String = "",
    val models: List<String> = emptyList(),
    val shorter: Switch? = null,
    val reads: Reads? = null,
    val theme: String = "system",
    val ownData: OwnData = OwnData(),
    val codeHosts: List<CodeHost> = emptyList(),
    val knowledge: KnowledgePart? = null,
    val learned: LearnedPart? = null,
    /** "Open Settings", where the tracker and the sources of errors are chosen; own data only. */
    val settings: Lead? = null,
    /** What works and what does not; own data only. Home says one line at most. */
    val works: Works? = null,
    /** The agent's connectors, when it said which it has; own data only. */
    val plugs: PlugsPart? = null,
) {
    /** The line about how the assistant answers; null where there is no assistant to talk to. */
    fun answers(full: Boolean): String? = answerStyle?.let { Answers.line(full, it) }

    /**
     * @property state "Connected", "Expires soon", "Sign-in needed"
     * @property kind ok, expiring, expired.
     */
    data class AccessRow(val id: String, val name: String, val state: String, val kind: String, val text: String, val button: CardButton? = null)

    /** `chip`: "In use", "Answers when picked", or nothing. */
    data class AgentRow(val id: String, val name: String, val text: String, val chip: String = "", val button: CardButton? = null, val plan: PlanLine? = null)

    /** "Usage limit until 14:00. It works again after the reset…", in the warning style, with where to fix it. */
    data class PlanLine(val text: String, val link: String = "", val label: String = "") {
        companion object {
            /** Null while all is fine, once a limit has reset, or when "Not signed in" says it already. */
            fun of(e: Setup.Engine, now: Instant, zone: ZoneId = ZoneId.systemDefault()): PlanLine? {
                val p = e.plan ?: return null
                if (p.kind == "signin" && e.signed == "none") return null
                val until = Words.instant(p.until)
                if (until != null && !until.isAfter(now)) return null
                return PlanLine(
                    state(p, zone) + ". " + p.fix,
                    p.link.takeIf { it.startsWith("https://") }.orEmpty(),
                    if (p.link.startsWith("https://")) p.label.ifEmpty { "Open" } + " ↗" else "",
                )
            }

            /** The state in a few words: "Usage limit until 14:00". */
            fun state(p: Setup.Plan, zone: ZoneId = ZoneId.systemDefault()): String =
                p.say + (Words.clock(p.until, zone).takeIf { it.isNotEmpty() }?.let { " until $it" } ?: "")
        }
    }

    /**
     * The agent's connectors: all of them working ([fine]) is one quiet line; otherwise only the ones that do not work are open.
     * @property note "Not signed in", or why the list could not be read; empty when neither.
     */
    data class PlugsPart(val fine: Boolean, val note: String, val broken: List<PlugRow>, val working: List<PlugRow>) {
        /** "3 connected ✓". */
        val line get() = "${working.size} connected ✓"

        /** `word`: "Connected", "Needs a sign-in", "Not answering". */
        data class PlugRow(val name: String, val word: String)

        companion object {
            private val WORDS = mapOf("connected" to "Connected", "sign-in" to "Needs a sign-in", "failed" to "Not answering", "off" to "Switched off")
            private val SIGNED = mapOf("other" to "API key: no claude.ai connectors", "none" to "Not signed in")

            fun of(p: Setup.Plugs): PlugsPart {
                val row = { c: Setup.Plug -> PlugRow(c.name.removePrefix("claude.ai "), WORDS[c.state] ?: "Listed") }
                val (working, broken) = p.list.partition { it.state == "connected" }
                return PlugsPart(
                    fine = !p.checking && p.problem.isEmpty() && (p.signed == "claude.ai" || p.signed == "yes") && p.list.isNotEmpty() && broken.isEmpty(),
                    note = p.problem.ifEmpty { SIGNED[p.signed].orEmpty() },
                    broken = broken.map(row), working = working.map(row),
                )
            }
        }
    }

    data class Fact(val title: String, val text: String = "", val wrong: Boolean = false)

    data class Cleaning(val text: String, val label: String, val running: Boolean)

    /** Something that is on or off; a press sends the other state. */
    data class Switch(val title: String, val text: String, val on: Boolean, val press: Action)

    data class Reads(val tracker: String, val errorsFrom: String)

    /**
     * @property button "Switch to your own data", when it can be done from the phone.
     * @property needsPassphrase the passphrase is asked for first.
     */
    data class OwnData(val text: String = "", val button: String = "", val needsPassphrase: Boolean = false, val canSignOut: Boolean = false)

    companion object {
        val TRACKERS = listOf("none" to "No tracker", "github" to "GitHub issues", "agent" to "The tracker in my agent")
        val THEMES = listOf("system" to "As the phone", "light" to "Light", "dark" to "Dark")
        const val READS = "What the app reads"
        const val READS_TEXT = "Your tracker, how often it is read, your sources of errors and the quiet hours are chosen in Settings."
        const val CHANGE_PLACEHOLDER = "What should be different in this app?"
        const val CHANGE_WELCOME =
            "Say what should look or work differently. The assistant edits the app, runs its tests and saves the change on this machine. It never publishes anything."
        const val STYLE_PLACEHOLDER =
            "In your own words. For example: the answer first, in plain words, details after. Do not ask yes-or-no questions: recommend and carry on."
    }
}

private val ACCESS_STATES = mapOf("ok" to "Connected", "expiring" to "Expires soon", "expired" to "Sign-in needed")
private val ACCESS_RANK = mapOf("expired" to 0, "expiring" to 1, "ok" to 2)
private val CODE_HOSTS = setOf("github", "gitlab")
private val KEY_PLACES = mapOf("keychain" to "in the system keychain", "file" to "in the file master.key in the data folder")

fun systemPage(s: Snapshot, session: SessionInfo?, offline: Boolean, now: Instant): SystemPage {
    val change = if (s.can("app")) Lead("Change this app", Place.AppChat) else null
    fun setting(c: Action.Change) = Action("settings.update", settings = c)
    val st = s.settings

    if (!s.isOwn) {
        val server = mutableListOf(SystemPage.Fact(if (offline) "Not reachable" else "Running", "${s.server.freeDiskGb} GB free · data: ${s.server.source}", wrong = offline))
        s.server.lastOvernight?.let { last ->
            server += SystemPage.Fact("Last overnight run", Words.ago(last.time, now) + (if (last.ok) ": " else ", failed: ") + last.text, wrong = !last.ok)
        }
        return SystemPage(
            knowledge = knowledgePart(s, now),
            learned = learnedPart(s, now),
            theme = st.theme,
            change = change,
            // the sort keeps the order of what is equal
            accesses = s.accesses.sortedBy { ACCESS_RANK[it.status] ?: 3 }.map { a ->
                SystemPage.AccessRow(
                    a.id, a.name, ACCESS_STATES[a.status] ?: a.status, a.status,
                    listOf(if (a.status == "expiring" && a.expires.isNotEmpty()) Words.span(a.expires, now) + " left" else "", a.note).filter { it.isNotEmpty() }.joinToString(" · "),
                    if (a.status == "ok") null else CardButton("Sign in to " + a.name, primary = true, does = Deed.Send(Action("access.signIn", id = a.id)), done = "Signed in to " + a.name),
                )
            },
            allConnected = s.accesses.all { it.status == "ok" },
            server = server,
            cleanup = SystemPage.Cleaning(
                "Long chats with the assistant are replaced by a short summary, so answers stay quick and cost fewer tokens. Code and tickets are not touched. " +
                    (if (s.cleanup.lastRun.isEmpty()) "Has not run yet" else "Last ran " + Words.ago(s.cleanup.lastRun, now)) +
                    " · ${s.cleanup.compacted} made shorter · ${s.cleanup.stillLong} still long",
                if (s.cleanup.running) "Cleaning…" else "Clean now", s.cleanup.running,
            ),
            schedule = listOf(
                SystemPage.Switch("Sync with the tracker", "Tasks and their states are read again on a schedule.", st.trackerSync, setting(Action.Change(trackerSync = !st.trackerSync))),
                SystemPage.Switch("Overnight work", "Tasks you marked for the night are taken while you are away.", st.overnight, setting(Action.Change(overnight = !st.overnight))),
                SystemPage.Switch(
                    "Nightly conversation cleanup", "Long chats with the assistant are replaced by a short summary every night.", !st.noCleanup,
                    setting(Action.Change(cleanup = st.noCleanup)),
                ),
            ),
            answerStyle = st.answerStyle,
            myRules = st.myRules,
            ownData = when {
                session?.canConnect != true ->
                    SystemPage.OwnData("This run of the app keeps nothing, so it shows the test data only. Start it without -memory to connect your own accounts.")
                session.passphraseSet ->
                    SystemPage.OwnData("Your connections are kept behind your passphrase.", "Switch to your own data", needsPassphrase = !session.signedIn, canSignOut = session.signedIn)
                else -> SystemPage.OwnData(
                    "Connect the agent your work runs on and your own accounts. The test data stays available. The first set-up is done in the browser, on the computer.",
                )
            },
        )
    }

    val agent = s.setup.engines.firstOrNull { it.id == s.setup.engine }?.name ?: "your agent"
    val asks = s.can("assistant")
    return SystemPage(
        own = true,
        theme = st.theme,
        change = change,
        agents = s.setup.engines.map { e ->
            val row = SystemPage.AgentRow(
                e.id, e.name,
                if (e.installed) "Found on this machine" + (if (e.version.isEmpty()) "" else ", version " + e.version) else "Not found on this machine",
                plan = SystemPage.PlanLine.of(e, now),
            )
            when {
                s.setup.engine == e.id -> row.copy(chip = "In use")
                e.installed && e.readsOnly -> row.copy(chip = "Answers when picked")
                e.installed -> row.copy(button = CardButton("Use this one", does = Deed.Send(Action("setup.engine", id = e.id)), done = e.name + " is in use now"))
                else -> row
            }
        },
        accesses = s.accesses.filter { it.id in CODE_HOSTS }.map { a ->
            val connected = a.status == "ok" || a.status == "expiring"
            SystemPage.AccessRow(
                a.id, a.name, ACCESS_STATES[a.status] ?: a.status, a.status,
                a.note + (if (a.status == "expiring" && a.expires.isNotEmpty()) " " + Words.span(a.expires, now) + " left." else "") +
                    (if (connected && a.address.isNotEmpty()) " At " + a.address.removePrefix("https://") + "." else ""),
            )
        },
        codeHosts = s.accesses.filter { it.id in CODE_HOSTS }.map { a ->
            val connected = a.status == "ok" || a.status == "expiring"
            CodeHost(
                a.id, a.name,
                a.note + (if (a.status == "expiring" && a.expires.isNotEmpty()) " " + Words.span(a.expires, now) + " left." else "") +
                    (if (connected && a.address.isNotEmpty()) " At " + a.address.removePrefix("https://") + "." else ""),
                warn = a.status == "expired" || a.status == "expiring", connected = connected, asking = a.status == "expired",
                asksAddress = a.asks == "address", address = a.address.removePrefix("https://"),
            )
        },
        knowledge = knowledgePart(s, now),
        learned = learnedPart(s, now),
        settings = Lead("Open Settings", Place.Settings),
        works = Own.works(s),
        plugs = s.setup.plugs?.let(SystemPage.PlugsPart::of),
        insideTitle = "Connect your tools inside $agent",
        inside = "The app reads your tracker, team chat, mail, calendar and documents through $agent's own connectors. " +
            "They are connected in $agent, not here: what is not connected there is not read.",
        answerStyle = st.answerStyle.takeIf { asks },
        myRules = st.myRules,
        models = if (asks) s.setup.models.map { it.what + ": " + it.model } else emptyList(),
        shorter = if (asks) {
            SystemPage.Switch(
                "Shorter conversations",
                "When a chat with the assistant grows long, it continues from a short summary: answers stay quick and cost fewer tokens. What you see in the chat stays.",
                !st.noCleanup, setting(Action.Change(cleanup = st.noCleanup)),
            )
        } else {
            null
        },
        reads = SystemPage.Reads(st.tracker.ifEmpty { "none" }, st.errorsFrom),
        server = listOf(
            SystemPage.Fact(if (offline) "Not reachable" else "Running", "${s.server.freeDiskGb} GB free", wrong = offline),
            SystemPage.Fact("Saved sign-ins are encrypted.", "Their key is kept " + (KEY_PLACES[s.setup.keyPlace] ?: "on this machine") + "."),
        ),
    )
}

/** What Home says when a sign-in has ended, and the way to mend it. */
val Snapshot.endedSignIn: String?
    get() {
        val expired = accesses.filter { it.status == "expired" }
        val first = expired.firstOrNull() ?: return null
        if (isOwn) return first.note
        return if (expired.size == 1) "The sign-in to ${first.name} has ended." else "Some sign-ins have ended."
    }
