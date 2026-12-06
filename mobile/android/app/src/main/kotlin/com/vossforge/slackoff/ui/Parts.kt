// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Small pieces several pages share: a row of buttons that wraps, a box to
// write in, a state in a pill, a line that opens, a page that lies on top of
// another one, and the question asked before something leaves the phone for
// good.

package com.vossforge.slackoff.ui

import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.FlowRowScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.input.TextFieldDecorator
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.vossforge.slackoff.Phone
import com.vossforge.slackoff.Shown
import com.vossforge.slackoff.Store
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Confirm
import com.vossforge.slackoff.model.Why
import com.vossforge.slackoff.model.reason
import com.vossforge.slackoff.model.MarkdownBlock
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Testing
import com.vossforge.slackoff.model.Turn

/** The app, for every page under it. */
val LocalPhone = staticCompositionLocalOf<Phone> { error("No phone") }

/** What the pages show, as the store has it now. */
val LocalShown = compositionLocalOf { Shown(now = java.time.Instant.now()) }

/** The ways a page can send the owner on: to another page on top of it, back, or to Home. */
class Ways(
    val go: (Place) -> Unit = {},
    val back: () -> Unit = {},
    val home: () -> Unit = {},
    val system: (String) -> Unit = {},
    val team: () -> Unit = {},
    /** Another tab, from its start, with a page opened on it when one is given. */
    val tab: (String, Place?) -> Unit = { _, p -> p?.let(go) },
) {
    /** Where a step is mended: its page, or a part of the System page. */
    fun fix(fix: com.vossforge.slackoff.model.Fix) = fix.to?.let(go) ?: system(fix.part)
}

val LocalWays = staticCompositionLocalOf { Ways() }

/** Whether something a page sent is still on its way: its buttons wait meanwhile. */
@Stable
class Busy {
    var on by mutableStateOf(false)
}

@Composable
fun rememberBusy() = remember { Busy() }

/**
 * Does [work] unless something is on its way already, then [then] with whether it worked.
 * It runs in the app, not in the page: it ends even when the page is left.
 */
fun Phone.run(busy: Busy, work: suspend Store.() -> Boolean, then: (Boolean) -> Unit = {}) {
    if (busy.on) return
    busy.on = true
    launch {
        val done = try {
            work()
        } finally {
            busy.on = false
        }
        then(done)
    }
}

/** Sends [action] to the server, saying [done] when it was taken. */
fun Phone.send(busy: Busy, action: Action, done: String? = null, undo: Action? = null, then: (Boolean) -> Unit = {}) =
    run(busy, { act(action, done, undo) }, then)

/** What was typed, without the empty space around it. */
val TextFieldState.typed: String get() = text.toString().trim()

/** Lays its children out in rows, starting a new row when one is full. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun Flow(modifier: Modifier = Modifier, spacing: Int = 8, content: @Composable FlowRowScope.() -> Unit) {
    FlowRow(modifier, Arrangement.spacedBy(spacing.dp), Arrangement.spacedBy(spacing.dp), itemVerticalAlignment = Alignment.CenterVertically, content = content)
}

/** A box for the owner's own words, growing with them. */
@Composable
fun InputBox(state: TextFieldState, placeholder: String, modifier: Modifier = Modifier, label: String = placeholder) {
    val shape = RoundedCornerShape(10.dp)
    val surface = palette.surface
    val soft = palette.soft
    val typing = remember { androidx.compose.foundation.interaction.MutableInteractionSource() }
    val frame = typingFrame(typing, shape)
    BasicTextField(
        state,
        modifier.fillMaxWidth().semantics { contentDescription = label },
        textStyle = Type.body.copy(fontSize = 17.sp, color = palette.ink),
        lineLimits = TextFieldLineLimits.MultiLine(2, 8),
        cursorBrush = SolidColor(palette.accent),
        interactionSource = typing,
        decorator = TextFieldDecorator { typed ->
            Box(
                frame
                    .background(surface)
                    .padding(horizontal = 12.dp, vertical = 11.dp),
            ) {
                if (state.text.isEmpty()) Text(placeholder, style = Type.body.copy(fontSize = 17.sp), color = soft)
                typed()
            }
        },
    )
}

