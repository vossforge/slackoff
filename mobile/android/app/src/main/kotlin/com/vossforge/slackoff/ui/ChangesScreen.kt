// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of one pull request: what it is, whose turn it is, its checks,
// the code, and what was said under its lines. The words come from
// ChangesPage; this draws them and sends what the owner does.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Asked
import com.vossforge.slackoff.model.ChangesPage
import com.vossforge.slackoff.model.CodeWords
import com.vossforge.slackoff.model.ReviewAsk
import com.vossforge.slackoff.model.ScenarioRow
import com.vossforge.slackoff.model.TestsTab
import com.vossforge.slackoff.model.Confirm
import com.vossforge.slackoff.model.Editor
import com.vossforge.slackoff.model.LineAsk
import com.vossforge.slackoff.model.LineAsked
import com.vossforge.slackoff.model.NoteBox
import com.vossforge.slackoff.model.Offer
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Publish
import com.vossforge.slackoff.model.ThreadBox
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ChangesScreen(first: String, firstThread: String? = null) {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    var id by rememberSaveable { mutableStateOf(first) }
    var thread by rememberSaveable { mutableStateOf(firstThread) }
    var showSettled by rememberSaveable { mutableStateOf(false) }
    val open = remember { mutableStateMapOf<String, Boolean>() }
    var editing by remember { mutableStateOf<Spot?>(null) }
    val page = shown.changes(id, showSettled, thread)
    val scroll = rememberScrollState()
    val scope = rememberCoroutineScope()
    var top by remember { mutableStateOf(0f) }
    val spots = remember { mutableMapOf<String, Float>() }
    var refreshing by remember { mutableStateOf(false) }
    val launch = LocalLaunch.current
    var tests by rememberSaveable { mutableStateOf(launch.changesTab == "tests") }

    LaunchedEffect(id) { phone.store.loadChanges(id) }
    // the questions about a published pull request's lines, task or not, and their answers
    LaunchedEffect(id, page?.onlyLocal) { if (page?.onlyLocal == false) phone.store.followConversation(LineAsk.scope(id)) }

    // a thread named on the way in: its file opens and the page goes to its line
    LaunchedEffect(id, thread, page?.files?.size) {
        val box = page?.threads?.firstOrNull { it.id == thread } ?: return@LaunchedEffect
        open[box.file] = true
        delay(400)
        spots["${box.file}:new:${box.line}"]?.let { y -> scroll.animateScrollTo((scroll.value + y - top - 80).toInt().coerceAtLeast(0)) }
    }

    Column(Modifier.fillMaxSize().background(palette.paper)) {
        TopBar("Changes")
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
                Modifier.fillMaxSize().verticalScroll(scroll).onGloballyPositioned { top = it.positionInRoot().y - scroll.value },
            ) {
                if (page == null) {
                    Text("This pull request is not there any more.", Modifier.padding(16.dp), style = Type.body, color = palette.soft)
                } else {
                    Column(Modifier.padding(start = 16.dp, end = 16.dp, top = 10.dp, bottom = 14.dp), Arrangement.spacedBy(14.dp)) {
                        Head(page) { other ->
                            editing = null
                            thread = null
                            id = other
                        }
                    }
                    if (!page.bare) {
                        Code(page, tests, { tests = it }, open, editing, { editing = it }, { spot, y -> spots[spot.mark] = y }, { showSettled = !showSettled }, { name ->
                            open[name] = true
                            scope.launch {
                                delay(300)
                                spots[Spot.head(name).mark]?.let { y -> scroll.animateScrollTo((scroll.value + y - top - 8).toInt().coerceAtLeast(0)) }
                            }
                        }) {
                            thread = it.id
                            open[it.file] = true
                            scope.launch {
                                delay(300)
                                spots["${it.file}:new:${page.threads.firstOrNull { t -> t.id == it.id }?.line}"]?.let { y ->
                                    scroll.animateScrollTo((scroll.value + y - top - 80).toInt().coerceAtLeast(0))
                                }
                            }
                        }
                    }
                }
            }
        }
        if (page != null && !page.bare && (page.bottomNotes.isNotEmpty() || page.offers.isNotEmpty())) Bottom(page)
    }
}

