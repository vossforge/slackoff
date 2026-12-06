// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The projects, one project's page and a note of a project. The words come
// from ProjectsPage and ProjectPage; this draws them.

package com.vossforge.slackoff.ui

import android.content.Context
import android.content.Intent
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.NoteRead
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Picker
import com.vossforge.slackoff.model.ProjectCard
import com.vossforge.slackoff.model.ProjectPage
import com.vossforge.slackoff.model.WaitRow
import com.vossforge.slackoff.model.Words

@Composable
fun ProjectsScreen() {
    val ways = LocalWays.current
    val phone = LocalPhone.current
    val page = LocalShown.current.projects()
    TopPage {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(page.title, Modifier.weight(1f).semantics { heading() }, style = Type.heading)
            AskButton("projects")
        }
        page.nothing?.let { Text(it, Modifier.padding(vertical = 18.dp), style = Type.body, color = palette.soft) }
        for (card in page.cards) ProjectCardView(card)
        if (page.quiet.isNotEmpty()) Fold(page.quietFold) { for (card in page.quiet) ProjectCardView(card) }
        if (page.hidden.isNotEmpty()) {
            Fold(page.hiddenFold) {
                for (row in page.hidden) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(row.name, Modifier.weight(1f), style = Type.body, color = palette.soft)
                        PlainButton(row.button) { phone.launch { act(row.show, row.done) } }
                    }
                }
            }
        }
        if (page.others) {
            RowCard({ ways.go(Place.AllProjects) }) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text("All projects", Modifier.weight(1f), style = Type.title)
                    Chevron(false, palette.soft)
                }
            }
        }
    }
}

/** A project as a card: its name, what waits, how far it is. */
@Composable
private fun ProjectCardView(card: ProjectCard) {
    val ways = LocalWays.current
    RowCard({ ways.go(Place.Project(card.id)) }) {
        Text(card.name, style = TextStyle(fontFamily = FontFamily.Serif, fontWeight = FontWeight.Medium, fontSize = 20.sp, lineHeight = 25.sp))
        if (card.focus.isNotEmpty()) Text(card.focus, style = Type.body)
        val waiting = palette.waiting
        Text(
            buildAnnotatedString {
                if (card.waits) withStyle(SpanStyle(color = waiting)) { append("● ") }
                append(card.waiting)
            },
            Modifier.padding(top = 2.dp),
            style = Type.body.copy(fontWeight = if (card.waits) FontWeight.SemiBold else FontWeight.Normal),
            color = if (card.waits) palette.ink else palette.soft,
        )
        ProgressBar(card.parts, card.progress.replace(" · ", ", "))
        Text(card.progress, Modifier.clearAndSetSemantics {}, style = Type.small, color = palette.soft)
        if (card.meeting.isNotEmpty()) Text(card.meeting, Modifier.padding(top = 2.dp), style = Type.small, color = palette.soft)
    }
}

/** Every project in one line each, with its star. */
@Composable
fun AllProjectsScreen() {
    val ways = LocalWays.current
    val page = LocalShown.current.projects(all = true)
    SubPage(page.title) {
        page.nothing?.let { Text(it, style = Type.body, color = palette.soft) }
        for (card in page.cards) {
            RowCard {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    Column(Modifier.weight(1f).clickable(role = Role.Button) { ways.go(Place.Project(card.id)) }, Arrangement.spacedBy(4.dp)) {
                        Text(card.name, style = Type.title)
                        Text(card.waiting, style = Type.small, color = palette.soft)
                    }
                    Star(card.starred, card.star)
                }
            }
        }
    }
}

/** The star beside a project's name: filled when the project is one of the favourites. */
@Composable
private fun Star(on: Boolean, action: Action) {
    val phone = LocalPhone.current
    Box(
        Modifier
            .sizeIn(minWidth = 44.dp, minHeight = 44.dp)
            .clickable(role = Role.Button) { phone.launch { act(action) } }
            .semantics {
                contentDescription = if (on) "In your favourites. Press to remove." else "Add to your favourites"
                selected = on
            },
        contentAlignment = Alignment.Center,
    ) {
        Text(if (on) "★" else "☆", fontSize = 22.sp, color = if (on) palette.waiting else palette.lineStrong)
    }
}

