// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One task's page. The words come from TaskPage; this draws them.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withLink
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.platform.LocalUriHandler
import com.vossforge.slackoff.model.CommentRow
import com.vossforge.slackoff.model.DocumentRow
import com.vossforge.slackoff.model.NIGHT_TITLE
import com.vossforge.slackoff.model.Picker
import com.vossforge.slackoff.model.PlanEdit
import com.vossforge.slackoff.model.TicketCard
import com.vossforge.slackoff.model.CodeRow
import com.vossforge.slackoff.model.Deed
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.TaskPage
import kotlinx.coroutines.launch

@Composable
fun TaskScreen(key: String) {
    val shown = LocalShown.current
    val phone = LocalPhone.current
    val page = shown.task(key)
    LaunchedEffect(key) { phone.store.loadTask(key) }
    SubPage(key) {
        if (page == null) Text("This task no longer exists.", style = Type.body, color = palette.soft) else TaskContent(page)
    }
}

@Composable
private fun ColumnScope.TaskContent(page: TaskPage) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val launch = LocalLaunch.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    // a part named on the way in: the ticket's comments, the plan in the owner's hands, or the question before closing
    val part = launch.taskPart.takeIf { launch.task == page.key }
    var picker by remember(page.key) { mutableStateOf(Picker()) }
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Crumb(page)
        Text(page.title, Modifier.semantics { heading() }, style = Type.heading)
    }
    page.close?.let { close ->
        Flow { SendButton(close, busy, asking, primary = false) }
        LaunchedEffect(page.key) { if (part == "close") close.confirm?.let { asking.ask(it) { act((close.does as Deed.Send).action, close.done) } } }
    }
    page.writing?.let { Text(it, style = Type.small, color = palette.soft) }
    page.writeDocument?.let { DocumentForm(it, launch.writeDocument == "yes") }

    // whose turn it is, what there is to do, and the one button for it, in one box
    val closed = page.closedNote
    if (closed != null) {
        Plate { Text(closed, style = Type.body) }
    } else {
        Plate(if (page.turn.kind == "problem") palette.warnSoft else palette.raised) {
            TurnLine(page.turn)
            for (line in page.lines) Text(if (page.lines.size > 1) "• $line" else line, style = Type.body)
            page.problem?.let { Text("▲ $it", style = Type.body, color = palette.warn) }
            if (page.buttonNote.isNotEmpty()) Text(page.buttonNote, style = Type.small, color = palette.soft)
            if (page.button != null || page.chat != null) {
                Flow(Modifier.padding(top = 4.dp)) {
                    page.button?.let { button ->
                        // joined to it: who answers and how hard it thinks, for this one start
                        StartButton(
                            if (busy.on) "One moment…" else button.label, picker, enabled = !busy.on,
                            startOpen = launch.picker == "yes" && launch.task == page.key, choose = { picker = it },
                        ) {
                            (button.does as? Deed.Send)?.let { phone.send(busy, picker.apply(it.action)) { done -> if (done) picker = Picker() } }
                        }
                    }
                    page.chat?.let { chat -> PlainButton(chat.label) { ways.go(chat.to) } }
                }
            }
            if (page.night != null || page.nightNote.isNotEmpty()) {
                Flow {
                    page.night?.let { night -> PlainButton(night.label, !busy.on) { (night.does as? Deed.Send)?.let { phone.send(busy, it.action) } } }
                    if (page.nightNote.isNotEmpty()) Text(page.nightNote, Modifier.align(Alignment.CenterVertically), style = Type.small, color = palette.soft)
                }
                if (page.night != null) Text(NIGHT_TITLE, style = Type.small, color = palette.soft)
            }
        }
    }

    for (publish in page.publishes) PublishBox(publish)

    if (page.stages.isNotEmpty()) {
        val name = page.stages[page.stage]
        Column(
            Modifier.semantics(mergeDescendants = true) { contentDescription = "Stage ${page.stage + 1} of ${page.stages.size}: $name" },
            Arrangement.spacedBy(8.dp),
        ) {
            StageRail(page.stages.size, page.stage)
            val soft = palette.soft
            Text(
                buildAnnotatedString {
                    withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(name) }
                    if (page.stageSince.isNotEmpty()) withStyle(SpanStyle(color = soft)) { append(" · " + page.stageSince) }
                },
                style = Type.body,
            )
        }
    }
    page.draftsNote?.let { Text(it, style = Type.body, color = palette.soft) }

    Block(page.ticket.title) { TicketView(page.key, page.ticket, part == "ticket") }
    page.pulls?.let { TaskPullsView(it) }

    page.code?.let { code ->
        Block("Code") {
            when {
                code.isEmpty() -> Text("No code yet.", style = Type.body, color = palette.soft)
                page.everythingMerged -> Fold("Everything is merged") { CodeRows(code) }
                else -> CodeRows(code)
            }
        }
    }

    if (page.openItems.isNotEmpty()) {
        Fold("Open questions and blockers (${page.openItems.size})", open = page.blocked) {
            for (item in page.openItems) Text(item, style = Type.body)
        }
    }
    if (page.plan.isNotEmpty()) {
        Fold("Plan", open = page.planOpen || part == "plan") {
            val edit = page.planEdit
            if (edit == null) MarkdownText(page.plan) else PlanView(edit, part == "plan")
        }
    }
    if (page.decisions.isNotEmpty()) {
        Fold("Decisions (${page.decisions.size})") { for (d in page.decisions) Text("• $d", style = Type.body) }
    }
    if (page.documents.isNotEmpty()) {
        Fold("Documents (${page.documents.size})") { for (d in page.documents) DocumentLine(d) }
    }
    if (page.code != null) {
        Fold("What the assistant did") {
            page.doing?.let { Text(it, style = Type.body) }
            page.tests?.let { Text(it, style = Type.body, color = if (page.testsFailed) palette.warn else palette.soft) }
            for (n in page.notes) Text("• $n", style = Type.body, color = palette.soft)
            if (page.notesWent.isNotEmpty()) Text(page.notesWent, style = Type.small, color = palette.soft)
            for (line in page.did) Text(line, style = Type.body)
        }
    }
}