/** A state in one or two words, outlined: "Open", "Approved", "Local". */
@Composable
fun Pill(text: String) {
    val colour = if (text == "Open" || text == "Approved") palette.good else palette.soft
    val dashed = text == "Local"
    Text(
        text,
        Modifier
            .drawBehind {
                val r = size.height / 2
                drawRoundRect(
                    colour, cornerRadius = androidx.compose.ui.geometry.CornerRadius(r),
                    style = Stroke(1.dp.toPx(), pathEffect = if (dashed) PathEffect.dashPathEffect(floatArrayOf(3.dp.toPx(), 2.dp.toPx())) else null),
                )
            }
            .padding(horizontal = 8.dp, vertical = 2.dp),
        style = Type.small.copy(fontSize = 12.sp, fontWeight = FontWeight.SemiBold), color = colour,
    )
}

/** Somebody's words, set apart by a line on the left. */
@Composable
fun Quote(text: String, modifier: Modifier = Modifier) {
    val bar = palette.lineStrong
    Text(
        text,
        modifier
            .fillMaxWidth()
            .drawBehind { drawRect(bar, size = Size(2.dp.toPx(), size.height)) }
            .padding(start = 12.dp, top = 2.dp, bottom = 2.dp),
        style = Type.body,
    )
}

/**
 * A question that waits for the owner's yes, with what happens on it: [run] says whether it worked.
 * It is given the reason the owner gave when the question asks why ([Confirm.why]), and an empty one otherwise.
 */
class Asked(val confirm: Confirm, val run: suspend Store.(why: String) -> Boolean)

/** Holds the question a page has asked, and shows it while it is asked. */
@Stable
class Asking {
    var asked by mutableStateOf<Asked?>(null)

    fun ask(confirm: Confirm, run: suspend Store.() -> Boolean) {
        asked = Asked(confirm) { run() }
    }

    /** Asks a question that wants a reason before its yes; [run] is given it. */
    fun askWhy(confirm: Confirm, run: suspend Store.(why: String) -> Boolean) {
        asked = Asked(confirm, run)
    }
}

@Composable
fun rememberAsking(): Asking {
    val asking = remember { Asking() }
    asking.asked?.let { ConfirmSheet(it) { asking.asked = null } }
    return asking
}

/** The question, on a sheet from the bottom: what will happen, in whose name, and the two ways out. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ConfirmSheet(asked: Asked, close: () -> Unit) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    ModalBottomSheet(sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), onDismissRequest = close, containerColor = palette.paper) {
        Column(Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(start = 20.dp, end = 20.dp, bottom = 28.dp), Arrangement.spacedBy(12.dp)) {
            Text(asked.confirm.title, Modifier.semantics { heading() }, style = Type.heading)
            for (line in asked.confirm.lines) Text(line, style = Type.body)
            if (asked.confirm.quote.isNotEmpty()) Quote(asked.confirm.quote)
            if (asked.confirm.warning.isNotEmpty()) Text(asked.confirm.warning, style = Type.body, color = palette.warn)
            val why = asked.confirm.why
            var pick by remember { mutableStateOf("") }
            val other = rememberTextFieldState()
            val words = rememberTextFieldState()
            val reason = why?.reason(pick, other.text.toString(), words.text.toString()).orEmpty()
            if (why != null) WhyAsked(why, pick, { pick = if (pick == it) "" else it }, other, words)
            Flow(Modifier.padding(top = 4.dp)) {
                PrimaryButton(if (busy.on) "One moment…" else asked.confirm.yes, enabled = !busy.on && (why == null || reason.isNotEmpty())) {
                    phone.run(busy, { asked.run(this, reason) }) { if (it) close() }
                }
                PlainButton("Cancel", enabled = !busy.on, onClick = close)
            }
        }
    }
}

/** The reason a question asks for: quick picks, the other pull request when it was replaced, a few words, and where the reason goes. */
@Composable
private fun WhyAsked(why: Why, pick: String, choose: (String) -> Unit, other: TextFieldState, words: TextFieldState) {
    Text(why.question, Modifier.semantics { heading() }, style = Type.body.copy(fontWeight = FontWeight.SemiBold))
    Flow(Modifier.semantics { contentDescription = "Quick reasons" }, spacing = 6) {
        for (p in why.picks) {
            val on = pick == p
            Box(
                Modifier
                    .clip(RoundedCornerShape(999.dp))
                    .background(if (on) palette.accentSoft else palette.raised)
                    .border(1.dp, if (on) palette.accent else palette.line, RoundedCornerShape(999.dp))
                    .clickable(role = Role.Checkbox) { choose(p) }
                    .semantics { stateDescription = if (on) "selected" else "" }
                    .heightIn(min = 40.dp)
                    .padding(horizontal = 12.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(p, style = Type.small.copy(fontSize = 14.sp, fontWeight = if (on) FontWeight.SemiBold else FontWeight.Normal), color = if (on) palette.accent else palette.ink)
            }
        }
    }
    if (pick == why.replaced) Field(other, why.otherHint, "The other pull request", KeyboardType.Uri) {}
    InputBox(words, why.wordsHint, label = why.question)
    Text(why.note, style = Type.small, color = palette.soft)
}

/** A row of a list that leads somewhere: a quiet card. */
@Composable
fun RowCard(onClick: (() -> Unit)? = null, content: @Composable ColumnScope.() -> Unit) {
    val shape = RoundedCornerShape(12.dp)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(palette.surface)
            .border(1.dp, palette.line, shape)
            .then(if (onClick != null) Modifier.clickable(role = Role.Button, onClick = onClick) else Modifier)
            .padding(16.dp),
        Arrangement.spacedBy(4.dp),
        content = content,
    )
}