/** How far a project is, as one thin bar: done, in review, in progress, not started. */
@Composable
private fun ProgressBar(parts: List<Int>, says: String) {
    val colours = listOf(palette.ink, palette.clay, palette.soft, palette.lineStrong)
    val total = parts.sum().coerceAtLeast(1)
    Row(
        Modifier
            .padding(top = 6.dp, bottom = 2.dp)
            .fillMaxWidth()
            .height(6.dp)
            .clip(RoundedCornerShape(3.dp))
            .background(palette.line)
            .semantics { contentDescription = says },
        horizontalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        parts.forEachIndexed { i, n ->
            if (n > 0) Box(Modifier.weight(n.toFloat() / total).height(6.dp).background(colours[minOf(i, colours.size - 1)]))
        }
        val rest = 1f - parts.sum().toFloat() / total
        if (rest > 0.001f) Spacer(Modifier.weight(rest))
    }
}

@Composable
fun ProjectScreen(id: String) {
    val context = LocalContext.current
    val prefs = remember { context.getSharedPreferences("slackoff", Context.MODE_PRIVATE) }
    // board, list or overview: kept on the phone, as the browser keeps it
    var chosen by remember { mutableStateOf(prefs.getString("projectView", "board") ?: "board") }
    val page = LocalShown.current.project(id)
    val view = page?.let { if (!it.hasOverview && chosen == "overview") "board" else chosen } ?: "board"
    SubPage("Project", bottom = if (page != null && view != "overview") ({ NewTaskBar(page.add) }) else null) {
        if (page == null) {
            Text("This project no longer exists.", style = Type.body, color = palette.soft)
        } else {
            ProjectHead(page, view) {
                chosen = it
                prefs.edit().putString("projectView", it).apply()
            }
            if (!page.hasOverview && page.overviewError.isNotEmpty()) Text(page.overviewError, style = Type.small, color = palette.soft)
            // the project's own actions in one row under its head, as the browser has them beside its title:
            // Hide puts the project away, it leaves every page and Projects brings it back
            Flow {
                if (!page.hasOverview) OverviewButton(page)
                page.hide?.let { hide ->
                    val phone = LocalPhone.current
                    PlainButton(ProjectPage.HIDE) { phone.launch { act(hide, page.name + ProjectPage.HIDDEN) } }
                }
            }
            page.writeDocument?.let { DocumentForm(it, LocalLaunch.current.writeDocument == "yes") }
            when (view) {
                "overview" -> Overview(page)
                "list" -> TaskList(page)
                else -> Board(page)
            }
            if (view != "overview") Below(page)
            Documents(page)
        }
    }
}

@Composable
private fun ProjectHead(page: ProjectPage, view: String, choose: (String) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(page.name, Modifier.weight(1f, fill = false).semantics { heading() }, style = Type.heading)
            Star(page.starred, page.star)
        }
        if (page.focus.isNotEmpty()) Text(page.focus, style = Type.body)
        page.source?.let { Source(it) }
        page.deadline?.let { d ->
            // the day as a tag, red when it is two weeks away or closer
            Row(Modifier.padding(top = 2.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                Text(
                    d.date,
                    Modifier.background(if (d.soon) palette.warn else palette.raised, RoundedCornerShape(6.dp)).padding(horizontal = 8.dp, vertical = 2.dp),
                    style = Type.small.copy(fontSize = 12.sp, fontWeight = FontWeight.SemiBold),
                    color = if (d.soon) Color.White else palette.ink,
                )
                Text(
                    d.left, style = Type.small.copy(fontWeight = if (d.soon) FontWeight.SemiBold else FontWeight.Normal),
                    color = if (d.soon) palette.warn else palette.soft,
                )
            }
            Text(
                buildAnnotatedString {
                    append("Deadline: ")
                    withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(d.what) }
                },
                style = Type.body,
            )
        }
        for (f in page.facts) Text(f, style = Type.small, color = palette.soft)
        page.ownNote?.let { OwnNote(it) }
    }
    Segments(
        "How the project is shown",
        listOf("board" to "Board", "list" to "List") + if (page.hasOverview) listOf("overview" to "Overview") else emptyList(),
        view, choose,
    )
}