@Composable
private fun ColumnScope.Head(page: ChangesPage, switch: (String) -> Unit) {
    val ways = LocalWays.current
    val phone = LocalPhone.current
    val uri = LocalUriHandler.current
    val busy = rememberBusy()
    val askFirst = LocalLaunch.current.askReview == "yes"
    var asking by rememberSaveable(page.id) { mutableStateOf(askFirst) }
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        // the ticket it is for, quietly: its key to the task and the tracker, and the task's title
        val ticket = page.ticket
        if (ticket != null) {
            Flow(spacing = 0) {
                KeyLinks(listOf(ticket.key))
                if (ticket.title.isNotEmpty()) Text("· " + ticket.title + "  ", style = Type.small, color = palette.soft)
                if (ticket.also.isNotEmpty()) {
                    Text("also ", style = Type.small, color = palette.soft)
                    KeyLinks(ticket.also)
                }
            }
        } else {
            page.task?.let { lead ->
                Text(lead.label, Modifier.clickable(role = Role.Button) { ways.go(lead.to) }, style = Type.small, color = palette.accent)
            }
        }
        Text(page.title, Modifier.semantics { heading() }, style = Type.heading)
        if (page.badge.isNotEmpty()) Pill(page.badge)
        // only an https address is shown, and it opens outside the app
        page.hostLink?.let { link -> LeadLink(link.label) { uri.openUri(link.url) } }
        Text(page.name, style = Type.small.copy(fontFamily = FontFamily.Monospace), color = palette.soft)
        if (page.baseWarning.isNotEmpty()) Text(page.baseWarning, style = Type.small, color = palette.warn)
        if (page.reviewers.isNotEmpty()) Text(page.reviewers, style = Type.small, color = palette.soft)
        if (page.bots.isNotEmpty()) Text(page.bots, style = Type.small, color = palette.soft)
        // merge, fix, push and close in one row under the title; why it cannot be merged said calmly
        for (n in page.actionNotes) Text(n, style = Type.small, color = palette.soft)
        if (page.actions.isNotEmpty()) Offers(page.actions)
        page.askReview?.let { ask ->
            Flow { PlainButton(ask.button) { asking = true } }
            if (asking) ReviewAskSheet(ask) { asking = false }
        }
    }

    if (page.siblings.isNotEmpty()) {
        Row(Modifier.horizontalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
            for (s in page.siblings) {
                val shape = RoundedCornerShape(10.dp)
                val soft = palette.soft
                Row(
                    Modifier
                        .background(if (s.current) palette.raised else palette.surface, shape)
                        .border(1.dp, palette.line, shape)
                        .clickable(enabled = !s.current, role = Role.Button) { switch(s.id) }
                        .heightIn(min = 48.dp)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    Arrangement.spacedBy(8.dp),
                    Alignment.CenterVertically,
                ) {
                    Text(
                        buildAnnotatedString {
                            withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(s.kind) }
                            withStyle(SpanStyle(color = soft)) { append(" " + s.repo) }
                        },
                        style = Type.small,
                    )
                    if (s.badge.isNotEmpty()) Pill(s.badge)
                }
            }
        }
    }

    page.publish?.let { PublishBox(it) }

    val plaque = page.plaque
    if (plaque != null) {
        Plate {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                Spark()
                Text(plaque.title, style = Type.body.copy(fontWeight = FontWeight.SemiBold))
            }
            Text(plaque.text, style = Type.body)
            if (plaque.answer) Flow(Modifier.padding(top = 4.dp)) { PrimaryButton("Answer") { ways.home() } }
        }
    } else {
        Plate(if (page.wrong) palette.warnSoft else palette.raised) {
            TurnLine(page.turn, page.turnText)
            page.askFix?.let { offer ->
                Flow(Modifier.padding(top = 4.dp)) {
                    PlainButton(if (busy.on) "One moment…" else offer.label, enabled = !busy.on) { phone.send(busy, offer.action, offer.done) }
                }
            }
        }
    }
}

