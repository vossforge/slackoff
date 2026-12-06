// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A conversation with the assistant: what was said, the box to write in, and
// the pages that are nothing but a conversation. The words come from ChatPage.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.ApplyLine
import com.vossforge.slackoff.model.Picker
import com.vossforge.slackoff.model.AssistantPage
import com.vossforge.slackoff.model.ChatLine
import com.vossforge.slackoff.model.ChatPage
import com.vossforge.slackoff.model.Confirm
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.SystemPage
import kotlinx.coroutines.delay

private val caption = Type.small.copy(fontSize = 12.sp, lineHeight = 16.sp)

/** What was said, oldest first; what is still on its way and what the assistant does right now stand at the end. */
@Composable
fun ChatTurns(page: ChatPage, welcome: String = "Nothing has been said here yet.") {
    val phone = LocalPhone.current
    Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp)) {
        if (page.empty && !page.working && page.background.isEmpty()) {
            Row(Modifier.padding(vertical = 8.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                Spark()
                Text(welcome, style = Type.body, color = palette.soft)
            }
        }
        for (line in page.lines) {
            when (line) {
                is ChatLine.Day -> Text(line.name, Modifier.fillMaxWidth(), style = Type.small, color = palette.soft, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
                is ChatLine.Mine -> Column(
                    Modifier.fillMaxWidth().padding(start = 40.dp).semantics(mergeDescendants = true) { contentDescription = "You: ${line.text}. ${line.note}" },
                    Arrangement.spacedBy(3.dp),
                    Alignment.End,
                ) {
                    Column(
                        Modifier.background(palette.raised, RoundedCornerShape(14.dp)).padding(horizontal = 12.dp, vertical = 9.dp),
                        Arrangement.spacedBy(6.dp),
                    ) {
                        if (line.quote.isNotEmpty()) Quote(line.quote)
                        if (line.text.isNotEmpty()) Text(line.text, style = Type.body)
                        SentFiles(line.files)
                    }
                    Text(line.note, style = caption, color = palette.soft)
                }
                is ChatLine.Event -> Text(line.text, style = Type.small, color = palette.soft)
                is ChatLine.Answer -> Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    if (line.took.isNotEmpty()) {
                        Fold(line.took) { for (step in line.steps) Text("• $step", style = Type.small, color = palette.soft) }
                    }
                    SelectionContainer { Text(marked(line.text, palette.raised), style = Type.body) }
                    if (line.rest.isNotEmpty()) Fold(ChatLine.Answer.REST) { SelectionContainer { Text(marked(line.rest, palette.raised), style = Type.body) } }
                    Text(line.note, style = caption, color = palette.soft)
                }
            }
        }
        // work handed to a background agent: the chat stays free, each piece can be stopped on its own
        for (run in page.background) {
            Plate {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                    Spark()
                    Text(
                        buildAnnotatedString {
                            append("In the background: ")
                            withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(run.about) }
                            if (run.text.isNotEmpty()) append(" · " + run.text)
                        },
                        style = Type.body,
                    )
                }
                Flow { PlainButton("Stop") { phone.launch { act(Action("assistant.stop", id = run.id)) } } }
            }
        }
        if (page.working) {
            Row(Modifier.semantics(mergeDescendants = true) {}, Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                Spark()
                Text("Working…", style = Type.body, color = palette.soft)
            }
        }
    }
}

/**
 * The box a message to the assistant is written in: the files that go along, who answers, and the button that sends it.
 *
 * @param make the action the words become; who answers and the files are added to it.
 */
