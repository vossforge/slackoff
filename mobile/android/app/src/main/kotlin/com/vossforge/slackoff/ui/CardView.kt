// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One card of Home: a mark for where it comes from, what it is in words,
// then the thing itself.

package com.vossforge.slackoff.ui

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.foundation.layout.widthIn
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Names
import com.vossforge.slackoff.model.CardPiece
import com.vossforge.slackoff.model.ChatRead
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.model.Deed
import com.vossforge.slackoff.model.KeyLink
import com.vossforge.slackoff.model.TaskPullList
import com.vossforge.slackoff.model.TicketHead
import com.vossforge.slackoff.model.Talk
import com.vossforge.slackoff.model.CardSource
import com.vossforge.slackoff.model.HomeCard
import kotlinx.coroutines.launch

@Composable
fun CardView(card: HomeCard, modifier: Modifier = Modifier) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val clipboard = LocalClipboardManager.current
    val uri = androidx.compose.ui.platform.LocalUriHandler.current
    val busy = rememberBusy()
    val asking = rememberAsking()
    var answering by remember(card.id) { mutableStateOf(false) }
    val shape = RoundedCornerShape(14.dp)
    Row(
        modifier
            .fillMaxWidth()
            .clip(shape)
            .background(palette.surface)
            .border(1.dp, palette.line, shape)
            .padding(horizontal = 14.dp, vertical = 12.dp),
        Arrangement.spacedBy(10.dp),
    ) {
        SourceMark(card.source)
        Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
            Text(card.what, style = Type.what, color = if (card.wrong) palette.warn else palette.ink)
            if (card.facts.isNotEmpty() || card.out.isNotEmpty()) {
                Facts(card.facts, card.out)
            }
            for (piece in card.pieces) Piece(piece)
            // the message's original, opened outside the app: under a colleague's words, before the ways to answer
            val original = @Composable { if (card.link.startsWith("https://")) LeadLink(card.linkLabel) { runCatching { uri.openUri(card.link) } } }
            if (card.talk != null) original()
            if (card.buttons.isNotEmpty()) {
                Flow(Modifier.padding(top = 6.dp)) {
                    for (button in card.buttons) {
                        val press = {
                            when (val does = button.does) {
                                is Deed.Send -> {
                                    val confirm = button.confirm
                                    // it leaves the phone for good: asked once more
                                    if (confirm != null) asking.ask(confirm) { act(does.action, button.done) } else phone.send(busy, does.action, button.done)
                                }
                                is Deed.OwnAnswer -> answering = !answering
                                is Deed.Copy -> {
                                    clipboard.setText(AnnotatedString(does.text))
                                    phone.store.say("Copied")
                                }
                            }
                        }
                        val send = button.does as? Deed.Send
                        if (button.picks && send != null) {
                            // the assistant does it: who does it is joined to the button, in the button's look
                            PickingButton(button.label, button.primary, !busy.on, send.action) { action ->
                                val confirm = button.confirm
                                if (confirm != null) asking.ask(confirm) { act(action, button.done) } else phone.send(busy, action, button.done)
                            }
                        } else if (button.primary) {
                            PrimaryButton(button.label, enabled = !busy.on, onClick = press)
                        } else {
                            PlainButton(button.label, enabled = !busy.on, onClick = press)
                        }
                    }
                }
            }
            val question = card.buttons.firstNotNullOfOrNull { (it.does as? Deed.OwnAnswer)?.question }
            if (answering && question != null) OwnAnswer(question, busy)
            card.talk?.let { TalkView(it) }
            card.leads?.let { lead -> LeadLink(lead.label) { ways.go(lead.to) } }
            card.also?.let { lead -> LeadLink(lead.label) { ways.go(lead.to) } }
            if (card.talk == null) original()
        }
    }
}

/** The pull request someone asks the owner to look at, opened on the code host, and the ticket it is for: one short line. */
@Composable
private fun LookLine(look: com.vossforge.slackoff.model.Look) {
    val uri = androidx.compose.ui.platform.LocalUriHandler.current
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        if (look.link.isNotEmpty()) LeadLink(look.name, underline = true, small = true) { runCatching { uri.openUri(look.link) } }
        if (look.ticket.isNotEmpty()) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (look.ticketLink.isNotEmpty()) LeadLink(look.ticket, underline = true, small = true) { runCatching { uri.openUri(look.ticketLink) } }
                else Text(look.ticket, style = Type.small, color = palette.soft)
                if (look.mine) Text(", yours", style = Type.small, color = palette.soft)
            }
        }
    }
}