@Composable
private fun Code(
    page: ChangesPage,
    tests: Boolean,
    showTests: (Boolean) -> Unit,
    open: androidx.compose.runtime.snapshots.SnapshotStateMap<String, Boolean>,
    editing: Spot?,
    edit: (Spot?) -> Unit,
    place: (Spot, Float) -> Unit,
    toggleSettled: () -> Unit,
    goFile: (String) -> Unit,
    goThread: (com.vossforge.slackoff.model.ThreadLine) -> Unit,
) {
    val ways = LocalWays.current
    Column(Modifier.padding(horizontal = 16.dp).padding(bottom = 14.dp), Arrangement.spacedBy(10.dp)) {
        page.asked?.let { AskedBox(it) }
        if (page.description.isNotEmpty()) {
            Fold("Description") { Text(marked(page.description, palette.raised), style = Type.body) }
        }
        if (page.commits.isNotEmpty()) {
            val uri = LocalUriHandler.current
            Fold(page.commitsTitle + if (page.commitsNote.isNotEmpty()) " · " + page.commitsNote else "", open = page.commitsNote.isNotEmpty()) {
                for (c in page.commits) {
                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(c.title, style = Type.body)
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            if (c.link.isNotEmpty()) {
                                Text(c.hash, Modifier.clickable(role = Role.Button, onClickLabel = "Open the commit") { runCatching { uri.openUri(c.link) } }, style = Type.small, color = palette.accent)
                            } else {
                                Text(c.hash, style = Type.small, color = palette.soft)
                            }
                            Text(c.note, style = Type.small, color = palette.soft)
                        }
                    }
                }
                if (page.commitsMore.isNotEmpty()) Text(page.commitsMore, style = Type.small, color = palette.soft)
            }
        }
        val report = page.testing?.report
        Fold(
            "Checks" + if (page.checksNote.isNotEmpty()) " · " + page.checksNote else "",
            open = page.checksWrong || report != null,
            wrong = page.checksWrong,
            busy = page.checksRunning,
        ) {
            if (page.checks.isEmpty() && page.checksEmpty.isNotEmpty()) Text(page.checksEmpty, style = Type.body, color = palette.soft)
            for (c in page.checks) {
                val glyph = when {
                    c.failed -> palette.warn
                    c.state == "passed" -> palette.good
                    else -> palette.soft
                }
                val soft = palette.soft
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(
                        buildAnnotatedString {
                            withStyle(SpanStyle(color = glyph)) { append(c.glyph + " ") }
                            append(c.name)
                            withStyle(SpanStyle(color = soft)) { append(" · " + c.state) }
                        },
                        style = Type.body,
                    )
                    if (c.why.isNotEmpty()) Text(c.why, Modifier.padding(start = 18.dp), style = Type.small, color = palette.warn)
                }
            }
            page.testsLine?.let { Text(it, style = Type.body, color = if (page.testsFailed) palette.warn else palette.soft) }
            report?.let { TestReportView(it) }
        }
        val tab = page.tests
        if (tab != null) {
            Segments(TestsTab.TESTS, listOf("changes" to TestsTab.CHANGES, "tests" to TestsTab.TESTS), if (tests) "tests" else "changes") { showTests(it == "tests") }
            if (tests) {
                TestsView(tab)
                Text("", Modifier.padding(bottom = 24.dp))
                return@Column
            }
        }
        if (page.openThreads.isNotEmpty()) CommentsLine(page, goThread)
        when {
            page.noCode != null -> Text(page.noCode!!, style = Type.body, color = palette.soft)
            page.files.isEmpty() -> Text("Loading the changes…", style = Type.body, color = palette.soft)
        }
        page.hint?.let { Text(it, style = Type.small, color = palette.soft) }
        if (page.noCode == null && page.files.isNotEmpty()) {
            if (page.settled.isNotEmpty()) {
                Flow {
                    Text(page.settled, Modifier.align(Alignment.CenterVertically), style = Type.small, color = palette.soft)
                    PlainButton(page.settledButton, onClick = toggleSettled)
                }
            }
            if (!tests) {
                ChangedFiles(
                    page.files, open, goFile,
                    comments = page.commentCounts,
                    onTalk = { file -> page.openThreads.firstOrNull { it.file == file }?.let(goThread) },
                    all = { ways.go(Place.Code(page.id)) },
                )
            }
        }
    }
    if (tests && page.tests != null) return
    if (page.noCode == null && page.files.isNotEmpty()) {
        DiffList(
            files = page.files,
            marked = { name -> page.notes.any { it.file == name } || page.threads.any { it.file == name } },
            open = open,
            editing = editing,
            edit = edit,
            place = { spot, at -> place(spot, at.positionInRoot().y) },
            whole = { ways.go(Place.Code(page.id, it)) },
        ) { spot, here ->
            if (spot.side == "new") {
                for (t in page.threads.filter { it.file == spot.file && it.line == spot.line }) UnderLine { ThreadView(page, t) }
            }
            for (n in page.notes.filter { it.file == spot.file && it.line == spot.line && it.side == spot.side }) UnderLine { NoteView(n) }
            if (!page.onlyLocal) for (a in askedUnder(LineAsk.scope(page.id), spot)) UnderLine { AskedView(a) }
            if (here) UnderLine { LineEditor(page.id, page.editor, spot) { edit(null) } }
        }
    }
    Text("", Modifier.padding(bottom = 24.dp))
}

