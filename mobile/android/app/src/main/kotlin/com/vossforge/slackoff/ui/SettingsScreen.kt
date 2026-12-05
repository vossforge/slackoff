// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Settings: what the app reads, how often, and when it works at night. The
// words come from SettingsPage; this draws them.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.AddSource
import com.vossforge.slackoff.model.ErrorsPart
import com.vossforge.slackoff.model.HelpStep
import com.vossforge.slackoff.model.NightRow
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.SettingsPage
import com.vossforge.slackoff.model.SourceRow
import com.vossforge.slackoff.model.StagesEditor
import com.vossforge.slackoff.model.TrackerPart

@Composable
fun SettingsScreen() {
    val shown = LocalShown.current
    val ways = LocalWays.current
    val page = shown.settings
    SubPage(SettingsPage.TITLE) {
        page.empty?.let { empty ->
            Text(empty, style = Type.body, color = palette.soft)
            LeadLink(SettingsPage.OPEN_SYSTEM) { ways.back() }
            return@SubPage
        }
        Text(page.lead, style = Type.body, color = palette.soft)
        page.tracker?.let {
            SectionTitle(SettingsPage.TRACKER)
            TrackerView(it)
        }
        page.errors?.let {
            SectionTitle(SettingsPage.ERRORS)
            ErrorsView(it)
        }
        if (page.night.isNotEmpty()) {
            SectionTitle(SettingsPage.NIGHT)
            for (row in page.night) NightView(row)
        }
    }
}

/** A setting: its name, what it means, and the control for it. */
@Composable
private fun Setting(title: String, text: String?, content: @Composable () -> Unit) {
    RowCard {
        Text(title, style = Type.title)
        if (!text.isNullOrEmpty()) Text(text, style = Type.small, color = palette.soft)
        Column(Modifier.padding(top = 4.dp), Arrangement.spacedBy(8.dp)) { content() }
    }
}

/** A one-line text that is sent with its own Save button. */
@Composable
private fun Line(saved: String, label: String, placeholder: String, max: Int, send: (String) -> Action) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val typed = remember(saved) { TextFieldState(saved) }
    val go = { phone.send(busy, send(typed.typed.take(max)), SettingsPage.SAVED) }
    Field(typed, placeholder, label, KeyboardType.Text) { go() }
    Flow { PlainButton(SettingsPage.SAVE, !busy.on && typed.typed != saved.trim()) { go() } }
}

/** How a connector is added: words, and the commands to type. */
@Composable
private fun Help(steps: List<HelpStep>) {
    val phone = LocalPhone.current
    val clipboard = LocalClipboardManager.current
    for (step in steps) {
        Text(step.text, style = Type.small, color = palette.soft)
        if (step.command.isNotEmpty()) {
            Plate {
                SelectionContainer { Text(step.command, style = Type.small.copy(fontFamily = FontFamily.Monospace)) }
                Flow {
                    PlainButton("Copy") {
                        clipboard.setText(AnnotatedString(step.command))
                        phone.store.say("Copied")
                    }
                }
            }
        }
    }
}

@Composable
private fun TrackerView(part: TrackerPart) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    Setting(TrackerPart.TITLE, part.text) {
        Radios(TrackerPart.TITLE, part.choices, part.chosen) { if (it != part.chosen) phone.send(busy, part.choose(it), SettingsPage.SAVED) }
    }
    val kind = part.kind ?: return
    part.about?.let { about ->
        Setting(TrackerPart.ABOUT, TrackerPart.ABOUT_TEXT) { Line(about, TrackerPart.ABOUT, TrackerPart.ABOUT_PLACEHOLDER, 200, part::saveAbout) }
    }
    Setting(TrackerPart.CONNECTOR, part.connectorText) { Line(part.connector, TrackerPart.CONNECTOR_LABEL, part.connectorPlaceholder, 80, part::saveConnector) }
    Setting(TrackerPart.EVERY, TrackerPart.EVERY_TEXT) {
        Radios(TrackerPart.EVERY, SettingsPage.EVERY.map { it.first.toString() to it.second }, part.every.toString()) {
            phone.send(busy, part.saveEvery(it.toInt()), SettingsPage.SAVED)
        }
    }
    part.warning?.let { Text(it, style = Type.small, color = palette.warn) }
    Fold(part.helpTitle) { Help(part.help) }
    part.stages?.let { stages -> Fold(TrackerPart.STAGES) { StagesView(kind.id, stages) } }
}

