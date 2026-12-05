// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Settings in words: what the app reads, how often, and when it works at
// night. Everything is read through the agent's own connectors; each part
// says which connector it needs and how it is added. The words of the
// browser client's settings page.

package com.vossforge.slackoff.model

/**
 * @property empty what stands instead while nothing is read yet.
 * @property tracker the tracker part; [errors] and [night] the others. All null while nothing is read.
 */
data class SettingsPage(
    val lead: String = "",
    val empty: String? = EMPTY,
    val tracker: TrackerPart? = null,
    val errors: ErrorsPart? = null,
    val night: List<NightRow> = emptyList(),
) {
    companion object {
        const val TITLE = "Settings"
        const val EMPTY = "The test data reads nothing. These settings are for your own data. "
        const val OPEN_SYSTEM = "Open System."
        const val TRACKER = "Tasks from your tracker"
        const val ERRORS = "Errors"
        const val NIGHT = "At night"
        const val SAVE = "Save"
        const val SAVED = "Saved"

        /** "How often": minutes, -1 only on refresh. */
        val EVERY = listOf(2 to "Every 2 minutes", 5 to "Every 5 minutes", 15 to "Every 15 minutes", 30 to "Every 30 minutes", 60 to "Every hour", -1 to "Only when I press refresh")

        fun save(change: Action.Change) = Action("settings.update", settings = change)
    }
}

/**
 * @property choices every tracker by id, "none" first.
 * @property kind the chosen kind; null for no tracker, and then nothing more is shown.
 * @property about "Which tracker", for another tracker only.
 */
data class TrackerPart(
    val text: String,
    val choices: List<Pair<String, String>>,
    val chosen: String,
    val kind: TrackerKind? = null,
    val about: String? = null,
    val connector: String = "",
    val connectorText: String = "",
    val connectorPlaceholder: String = "",
    val every: Int = 15,
    val warning: String? = null,
    val helpTitle: String = "",
    val help: List<HelpStep> = emptyList(),
    val stages: StagesEditor? = null,
) {
    fun choose(id: String) = SettingsPage.save(Action.Change(tracker = id))

    fun saveAbout(text: String) = SettingsPage.save(Action.Change(trackerAbout = text.trim()))

    fun saveConnector(text: String) = SettingsPage.save(Action.Change(trackerConnector = text.trim()))

    fun saveEvery(minutes: Int) = SettingsPage.save(Action.Change(trackerEvery = minutes))

    companion object {
        const val TITLE = "Tracker"
        const val ABOUT = "Which tracker"
        const val ABOUT_TEXT = "In your own words, such as its name. The agent looks for its connector by these words."
        const val ABOUT_PLACEHOLDER = "Shortcut"
        const val CONNECTOR = "Its connector"
        const val CONNECTOR_LABEL = "The tracker's connector"
        const val EVERY = "How often"
        const val EVERY_TEXT = "While the app is open. Refresh always reads at once."
        const val STAGES = "Which state is which stage"
    }
}

/**
 * Which state of the tracker is which stage of a task. The rules are edited on the phone and sent whole.
 *
 * @property own the owner's own rules, not the usual ones: then they can be put back.
 * @property stages "0 · Not started" and so on, by number.
 */
data class StagesEditor(val kind: String, val text: String, val rules: List<StageRule>, val own: Boolean, val stages: List<Pair<Int, String>>) {
    /** Rules without a state are left out. */
    fun save(rules: List<StageRule>) = SettingsPage.save(
        Action.Change(trackerStages = Action.StagesPatch(kind, rules.filter { it.state.isNotBlank() }.map { it.copy(state = it.state.trim()) })),
    )

    val usual get() = SettingsPage.save(Action.Change(trackerStages = Action.StagesPatch(kind)))

    companion object {
        const val STATE = "State in the tracker"
        const val STATE_PLACEHOLDER = "State, as the tracker shows it"
        const val STAGE = "Stage"
        const val REMOVE = "Remove"
        const val ADD = "Add a state"
        const val SAVE = "Save the rules"
        const val USUAL = "Back to the usual rules"
        const val SAVED = "The rules are saved"
        const val USUAL_BACK = "The usual rules are back"
        val NEW = StageRule("", 1)
    }
}

/**
 * @property add the form for one more source; null at ten.
 */
data class ErrorsPart(
    val sources: List<SourceRow>,
    val empty: String? = null,
    val warning: String? = null,
    val add: AddSource? = null,
    /** The form is open at first: there is no source yet. */
    val addOpen: Boolean = false,
) {
    companion object {
        const val LEAD = "Errors of the last 7 days are read from each source at most once an hour, and grouped into one row per error per day. Add as many sources as you use."
        const val ADD = "Add a source"
        const val MOST = 10
    }
}

data class SourceRow(val id: String, val name: String, val filter: String? = null, val connector: String? = null, val help: List<HelpStep> = emptyList(), val remove: Action) {
    companion object {
        const val FILTER = "Filter: "
        const val HELP = "How to connect it"
        const val REMOVE = "Remove"
        const val REMOVED = "Removed"
    }
}

/** The form that adds a source of errors: each kind asks for what it needs. */
data class AddSource(val kinds: List<AlertKind>, val all: List<AlertSource>) {
    val choices get() = kinds.map { it.id to if (it.id == "other") "Another source" else it.name }

