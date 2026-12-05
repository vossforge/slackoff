// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One task's page. The words come from TaskPage; this draws them.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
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
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.CodeRow
import com.vossforge.slackoff.model.Deed
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.TaskPage

@Composable
fun TaskScreen(key: String) {
    val shown = LocalShown.current
    val page = shown.task(key)
    SubPage(key) {
        if (page == null) Text("This task no longer exists.", style = Type.body, color = palette.soft) else TaskContent(page)
    }
}

@Composable
private fun ColumnScope.TaskContent(page: TaskPage) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val busy = rememberBusy()
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(page.crumb, style = Type.small, color = palette.soft)
        Text(page.title, Modifier.semantics { heading() }, style = Type.heading)
    }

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
                        PrimaryButton(if (busy.on) "One moment…" else button.label, enabled = !busy.on) {
                            (button.does as? Deed.Send)?.let { phone.send(busy, it.action) }
                        }
                    }
                    page.chat?.let { chat -> PlainButton(chat.label) { ways.go(chat.to) } }
                }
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

    Block(page.ticketTitle) { Text(page.summary, style = Type.body) }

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
    if (page.plan.isNotEmpty()) Fold("Plan", open = page.planOpen) { Text(page.plan, style = Type.body) }
    if (page.decisions.isNotEmpty()) {
        Fold("Decisions (${page.decisions.size})") { for (d in page.decisions) Text("• $d", style = Type.body) }
    }
    if (page.code != null) {
        Fold("What the assistant did") {
            page.doing?.let { Text(it, style = Type.body) }
            page.tests?.let { Text(it, style = Type.body, color = if (page.testsFailed) palette.warn else palette.soft) }
            for (n in page.notes) Text("• $n", style = Type.body, color = palette.soft)
            for (line in page.did) Text(line, style = Type.body)
        }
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
