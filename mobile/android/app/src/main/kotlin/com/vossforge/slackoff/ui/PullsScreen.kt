// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The owner's pull requests, in groups by what they wait for. The words come
// from PullsPage; this draws them.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.PullRow

/** A page at the bottom of a stack: it scrolls and refreshes when pulled, with no way back above it. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TopPage(content: @Composable androidx.compose.foundation.layout.ColumnScope.() -> Unit) {
    val phone = LocalPhone.current
    var refreshing by remember { mutableStateOf(false) }
    PullToRefreshBox(
        isRefreshing = refreshing,
        onRefresh = {
            refreshing = true
            phone.launch {
                refresh()
                refreshing = false
            }
        },
        modifier = Modifier.fillMaxSize(),
    ) {
        Page(Modifier.padding(top = 6.dp), content = content)
    }
}

/** The heading of a page, and the line under it. */
@Composable
fun Head(title: String, note: String = "", wrong: Boolean = false, ask: String? = null) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        androidx.compose.foundation.layout.Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
            Text(title, Modifier.weight(1f).semantics { heading() }, style = Type.heading)
            // the question about this page, asked from it
            if (ask != null) AskButton(ask)
        }
        if (note.isNotEmpty()) Text(note, style = Type.body, color = if (wrong) palette.warn else palette.soft)
    }
}

@Composable
fun PullsScreen() {
    val shown = LocalShown.current
    val ways = LocalWays.current
    val page = remember(shown.snapshot, shown.now) { shown.pulls }
    TopPage {
        Head("My pull requests", page.summary, ask = "pulls")
        if (page.asked.isNotEmpty()) Text(page.asked, style = Type.small, color = palette.soft)
        page.nothing?.let { Text(it, Modifier.padding(vertical = 18.dp), style = Type.body, color = palette.soft) }
        for (group in page.groups) {
            Box(Modifier.padding(top = 4.dp)) {
                Fold(group.title + " (${group.rows.size})" + (if (group.note.isEmpty()) "" else " · " + group.note), open = group.open, wrong = group.wrong) {
                    ByTicket(group.rows, { it.ticket }) { row -> PullRowView(row, row.to?.let { to -> { ways.go(to) } }) }
                }
            }
        }
    }
}

@Composable
private fun PullRowView(row: PullRow, open: (() -> Unit)?) {
    RowCard(open) {
        Text(row.title, style = Type.title)
        if (row.badge.isNotEmpty() || row.checks.isNotEmpty()) {
            Row(Modifier.padding(vertical = 1.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                if (row.badge.isNotEmpty()) Pill(row.badge)
                if (row.checks.isNotEmpty()) Text(row.checks, style = Type.small, color = if (row.checksFail) palette.warn else palette.soft)
            }
        }
        Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
            KeyLinks(row.keys)
            Text(row.facts.joinToString(" · "), Modifier.weight(1f, fill = false), style = Type.small, color = palette.soft)
            OutMark(row.out)
        }
        for (w in row.warnings) Text(w, style = Type.small, color = palette.warn)
        Text(row.next, Modifier.padding(top = 2.dp), style = Type.body, color = if (row.wrong) palette.warn else palette.ink)
        row.merge?.let { Offers(listOf(it)) }
    }
}