@Composable
fun Composer(scope: String, placeholder: String = "Write to the assistant", startPicker: Boolean = false, make: (String) -> Action) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val text = rememberTextFieldState()
    var busy by remember { mutableStateOf(false) }
    var picker by remember { mutableStateOf(Picker()) }
    val shape = RoundedCornerShape(12.dp)
    val soft = palette.soft
    val empty = text.typed.isEmpty() && shown.attached(scope).isEmpty()
    Column(
        Modifier.fillMaxWidth().clip(shape).background(palette.surface).border(1.dp, palette.lineStrong, shape),
    ) {
        BasicTextField(
            text,
            Modifier.fillMaxWidth().padding(start = 12.dp, top = 11.dp, end = 12.dp, bottom = 4.dp).semantics { contentDescription = placeholder },
            textStyle = Type.field.copy(color = palette.ink),
            lineLimits = TextFieldLineLimits.MultiLine(1, 6),
            cursorBrush = SolidColor(palette.accent),
            decorator = { field ->
                Box {
                    if (text.text.isEmpty()) Text(placeholder, style = Type.field, color = soft)
                    field()
                }
            },
        )
        Row(Modifier.fillMaxWidth().padding(start = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            AttachTools(scope)
            Spacer(Modifier.weight(1f))
            PickerButton(picker, startPicker) { picker = it }
            val clay = palette.clay
            Box(
                Modifier
                    .size(44.dp)
                    .clickable(enabled = !empty && !busy, role = Role.Button) {
                        val files = phone.store.takeAttached(scope) ?: return@clickable // one is still being prepared
                        val words = text.typed
                        val action = picker.apply(make(words)).let { if (files.isEmpty()) it else it.copy(attachments = files) }
                        text.clearText() // it shows in the conversation at once
                        picker = Picker()
                        busy = true
                        phone.launch {
                            if (!send(scope, action) && text.text.isEmpty()) text.setTextAndPlaceCursorAtEnd(words) // refused: the words come back
                            busy = false
                        }
                    }
                    .alpha(if (empty || busy) 0.5f else 1f)
                    .semantics { contentDescription = "Send" },
                contentAlignment = Alignment.Center,
            ) {
                Canvas(Modifier.size(34.dp).background(clay, CircleShape).padding(10.dp)) {
                    val w = size.width
                    val h = size.height
                    drawLine(Color.White, Offset(w / 2, h * 0.9f), Offset(w / 2, h * 0.1f), stroke(2.2f).width, cap = androidx.compose.ui.graphics.StrokeCap.Round)
                    drawLine(Color.White, Offset(w * 0.15f, h * 0.45f), Offset(w / 2, h * 0.1f), stroke(2.2f).width, cap = androidx.compose.ui.graphics.StrokeCap.Round)
                    drawLine(Color.White, Offset(w * 0.85f, h * 0.45f), Offset(w / 2, h * 0.1f), stroke(2.2f).width, cap = androidx.compose.ui.graphics.StrokeCap.Round)
                }
            }
        }
    }
}

/**
 * A page that is a conversation: what stands above it, what was said, and the box to write in at the bottom edge.
 *
 * @param title the name on the bar at the top, for a page on top of another; null for a page of the bar at the bottom.
 * @param scope the conversation's name on the server: "general", "task:<key>".
 * @param make the action a message becomes.
 */
@Composable
fun ChatScroll(
    title: String?,
    scope: String,
    placeholder: String = "Write to the assistant",
    startPicker: Boolean = false,
    make: (String) -> Action,
    head: @Composable ColumnScope.() -> Unit,
) {
    val phone = LocalPhone.current
    val page = LocalShown.current.chat(scope)
    val scroll = rememberScrollState()
    LaunchedEffect(scope) { phone.store.followConversation(scope) }
    // the page follows what was said last
    LaunchedEffect(page.count) {
        delay(60)
        scroll.animateScrollTo(scroll.maxValue)
    }
    Column(Modifier.fillMaxSize().background(palette.paper)) {
        if (title != null) TopBar(title)
        Page(Modifier.weight(1f), scroll) {
            head()
            ChatTurns(page)
        }
        val line = palette.line
        Box(
            Modifier
                .fillMaxWidth()
                .background(palette.surface)
                .drawBehind { drawRect(line, size = Size(size.width, 1.dp.toPx())) }
                .padding(horizontal = 12.dp, vertical = 8.dp),
            contentAlignment = Alignment.Center,
        ) {
            Column(Modifier.widthIn(max = 720.dp), Arrangement.spacedBy(6.dp)) {
                if (scope == "app") ApplyRow()
                AttachedRow(scope)
                Composer(scope, placeholder, startPicker, make)
            }
        }
    }
}

/** One line above the input of the chat that changes the app: the new code is applied here, and it says how it went. */
@Composable
private fun ApplyRow() {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val snapshot = shown.snapshot ?: return
    val busy = rememberBusy()
    val turns = shown.talks["app"]?.turns?.size ?: 0
    // how many turns the chat had when Apply was pressed here: "Applied" shows until it goes on
    var pressed by remember { mutableStateOf<Int?>(null) }
    val kept = ApplyLine.kept(snapshot, pressed, turns)
    LaunchedEffect(kept) { if (kept == null) pressed = null }
    val line = ApplyLine.of(snapshot, kept != null) ?: return
    Row(
        Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite },
        Arrangement.spacedBy(8.dp),
        Alignment.CenterVertically,
    ) {
        Text(line.text, Modifier.weight(1f), style = Type.small, color = palette.soft)
        for (press in line.buttons) {
            PlainButton(press.label, !busy.on) {
                phone.run(busy, { applyCode(press.does) }) { if (it && press.does == "apply") pressed = turns }
            }
        }
    }
}

/** The conversation about one task. */
@Composable
fun TaskChatScreen(key: String) {
    val page = LocalShown.current.task(key)
    ChatScroll(key, "task:$key", make = { Action("task.message", task = key, text = it) }) {
        if (page != null) {
            Text(page.title, Modifier.semantics { heading() }, style = Type.heading)
        } else {
            Text("This task no longer exists.", style = Type.body, color = palette.soft)
        }
    }
}

