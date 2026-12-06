// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Files as folders, drawn: the one list of files the app has, for the changed
// files above a diff and every file in the code sheet. A folder opens and
// closes on a press; with a keyboard, the arrows move, right opens a folder,
// left closes it, and Enter opens a folder or a file.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.TreeRow

/**
 * The rows of a file tree ([com.vossforge.slackoff.model.FileTree.walk]).
 * [toggle] opens or closes a folder, [go] opens a file, and [after] draws
 * what follows a name (a folder's count, a file's +/− or "changed").
 */
@Composable
fun FileTreeRows(rows: List<TreeRow>, label: String, toggle: (TreeRow) -> Unit, go: (String) -> Unit, after: @Composable RowScope.(TreeRow) -> Unit) {
    Column(Modifier.fillMaxWidth().semantics { contentDescription = label }) {
        for (r in rows) {
            Row(
                Modifier
                    .fillMaxWidth()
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
                    .then(if (r.folder) Modifier.semantics { stateDescription = if (r.open) "open" else "closed" } else Modifier)
                    .heightIn(min = 40.dp)
                    .padding(start = (r.depth * 14).dp),
                Arrangement.spacedBy(8.dp),
                Alignment.CenterVertically,
            ) {
                Box(Modifier.width(10.dp)) { if (r.folder) Chevron(r.open) }
                Text(
                    if (r.folder) r.label + "/" else r.label,
                    Modifier.weight(1f, fill = false),
                    style = Type.small.copy(fontFamily = FontFamily.Monospace, fontWeight = if (r.folder) FontWeight.SemiBold else FontWeight.Normal),
                    color = if (r.folder) palette.ink else palette.accent,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                after(r)
            }
        }
    }
}

/** A folder's count, quiet. */
@Composable
fun TreeCount(r: TreeRow, changesOnly: Boolean = false) {
    Text(r.counted(changesOnly), style = Type.small, color = palette.soft, maxLines = 1)
}
