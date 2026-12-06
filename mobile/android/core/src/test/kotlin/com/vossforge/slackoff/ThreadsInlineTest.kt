// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A reviewer's open comments stand in the code at their lines, each with
// what was said before it; above the code a quiet list names each with who
// wrote it and says it waits for the owner's reply, in the order of the code,
// and the file tree gets a count for each path. The comments are made up.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.AskedComment
import com.vossforge.slackoff.model.Changes
import com.vossforge.slackoff.model.DiffFile
import com.vossforge.slackoff.model.DiffLine
import com.vossforge.slackoff.model.changesPage
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Test

class ThreadsInlineTest {
    private val id = "lantern/api#398"
    private val ago = Fixture.now.minusSeconds(2 * 3600).toString()
    private fun thread(tid: String, file: String, line: Int, text: String, earlier: String = "[]") = json(
        """{"id":"$tid","pr":"$id","person":"sam-okoro","text":"$text","file":"$file","line":$line,"status":"open","time":"$ago","link":"https://example.com/c/$tid","earlier":$earlier}""",
    ) as JsonObject
    private val s = Fixture.changed { tree ->
        tree.with(
            "reviewerThreads",
            JsonArray(
                listOf(
                    thread("t-b", "src/tax.go", 3, "And here?"),
                    thread("t-a2", "src/cart.go", 12, "Still zero?", """[{"person":"sam-okoro","text":"Why start from zero?","time":"$ago"},{"person":"ada","text":" The old total was wrong. ","time":"$ago"}]"""),
                    thread("t-a1", "src/cart.go", 11, "Name this better"),
                    thread("t-old", "src/gone.go", 0, "This went away"),
                ),
            ),
        )
    }
    private fun lines(vararg n: Int) = n.map { DiffLine("add", 0, it, "x := $it") }
    private val diff = Changes.Files(listOf(DiffFile("src/cart.go", 2, 0, lines(11, 12)), DiffFile("src/tax.go", 1, 0, lines(3))))
    private val page = checkNotNull(changesPage(s, id, diff, now = Fixture.now))

    @Test
    fun `above the code each is named with who wrote it, in the order of the code`() {
        assertEquals("4 open comments · waiting for your reply", page.commentsLine)
        // lost once, when the list above the code became a bare count
        assertEquals(listOf("sam-okoro: Name this better", "sam-okoro: Still zero?", "sam-okoro: And here?", "sam-okoro: This went away"), page.openThreads.map { it.text })
        assertEquals(listOf("t-a1", "t-a2", "t-b", "t-old"), page.openThreads.map { it.id })
        assertEquals(listOf(true, true, true, false), page.openThreads.map { it.placed })
        assertEquals("https://example.com/c/t-old", page.openThreads.last().link?.url)
    }

    @Test
    fun `each comment stands under its line with what was said before`() {
        val a2 = page.threads.first { it.id == "t-a2" }
        assertEquals(12, a2.line)
        assertEquals(listOf(AskedComment("sam-okoro", "2 hours ago", "Why start from zero?"), AskedComment("ada", "2 hours ago", "The old total was wrong.")), a2.earlier)
        assertEquals(emptyList<AskedComment>(), page.threads.first { it.id == "t-a1" }.earlier)
    }

    @Test
    fun `the file tree gets a count for a file and for a folder`() {
        assertEquals(mapOf("src/cart.go" to 2, "src/tax.go" to 1, "src/gone.go" to 1), page.commentCounts)
        assertEquals(2, page.commentsIn("src/cart.go"))
        assertEquals(4, page.commentsIn("src"))
        assertEquals(4, page.commentsIn("src/"))
        assertEquals(0, page.commentsIn("lib"))
    }
}