@Composable
private fun StagesView(kind: String, editor: StagesEditor) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    // the rules being edited; they are sent on Save
    val rules = remember(kind, editor.rules) { mutableStateListOf(*editor.rules.toTypedArray()) }
    val states = remember(kind, editor.rules) { editor.rules.map { TextFieldState(it.state) }.toMutableList() }
    Text(editor.text, style = Type.small, color = palette.soft)
    rules.forEachIndexed { i, rule ->
        Plate {
            Field(states[i], StagesEditor.STATE_PLACEHOLDER, StagesEditor.STATE, KeyboardType.Text) {}
            Text(StagesEditor.STAGE, style = Type.small, color = palette.soft)
            Radios(StagesEditor.STAGE, editor.stages.map { it.first.toString() to it.second }, rule.stage.toString()) { rules[i] = rule.copy(stage = it.toInt()) }
            Flow {
                PlainButton(StagesEditor.REMOVE) {
                    rules.removeAt(i)
                    states.removeAt(i)
                }
            }
        }
    }
    Flow {
        PlainButton(StagesEditor.ADD) {
            states.add(TextFieldState(StagesEditor.NEW.state))
            rules.add(StagesEditor.NEW)
        }
        PrimaryButton(StagesEditor.SAVE, !busy.on) {
            phone.send(busy, editor.save(rules.mapIndexed { i, r -> r.copy(state = states[i].text.toString()) }), StagesEditor.SAVED)
        }
        if (editor.own) PlainButton(StagesEditor.USUAL, !busy.on) { phone.send(busy, editor.usual, StagesEditor.USUAL_BACK) }
    }
}

@Composable
private fun ErrorsView(part: ErrorsPart) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    Text(ErrorsPart.LEAD, style = Type.body, color = palette.soft)
    for (src in part.sources) SourceView(src)
    part.empty?.let { Text(it, style = Type.body, color = palette.soft) }
    part.warning?.let { Text(it, style = Type.small, color = palette.warn) }
    part.add?.let { add -> Fold(ErrorsPart.ADD, open = part.addOpen) { AddSourceView(add) } }
}

@Composable
private fun SourceView(src: SourceRow) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    RowCard {
        Text(src.name, style = Type.title)
        src.filter?.let { Text(SourceRow.FILTER + it, style = Type.small.copy(fontFamily = FontFamily.Monospace), color = palette.soft) }
        src.connector?.let { Text(it, style = Type.small, color = palette.soft) }
        if (src.help.isNotEmpty()) Fold(SourceRow.HELP) { Help(src.help) }
        Flow(Modifier.padding(top = 4.dp)) { PlainButton(SourceRow.REMOVE, !busy.on) { phone.send(busy, src.remove, SourceRow.REMOVED) } }
    }
}

@Composable
private fun AddSourceView(add: AddSource) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    var kindId by rememberSaveable { mutableStateOf(add.kinds.first().id) }
    val kind = add.kind(kindId)
    val place = rememberTextFieldState()
    val filter = rememberTextFieldState()
    val about = rememberTextFieldState()
    val connector = rememberTextFieldState()
    Setting(AddSource.KIND, null) { Radios(AddSource.KIND_LABEL, add.choices, kind.id) { kindId = it } }
    if (kind.place.isNotEmpty()) Setting(kind.place, kind.placeHint) { Field(place, "", kind.place, KeyboardType.Text) {} }
    if (kind.filter) Setting(AddSource.FILTER, AddSource.FILTER_TEXT) { Field(filter, AddSource.FILTER_PLACEHOLDER, AddSource.FILTER, KeyboardType.Text) {} }
    if (kind.id == "other") Setting(AddSource.ABOUT, AddSource.ABOUT_TEXT) { Field(about, "", AddSource.ABOUT, KeyboardType.Text) {} }
    Setting(AddSource.CONNECTOR, AddSource.CONNECTOR_TEXT) { Field(connector, "", AddSource.CONNECTOR, KeyboardType.Text) {} }
    Help(kind.help)
    Flow {
        PrimaryButton(AddSource.BUTTON, !busy.on) {
            phone.send(busy, add.action(kind.id, place.typed.take(120), connector.typed.take(80), filter.typed.take(500), about.typed.take(200)), AddSource.ADDED) {
                if (it) listOf(place, filter, about, connector).forEach { f -> f.clearText() }
            }
        }
    }
}

@Composable
private fun NightView(row: NightRow) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val press = row.press
    if (press != null) {
        RowCard {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
                    Text(row.title, style = Type.title)
                    Text(row.text, style = Type.small, color = palette.soft)
                }
                Spacer(Modifier.width(12.dp))
                Switch(
                    row.on, { phone.send(busy, press, SettingsPage.SAVED) }, Modifier.semantics { contentDescription = row.title }, enabled = !busy.on,
                    colors = switchColours(),
                )
            }
        }
        return
    }
    // the quiet hours: two times, each sent with Save
    val from = remember(row.from) { TextFieldState(row.from) }
    val to = remember(row.to) { TextFieldState(row.to) }
    Setting(row.title, row.text) {
        Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) { Field(from, "22:00", NightRow.FROM_LABEL, KeyboardType.Number) {} }
            Text(NightRow.TO, style = Type.body, color = palette.soft)
            Column(Modifier.weight(1f)) { Field(to, "07:00", NightRow.TO_LABEL, KeyboardType.Number) {} }
        }
        Flow {
            PlainButton(SettingsPage.SAVE, !busy.on && (from.typed != row.from || to.typed != row.to)) {
                phone.run(busy, {
                    (from.typed == row.from || act(NightRow.quietFrom(from.typed), SettingsPage.SAVED)) &&
                        (to.typed == row.to || act(NightRow.quietTo(to.typed), SettingsPage.SAVED))
                })
            }
        }
    }
}
