// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What goes along with a request to the assistant: who answers and how hard
// it thinks, the files sent with a message, a document asked for, and the
// question asked from any page. The words come from the model; this draws them.

package com.vossforge.slackoff.ui

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.media.MediaRecorder
import android.net.Uri
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.graphics.Color
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.vossforge.slackoff.Attaching
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Attached
import com.vossforge.slackoff.model.AskPanel
import com.vossforge.slackoff.model.ChatLine
import com.vossforge.slackoff.model.ChatPage
import com.vossforge.slackoff.model.DocumentAsk
import com.vossforge.slackoff.model.Files
import com.vossforge.slackoff.model.Picker
import com.vossforge.slackoff.model.SkillRow
import com.vossforge.slackoff.model.Snapshot
import java.io.File

/** A choice of one, a row each, the chosen one marked. */
@Composable
fun Radios(label: String, options: List<Pair<String, String>>, chosen: String, choose: (String) -> Unit) {
    Column(Modifier.fillMaxWidth().semantics { contentDescription = label }) {
        for ((id, name) in options) {
            val on = id == chosen
            Row(
                Modifier
                    .fillMaxWidth()
                    // the chosen row stands on the brand's soft colour, plain to see
                    .background(if (on) palette.accentSoft else androidx.compose.ui.graphics.Color.Transparent, RoundedCornerShape(8.dp))
                    .clickable(role = Role.RadioButton) { choose(id) }
                    .semantics { stateDescription = if (on) "selected" else "" }
                    .heightIn(min = 48.dp)
                    .padding(horizontal = 4.dp),
                Arrangement.spacedBy(10.dp),
                Alignment.CenterVertically,
            ) {
                Text(if (on) "●" else "○", style = Type.body, color = if (on) palette.clay else palette.soft)
                Text(name, Modifier.weight(1f), style = Type.body.copy(fontWeight = if (on) FontWeight.SemiBold else FontWeight.Normal))
                if (on) Text("✓", style = Type.body, color = palette.clay)
            }
        }
    }
}

/**
 * Who answers and how hard it thinks: a small button with the model's name, the choice on a sheet.
 * It applies to one request and is not remembered.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PickerButton(picker: Picker, startOpen: Boolean = false, choose: (Picker) -> Unit) {
    var open by rememberSaveable { mutableStateOf(startOpen) }
    val shape = RoundedCornerShape(18.dp)
    Text(
        picker.face + " ▾",
        Modifier
            .clip(RoundedCornerShape(18.dp))
            .border(1.dp, if (picker.chosen) palette.clay else palette.lineStrong, shape)
            .clickable(role = Role.Button) { open = true }
            .semantics { contentDescription = picker.label }
            .heightIn(min = 48.dp)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        style = Type.small.copy(fontSize = 14.sp, fontWeight = FontWeight.Medium),
        color = if (picker.chosen) palette.clay else palette.ink,
    )
    if (open) PickerSheet(picker, choose) { open = false }
}

/** The choice of who answers and how hard it thinks, on a sheet. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun PickerSheet(picker: Picker, choose: (Picker) -> Unit, close: () -> Unit) {
    ModalBottomSheet(sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), onDismissRequest = close, containerColor = palette.paper) {
        Column(Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(start = 20.dp, end = 20.dp, bottom = 28.dp), Arrangement.spacedBy(8.dp)) {
            Text(picker.label, style = Type.small, color = palette.soft)
            Text(Picker.WHO, Modifier.semantics { heading() }, style = Type.section)
            Radios("Model", Picker.models, picker.model) { choose(picker.copy(model = it)) }
            Text(Picker.HOW, Modifier.padding(top = 6.dp).semantics { heading() }, style = Type.section)
            Radios(Picker.EFFORT, Picker.efforts, picker.effort) { choose(picker.copy(effort = it)) }
            Flow(Modifier.padding(top = 4.dp)) { PrimaryButton("Done", onClick = close) }
        }
    }
}

/**
 * A button that starts the assistant and, joined to it as one split button, the choice of who does it,
 * as the browser client draws it: the model's mark, its name or "Auto", and ▾, behind a thin line.
 * Both halves have the button's look, filled for the one the page expects and outlined for the others,
 * with one height, one border and one rounded shape.
 */
