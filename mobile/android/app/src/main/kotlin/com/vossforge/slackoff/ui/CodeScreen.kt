// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The code of a pull request beyond its changes: a whole file, every file of
// the project, where a name is used. The browser finds a name on a
// double-click; on the phone it is typed into the box at the top.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.vossforge.slackoff.CodeRead
import com.vossforge.slackoff.model.Changes
import com.vossforge.slackoff.model.CodeAnswer
import com.vossforge.slackoff.model.CodeView
import com.vossforge.slackoff.model.CodeWords
import com.vossforge.slackoff.model.FileTree
import com.vossforge.slackoff.model.fileList
import com.vossforge.slackoff.model.foundPage
import com.vossforge.slackoff.model.wholeFile

/** @param file the file to open at; empty for the list of files. */
@Composable
fun CodeScreen(id: String, file: String = "") {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val diff = (shown.diffs[id] as? Changes.Files)?.files.orEmpty()
    val changed = diff.map { it.name }.toSet()
    val trail = remember(id) { mutableStateListOf<CodeView>() }
    var now by remember(id, file) { mutableStateOf(CodeView(file)) }
    var read by remember { mutableStateOf<CodeRead?>(null) }
    val find = rememberTextFieldState()
    val show = { view: CodeView ->
        trail.add(now)
        now = view
    }
    val look = { find.typed.takeIf { it.isNotEmpty() }?.let { show(CodeView(word = it)) } }
    LaunchedEffect(now) {
        read = null
        read = phone.store.code(id, now)
        if (now.word.isNotEmpty()) find.setTextAndPlaceCursorAtEnd(now.word)
    }

    SubPage(title = now.title, refreshable = false) {
        Flow {
            if (trail.isNotEmpty()) PlainButton(CodeWords.BACK) { now = trail.removeAt(trail.lastIndex) }
            PlainButton(CodeWords.ALL) { show(CodeView()) }
        }
        Field(find, CodeWords.FIND, CodeWords.FIND, KeyboardType.Text) { look() }
        Flow { PlainButton(CodeWords.FIND_BUTTON) { look() } }
        when (val got = read) {
            null -> Text(CodeWords.READING, style = Type.body, color = palette.soft)
            is CodeRead.Failed -> Text(got.words, style = Type.body, color = palette.soft)
            is CodeRead.Read -> {
                when {
                    now.file.isNotEmpty() -> WholeFileView(now.file, got.answer, diff)
                    now.word.isNotEmpty() -> FoundView(now.word, got.answer, changed) { f, line -> show(CodeView(f, line)) }
                    else -> FilesView(got.answer.files, changed) { show(CodeView(it)) }
                }
                if (got.answer.note.isNotEmpty()) Text(got.answer.note, style = Type.small, color = palette.soft)
            }
        }
    }
}

@Composable
private fun FileButton(text: String, changed: Boolean, strong: Boolean = false, go: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = go).heightIn(min = 48.dp).padding(vertical = 6.dp),
        Arrangement.spacedBy(8.dp),
        Alignment.CenterVertically,
    ) {
        Text(text, Modifier.weight(1f), style = Type.small.copy(fontFamily = FontFamily.Monospace, fontWeight = if (strong) FontWeight.SemiBold else FontWeight.Normal), color = palette.ink)
        if (changed) Pill(CodeWords.CHANGED)
    }
}

/**
 * Every file as folders, the same tree as the changed files above a diff.
 * What is opened is kept while the sheet is open; a search opens the folders
 * of what it finds, and Go on the keyboard opens the first file found.
 */
@Composable
private fun FilesView(files: List<String>, changed: Set<String>, open: (String) -> Unit) {
    val filter = rememberTextFieldState()
    val top = remember(files, changed) { FileTree.ofNames(files, changed) }
    val kept = remember(files) { mutableStateMapOf<String, Boolean>() }
    val typed = filter.text.toString()
    val searchKept = remember(FileTree.words(typed)) { mutableStateMapOf<String, Boolean>() }
    val folders = if (FileTree.words(typed).isEmpty()) kept else searchKept
    val list = fileList(top, typed) { folders[it] }
    Field(filter, list.placeholder, CodeWords.FILTER_LABEL, KeyboardType.Text) { list.first?.let(open) }
    list.empty?.let { Text(it, style = Type.body, color = palette.soft) }
    FileTreeRows(list.rows, CodeWords.ALL, toggle = { folders[it.path] = !it.open }, go = open) { r ->
        if (r.folder) { if (!r.open) TreeCount(r) } else if (r.changed > 0) ChangedDot()
    }
    list.more?.let { Text(it, style = Type.small, color = palette.soft) }
}

@Composable
private fun WholeFileView(file: String, answer: CodeAnswer, diff: List<com.vossforge.slackoff.model.DiffFile>) {
    val whole = wholeFile(file, answer.text, diff)
    // The browser's "Double-click a name" becomes the box above, which finds a name.
    Text(whole.lead, style = Type.small, color = palette.soft)
    val add = palette.good.copy(alpha = 0.14f)
    SelectionContainer {
        Column(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())) {
            for (line in whole.lines) {
                Row(Modifier.widthIn(min = 360.dp).then(if (line.green) Modifier.background(add) else Modifier)) {
                    Text(
                        line.number.toString(), Modifier.widthIn(min = 40.dp).padding(end = 8.dp),
                        style = Type.small.copy(fontFamily = FontFamily.Monospace, fontSize = 12.sp), color = palette.soft,
                    )
                    Text(CodeWords.untab(line.text), style = Type.small.copy(fontFamily = FontFamily.Monospace, fontSize = 12.sp), color = palette.ink, softWrap = false)
                }
            }
        }
    }
}

@Composable
private fun FoundView(word: String, answer: CodeAnswer, changed: Set<String>, open: (String, Int) -> Unit) {
    val page = foundPage(word, answer, changed)
    page.empty?.let { Text(it, style = Type.body, color = palette.soft) }
    if (page.count.isNotEmpty()) Text(page.count, style = Type.small, color = palette.soft)
    for (group in page.groups) {
        Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(2.dp)) {
            FileButton(group.file, group.changed, strong = true) { open(group.file, 0) }
            for (l in group.lines) FileButton("${l.line}  ${l.text}", false) { open(group.file, l.line) }
        }
    }
}