/** The box for an answer in the owner's own words, and the way to be asked later. */
@Composable
private fun OwnAnswer(question: String, busy: Busy) {
    val phone = LocalPhone.current
    val answer = rememberTextFieldState()
    Column(Modifier.padding(top = 4.dp), Arrangement.spacedBy(8.dp)) {
        InputBox(answer, "Your answer")
        Flow {
            PrimaryButton("Send", enabled = !busy.on && answer.typed.isNotEmpty()) { phone.send(busy, Action("question.answer", id = question, answer = answer.typed)) }
            PlainButton("Ask me tomorrow", enabled = !busy.on) { phone.send(busy, Action("question.snooze", id = question, days = 1)) }
        }
    }
}

private enum class Open { Nothing, Reply, Task, Reactions }

/** Under a colleague's message: reply in one's own words or with the assistant's help, react, make a task of it, or put the card away. */
@Composable
private fun TalkView(talk: Talk) {
    val phone = LocalPhone.current
    val ways = LocalWays.current
    val busy = rememberBusy()
    val reactBusy = rememberBusy()
    var sending by remember(talk.id) { mutableStateOf<String?>(null) }
    var open by remember(talk.id) { mutableStateOf(Open.Nothing) }
    val text = rememberTextFieldState()
    // the assistant was asked for a reply: what it writes goes into the box when it arrives
    var wanted by remember(talk.id) { mutableStateOf(false) }
    val close = {
        open = Open.Nothing
        text.clearText()
        wanted = false
    }
    LaunchedEffect(talk.draft, talk.drafting) {
        if (wanted && talk.draft.isNotEmpty() && !talk.drafting) {
            text.setTextAndPlaceCursorAtEnd(talk.draft)
            wanted = false
        }
    }
    val send = { action: Action, done: String, undo: Action? -> phone.send(busy, action, done, undo) { if (it) close() } }
    val helper = @Composable {
        PlainButton(if (talk.drafting) "Writing…" else "✦ Draft it", enabled = !busy.on && !talk.drafting) {
            wanted = true
            open = Open.Reply
            phone.launch { act(talk.askingDraft(text.typed)) }
        }
    }
    Column(Modifier.padding(top = 6.dp), Arrangement.spacedBy(8.dp)) {
        talk.look?.let { LookLine(it) }
        when (open) {
            Open.Reply -> {
                InputBox(text, talk.placeholder)
                Flow {
                    PrimaryButton("Send", enabled = !busy.on && text.typed.isNotEmpty()) { send(talk.replying(text.typed), talk.sent, null) }
                    helper()
                    PlainButton("Cancel", onClick = close)
                }
                Text(talk.note, style = Type.small, color = palette.soft)
            }
            Open.Task -> {
                InputBox(text, "Title of the new task")
                Flow {
                    PrimaryButton("Create the task", enabled = !busy.on && text.typed.isNotEmpty()) { send(talk.making(text.typed), talk.taskDone, null) }
                    PlainButton("Cancel", onClick = close)
                }
                Text(talk.taskNote, style = Type.small, color = palette.soft)
            }
            Open.Reactions -> Flow {
                // a reaction goes through the assistant and takes seconds: the panel closes, the button waits dimmed
                val choose = { pressed: String ->
                    open = Open.Nothing
                    sending = if (pressed == talk.reaction) "" else pressed
                    phone.run(reactBusy, { act(talk.choosing(pressed)) }) { sending = null }
                }
                for (reaction in Talk.reactions) {
                    PlainButton(reaction, enabled = !reactBusy.on) { choose(reaction) }
                }
                if (talk.reaction.isNotEmpty() && talk.canUnreact) PlainButton("Remove", enabled = !reactBusy.on) { choose(talk.reaction) }
                PlainButton("Cancel", onClick = close)
            }
            Open.Nothing -> Flow {
                talk.task?.let { title ->
                    PrimaryButton("Create a task") {
                        text.setTextAndPlaceCursorAtEnd(title)
                        open = Open.Task
                    }
                }
                // a button the agent's connector cannot do is not shown
                if (talk.canReply) {
                    PlainButton(talk.reply) {
                        text.clearText()
                        open = Open.Reply
                    }
                    helper()
                }
                if (talk.canReact) PlainButton(talk.face(sending), enabled = sending == null) { open = Open.Reactions }
                talk.pull?.let { pull -> PlainButton("Open the pull request") { ways.go(pull) } }
                PlainButton("Hide", enabled = !busy.on) { send(talk.hiding, talk.hidden, talk.unhiding) }
            }
        }
    }
}

