// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The parts of the System page about what the app knows: the code hosts and
// their tokens, what the owner gave the assistant, what it learned from the
// repositories, and how it answers. The words come from Knowing; this draws
// them. A token is sent once and kept nowhere on the phone.

package com.vossforge.slackoff.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.Store
import com.vossforge.slackoff.model.Answers
import com.vossforge.slackoff.model.CardButton
import com.vossforge.slackoff.model.CodeHost
import com.vossforge.slackoff.model.Deed
import com.vossforge.slackoff.model.Files
import com.vossforge.slackoff.model.KnowledgePart
import com.vossforge.slackoff.model.LearnedPart
import com.vossforge.slackoff.model.MyRules
import com.vossforge.slackoff.model.LearnedRow
import com.vossforge.slackoff.model.SystemPage

/** A button the words describe: sent at once, or after the question when it leaves the phone for good. */
@Composable
fun SendButton(button: CardButton, busy: Busy, asking: Asking, primary: Boolean = button.primary, then: suspend Store.() -> Unit = {}) {
    val phone = LocalPhone.current
    val does = button.does as? Deed.Send ?: return
    val press = {
        val run: suspend Store.() -> Boolean = { act(does.action, button.done).also { if (it) then() } }
        val confirm = button.confirm
        if (confirm != null) asking.ask(confirm, run) else phone.run(busy, run)
    }
    if (primary) PrimaryButton(button.label, !busy.on, press) else PlainButton(button.label, !busy.on, press)
}

/** One code host: what it says, the form for a token, and the way to disconnect it. */
@Composable
fun CodeHostRow(host: CodeHost) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    var open by rememberSaveable(host.id) { mutableStateOf(false) }
    val token = rememberTextFieldState()
    val address = rememberTextFieldState(host.address)
    val form = host.asking || open
    val connect = {
        val action = host.action(token.text.toString(), address.typed)
        if (action != null) {
            // sent once, then forgotten here whatever the answer is
            token.clearText()
            phone.send(busy, action, host.done) { if (it) open = false }
        }
    }
    RowCard {
        Text(host.name, style = Type.title)
        if (host.text.isNotEmpty()) Text(host.text, style = Type.small, color = if (host.warn) palette.warn else palette.soft)
        if (form) {
            if (host.asksAddress) {
                Text(CodeHost.ADDRESS, Modifier.padding(top = 4.dp), style = Type.small, color = palette.soft)
                Field(address, CodeHost.ADDRESS_PLACEHOLDER, CodeHost.ADDRESS, KeyboardType.Uri) {}
            }
            Box(Modifier.padding(top = 4.dp)) { Field(token, host.placeholder, host.name + " token", KeyboardType.Password, secret = true) { connect() } }
            Flow { PrimaryButton(host.connect, !busy.on && token.text.isNotBlank()) { connect() } }
        } else {
            Flow(Modifier.padding(top = 4.dp)) {
                PlainButton(host.open) { open = true }
                host.disconnect?.let { SendButton(it, busy, asking, primary = false) }
            }
        }
    }
}

/** One line that opens on the archives, the way to add one, and what the assistant took from them. */
@Composable
fun KnowledgeView(part: KnowledgePart) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val context = LocalContext.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    var unpacking by remember { mutableStateOf(false) }
    val choose = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri == null || unpacking) return@rememberLauncherForActivityResult
        val file = context.chosenFile(uri)
        if (file == null) {
            phone.store.say(Files.TOO_LARGE, wrong = true)
            return@rememberLauncherForActivityResult
        }
        unpacking = true
        phone.launch {
            giveFile(file.first, file.second)
            unpacking = false
        }
    }
    // named at the start (systemPart Knowledge), it opens, as on the iPhone
    val named = LocalLaunch.current.systemPart?.trim()?.lowercase()?.startsWith("knowledge") == true
    Fold(part.line, open = named || part.open(shown.knowledgeOpen), wrong = part.problem != null || part.folder?.problem != null, toggle = { phone.store.openKnowledge(it) }) {
        part.folder?.let { f ->
            RowCard {
                Text(f.path, style = Type.title)
                Text(f.text, style = Type.small, color = palette.soft)
                f.main?.let { Text(it, style = Type.small, color = palette.soft) }
                f.problem?.let { Text(it, style = Type.small, color = palette.warn) }
                f.syncing?.let { Text(it, style = Type.small, color = palette.soft) }
                if (f.sync != null || f.disconnect != null) {
                    Flow(Modifier.padding(top = 4.dp)) {
                        f.sync?.let { SendButton(it, busy, asking) }
                        f.disconnect?.let { SendButton(it, busy, asking) }
                    }
                }
            }
        }
        for (a in part.archives) {
            RowCard {
                Text(a.name, style = Type.title)
                Text(a.text, style = Type.small, color = palette.soft)
                Flow(Modifier.padding(top = 4.dp)) { SendButton(a.remove, busy, asking) }
            }
        }
        Flow {
            val label = if (unpacking) KnowledgePart.UNPACKING else KnowledgePart.CHOOSE
            if (part.choosePrimary) PrimaryButton(label, !unpacking) { choose.launch("*/*") } else PlainButton(label, !unpacking) { choose.launch("*/*") }
            part.reading?.let { reading ->
                Text(reading, style = Type.small, color = palette.soft)
                part.stop?.let { stop -> PlainButton(KnowledgePart.STOP) { phone.send(busy, stop) } }
            }
            part.read?.let { SendButton(it, busy, asking) }
        }
        part.problem?.let { Text(it, style = Type.small, color = palette.warn) }
        part.summary?.let { summary ->
            Fold(KnowledgePart.SUMMARY + " · " + part.summaryNote, open = true) {
                part.stale?.let { Text(it, style = Type.small, color = palette.warn) }
                MarkdownText(summary)
            }
        }
    }
}