@Composable
private fun Bottom(page: ChangesPage) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    fun take(offer: Offer, action: Action = offer.action) {
        val go: suspend com.vossforge.slackoff.Store.(String) -> Boolean = { why ->
            val done = act(if (why.isEmpty()) action else action.copy(text = why), offer.done)
            if (done) offer.then?.let { ways.go(it) }
            done
        }
        val confirm = offer.confirm
        if (confirm != null) asking.askWhy(confirm, go) else phone.run(busy, { go("") })
    }
    BottomBar {
        for (n in page.bottomNotes) Text(n, style = Type.small, color = palette.soft)
        if (page.offers.isNotEmpty()) {
            Flow {
                for (offer in page.offers) {
                    val enabled = !busy.on && !(page.approveDisabled && offer.action.type == "pr.approve")
                    if (offer.picks) {
                        PickingButton(offer.label, offer.primary, enabled, offer.action) { take(offer, it) }
                    } else if (offer.primary) {
                        PrimaryButton(offer.label, enabled) { take(offer) }
                    } else {
                        PlainButton(offer.label, enabled) { take(offer) }
                    }
                }
            }
        }
    }
}

/** A row of buttons for the pull request as a whole; one that asks first asks before anything is sent. */
@Composable
internal fun Offers(offers: List<Offer>) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    Flow {
        for (offer in offers) {
            val take = { action: Action ->
                val go: suspend com.vossforge.slackoff.Store.(String) -> Boolean = { why ->
                    val done = act(if (why.isEmpty()) action else action.copy(text = why), offer.done)
                    if (done) offer.then?.let { ways.go(it) }
                    done
                }
                val confirm = offer.confirm
                if (confirm != null) asking.askWhy(confirm, go) else phone.run(busy, { go("") })
            }
            if (offer.picks) {
                // the assistant does it: who does it is joined to the button, in the button's look
                PickingButton(offer.label, offer.primary, !busy.on, offer.action) { take(it) }
            } else if (offer.primary) {
                PrimaryButton(offer.label, !busy.on) { take(offer.action) }
            } else {
                PlainButton(offer.label, !busy.on) { take(offer.action) }
            }
        }
    }
}

/** An approved branch: the command that publishes it, to copy. */
@Composable
fun PublishBox(publish: Publish) {
    val clipboard = LocalClipboardManager.current
    val phone = LocalPhone.current
    Column(
        Modifier.fillMaxWidth().background(palette.raised, RoundedCornerShape(12.dp)).padding(14.dp),
        Arrangement.spacedBy(10.dp),
    ) {
        Text(publish.words, style = Type.body)
        val shape = RoundedCornerShape(8.dp)
        Text(
            publish.command,
            Modifier.fillMaxWidth().background(palette.surface, shape).border(1.dp, palette.line, shape).padding(10.dp),
            style = Type.small.copy(fontFamily = FontFamily.Monospace),
        )
        if (publish.toPush.isNotEmpty()) Text(publish.toPush, style = Type.small, color = palette.soft)
        Flow {
            PlainButton("Copy the command") {
                clipboard.setText(AnnotatedString(publish.command))
                phone.store.say("Copied")
            }
        }
    }
}