/**
 * The project's own note, quietly: "Note: projects/shop.md", opened in place with a tap. While the
 * owner has to choose, the notes that could be it stand as plain buttons; once opened, another may be chosen.
 */
@Composable
private fun OwnNote(note: ProjectPage.OwnNoteLine) {
    val phone = LocalPhone.current
    var open by remember { mutableStateOf(false) }
    if (note.label.isNotEmpty()) {
        Text(
            note.label + if (open) "  ▾" else "  ▸",
            Modifier.clickable(role = Role.Button, onClickLabel = if (open) "Fold the note" else "Open the note") { open = !open },
            style = Type.small, color = palette.soft,
        )
        if (open) MarkdownText(note.text)
    }
    if (note.choices.isEmpty() || note.label.isNotEmpty() && !open) return
    Text(if (note.label.isEmpty()) "Which note is this project's?" else "Another note", style = Type.small, color = palette.soft)
    Flow {
        for (c in note.choices) {
            PlainButton((if (c.on) "✓ " else "") + c.label) { phone.launch { act(c.action, "This note goes with the project") } }
        }
        note.free?.let { f -> PlainButton(f.label) { phone.launch { act(f.action, "The app finds the project's note again") } } }
    }
}

// where the project was found, in quiet small lines; a ticket the app has opens its task
@Composable
private fun Source(source: ProjectPage.Source) {
    val ways = LocalWays.current
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text(source.from, style = Type.small, color = palette.soft)
        if (source.goal.isNotEmpty()) Text(source.goal, style = Type.small, color = palette.soft)
        if (source.people.isNotEmpty()) Text(source.people, style = Type.small, color = palette.soft)
        if (source.tickets.isNotEmpty()) Flow(spacing = 6) {
            Text("Tickets:", style = Type.small, color = palette.soft)
            for (t in source.tickets) {
                val to = t.to
                if (to == null) Text(t.key, style = Type.small, color = palette.soft)
                else Text(t.key, Modifier.clickable(role = Role.Button) { ways.go(to) }, style = Type.small, color = palette.accent)
            }
        }
    }
}

// the stages one under the other, as the browser client stacks them on a narrow screen; a stage with no task is left out
@Composable
private fun Board(page: ProjectPage) {
    val ways = LocalWays.current
    page.noTasks?.let { Text(it, Modifier.padding(vertical = 12.dp), style = Type.body, color = palette.soft) }
    for (column in page.board) {
        Column(Modifier.padding(top = 4.dp), Arrangement.spacedBy(8.dp)) {
            val soft = palette.soft
            Text(
                buildAnnotatedString {
                    withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(column.name) }
                    withStyle(SpanStyle(color = soft)) { append("  ${column.cards.size}") }
                },
                Modifier.semantics { heading() },
                style = Type.small,
            )
            for (card in column.cards) {
                RowCard({ ways.go(Place.Task(card.key)) }) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(card.key, Modifier.weight(1f), style = Type.small, color = palette.soft)
                        if (card.mark.isNotEmpty()) {
                            Text(
                                card.mark, Modifier.semantics { contentDescription = card.says },
                                style = Type.small, color = if (card.wrong) palette.warn else palette.waiting,
                            )
                        }
                    }
                    Text(card.title, style = Type.title)
                    if (card.wrong) Text(card.says, style = Type.small, color = palette.warn)
                    card.pulls?.let { TaskPullsView(it, board = true) }
                    if (card.age.isNotEmpty()) Text(card.age, style = Type.small, color = palette.soft)
                }
            }
        }
    }
}