/** The conversation about the app itself: what the owner would change in it. */
@Composable
fun AppChatScreen() {
    val empty = LocalShown.current.chat("app").empty
    ChatScroll("System", "app", SystemPage.CHANGE_PLACEHOLDER, make = { Action("ask", text = it, scope = "app", page = "System") }) {
        Text("Change this app", Modifier.semantics { heading() }, style = Type.heading)
        if (empty) Text(SystemPage.CHANGE_WELCOME, style = Type.body, color = palette.soft)
    }
}

/** The assistant's own page: what it is busy with, what waits for it and what it has used, then the conversation with it. */
@Composable
fun AssistantScreen() {
    val shown = LocalShown.current
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    val page = shown.assistant
    val looking = shown.refreshing // from the press on, not only once the server says so
    val launch = LocalLaunch.current
    ChatScroll(null, "general", "Ask about your work or about this app", startPicker = launch.picker == "yes", make = { Action("ask", text = it, scope = "general", page = "Assistant") }) {
        Text("Assistant", Modifier.semantics { heading() }, style = Type.heading)
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            SkillsBox(page.skills)
            Fold("Working now" + if (page.working.isEmpty()) "" else " · ${page.working.size}") {
                if (page.working.isEmpty()) Text("Nothing. The assistant is free.", style = Type.body, color = palette.soft)
                for (r in page.working) WorkRow(r, "Stop", busy)
            }
            if (page.queue.isNotEmpty()) Fold("Waiting in the queue · ${page.queue.size}") { for (r in page.queue) WorkRow(r, "Remove", busy) }
            if (page.usedToday.isNotEmpty()) {
                Fold("Tokens and limits") {
                    Text(page.usedToday, style = Type.body)
                    for (limit in page.limits) {
                        Column(
                            Modifier.clearAndSetSemantics { contentDescription = "${limit.name}: ${limit.used}% used" },
                            Arrangement.spacedBy(3.dp),
                        ) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(limit.name, style = Type.body)
                                Spacer(Modifier.weight(1f))
                                Text("${limit.used}%", style = Type.title, color = if (limit.full) palette.warn else palette.ink)
                            }
                            LinearProgressIndicator(
                                progress = { limit.used.coerceIn(0, 100) / 100f },
                                modifier = Modifier.fillMaxWidth(),
                                color = if (limit.full) palette.warn else palette.clay,
                                trackColor = palette.raised,
                            )
                            if (limit.resets.isNotEmpty()) Text(limit.resets, style = Type.small, color = palette.soft)
                        }
                    }
                    if (page.noLimits) Text("The agent reports no limits.", style = Type.small, color = palette.soft)
                }
            }
            if (page.done.isNotEmpty()) Fold("Done in the last 24 hours · ${page.done.size}") { for (r in page.done) WorkRow(r, "", busy) }
        }
        // what the conversation offers beside itself: read everything again, or start from nothing
        Flow {
            PlainButton(if (looking) "Looking, about a minute…" else "Refresh context", enabled = !looking && !busy.on) {
                phone.launch { refreshContext() }
            }
            PlainButton("New chat", enabled = !shown.chat("general").empty) {
                asking.ask(Confirm("Start a new chat?", listOf("Everything said in this chat is removed. The next question starts from nothing."), yes = "Start a new chat")) {
                    val done = act(Action("conversation.new", scope = "general"))
                    if (done) readConversation("general")
                    done
                }
            }
        }
    }
}

/** A line about one piece of work, with the way to its task and the button that ends it. */
@Composable
private fun WorkRow(row: AssistantPage.Row, button: String, busy: Busy) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val soft = palette.soft
    val shape = RoundedCornerShape(12.dp)
    Column(
        Modifier.fillMaxWidth().background(palette.surface, shape).border(1.dp, palette.line, shape).padding(horizontal = 12.dp, vertical = 10.dp),
        Arrangement.spacedBy(6.dp),
    ) {
        Text(
            buildAnnotatedString {
                if (row.task.isNotEmpty()) withStyle(SpanStyle(color = soft)) { append(row.task + "  ") }
                append(row.text)
                if (row.note.isNotEmpty()) withStyle(SpanStyle(color = soft)) { append(" · " + row.note) }
            },
            style = Type.body,
        )
        val action = row.action
        if (action != null) { // what is done is only read
            Flow {
                if (row.task.isNotEmpty()) PlainButton("Open the task") { ways.go(Place.Task(row.task)) }
                PlainButton(button, enabled = !busy.on) { phone.send(busy, action) }
            }
        }
    }
}