/** What a reviewer said under a line, and the ways to answer it. */
@Composable
private fun ThreadView(page: ChangesPage, box: ThreadBox) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    var writing by remember(box.id) { mutableStateOf(false) }
    val text = rememberTextFieldState()
    val soft = palette.soft
    // what was said before, from the start of the conversation, then the last word with its buttons
    for (c in box.earlier) {
        Text(c.person + " · " + c.time, style = Type.small, color = palette.soft)
        Text(c.text, style = Type.body)
    }
    Text(
        buildAnnotatedString {
            withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(box.who) }
            withStyle(SpanStyle(color = soft)) { append(" · " + box.whenSaid) }
        },
        style = Type.small,
    )
    Text(box.text, style = Type.body)

    fun send(action: Action, done: String?, then: () -> Unit = {}) = phone.send(busy, action, done) { if (it) then() }
    fun publish(reply: String) {
        // a reply that speaks of a fix not pushed yet goes out only with that push
        val ask = if (box.pushFix) Confirm("Push the fix and publish this reply?", box.publishLines, quote = reply, yes = "Push and reply")
        else Confirm("Publish this reply?", box.publishLines, quote = reply, yes = "Publish the reply")
        asking.ask(ask) {
            act(Action(if (box.pushFix) "thread.pushReply" else "thread.publish", id = box.id, text = reply), box.publishDone)
        }
    }
    fun work(mode: String, said: String) = send(Action("thread.work", id = box.id, mode = mode), said) {
        if (mode == "discuss") (page.task?.to as? Place.Task)?.let { ways.go(Place.Chat(it.key)) }
    }

    when {
        !box.open -> if (box.closed.isNotEmpty()) Text(box.closed, style = Type.small, color = palette.soft)
        box.draft.isNotEmpty() -> {
            if (box.draftNote.isNotEmpty()) Text(box.draftNote, style = Type.small, color = palette.soft)
            if (writing) {
                LaunchedEffect(Unit) { if (text.text.isEmpty()) text.setTextAndPlaceCursorAtEnd(box.draft) }
                InputBox(text, box.placeholder.ifEmpty { "Your reply" })
            } else {
                Quote(box.draft)
            }
            Flow {
                if (writing) {
                    PrimaryButton(if (box.pushFix) "Push fix and reply" else "Publish my version", enabled = !busy.on && text.typed.isNotEmpty()) { publish(text.typed) }
                    PlainButton("Cancel editing", enabled = !busy.on) { writing = false; text.clearText() }
                } else {
                    PrimaryButton(if (box.pushFix) "Push fix and reply" else "Publish as it is", enabled = !busy.on) { publish(box.draft) }
                    PlainButton("Edit first", enabled = !busy.on) { writing = true }
                }
                PlainButton("Do not reply", enabled = !busy.on) { send(Action("thread.skip", id = box.id), null) }
            }
        }
        writing -> {
            InputBox(text, box.placeholder.ifEmpty { "Your reply" })
            Flow {
                PrimaryButton("Publish my reply", enabled = !busy.on && text.typed.isNotEmpty()) { publish(text.typed) }
                PlainButton("Cancel", enabled = !busy.on) { writing = false; text.clearText() }
            }
        }
        else -> {
            if (box.noDraft.isNotEmpty()) Text(box.noDraft, style = Type.small, color = palette.soft)
            Flow {
                if (box.replyLabel == "Reply") {
                    PrimaryButton(box.replyLabel, enabled = !busy.on) { writing = true }
                } else {
                    PlainButton(box.replyLabel, enabled = !busy.on) { writing = true }
                }
                if (box.canHand) {
                    PlainButton("Discuss", enabled = !busy.on) { work("discuss", "The assistant reads it and answers in the task's chat") }
                    PlainButton("Fix quickly", enabled = !busy.on) { work("quick", "The assistant fixes it, without the second review") }
                    PlainButton("Fix and check", enabled = !busy.on) { work("full", "The assistant fixes it, tests it and has it reviewed") }
                }
                if (box.canSkip) PlainButton("Do not reply", enabled = !busy.on) { send(Action("thread.skip", id = box.id), box.skipDone) }
            }
        }
    }
}