/** "Project › LAN-232 · In review": a tap on the key opens the ticket in the tracker, when there is one. */
@Composable
private fun Crumb(page: TaskPage) {
    val uri = LocalUriHandler.current
    val at = page.crumb.indexOf(page.key)
    if (page.tracker.isEmpty() || at < 0) return Text(page.crumb, style = Type.small, color = palette.soft)
    val keyed = buildAnnotatedString {
        append(page.crumb.substring(0, at))
        withLink(LinkAnnotation.Clickable("tracker", TextLinkStyles(SpanStyle(textDecoration = TextDecoration.Underline))) { runCatching { uri.openUri(page.tracker) } }) { append(page.key) }
        append(page.crumb.substring(at + page.key.length))
    }
    Text(keyed, style = Type.small, color = palette.soft)
}

/** The ticket as the tracker has it: in a few lines or as written, who wrote it, and its comments. */
@Composable
private fun TicketView(key: String, ticket: TicketCard, commentsOpen: Boolean) {
    val phone = LocalPhone.current
    val scope = rememberCoroutineScope()
    var short by rememberSaveable { mutableStateOf(true) }
    when {
        ticket.reading -> Text(TicketCard.READING, style = Type.body, color = palette.soft)
        ticket.failed -> {
            Text(ticket.summary, style = Type.body)
            Flow {
                Text(TicketCard.FAILED + " · ", Modifier.align(Alignment.CenterVertically), style = Type.small, color = palette.soft)
                LeadLink(TicketCard.AGAIN, small = true) { scope.launch { phone.store.loadTask(key, again = true) } }
            }
        }
        ticket.short == null && ticket.description.isEmpty() && ticket.byline.isEmpty() -> Text(ticket.summary, style = Type.body)
        else -> {
            val brief = ticket.short
            if (brief != null) {
                Segments(ticket.title, listOf("short" to TicketCard.SHORT, "original" to TicketCard.ORIGINAL), if (short) "short" else "original") { short = it == "short" }
            }
            if (brief != null && short) {
                Text(brief.what, style = Type.body)
                Text(TicketCard.NEEDED, style = Type.small, color = palette.soft)
                for (n in brief.needed) Text("• $n", style = Type.body)
            } else if (ticket.description.isNotEmpty()) {
                MarkdownText(ticket.description)
            }
            // the ticket opens in the tracker from its key, over the page
            if (ticket.byline.isNotEmpty()) Text(ticket.byline, style = Type.small, color = palette.soft)
            if (ticket.comments.isNotEmpty()) {
                Fold(ticket.commentsTitle, open = commentsOpen) { for (c in ticket.comments) CommentView(c) }
            }
        }
    }
}