@Composable
private fun TaskList(page: ProjectPage) {
    val ways = LocalWays.current
    page.noTasks?.let { Text(it, Modifier.padding(vertical = 12.dp), style = Type.body, color = palette.soft) }
    for (group in page.list) {
        Column(Modifier.padding(top = 4.dp), Arrangement.spacedBy(8.dp)) {
            Box(Modifier.semantics { heading() }) { TurnLine(group.turn, group.rows.size.toString()) }
            for (row in group.rows) {
                RowCard({ ways.go(Place.Task(row.key)) }) {
                    val soft = palette.soft
                    Text(
                        buildAnnotatedString {
                            withStyle(SpanStyle(color = soft)) { append(row.key + "  ") }
                            withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(row.title) }
                        },
                        style = Type.body,
                    )
                    if (row.stage.isNotEmpty()) Box(Modifier.padding(vertical = 1.dp)) { Pill(row.stage) }
                    if (row.text.isNotEmpty()) Text(row.text, style = Type.small, color = palette.soft)
                    if (row.age.isNotEmpty()) Text(row.age, style = Type.small, color = palette.soft)
                }
            }
        }
    }
}

@Composable
private fun Overview(page: ProjectPage) {
    val ways = LocalWays.current
    val o = page.overview
    if (page.overviewWriting) Text(ProjectPage.WRITING_OVERVIEW, Modifier.padding(vertical = 4.dp), style = Type.body, color = palette.soft)
    if (page.overviewError.isNotEmpty()) Text(page.overviewError, style = Type.small, color = palette.soft)
    if (o == null) {
        if (page.noOverview.isNotEmpty()) Text(page.noOverview, Modifier.padding(vertical = 12.dp), style = Type.body, color = palette.soft)
        OverviewButton(page)
        return
    }
    OverviewButton(page)
    SectionTitle("What it is")
    Text(o.about, style = Type.body)
    Text(o.ownerPart, style = Type.body)
    if (o.blockers.isNotEmpty()) {
        SectionTitle("Waiting for others · ${o.blockers.size}")
        for (row in o.blockers) WaitRowView(row)
    }
    if (o.needs.isNotEmpty()) {
        SectionTitle("Needs you · ${o.needs.size}")
        for (need in o.needs) {
            val to = need.to
            RowCard(to?.let { { ways.go(it) } }) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
                        Text(need.text, style = Type.body)
                        if (need.who.isNotEmpty()) Text(need.who, style = Type.small, color = palette.soft)
                    }
                    if (to != null) {
                        Spacer(Modifier.width(8.dp))
                        Chevron(false, palette.soft)
                    }
                }
            }
        }
    }
    if (o.areas.isNotEmpty()) {
        SectionTitle("Parts of the project")
        for (area in o.areas) {
            Column(Modifier.padding(top = 2.dp), Arrangement.spacedBy(6.dp)) {
                Text(area.name, style = Type.title)
                val soft = palette.soft
                for (part in area.parts) {
                    Text(
                        buildAnnotatedString {
                            withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(part.name) }
                            withStyle(SpanStyle(color = soft)) { append(" — " + part.text) }
                        },
                        style = Type.body,
                    )
                }
            }
        }
    }
    if (o.decisions.isNotEmpty()) {
        SectionTitle("Decisions")
        for (d in o.decisions) Text(d, style = Type.body)
    }
    Text(o.written, Modifier.padding(top = 6.dp), style = Type.small, color = palette.soft)
}

/** Under the tasks: who the owner waits for, and what was decided lately. */
@Composable
private fun Below(page: ProjectPage) {
    if (page.waiting.isNotEmpty()) {
        SectionTitle("Waiting for answers")
        for (row in page.waiting) WaitRowView(row)
    }
    if (page.decisions.isNotEmpty()) {
        SectionTitle("Decisions this week")
        for (d in page.decisions) Text(d, style = Type.body)
    }
}

@Composable
private fun Documents(page: ProjectPage) {
    if (page.documents.isEmpty()) return
    val ways = LocalWays.current
    val context = LocalContext.current
    SectionTitle("Documents")
    for (doc in page.documents) {
        val to = doc.to
        val link = doc.link
        val open: (() -> Unit)? = when {
            to != null -> ({ ways.go(to) })
            link != null -> ({ runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse(link))) }; Unit })
            else -> null
        }
        RowCard(open) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
                    Text(doc.title, style = Type.body.copy(fontWeight = if (open != null) FontWeight.SemiBold else FontWeight.Normal))
                    if (doc.note.isNotEmpty()) Text(doc.note, style = Type.small, color = palette.soft)
                }
                if (open != null) {
                    Spacer(Modifier.width(8.dp))
                    if (link != null && to == null) LineIcon(LineIcons.arrowOut, 13, palette.soft, weight = 1.9f) else Chevron(false, palette.soft)
                }
            }
        }
    }
}

