// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A colleague's pull request the owner was asked to review: what it is, what
// the assistant made of it, the code with the comments that are not posted
// yet, and at the bottom edge the ways to send the review. The words come
// from ReviewPage; nothing reaches the code host before the owner's yes.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.ReviewPage
import com.vossforge.slackoff.model.Testing

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ReviewScreen(id: String) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val shown = LocalShown.current
    val page = shown.review(id)
    val open = remember { mutableStateMapOf<String, Boolean>() }
    var editing by remember { mutableStateOf<Spot?>(null) }
    var sending by remember { mutableStateOf<ReviewPage.Verdict?>(null) }
    var refreshing by remember { mutableStateOf(false) }
    val scroll = rememberScrollState()
    val scope = rememberCoroutineScope()
    var top by remember { mutableStateOf(0f) }
    val heads = remember { mutableMapOf<String, Float>() }
    // a file's name in the list of files opens its diff and goes to it
    val goFile: (String) -> Unit = { name ->
        open[name] = true
        scope.launch {
            delay(300)
            heads[name]?.let { y -> scroll.animateScrollTo((scroll.value + y - top - 8).toInt().coerceAtLeast(0)) }
        }
    }

    LaunchedEffect(id) { phone.store.loadChanges(id) }
    // the conversation is read again as soon as the assistant's review changes its state
    LaunchedEffect(page?.assistant, page?.scope) { page?.let { phone.store.followConversation(it.scope, 4, 30) } }

    Column(Modifier.fillMaxSize().background(palette.paper)) {
        TopBar("Review")
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = {
                refreshing = true
                phone.launch {
                    refresh()
                    loadChanges(id)
                    refreshing = false
                }
            },
            modifier = Modifier.weight(1f),
        ) {
            Column(
                Modifier.fillMaxSize().verticalScroll(scroll).onGloballyPositioned { top = it.positionInRoot().y - scroll.value }
                    .padding(top = 10.dp, bottom = 32.dp),
                Arrangement.spacedBy(14.dp),
            ) {
                if (page == null) {
                    // answered or closed since the way here was shown: no dead end, the way to the code host stays
                    val uri = androidx.compose.ui.platform.LocalUriHandler.current
                    Column(Modifier.padding(horizontal = 16.dp), Arrangement.spacedBy(6.dp)) {
                        Text(ReviewPage.GONE, style = Type.body, color = palette.soft)
                        shown.reviewsSeen[id]?.let { link -> LeadLink(link.label + " ↗") { runCatching { uri.openUri(link.url) } } }
                    }
                } else {
                    Head(page)
                    Column(Modifier.padding(horizontal = 16.dp), Arrangement.spacedBy(8.dp)) {
                        Text("Changes", Modifier.padding(top = 6.dp).semantics { heading() }, style = Type.section)
                        when {
                            page.noCode != null -> Text(page.noCode!!, Modifier.padding(vertical = 12.dp), style = Type.body, color = palette.soft)
                            page.files.isEmpty() -> Text("Loading the changes…", Modifier.padding(vertical = 12.dp), style = Type.body, color = palette.soft)
                        }
                        if (page.noCode == null && page.files.isNotEmpty()) ChangedFiles(page.files, open, goFile, all = { ways.go(com.vossforge.slackoff.model.Place.Code(id)) })
                    }
                    Column {
                        DiffList(
                            files = page.files,
                            marked = { name -> page.drafts.any { it.file == name } },
                            open = open,
                            editing = editing,
                            edit = { editing = it },
                            writes = page.writing != null,
                            place = { spot, at -> if (spot.side == "head") heads[spot.file] = at.positionInRoot().y },
                        ) { spot, here ->
                            for (box in page.drafts.filter { it.file == spot.file && it.line == spot.line && it.side == spot.side }) {
                                UnderLine { DraftView(id, box) }
                            }
                            for (a in askedUnder(page.scope, spot)) UnderLine { AskedView(a) }
                            val writing = page.writing
                            if (here && writing != null) UnderLine { ReviewLine(id, page.scope, spot, writing) { editing = null } }
                        }
                    }
                }
            }
        }
        if (page != null && page.verdicts.isNotEmpty()) {
            BottomBar {
                Flow {
                    for (v in page.verdicts) {
                        if (v.primary) PrimaryButton(v.label) { sending = v } else PlainButton(v.label) { sending = v }
                    }
                }
            }
        }
    }
    sending?.let { VerdictSheet(id, it) { sending = null } }
}

