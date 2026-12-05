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
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.CardPiece
import com.vossforge.slackoff.model.CardSource
import com.vossforge.slackoff.model.HomeCard

@Composable
fun CardView(card: HomeCard) {
    val shape = RoundedCornerShape(14.dp)
    Row(
        Modifier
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
            if (card.facts.isNotEmpty()) Text(card.facts.joinToString(" · "), style = Type.small, color = palette.soft)
            for (piece in card.pieces) Piece(piece)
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
    }
}

/** A line that opens to say more. */
@Composable
private fun More(piece: CardPiece.More) {
    var open by remember(piece) { mutableStateOf(false) }
    val turn by animateFloatAsState(if (open) 90f else 0f, label = "chevron")
    val ink = palette.ink
    Row(
        Modifier
            .clickable(role = Role.Button) { open = !open }
            .semantics { stateDescription = if (open) "open" else "closed" }
            .heightIn(min = 40.dp),
        Arrangement.spacedBy(6.dp),
        Alignment.CenterVertically,
    ) {
        Canvas(Modifier.size(10.dp).rotate(turn)) {
            val arrow = Path().apply {
                moveTo(size.width * 0.3f, size.height * 0.1f)
                lineTo(size.width * 0.72f, size.height * 0.5f)
                lineTo(size.width * 0.3f, size.height * 0.9f)
            }
            drawPath(arrow, ink, style = line(1.6f))
        }
        Text(piece.summary, style = Type.body)
    }
    if (open) Text(piece.detail, style = Type.body, color = palette.soft)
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

private fun DrawScope.line(width: Float) = Stroke(width.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round)

/** A star with four points: the assistant. */
private fun DrawScope.spark(colour: Color) {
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
    drawPath(star, colour, style = line(1f))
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
    drawPath(side, colour, style = line(1.4f))
    for (at in listOf(Offset(w * 0.27f, h * 0.16f), Offset(w * 0.27f, h * 0.84f), Offset(w * 0.73f, h * 0.25f))) drawCircle(colour, dot, at, style = line(1.4f))
}

/** A speech bubble: the chat. */
private fun DrawScope.bubble(colour: Color) {
    val (w, h) = size
    drawRoundRect(colour, Offset(w * 0.07f, h * 0.12f), Size(w * 0.86f, h * 0.6f), CornerRadius(w * 0.18f), style = line(1.4f))
    val tail = Path().apply {
        moveTo(w * 0.3f, h * 0.72f)
        lineTo(w * 0.3f, h * 0.92f)
        lineTo(w * 0.52f, h * 0.72f)
    }
    drawPath(tail, colour, style = line(1.4f))
}