/** The button that starts the study, and the notes once there are any. */
@Composable
fun LearnedView(part: LearnedPart) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    // the words and the way to learn more stand in a card of their own, as on the iPhone
    RowCard {
        part.missing?.let { Text("▲ $it", style = Type.body, color = palette.warn) }
        Text(LearnedPart.LEAD, style = Type.body)
        part.studying?.let { Text(it, style = Type.small, color = palette.soft) }
        if (part.stop != null || part.study != null) {
            Flow(Modifier.padding(top = 4.dp)) {
                part.stop?.let { stop -> if (part.studying != null) PlainButton(KnowledgePart.STOP) { phone.send(busy, stop) } }
                part.study?.let { SendButton(it, busy, asking) }
            }
        }
    }
    for (note in part.notes) LearnedNote(note)
}

@Composable
private fun LearnedNote(note: LearnedRow) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    var editing by rememberSaveable(note.id) { mutableStateOf(false) }
    val typed = rememberTextFieldState()
    Fold(note.name + " · " + note.note) {
        if (editing) {
            InputBox(typed, note.label, label = note.label)
            Flow {
                PrimaryButton(LearnedRow.SAVE, !busy.on) { phone.send(busy, note.save(typed.text.toString()), LearnedRow.SAVED) { if (it) editing = false } }
                PlainButton(LearnedRow.CANCEL) { editing = false }
            }
            Text(LearnedRow.HINT, style = Type.small, color = palette.soft)
        } else {
            note.problem?.let { Text(it, style = Type.small, color = palette.warn) }
            note.missing?.let { Text(it, style = Type.small, color = palette.soft) }
            if (note.text.isNotEmpty()) MarkdownText(note.text) else Text(LearnedRow.EMPTY, style = Type.small, color = palette.soft)
            Flow {
                PlainButton(note.edit) {
                    typed.setTextAndPlaceCursorAtEnd(note.text)
                    editing = true
                }
                note.again?.let { SendButton(it, busy, asking, primary = false) }
            }
        }
    }
}

/** How the assistant answers: one line that opens both the length of its answers and the owner's own words. */
@Composable
fun AnswersRow(saved: String) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val busy = rememberBusy()
    var open by rememberSaveable { mutableStateOf(false) }
    val typed = remember(saved) { androidx.compose.foundation.text.input.TextFieldState(saved) }
    val changed = typed.typed != saved.trim()
    RowCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(Answers.TITLE, Modifier.weight(1f), style = Type.title)
            if (open || changed) PlainButton(Answers.DONE) { open = false }
        }
        if (!open && !changed) {
            Text(Answers.line(shown.fullAnswers, saved), style = Type.small, color = palette.soft, maxLines = 3)
            Flow(Modifier.padding(top = 4.dp)) { PlainButton(Answers.CHANGE) { open = true } }
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Segments(Answers.LENGTH, listOf("short" to Answers.SHORT, "long" to Answers.DETAILED), if (shown.fullAnswers) "long" else "short") {
                    phone.store.showFullAnswers(it == "long")
                }
                Text(Answers.HINT, style = Type.small, color = palette.soft)
                InputBox(typed, SystemPage.STYLE_PLACEHOLDER, label = Answers.LABEL)
                if (changed) {
                    Flow {
                        PrimaryButton(Answers.SAVE, !busy.on) { phone.send(busy, Answers.save(typed.typed.take(2000)), Answers.SAVED) }
                        PlainButton(Answers.DISCARD) { typed.setTextAndPlaceCursorAtEnd(saved) }
                    }
                }
            }
        }
    }
}

/** The owner's own rules for every agent: read here, written on the web. */
@Composable
fun MyRulesRow(rules: String) {
    var open by rememberSaveable { mutableStateOf(false) }
    val any = rules.isNotBlank()
    RowCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(MyRules.TITLE, Modifier.weight(1f), style = Type.title)
            if (any) PlainButton(if (open) Answers.DONE else "Show") { open = !open }
        }
        Text(MyRules.line(rules), style = Type.small, color = palette.soft)
        if (open && any) Text(rules.trim(), style = Type.body)
    }
}