@Composable
private fun Head(page: ReviewPage) {
    Column(Modifier.padding(horizontal = 16.dp), Arrangement.spacedBy(10.dp)) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(page.name, style = Type.small, color = palette.soft)
            Text(page.title, Modifier.semantics { heading() }, style = Type.heading)
            if (page.explanation.isNotEmpty()) Text(page.explanation, style = Type.body)
            if (page.notesWent.isNotEmpty()) Text(page.notesWent, style = Type.small, color = palette.soft)
        }
        val uri = androidx.compose.ui.platform.LocalUriHandler.current
        page.hostLink?.let { link -> LeadLink(link.label) { runCatching { uri.openUri(link.url) } } }
        if (page.description.isNotEmpty()) Fold("Description") { Text(marked(page.description, palette.raised), style = Type.body) }
        val verdict = page.verdict
        if (verdict != null) {
            Plate { Text(verdict, style = Type.body) }
        } else {
            page.asks?.let { asks ->
                val waiting = palette.waiting
                val soft = palette.soft
                Plate {
                    Text(
                        buildAnnotatedString {
                            withStyle(SpanStyle(color = waiting)) { append("● ") }
                            withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(asks.who) }
                            withStyle(SpanStyle(color = soft)) { append(" · " + asks.note) }
                        },
                        style = Type.body,
                    )
                }
            }
            Text("The assistant's review", Modifier.padding(top = 6.dp).semantics { heading() }, style = Type.section)
            AssistantPart(page)
        }
        page.testing?.let { testing ->
            // the assistant runs the tests and lint on the head in a folder of its own; nothing is pushed or posted
            Text("Tests", Modifier.padding(top = 6.dp).semantics { heading() }, style = Type.section)
            Text(Testing.NOTE, style = Type.small, color = palette.soft)
            if (testing.running.isNotEmpty()) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                    BreathingDot()
                    Text(testing.running, style = Type.body)
                }
            }
            testing.offer?.let { Offers(listOf(it)) }
            testing.report?.let { TestReportView(it) }
        }
        if (page.whole.isNotEmpty()) {
            Text("Comments on the whole pull request", Modifier.padding(top = 6.dp).semantics { heading() }, style = Type.section)
            for (box in page.whole) {
                val shape = RoundedCornerShape(10.dp)
                Column(
                    Modifier.fillMaxWidth().background(palette.surface, shape).border(1.dp, palette.lineStrong, shape).padding(12.dp),
                    Arrangement.spacedBy(8.dp),
                ) { DraftView(page.id, box) }
            }
        }
    }
}

@Composable
private fun AssistantPart(page: ReviewPage) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val busy = rememberBusy()
    val start = Action("review.start", id = page.id)
    when (val a = page.assistant) {
        ReviewPage.Assistant.Fresh -> Plate {
            Text(ReviewPage.START_NOTE, style = Type.body, color = palette.soft)
            Flow(Modifier.padding(top = 4.dp)) { PrimaryButton(ReviewPage.START, !busy.on) { phone.send(busy, start) } }
        }
        ReviewPage.Assistant.Reading -> Plate {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                Spark()
                Text(ReviewPage.READING, style = Type.body)
            }
            Flow(Modifier.padding(top = 4.dp)) { PlainButton("Stop", !busy.on) { phone.send(busy, Action("assistant.stop", id = page.scope)) } }
        }
        is ReviewPage.Assistant.Read -> {
            for (w in a.warnings) {
                Plate(palette.warnSoft) {
                    Text(w.text, style = Type.body, color = palette.warn)
                    Flow(Modifier.padding(top = 4.dp)) { PrimaryButton(w.button, !busy.on) { phone.send(busy, start) } }
                }
            }
            // what the assistant said, the box to ask it more, and what else can be asked of it, in one box
            val shape = RoundedCornerShape(12.dp)
            Column(Modifier.fillMaxWidth().border(1.dp, palette.line, shape).padding(12.dp), Arrangement.spacedBy(12.dp)) {
                ChatTurns(shown.chat(page.scope))
                AttachedRow(page.scope)
                Composer(page.scope, "Ask about this pull request") { Action("review.ask", id = page.id, text = it) }
                if (a.lay || a.again) {
                    Flow {
                        if (a.lay) {
                            PlainButton(ReviewPage.LAY, !busy.on) {
                                phone.run(busy, { send(page.scope, Action("review.ask", id = page.id, text = ReviewPage.LAY_TEXT)) })
                            }
                        }
                        if (a.again) PlainButton(ReviewPage.AGAIN, !busy.on) { phone.send(busy, start) }
                    }
                }
            }
        }
    }
}

