// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of a pull request, file under file: a line is pressed to write
// about it, and what is said about a line stands under it.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.snapshots.SnapshotStateMap
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.vossforge.slackoff.model.CodeWords
import com.vossforge.slackoff.model.DiffFile
import com.vossforge.slackoff.model.FileTree

/** A line of a file, on one side of the change. */
data class Spot(val file: String, val line: Int, val side: String, val code: String = "") {
    /** The name the line goes by when the page scrolls to it. */
    val mark get() = "$file:$side:$line"

    fun isAt(other: Spot?) = other != null && other.file == file && other.line == line && other.side == side

    companion object {
        /** Where a file's own row stands, for going to its diff from the list of files. */
        fun head(file: String) = Spot(file, 0, "head")
    }
}

/**
 * The changed files above the diff: a few in a flat list, more by folder, a
 * folder with how many files changed under it and its +/−, and one that only
 * holds one folder named with it ("src/app/ui"). A folder folds, and stays
 * so while the page is open ([open], under [FileTree.key]). A file goes to its diff.
 */
@Composable
fun ChangedFiles(files: List<DiffFile>, open: SnapshotStateMap<String, Boolean>, go: (String) -> Unit) {
    val rows = FileTree.rows(files) { open[it] }
    if (rows.isEmpty()) return
    val good = palette.good
    val warn = palette.warn
    Column(Modifier.fillMaxWidth().semantics { contentDescription = "Changed files" }) {
        for (r in rows) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .clickable(role = Role.Button) { if (r.folder) open[FileTree.key(r.path)] = !r.open else go(r.path) }
                    .then(if (r.folder) Modifier.semantics { stateDescription = if (r.open) "open" else "closed" } else Modifier)
                    .heightIn(min = 40.dp)
                    .padding(start = (r.depth * 14).dp),
                Arrangement.spacedBy(8.dp),
                Alignment.CenterVertically,
            ) {
                if (r.folder) Chevron(r.open)
                Text(
                    r.title,
                    Modifier.weight(1f),
                    style = Type.small.copy(fontFamily = FontFamily.Monospace, fontWeight = if (r.folder) FontWeight.SemiBold else FontWeight.Normal),
                    color = if (r.folder) palette.ink else palette.accent,
                )
                Text(
                    buildAnnotatedString {
                        withStyle(SpanStyle(color = good)) { append("+${r.added}") }
                        withStyle(SpanStyle(color = warn)) { append(" −${r.removed}") }
                    },
                    Modifier.semantics { contentDescription = "${r.added} added, ${r.removed} removed" },
                    style = Type.small.copy(fontFamily = FontFamily.Monospace),
                )
            }
        }
    }
}

private val mono = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 12.sp, lineHeight = 17.sp)

/**
 * @param marked whether something is said in a file: a test is folded until then.
 * @param open the files the owner folded or unfolded; the rest follow the rule above.
 * @param editing the line whose box for a new comment is open.
 * @param writes whether a line can be pressed at all.
 * @param place where a line stands on the page, for scrolling to it.
 * @param whole opens a whole file as the pull request leaves it; a file that is gone has no whole to show.
 * @param under what stands under a line; the flag says that the line's own box is open.
 */