@Composable
fun StartButton(text: String, picker: Picker, enabled: Boolean = true, startOpen: Boolean = false, primary: Boolean = true, choose: (Picker) -> Unit, start: () -> Unit) {
    var open by rememberSaveable { mutableStateOf(startOpen) }
    val shape = RoundedCornerShape(8.dp)
    val ink = if (primary) Color.White else palette.ink
    Row(
        Modifier
            .height(IntrinsicSize.Min)
            .heightIn(min = 48.dp)
            .alpha(if (enabled) 1f else 0.5f)
            .clip(shape)
            .background(if (primary) palette.clay else palette.surface)
            .then(if (primary) Modifier else Modifier.border(1.dp, palette.lineStrong, shape)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.fillMaxHeight().clickable(enabled = enabled, role = Role.Button, onClick = start).padding(horizontal = if (primary) 16.dp else 14.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(text, style = Type.button, color = ink)
        }
        // the thin line between the two halves
        Box(Modifier.fillMaxHeight().width(1.dp).background(if (primary) ink.copy(alpha = 0.4f) else palette.lineStrong))
        Row(
            Modifier
                .fillMaxHeight()
                .clickable(enabled = enabled, role = Role.Button) { open = true }
                .semantics { contentDescription = picker.joinedLabel }
                .padding(start = 10.dp, end = 9.dp),
            Arrangement.spacedBy(5.dp),
            Alignment.CenterVertically,
        ) {
            // Auto is the accent's star alone; on the filled look the accent would vanish, so it stays white
            LineIcon(LineIcons.spark, 15, if (picker.starOnly && !primary) palette.accent else ink)
            if (!picker.starOnly) Text(picker.face, Modifier.clearAndSetSemantics {}, style = Type.small.copy(fontSize = 13.sp, fontWeight = FontWeight.Medium), color = ink)
            Text("▾", Modifier.clearAndSetSemantics {}, style = Type.small.copy(fontSize = 11.sp), color = ink.copy(alpha = 0.8f))
        }
    }
    if (open) PickerSheet(picker, choose) { open = false }
}

/** A button the assistant answers with its own choice of who does it, for one press: [press] gets the action with that choice. */
@Composable
fun PickingButton(text: String, primary: Boolean, enabled: Boolean, action: Action, press: (Action) -> Unit) {
    var picker by remember(text, action) { mutableStateOf(Picker()) }
    StartButton(text, picker, enabled, primary = primary, choose = { picker = it }) {
        press(picker.apply(action))
        picker = Picker()
    }
}

// --- files with a message ---

/** Files go along with a message only with one's own data, where the server can take them. */
fun canAttach(s: Snapshot?) = s != null && s.isOwn && s.capabilities.any { it.id == "voice" }

private fun Context.bytes(uri: Uri): Pair<ByteArray, String>? = try {
    val type = contentResolver.getType(uri).orEmpty()
    val name = contentResolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
        if (c.moveToFirst()) c.getString(0) else null
    } ?: uri.lastPathSegment.orEmpty()
    val size = contentResolver.query(uri, arrayOf(android.provider.OpenableColumns.SIZE), null, null, null)?.use { c ->
        if (c.moveToFirst() && !c.isNull(0)) c.getLong(0) else -1L
    } ?: -1L
    if (size > Files.MAX) null else contentResolver.openInputStream(uri)?.use { it.readBytes() }?.let { it to "$type\n$name" }
} catch (e: Exception) {
    null
}

/** Reads a file the owner chose, or null when it cannot be read or is too large: then it says so. */
fun Context.chosenFile(uri: Uri): Triple<ByteArray, String, String>? = bytes(uri)?.let { (data, about) ->
    val (type, name) = about.split("\n", limit = 2).let { it[0] to it.getOrElse(1) { "" } }
    Triple(data, name, type)
}