/** A tinted box that holds what belongs together: a sentence and the button for it. */
@Composable
fun Plate(colour: Color = palette.raised, content: @Composable ColumnScope.() -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .background(colour, RoundedCornerShape(12.dp))
            .padding(16.dp),
        Arrangement.spacedBy(6.dp),
        content = content,
    )
}

/** The bar at the bottom edge of a page, for what is done to all of it: part of the screen, not over it. */
@Composable
fun BottomBar(content: @Composable ColumnScope.() -> Unit) {
    val line = palette.line
    Column(
        Modifier
            .fillMaxWidth()
            .background(palette.surface)
            .drawBehind { drawRect(line, size = Size(size.width, 1.dp.toPx())) }
            .padding(horizontal = 16.dp, vertical = 10.dp),
        Arrangement.spacedBy(8.dp),
        content = content,
    )
}

private val inline = Regex("""\*\*(.+?)\*\*|__(.+?)__|(?<![\w*])\*(?!\s)(.+?)(?<!\s)\*(?!\w)|(?<![\w_])_(?!\s)(.+?)(?<!\s)_(?!\w)|`([^`]+)`|\[([^\]]+)]\(([^)\s]+)\)""")

/** The little of Markdown a description or an answer uses, shown as it is meant; anything it cannot read stays as written. */
fun marked(text: String, code: Color = Color.Unspecified): AnnotatedString = buildAnnotatedString {
    var at = 0
    for (m in inline.findAll(text)) {
        append(text.substring(at, m.range.first))
        val g = m.groupValues
        when {
            g[1].isNotEmpty() || g[2].isNotEmpty() -> withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(g[1].ifEmpty { g[2] }) }
            g[3].isNotEmpty() || g[4].isNotEmpty() -> withStyle(SpanStyle(fontStyle = FontStyle.Italic)) { append(g[3].ifEmpty { g[4] }) }
            g[5].isNotEmpty() -> withStyle(SpanStyle(fontFamily = FontFamily.Monospace, background = code)) { append(g[5]) }
            else -> withStyle(SpanStyle(textDecoration = androidx.compose.ui.text.style.TextDecoration.Underline)) { append(g[6]) }
        }
        at = m.range.last + 1
    }
    append(text.substring(at))
}

/** A text written in Markdown, piece under piece. */
@Composable
fun MarkdownText(text: String) {
    val raised = palette.raised
    SelectionContainer {
        Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(10.dp)) {
            for (block in MarkdownBlock.parse(text)) {
                when (block) {
                    is MarkdownBlock.Heading -> Text(
                        marked(block.text, raised),
                        Modifier.padding(top = if (block.level == 1) 0.dp else 4.dp).semantics { heading() },
                        style = when (block.level) {
                            1 -> Type.heading
                            2 -> TextStyle(fontFamily = FontFamily.Serif, fontWeight = FontWeight.Medium, fontSize = 20.sp, lineHeight = 26.sp)
                            else -> Type.title
                        },
                    )
                    is MarkdownBlock.Item -> Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(block.mark, Modifier.widthIn(min = 16.dp), style = Type.body, color = palette.soft, textAlign = TextAlign.End)
                        Text(marked(block.text, raised), Modifier.weight(1f), style = Type.body)
                    }
                    is MarkdownBlock.Code -> Box(Modifier.fillMaxWidth().background(raised, RoundedCornerShape(8.dp)).horizontalScroll(rememberScrollState())) {
                        Text(block.text, Modifier.padding(10.dp), style = Type.small.copy(fontFamily = FontFamily.Monospace))
                    }
                    is MarkdownBlock.Text -> Text(marked(block.text, raised), Modifier.fillMaxWidth(), style = Type.body)
                }
            }
        }
    }
}