/** Someone the owner waits for, and the reminder to them: written here, sent on the owner's press. */
@Composable
private fun WaitRowView(row: WaitRow) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val busy = rememberBusy()
    var writing by remember { mutableStateOf(false) }
    val text = rememberTextFieldState()
    RowCard {
        val to = row.to
        Text(
            buildAnnotatedString {
                withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(row.name) }
                append(": " + row.about)
            },
            Modifier.fillMaxWidth().then(if (to != null && !writing) Modifier.clickable(role = Role.Button) { ways.go(to) } else Modifier),
            style = Type.body,
        )
        if (writing) {
            Box(Modifier.padding(top = 4.dp)) { InputBox(text, row.placeholder) }
            Flow {
                PrimaryButton(if (busy.on) "One moment…" else "Send the reminder", !busy.on && text.typed.isNotEmpty()) {
                    phone.send(busy, row.action.copy(text = text.typed), row.done) { if (it) writing = false }
                }
                PlainButton("Cancel", !busy.on) { writing = false }
            }
            Text(row.note, style = Type.small, color = palette.soft)
        } else {
            if (row.meta.isNotEmpty()) Text(row.meta, style = Type.small, color = palette.soft)
            Flow(Modifier.padding(top = 4.dp)) {
                PlainButton(row.button) {
                    text.setTextAndPlaceCursorAtEnd(row.start)
                    writing = true
                }
            }
        }
    }
}

/** The bar at the bottom of a project: a new task, in the owner's own words. */
@Composable
private fun NewTaskBar(add: Action) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    var writing by remember { mutableStateOf(false) }
    val text = rememberTextFieldState()
    val focus = remember { FocusRequester() }
    BottomBar {
        if (writing) {
            LaunchedEffect(Unit) { focus.requestFocus() }
            InputBox(text, ProjectPage.NEW_TASK_PLACEHOLDER, Modifier.focusRequester(focus))
            Flow {
                PrimaryButton(if (busy.on) "One moment…" else "Add the task", !busy.on && text.typed.isNotEmpty()) {
                    phone.send(busy, add.copy(text = text.typed), "The task is added") {
                        if (it) {
                            text.clearText()
                            writing = false
                        }
                    }
                }
                PlainButton("Cancel", !busy.on) { writing = false }
            }
            Text(ProjectPage.NEW_TASK_NOTE, style = Type.small, color = palette.soft)
        } else {
            Flow { PrimaryButton(ProjectPage.NEW_TASK) { writing = true } }
        }
    }
}

/** Something written down about a project, read from the server when the page opens. */
@Composable
fun NoteScreen(project: String, note: String) {
    val phone = LocalPhone.current
    val read = LocalShown.current.note(project, note)
    LaunchedEffect(project, note) { phone.store.loadNote(project, note) }
    SubPage("Note") {
        when (read) {
            NoteRead.Opening -> Text("Opening…", style = Type.body, color = palette.soft)
            NoteRead.Failed -> Text("This note could not be read.", style = Type.body, color = palette.soft)
            is NoteRead.Text -> {
                Text("Updated " + Words.day(read.note.updated), style = Type.small, color = palette.soft)
                MarkdownText(read.note.markdown)
            }
        }
    }
}

/** "Write overview", or "Refresh" once one is written, with who writes it; the assistant only reads. */
@Composable
private fun OverviewButton(page: ProjectPage) {
    if (page.overviewButton.isEmpty()) return
    val phone = LocalPhone.current
    val busy = rememberBusy()
    var picker by remember { mutableStateOf(Picker()) }
    val go = { phone.send(busy, page.writeOverview(picker), ProjectPage.OVERVIEW_DONE) { if (it) picker = Picker() } }
    // one split button: filled to write the first one, outlined to refresh it
    StartButton(page.overviewButton, picker, enabled = !busy.on, primary = page.overviewButton != ProjectPage.REFRESH, choose = { picker = it }) { go() }
}