@Composable
private fun Piece(piece: CardPiece) {
    when (piece) {
        is CardPiece.Title -> Text(piece.text, Modifier.padding(top = 2.dp), style = Type.title)
        is CardPiece.Text -> Text(piece.text, style = Type.body)
        is CardPiece.Muted -> Text(piece.text, style = Type.body, color = palette.soft)
        is CardPiece.Warning -> Text(piece.text, style = Type.body, color = palette.warn)
        is CardPiece.Quote -> {
            val bar = palette.lineStrong
            Text(
                piece.text,
                Modifier
                    .padding(vertical = 2.dp)
                    .drawBehind { drawRect(bar, size = Size(2.dp.toPx(), size.height)) }
                    .padding(start = 12.dp, top = 2.dp, bottom = 2.dp),
                style = Type.body,
            )
        }
        is CardPiece.Said -> {
            val ink = palette.ink
            Text(
                buildAnnotatedString {
                    withStyle(SpanStyle(fontWeight = FontWeight.SemiBold, color = ink)) { append(piece.who) }
                    append(": " + piece.text)
                },
                style = Type.body, color = palette.soft, maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
        }
        is CardPiece.More -> More(piece)
        is CardPiece.Conversation -> Conversation(piece.id)
    }
}

/** A line that opens to say more. */
@Composable
private fun More(piece: CardPiece.More) {
    Fold(piece.summary) { Text(piece.detail, style = Type.body, color = palette.soft) }
}

/**
 * The conversation around a chat message, read from the chat when it is opened: the messages as plain text,
 * the owner's own marked, the message itself standing out. A quiet line while it is read, one if it fails.
 */
@Composable
private fun Conversation(id: String) {
    Fold(ChatRead.TITLE) {
        val phone = LocalPhone.current
        val shown = LocalShown.current
        val scope = rememberCoroutineScope()
        LaunchedEffect(id) { phone.store.loadChat(id) }
        when (val read = shown.around(id)) {
            ChatRead.Reading -> Text(ChatRead.READING, style = Type.small, color = palette.soft)
            ChatRead.Failed -> Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(ChatRead.FAILED, style = Type.small, color = palette.soft)
                PlainButton(ChatRead.AGAIN) { scope.launch { phone.store.loadChat(id, fresh = true) } }
            }
            is ChatRead.Read -> Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                for (m in read.context.messages) {
                    val bar = if (m.isThis) palette.clay else if (m.mine) palette.lineStrong else Color.Transparent
                    Column(
                        Modifier
                            .drawBehind { drawRect(bar, size = Size(2.dp.toPx(), size.height)) }
                            .padding(start = 10.dp),
                    ) {
                        Text((if (m.mine) "You" else m.who) + " · " + Words.ago(m.time, shown.now), style = Type.small, color = palette.soft)
                        Text(m.text, style = Type.body, color = palette.ink)
                    }
                }
            }
        }
    }
}

/** A small mark saying where a card came from. */
@Composable
private fun SourceMark(source: CardSource) {
    val own = source is CardSource.Assistant
    val colour = if (own) palette.accent else palette.ink
    Box(
        Modifier
            .size(24.dp)
            .background(if (own) palette.accentSoft else palette.raised, RoundedCornerShape(7.dp))
            .semantics { contentDescription = source.label },
        contentAlignment = Alignment.Center,
    ) {
        Canvas(Modifier.size(14.dp)) {
            when (source) {
                is CardSource.Assistant -> spark(colour)
                is CardSource.CodeHost -> branch(colour)
                is CardSource.Chat -> bubble(colour)
            }
        }
    }
}

/** A branch that leaves a line and comes back to it: the code host. */
private fun DrawScope.branch(colour: Color) {
    val (w, h) = size
    val dot = w * 0.11f
    drawLine(colour, Offset(w * 0.27f, h * 0.27f), Offset(w * 0.27f, h * 0.73f), 1.4.dp.toPx(), StrokeCap.Round)
    val side = Path().apply {
        moveTo(w * 0.73f, h * 0.36f)
        quadraticTo(w * 0.73f, h * 0.6f, w * 0.27f, h * 0.6f)
    }
    drawPath(side, colour, style = stroke(1.4f))
    for (at in listOf(Offset(w * 0.27f, h * 0.16f), Offset(w * 0.27f, h * 0.84f), Offset(w * 0.73f, h * 0.25f))) drawCircle(colour, dot, at, style = stroke(1.4f))
}

