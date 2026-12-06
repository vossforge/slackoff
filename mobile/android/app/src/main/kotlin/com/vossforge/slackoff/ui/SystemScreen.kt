// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The System page: what is connected, the server, what runs on a schedule,
// the settings, and what this phone itself remembers. The words come from
// SystemPage; this draws them.

package com.vossforge.slackoff.ui

import android.Manifest
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInParent
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Answers
import com.vossforge.slackoff.model.CodeHost
import com.vossforge.slackoff.model.Deed
import com.vossforge.slackoff.model.CapRow
import com.vossforge.slackoff.model.LearnedPart
import com.vossforge.slackoff.model.Own
import com.vossforge.slackoff.model.Works
import com.vossforge.slackoff.model.SystemPage
import kotlinx.coroutines.delay

/** @param part a part to open the page at ("Schedule", "phone"): that is how its pictures are taken. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SystemScreen(part: String? = null) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val page = shown.system
    val scroll = rememberScrollState()
    val parts = remember { mutableStateMapOf<String, Float>() }
    var refreshing by remember { mutableStateOf(false) }
    fun send(action: Action, done: String? = null) = phone.launch { act(action, done) }
    fun Modifier.part(name: String) = onGloballyPositioned { parts[name] = it.positionInParent().y }

    // the name is matched loosely: "Your own data", "Your_own_data" and "your" (a shell splits at spaces) all lead there
    val key = { n: String -> n.lowercase().filter { it.isLetter() } }
    val named = part?.let(key)?.takeIf { it.isNotEmpty() }?.let { p -> parts.keys.firstOrNull { key(it) == p } ?: parts.keys.firstOrNull { key(it).startsWith(p) } }
    LaunchedEffect(named) {
        val y = parts[named ?: return@LaunchedEffect] ?: return@LaunchedEffect
        delay(300)
        scroll.scrollTo(y.toInt())
    }

    PullToRefreshBox(
        isRefreshing = refreshing,
        onRefresh = {
            refreshing = true
            phone.launch {
                refresh()
                refreshing = false
            }
        },
        modifier = Modifier.fillMaxSize(),
    ) {
        Page(Modifier.padding(top = 6.dp), scroll) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("System", Modifier.weight(1f).semantics { heading() }, style = Type.heading)
                AskButton("system")
            }
            page.change?.let { change ->
                val ways = LocalWays.current
                RowCard({ ways.go(change.to) }) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
                            Text(change.label, style = Type.title)
                            Text("Say what should look or work differently.", style = Type.small, color = palette.soft)
                        }
                        Spacer(Modifier.width(8.dp))
                        Chevron(false, palette.soft)
                    }
                }
            }
            if (page.own) OwnParts(page, named, ::send) { Modifier.part(it) } else Test(page, ::send) { Modifier.part(it) }

            SectionTitle("Theme")
            Segments("Theme", SystemPage.THEMES, page.theme) { send(Action("settings.update", settings = Action.Change(theme = it))) }

            Box(Modifier.part(TEAM)) { SectionTitle(TEAM) }
            TeamSetting()

            Box(Modifier.part("phone")) { SectionTitle("This phone") }
            RowCard {
                Text("This phone reads ${shown.address?.shown.orEmpty()}.", style = Type.body)
                Text(
                    shown.unlockWith?.let { "The address, the length of the answers and, behind your $it, the passphrase are kept on the phone." }
                        ?: "Only the address and the length of the answers are kept on the phone.",
                    style = Type.small, color = palette.soft,
                )
                Flow(Modifier.padding(top = 4.dp)) {
                    PlainButton("Change the address") { phone.store.forget() }
                    if (shown.unlockWith != null) PlainButton("Forget the passphrase") { phone.store.forgetPassphrase() }
                    if (page.own) {
                        PlainButton("Sign out") { phone.launch { signOut() } }
                        PlainButton("Look at the test data") { phone.launch { switchData("demo") } }
                    }
                }
            }
            NotifyRow()
        }
    }
}

// with the test data
@Composable
private fun Test(page: SystemPage, send: (Action, String?) -> Unit, part: (String) -> Modifier) {
    SectionTitle("Integrations")
    if (page.allConnected) {
        Fold("Everything is connected") { for (row in page.accesses) AccessRowView(row) }
    } else {
        for (row in page.accesses) AccessRowView(row)
    }

    SectionTitle("Server")
    Facts(page.server)
    page.cleanup?.let { cleanup ->
        RowCard {
            Text("Conversation cleanup", style = Type.title)
            Text(cleanup.text, style = Type.small, color = palette.soft)
            Flow(Modifier.padding(top = 4.dp)) { PlainButton(cleanup.label, !cleanup.running) { send(Action("cleanup.run"), null) } }
        }
    }

    Box(part("Schedule")) { SectionTitle("Schedule") }
    for (row in page.schedule) SwitchRow(row)

    SectionTitle("Settings")
    page.answerStyle?.let { Box(part("Answers")) { AnswersRow(it) } }
    MyRulesRow(page.myRules)
    Knowing(page, part)

    Box(part(OWN_DATA)) { SectionTitle(OWN_DATA) }
    OwnDataRow(page.ownData)
}

// with the owner's own data
@Composable
private fun OwnParts(page: SystemPage, named: String?, send: (Action, String?) -> Unit, part: (String) -> Modifier) {
    page.works?.let { works ->
        Box(part(Own.WORKS)) { SectionTitle(Own.WORKS) }
        WorksView(works, open = named == Own.WORKS)
    }
    Row(part(Own.AGENT), verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.weight(1f)) { SectionTitle(Own.AGENT) }
        Text(
            "Check again",
            Modifier.padding(top = 10.dp).clickable(role = Role.Button) { send(Action("integration.check"), "Checked") },
            style = Type.small, color = palette.accent,
        )
    }
    val uri = LocalUriHandler.current
    for (agent in page.agents) {
        RowCard {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(agent.name, Modifier.weight(1f), style = Type.title)
                if (agent.chip.isNotEmpty()) Pill(agent.chip)
            }
            Text(agent.text, style = Type.small, color = palette.soft)
            agent.plan?.let { plan ->
                Text("! " + plan.text, style = Type.small, color = palette.warn)
                if (plan.link.isNotEmpty()) LeadLink(plan.label, small = true) { runCatching { uri.openUri(plan.link) } }
            }
            val button = agent.button
            val does = button?.does
            if (button != null && does is Deed.Send) Flow(Modifier.padding(top = 4.dp)) { PlainButton(button.label) { send(does.action, button.done) } }
        }
    }

    Box(part(CodeHost.TITLE)) { SectionTitle(CodeHost.TITLE) }
    for (host in page.codeHosts) CodeHostRow(host)

    Box(part(Own.CONNECTORS)) { SectionTitle(page.insideTitle) }
    // every connector working is one quiet line; one that does not work is shown alone, the others folded
    val plugs = page.plugs
    val linked = named == Own.CONNECTORS
    if (plugs != null && plugs.fine) {
        Fold(plugs.line, open = linked) {
            for (row in plugs.working) PlugRowView(row)
            Text(page.inside, style = Type.body)
        }
    } else {
        if (plugs != null) {
            if (plugs.note.isNotEmpty()) Text(plugs.note, style = Type.small, color = palette.warn)
            for (row in plugs.broken) PlugRowView(row)
            if (plugs.working.isNotEmpty()) Fold(plugs.line, open = linked) { for (row in plugs.working) PlugRowView(row) }
        }
        Text(page.inside, style = Type.body)
    }

    page.answerStyle?.let { style ->
        Box(part("Answers")) { SectionTitle("The assistant") }
        AnswersRow(style)
        if (page.models.isNotEmpty()) {
            RowCard {
                Text("Which model does what", style = Type.title)
                Text(
                    "The strongest model thinks, the balanced one builds, the small one does the simple work. What you pick next to a message wins.",
                    style = Type.small, color = palette.soft,
                )
                for (m in page.models) Text("• $m", style = Type.small)
            }
        }
        page.shorter?.let { SwitchRow(it) }
    }
    MyRulesRow(page.myRules)

    Knowing(page, part)

    page.settings?.let { lead ->
        val ways = LocalWays.current
        SectionTitle(SystemPage.READS)
        RowCard({ ways.go(lead.to) }) {
            Text(SystemPage.READS_TEXT, style = Type.body)
            LeadLink(lead.label) { ways.go(lead.to) }
        }
    }

    SectionTitle("Server")
    Facts(page.server)
}

/** The part of the System page with the way from the test data to one's own. */
const val OWN_DATA = "Your own data"

