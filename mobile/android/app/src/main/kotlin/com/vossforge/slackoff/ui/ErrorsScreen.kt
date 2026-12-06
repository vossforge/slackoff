// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The errors of the week, with the marks people put on them. The words come
// from ErrorsPage; this draws them.

package com.vossforge.slackoff.ui

import android.content.Intent
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.rememberScrollState
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withStyle
import com.vossforge.slackoff.model.ErrorDetails
import com.vossforge.slackoff.model.ErrorRow

@Composable
fun ErrorsScreen() {
    val shown = LocalShown.current
    var filter by rememberSaveable { mutableStateOf("open") }
    val words = rememberTextFieldState()
    val page = shown.errors(filter, words.text.toString())
    SubPage("Errors") {
        Head("Errors", page.note, page.failed, ask = "errors")
        val nothing = page.nothing
        if (nothing != null) {
            Text(nothing, Modifier.padding(vertical = 18.dp), style = Type.body, color = palette.soft)
        } else {
            Segments("Which errors to show", page.filters.map { it.id to it.label }, filter) { filter = it }
            Field(words, hint = "Filter by words", label = "Filter by words", keyboard = androidx.compose.ui.text.input.KeyboardType.Text) {}
            page.noFit?.let { Text(it, Modifier.padding(vertical = 12.dp), style = Type.body, color = palette.soft) }
            for (row in page.rows) ErrorRowView(row)
        }
    }
}

@Composable
private fun ErrorRowView(row: ErrorRow) {
    val phone = LocalPhone.current
    val context = LocalContext.current
    val busy = rememberBusy()
    // red is for what nobody looked at yet
    val colour = when (row.kind) {
        "new" -> palette.warn
        "mine" -> palette.good
        else -> palette.soft
    }
    RowCard {
        // the row stays one line; what the source told of the error opens on a tap
        Fold(row.title) { ErrorDetailsView(row.details) }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(
                row.state,
                Modifier.border(1.dp, colour, CircleShape).padding(horizontal = 8.dp, vertical = 2.dp),
                style = Type.small.copy(fontSize = 12.sp, fontWeight = FontWeight.SemiBold), color = colour,
            )
            Text(row.times + " · " + row.last, style = Type.small, color = palette.soft)
        }
        Flow(Modifier.padding(top = 4.dp)) {
            row.again?.let { again -> PlainButton("Show again", enabled = !busy.on) { phone.send(busy, again) } }
            for (mark in row.marks) {
                val shape = RoundedCornerShape(8.dp)
                val clay = palette.clay
                Box(
                    Modifier
                        .clip(shape)
                        .background(if (mark.on) palette.accentSoft else palette.surface)
                        .border(1.dp, if (mark.on) palette.accentSoft else palette.lineStrong, shape)
                        // the chosen mark looks like a chosen tab: a clay line along its bottom
                        .drawBehind { if (mark.on) drawRect(clay, Offset(0f, size.height - 2.dp.toPx()), Size(size.width, 2.dp.toPx())) }
                        .clickable(role = Role.Button) { phone.send(busy, mark.action) }
                        .semantics { stateDescription = if (mark.on) "selected" else "" }
                        .heightIn(min = 48.dp)
                        .padding(horizontal = 12.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(mark.label, style = Type.small.copy(fontSize = 15.sp, fontWeight = if (mark.on) FontWeight.SemiBold else FontWeight.Normal), color = palette.ink)
                }
            }
        }
        // where to read more, as on the web: a link is a word, a button does something
        if (row.logs != null || row.alert != null) {
            Row(horizontalArrangement = Arrangement.spacedBy(18.dp)) {
                for ((label, link) in listOf("Logs" to row.logs, "Alert" to row.alert)) {
                    if (link == null) continue
                    Text(
                        "$label ↗",
                        Modifier.clickable(role = Role.Button) { context.startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse(link))) }.heightIn(min = 48.dp).padding(vertical = 8.dp),
                        style = Type.body, color = palette.accent,
                    )
                }
            }
        }
    }
}

/** What the source told of one error: the full message and stack, where and when, the days, and the way to the source. */
@Composable
private fun ErrorDetailsView(d: ErrorDetails) {
    val context = LocalContext.current
    val block = Modifier.fillMaxWidth().background(palette.raised, RoundedCornerShape(8.dp)).padding(10.dp)
    val mono = Type.small.copy(fontFamily = FontFamily.Monospace)
    SelectionContainer {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(d.text, style = Type.body)
            d.days?.let { Line("Days", it) }
            d.message?.let { Text(it, block, style = mono) }
            d.stack?.let { Text(it, block.horizontalScroll(rememberScrollState()), style = mono, softWrap = false) }
            for ((name, value) in d.lines) Line(name, value)
            d.none?.let { Text(it, style = Type.small, color = palette.soft) }
        }
    }
    val link = d.link
    if (d.open != null && link != null) {
        Text(
            d.open + " ↗",
            Modifier.clickable(role = Role.Button) { context.startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse(link))) }.heightIn(min = 48.dp).padding(vertical = 8.dp),
            style = Type.body, color = palette.accent,
        )
    }
}

/** "Service: billing", the name soft. */
@Composable
private fun Line(name: String, value: String) {
    val soft = palette.soft
    Text(
        buildAnnotatedString {
            withStyle(SpanStyle(color = soft)) { append("$name: ") }
            append(value)
        },
        style = Type.small, color = palette.ink,
    )
}