/** What the owner wrote under a line, and the assistant's answers. */
@Composable
private fun NoteView(box: NoteBox) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    var seen by remember(box.id) { mutableStateOf(false) }
    var replying by remember(box.id) { mutableStateOf(false) }
    val text = rememberTextFieldState()
    val soft = palette.soft
    fun send(action: Action, done: String?) = phone.send(busy, action, done)

    if (box.forReviewers.isNotEmpty()) {
        Text(box.forReviewers, style = Type.small, color = palette.soft)
        Text(box.text, style = Type.body)
        return
    }
    if (box.resolved && !seen) {
        Text(
            buildAnnotatedString {
                withStyle(SpanStyle(color = palette.good)) { append("✓ Resolved") }
                if (box.short.isNotEmpty()) withStyle(SpanStyle(color = soft)) { append(" · " + box.short) }
            },
            style = Type.small,
        )
        Flow {
            PlainButton("Show") { seen = true }
            PlainButton("Reopen", enabled = !busy.on) { send(Action("note.reopen", id = box.id), null) }
        }
        return
    }
    for (s in box.said) {
        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                if (!s.mine) Spark(12)
                Text(
                    buildAnnotatedString {
                        withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(s.who) }
                        if (s.whenSaid.isNotEmpty()) withStyle(SpanStyle(color = soft)) { append(" · " + s.whenSaid) }
                    },
                    style = Type.small,
                )
            }
            Text(s.text, style = Type.body)
        }
    }
    if (box.answering) Text("The assistant is answering…", style = Type.small, color = palette.soft)
    when {
        replying -> {
            InputBox(text, "Your answer")
            Flow {
                PrimaryButton("Reply", enabled = !busy.on && text.typed.isNotEmpty()) {
                    phone.send(busy, Action("note.reply", id = box.id, text = text.typed)) {
                        if (it) {
                            replying = false
                            text.clearText()
                        }
                    }
                }
                PlainButton("Cancel", enabled = !busy.on) { replying = false }
            }
        }
        box.resolved -> {
            Text("✓ Resolved", style = Type.small, color = palette.good)
            Flow {
                PlainButton("Reopen", enabled = !busy.on) { send(Action("note.reopen", id = box.id), null) }
                PlainButton("Hide") { seen = false }
            }
        }
        else -> Flow {
            PlainButton("Reply", enabled = !busy.on) { replying = true }
            PlainButton("Resolve", enabled = !busy.on) { send(Action("note.resolve", id = box.id), "Resolved") }
        }
    }
}

/** The questions about one line in a conversation, with their answers, as last read. */
@Composable
internal fun askedUnder(scope: String, spot: Spot): List<LineAsked> {
    val shown = LocalShown.current
    return LineAsk.asks(shown.talks[scope], shown.pending.filter { it.scope == scope }.map { it.text }, spot.file, spot.line, spot.side, shown.now)
}

/** A question the owner asked the assistant about a line, and its answer under it. */
@Composable
internal fun AskedView(a: LineAsked) {
    Text(
        buildAnnotatedString {
            withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(LineAsk.ASKED) }
            if (a.whenAsked.isNotEmpty()) withStyle(SpanStyle(color = palette.soft)) { append(" · " + a.whenAsked) }
        },
        style = Type.small,
    )
    Text(a.question, style = Type.body)
    Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
        Spark(12)
        if (a.answer.isEmpty()) {
            Text(a.status, style = Type.small, color = palette.soft)
        } else {
            Text("The assistant", style = Type.small, fontWeight = FontWeight.SemiBold)
        }
    }
    if (a.answer.isNotEmpty()) MarkdownText(a.answer)
}

/** The box for a new comment on a line: for the assistant, or for people. */
@Composable
private fun LineEditor(pr: String, editor: Editor, spot: Spot, close: () -> Unit) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    val text = rememberTextFieldState()
    val focus = remember { FocusRequester() }
    LaunchedEffect(spot) { focus.requestFocus() }

    fun onLine(type: String) = Action(type, text = text.typed, pr = pr, file = spot.file, line = spot.line, side = spot.side)
    fun send(action: Action, done: String?) = phone.send(busy, action, done) { if (it) close() }
    // with the assistant, task or not: a note under the line on a local branch; once published, a question in the pull request's own
    // conversation, shown under the line it quotes. The assistant only reads.
    fun discuss() {
        if (editor.onlyLocal) return send(onLine("note.add"), null)
        val ask = Action("pr.ask", pr = pr, text = LineAsk.quote(spot.file, spot.line, spot.side, spot.code, text.typed))
        close()
        phone.launch { send(LineAsk.scope(pr), ask) }
    }
    fun comment() {
        if (editor.notYet.isNotEmpty()) return phone.store.say(editor.notYet, wrong = true)
        val action = onLine("line.comment")
        if (editor.there.isEmpty()) return send(action, editor.commentDone)
        val confirm = Confirm(
            "Post this comment?",
            listOf("It will be posted on ${editor.there} under your name, on line ${spot.line} of ${spot.file}."),
            quote = text.typed, yes = "Post my comment",
        )
        asking.ask(confirm) {
            val posted = act(action, editor.commentDone)
            if (posted) close()
            posted
        }
    }

    InputBox(text, editor.placeholder, Modifier.focusRequester(focus))
    val empty = text.typed.isEmpty()
    Flow {
        for ((label, run) in listOf(editor.discuss to ::discuss, editor.comment to ::comment)) {
            if (label.isEmpty()) continue
            if (label == editor.first) {
                PrimaryButton(label, enabled = !busy.on && !empty) { run() }
            } else {
                PlainButton(label, enabled = !busy.on && !empty) { run() }
            }
        }
        PlainButton("Close", enabled = !busy.on, onClick = close)
    }
    if (editor.hint.isNotEmpty()) Text(editor.hint, style = Type.small, color = palette.soft)
}