/** A comment in the tracker; the owner answers it under their own name, after one confirmation. */
@Composable
private fun CommentView(c: CommentRow) {
    val asking = rememberAsking()
    var replying by remember { mutableStateOf(false) }
    val text = rememberTextFieldState()
    val soft = palette.soft
    Text(
        buildAnnotatedString {
            withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(c.who) }
            withStyle(SpanStyle(color = soft)) { append(" · " + c.day) }
        },
        style = Type.small,
    )
    Text(c.text, style = Type.body)
    if (replying) {
        InputBox(text, c.placeholder)
        Flow {
            PrimaryButton(TicketCard.POST, text.typed.isNotEmpty()) {
                val words = text.typed
                asking.ask(c.confirm(words)) {
                    val posted = act(c.action(words), null)
                    if (posted) {
                        replying = false
                        text.clearText()
                        loadTask(c.task, again = true)
                    }
                    posted
                }
            }
            PlainButton("Cancel") { replying = false }
        }
    } else {
        Flow { PlainButton(TicketCard.REPLY) { replying = true } }
    }
}

/** The plan, and while it waits for the yes a way to change it with one's own hands: what is saved is what gets built. */
@Composable
private fun PlanView(edit: PlanEdit, startOpen: Boolean) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    var editing by rememberSaveable(edit.task) { mutableStateOf(false) }
    val text = rememberTextFieldState()
    LaunchedEffect(edit.task) {
        if (startOpen) {
            text.setTextAndPlaceCursorAtEnd(edit.plan)
            editing = true
        }
    }
    if (!editing) {
        MarkdownText(edit.plan)
        Flow {
            PlainButton(PlanEdit.EDIT) {
                text.setTextAndPlaceCursorAtEnd(edit.plan)
                editing = true
            }
        }
        Text(PlanEdit.NOTE, style = Type.small, color = palette.soft)
    } else {
        InputBox(text, "The plan")
        Flow {
            PrimaryButton(PlanEdit.SAVE, !busy.on) {
                val action = edit.action(text.text.toString())
                if (action == null) editing = false else phone.send(busy, action, PlanEdit.DONE) { if (it) editing = false }
            }
            PlainButton(PlanEdit.CANCEL, !busy.on) { editing = false }
        }
    }
}

/** "Drive · " the label " · 29 Nov": a page of the app, or an https link that opens outside it. */
@Composable
private fun DocumentLine(d: DocumentRow) {
    val ways = LocalWays.current
    val uri = LocalUriHandler.current
    Flow {
        Text(d.kind + " · ", Modifier.align(Alignment.CenterVertically), style = Type.small, color = palette.soft)
        val to = d.to
        when {
            to != null -> LeadLink(d.label, underline = true) { ways.go(to) }
            d.link.startsWith("https://") -> LeadLink(d.label, underline = true) { uri.openUri(d.link) }
            else -> Text(d.label, Modifier.align(Alignment.CenterVertically), style = Type.body)
        }
        if (d.rest.isNotEmpty()) Text(d.rest.removePrefix(" · "), Modifier.align(Alignment.CenterVertically), style = Type.small, color = palette.soft)
    }
}

/** A part of a page under its name. */
@Composable
fun Block(title: String, content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.padding(top = 6.dp), Arrangement.spacedBy(8.dp)) {
        Text(title, Modifier.semantics { heading() }, style = Type.section)
        content()
    }
}

@Composable
private fun CodeRows(code: List<CodeRow>) {
    val ways = LocalWays.current
    for (row in code) {
        RowCard({ ways.go(Place.Changes(row.id)) }) {
            Text(row.title, style = Type.title)
            Text(listOf(row.badge, row.name).filter { it.isNotEmpty() }.joinToString(" · "), style = Type.small, color = palette.soft)
            TurnLine(row.turn, row.text)
            if (row.reviewers.isNotEmpty()) Text(row.reviewers, style = Type.small, color = palette.soft)
        }
    }
}

/** The stages as a line with a stop for each: what is behind is filled, a larger dot stands where things are. */
@Composable
private fun StageRail(count: Int, at: Int) {
    val clay = palette.clay
    val line = palette.lineStrong
    val paper = palette.paper
    Canvas(Modifier.fillMaxWidth().height(14.dp)) {
        val y = size.height / 2
        val big = 7.dp.toPx()
        val small = 4.dp.toPx()
        val step = if (count > 1) (size.width - 2 * big) / (count - 1) else 0f
        fun x(i: Int) = big + i * step
        for (i in 1 until count) drawLine(if (i <= at) clay else line, Offset(x(i - 1), y), Offset(x(i), y), 2.dp.toPx())
        for (i in 0 until count) {
            val r = if (i == at) big else small
            drawCircle(if (i <= at) clay else paper, r, Offset(x(i), y))
            drawCircle(if (i <= at) clay else line, r - 1.dp.toPx(), Offset(x(i), y), style = Stroke(2.dp.toPx()))
        }
    }
}