/** A choice between a few views of one page: the chosen one stands out of a quiet strip. */
@Composable
fun Segments(label: String, options: List<Pair<String, String>>, chosen: String, choose: (String) -> Unit) {
    Flow(
        Modifier
            .background(palette.raised, RoundedCornerShape(9.dp))
            .padding(2.dp)
            .semantics { contentDescription = label },
        spacing = 2,
    ) {
        for ((id, name) in options) {
            val on = chosen == id
            val clay = palette.clay
            Box(
                Modifier
                    .clip(RoundedCornerShape(7.dp))
                    .background(if (on) palette.surface else Color.Transparent)
                    // the chosen one wears the brand: a clay line along its bottom
                    .drawBehind { if (on) drawRect(clay, androidx.compose.ui.geometry.Offset(0f, size.height - 2.dp.toPx()), Size(size.width, 2.dp.toPx())) }
                    .clickable(role = Role.Tab) { choose(id) }
                    .semantics { stateDescription = if (on) "selected" else "" }
                    .heightIn(min = 48.dp)
                    .padding(horizontal = 12.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(name, style = Type.small.copy(fontSize = 15.sp, fontWeight = if (on) FontWeight.SemiBold else FontWeight.Normal), color = if (on) palette.ink else palette.soft)
            }
        }
    }
}

/** The name of a part of a page. */
@Composable
fun SectionTitle(text: String) {
    Text(text, Modifier.padding(top = 10.dp).semantics { heading() }, style = Type.section)
}

/** The bar at the top of a page that lies on another one: the way back, and the page's name. */
@Composable
fun TopBar(title: String) {
    val ways = LocalWays.current
    val line = palette.line
    val ink = palette.ink
    Row(
        Modifier
            .fillMaxWidth()
            .background(palette.paper)
            .drawBehind { drawRect(line, androidx.compose.ui.geometry.Offset(0f, size.height - 1.dp.toPx()), Size(size.width, 1.dp.toPx())) }
            .height(48.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(48.dp)
                .clickable(role = Role.Button, onClick = ways.back)
                .semantics { contentDescription = "Back" },
            contentAlignment = Alignment.Center,
        ) {
            Canvas(Modifier.size(18.dp)) {
                val arrow = Path().apply {
                    moveTo(size.width * 0.62f, size.height * 0.15f)
                    lineTo(size.width * 0.28f, size.height * 0.5f)
                    lineTo(size.width * 0.62f, size.height * 0.85f)
                }
                drawPath(arrow, ink, style = stroke(2f))
            }
        }
        Text(title, Modifier.weight(1f).padding(end = 48.dp).semantics { heading() }, style = Type.title, textAlign = TextAlign.Center, maxLines = 1)
    }
}

/**
 * A page that lies on top of another one: it scrolls, and the way back stands on a bar of its own.
 *
 * @param bottom what stands at the bottom edge, outside what scrolls.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SubPage(title: String, refreshable: Boolean = true, bottom: (@Composable () -> Unit)? = null, content: @Composable ColumnScope.() -> Unit) {
    val phone = LocalPhone.current
    var refreshing by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxSize().background(palette.paper)) {
        TopBar(title)
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = {
                if (refreshable) {
                    refreshing = true
                    phone.launch {
                        refresh()
                        refreshing = false
                    }
                }
            },
            modifier = Modifier.weight(1f),
        ) {
            Page(content = content)
        }
        bottom?.invoke()
    }
}

/** What a page says, in a column that scrolls and stays readable on a wide screen. */
@Composable
fun Page(modifier: Modifier = Modifier, scroll: androidx.compose.foundation.ScrollState = rememberScrollState(), content: @Composable ColumnScope.() -> Unit) {
    Column(modifier.fillMaxSize().verticalScroll(scroll), horizontalAlignment = Alignment.CenterHorizontally) {
        Column(Modifier.widthIn(max = 720.dp).fillMaxWidth().padding(start = 16.dp, top = 10.dp, end = 16.dp, bottom = 32.dp), Arrangement.spacedBy(14.dp), content = content)
    }
}

/**
 * A line that opens to show what is under it.
 *
 * @param toggle when given, the fold is opened and closed by its owner: [open] is where it stands.
 */
@Composable
fun Fold(title: String, open: Boolean = false, wrong: Boolean = false, busy: Boolean = false, toggle: ((Boolean) -> Unit)? = null, content: @Composable ColumnScope.() -> Unit) {
    var own by remember(title) { mutableStateOf(open) }
    val opened = if (toggle != null) open else own
    val colour = if (wrong) palette.warn else palette.ink
    val mark = if (wrong) palette.warn else palette.clay
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(
            Modifier
                .clickable(role = Role.Button) { if (toggle != null) toggle(!opened) else own = !own }
                .semantics { stateDescription = if (opened) "open" else "closed" }
                .heightIn(min = 48.dp),
            Arrangement.spacedBy(6.dp),
            Alignment.CenterVertically,
        ) {
            Chevron(opened, mark)
            if (busy) BreathingDot()
            Text(title, style = Type.body, color = colour)
        }
        if (opened) content()
    }
}

