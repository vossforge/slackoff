// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changed files as folders, as web/testdata/filetree.mjs checks them on the web.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.DiffFile
import com.vossforge.slackoff.model.FileTree
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FileTreeTest {
    private val files = listOf(
        DiffFile("README.md", 2, 1),
        DiffFile("src/app/ui/Button.tsx", 10, 2),
        DiffFile("src/app/ui/Card.tsx", 5, 5),
        DiffFile("src/app/ui/icons/Close.svg", 1, 0),
        DiffFile("src/server/main.go", 3, 1),
        DiffFile("docs/guide/setup/install.md", 4, 0),
    )

    @Test
    fun foldersHoldTheirFilesWithCountsAndAChainIsOneRow() {
        val top = FileTree.of(files)
        assertEquals(6, top.count)
        assertEquals(25, top.added)
        assertEquals(9, top.removed)
        assertEquals(listOf("README.md"), top.files.map { it.name })
        assertEquals(listOf("docs/guide/setup", "src"), top.folders.map { it.name })
        val src = top.folders[1]
        assertEquals(4, src.count)
        assertEquals(19, src.added)
        assertEquals(8, src.removed)
        assertEquals(listOf("app/ui", "server"), src.folders.map { it.name })
        val ui = src.folders[0]
        assertEquals("src/app/ui", ui.path)
        assertEquals(listOf("Button.tsx", "Card.tsx"), ui.files.map { it.name })
        assertEquals(listOf("icons"), ui.folders.map { it.name })
        assertEquals("src/app/ui/icons/Close.svg", ui.folders[0].files[0].path)
    }

    @Test
    fun aChainStopsWhereAFolderHasAFileOfItsOwn() {
        val top = FileTree.of(listOf(DiffFile("a/b/c.txt"), DiffFile("a/b/d/e/f.txt"), DiffFile("x.txt")))
        assertEquals(listOf("a/b"), top.folders.map { it.name })
        assertEquals(listOf("d/e"), top.folders[0].folders.map { it.name })
    }

    @Test
    fun aFewFilesStayFlatAndOneNeedsNoList() {
        assertFalse(FileTree.asTree(files.take(5)))
        assertTrue(FileTree.asTree(files))
        assertFalse(FileTree.asTree((1..6).map { DiffFile("n$it.md") }))
        assertEquals(emptyList<Any>(), FileTree.rows(files.take(1)))
        val flat = FileTree.rows(files.take(3))
        assertEquals(listOf("README.md", "src/app/ui/Button.tsx", "src/app/ui/Card.tsx"), flat.map { it.label })
        assertTrue(flat.none { it.folder })
    }

    @Test
    fun foldersAreClosedUntilOpenedAndComeFirst() {
        val closed = FileTree.rows(files)
        assertEquals(listOf("docs/guide/setup/ · 1 file", "src/ · 4 files", "README.md"), closed.map { it.title })
        assertTrue(closed.filter { it.folder }.none { it.open })
        val opened = setOf("src", "src/app/ui", "src/app/ui/icons", "src/server", "docs/guide/setup").map { FileTree.key(it) }
        val rows = FileTree.rows(files, { if (it in opened) true else null })
        assertEquals(
            listOf("docs/guide/setup/ · 1 file", "install.md", "src/ · 4 files", "app/ui/ · 3 files", "icons/ · 1 file", "Close.svg", "Button.tsx", "Card.tsx", "server/ · 1 file", "main.go", "README.md"),
            rows.map { it.title },
        )
        assertEquals(listOf(0, 1, 0, 1, 2, 3, 2, 2, 1, 2, 0), rows.map { it.depth })
        assertEquals("src/server/main.go", rows[9].path)
    }

    private val project = listOf(
        "go.mod", "cmd/tool/main.go", "lib/parse/lexer.go", "lib/parse/parser.go",
        "lib/parse/parser_test.go", "lib/print/print.go", "docs/intro.md",
    )

    @Test
    fun aFolderCountsItsFilesAndTheChangedOnes() {
        val top = FileTree.ofNames(project, setOf("lib/parse/parser.go", "lib/print/print.go"))
        val walked = FileTree.walk(top)
        assertEquals(listOf("cmd/tool", "docs", "lib", "go.mod"), walked.rows.map { it.label })
        val lib = walked.rows[2]
        assertEquals("4 files · 2 changed", lib.counted())
        assertEquals("4 files", lib.counted(changesOnly = true))
        assertEquals("1 file", walked.rows[0].counted())
        assertEquals(7, walked.found)
        assertEquals(0, walked.more)
        assertEquals("go.mod", walked.firstFile)
    }

    @Test
    fun aSearchKeepsWhatMatchesInsideOpenedFolders() {
        val top = FileTree.ofNames(project, setOf("lib/parse/parser.go"))
        val found = FileTree.walk(top, words = FileTree.words("  PARSER "))
        assertEquals(listOf("lib", "parse", "parser.go", "parser_test.go"), found.rows.map { it.label })
        assertEquals("2 files · 1 changed", found.rows[0].counted())
        assertEquals(2, found.found)
        assertEquals("lib/parse/parser.go", found.firstFile)
        val closed = FileTree.walk(top, { if (it == "lib") false else null }, FileTree.words("parser"))
        assertEquals(listOf("lib"), closed.rows.map { it.label })
        assertEquals(0, closed.more)
        assertEquals(2, closed.rows[0].count)
        assertTrue(FileTree.walk(top, words = FileTree.words("zzz")).rows.isEmpty())
    }

    @Test
    fun aLargeProjectDrawsOnlyWhatIsOpen() {
        val many = (0 until 50000).map { "pkg${it % 40}/sub${it % 7}/file$it.go" }
        val top = FileTree.ofNames(many)
        assertEquals(50000, top.count)
        val closed = FileTree.walk(top)
        assertEquals(40, closed.rows.size)
        assertEquals(0, closed.more)
        val search = FileTree.walk(top, words = FileTree.words("file1"), most = 400)
        assertEquals(400, search.rows.size)
        assertTrue(search.more > 0)
        assertTrue(search.moreWords!!.startsWith("And ${search.more} more"))
    }

    @Test
    fun oneFolderOverAllIsSaidOnceAndALongChainIsShortened() {
        val deep = listOf("a.kt", "b.kt", "api/c.kt", "model/d.kt", "model/e.kt", "ui/f.kt").map { DiffFile("client/shared/src/$it", 1, 0) }
        val list = FileTree.changedList(deep)
        assertEquals("client/shared/src/", list.prefix)
        assertEquals(listOf("api", "model", "ui", "a.kt", "b.kt"), list.rows.map { it.label })
        assertEquals(listOf(0, 0, 0, 0, 0), list.rows.map { it.depth })
        assertEquals(null, FileTree.changedList(files).prefix)
        assertEquals("src/app", FileTree.shortName("src/app"))
        assertEquals("commonMain/…/lantern/client", FileTree.shortName("commonMain/kotlin/com/lantern/client"))
    }

    @Test
    fun openCommentsAreCountedOnFilesAndTheFoldersOverThem() {
        val talk = FileTree.talk(listOf("src/app/ui/Card.tsx", "src/app/ui/Card.tsx", "src/server/main.go", "src/serverx/z.go"))
        val rows = FileTree.rows(files, { if (it == FileTree.key("src") || it == FileTree.key("src/app/ui")) true else null })
        val by = rows.associate { it.path to FileTree.talkUnder(it, talk) }
        assertEquals(4, by["src"])
        assertEquals(2, by["src/app/ui"])
        assertEquals(2, by["src/app/ui/Card.tsx"])
        assertEquals(0, by["src/app/ui/Button.tsx"])
        assertEquals(1, by["src/server"])
    }
}