/** A comment that is written and not posted yet: the owner's own, or one the assistant drafted. */
@Composable
private fun DraftView(review: String, box: ReviewPage.DraftBox) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    var editing by remember(box.id) { mutableStateOf(false) }
    val text = rememberTextFieldState()
    if (editing) {
        InputBox(text, "Your comment")
        Flow {
            PrimaryButton("Save", !busy.on && text.typed.isNotEmpty()) {
                phone.send(busy, Action("review.editDraft", id = review, text = text.typed, draft = box.id)) { if (it) editing = false }
            }
            PlainButton("Cancel", !busy.on) { editing = false }
        }
        Text("Posted under your name when you send the review.", style = Type.small, color = palette.soft)
    } else {
        val soft = palette.soft
        Text(
            buildAnnotatedString {
                withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(box.by) }
                withStyle(SpanStyle(color = soft)) { append(" · not posted yet") }
            },
            style = Type.small,
        )
        Text(box.text, style = Type.body)
        if (box.open) {
            Flow {
                PlainButton("Edit", !busy.on) {
                    text.setTextAndPlaceCursorAtEnd(box.text)
                    editing = true
                }
                PlainButton("Drop", !busy.on) { phone.send(busy, Action("review.dropDraft", id = review, draft = box.id)) }
            }
        }
    }
}

/** The box under a line the owner pressed: a comment for the review, or the same words as a question for the assistant. */
@Composable
private fun ReviewLine(review: String, scope: String, spot: Spot, writing: ReviewPage.Writing, close: () -> Unit) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val text = rememberTextFieldState()
    val focus = remember { FocusRequester() }
    LaunchedEffect(spot) { focus.requestFocus() }
    val empty = text.typed.isEmpty()
    InputBox(text, writing.placeholder, Modifier.focusRequester(focus), label = "Comment on line ${spot.line}")
    Flow {
        PrimaryButton(writing.add, !busy.on && !empty) {
            phone.run(busy, { act(Action("review.comment", id = review, text = text.typed, file = spot.file, line = spot.line, side = spot.side)) }) { if (it) close() }
        }
        if (writing.ask.isNotEmpty()) {
            PlainButton(writing.ask, !busy.on && !empty) {
                val question = ReviewPage.question(spot.file, spot.line, spot.code, text.typed, spot.side)
                phone.run(busy, { send(scope, Action("review.ask", id = review, text = question)) }) { if (it) close() }
            }
        }
        PlainButton("Close", !busy.on, close)
    }
    if (writing.hint.isNotEmpty()) Text(writing.hint, style = Type.small, color = palette.soft)
}

/** The question before a review is sent: what will be posted and where, a note to the author, and whether the comments on the code go with it. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun VerdictSheet(id: String, verdict: ReviewPage.Verdict, close: () -> Unit) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val note = rememberTextFieldState(verdict.note)
    var includes by remember { mutableStateOf(verdict.includes) }
    ModalBottomSheet(sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), onDismissRequest = close, containerColor = palette.paper) {
        Column(Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(start = 20.dp, end = 20.dp, bottom = 28.dp), Arrangement.spacedBy(12.dp)) {
            Text(verdict.title, Modifier.semantics { heading() }, style = Type.heading)
            Text(verdict.line, style = Type.body)
            Text("A note to the author (optional)", style = Type.small, color = palette.soft)
            InputBox(note, "", label = "A note to the author")
            if (verdict.include.isNotEmpty()) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(verdict.include, Modifier.weight(1f), style = Type.body)
                    Switch(includes, { includes = it }, Modifier.semantics { contentDescription = verdict.include }, colors = switchColours())
                }
            }
            Flow(Modifier.padding(top = 4.dp)) {
                PrimaryButton(if (busy.on) "One moment…" else verdict.yes, !busy.on) {
                    val action = Action(
                        "review.submit", id = id, text = note.typed, verdict = verdict.kind,
                        includeDrafts = verdict.include.isNotEmpty() && includes,
                    )
                    phone.run(busy, { act(action, verdict.done) }) { if (it) close() }
                }
                PlainButton("Cancel", !busy.on, close)
            }
        }
    }
}