/** A small dot that breathes quietly while something runs elsewhere. */
@Composable
fun BreathingDot() {
    val breath by rememberInfiniteTransition(label = "busy").animateFloat(1f, 0.35f, infiniteRepeatable(tween(800), RepeatMode.Reverse), label = "dot")
    Box(Modifier.size(8.dp).graphicsLayer { alpha = breath }.background(palette.clay, CircleShape).semantics { contentDescription = "running" })
}

/** The assistant's last report on the tests of a pull request: what passed, or what fails and where. */
@Composable
fun TestReportView(report: Testing.Report) {
    val shape = RoundedCornerShape(10.dp)
    Column(
        Modifier.fillMaxWidth().background(if (report.problem) palette.warnSoft else palette.surface, shape).border(1.dp, palette.line, shape).padding(12.dp),
        Arrangement.spacedBy(6.dp),
    ) {
        Text(report.head, style = Type.small, color = palette.soft)
        Text(if (report.problem) AnnotatedString(report.text) else marked(report.text, palette.raised), style = Type.body, color = if (report.problem) palette.warn else palette.ink)
    }
}

/** The small arrow of a line that opens: it points down while the line is open. */
@Composable
fun Chevron(open: Boolean, colour: Color = palette.ink) {
    val turn by animateFloatAsState(if (open) 90f else 0f, label = "chevron")
    Canvas(Modifier.size(10.dp).rotate(turn)) {
        val arrow = Path().apply {
            moveTo(size.width * 0.3f, size.height * 0.1f)
            lineTo(size.width * 0.72f, size.height * 0.5f)
            lineTo(size.width * 0.3f, size.height * 0.9f)
        }
        drawPath(arrow, colour, style = stroke(1.6f))
    }
}

/** Whose turn it is: the mark and the word, then what there is to say about it. */
@Composable
fun TurnLine(turn: Turn, text: String = "") {
    // red is for what is wrong; the owner's turn is a quiet word with a yellow mark
    val mark = when (turn.kind) {
        "mine" -> palette.waiting
        "problem" -> palette.warn
        else -> palette.soft
    }
    val word = when (turn.kind) {
        "mine" -> palette.ink
        "problem" -> palette.warn
        else -> palette.soft
    }
    val soft = palette.soft
    Text(
        buildAnnotatedString {
            withStyle(SpanStyle(color = mark)) { append(turn.glyph + " ") }
            withStyle(SpanStyle(color = word, fontWeight = FontWeight.SemiBold)) { append(turn.word) }
            if (text.isNotEmpty()) withStyle(SpanStyle(color = soft)) { append("  $text") }
        },
        style = Type.small,
    )
}

/** The assistant's mark: a star with four points. */
@Composable
fun Spark(size: Int = 14, colour: Color = palette.accent) {
    Canvas(Modifier.size(size.dp)) { spark(colour) }
}

/** An accent link that leads to another page. */
@Composable
fun LeadLink(label: String, underline: Boolean = false, modifier: Modifier = Modifier, small: Boolean = false, go: () -> Unit) {
    if (!underline) return ArrowLink(label, LineIcons.arrowRight, Type.button, modifier, go)
    Text(
        label,
        modifier
            .clickable(role = Role.Button, onClick = go)
            .heightIn(min = 48.dp)
            .padding(vertical = 8.dp),
        style = (if (small) Type.small else Type.body).copy(textDecoration = androidx.compose.ui.text.style.TextDecoration.Underline),
        color = palette.accent,
    )
}