/** Every part of the app in one line each; what is not set up waits folded. */
@Composable
private fun WorksView(works: Works, open: Boolean) {
    // nothing needs the owner: one quiet line, the list behind it; a link to the part opens it
    if (works.allWork) {
        Fold(Works.ALL_WORK, open = open) {
            for (row in works.working + works.offered) CapRowView(row)
            if (works.unset.isNotEmpty()) Fold(works.unsetLine) { for (row in works.unset) CapRowView(row) }
        }
        return
    }
    for (row in works.todo + works.offered) CapRowView(row)
    if (works.working.isNotEmpty()) Fold(works.workingLine, open = open) { for (row in works.working) CapRowView(row) }
    if (works.unset.isNotEmpty()) Fold(works.unsetLine) { for (row in works.unset) CapRowView(row) }
}

/** One connector of the agent: its name, and its state when it does not work. */
@Composable
private fun PlugRowView(row: SystemPage.PlugsPart.PlugRow) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(row.name, Modifier.weight(1f), style = Type.body)
        if (row.word == "Connected") {
            Text("✓", Modifier.semantics { contentDescription = row.word }, style = Type.small, color = palette.good)
        } else {
            Text(row.word, style = Type.small, color = palette.warn)
        }
    }
}

/** One part: its name, its state in a few words, why behind a toggle, and the one way to mend it. */
@Composable
private fun CapRowView(row: CapRow) {
    val ways = LocalWays.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    RowCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(row.name, Modifier.weight(1f), style = Type.title)
            val colour = when (row.look) {
                "ready" -> palette.good
                "needs" -> palette.waiting
                else -> palette.soft
            }
            // what works shows only its mark; the word is there for those who do not see it
            Text(
                if (row.shout) "${row.mark} ${row.word}" else row.mark,
                Modifier.semantics { contentDescription = row.word },
                style = Type.small, color = colour,
            )
        }
        if (row.text.isNotEmpty()) Text(row.text, style = Type.small, color = palette.soft)
        if (row.detail.isNotEmpty()) Fold("Details") { Text(row.detail, style = Type.small, color = palette.soft) }
        row.button?.let { Flow(Modifier.padding(top = 4.dp)) { SendButton(it, busy, asking, primary = false) } }
        row.fix?.let { (label, fix) -> LeadLink(label) { ways.fix(fix) } }
    }
}

