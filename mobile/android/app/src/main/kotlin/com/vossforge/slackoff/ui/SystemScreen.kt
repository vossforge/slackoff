// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The System page: what is connected, the server, what runs on a schedule,
// the settings, and what this phone itself remembers. The words come from
// SystemPage; this draws them.

package com.vossforge.slackoff.ui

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
import androidx.compose.material3.SwitchDefaults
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
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Deed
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

    LaunchedEffect(part, parts[part ?: ""] != null) {
        val y = parts[part ?: return@LaunchedEffect] ?: return@LaunchedEffect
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
            Text("System", Modifier.semantics { heading() }, style = Type.heading)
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
            if (page.own) Own(page, ::send) else Test(page, ::send) { Modifier.part(it) }

            SectionTitle("Theme")
            Segments("Theme", SystemPage.THEMES, page.theme) { send(Action("settings.update", settings = Action.Change(theme = it))) }

            Box(Modifier.part("phone")) { SectionTitle("This phone") }
            RowCard {
                Text("This phone reads ${shown.address?.shown.orEmpty()}.", style = Type.body)
                Text("Only the address is kept on the phone.", style = Type.small, color = palette.soft)
                Flow(Modifier.padding(top = 4.dp)) {
                    PlainButton("Change the address") { phone.store.forget() }
                    if (page.own) {
                        PlainButton("Sign out") { phone.launch { signOut() } }
                        PlainButton("Look at the test data") { phone.launch { switchData("demo") } }
                    }
                }
            }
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
    page.answerStyle?.let { AnswerStyleRow(it) }

    SectionTitle("Your own data")
    OwnDataRow(page.ownData)
}

// with the owner's own data
@Composable
private fun Own(page: SystemPage, send: (Action, String?) -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.weight(1f)) { SectionTitle("Agent") }
        Text(
            "Check again",
            Modifier.padding(top = 10.dp).clickable(role = Role.Button) { send(Action("integration.check"), "Checked") },
            style = Type.small, color = palette.accent,
        )
    }
    for (agent in page.agents) {
        RowCard {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(agent.name, Modifier.weight(1f), style = Type.title)
                if (agent.chip.isNotEmpty()) Pill(agent.chip)
            }
            Text(agent.text, style = Type.small, color = palette.soft)
            val button = agent.button
            val does = button?.does
            if (button != null && does is Deed.Send) Flow(Modifier.padding(top = 4.dp)) { PlainButton(button.label) { send(does.action, button.done) } }
        }
    }

    SectionTitle("Code hosts")
    for (row in page.accesses) AccessRowView(row)
    Text("A token is entered or changed in the browser, on the computer.", style = Type.small, color = palette.soft)

    SectionTitle(page.insideTitle)
    Text(page.inside, style = Type.body)

    page.answerStyle?.let { style ->
        SectionTitle("The assistant")
        AnswerStyleRow(style)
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

    page.reads?.let { reads ->
        SectionTitle("What the app reads")
        RowCard {
            Text("Tasks come from", style = Type.title)
            Text("Without a tracker, tasks are not read.", style = Type.small, color = palette.soft)
            Box(Modifier.padding(top = 4.dp)) {
                Segments("Tasks come from", SystemPage.TRACKERS, reads.tracker) { send(Action("settings.update", settings = Action.Change(tracker = it)), null) }
            }
        }
        ErrorsFromRow(reads.errorsFrom)
    }

    SectionTitle("Server")
    Facts(page.server)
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
                colors = SwitchDefaults.colors(checkedTrackColor = palette.good, checkedThumbColor = Color.White),
            )
        }
    }
}

/** How the assistant should talk to the owner, in the owner's own words; it goes along with every request. */
@Composable
private fun AnswerStyleRow(saved: String) {
    val phone = LocalPhone.current
    var writing by remember { mutableStateOf(false) }
    val typed = rememberTextFieldState()
    RowCard {
        Text("How the assistant answers", style = Type.title)
        if (writing) {
            Box(Modifier.padding(top = 4.dp)) { InputBox(typed, SystemPage.STYLE_PLACEHOLDER) }
            Flow {
                PrimaryButton("Save", typed.typed.take(2000) != saved.trim()) {
                    phone.launch {
                        if (act(Action("settings.update", settings = Action.Change(answerStyle = typed.typed.take(2000))), "Saved")) writing = false
                    }
                }
                PlainButton("Discard") { writing = false }
            }
        } else {
            Text(
                if (saved.isBlank()) "Nothing in your own words yet" else "In your words: “${saved.trim()}”",
                style = Type.small, color = palette.soft, maxLines = 3,
            )
            Flow(Modifier.padding(top = 4.dp)) {
                PlainButton("Change") {
                    typed.setTextAndPlaceCursorAtEnd(saved)
                    writing = true
                }
            }
        }
    }
}

@Composable
private fun ErrorsFromRow(saved: String) {
    val phone = LocalPhone.current
    val typed = remember(saved) { TextFieldState(saved) }
    RowCard {
        Text("Errors are read from", style = Type.title)
        Text(
            "Name the place, such as the alerts channel of your team chat. Leave it empty and errors are not read.",
            style = Type.small, color = palette.soft,
        )
        Box(Modifier.padding(top = 4.dp)) {
            Field(typed, hint = "The alerts channel", label = "Errors are read from", keyboard = KeyboardType.Text) {}
        }
        Flow {
            PlainButton("Save", typed.typed.take(120) != saved.trim()) {
                phone.launch { act(Action("settings.update", settings = Action.Change(errorsFrom = typed.typed.take(120))), "Saved") }
            }
        }
    }
}

/** The way from the test data to the owner's own, where the phone can take it. */
@Composable
private fun OwnDataRow(data: SystemPage.OwnData) {
    val phone = LocalPhone.current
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
            }
            problem?.let { Text(it, style = Type.small, color = palette.warn) }
            Flow(Modifier.padding(top = 4.dp)) {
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