/** An accent link with its arrow drawn at the size of its words: → to another page, ↗ out of the app. */
@Composable
fun ArrowLink(label: String, arrow: List<String>, style: androidx.compose.ui.text.TextStyle = Type.body, modifier: Modifier = Modifier, go: () -> Unit) {
    Row(
        modifier
            .clickable(role = Role.Button, onClick = go)
            .heightIn(min = 48.dp)
            .padding(vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, style = style, color = palette.accent)
        LineIcon(arrow, style.fontSize.value.toInt(), palette.accent, Modifier.padding(start = 6.dp), weight = 1.9f)
    }
}

internal fun DrawScope.stroke(width: Float) = Stroke(width.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round)

/** A star with four points: the assistant. */
internal fun DrawScope.spark(colour: Color) {
    val (w, h) = size
    val star = Path().apply {
        moveTo(w / 2, 0f)
        quadraticTo(w / 2, h / 2, w, h / 2)
        quadraticTo(w / 2, h / 2, w / 2, h)
        quadraticTo(w / 2, h / 2, 0f, h / 2)
        quadraticTo(w / 2, h / 2, w / 2, 0f)
        close()
    }
    drawPath(star, colour)
    drawPath(star, colour, style = stroke(1f))
}

/** The browser client's line icons, drawn on a 16 by 16 grid. */
internal object LineIcons {
    val spark = listOf("M8 1.8 9.5 6.5 14.2 8 9.5 9.5 8 14.2 6.5 9.5 1.8 8 6.5 6.5Z")
    val refresh = listOf("M13 8a5 5 0 0 1-8.6 3.5", "M3 8a5 5 0 0 1 8.6-3.5", "M11.7 1.9v2.7H9", "M4.3 14.1v-2.7H7")
    // as the iPhone's arrow.right and arrow.up.right
    val arrowRight = listOf("M2.5 8h11", "M9 3.5 13.5 8 9 12.5")
    val arrowOut = listOf("M4 12 12 4", "M5.5 4H12v6.5")
    // a list of files: a folder, a file, and a bubble for comments
    val folder = listOf("M2.2 4.2a1 1 0 0 1 1-1h3l1.4 1.5h5.2a1 1 0 0 1 1 1v6.3a1 1 0 0 1-1 1H3.2a1 1 0 0 1-1-1Z")
    val file = listOf("M4.2 2.2h5l2.6 2.6v9H4.2Z", "M9.2 2.2v2.6h2.6")
    val chat = listOf("M4 2.5h8A1.5 1.5 0 0 1 13.5 4v5A1.5 1.5 0 0 1 12 10.5H7.5L4.5 13v-2.5H4A1.5 1.5 0 0 1 2.5 9V4A1.5 1.5 0 0 1 4 2.5Z")
}

/** One of the browser client's line icons, in thin round lines as there. */
@Composable
fun LineIcon(paths: List<String>, size: Int = 16, colour: Color = palette.ink, modifier: Modifier = Modifier, weight: Float = 1.4f) {
    val drawn = remember(paths) { paths.map { androidx.compose.ui.graphics.vector.PathParser().parsePathString(it).toPath() } }
    Canvas(modifier.size(size.dp)) {
        val unit = this.size.width / 16f
        scale(unit, unit, androidx.compose.ui.geometry.Offset.Zero) {
            for (p in drawn) drawPath(p, colour, style = Stroke(weight, cap = StrokeCap.Round, join = StrokeJoin.Round))
        }
    }
}

/** A square button with only an icon; [label] is what it says to a screen reader. */
@Composable
fun IconButton(paths: List<String>, label: String, enabled: Boolean = true, spinning: Boolean = false, press: () -> Unit) {
    val shape = RoundedCornerShape(10.dp)
    // slow work under way: the icon turns, as in the browser
    val turn = if (spinning) rememberInfiniteTransition(label = "spin").animateFloat(0f, 360f, infiniteRepeatable(tween(1000, easing = LinearEasing)), label = "turn").value else 0f
    Box(
        Modifier
            .size(48.dp)
            .alpha(if (enabled) 1f else 0.5f)
            .clip(shape)
            .clickable(enabled = enabled, role = Role.Button, onClick = press)
            .semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) {
        Box(Modifier.size(36.dp).background(palette.surface, shape).border(1.dp, palette.lineStrong, shape), contentAlignment = Alignment.Center) {
            Box(Modifier.rotate(turn)) { LineIcon(paths, 18, palette.soft) }
        }
    }
}