/** The buttons beside the message box: attach a picture, a sound file, a video or a spreadsheet; record a voice message. */
@Composable
fun AttachTools(scope: String) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val context = LocalContext.current
    if (!canAttach(shown.snapshot)) return
    fun take(uri: Uri) {
        val file = context.chosenFile(uri)
        if (file == null) {
            phone.store.say(Files.TOO_LARGE, wrong = true)
            return
        }
        phone.launch { attach(scope, file.first, file.second, file.third) }
    }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris -> uris.forEach(::take) }
    var recorder by remember { mutableStateOf<Recording?>(null) }
    val voice = shown.snapshot?.capabilities?.firstOrNull { it.id == "voice" }
    val start = {
        val r = Recording.start(context)
        if (r == null) phone.store.say(Files.NOT_HERE, wrong = true) else recorder = r
    }
    val allow = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { yes -> if (yes) start() }
    DisposableEffect(Unit) { onDispose { recorder?.drop() } }

    val rec = recorder
    if (rec != null) {
        PlainButton("● " + Files.STOP) {
            recorder = null
            val data = rec.stop()
            if (data != null) phone.launch { attach(scope, data, "voice.m4a", "audio/mp4") }
        }
        return
    }
    IconText("📎", Files.ATTACH) { pick.launch(Files.TYPES) }
    IconText("🎙", Files.RECORD) {
        when {
            voice?.state != "ready" -> phone.store.say(voice?.text?.ifEmpty { null } ?: Files.NOT_HERE, wrong = true)
            context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED -> start()
            else -> allow.launch(Manifest.permission.RECORD_AUDIO)
        }
    }
}

@Composable
private fun IconText(mark: String, label: String, press: () -> Unit) {
    Box(
        Modifier
            .heightIn(min = 48.dp)
            .clickable(role = Role.Button, onClick = press)
            .semantics { contentDescription = label }
            .padding(horizontal = 8.dp, vertical = 10.dp),
        contentAlignment = Alignment.Center,
    ) { Text(mark, style = Type.body) }
}

/** A voice message being recorded, into the app's own folder; the file is gone once it was read. */
class Recording private constructor(private val recorder: MediaRecorder, private val file: File) {
    /** What was recorded, or null when nothing could be. */
    fun stop(): ByteArray? = try {
        recorder.stop()
        recorder.release()
        file.readBytes()
    } catch (e: Exception) {
        null
    } finally {
        file.delete()
    }

    fun drop() {
        try {
            recorder.release()
        } catch (e: Exception) {
            // nothing to release
        }
        file.delete()
    }

    companion object {
        fun start(context: Context): Recording? {
            val file = File(context.cacheDir, "voice.m4a")
            @Suppress("DEPRECATION")
            val recorder = if (Build.VERSION.SDK_INT >= 31) MediaRecorder(context) else MediaRecorder()
            return try {
                recorder.setAudioSource(MediaRecorder.AudioSource.MIC)
                recorder.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
                recorder.setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
                recorder.setOutputFile(file.path)
                recorder.prepare()
                recorder.start()
                Recording(recorder, file)
            } catch (e: Exception) {
                recorder.release()
                file.delete()
                null
            }
        }
    }
}

/** What waits to be sent, above the message box: each with a way to take it back. */
@Composable
fun AttachedRow(scope: String) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val items = shown.attached(scope)
    if (items.isEmpty()) return
    val voiceReady = shown.snapshot?.capabilities?.any { it.id == "voice" && it.state == "ready" } ?: false
    Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(6.dp)) {
        for (item in items) AttachedChip(item, voiceReady) { phone.launch { unattach(scope, item) } }
    }
}

@Composable
private fun AttachedChip(item: Attaching, voiceReady: Boolean, remove: () -> Unit) {
    val shape = RoundedCornerShape(10.dp)
    Row(
        Modifier.fillMaxWidth().background(palette.raised, shape).padding(start = 12.dp, top = 6.dp, bottom = 6.dp),
        Arrangement.spacedBy(8.dp),
        Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f), Arrangement.spacedBy(2.dp)) {
            val file = item.file
            if (file == null) {
                Text(Files.busy(item.kind), style = Type.small, color = palette.soft)
            } else {
                FileWords(file, voiceReady)
            }
        }
        IconText("✕", Files.REMOVE, remove)
    }
}

/** A file's name, how long it is, and what was heard in it. */
@Composable
private fun FileWords(file: Attached, voiceReady: Boolean) {
    val soft = palette.soft
    if (file.kind == "picture") {
        Text(file.name.ifEmpty { "A picture" }, style = Type.small.copy(fontWeight = FontWeight.SemiBold))
    } else {
        Text(
            buildAnnotatedString {
                withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(Files.name(file)) }
                val about = Files.about(file)
                if (about.isNotEmpty()) withStyle(SpanStyle(color = soft)) { append(" $about") }
            },
            style = Type.small,
        )
    }
    val heard = Files.heard(file, voiceReady)
    if (heard.isNotEmpty()) Text(heard, style = Type.small, color = if (file.text.isEmpty()) palette.soft else palette.ink)
}