/** A speech bubble: the chat. */
private fun DrawScope.bubble(colour: Color) {
    val (w, h) = size
    drawRoundRect(colour, Offset(w * 0.07f, h * 0.12f), Size(w * 0.86f, h * 0.6f), CornerRadius(w * 0.18f), style = stroke(1.4f))
    val tail = Path().apply {
        moveTo(w * 0.3f, h * 0.72f)
        lineTo(w * 0.3f, h * 0.92f)
        lineTo(w * 0.52f, h * 0.72f)
    }
    drawPath(tail, colour, style = stroke(1.4f))
}

/** A small "↗" to a pull request on its code host, among the facts; nothing without an address. */
@Composable
fun OutMark(link: String, label: String = "Open on the code host") {
    if (link.isEmpty()) return
    val uri = androidx.compose.ui.platform.LocalUriHandler.current
    // the "↗" alone, as on the web: no second arrow after it
    Text(
        "↗",
        Modifier
            .semantics { contentDescription = label }
            .clickable(role = Role.Button) { runCatching { uri.openUri(link) } }
            .heightIn(min = 48.dp)
            .padding(start = 6.dp, end = 4.dp, top = 12.dp, bottom = 12.dp),
        style = Type.small.copy(fontWeight = FontWeight.SemiBold),
        color = palette.accent,
    )
}

/**
 * Facts about a pull request in a row, "·" between them. When they do not fit they go on to the next line whole,
 * and a line never starts or ends with a "·". [out]'s "↗" stays right after the pull request's name; [lead] (its
 * tracker keys) comes first, as one more fact.
 */
@Composable
fun Facts(facts: List<String>, out: String = "", modifier: Modifier = Modifier, lead: (@Composable () -> Unit)? = null) {
    val at = Names.nameAt(facts)
    val items = buildList<@Composable () -> Unit> {
        if (lead != null) add { Row(verticalAlignment = Alignment.CenterVertically) { lead() } }
        facts.forEachIndexed { i, f ->
            add {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(f, style = Type.small, color = palette.soft)
                    if (i == at) OutMark(out)
                }
            }
        }
        if (facts.isEmpty() && out.isNotEmpty()) add { OutMark(out) }
    }
    if (items.isEmpty()) return
    val dot = palette.lineStrong
    androidx.compose.ui.layout.Layout(
        content = {
            for (item in items) item()
            repeat(items.size - 1) { Text("·", Modifier.padding(horizontal = 6.dp), style = Type.small, color = dot) }
        },
        modifier = modifier,
    ) { measurables, constraints ->
        val n = items.size
        val loose = constraints.copy(minWidth = 0, minHeight = 0)
        val placed = measurables.take(n).map { it.measure(loose) }
        val dots = measurables.drop(n).map { it.measure(loose) }
        val max = if (constraints.hasBoundedWidth) constraints.maxWidth else Int.MAX_VALUE
        // lines of item indices; a dot goes before an item only when it shares the line with the one before
        val lines = mutableListOf(mutableListOf(0))
        var x = placed[0].width
        for (i in 1 until n) {
            val w = dots[i - 1].width + placed[i].width
            if (x + w <= max) {
                lines.last() += i
                x += w
            } else {
                lines += mutableListOf(i)
                x = placed[i].width
            }
        }
        val heights = lines.map { line -> line.maxOf { i -> maxOf(placed[i].height, if (i > 0) dots[i - 1].height else 0) } }
        val width = lines.maxOf { line -> line.sumOf { i -> placed[i].width + if (i != line.first()) dots[i - 1].width else 0 } }
        layout(width.coerceAtMost(max), heights.sum()) {
            var y = 0
            lines.forEachIndexed { l, line ->
                var lx = 0
                for (i in line) {
                    if (i != line.first()) {
                        val d = dots[i - 1]
                        d.placeRelative(lx, y + (heights[l] - d.height) / 2)
                        lx += d.width
                    }
                    placed[i].placeRelative(lx, y + (heights[l] - placed[i].height) / 2)
                    lx += placed[i].width
                }
                y += heights[l]
            }
        }
    }
}