@Composable
private fun Facts(facts: List<SystemPage.Fact>) {
    for (fact in facts) {
        RowCard {
            Text(fact.title, style = Type.title, color = if (fact.wrong) palette.warn else palette.ink)
            if (fact.text.isNotEmpty()) Text(fact.text, style = Type.small, color = palette.soft)
        }
    }
}

/** An account the work runs on: green when it works, amber when it is about to end, red when it does not work. */
@Composable
private fun AccessRowView(row: SystemPage.AccessRow) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val colour = when (row.kind) {
        "ok" -> palette.good
        "expiring" -> palette.waiting
        else -> palette.warn
    }
    val soft = palette.soft
    RowCard {
        Text(row.name, style = Type.title)
        Text(
            buildAnnotatedString {
                withStyle(SpanStyle(color = colour)) { append("● ") }
                withStyle(SpanStyle(color = colour, fontWeight = FontWeight.SemiBold)) { append(row.state) }
                if (row.text.isNotEmpty()) withStyle(SpanStyle(color = soft)) { append(" · " + row.text) }
            },
            style = Type.small,
        )
        val button = row.button
        val does = button?.does
        if (button != null && does is Deed.Send) {
            Flow(Modifier.padding(top = 4.dp)) { PrimaryButton(button.label, !busy.on) { phone.send(busy, does.action, button.done) } }
        }
    }
}

