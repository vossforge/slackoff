// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Files as folders, drawn calm: the one list of files the app has, for the
// changed files above a diff and every file in the code sheet. A folder is
// quiet, in the reading font, with a chevron and a folder; a file has a sheet;
// what is counted stands small at the right. A folder opens and closes on a
// press; with a keyboard, right opens a folder and left closes it.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.vossforge.slackoff.model.FileTree
import com.vossforge.slackoff.model.TreeRow

/**
 * The rows of a file tree ([FileTree.walk]). [toggle] opens or closes a
 * folder, [go] opens a file, and [after] draws what stands at the right of a
 * row (a file's +/−, a closed folder's count). [talk] counts open comments by
 * file: a row with some says how many, and on a file the count opens the
 * first ([onTalk]). [at] is the file last opened, marked softly.
 */
@Composable
fun FileTreeRows(
    rows: List<TreeRow>,
    label: String,
    toggle: (TreeRow) -> Unit,
    go: (String) -> Unit,
    talk: Map<String, Int> = emptyMap(),
    onTalk: ((String) -> Unit)? = null,
    at: String? = null,
    after: @Composable RowScope.(TreeRow) -> Unit,
) {
    // a flat list has no folder, so no room is kept for a chevron
    val folders = rows.any { it.folder }
    Column(Modifier.fillMaxWidth().semantics { contentDescription = label }) {
        val mark = palette.accent
        for (r in rows) {
            val here = !r.folder && r.path == at
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(6.dp))
                    .then(if (here) Modifier.background(palette.accentSoft).drawBehind { drawRect(mark, size = Size(2.dp.toPx(), size.height)) } else Modifier)
                    .onKeyEvent { e ->
                        if (e.type != KeyEventType.KeyDown || !r.folder) return@onKeyEvent false
                        val wants = when (e.key) {
                            Key.DirectionRight -> !r.open
                            Key.DirectionLeft -> r.open
                            else -> false
                        }
                        if (wants) toggle(r)
                        wants
                    }
                    .clickable(role = Role.Button) { if (r.folder) toggle(r) else go(r.path) }
                    .semantics { if (r.folder) stateDescription = if (r.open) "open" else "closed" else selected = here }
                    .heightIn(min = 40.dp)
                    .padding(start = (6 + r.depth * 14).dp, end = 6.dp),
                Arrangement.spacedBy(6.dp),
                Alignment.CenterVertically,
            ) {
                if (folders) Box(Modifier.width(12.dp), contentAlignment = Alignment.Center) { if (r.folder) Chevron(r.open, palette.soft) }
                LineIcon(if (r.folder) LineIcons.folder else LineIcons.file, 15, palette.soft)
                // the name and its comments take what is left; the counts stand in a column at the right
                Row(Modifier.weight(1f), Arrangement.spacedBy(6.dp), Alignment.CenterVertically) {
                    Text(
                        if (r.folder) {
                            buildAnnotatedString { append(FileTree.shortName(r.label)) }
                        } else {
                            // a flat list names files whole: the folders quiet, the name plain
                            val cut = r.label.lastIndexOf('/')
                            buildAnnotatedString {
                                if (cut > 0) withStyle(SpanStyle(color = palette.soft)) { append(r.label.substring(0, cut + 1)) }
                                append(r.label.substring(cut + 1))
                            }
                        },
                        Modifier.weight(1f, fill = false),
                        style = Type.small,
                        color = if (r.folder) palette.soft else palette.ink,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    val n = FileTree.talkUnder(r, talk)
                    if (n > 0) TalkCount(n, if (!r.folder && onTalk != null) ({ onTalk(r.path) }) else null)
                }
                after(r)
            }
        }
    }
}

/** How many open comments a file or a folder has, small; on a file it opens the first. */
@Composable
fun TalkCount(n: Int, press: (() -> Unit)?) {
    val words = if (n == 1) "1 open comment" else "$n open comments"
    Row(
        Modifier
            .clip(RoundedCornerShape(50))
            .then(if (press != null) Modifier.clickable(role = Role.Button, onClick = press) else Modifier)
            .background(palette.accentSoft)
            .semantics(mergeDescendants = true) { contentDescription = words }
            .padding(horizontal = 6.dp, vertical = 1.dp),
        Arrangement.spacedBy(3.dp),
        Alignment.CenterVertically,
    ) {
        LineIcon(LineIcons.chat, 11, palette.accent)
        Text(n.toString(), style = Type.small.copy(fontSize = 11.sp, fontWeight = FontWeight.SemiBold), color = palette.accent)
    }
}

/** A folder's count, small and quiet, at the right. */
@Composable
fun TreeCount(r: TreeRow, changesOnly: Boolean = false) {
    Text(r.counted(changesOnly), style = Type.small.copy(fontSize = 11.5.sp), color = palette.soft, maxLines = 1)
}

/** "+12 −3", small, at the right. */
@Composable
fun TreeStat(added: Int, removed: Int) {
    val good = palette.good
    val warn = palette.warn
    Text(
        buildAnnotatedString {
            withStyle(SpanStyle(color = good)) { append("+$added") }
            withStyle(SpanStyle(color = warn)) { append(" −$removed") }
        },
        Modifier.semantics { contentDescription = "$added added, $removed removed" },
        style = Type.small.copy(fontSize = 11.5.sp, fontFeatureSettings = "tnum"),
        maxLines = 1,
    )
}

/** A file the pull request changes, in the list of every file: a small green dot. */
@Composable
fun ChangedDot() {
    Box(Modifier.size(6.dp).clip(CircleShape).background(palette.good).semantics { contentDescription = "changed" })
}

/** The line above a list of files: the one folder over all, quiet, and a quiet "All files" at the right. */
@Composable
fun TreeHead(prefix: String?, all: (() -> Unit)?) {
    if (prefix == null && all == null) return
    Row(Modifier.fillMaxWidth().padding(start = 6.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(
            prefix ?: "", Modifier.weight(1f),
            style = Type.small.copy(fontFamily = FontFamily.Monospace, fontSize = 12.sp), color = palette.soft,
            maxLines = 1, overflow = TextOverflow.Ellipsis,
        )
        if (all != null) {
            Text(
                com.vossforge.slackoff.model.CodeWords.ALL,
                Modifier.clip(RoundedCornerShape(6.dp)).clickable(role = Role.Button, onClick = all).heightIn(min = 40.dp).padding(horizontal = 8.dp, vertical = 11.dp),
                style = Type.small, color = palette.soft,
            )
        }
    }
}
