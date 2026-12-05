// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The little of Markdown a note is written in, cut into the pieces a page
// shows one under the other: headings, list items, code and paragraphs.
// Anything else stays as it was written.

package com.vossforge.slackoff.model

sealed interface MarkdownBlock {
    data class Heading(val level: Int, val text: String) : MarkdownBlock

    /** A list item with its mark: "•", or the number it was given. */
    data class Item(val mark: String, val text: String) : MarkdownBlock

    data class Code(val text: String) : MarkdownBlock

    data class Text(val text: String) : MarkdownBlock

    companion object {
        private val numbered = Regex("""^(\p{N}{1,3})[.)] (.*)$""", RegexOption.DOT_MATCHES_ALL)

        fun parse(markdown: String): List<MarkdownBlock> {
            val blocks = mutableListOf<MarkdownBlock>()
            val paragraph = mutableListOf<String>()
            var code: MutableList<String>? = null

            fun endParagraph() {
                if (paragraph.isNotEmpty()) blocks += Text(paragraph.joinToString(" "))
                paragraph.clear()
            }
            for (line in markdown.split("\n")) {
                val trimmed = line.trimSpaces()
                val fenced = code
                if (trimmed.startsWith("```")) {
                    if (fenced != null) {
                        blocks += Code(fenced.joinToString("\n"))
                        code = null
                    } else {
                        endParagraph()
                        code = mutableListOf()
                    }
                    continue
                }
                if (fenced != null) {
                    fenced += line
                    continue
                }
                if (trimmed.isEmpty()) {
                    endParagraph()
                    continue
                }
                val hashes = trimmed.takeWhile { it == '#' }.length
                val number = numbered.find(trimmed)
                when {
                    hashes in 1..6 && trimmed.startsWith(" ", hashes) -> {
                        endParagraph()
                        blocks += Heading(hashes, trimmed.drop(hashes).trimSpaces())
                    }
                    trimmed[0] in "-*+" && trimmed.startsWith(" ", 1) -> {
                        endParagraph()
                        blocks += Item("•", trimmed.drop(2).trimSpaces())
                    }
                    number != null -> { // "3. Text" or "3) Text"
                        endParagraph()
                        blocks += Item(number.groupValues[1] + ".", number.groupValues[2].trimSpaces())
                    }
                    else -> paragraph += trimmed
                }
            }
            code?.let { blocks += Code(it.joinToString("\n")) } // a fence that was never closed
            endParagraph()
            return blocks
        }
    }
}

/** Without the spaces and tabs around it; what ends a line is no space. */
private fun String.trimSpaces() = trim { it == '\t' || Character.getType(it) == Character.SPACE_SEPARATOR.toInt() }