/** Tracker keys: a tap on one opens it in the tracker when it has an address there; otherwise it leads to its task in the app. */
@Composable
fun KeyLinks(keys: List<KeyLink>, gap: Boolean = true) {
    val ways = LocalWays.current
    val uri = androidx.compose.ui.platform.LocalUriHandler.current
    for (k in keys) {
        val to = k.to
        when {
            k.tracker.isNotEmpty() -> LeadLink(k.key, underline = true, small = true) { runCatching { uri.openUri(k.tracker) } }
            to != null -> LeadLink(k.key, underline = true, small = true) { ways.go(to) }
            else -> Text(k.key, style = Type.small, color = palette.soft)
        }
        if (gap || k != keys.last()) Text("  ", style = Type.small)
    }
}

/** One ticket's head over its pull requests: the key (to the tracker), the task's title (to the task), and how many. */
@Composable
fun TicketHeadView(head: TicketHead) {
    val ways = LocalWays.current
    Row(Modifier.padding(horizontal = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        KeyLinks(listOf(head.key))
        val to = head.key.to
        if (head.title.isNotEmpty()) {
            val title = Modifier.weight(1f, fill = false)
            Text(head.title + "  ", if (to == null) title else title.clickable(role = Role.Button) { ways.go(to) }, style = Type.title)
        }
        Text(head.count, style = Type.small, color = palette.soft)
    }
}

/**
 * A list of things about pull requests, those of one ticket together as one card under the ticket's head
 * (the model puts them next to each other); the rest as they are.
 */
@Composable
fun <T> ByTicket(items: List<T>, ticketOf: (T) -> TicketHead?, item: @Composable (T) -> Unit) {
    var i = 0
    while (i < items.size) {
        val head = ticketOf(items[i])
        if (head == null) {
            item(items[i])
            i++
            continue
        }
        var j = i
        while (j < items.size && ticketOf(items[j])?.key?.key == head.key.key) j++
        val run = items.subList(i, j)
        val shape = RoundedCornerShape(10.dp)
        Column(Modifier.fillMaxWidth().border(1.dp, palette.line, shape).padding(8.dp), Arrangement.spacedBy(8.dp)) {
            TicketHeadView(head)
            for (t in run) item(t)
        }
        i = j
    }
}

/** A task's pull requests, one short line each; on a [board] card small, and only what waits on the owner. */
@Composable
fun TaskPullsView(list: TaskPullList, board: Boolean = false) {
    val ways = LocalWays.current
    val uri = androidx.compose.ui.platform.LocalUriHandler.current
    val style = if (board) Type.small else Type.body
    Column(Modifier.padding(vertical = if (board) 2.dp else 4.dp)) {
        if (list.count.isNotEmpty()) Text(list.count, style = Type.small, color = palette.soft)
        for (r in list.rows) {
            // one line: the name, its state, then the title, which is cut short first
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                val go: (() -> Unit)? = if (board) null else r.to?.let { to -> { ways.go(to) } } ?: r.out.takeIf { it.isNotEmpty() }?.let { { runCatching { uri.openUri(it) } } }
                Row(
                    (if (go == null) Modifier else Modifier.clickable(role = Role.Button, onClick = go).heightIn(min = 48.dp)).widthIn(max = 180.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    if (r.repo.isNotEmpty()) Text(r.repo, Modifier.weight(1f, fill = false), style = style, color = palette.soft, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (r.name.isNotEmpty()) {
                        Text(r.name, style = style, maxLines = 1, softWrap = false, textDecoration = if (go == null) null else TextDecoration.Underline)
                    }
                }
                if (r.to != null && !board) OutMark(r.out)
                Text(
                    r.state, if (board) Modifier.weight(1f) else Modifier, style = style, maxLines = 1, overflow = TextOverflow.Ellipsis,
                    color = if (r.wrong) palette.warn else palette.soft,
                )
                for (e in r.extra) Text(e, style = style, color = palette.soft, maxLines = 1, softWrap = false)
                if (r.about.isNotEmpty()) Text(r.about, Modifier.weight(1f), style = style, color = palette.soft, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            r.merge?.let { Offers(listOf(it)) }
        }
        if (list.off.isNotEmpty()) Text(list.off, style = Type.small, color = palette.soft)
    }
}