/** What was sent with a message, in the conversation. */
@Composable
fun SentFiles(files: List<Attached>) {
    if (files.isEmpty()) return
    val voiceReady = LocalShown.current.snapshot?.capabilities?.any { it.id == "voice" && it.state == "ready" } ?: false
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) { for (f in files) FileWords(f, voiceReady) }
}

// --- a document asked for ---

/** "Write a document": the kinds, the words, who writes it, and the note that nothing is published. */
@Composable
fun DocumentForm(ask: DocumentAsk, startOpen: Boolean = false) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    var open by rememberSaveable { mutableStateOf(startOpen) }
    var kind by rememberSaveable { mutableStateOf("summary") }
    var picker by remember { mutableStateOf(Picker()) }
    val text = rememberTextFieldState()
    if (!open) {
        PlainButton(DocumentAsk.BUTTON) { open = true }
        return
    }
    Plate {
        Text(ask.title, style = Type.title)
        Radios(DocumentAsk.KINDS, DocumentAsk.kinds, kind) { kind = it }
        InputBox(text, ask.placeholder(kind), label = "What should be in it")
        Flow(Modifier.padding(top = 2.dp)) {
            StartButton(if (busy.on) "One moment…" else DocumentAsk.WRITE, picker, enabled = !busy.on, choose = { picker = it }) {
                val action = ask.action(kind, text.typed, picker) ?: return@StartButton
                phone.send(busy, action, DocumentAsk.DONE) {
                    if (it) {
                        open = false
                        text.clearText()
                        picker = Picker()
                    }
                }
            }
            PlainButton(DocumentAsk.CANCEL) { open = false }
        }
        Text(DocumentAsk.NOTE, style = Type.small, color = palette.soft)
    }
}

// --- the question asked from any page ---

/** The last [n] things said, with the days they were said on. */
fun ChatPage.last(n: Int): ChatPage {
    var seen = 0
    var from = lines.size
    while (from > 0 && seen < n) {
        from--
        if (lines[from] !is ChatLine.Day) seen++
    }
    while (from > 0 && lines[from - 1] is ChatLine.Day) from--
    return copy(lines = lines.drop(from))
}