/** The question before people are asked for a review, under the owner's name. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ReviewAskSheet(ask: ReviewAsk, close: () -> Unit) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    val who = rememberTextFieldState()
    ModalBottomSheet(sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), onDismissRequest = close, containerColor = palette.paper) {
        Column(Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(start = 20.dp, end = 20.dp, bottom = 28.dp), Arrangement.spacedBy(12.dp)) {
            Text(ReviewAsk.TITLE, Modifier.semantics { heading() }, style = Type.heading)
            Text(ask.about, style = Type.body)
            Text(ask.label, style = Type.small, color = palette.soft)
            Field(who, ask.placeholder, ask.label, androidx.compose.ui.text.input.KeyboardType.Text) {}
            if (ask.known.isNotEmpty()) {
                Flow {
                    Text(ReviewAsk.KNOWN, Modifier.align(Alignment.CenterVertically), style = Type.small, color = palette.soft)
                    for ((login, name) in ask.known) PlainButton(name) { who.setTextAndPlaceCursorAtEnd(ask.add(who.text.toString(), login)) }
                }
            }
            Text(ask.note, style = Type.small, color = palette.soft)
            Flow(Modifier.padding(top = 4.dp)) {
                val action = ask.action(who.text.toString())
                PrimaryButton(if (busy.on) "One moment…" else ReviewAsk.YES, !busy.on && action != null) {
                    if (action != null) phone.run(busy, { act(action, ReviewAsk.DONE) }) { if (it) close() }
                }
                PlainButton("Cancel", !busy.on, close)
            }
        }
    }
}

/** The tests of a pull request: on the code host, the assistant's own, and clicked through in the app. */
@Composable
private fun TestsView(tab: TestsTab) {
    Fold(TestsTab.CHECKS, open = true) {
        tab.checksEmpty?.let { Text(it, style = Type.body, color = palette.soft) }
        for (c in tab.checks) {
            val soft = palette.soft
            val glyph = if (c.failed) palette.warn else if (c.state == "passed") palette.good else palette.soft
            Text(
                buildAnnotatedString {
                    withStyle(SpanStyle(color = glyph)) { append(c.glyph + " ") }
                    append(c.name)
                    withStyle(SpanStyle(color = soft)) { append(" · " + c.state) }
                },
                style = Type.body,
            )
            if (c.why.isNotEmpty()) Text(c.why, Modifier.padding(start = 18.dp), style = Type.small, color = palette.warn)
        }
    }
    Fold(TestsTab.OWN, open = true, wrong = tab.ownFailed) {
        tab.own?.let { Text(it, style = Type.body, color = if (tab.ownFailed) palette.warn else palette.ink) }
        for (n in tab.ownNotes) Text("• $n", style = Type.small, color = palette.soft)
        tab.ownEmpty?.let { Text(it, style = Type.body, color = palette.soft) }
    }
    Fold(TestsTab.CLICKED + if (tab.scenarios.isNotEmpty()) " (${tab.scenarios.size})" else "", open = true) {
        tab.scenariosEmpty?.let { Text(it, style = Type.body, color = palette.soft) }
        for (sc in tab.scenarios) ScenarioView(sc)
    }
}