/** Notifications on this phone; Android 13 and later ask the owner first. */
@Composable
private fun NotifyRow() {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    var busy by remember { mutableStateOf(false) }
    fun turnOn() {
        busy = true
        phone.launch {
            notify(true)
            busy = false
        }
    }
    val asking = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { turnOn() }
    RowCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
                Text("Tell me when something new waits for me", style = Type.title)
                Text(
                    "The notification names only what kind of thing waits, never its title.",
                    style = Type.small, color = palette.soft,
                )
            }
            Spacer(Modifier.width(12.dp))
            Switch(
                shown.notify,
                { on ->
                    when {
                        !on -> phone.launch { notify(false) }
                        Build.VERSION.SDK_INT >= 33 -> asking.launch(Manifest.permission.POST_NOTIFICATIONS)
                        else -> turnOn()
                    }
                },
                Modifier.semantics { contentDescription = "Tell me when something new waits for me" },
                enabled = !busy,
                colors = switchColours(),
            )
        }
        shown.notifyProblem?.let { Text(it, style = Type.small, color = palette.warn) }
    }
}

@Composable
private fun SwitchRow(row: SystemPage.Switch) {
    val phone = LocalPhone.current
    RowCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
                Text(row.title, style = Type.title)
                Text(row.text, style = Type.small, color = palette.soft)
            }
            Spacer(Modifier.width(12.dp))
            Switch(
                row.on, { phone.launch { act(row.press) } },
                Modifier.semantics { contentDescription = row.title },
                colors = switchColours(),
            )
        }
    }
}

/** What the assistant knows and has learned, where the app keeps it. */
@Composable
private fun Knowing(page: SystemPage, part: (String) -> Modifier) {
    page.knowledge?.let {
        // one line that opens, a part apart from what stands above it
        Box(part("Knowledge").padding(top = 10.dp)) { KnowledgeView(it) }
    }
    page.learned?.let {
        SectionTitle(LearnedPart.TITLE)
        LearnedView(it)
    }
}

/** The way from the test data to the owner's own, where the phone can take it. */
@Composable
private fun OwnDataRow(data: SystemPage.OwnData) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val passphrase = remember { TextFieldState() }
    var problem by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    RowCard {
        Text(data.text, style = Type.body)
        if (data.button.isNotEmpty()) {
            if (data.needsPassphrase) {
                Box(Modifier.padding(top = 4.dp)) {
                    Field(passphrase, hint = "Passphrase", label = "Passphrase", keyboard = KeyboardType.Password, secret = true) {}
                }
                shown.keepWith?.let { KeepSwitch(phone, it, shown.keepPassphrase) }
            }
            problem?.let { Text(it, style = Type.small, color = palette.warn) }
            Flow(Modifier.padding(top = 4.dp)) {
                val way = shown.unlockWith
                if (data.needsPassphrase && way != null) {
                    PrimaryButton(if (busy) "One moment…" else "Unlock with $way", !busy) {
                        busy = true
                        phone.launch {
                            problem = switchData("real", unlocking = true)
                            busy = false
                        }
                    }
                }
                PrimaryButton(if (busy) "One moment…" else data.button, !busy && !(data.needsPassphrase && passphrase.text.isEmpty())) {
                    busy = true
                    val typed = passphrase.text.toString()
                    passphrase.clearText()
                    phone.launch {
                        problem = switchData("real", if (data.needsPassphrase) typed else null)
                        busy = false
                    }
                }
                if (data.canSignOut) PlainButton("Sign out") { phone.launch { signOut() } }
            }
        }
    }
}