/** "Ask" beside a page's title: the conversation with the assistant on a sheet, about this page or about the app. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AskButton(page: String) {
    val shown = LocalShown.current
    val launch = LocalLaunch.current
    val panel = remember(shown.snapshot, page) { shown.ask(page) } ?: return
    var open by rememberSaveable { mutableStateOf(launch.ask == "yes" && (launch.page ?: "home") == page || (launch.ask == "yes" && page == "errors" && launch.errors != null)) }
    Row(
        Modifier
            .clip(RoundedCornerShape(18.dp))
            .border(1.dp, palette.lineStrong, RoundedCornerShape(18.dp))
            .clickable(role = Role.Button) { open = true }
            .semantics { contentDescription = AskPanel.TITLE }
            .heightIn(min = 48.dp)
            .padding(horizontal = 12.dp, vertical = 6.dp),
        Arrangement.spacedBy(6.dp),
        Alignment.CenterVertically,
    ) {
        Spark(13)
        Text(AskPanel.BUTTON, style = Type.small.copy(fontSize = 14.sp, fontWeight = FontWeight.Medium))
    }
    if (open) {
        ModalBottomSheet(sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), onDismissRequest = { open = false }, containerColor = palette.paper) { AskSheet(panel) { open = false } }
    }
}

@Composable
private fun AskSheet(panel: AskPanel, close: () -> Unit) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    var scope by rememberSaveable { mutableStateOf("general") }
    val where = if (scope == "app" && panel.scopes.isNotEmpty()) "app" else "general"
    LaunchedEffect(where) { phone.store.followConversation(where) }
    val scroll = rememberScrollState()
    // the newest turn in sight, also as answers come in
    LaunchedEffect(scroll.maxValue) { scroll.scrollTo(scroll.maxValue) }
    // the conversation scrolls; the box stays at the bottom, its send button above the keyboard
    Column(Modifier.fillMaxWidth().imePadding().padding(start = 16.dp, end = 16.dp, bottom = 20.dp), Arrangement.spacedBy(12.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f)) {
                if (panel.scopes.isEmpty()) {
                    Text(panel.title, Modifier.semantics { heading() }, style = Type.title)
                } else {
                    Segments(AskPanel.CHOICE, panel.scopes, where) { scope = it }
                }
            }
            PlainButton(AskPanel.CLOSE, onClick = close)
        }
        Column(Modifier.weight(1f, fill = false).verticalScroll(scroll), Arrangement.spacedBy(12.dp)) {
            ChatTurns(shown.chat(where).last(AskPanel.LAST))
            AttachedRow(where)
        }
        Composer(where, panel.placeholder(where)) { panel.action(where, it) ?: com.vossforge.slackoff.model.Action("ask", scope = where, page = AskPanel.NAMES[panel.page] ?: "Home", text = it) }
    }
}

// --- skills ---

/** One button per skill, beside the chat they answer in. */
@Composable
fun SkillsBox(skills: List<SkillRow>) {
    if (skills.isEmpty()) return
    val phone = LocalPhone.current
    val busy = rememberBusy()
    var asking by remember { mutableStateOf<SkillRow?>(null) }
    Fold(SkillRow.TITLE + " · ${skills.size}") {
        Flow {
            for (skill in skills) {
                PlainButton(skill.name, enabled = !busy.on) {
                    val now = if (skill.atOnce) skill.action() else null
                    if (now != null) phone.send(busy, now) else asking = skill
                }
            }
        }
    }
    asking?.let { skill -> SkillSheet(skill) { asking = null } }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SkillSheet(skill: SkillRow, close: () -> Unit) {
    val phone = LocalPhone.current
    val context = LocalContext.current
    val busy = rememberBusy()
    val words = rememberTextFieldState()
    val who = rememberTextFieldState()
    var file by remember { mutableStateOf<Triple<ByteArray, String, String>?>(null) }
    val choose = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) file = context.chosenFile(uri) ?: run {
            phone.store.say("This file is larger than 500 MB", wrong = true)
            null
        }
    }
    val record = skill.needs == "file"
    ModalBottomSheet(sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), onDismissRequest = close, containerColor = palette.paper) {
        Column(Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(start = 20.dp, end = 20.dp, bottom = 28.dp), Arrangement.spacedBy(12.dp)) {
            Text(skill.name, Modifier.semantics { heading() }, style = Type.heading)
            if (skill.about.isNotEmpty()) Text(skill.about, style = Type.body)
            if (record) {
                Flow {
                    PlainButton(SkillRow.RECORD) { choose.launch("*/*") }
                    Text(file?.second ?: SkillRow.NO_FILE, style = Type.small, color = palette.soft)
                }
                InputBox(words, SkillRow.PASTE, label = "The text of the record")
                Text(
                    buildAnnotatedString {
                        append(SkillRow.WHO)
                        withStyle(SpanStyle(color = palette.soft)) { append(SkillRow.WHO_HINT) }
                    },
                    style = Type.small,
                )
                Field(who, hint = SkillRow.WHO_PLACEHOLDER, label = SkillRow.WHO, keyboard = androidx.compose.ui.text.input.KeyboardType.Text) {}
                Text(SkillRow.RECORD_NOTE, style = Type.small, color = palette.soft)
            } else {
                InputBox(words, skill.asks, label = skill.asks)
                Text(SkillRow.NOTE, style = Type.small, color = palette.soft)
            }
            Flow(Modifier.padding(top = 4.dp)) {
                PrimaryButton(if (busy.on) "One moment…" else if (record) SkillRow.READ else SkillRow.ASK, enabled = !busy.on) {
                    if (!record) {
                        val action = skill.action(words.typed)
                        if (action == null) phone.store.say(SkillRow.EMPTY, wrong = true) else phone.send(busy, action) { if (it) close() }
                        return@PrimaryButton
                    }
                    val chosen = file
                    val pasted = words.typed
                    val (data, name) = when {
                        chosen != null -> chosen.first to chosen.second
                        pasted.isNotEmpty() -> pasted.toByteArray() to "meeting-${java.time.LocalDate.now()}.txt"
                        else -> {
                            phone.store.say(SkillRow.RECORD_MISSING, wrong = true)
                            return@PrimaryButton
                        }
                    }
                    val person = who.typed
                    phone.run(busy, {
                        val before = state.value.snapshot?.knowledge?.archives.orEmpty().map { it.id }.toSet()
                        if (!giveFile(data, name)) return@run false
                        val added = state.value.snapshot?.knowledge?.archives.orEmpty().firstOrNull { it.id !in before } ?: return@run false
                        act(skill.record(added, person))
                    }) { if (it) close() }
                }
                PlainButton("Cancel", onClick = close)
            }
        }
    }
}
