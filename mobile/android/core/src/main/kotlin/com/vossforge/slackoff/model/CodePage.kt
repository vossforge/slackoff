// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The code of a pull request beyond its changes, as words: a whole file,
// every file of the project, where a name is used. The same words as the
// browser client; nothing here draws.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.JsonObject

/** One line on which a name stands. */
data class CodeLine(val file: String, val line: Int, val text: String)

/** One answer of `api/code`: a file's text, the list of files, or where a name stands. */
data class CodeAnswer(
    val text: String = "",
    val note: String = "",
    val files: List<String> = emptyList(),
    val found: List<CodeLine> = emptyList(),
    val more: Boolean = false,
) {
    companion object {
        fun of(o: JsonObject) = CodeAnswer(
            o.text("text"), o.text("note"), o.texts("files"),
            o.list("found") { CodeLine(it.text("file"), it.number("line"), it.text("text")) }, o.flag("more"),
        )
    }
}

/** What is asked of the code: one file (at a line), where a name is used, or the list of files when both are empty. */
data class CodeView(val file: String = "", val line: Int = 0, val word: String = "") {
    /** The title while it is read, and when reading failed. */
    val title get() = when {
        file.isNotEmpty() -> file
        word.isNotEmpty() -> CodeWords.where(word)
        else -> CodeWords.ALL
    }
}

object CodeWords {
    const val ALL = "All files"
    const val READING = "Reading the code…"
    const val FIND = "Find a name in the project"
    const val FIND_BUTTON = "Find where this name is used"
    const val BACK = "Back"
    const val CLOSE = "Close"
    const val CHANGED = "changed"
    const val NO_FILE = "No file has this in its name."
    const val FILTER_LABEL = "Filter the files by name"
    const val NOT_FOUND = "No file of the project has this name in it."
    const val GREEN = "Green lines are changed by this pull request. "
    const val LOOK = "Type a name above to see where it is used."
    const val WHOLE_FILE = "Whole file"
    const val ALL_FILES_HINT = "Every file of the project as this pull request leaves it"
    const val MOST_FILES = 400

    fun filter(n: Int) = "Filter $n files by name"

    /**
     * A line of code with its tabs set out as spaces to the next stop of [width]:
     * the phone's text draws a tab as narrow as a space, which flattens the indents.
     */
    fun untab(line: String, width: Int = 4): String {
        if ('\t' !in line) return line
        val out = StringBuilder()
        for (c in line) {
            if (c == '\t') repeat(width - out.length % width) { out.append(' ') } else out.append(c)
        }
        return out.toString()
    }

    fun where(word: String) = "Where “$word” is used"

    /** A refusal as a sentence: a capital letter and a dot. */
    fun failed(said: String): String {
        val words = said.ifEmpty { "The code could not be read" }
        return words.replaceFirstChar { it.uppercase() } + if (words.last() in ".!?") "" else "."
    }
}

/**
 * Every file of the project as folders ([FileTree]): closed until opened, and
 * while a part of a name is typed only the files that have it, in their
 * folders, opened. At most [CodeWords.MOST_FILES] rows are drawn.
 */
data class FileList(val placeholder: String, val rows: List<TreeRow>, val empty: String? = null, val more: String? = null, val first: String? = null)

fun fileList(top: Folder, filter: String = "", open: (String) -> Boolean? = { null }): FileList {
    val words = FileTree.words(filter)
    val drawn = FileTree.walk(top, open, words, CodeWords.MOST_FILES)
    return FileList(CodeWords.filter(top.count), drawn.rows, if (drawn.found == 0) CodeWords.NO_FILE else null, drawn.moreWords, drawn.firstFile)
}

data class FileLine(val number: Int, val text: String, val green: Boolean)

/** One whole file, the lines the pull request adds in green. */
data class WholeFile(val title: String, val lead: String, val lines: List<FileLine>)

fun wholeFile(file: String, text: String, diff: List<DiffFile>): WholeFile {
    val green = diff.filter { it.name == file }.flatMap { f -> f.lines.filter { it.kind == "add" }.map { it.new } }.toSet()
    val lines = text.removeSuffix("\n").split("\n")
    return WholeFile(
        file,
        (if (green.isNotEmpty()) CodeWords.GREEN else "") + CodeWords.LOOK,
        lines.mapIndexed { i, t -> FileLine(i + 1, t, (i + 1) in green) },
    )
}

data class FoundGroup(val file: String, val changed: Boolean, val lines: List<CodeLine>)

/** Where a name is used, by file. */
data class FoundPage(val title: String, val empty: String? = null, val count: String = "", val groups: List<FoundGroup> = emptyList())

fun foundPage(word: String, answer: CodeAnswer, changed: Set<String>): FoundPage {
    val title = CodeWords.where(word)
    if (answer.found.isEmpty()) return FoundPage(title, CodeWords.NOT_FOUND)
    val byFile = answer.found.groupBy { it.file }
    val n = answer.found.size
    val count = (if (n == 1) "1 line" else "$n lines") + " in " + (if (byFile.size == 1) "1 file" else "${byFile.size} files") +
        (if (answer.more) "; there are more, only the first are shown" else "") + "."
    return FoundPage(title, null, count, byFile.map { (file, lines) -> FoundGroup(file, file in changed, lines.map { it.copy(text = it.text.trim()) }) })
}