@Composable
fun DiffList(
    files: List<DiffFile>,
    marked: (String) -> Boolean,
    open: SnapshotStateMap<String, Boolean>,
    editing: Spot?,
    edit: (Spot?) -> Unit,
    writes: Boolean = true,
    place: (Spot, androidx.compose.ui.layout.LayoutCoordinates) -> Unit = { _, _ -> },
    whole: ((String) -> Unit)? = null,
    under: @Composable ColumnScope.(Spot, Boolean) -> Unit,
) {
    val line = palette.line
    for (file in files) {
        val unfolded = open[file.name] ?: (!file.isTest || marked(file.name))
        Column(
            Modifier.fillMaxWidth().drawBehind {
                drawRect(line, size = Size(size.width, 1.dp.toPx()))
                drawRect(line, Offset(0f, size.height - 1.dp.toPx()), Size(size.width, 1.dp.toPx()))
            },
        ) {
            val good = palette.good
            val warn = palette.warn
            Row(
                Modifier
                    .fillMaxWidth()
                    .background(palette.raised)
                    .clickable(role = Role.Button) { open[file.name] = !unfolded }
                    .semantics { stateDescription = if (unfolded) "open" else "closed" }
                    .onGloballyPositioned { place(Spot.head(file.name), it) }
                    .heightIn(min = 48.dp)
                    .padding(horizontal = 16.dp),
                Arrangement.spacedBy(8.dp),
                Alignment.CenterVertically,
            ) {
                Chevron(unfolded)
                Text(file.name, Modifier.weight(1f), style = Type.small.copy(fontFamily = FontFamily.Monospace, fontWeight = FontWeight.SemiBold))
                if (whole != null && file.lines.any { it.new > 0 }) {
                    Text(
                        CodeWords.WHOLE_FILE,
                        Modifier.clickable(role = Role.Button) { whole(file.name) }.heightIn(min = 48.dp).padding(horizontal = 6.dp, vertical = 10.dp),
                        style = Type.small, color = palette.accent,
                    )
                }
                Text(
                    buildAnnotatedString {
                        withStyle(SpanStyle(color = good)) { append("+${file.added}") }
                        withStyle(SpanStyle(color = warn)) { append(" −${file.removed}") }
                    },
                    Modifier.semantics { contentDescription = "${file.added} added, ${file.removed} removed" },
                    style = Type.small.copy(fontFamily = FontFamily.Monospace),
                )
            }
            if (unfolded) {
                for (l in file.lines) {
                    if (l.kind == "cut") {
                        Text(
                            "⋯ " + l.text,
                            Modifier.fillMaxWidth().background(palette.raised.copy(alpha = 0.5f)).padding(horizontal = 16.dp, vertical = 6.dp),
                            style = mono, color = palette.soft,
                        )
                        continue
                    }
                    val spot = Spot(file.name, l.number, l.side, l.text)
                    val here = spot.isAt(editing)
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .background(
                                when (l.kind) {
                                    "add" -> palette.added
                                    "del" -> palette.removed
                                    else -> palette.paper
                                },
                            )
                            .clickable(enabled = writes, role = Role.Button) { edit(if (here) null else spot) }
                            .semantics(mergeDescendants = true) { contentDescription = "Line ${l.number}: ${l.text}" }
                            .onGloballyPositioned { place(spot, it) }
                            .padding(top = 2.dp, bottom = 2.dp, end = 8.dp),
                    ) {
                        Text(l.number.toString(), Modifier.width(34.dp), style = mono, color = palette.soft, textAlign = TextAlign.End)
                        Text(
                            when (l.kind) {
                                "add" -> "+"
                                "del" -> "−"
                                else -> " "
                            },
                            Modifier.width(16.dp), style = mono, color = palette.soft, textAlign = TextAlign.Center,
                        )
                        Text(l.text.ifEmpty { " " }, Modifier.weight(1f), style = mono)
                    }
                    Column { under(spot, here) }
                }
            }
        }
    }
}

/** What stands under a line of code: set in from the numbers, in a box of its own. */
@Composable
fun UnderLine(content: @Composable ColumnScope.() -> Unit) {
    val shape = RoundedCornerShape(10.dp)
    Column(
        Modifier
            .padding(start = 16.dp, end = 12.dp, top = 6.dp, bottom = 6.dp)
            .fillMaxWidth()
            .shadow(6.dp, shape, clip = false) // it lies on top of the code, not in it
            .background(palette.surface, shape)
            .border(1.dp, palette.lineStrong, shape)
            .padding(12.dp),
        Arrangement.spacedBy(8.dp),
        content = content,
    )
}
