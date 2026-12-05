// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The code of a pull request beyond its changes: what api/code answers, and
// the words the browser client shows for it.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.CodeAnswer
import com.vossforge.slackoff.model.CodeLine
import com.vossforge.slackoff.model.CodeView
import com.vossforge.slackoff.model.CodeWords
import com.vossforge.slackoff.model.FileRow
import com.vossforge.slackoff.model.fileList
import com.vossforge.slackoff.model.foundPage
import com.vossforge.slackoff.model.jsonObject
import com.vossforge.slackoff.model.wholeFile
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CodePageTest {
    private fun answer(text: String) = CodeAnswer.of(checkNotNull(jsonObject(text)))

    @Test
    fun `the answers of api code are read`() {
        assertEquals(CodeAnswer(text = "a\nb\n", note = "As the pull request leaves it."), answer("""{"text":"a\nb\n","note":"As the pull request leaves it."}"""))
        assertEquals(listOf("src/a.ts", "README.md"), answer("""{"files":["src/a.ts","README.md"]}""").files)
        val found = answer("""{"found":[{"file":"src/a.ts","line":3,"text":"  total()"}],"more":true}""")
        assertEquals(listOf(CodeLine("src/a.ts", 3, "  total()")), found.found)
        assertTrue(found.more)
    }

    @Test
    fun `what is read is named while it is read`() {
        assertEquals("src/a.ts", CodeView("src/a.ts").title)
        assertEquals("Where “total” is used", CodeView(word = "total").title)
        assertEquals("All files", CodeView().title)
        assertEquals("Reading the code…", CodeWords.READING)
        assertEquals("No such file.", CodeWords.failed("no such file"))
        assertEquals("The code could not be read.", CodeWords.failed(""))
    }

    @Test
    fun `all files, the changed first`() {
        val files = listOf("README.md", "src/a.ts", "src/b.ts")
        val list = fileList(files, setOf("src/b.ts"))
        assertEquals("Filter 3 files by name", list.placeholder)
        assertEquals(listOf(FileRow("src/b.ts", true), FileRow("README.md", false), FileRow("src/a.ts", false)), list.rows)
        assertNull(list.empty)
        assertEquals(listOf("src/a.ts"), fileList(files, emptySet(), " SRC  a. ").rows.map { it.name })
        assertEquals("No file has this in its name.", fileList(files, emptySet(), "zzz").empty)
        val many = fileList((1..405).map { "f$it" }, emptySet())
        assertEquals(400, many.rows.size)
        assertEquals("And 5 more: type a part of the name to narrow the list.", many.more)
    }

    @Test
    fun `a whole file shows its changed lines in green`() {
        val f = Fixture.files.first { it.lines.any { l -> l.kind == "add" } }
        val green = f.lines.first { it.kind == "add" }.new
        val text = (1..green + 2).joinToString("\n") { "line $it" } + "\n"
        val whole = wholeFile(f.name, text, Fixture.files)
        assertEquals(f.name, whole.title)
        assertEquals("Green lines are changed by this pull request. Type a name above to see where it is used.", whole.lead)
        assertEquals(green + 2, whole.lines.size)
        assertTrue(whole.lines[green - 1].green)
        assertEquals("Type a name above to see where it is used.", wholeFile("other.txt", "x", Fixture.files).lead)
    }

    @Test
    fun `where a name is used, by file`() {
        val page = foundPage(
            "total",
            CodeAnswer(found = listOf(CodeLine("a.ts", 3, "  total()"), CodeLine("a.ts", 9, "total"), CodeLine("b.ts", 1, "total"))),
            setOf("b.ts"),
        )
        assertEquals("Where “total” is used", page.title)
        assertEquals("3 lines in 2 files.", page.count)
        assertEquals(listOf("a.ts", "b.ts"), page.groups.map { it.file })
        assertEquals("total()", page.groups[0].lines[0].text)
        assertTrue(page.groups[1].changed)
        assertEquals("1 line in 1 file; there are more, only the first are shown.", foundPage("x", CodeAnswer(found = listOf(CodeLine("a", 1, "x")), more = true), emptySet()).count)
        assertEquals("No file of the project has this name in it.", foundPage("x", CodeAnswer(), emptySet()).empty)
    }
}