@Composable
private fun ScenarioView(sc: ScenarioRow) {
    val tone = if (sc.failed) palette.warn else if (sc.passed) palette.good else palette.soft
    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(sc.glyph, style = Type.body, color = tone)
        Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
            Text(sc.title, style = Type.body.copy(fontWeight = FontWeight.SemiBold))
            Text(sc.meta.joinToString(" · "), style = Type.small, color = palette.soft)
            sc.error?.let { Text(it, style = Type.small, color = palette.warn) }
            Fold(ScenarioRow.FOLD) {
                sc.steps.forEachIndexed { i, step -> Text("${i + 1}. $step", style = Type.body) }
                Text(ScenarioRow.EXPECTED, style = Type.small, color = palette.soft)
                for (e in sc.expected) Text("• $e", style = Type.body)
                if (sc.lastSteps.isNotEmpty()) {
                    Text(ScenarioRow.LAST, style = Type.small, color = palette.soft)
                    for (st in sc.lastSteps) {
                        val mark = if (st.ok) palette.good else palette.warn
                        Text(
                            buildAnnotatedString {
                                withStyle(SpanStyle(color = mark)) { append(if (st.ok) "✓ " else "✕ ") }
                                append(st.text)
                            },
                            style = Type.body,
                        )
                    }
                }
            }
        }
    }
}

/**
 * Above the code: how many comments wait for the owner's reply, and each named with who wrote it, in the order of the code.
 * "see" and "next ›" go to those under a line shown here; one on no line shown here keeps its file and the way to it on the code host.
 */
@Composable
private fun CommentsLine(page: ChangesPage, goThread: (com.vossforge.slackoff.model.ThreadLine) -> Unit) {
    val uri = LocalUriHandler.current
    val placed = page.openThreads.filter { it.placed }
    var last by rememberSaveable(page.id) { mutableStateOf<String?>(null) }
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Text(page.commentsLine, Modifier.weight(1f, fill = false), style = Type.small, color = palette.soft)
            if (placed.isNotEmpty()) {
                PlainButton("next ›") {
                    val t = placed[(placed.indexOfFirst { it.id == last } + 1) % placed.size]
                    last = t.id
                    goThread(t)
                }
            }
        }
        for (t in placed + page.openThreads.filter { !it.placed }) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text((if (t.placed || t.file.isEmpty()) "" else t.file + " · ") + t.text, Modifier.weight(1f, fill = false), style = Type.small, maxLines = 2, overflow = TextOverflow.Ellipsis)
                if (t.placed) {
                    PlainButton("see") { last = t.id; goThread(t) }
                } else {
                    t.link?.let { link -> LeadLink(link.label, small = true) { runCatching { uri.openUri(link.url) } } }
                }
            }
        }
    }
}

/** What a reviewer asked: who and when, their words, and each open conversation with its code; all plain text. */
@Composable
private fun AskedBox(a: Asked) {
    val uri = LocalUriHandler.current
    Fold("What was asked" + if (a.threads.isEmpty()) "" else " · " + a.threads.size, open = true) {
        Text(a.person + " · " + a.time, style = Type.small, color = palette.soft)
        a.link?.let { link -> LeadLink(link.label) { runCatching { uri.openUri(link.url) } } }
        if (a.summary.isNotEmpty()) Text(a.summary, style = Type.body)
        for (t in a.threads) {
            Column(Modifier.padding(top = 8.dp), Arrangement.spacedBy(4.dp)) {
                if (t.place.isNotEmpty()) Text(t.place, style = Type.small.copy(fontFamily = FontFamily.Monospace), color = palette.soft)
                if (t.code.isNotEmpty()) {
                    Text(
                        t.code.lines().joinToString("\n") { CodeWords.untab(it) },
                        Modifier.fillMaxWidth().background(palette.raised, RoundedCornerShape(6.dp)).horizontalScroll(rememberScrollState()).padding(horizontal = 10.dp, vertical = 6.dp),
                        style = Type.small.copy(fontFamily = FontFamily.Monospace), color = palette.soft, softWrap = false,
                    )
                }
                for (c in t.comments) {
                    Text(c.person + " · " + c.time, style = Type.small, color = palette.soft)
                    Text(c.text, style = Type.body)
                }
                t.link?.let { link -> LeadLink(link.label) { runCatching { uri.openUri(link.url) } } }
            }
        }
    }
}