    fun kind(id: String) = kinds.firstOrNull { it.id == id } ?: kinds.first()

    fun action(kind: String, place: String, connector: String, filter: String = "", about: String = ""): Action {
        val k = kind(kind)
        val src = AlertSource("", k.id, place.trim(), if (k.filter) filter.trim() else "", connector.trim(), if (k.id == "other") about.trim() else "")
        return SettingsPage.save(Action.Change(alertSources = all + src))
    }

    companion object {
        const val KIND = "Kind"
        const val KIND_LABEL = "Kind of source"
        const val FILTER = "Filter"
        const val FILTER_TEXT = "Optional. Only entries of severity ERROR or worse are read; this narrows them further."
        const val FILTER_PLACEHOLDER = "resource.type=\"k8s_container\""
        const val ABOUT = "Which source"
        const val ABOUT_TEXT = "In your own words: where the errors are, and how they look."
        const val CONNECTOR = "Its connector"
        const val CONNECTOR_TEXT = "Optional: the connector's name, when it is not found by the kind's name."
        const val BUTTON = "Add this source"
        const val ADDED = "Added"
    }
}

/** A switch, or the quiet hours with [from] and [to]. */
data class NightRow(val title: String, val text: String, val on: Boolean = false, val press: Action? = null, val from: String = "", val to: String = "") {
    companion object {
        const val TO = "to"
        const val FROM_LABEL = "Quiet hours start"
        const val TO_LABEL = "Quiet hours end"

        fun quietFrom(time: String) = SettingsPage.save(Action.Change(quietFrom = time))

        fun quietTo(time: String) = SettingsPage.save(Action.Change(quietTo = time))
    }
}

/** The same page for the test data as for one's own: filled from what the snapshot sends, a part with nothing in it says so. */
fun settingsPage(s: Snapshot): SettingsPage {
    val st = s.settings
    val setup = s.setup
    val agent = setup.engines.firstOrNull { it.id == setup.engine }?.name ?: "your agent"
    val kind = setup.trackers.firstOrNull { it.id == st.tracker }
    val every = if (st.trackerEvery == 0) 15 else st.trackerEvery
    val task = s.capabilities.firstOrNull { it.id == "tasks" }
    val tracker = TrackerPart(
        "Tasks and their states are read from it through $agent's connector, and only read.",
        listOf("none" to "No tracker") + setup.trackers.map { it.id to if (it.id == "other") "Another tracker" else it.name },
        st.tracker.ifEmpty { "none" },
    ).let { part ->
        if (kind == null) return@let part
        val own = st.trackerStages[kind.id]
        part.copy(
            kind = kind,
            about = if (kind.id == "other") st.trackerAbout else null,
            connector = st.trackerConnector,
            connectorText = "The connector's name as $agent lists it. Leave it empty and it is found by the tracker's name.",
            connectorPlaceholder = if (kind.id == "other") "the connector's name" else kind.name.split(" ")[0].lowercase(),
            every = every,
            warning = if (task?.state == "needs" && task.text.isNotEmpty()) task.text else null,
            helpTitle = "How to connect ${if (kind.id == "other") "your tracker" else kind.name} in $agent",
            help = kind.help,
            stages = StagesEditor(
                kind.id,
                (if (own != null) "Your own rules." else "The usual rules for ${kind.name}.") + " A state that is not listed moves nothing; a resolved issue is always released.",
                own ?: kind.stages, own != null, s.stages.mapIndexed { n, name -> n to "$n · $name" },
            ),
        )
    }

    val all = st.alertSources
    val errorsCap = s.capabilities.firstOrNull { it.id == "errors" }
    val errors = ErrorsPart(
        all.map { src ->
            val k = setup.alertKinds.firstOrNull { it.id == src.kind }
            SourceRow(
                src.id,
                if (src.kind == "other") src.about else listOf(k?.name ?: src.kind, src.place).filter { it.isNotEmpty() }.joinToString(": "),
                src.filter.ifEmpty { null }, src.connector.ifEmpty { null }?.let { "Through the connector $it" }, k?.help.orEmpty(),
                SettingsPage.save(Action.Change(alertSources = all.filter { it.id != src.id })),
            )
        },
        if (all.isEmpty()) "No source yet: errors are not read." else null,
        if (errorsCap?.state == "needs" && all.isNotEmpty()) errorsCap.text else null,
        if (all.size < ErrorsPart.MOST && setup.alertKinds.isNotEmpty()) AddSource(setup.alertKinds, all) else null,
        all.isEmpty(),
    )

    val night = listOf(
        NightRow(
            "Overnight work", "The tasks you queue for the night get their plans written in the quiet hours. Nothing is built before your yes.", st.overnight,
            SettingsPage.save(Action.Change(overnight = !st.overnight)),
        ),
        NightRow("Read the tracker at night", "The tracker is read in the quiet hours too.", st.trackerSync, SettingsPage.save(Action.Change(trackerSync = !st.trackerSync))),
        NightRow("Quiet hours", "When the night's work runs.", from = st.quietFrom, to = st.quietTo),
    )
    return SettingsPage(
        "Your tracker and your sources of errors are read through $agent's own connectors, and only read. A part whose connector is missing says what to add and how.",
        null, tracker, errors, night,
    )
}
